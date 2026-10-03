// Package tier holds the primary curbside tier records of omnichannel's curbside work, and the rules, stores,
// and calculations around them.
package tier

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

// PrimaryCurbsideTierStatus where a primary curbside tier is in its life cycle.
type PrimaryCurbsideTierStatus string

const (
	PrimaryCurbsideTierStatusProposed  PrimaryCurbsideTierStatus = "proposed"
	PrimaryCurbsideTierStatusApproved  PrimaryCurbsideTierStatus = "approved"
	PrimaryCurbsideTierStatusRejected  PrimaryCurbsideTierStatus = "rejected"
	PrimaryCurbsideTierStatusWithdrawn PrimaryCurbsideTierStatus = "withdrawn"
)

// PrimaryCurbsideTier is the record of a primary curbside tier and its current status.
type PrimaryCurbsideTier struct {
	Code     string
	Label    string
	Currency string
	Amount   float64
	Archived bool
	Margin   float64
	Status   PrimaryCurbsideTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryCurbsideTier) IsTerminal() bool {
	switch p.Status {
	case PrimaryCurbsideTierStatusWithdrawn:
		return true
	}
	return false
}

func (p *PrimaryCurbsideTier) CanMoveTo(next PrimaryCurbsideTierStatus) bool {
	switch p.Status {
	case PrimaryCurbsideTierStatusProposed:
		return next == PrimaryCurbsideTierStatusApproved || next == PrimaryCurbsideTierStatusRejected
	case PrimaryCurbsideTierStatusApproved:
		return next == PrimaryCurbsideTierStatusWithdrawn
	case PrimaryCurbsideTierStatusRejected:
		return next == PrimaryCurbsideTierStatusWithdrawn
	}
	return false
}

func (p *PrimaryCurbsideTier) MoveTo(next PrimaryCurbsideTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary curbside tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryCurbsideTier) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PrimaryCurbsideTier) AdjustedLoad() float64 {
	return math.Round((p.Margin-p.Amount)*100) / 100
}

func (p *PrimaryCurbsideTier) Copy() *PrimaryCurbsideTier {
	return &PrimaryCurbsideTier{
		Code:     p.Code,
		Label:    p.Label,
		Currency: p.Currency,
		Amount:   p.Amount,
		Archived: p.Archived,
		Margin:   p.Margin,
		Status:   p.Status,
	}
}

func (p *PrimaryCurbsideTier) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryCurbsideTier starts a primary curbside tier in status proposed.
func NewPrimaryCurbsideTier(code string, label string) *PrimaryCurbsideTier {
	return &PrimaryCurbsideTier{
		Code:     code,
		Label:    label,
		Currency: "",
		Amount:   0.0,
		Archived: false,
		Margin:   0.0,
		Status:   PrimaryCurbsideTierStatusProposed,
	}
}

// PrimaryCurbsideTierRule is a rule a primary curbside tier must pass. Check returns its problems, or none.
type PrimaryCurbsideTierRule interface {
	Check(item *PrimaryCurbsideTier) []string
}

type PrimaryCurbsideTierCodePrefixRule struct {
	Prefix string
}

var _ PrimaryCurbsideTierRule = (*PrimaryCurbsideTierCodePrefixRule)(nil)

