package churndraft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnPolicyRule is a rule a churn policy must pass. Check returns its problems, or none.
type ChurnPolicyRule interface {
	Check(item *ChurnPolicy) []string
}

type ChurnPolicyCodeLengthRule struct {
	MaxLength int
}

var _ ChurnPolicyRule = (*ChurnPolicyCodeLengthRule)(nil)

func (c *ChurnPolicyCodeLengthRule) Check(item *ChurnPolicy) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnPolicyRequiredPromoCodeRule struct {
	Message string
}

var _ ChurnPolicyRule = (*ChurnPolicyRequiredPromoCodeRule)(nil)

func (c *ChurnPolicyRequiredPromoCodeRule) Check(item *ChurnPolicy) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnPolicyRequiredNameRule struct {
	Message string
}

var _ ChurnPolicyRule = (*ChurnPolicyRequiredNameRule)(nil)

func (c *ChurnPolicyRequiredNameRule) Check(item *ChurnPolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnPolicyUnitLengthRule struct {
	MaxLength int
}

var _ ChurnPolicyRule = (*ChurnPolicyUnitLengthRule)(nil)

func (c *ChurnPolicyUnitLengthRule) Check(item *ChurnPolicy) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnPolicyCodePrefixRule struct {
	Prefix string
}

var _ ChurnPolicyRule = (*ChurnPolicyCodePrefixRule)(nil)

func (c *ChurnPolicyCodePrefixRule) Check(item *ChurnPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ChurnPolicyValidator runs every rule of a churn policy.
type ChurnPolicyValidator struct {
	Rules []ChurnPolicyRule
}

func (c *ChurnPolicyValidator) Validate(item *ChurnPolicy) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnPolicyValidator) RequireValid(item *ChurnPolicy) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnPolicyValidator) ValidateAll(items []*ChurnPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnPolicyValidator() *ChurnPolicyValidator {
	return &ChurnPolicyValidator{
		Rules: []ChurnPolicyRule{
			&ChurnPolicyCodeLengthRule{MaxLength: 120},
			&ChurnPolicyRequiredPromoCodeRule{Message: "churn policy needs a value"},
			&ChurnPolicyRequiredNameRule{Message: "churn policy needs this field"},
			&ChurnPolicyUnitLengthRule{MaxLength: 32},
			&ChurnPolicyCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// ChurnPolicyStore keeps churn policies by code.
type ChurnPolicyStore interface {
	Find(code string) (*ChurnPolicy, bool)
	Save(item *ChurnPolicy)
	Remove(code string) bool
	List() []*ChurnPolicy
}

// MemoryChurnPolicyStore keeps records in memory, in the order they were first saved.
type MemoryChurnPolicyStore struct {
	Items map[string]*ChurnPolicy
	Order []string
}

var _ ChurnPolicyStore = (*MemoryChurnPolicyStore)(nil)

func (m *MemoryChurnPolicyStore) Find(code string) (*ChurnPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnPolicyStore) Save(item *ChurnPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnPolicyStore) Remove(code string) bool {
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

func (m *MemoryChurnPolicyStore) List() []*ChurnPolicy {
	out := []*ChurnPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnPolicyStore() ChurnPolicyStore {
	return &MemoryChurnPolicyStore{Items: map[string]*ChurnPolicy{}, Order: []string{}}
}

// CachedChurnPolicyStore serves reads from a short-lived cache in front of another store.
type CachedChurnPolicyStore struct {
	Inner  ChurnPolicyStore
	Cache  *cache.TTLCache[*ChurnPolicy]
	Hits   int
	Misses int
}

var _ ChurnPolicyStore = (*CachedChurnPolicyStore)(nil)

func (c *CachedChurnPolicyStore) Find(code string) (*ChurnPolicy, bool) {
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

func (c *CachedChurnPolicyStore) Save(item *ChurnPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnPolicyStore) List() []*ChurnPolicy {
	return c.Inner.List()
}

func NewCachedChurnPolicyStore(inner ChurnPolicyStore, ttl int, clockValue clock.Clock) ChurnPolicyStore {
	return &CachedChurnPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnPolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnPolicyQuery selects churn policies. Empty fields match all.
type ChurnPolicyQuery struct {
	Unit         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *ChurnPolicyQuery) Matches(item *ChurnPolicy) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnPolicyQuery) Apply(items []*ChurnPolicy) []*ChurnPolicy {
	matched := collections.Filter(items, func(candidate *ChurnPolicy) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnPolicies(store ChurnPolicyStore, query *ChurnPolicyQuery) []*ChurnPolicy {
	return query.Apply(store.List())
}

// ChurnPolicyAdjuster is one step of the churn policy calculation.
type ChurnPolicyAdjuster interface {
	Describe() string
	Adjust(item *ChurnPolicy, value float64) float64
}

type ChurnPolicyUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ChurnPolicyAdjuster = (*ChurnPolicyUpdatedAtOffsetAdjuster)(nil)

func (c *ChurnPolicyUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", c.Weight)
}

func (c *ChurnPolicyUpdatedAtOffsetAdjuster) Adjust(item *ChurnPolicy, value float64) float64 {
	return value + float64(item.UpdatedAt)*c.Weight
}

type FlaggedChurnPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnPolicyAdjuster = (*FlaggedChurnPolicyAdjuster)(nil)

func (f *FlaggedChurnPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnPolicyAdjuster) Adjust(item *ChurnPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type UnitChurnPolicyAdjuster struct {
	Factors map[string]float64
}

var _ ChurnPolicyAdjuster = (*UnitChurnPolicyAdjuster)(nil)

func (u *UnitChurnPolicyAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitChurnPolicyAdjuster) Adjust(item *ChurnPolicy, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentChurnPolicyAdjuster struct {
	Percent float64
}

var _ ChurnPolicyAdjuster = (*PercentChurnPolicyAdjuster)(nil)

func (p *PercentChurnPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnPolicyAdjuster) Adjust(item *ChurnPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingChurnPolicyAdjuster struct {
	Step float64
}

var _ ChurnPolicyAdjuster = (*RoundingChurnPolicyAdjuster)(nil)

func (r *RoundingChurnPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnPolicyAdjuster) Adjust(item *ChurnPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ChurnPolicyEngine runs the churn policy steps in order and keeps a trace of each.
type ChurnPolicyEngine struct {
	Steps   []ChurnPolicyAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnPolicyEngine) Run(item *ChurnPolicy) float64 {
	current := item.WeightedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnPolicyEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnPolicyEngine) EvaluateAll(items []*ChurnPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChurnPolicyEngine(flagsValue *flags.Registry) *ChurnPolicyEngine {
	return &ChurnPolicyEngine{
		Steps: []ChurnPolicyAdjuster{
			&ChurnPolicyUpdatedAtOffsetAdjuster{Weight: 0.18},
			&FlaggedChurnPolicyAdjuster{Flags: flagsValue, Flag: "churn-policy-global", Percent: -3.4},
			&UnitChurnPolicyAdjuster{Factors: map[string]float64{"north": 0.85, "west": 1.19, "retail": 1.08}},
			&PercentChurnPolicyAdjuster{Percent: -19.6},
			&RoundingChurnPolicyAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 36322.2,
	}
}

// ChurnPolicyView how screens and exports show a churn policy.
type ChurnPolicyView struct {
	Code          string
	Name          string
	PromoCode     string
	Unit          string
	Limit         string
	UpdatedAtText string
	StatusLabel   string
}

func ToChurnPolicyView(item *ChurnPolicy) *ChurnPolicyView {
	return &ChurnPolicyView{
		Code:          text.Truncate(item.Code, 80),
		Name:          text.Truncate(item.Name, 120),
		PromoCode:     item.PromoCode,
		Unit:          item.Unit,
		Limit:         strconv.Itoa(item.Limit),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChurnPolicyViews(items []*ChurnPolicy) []*ChurnPolicyView {
	views := []*ChurnPolicyView{}
	for _, item := range items {
		views = append(views, ToChurnPolicyView(item))
	}
	return views
}

func SumChurnPolicyView(view *ChurnPolicyView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedLimit) + float64(parsedUpdatedAt), nil
}

// ProbeChurnPolicy runs the default retry policy against a probe that succeeds late.
func ProbeChurnPolicy() int {
	policy := retry.DefaultPolicy("churn-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChurnPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
