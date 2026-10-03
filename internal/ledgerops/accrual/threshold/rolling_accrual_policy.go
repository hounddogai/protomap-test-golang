package threshold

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

// RollingAccrualPolicyRule is a rule a rolling accrual policy must pass. Check returns its problems, or none.
type RollingAccrualPolicyRule interface {
	Check(item *RollingAccrualPolicy) []string
}

type RollingAccrualPolicyCodePrefixRule struct {
	Prefix string
}

var _ RollingAccrualPolicyRule = (*RollingAccrualPolicyCodePrefixRule)(nil)

func (r *RollingAccrualPolicyCodePrefixRule) Check(item *RollingAccrualPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingAccrualPolicyPromoCodeLengthRule struct {
	MaxLength int
}

var _ RollingAccrualPolicyRule = (*RollingAccrualPolicyPromoCodeLengthRule)(nil)

func (r *RollingAccrualPolicyPromoCodeLengthRule) Check(item *RollingAccrualPolicy) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingAccrualPolicyAllowedTitleRule struct {
	Allowed []string
}

var _ RollingAccrualPolicyRule = (*RollingAccrualPolicyAllowedTitleRule)(nil)

func (r *RollingAccrualPolicyAllowedTitleRule) Check(item *RollingAccrualPolicy) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

// RollingAccrualPolicyValidator runs every rule of a rolling accrual policy.
type RollingAccrualPolicyValidator struct {
	Rules []RollingAccrualPolicyRule
}

func (r *RollingAccrualPolicyValidator) Validate(item *RollingAccrualPolicy) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingAccrualPolicyValidator) RequireValid(item *RollingAccrualPolicy) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingAccrualPolicyValidator) ValidateAll(items []*RollingAccrualPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingAccrualPolicyValidator() *RollingAccrualPolicyValidator {
	return &RollingAccrualPolicyValidator{
		Rules: []RollingAccrualPolicyRule{
			&RollingAccrualPolicyCodePrefixRule{Prefix: "Q"},
			&RollingAccrualPolicyPromoCodeLengthRule{MaxLength: 120},
			&RollingAccrualPolicyAllowedTitleRule{Allowed: []string{"seasonal", "primary"}},
		},
	}
}

// RollingAccrualPolicyStore keeps rolling accrual policies by code.
type RollingAccrualPolicyStore interface {
	Find(code string) (*RollingAccrualPolicy, bool)
	Save(item *RollingAccrualPolicy)
	Remove(code string) bool
	List() []*RollingAccrualPolicy
}

// MemoryRollingAccrualPolicyStore keeps records in memory, in the order they were first saved.
type MemoryRollingAccrualPolicyStore struct {
	Items map[string]*RollingAccrualPolicy
	Order []string
}

var _ RollingAccrualPolicyStore = (*MemoryRollingAccrualPolicyStore)(nil)

func (m *MemoryRollingAccrualPolicyStore) Find(code string) (*RollingAccrualPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingAccrualPolicyStore) Save(item *RollingAccrualPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingAccrualPolicyStore) Remove(code string) bool {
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

func (m *MemoryRollingAccrualPolicyStore) List() []*RollingAccrualPolicy {
	out := []*RollingAccrualPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingAccrualPolicyStore() RollingAccrualPolicyStore {
	return &MemoryRollingAccrualPolicyStore{Items: map[string]*RollingAccrualPolicy{}, Order: []string{}}
}

// CachedRollingAccrualPolicyStore serves reads from a short-lived cache in front of another store.
type CachedRollingAccrualPolicyStore struct {
	Inner  RollingAccrualPolicyStore
	Cache  *cache.TTLCache[*RollingAccrualPolicy]
	Hits   int
	Misses int
}

var _ RollingAccrualPolicyStore = (*CachedRollingAccrualPolicyStore)(nil)

func (c *CachedRollingAccrualPolicyStore) Find(code string) (*RollingAccrualPolicy, bool) {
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

func (c *CachedRollingAccrualPolicyStore) Save(item *RollingAccrualPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingAccrualPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingAccrualPolicyStore) List() []*RollingAccrualPolicy {
	return c.Inner.List()
}

func NewCachedRollingAccrualPolicyStore(inner RollingAccrualPolicyStore, ttl int, clockValue clock.Clock) RollingAccrualPolicyStore {
	return &CachedRollingAccrualPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingAccrualPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingAccrualPolicyQuery selects rolling accrual policies. Empty fields match all.
type RollingAccrualPolicyQuery struct {
	Category     string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (r *RollingAccrualPolicyQuery) Matches(item *RollingAccrualPolicy) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.UnitPrice < r.MinUnitPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingAccrualPolicyQuery) Apply(items []*RollingAccrualPolicy) []*RollingAccrualPolicy {
	matched := collections.Filter(items, func(candidate *RollingAccrualPolicy) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingAccrualPolicies(store RollingAccrualPolicyStore, query *RollingAccrualPolicyQuery) []*RollingAccrualPolicy {
	return query.Apply(store.List())
}

// RollingAccrualPolicyStep is one step of the rolling accrual policy calculation.
type RollingAccrualPolicyStep interface {
	Describe() string
	Adjust(item *RollingAccrualPolicy, value float64) float64
}

type FlaggedRollingAccrualPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingAccrualPolicyStep = (*FlaggedRollingAccrualPolicyAdjuster)(nil)

func (f *FlaggedRollingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingAccrualPolicyAdjuster) Adjust(item *RollingAccrualPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRollingAccrualPolicyAdjuster struct {
	Cap float64
}

var _ RollingAccrualPolicyStep = (*CapRollingAccrualPolicyAdjuster)(nil)

func (c *CapRollingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingAccrualPolicyAdjuster) Adjust(item *RollingAccrualPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRollingAccrualPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingAccrualPolicyStep = (*TieredRollingAccrualPolicyAdjuster)(nil)

func (trapa *TieredRollingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trapa.Bounds))
}

func (trapa *TieredRollingAccrualPolicyAdjuster) Adjust(item *RollingAccrualPolicy, value float64) float64 {
	for index := range len(trapa.Bounds) {
		if value <= trapa.Bounds[index] && index < len(trapa.Rates) {
			return value * trapa.Rates[index]
		}
	}
	return value
}

type MinimumRollingAccrualPolicyAdjuster struct {
	Minimum float64
}

var _ RollingAccrualPolicyStep = (*MinimumRollingAccrualPolicyAdjuster)(nil)

func (m *MinimumRollingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingAccrualPolicyAdjuster) Adjust(item *RollingAccrualPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RollingAccrualPolicyExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ RollingAccrualPolicyStep = (*RollingAccrualPolicyExpiresAtOffsetAdjuster)(nil)

func (r *RollingAccrualPolicyExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", r.Weight)
}

func (r *RollingAccrualPolicyExpiresAtOffsetAdjuster) Adjust(item *RollingAccrualPolicy, value float64) float64 {
	return value + float64(item.ExpiresAt)*r.Weight
}

type RoundingRollingAccrualPolicyAdjuster struct {
	Step float64
}

var _ RollingAccrualPolicyStep = (*RoundingRollingAccrualPolicyAdjuster)(nil)

func (r *RoundingRollingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingAccrualPolicyAdjuster) Adjust(item *RollingAccrualPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RollingAccrualPolicyEngine runs the rolling accrual policy steps in order and keeps a trace of each.
type RollingAccrualPolicyEngine struct {
	Steps   []RollingAccrualPolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingAccrualPolicyEngine) Price(item *RollingAccrualPolicy) float64 {
	current := item.EffectiveValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingAccrualPolicyEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingAccrualPolicyEngine) EvaluateAll(items []*RollingAccrualPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingAccrualPolicyEngine(flagsValue *flags.Registry) *RollingAccrualPolicyEngine {
	return &RollingAccrualPolicyEngine{
		Steps: []RollingAccrualPolicyStep{
			&FlaggedRollingAccrualPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-accrual-policy-lenient",
				Percent: -1.1,
			},
			&CapRollingAccrualPolicyAdjuster{Cap: 47659.0},
			&TieredRollingAccrualPolicyAdjuster{Bounds: []float64{4743.0, 6315.0}, Rates: []float64{1.09, 1.2}},
			&MinimumRollingAccrualPolicyAdjuster{Minimum: 49.7},
			&RollingAccrualPolicyExpiresAtOffsetAdjuster{Weight: 0.51},
			&RoundingRollingAccrualPolicyAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 39023.0,
	}
}

// RollingAccrualPolicyWorkflow moves rolling accrual policies through their life cycle and keeps a journal of
// what it did.
type RollingAccrualPolicyWorkflow struct {
	Store     RollingAccrualPolicyStore
	Validator *RollingAccrualPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingAccrualPolicyEngine
}

func (r *RollingAccrualPolicyWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingAccrualPolicyWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling accrual policy %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingAccrualPolicyStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RollingAccrualPolicyWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling accrual policy %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingAccrualPolicyStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RollingAccrualPolicyWorkflow) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling accrual policy %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingAccrualPolicyWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingAccrualPolicyWorkflow(store RollingAccrualPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *RollingAccrualPolicyWorkflow {
	return &RollingAccrualPolicyWorkflow{
		Store:     store,
		Validator: DefaultRollingAccrualPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingAccrualPolicyEngine(flagsValue),
	}
}

func MergeRollingAccrualPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingAccrualPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// RollingAccrualPolicyBudgetFit counts how many amounts fit in a budget of 60108.0, in order.
func RollingAccrualPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60108.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
