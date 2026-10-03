package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketPlanStatus where a basket plan is in its life cycle.
type BasketPlanStatus string

const (
	BasketPlanStatusProposed  BasketPlanStatus = "proposed"
	BasketPlanStatusApproved  BasketPlanStatus = "approved"
	BasketPlanStatusRejected  BasketPlanStatus = "rejected"
	BasketPlanStatusWithdrawn BasketPlanStatus = "withdrawn"
)

// BasketPlan is one basket plan, with what the planners need to act on it.
type BasketPlan struct {
	Code     string
	Name     string
	Discount float64
	Summary  string
	Rate     float64
	Status   BasketPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketPlan) IsTerminal() bool {
	switch b.Status {
	case BasketPlanStatusWithdrawn:
		return true
	}
	return false
}

func (b *BasketPlan) CanMoveTo(next BasketPlanStatus) bool {
	switch b.Status {
	case BasketPlanStatusProposed:
		return next == BasketPlanStatusRejected || next == BasketPlanStatusWithdrawn
	case BasketPlanStatusApproved:
		return next == BasketPlanStatusRejected || next == BasketPlanStatusWithdrawn
	case BasketPlanStatusRejected:
		switch next {
		case BasketPlanStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (b *BasketPlan) MoveTo(next BasketPlanStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket plan %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketPlan) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Name)
}

func (b *BasketPlan) WeightedValue() float64 {
	return math.Round((b.Discount+b.Rate)*100) / 100
}

func (b *BasketPlan) Copy() *BasketPlan {
	return &BasketPlan{
		Code:     b.Code,
		Name:     b.Name,
		Discount: b.Discount,
		Summary:  b.Summary,
		Rate:     b.Rate,
		Status:   b.Status,
	}
}

func (b *BasketPlan) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketPlan starts a basket plan in status proposed.
func NewBasketPlan(code string, name string) *BasketPlan {
	return &BasketPlan{
		Code:     code,
		Name:     name,
		Discount: 0.0,
		Summary:  "",
		Rate:     0.0,
		Status:   BasketPlanStatusProposed,
	}
}

// BasketPlanRule is a rule a basket plan must pass. Check returns its problems, or none.
type BasketPlanRule interface {
	Check(item *BasketPlan) []string
}

type BasketPlanDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ BasketPlanRule = (*BasketPlanDiscountRangeRule)(nil)

func (b *BasketPlanDiscountRangeRule) Check(item *BasketPlan) []string {
	value := item.Discount
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketPlanNameLengthRule struct {
	MaxLength int
}

var _ BasketPlanRule = (*BasketPlanNameLengthRule)(nil)

func (b *BasketPlanNameLengthRule) Check(item *BasketPlan) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketPlanAllowedNameRule struct {
	Allowed []string
}

var _ BasketPlanRule = (*BasketPlanAllowedNameRule)(nil)

func (b *BasketPlanAllowedNameRule) Check(item *BasketPlan) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type BasketPlanCodePrefixRule struct {
	Prefix string
}

var _ BasketPlanRule = (*BasketPlanCodePrefixRule)(nil)

func (b *BasketPlanCodePrefixRule) Check(item *BasketPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketPlanCodeLengthRule struct {
	MaxLength int
}

var _ BasketPlanRule = (*BasketPlanCodeLengthRule)(nil)

func (b *BasketPlanCodeLengthRule) Check(item *BasketPlan) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketPlanRateRangeRule struct {
	Min float64
	Max float64
}

var _ BasketPlanRule = (*BasketPlanRateRangeRule)(nil)

func (b *BasketPlanRateRangeRule) Check(item *BasketPlan) []string {
	value := item.Rate
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, b.Max))
	}
	return problems
}

// BasketPlanValidator runs every rule of a basket plan.
type BasketPlanValidator struct {
	Rules []BasketPlanRule
}

