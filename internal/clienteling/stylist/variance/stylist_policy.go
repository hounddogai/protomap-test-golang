package variance

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistPolicyRule is a rule a stylist policy must pass. Check returns its problems, or none.
type StylistPolicyRule interface {
	Check(item *StylistPolicy) []string
}

type StylistPolicyAllowedRegionRule struct {
	Allowed []string
}

var _ StylistPolicyRule = (*StylistPolicyAllowedRegionRule)(nil)

func (s *StylistPolicyAllowedRegionRule) Check(item *StylistPolicy) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is unknown", item.Region)}
	}
	return []string{}
}

type StylistPolicyRegionLengthRule struct {
	MaxLength int
}

var _ StylistPolicyRule = (*StylistPolicyRegionLengthRule)(nil)

func (s *StylistPolicyRegionLengthRule) Check(item *StylistPolicy) []string {
	size := len(item.Region)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistPolicyRequiredDescriptionRule struct {
	Message string
}

var _ StylistPolicyRule = (*StylistPolicyRequiredDescriptionRule)(nil)

func (s *StylistPolicyRequiredDescriptionRule) Check(item *StylistPolicy) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistPolicyMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ StylistPolicyRule = (*StylistPolicyMaximumRangeRule)(nil)

func (s *StylistPolicyMaximumRangeRule) Check(item *StylistPolicy) []string {
	value := item.Maximum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, s.Max))
	}
	return problems
}

// StylistPolicyValidator runs every rule of a stylist policy.
type StylistPolicyValidator struct {
	Rules []StylistPolicyRule
}

