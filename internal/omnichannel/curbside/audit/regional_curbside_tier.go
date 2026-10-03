package audit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalCurbsideTierStatus where a regional curbside tier is in its life cycle.
type RegionalCurbsideTierStatus string

const (
	RegionalCurbsideTierStatusProposed  RegionalCurbsideTierStatus = "proposed"
	RegionalCurbsideTierStatusApproved  RegionalCurbsideTierStatus = "approved"
	RegionalCurbsideTierStatusRejected  RegionalCurbsideTierStatus = "rejected"
	RegionalCurbsideTierStatusWithdrawn RegionalCurbsideTierStatus = "withdrawn"
)

// RegionalCurbsideTier is the record of a regional curbside tier and its current status.
type RegionalCurbsideTier struct {
	Code     string
	Name     string
	Timezone string
	Channel  string
	Revision int
	Summary  string
	Pinned   bool
	Status   RegionalCurbsideTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCurbsideTier) IsTerminal() bool {
	switch r.Status {
	case RegionalCurbsideTierStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalCurbsideTier) CanMoveTo(next RegionalCurbsideTierStatus) bool {
	switch r.Status {
	case RegionalCurbsideTierStatusProposed:
		switch next {
		case RegionalCurbsideTierStatusApproved, RegionalCurbsideTierStatusWithdrawn:
			return true
		}
		return false
	case RegionalCurbsideTierStatusApproved:
		return next == RegionalCurbsideTierStatusRejected || next == RegionalCurbsideTierStatusWithdrawn
	case RegionalCurbsideTierStatusRejected:
		switch next {
		case RegionalCurbsideTierStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCurbsideTier) MoveTo(next RegionalCurbsideTierStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional curbside tier %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RegionalCurbsideTier) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RegionalCurbsideTier) MeasuredValue() float64 {
	return float64(r.Revision)
}

func (r *RegionalCurbsideTier) Copy() *RegionalCurbsideTier {
	return &RegionalCurbsideTier{
		Code:     r.Code,
		Name:     r.Name,
		Timezone: r.Timezone,
		Channel:  r.Channel,
		Revision: r.Revision,
		Summary:  r.Summary,
		Pinned:   r.Pinned,
		Status:   r.Status,
	}
}

func (r *RegionalCurbsideTier) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRegionalCurbsideTier starts a regional curbside tier in status proposed.
func NewRegionalCurbsideTier(code string, name string) *RegionalCurbsideTier {
	return &RegionalCurbsideTier{
		Code:     code,
		Name:     name,
		Timezone: "",
		Channel:  "",
		Revision: 0,
		Summary:  "",
		Pinned:   false,
		Status:   RegionalCurbsideTierStatusProposed,
	}
}

// RegionalCurbsideTierRule is a rule a regional curbside tier must pass. Check returns its problems, or none.
type RegionalCurbsideTierRule interface {
	Check(item *RegionalCurbsideTier) []string
}

type RegionalCurbsideTierCodePrefixRule struct {
	Prefix string
}

var _ RegionalCurbsideTierRule = (*RegionalCurbsideTierCodePrefixRule)(nil)

func (r *RegionalCurbsideTierCodePrefixRule) Check(item *RegionalCurbsideTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalCurbsideTierPinnedGuardRule struct {
	Limit int
}

var _ RegionalCurbsideTierRule = (*RegionalCurbsideTierPinnedGuardRule)(nil)

func (r *RegionalCurbsideTierPinnedGuardRule) Check(item *RegionalCurbsideTier) []string {
	if item.Pinned && item.Revision > r.Limit {
		return []string{fmt.Sprintf("revision %v exceeds %v while pinned", item.Revision, r.Limit)}
	}
	return []string{}
}

type RegionalCurbsideTierRequiredChannelRule struct {
	Message string
}

var _ RegionalCurbsideTierRule = (*RegionalCurbsideTierRequiredChannelRule)(nil)

func (r *RegionalCurbsideTierRequiredChannelRule) Check(item *RegionalCurbsideTier) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCurbsideTierTimezoneLengthRule struct {
	MaxLength int
}

var _ RegionalCurbsideTierRule = (*RegionalCurbsideTierTimezoneLengthRule)(nil)

func (r *RegionalCurbsideTierTimezoneLengthRule) Check(item *RegionalCurbsideTier) []string {
	size := len(item.Timezone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalCurbsideTierValidator runs every rule of a regional curbside tier.
type RegionalCurbsideTierValidator struct {
	Rules []RegionalCurbsideTierRule
}

func (r *RegionalCurbsideTierValidator) Validate(item *RegionalCurbsideTier) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalCurbsideTierValidator) RequireValid(item *RegionalCurbsideTier) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCurbsideTierValidator) ValidateAll(items []*RegionalCurbsideTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCurbsideTierValidator() *RegionalCurbsideTierValidator {
	return &RegionalCurbsideTierValidator{
		Rules: []RegionalCurbsideTierRule{
			&RegionalCurbsideTierCodePrefixRule{Prefix: "OPS"},
			&RegionalCurbsideTierPinnedGuardRule{Limit: 64},
			&RegionalCurbsideTierRequiredChannelRule{Message: "regional curbside tier needs this field"},
			&RegionalCurbsideTierTimezoneLengthRule{MaxLength: 80},
		},
	}
}

// RegionalCurbsideTierStore keeps regional curbside tiers by code.
type RegionalCurbsideTierStore interface {
	Find(code string) (*RegionalCurbsideTier, bool)
	Save(item *RegionalCurbsideTier)
	Remove(code string) bool
	List() []*RegionalCurbsideTier
}

// MemoryRegionalCurbsideTierStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCurbsideTierStore struct {
	Items map[string]*RegionalCurbsideTier
	Order []string
}

var _ RegionalCurbsideTierStore = (*MemoryRegionalCurbsideTierStore)(nil)

func (m *MemoryRegionalCurbsideTierStore) Find(code string) (*RegionalCurbsideTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCurbsideTierStore) Save(item *RegionalCurbsideTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCurbsideTierStore) Remove(code string) bool {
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

func (m *MemoryRegionalCurbsideTierStore) List() []*RegionalCurbsideTier {
	out := []*RegionalCurbsideTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCurbsideTierStore() RegionalCurbsideTierStore {
	return &MemoryRegionalCurbsideTierStore{Items: map[string]*RegionalCurbsideTier{}, Order: []string{}}
}

// CachedRegionalCurbsideTierStore serves reads from a short-lived cache in front of another store.
type CachedRegionalCurbsideTierStore struct {
	Inner  RegionalCurbsideTierStore
	Cache  *cache.TTLCache[*RegionalCurbsideTier]
	Hits   int
	Misses int
}

var _ RegionalCurbsideTierStore = (*CachedRegionalCurbsideTierStore)(nil)

func (c *CachedRegionalCurbsideTierStore) Find(code string) (*RegionalCurbsideTier, bool) {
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

func (c *CachedRegionalCurbsideTierStore) Save(item *RegionalCurbsideTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCurbsideTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCurbsideTierStore) List() []*RegionalCurbsideTier {
	return c.Inner.List()
}

func NewCachedRegionalCurbsideTierStore(inner RegionalCurbsideTierStore, ttl int, clockValue clock.Clock) RegionalCurbsideTierStore {
	return &CachedRegionalCurbsideTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCurbsideTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCurbsideTierQuery selects regional curbside tiers. Empty fields match all.
type RegionalCurbsideTierQuery struct {
	Channel     string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (r *RegionalCurbsideTierQuery) Matches(item *RegionalCurbsideTier) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Revision < r.MinRevision {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCurbsideTierQuery) Apply(items []*RegionalCurbsideTier) []*RegionalCurbsideTier {
	matched := collections.Filter(items, func(candidate *RegionalCurbsideTier) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCurbsideTiers(store RegionalCurbsideTierStore, query *RegionalCurbsideTierQuery) []*RegionalCurbsideTier {
	return query.Apply(store.List())
}

// RegionalCurbsideTierModifier is one step of the regional curbside tier calculation.
type RegionalCurbsideTierModifier interface {
	Describe() string
	Adjust(item *RegionalCurbsideTier, value float64) float64
}

type PercentRegionalCurbsideTierAdjuster struct {
	Percent float64
}

var _ RegionalCurbsideTierModifier = (*PercentRegionalCurbsideTierAdjuster)(nil)

func (p *PercentRegionalCurbsideTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCurbsideTierAdjuster) Adjust(item *RegionalCurbsideTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapRegionalCurbsideTierAdjuster struct {
	Cap float64
}

var _ RegionalCurbsideTierModifier = (*CapRegionalCurbsideTierAdjuster)(nil)

func (c *CapRegionalCurbsideTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalCurbsideTierAdjuster) Adjust(item *RegionalCurbsideTier, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRegionalCurbsideTierAdjuster struct {
	Step float64
}

var _ RegionalCurbsideTierModifier = (*RoundingRegionalCurbsideTierAdjuster)(nil)

func (r *RoundingRegionalCurbsideTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalCurbsideTierAdjuster) Adjust(item *RegionalCurbsideTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RegionalCurbsideTierRevisionOffsetAdjuster struct {
	Weight float64
}

var _ RegionalCurbsideTierModifier = (*RegionalCurbsideTierRevisionOffsetAdjuster)(nil)

func (r *RegionalCurbsideTierRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", r.Weight)
}

func (r *RegionalCurbsideTierRevisionOffsetAdjuster) Adjust(item *RegionalCurbsideTier, value float64) float64 {
	return value + float64(item.Revision)*r.Weight
}

type ChannelRegionalCurbsideTierAdjuster struct {
	Factors map[string]float64
}

var _ RegionalCurbsideTierModifier = (*ChannelRegionalCurbsideTierAdjuster)(nil)

func (c *ChannelRegionalCurbsideTierAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelRegionalCurbsideTierAdjuster) Adjust(item *RegionalCurbsideTier, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRegionalCurbsideTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalCurbsideTierModifier = (*FlaggedRegionalCurbsideTierAdjuster)(nil)

func (f *FlaggedRegionalCurbsideTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalCurbsideTierAdjuster) Adjust(item *RegionalCurbsideTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalCurbsideTierEngine runs the regional curbside tier steps in order and keeps a trace of each.
type RegionalCurbsideTierEngine struct {
	Steps   []RegionalCurbsideTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCurbsideTierEngine) Price(item *RegionalCurbsideTier) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalCurbsideTierEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCurbsideTierEngine) EvaluateAll(items []*RegionalCurbsideTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRegionalCurbsideTierEngine(flagsValue *flags.Registry) *RegionalCurbsideTierEngine {
	return &RegionalCurbsideTierEngine{
		Steps: []RegionalCurbsideTierModifier{
			&PercentRegionalCurbsideTierAdjuster{Percent: 24.0},
			&CapRegionalCurbsideTierAdjuster{Cap: 4048.0},
			&RoundingRegionalCurbsideTierAdjuster{Step: 1.0},
			&RegionalCurbsideTierRevisionOffsetAdjuster{Weight: 0.31},
			&ChannelRegionalCurbsideTierAdjuster{Factors: map[string]float64{"retail": 1.23}},
			&FlaggedRegionalCurbsideTierAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-curbside-tier-lenient",
				Percent: -5.5,
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 66353.2,
	}
}

// RegionalCurbsideTierBudgetFit counts how many amounts fit in a budget of 37394.0, in order.
func RegionalCurbsideTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 37394.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeRegionalCurbsideTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