func (p *PrimaryCurbsideTierCodePrefixRule) Check(item *PrimaryCurbsideTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryCurbsideTierLabelLengthRule struct {
	MaxLength int
}

var _ PrimaryCurbsideTierRule = (*PrimaryCurbsideTierLabelLengthRule)(nil)

func (p *PrimaryCurbsideTierLabelLengthRule) Check(item *PrimaryCurbsideTier) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryCurbsideTierAmountRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryCurbsideTierRule = (*PrimaryCurbsideTierAmountRangeRule)(nil)

func (p *PrimaryCurbsideTierAmountRangeRule) Check(item *PrimaryCurbsideTier) []string {
	value := item.Amount
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryCurbsideTierRequiredCurrencyRule struct {
	Message string
}

var _ PrimaryCurbsideTierRule = (*PrimaryCurbsideTierRequiredCurrencyRule)(nil)

func (p *PrimaryCurbsideTierRequiredCurrencyRule) Check(item *PrimaryCurbsideTier) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryCurbsideTierMarginRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryCurbsideTierRule = (*PrimaryCurbsideTierMarginRangeRule)(nil)

func (p *PrimaryCurbsideTierMarginRangeRule) Check(item *PrimaryCurbsideTier) []string {
	value := item.Margin
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryCurbsideTierCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryCurbsideTierRule = (*PrimaryCurbsideTierCodeLengthRule)(nil)

func (p *PrimaryCurbsideTierCodeLengthRule) Check(item *PrimaryCurbsideTier) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryCurbsideTierValidator runs every rule of a primary curbside tier.
type PrimaryCurbsideTierValidator struct {
	Rules []PrimaryCurbsideTierRule
}

func (p *PrimaryCurbsideTierValidator) Validate(item *PrimaryCurbsideTier) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (p *PrimaryCurbsideTierValidator) RequireValid(item *PrimaryCurbsideTier) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryCurbsideTierValidator) ValidateAll(items []*PrimaryCurbsideTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryCurbsideTierValidator() *PrimaryCurbsideTierValidator {
	return &PrimaryCurbsideTierValidator{
		Rules: []PrimaryCurbsideTierRule{
			&PrimaryCurbsideTierCodePrefixRule{Prefix: "ACM"},
			&PrimaryCurbsideTierLabelLengthRule{MaxLength: 3600},
			&PrimaryCurbsideTierAmountRangeRule{Min: 3.3, Max: 4007.9},
			&PrimaryCurbsideTierRequiredCurrencyRule{Message: "primary curbside tier needs an entry"},
			&PrimaryCurbsideTierMarginRangeRule{Min: 7.5, Max: 3353.0},
			&PrimaryCurbsideTierCodeLengthRule{MaxLength: 120},
		},
	}
}

// PrimaryCurbsideTierStore keeps primary curbside tiers by code.
type PrimaryCurbsideTierStore interface {
	Find(code string) (*PrimaryCurbsideTier, bool)
	Save(item *PrimaryCurbsideTier)
	Remove(code string) bool
	List() []*PrimaryCurbsideTier
}

// MemoryPrimaryCurbsideTierStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryCurbsideTierStore struct {
	Items map[string]*PrimaryCurbsideTier
	Order []string
}

var _ PrimaryCurbsideTierStore = (*MemoryPrimaryCurbsideTierStore)(nil)

func (m *MemoryPrimaryCurbsideTierStore) Find(code string) (*PrimaryCurbsideTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryCurbsideTierStore) Save(item *PrimaryCurbsideTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryCurbsideTierStore) Remove(code string) bool {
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

func (m *MemoryPrimaryCurbsideTierStore) List() []*PrimaryCurbsideTier {
	out := []*PrimaryCurbsideTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryCurbsideTierStore() PrimaryCurbsideTierStore {
	return &MemoryPrimaryCurbsideTierStore{Items: map[string]*PrimaryCurbsideTier{}, Order: []string{}}
}

// CachedPrimaryCurbsideTierStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryCurbsideTierStore struct {
	Inner  PrimaryCurbsideTierStore
	Cache  *cache.TTLCache[*PrimaryCurbsideTier]
	Hits   int
	Misses int
}

var _ PrimaryCurbsideTierStore = (*CachedPrimaryCurbsideTierStore)(nil)

func (c *CachedPrimaryCurbsideTierStore) Find(code string) (*PrimaryCurbsideTier, bool) {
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

func (c *CachedPrimaryCurbsideTierStore) Save(item *PrimaryCurbsideTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryCurbsideTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryCurbsideTierStore) List() []*PrimaryCurbsideTier {
	return c.Inner.List()
}

func NewCachedPrimaryCurbsideTierStore(inner PrimaryCurbsideTierStore, ttl int, clockValue clock.Clock) PrimaryCurbsideTierStore {
	return &CachedPrimaryCurbsideTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryCurbsideTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryCurbsideTierQuery selects primary curbside tiers. Empty fields match all.
type PrimaryCurbsideTierQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (p *PrimaryCurbsideTierQuery) Matches(item *PrimaryCurbsideTier) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Amount < p.MinAmount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryCurbsideTierQuery) Apply(items []*PrimaryCurbsideTier) []*PrimaryCurbsideTier {
	matched := collections.Filter(items, func(candidate *PrimaryCurbsideTier) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryCurbsideTiers(store PrimaryCurbsideTierStore, query *PrimaryCurbsideTierQuery) []*PrimaryCurbsideTier {
	return query.Apply(store.List())
}

// PrimaryCurbsideTierStep is one step of the primary curbside tier calculation.
type PrimaryCurbsideTierStep interface {
	Describe() string
	Adjust(item *PrimaryCurbsideTier, value float64) float64
}

type CapPrimaryCurbsideTierAdjuster struct {
	Cap float64
}

var _ PrimaryCurbsideTierStep = (*CapPrimaryCurbsideTierAdjuster)(nil)

func (c *CapPrimaryCurbsideTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryCurbsideTierAdjuster) Adjust(item *PrimaryCurbsideTier, value float64) float64 {
	return min(value, c.Cap)
}

type LabelPrimaryCurbsideTierAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryCurbsideTierStep = (*LabelPrimaryCurbsideTierAdjuster)(nil)

func (l *LabelPrimaryCurbsideTierAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPrimaryCurbsideTierAdjuster) Adjust(item *PrimaryCurbsideTier, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPrimaryCurbsideTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryCurbsideTierStep = (*FlaggedPrimaryCurbsideTierAdjuster)(nil)

func (f *FlaggedPrimaryCurbsideTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryCurbsideTierAdjuster) Adjust(item *PrimaryCurbsideTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPrimaryCurbsideTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryCurbsideTierStep = (*TieredPrimaryCurbsideTierAdjuster)(nil)

func (tpcta *TieredPrimaryCurbsideTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpcta.Bounds))
}

func (tpcta *TieredPrimaryCurbsideTierAdjuster) Adjust(item *PrimaryCurbsideTier, value float64) float64 {
	for index := range len(tpcta.Bounds) {
		if value <= tpcta.Bounds[index] && index < len(tpcta.Rates) {
			return value * tpcta.Rates[index]
		}
	}
	return value
}

// PrimaryCurbsideTierEngine runs the primary curbside tier steps in order and keeps a trace of each.
type PrimaryCurbsideTierEngine struct {
	Steps   []PrimaryCurbsideTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryCurbsideTierEngine) Evaluate(item *PrimaryCurbsideTier) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryCurbsideTierEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryCurbsideTierEngine) EvaluateAll(items []*PrimaryCurbsideTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryCurbsideTierEngine(flagsValue *flags.Registry) *PrimaryCurbsideTierEngine {
	return &PrimaryCurbsideTierEngine{
		Steps: []PrimaryCurbsideTierStep{
			&CapPrimaryCurbsideTierAdjuster{Cap: 8497.0},
			&LabelPrimaryCurbsideTierAdjuster{Factors: map[string]float64{"south": 1.22, "retail": 0.84}},
			&FlaggedPrimaryCurbsideTierAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-curbside-tier-batched",
				Percent: -2.1,
			},
			&TieredPrimaryCurbsideTierAdjuster{
				Bounds: []float64{3290.0, 5363.0, 7113.0, 8155.0},
				Rates:  []float64{0.87, 0.86, 0.92, 1.04},
			},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 43881.6,
	}
}

// PrimaryCurbsideTierCoordinator moves primary curbside tiers through their life cycle and keeps a journal of
// what it did.
type PrimaryCurbsideTierCoordinator struct {
	Store     PrimaryCurbsideTierStore
	Validator *PrimaryCurbsideTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryCurbsideTierEngine
}

func (p *PrimaryCurbsideTierCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryCurbsideTierCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary curbside tier %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryCurbsideTierStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PrimaryCurbsideTierCoordinator) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary curbside tier %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryCurbsideTierStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PrimaryCurbsideTierCoordinator) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary curbside tier %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryCurbsideTierCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPrimaryCurbsideTierCoordinator(store PrimaryCurbsideTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *PrimaryCurbsideTierCoordinator {
	return &PrimaryCurbsideTierCoordinator{
		Store:     store,
		Validator: DefaultPrimaryCurbsideTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryCurbsideTierEngine(flagsValue),
	}
}

// ProbePrimaryCurbsideTier runs the default retry policy against a probe that succeeds late.
func ProbePrimaryCurbsideTier() int {
	policy := retry.DefaultPolicy("primary-curbside-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PrimaryCurbsideTierBudgetFit counts how many amounts fit in a budget of 41173.0, in order.
func PrimaryCurbsideTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41173.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryCurbsideTierBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PrimaryCurbsideTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