func (s *StylistPolicyValidator) Validate(item *StylistPolicy) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistPolicyValidator) RequireValid(item *StylistPolicy) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistPolicyValidator) ValidateAll(items []*StylistPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistPolicyValidator() *StylistPolicyValidator {
	return &StylistPolicyValidator{
		Rules: []StylistPolicyRule{
			&StylistPolicyAllowedRegionRule{Allowed: []string{"strict"}},
			&StylistPolicyRegionLengthRule{MaxLength: 86400},
			&StylistPolicyRequiredDescriptionRule{Message: "stylist policy needs this field"},
			&StylistPolicyMaximumRangeRule{Min: 0.2, Max: 1347.6},
		},
	}
}

// StylistPolicyStore keeps stylist policies by code.
type StylistPolicyStore interface {
	Find(code string) (*StylistPolicy, bool)
	Save(item *StylistPolicy)
	Remove(code string) bool
	List() []*StylistPolicy
}

// MemoryStylistPolicyStore keeps records in memory, in the order they were first saved.
type MemoryStylistPolicyStore struct {
	Items map[string]*StylistPolicy
	Order []string
}

var _ StylistPolicyStore = (*MemoryStylistPolicyStore)(nil)

func (m *MemoryStylistPolicyStore) Find(code string) (*StylistPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistPolicyStore) Save(item *StylistPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistPolicyStore) Remove(code string) bool {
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

func (m *MemoryStylistPolicyStore) List() []*StylistPolicy {
	out := []*StylistPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistPolicyStore() StylistPolicyStore {
	return &MemoryStylistPolicyStore{Items: map[string]*StylistPolicy{}, Order: []string{}}
}

// CachedStylistPolicyStore serves reads from a short-lived cache in front of another store.
type CachedStylistPolicyStore struct {
	Inner  StylistPolicyStore
	Cache  *cache.TTLCache[*StylistPolicy]
	Hits   int
	Misses int
}

var _ StylistPolicyStore = (*CachedStylistPolicyStore)(nil)

func (c *CachedStylistPolicyStore) Find(code string) (*StylistPolicy, bool) {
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

func (c *CachedStylistPolicyStore) Save(item *StylistPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistPolicyStore) List() []*StylistPolicy {
	return c.Inner.List()
}

func NewCachedStylistPolicyStore(inner StylistPolicyStore, ttl int, clockValue clock.Clock) StylistPolicyStore {
	return &CachedStylistPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistPolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistPolicyQuery selects stylist policies. Empty fields match all.
type StylistPolicyQuery struct {
	Region        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (s *StylistPolicyQuery) Matches(item *StylistPolicy) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.FloorValue < s.MinFloorValue {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistPolicyQuery) Apply(items []*StylistPolicy) []*StylistPolicy {
	matched := collections.Filter(items, func(candidate *StylistPolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistPolicies(store StylistPolicyStore, query *StylistPolicyQuery) []*StylistPolicy {
	return query.Apply(store.List())
}

// StylistPolicyStep is one step of the stylist policy calculation.
type StylistPolicyStep interface {
	Describe() string
	Adjust(item *StylistPolicy, value float64) float64
}

type TieredStylistPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistPolicyStep = (*TieredStylistPolicyAdjuster)(nil)

func (tspa *TieredStylistPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredStylistPolicyAdjuster) Adjust(item *StylistPolicy, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

type MinimumStylistPolicyAdjuster struct {
	Minimum float64
}

var _ StylistPolicyStep = (*MinimumStylistPolicyAdjuster)(nil)

func (m *MinimumStylistPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistPolicyAdjuster) Adjust(item *StylistPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionStylistPolicyAdjuster struct {
	Factors map[string]float64
}

var _ StylistPolicyStep = (*RegionStylistPolicyAdjuster)(nil)

func (r *RegionStylistPolicyAdjuster) Describe() string {
	return "by region"
}

func (r *RegionStylistPolicyAdjuster) Adjust(item *StylistPolicy, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type StylistPolicyFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ StylistPolicyStep = (*StylistPolicyFloorValueOffsetAdjuster)(nil)

func (s *StylistPolicyFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", s.Weight)
}

func (s *StylistPolicyFloorValueOffsetAdjuster) Adjust(item *StylistPolicy, value float64) float64 {
	return value + item.FloorValue*s.Weight
}

type PercentStylistPolicyAdjuster struct {
	Percent float64
}

var _ StylistPolicyStep = (*PercentStylistPolicyAdjuster)(nil)

func (p *PercentStylistPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistPolicyAdjuster) Adjust(item *StylistPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// StylistPolicyEngine runs the stylist policy steps in order and keeps a trace of each.
type StylistPolicyEngine struct {
	Steps   []StylistPolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistPolicyEngine) Evaluate(item *StylistPolicy) float64 {
	current := item.EffectiveExposure()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StylistPolicyEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistPolicyEngine) EvaluateAll(items []*StylistPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistPolicyEngine() *StylistPolicyEngine {
	return &StylistPolicyEngine{
		Steps: []StylistPolicyStep{
			&TieredStylistPolicyAdjuster{Bounds: []float64{2797.0, 3255.0}, Rates: []float64{1.05, 0.99}},
			&MinimumStylistPolicyAdjuster{Minimum: 44.1},
			&RegionStylistPolicyAdjuster{
				Factors: map[string]float64{"north": 0.99, "south": 1.38, "west": 0.73},
			},
			&StylistPolicyFloorValueOffsetAdjuster{Weight: 1.29},
			&PercentStylistPolicyAdjuster{Percent: 22.1},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 32517.7,
	}
}

// StylistPolicyReport totals of stylist policies by region.
type StylistPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistPolicyReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStylistPolicyReport(title string, items []*StylistPolicy, clockValue clock.Clock) *StylistPolicyReport {
	groups := collections.GroupBy(items, func(entry *StylistPolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistPolicy) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeStylistPolicyCode puts a stylist policy code in its canonical SP- form.
func NormalizeStylistPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SP-") {
		return clean
	}
	return fmt.Sprintf("SP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeStylistPolicy runs the default retry policy against a probe that succeeds late.
func ProbeStylistPolicy() int {
	policy := retry.DefaultPolicy("stylist-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// StylistPolicyBudgetFit counts how many amounts fit in a budget of 44903.0, in order.
func StylistPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44903.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
