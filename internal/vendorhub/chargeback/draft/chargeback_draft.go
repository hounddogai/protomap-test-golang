// Package draft holds the chargeback draft records of vendorhub's chargeback work, and the rules, stores, and
// calculations around them.
package draft

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackDraftStatus where a chargeback draft is in its life cycle.
type ChargebackDraftStatus string

const (
	ChargebackDraftStatusPlanned    ChargebackDraftStatus = "planned"
	ChargebackDraftStatusScheduled  ChargebackDraftStatus = "scheduled"
	ChargebackDraftStatusInProgress ChargebackDraftStatus = "in_progress"
	ChargebackDraftStatusCompleted  ChargebackDraftStatus = "completed"
	ChargebackDraftStatusCancelled  ChargebackDraftStatus = "cancelled"
)

// ChargebackDraft is the record of a chargeback draft and its current status.
type ChargebackDraft struct {
	Code     string
	Label    string
	Visible  bool
	Capacity int
	Locale   string
	Margin   float64
	Status   ChargebackDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackDraft) IsTerminal() bool {
	switch c.Status {
	case ChargebackDraftStatusCancelled:
		return true
	}
	return false
}

func (c *ChargebackDraft) CanMoveTo(next ChargebackDraftStatus) bool {
	switch c.Status {
	case ChargebackDraftStatusPlanned:
		return next == ChargebackDraftStatusInProgress || next == ChargebackDraftStatusCompleted
	case ChargebackDraftStatusScheduled:
		return next == ChargebackDraftStatusCompleted
	case ChargebackDraftStatusInProgress:
		return next == ChargebackDraftStatusCompleted || next == ChargebackDraftStatusCancelled
	case ChargebackDraftStatusCompleted:
		switch next {
		case ChargebackDraftStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackDraft) MoveTo(next ChargebackDraftStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback draft %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ChargebackDraft) ProjectedValue() float64 {
	return math.Round((c.Margin-float64(c.Capacity))*100) / 100
}

func (c *ChargebackDraft) Copy() *ChargebackDraft {
	return &ChargebackDraft{
		Code:     c.Code,
		Label:    c.Label,
		Visible:  c.Visible,
		Capacity: c.Capacity,
		Locale:   c.Locale,
		Margin:   c.Margin,
		Status:   c.Status,
	}
}

func (c *ChargebackDraft) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewChargebackDraft starts a chargeback draft in status planned.
func NewChargebackDraft(code string, label string) *ChargebackDraft {
	return &ChargebackDraft{
		Code:     code,
		Label:    label,
		Visible:  false,
		Capacity: 0,
		Locale:   "",
		Margin:   0.0,
		Status:   ChargebackDraftStatusPlanned,
	}
}

// ChargebackDraftRule is a rule a chargeback draft must pass. Check returns its problems, or none.
type ChargebackDraftRule interface {
	Check(item *ChargebackDraft) []string
}

type ChargebackDraftCodePrefixRule struct {
	Prefix string
}

var _ ChargebackDraftRule = (*ChargebackDraftCodePrefixRule)(nil)

func (c *ChargebackDraftCodePrefixRule) Check(item *ChargebackDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackDraftVisibleGuardRule struct {
	Limit int
}

var _ ChargebackDraftRule = (*ChargebackDraftVisibleGuardRule)(nil)

func (c *ChargebackDraftVisibleGuardRule) Check(item *ChargebackDraft) []string {
	if item.Visible && item.Capacity > c.Limit {
		return []string{fmt.Sprintf("capacity %v exceeds %v while visible", item.Capacity, c.Limit)}
	}
	return []string{}
}

type ChargebackDraftCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackDraftRule = (*ChargebackDraftCodeLengthRule)(nil)

func (c *ChargebackDraftCodeLengthRule) Check(item *ChargebackDraft) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackDraftRequiredCodeRule struct {
	Message string
}

var _ ChargebackDraftRule = (*ChargebackDraftRequiredCodeRule)(nil)

func (c *ChargebackDraftRequiredCodeRule) Check(item *ChargebackDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChargebackDraftValidator runs every rule of a chargeback draft.
type ChargebackDraftValidator struct {
	Rules []ChargebackDraftRule
}

func (c *ChargebackDraftValidator) Validate(item *ChargebackDraft) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackDraftValidator) RequireValid(item *ChargebackDraft) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackDraftValidator) ValidateAll(items []*ChargebackDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackDraftValidator() *ChargebackDraftValidator {
	return &ChargebackDraftValidator{
		Rules: []ChargebackDraftRule{
			&ChargebackDraftCodePrefixRule{Prefix: "OPS"},
			&ChargebackDraftVisibleGuardRule{Limit: 3600},
			&ChargebackDraftCodeLengthRule{MaxLength: 86400},
			&ChargebackDraftRequiredCodeRule{Message: "chargeback draft needs an entry"},
		},
	}
}

// ChargebackDraftStore keeps chargeback drafts by code.
type ChargebackDraftStore interface {
	Find(code string) (*ChargebackDraft, bool)
	Save(item *ChargebackDraft)
	Remove(code string) bool
	List() []*ChargebackDraft
}

// MemoryChargebackDraftStore keeps records in memory, in the order they were first saved.
type MemoryChargebackDraftStore struct {
	Items map[string]*ChargebackDraft
	Order []string
}

var _ ChargebackDraftStore = (*MemoryChargebackDraftStore)(nil)

func (m *MemoryChargebackDraftStore) Find(code string) (*ChargebackDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackDraftStore) Save(item *ChargebackDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackDraftStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryChargebackDraftStore) List() []*ChargebackDraft {
	out := []*ChargebackDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackDraftStore() ChargebackDraftStore {
	return &MemoryChargebackDraftStore{Items: map[string]*ChargebackDraft{}, Order: []string{}}
}

// CachedChargebackDraftStore serves reads from a short-lived cache in front of another store.
type CachedChargebackDraftStore struct {
	Inner  ChargebackDraftStore
	Cache  *cache.TTLCache[*ChargebackDraft]
	Hits   int
	Misses int
}

var _ ChargebackDraftStore = (*CachedChargebackDraftStore)(nil)

func (c *CachedChargebackDraftStore) Find(code string) (*ChargebackDraft, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedChargebackDraftStore) Save(item *ChargebackDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackDraftStore) List() []*ChargebackDraft {
	return c.Inner.List()
}

func NewCachedChargebackDraftStore(inner ChargebackDraftStore, ttl int, clockValue clock.Clock) ChargebackDraftStore {
	return &CachedChargebackDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackDraftQuery selects chargeback drafts. Empty fields match all.
type ChargebackDraftQuery struct {
	Locale    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *ChargebackDraftQuery) Matches(item *ChargebackDraft) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackDraftQuery) Apply(items []*ChargebackDraft) []*ChargebackDraft {
	matched := collections.Filter(items, func(candidate *ChargebackDraft) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackDrafts(store ChargebackDraftStore, query *ChargebackDraftQuery) []*ChargebackDraft {
	return query.Apply(store.List())
}

// ChargebackDraftFactor is one step of the chargeback draft calculation.
type ChargebackDraftFactor interface {
	Describe() string
	Adjust(item *ChargebackDraft, value float64) float64
}

type RoundingChargebackDraftAdjuster struct {
	Step float64
}

var _ ChargebackDraftFactor = (*RoundingChargebackDraftAdjuster)(nil)

func (r *RoundingChargebackDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackDraftAdjuster) Adjust(item *ChargebackDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapChargebackDraftAdjuster struct {
	Cap float64
}

var _ ChargebackDraftFactor = (*CapChargebackDraftAdjuster)(nil)

func (c *CapChargebackDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackDraftAdjuster) Adjust(item *ChargebackDraft, value float64) float64 {
	return min(value, c.Cap)
}

type LocaleChargebackDraftAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackDraftFactor = (*LocaleChargebackDraftAdjuster)(nil)

func (l *LocaleChargebackDraftAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleChargebackDraftAdjuster) Adjust(item *ChargebackDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumChargebackDraftAdjuster struct {
	Minimum float64
}

var _ ChargebackDraftFactor = (*MinimumChargebackDraftAdjuster)(nil)

func (m *MinimumChargebackDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackDraftAdjuster) Adjust(item *ChargebackDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChargebackDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackDraftFactor = (*FlaggedChargebackDraftAdjuster)(nil)

func (f *FlaggedChargebackDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackDraftAdjuster) Adjust(item *ChargebackDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentChargebackDraftAdjuster struct {
	Percent float64
}

var _ ChargebackDraftFactor = (*PercentChargebackDraftAdjuster)(nil)

func (p *PercentChargebackDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackDraftAdjuster) Adjust(item *ChargebackDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ChargebackDraftEngine runs the chargeback draft steps in order and keeps a trace of each.
type ChargebackDraftEngine struct {
	Steps   []ChargebackDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackDraftEngine) Run(item *ChargebackDraft) float64 {
	current := item.ProjectedValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ChargebackDraftEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackDraftEngine) EvaluateAll(items []*ChargebackDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChargebackDraftEngine(flagsValue *flags.Registry) *ChargebackDraftEngine {
	return &ChargebackDraftEngine{
		Steps: []ChargebackDraftFactor{
			&RoundingChargebackDraftAdjuster{Step: 5.0},
			&CapChargebackDraftAdjuster{Cap: 511.0},
			&LocaleChargebackDraftAdjuster{
				Factors: map[string]float64{"central": 1.08, "retail": 1.3, "east": 1.01},
			},
			&MinimumChargebackDraftAdjuster{Minimum: 5.5},
			&FlaggedChargebackDraftAdjuster{Flags: flagsValue, Flag: "chargeback-draft-manual", Percent: -9.1},
			&PercentChargebackDraftAdjuster{Percent: -23.6},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 60887.8,
	}
}

// ChargebackDraftBudgetFit counts how many amounts fit in a budget of 67035.0, in order.
func ChargebackDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67035.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChargebackDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ChargebackDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeChargebackDraft runs the default retry policy against a probe that succeeds late.
func ProbeChargebackDraft() int {
	policy := retry.DefaultPolicy("chargeback-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
