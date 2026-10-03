package reviewmanifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewPolicyRule is a rule a range review policy must pass. Check returns its problems, or none.
type RangeReviewPolicyRule interface {
	Check(item *RangeReviewPolicy) []string
}

type RangeReviewPolicyChecksumLengthRule struct {
	MaxLength int
}

var _ RangeReviewPolicyRule = (*RangeReviewPolicyChecksumLengthRule)(nil)

func (r *RangeReviewPolicyChecksumLengthRule) Check(item *RangeReviewPolicy) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewPolicyAllowedChecksumRule struct {
	Allowed []string
}

var _ RangeReviewPolicyRule = (*RangeReviewPolicyAllowedChecksumRule)(nil)

func (r *RangeReviewPolicyAllowedChecksumRule) Check(item *RangeReviewPolicy) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is below minimum", item.Checksum)}
	}
	return []string{}
}

type RangeReviewPolicyRequiredTitleRule struct {
	Message string
}

var _ RangeReviewPolicyRule = (*RangeReviewPolicyRequiredTitleRule)(nil)

func (r *RangeReviewPolicyRequiredTitleRule) Check(item *RangeReviewPolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewPolicyCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewPolicyRule = (*RangeReviewPolicyCodeLengthRule)(nil)

func (r *RangeReviewPolicyCodeLengthRule) Check(item *RangeReviewPolicy) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewPolicyThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewPolicyRule = (*RangeReviewPolicyThresholdRangeRule)(nil)

func (r *RangeReviewPolicyThresholdRangeRule) Check(item *RangeReviewPolicy) []string {
	value := item.Threshold
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RangeReviewPolicyValidator runs every rule of a range review policy.
type RangeReviewPolicyValidator struct {
	Rules []RangeReviewPolicyRule
}

func (r *RangeReviewPolicyValidator) Validate(item *RangeReviewPolicy) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewPolicyValidator) RequireValid(item *RangeReviewPolicy) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewPolicyValidator) ValidateAll(items []*RangeReviewPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewPolicyValidator() *RangeReviewPolicyValidator {
	return &RangeReviewPolicyValidator{
		Rules: []RangeReviewPolicyRule{
			&RangeReviewPolicyChecksumLengthRule{MaxLength: 255},
			&RangeReviewPolicyAllowedChecksumRule{Allowed: []string{"rolling", "strict", "primary"}},
			&RangeReviewPolicyRequiredTitleRule{Message: "range review policy needs this field"},
			&RangeReviewPolicyCodeLengthRule{MaxLength: 80},
			&RangeReviewPolicyThresholdRangeRule{Min: 6.3, Max: 2435.5},
		},
	}
}

// RangeReviewPolicyStore keeps range review policies by code.
type RangeReviewPolicyStore interface {
	Find(code string) (*RangeReviewPolicy, bool)
	Save(item *RangeReviewPolicy)
	Remove(code string) bool
	List() []*RangeReviewPolicy
}

// MemoryRangeReviewPolicyStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewPolicyStore struct {
	Items map[string]*RangeReviewPolicy
	Order []string
}

var _ RangeReviewPolicyStore = (*MemoryRangeReviewPolicyStore)(nil)

func (m *MemoryRangeReviewPolicyStore) Find(code string) (*RangeReviewPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewPolicyStore) Save(item *RangeReviewPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewPolicyStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewPolicyStore) List() []*RangeReviewPolicy {
	out := []*RangeReviewPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewPolicyStore() RangeReviewPolicyStore {
	return &MemoryRangeReviewPolicyStore{Items: map[string]*RangeReviewPolicy{}, Order: []string{}}
}

// CachedRangeReviewPolicyStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewPolicyStore struct {
	Inner  RangeReviewPolicyStore
	Cache  *cache.TTLCache[*RangeReviewPolicy]
	Hits   int
	Misses int
}

var _ RangeReviewPolicyStore = (*CachedRangeReviewPolicyStore)(nil)

func (c *CachedRangeReviewPolicyStore) Find(code string) (*RangeReviewPolicy, bool) {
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

func (c *CachedRangeReviewPolicyStore) Save(item *RangeReviewPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewPolicyStore) List() []*RangeReviewPolicy {
	return c.Inner.List()
}

func NewCachedRangeReviewPolicyStore(inner RangeReviewPolicyStore, ttl int, clockValue clock.Clock) RangeReviewPolicyStore {
	return &CachedRangeReviewPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewPolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewPolicyQuery selects range review policies. Empty fields match all.
type RangeReviewPolicyQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (r *RangeReviewPolicyQuery) Matches(item *RangeReviewPolicy) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Threshold < r.MinThreshold {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewPolicyQuery) Apply(items []*RangeReviewPolicy) []*RangeReviewPolicy {
	matched := collections.Filter(items, func(candidate *RangeReviewPolicy) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewPolicies(store RangeReviewPolicyStore, query *RangeReviewPolicyQuery) []*RangeReviewPolicy {
	return query.Apply(store.List())
}

// RangeReviewPolicyFactor is one step of the range review policy calculation.
type RangeReviewPolicyFactor interface {
	Describe() string
	Adjust(item *RangeReviewPolicy, value float64) float64
}

type CapRangeReviewPolicyAdjuster struct {
	Cap float64
}

var _ RangeReviewPolicyFactor = (*CapRangeReviewPolicyAdjuster)(nil)

func (c *CapRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewPolicyAdjuster) Adjust(item *RangeReviewPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRangeReviewPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewPolicyFactor = (*FlaggedRangeReviewPolicyAdjuster)(nil)

func (f *FlaggedRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewPolicyAdjuster) Adjust(item *RangeReviewPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentRangeReviewPolicyAdjuster struct {
	Percent float64
}

var _ RangeReviewPolicyFactor = (*PercentRangeReviewPolicyAdjuster)(nil)

func (p *PercentRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewPolicyAdjuster) Adjust(item *RangeReviewPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRangeReviewPolicyAdjuster struct {
	Step float64
}

var _ RangeReviewPolicyFactor = (*RoundingRangeReviewPolicyAdjuster)(nil)

func (r *RoundingRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewPolicyAdjuster) Adjust(item *RangeReviewPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RangeReviewPolicyEngine runs the range review policy steps in order and keeps a trace of each.
type RangeReviewPolicyEngine struct {
	Steps   []RangeReviewPolicyFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewPolicyEngine) Compute(item *RangeReviewPolicy) float64 {
	current := item.AdjustedValue()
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

func (r *RangeReviewPolicyEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewPolicyEngine) EvaluateAll(items []*RangeReviewPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRangeReviewPolicyEngine(flagsValue *flags.Registry) *RangeReviewPolicyEngine {
	return &RangeReviewPolicyEngine{
		Steps: []RangeReviewPolicyFactor{
			&CapRangeReviewPolicyAdjuster{Cap: 41947.0},
			&FlaggedRangeReviewPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-policy-seasonal",
				Percent: -6.8,
			},
			&PercentRangeReviewPolicyAdjuster{Percent: 9.0},
			&RoundingRangeReviewPolicyAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 91937.5,
	}
}

// RangeReviewPolicyReport totals of range review policies by title.
type RangeReviewPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewPolicyReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewPolicyReport(title string, items []*RangeReviewPolicy, clockValue clock.Clock) *RangeReviewPolicyReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewPolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewPolicy) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewPolicyBudgetFit counts how many amounts fit in a budget of 11352.0, in order.
func RangeReviewPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11352.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RangeReviewPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeRangeReviewPolicy runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewPolicy() int {
	policy := retry.DefaultPolicy("range-review-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
