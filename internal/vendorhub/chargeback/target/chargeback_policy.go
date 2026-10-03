package target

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

// ChargebackPolicyRule is a rule a chargeback policy must pass. Check returns its problems, or none.
type ChargebackPolicyRule interface {
	Check(item *ChargebackPolicy) []string
}

type ChargebackPolicySummaryLengthRule struct {
	MaxLength int
}

var _ ChargebackPolicyRule = (*ChargebackPolicySummaryLengthRule)(nil)

func (c *ChargebackPolicySummaryLengthRule) Check(item *ChargebackPolicy) []string {
	size := len(item.Summary)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackPolicyCodePrefixRule struct {
	Prefix string
}

var _ ChargebackPolicyRule = (*ChargebackPolicyCodePrefixRule)(nil)

func (c *ChargebackPolicyCodePrefixRule) Check(item *ChargebackPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackPolicyTitleLengthRule struct {
	MaxLength int
}

var _ ChargebackPolicyRule = (*ChargebackPolicyTitleLengthRule)(nil)

func (c *ChargebackPolicyTitleLengthRule) Check(item *ChargebackPolicy) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackPolicyRequiredTitleRule struct {
	Message string
}

var _ ChargebackPolicyRule = (*ChargebackPolicyRequiredTitleRule)(nil)

func (c *ChargebackPolicyRequiredTitleRule) Check(item *ChargebackPolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackPolicyMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackPolicyRule = (*ChargebackPolicyMarginRateRangeRule)(nil)

func (c *ChargebackPolicyMarginRateRangeRule) Check(item *ChargebackPolicy) []string {
	value := item.MarginRate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ChargebackPolicyValidator runs every rule of a chargeback policy.
type ChargebackPolicyValidator struct {
	Rules []ChargebackPolicyRule
}

func (c *ChargebackPolicyValidator) Validate(item *ChargebackPolicy) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackPolicyValidator) RequireValid(item *ChargebackPolicy) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackPolicyValidator) ValidateAll(items []*ChargebackPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackPolicyValidator() *ChargebackPolicyValidator {
	return &ChargebackPolicyValidator{
		Rules: []ChargebackPolicyRule{
			&ChargebackPolicySummaryLengthRule{MaxLength: 16},
			&ChargebackPolicyCodePrefixRule{Prefix: "OPS"},
			&ChargebackPolicyTitleLengthRule{MaxLength: 32},
			&ChargebackPolicyRequiredTitleRule{Message: "chargeback policy needs this field"},
			&ChargebackPolicyMarginRateRangeRule{Min: 10.0, Max: 547.1},
		},
	}
}

// ChargebackPolicyStore keeps chargeback policies by code.
type ChargebackPolicyStore interface {
	Find(code string) (*ChargebackPolicy, bool)
	Save(item *ChargebackPolicy)
	Remove(code string) bool
	List() []*ChargebackPolicy
}

// MemoryChargebackPolicyStore keeps records in memory, in the order they were first saved.
type MemoryChargebackPolicyStore struct {
	Items map[string]*ChargebackPolicy
	Order []string
}

var _ ChargebackPolicyStore = (*MemoryChargebackPolicyStore)(nil)

func (m *MemoryChargebackPolicyStore) Find(code string) (*ChargebackPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackPolicyStore) Save(item *ChargebackPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackPolicyStore) Remove(code string) bool {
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

func (m *MemoryChargebackPolicyStore) List() []*ChargebackPolicy {
	out := []*ChargebackPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackPolicyStore() ChargebackPolicyStore {
	return &MemoryChargebackPolicyStore{Items: map[string]*ChargebackPolicy{}, Order: []string{}}
}

// CachedChargebackPolicyStore serves reads from a short-lived cache in front of another store.
type CachedChargebackPolicyStore struct {
	Inner  ChargebackPolicyStore
	Cache  *cache.TTLCache[*ChargebackPolicy]
	Hits   int
	Misses int
}

var _ ChargebackPolicyStore = (*CachedChargebackPolicyStore)(nil)

func (c *CachedChargebackPolicyStore) Find(code string) (*ChargebackPolicy, bool) {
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

func (c *CachedChargebackPolicyStore) Save(item *ChargebackPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackPolicyStore) List() []*ChargebackPolicy {
	return c.Inner.List()
}

func NewCachedChargebackPolicyStore(inner ChargebackPolicyStore, ttl int, clockValue clock.Clock) ChargebackPolicyStore {
	return &CachedChargebackPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackPolicyQuery selects chargeback policies. Empty fields match all.
type ChargebackPolicyQuery struct {
	Title         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (c *ChargebackPolicyQuery) Matches(item *ChargebackPolicy) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.MarginRate < c.MinMarginRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackPolicyQuery) Apply(items []*ChargebackPolicy) []*ChargebackPolicy {
	matched := collections.Filter(items, func(candidate *ChargebackPolicy) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackPolicies(store ChargebackPolicyStore, query *ChargebackPolicyQuery) []*ChargebackPolicy {
	return query.Apply(store.List())
}

// ChargebackPolicyAdjuster is one step of the chargeback policy calculation.
type ChargebackPolicyAdjuster interface {
	Describe() string
	Adjust(item *ChargebackPolicy, value float64) float64
}

type MinimumChargebackPolicyAdjuster struct {
	Minimum float64
}

var _ ChargebackPolicyAdjuster = (*MinimumChargebackPolicyAdjuster)(nil)

func (m *MinimumChargebackPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackPolicyAdjuster) Adjust(item *ChargebackPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChargebackPolicyCeilingOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackPolicyAdjuster = (*ChargebackPolicyCeilingOffsetAdjuster)(nil)

func (c *ChargebackPolicyCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", c.Weight)
}

func (c *ChargebackPolicyCeilingOffsetAdjuster) Adjust(item *ChargebackPolicy, value float64) float64 {
	return value + item.Ceiling*c.Weight
}

type FlaggedChargebackPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackPolicyAdjuster = (*FlaggedChargebackPolicyAdjuster)(nil)

func (f *FlaggedChargebackPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackPolicyAdjuster) Adjust(item *ChargebackPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ChargebackPolicyEngine runs the chargeback policy steps in order and keeps a trace of each.
type ChargebackPolicyEngine struct {
	Steps   []ChargebackPolicyAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackPolicyEngine) Compute(item *ChargebackPolicy) float64 {
	current := item.NetExposure()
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

func (c *ChargebackPolicyEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackPolicyEngine) EvaluateAll(items []*ChargebackPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChargebackPolicyEngine(flagsValue *flags.Registry) *ChargebackPolicyEngine {
	return &ChargebackPolicyEngine{
		Steps: []ChargebackPolicyAdjuster{
			&MinimumChargebackPolicyAdjuster{Minimum: 24.4},
			&ChargebackPolicyCeilingOffsetAdjuster{Weight: 1.92},
			&FlaggedChargebackPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-policy-seasonal",
				Percent: -0.6,
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 22528.0,
	}
}

// ProbeChargebackPolicy runs the default retry policy against a probe that succeeds late.
func ProbeChargebackPolicy() int {
	policy := retry.DefaultPolicy("chargeback-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ChargebackPolicyBudgetFit counts how many amounts fit in a budget of 47461.0, in order.
func ChargebackPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47461.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeChargebackPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ChargebackPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