func (b *BasketPlanValidator) Validate(item *BasketPlan) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketPlanValidator) RequireValid(item *BasketPlan) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketPlanValidator) ValidateAll(items []*BasketPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketPlanValidator() *BasketPlanValidator {
	return &BasketPlanValidator{
		Rules: []BasketPlanRule{
			&BasketPlanDiscountRangeRule{Min: 6.1, Max: 743.7},
			&BasketPlanNameLengthRule{MaxLength: 80},
			&BasketPlanAllowedNameRule{Allowed: []string{"weighted", "seasonal"}},
			&BasketPlanCodePrefixRule{Prefix: "REF"},
			&BasketPlanCodeLengthRule{MaxLength: 16},
			&BasketPlanRateRangeRule{Min: 1.0, Max: 4897.3},
		},
	}
}

// BasketPlanStore keeps basket plans by code.
type BasketPlanStore interface {
	Find(code string) (*BasketPlan, bool)
	Save(item *BasketPlan)
	Remove(code string) bool
	List() []*BasketPlan
}

// MemoryBasketPlanStore keeps records in memory, in the order they were first saved.
type MemoryBasketPlanStore struct {
	Items map[string]*BasketPlan
	Order []string
}

var _ BasketPlanStore = (*MemoryBasketPlanStore)(nil)

func (m *MemoryBasketPlanStore) Find(code string) (*BasketPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketPlanStore) Save(item *BasketPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketPlanStore) Remove(code string) bool {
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

func (m *MemoryBasketPlanStore) List() []*BasketPlan {
	out := []*BasketPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketPlanStore() BasketPlanStore {
	return &MemoryBasketPlanStore{Items: map[string]*BasketPlan{}, Order: []string{}}
}

// CachedBasketPlanStore serves reads from a short-lived cache in front of another store.
type CachedBasketPlanStore struct {
	Inner  BasketPlanStore
	Cache  *cache.TTLCache[*BasketPlan]
	Hits   int
	Misses int
}

var _ BasketPlanStore = (*CachedBasketPlanStore)(nil)

func (c *CachedBasketPlanStore) Find(code string) (*BasketPlan, bool) {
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

func (c *CachedBasketPlanStore) Save(item *BasketPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketPlanStore) List() []*BasketPlan {
	return c.Inner.List()
}

func NewCachedBasketPlanStore(inner BasketPlanStore, ttl int, clockValue clock.Clock) BasketPlanStore {
	return &CachedBasketPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketPlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketPlanQuery selects basket plans. Empty fields match all.
type BasketPlanQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (b *BasketPlanQuery) Matches(item *BasketPlan) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Rate < b.MinRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketPlanQuery) Apply(items []*BasketPlan) []*BasketPlan {
	matched := collections.Filter(items, func(candidate *BasketPlan) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketPlans(store BasketPlanStore, query *BasketPlanQuery) []*BasketPlan {
	return query.Apply(store.List())
}

// BasketPlanModifier is one step of the basket plan calculation.
type BasketPlanModifier interface {
	Describe() string
	Adjust(item *BasketPlan, value float64) float64
}

type FlaggedBasketPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketPlanModifier = (*FlaggedBasketPlanAdjuster)(nil)

func (f *FlaggedBasketPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketPlanAdjuster) Adjust(item *BasketPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentBasketPlanAdjuster struct {
	Percent float64
}

var _ BasketPlanModifier = (*PercentBasketPlanAdjuster)(nil)

func (p *PercentBasketPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketPlanAdjuster) Adjust(item *BasketPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBasketPlanAdjuster struct {
	Step float64
}

var _ BasketPlanModifier = (*RoundingBasketPlanAdjuster)(nil)

func (r *RoundingBasketPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketPlanAdjuster) Adjust(item *BasketPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumBasketPlanAdjuster struct {
	Minimum float64
}

var _ BasketPlanModifier = (*MinimumBasketPlanAdjuster)(nil)

func (m *MinimumBasketPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketPlanAdjuster) Adjust(item *BasketPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type BasketPlanDiscountOffsetAdjuster struct {
	Weight float64
}

var _ BasketPlanModifier = (*BasketPlanDiscountOffsetAdjuster)(nil)

func (b *BasketPlanDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", b.Weight)
}

func (b *BasketPlanDiscountOffsetAdjuster) Adjust(item *BasketPlan, value float64) float64 {
	return value + item.Discount*b.Weight
}

// BasketPlanEngine runs the basket plan steps in order and keeps a trace of each.
type BasketPlanEngine struct {
	Steps   []BasketPlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketPlanEngine) Compute(item *BasketPlan) float64 {
	current := item.WeightedValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketPlanEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketPlanEngine) EvaluateAll(items []*BasketPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBasketPlanEngine(flagsValue *flags.Registry) *BasketPlanEngine {
	return &BasketPlanEngine{
		Steps: []BasketPlanModifier{
			&FlaggedBasketPlanAdjuster{Flags: flagsValue, Flag: "basket-plan-tiered", Percent: -2.1},
			&PercentBasketPlanAdjuster{Percent: 16.7},
			&RoundingBasketPlanAdjuster{Step: 0.25},
			&MinimumBasketPlanAdjuster{Minimum: 33.7},
			&BasketPlanDiscountOffsetAdjuster{Weight: 1.36},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 93709.9,
	}
}

// BasketPlanManager moves basket plans through their life cycle and keeps a journal of what it did.
type BasketPlanManager struct {
	Store     BasketPlanStore
	Validator *BasketPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketPlanEngine
}

func (b *BasketPlanManager) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketPlanManager) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket plan %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketPlanStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (b *BasketPlanManager) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket plan %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketPlanStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (b *BasketPlanManager) Quote(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket plan %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketPlanManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketPlanManager(store BasketPlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *BasketPlanManager {
	return &BasketPlanManager{
		Store:     store,
		Validator: DefaultBasketPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketPlanEngine(flagsValue),
	}
}

func BasketPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BasketPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func MergeBasketPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
