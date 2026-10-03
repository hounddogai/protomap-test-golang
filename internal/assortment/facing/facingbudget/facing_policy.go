package facingbudget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingPolicyRule is a rule a facing policy must pass. Check returns its problems, or none.
type FacingPolicyRule interface {
	Check(item *FacingPolicy) []string
}

type FacingPolicyRequiredSegmentRule struct {
	Message string
}

var _ FacingPolicyRule = (*FacingPolicyRequiredSegmentRule)(nil)

func (f *FacingPolicyRequiredSegmentRule) Check(item *FacingPolicy) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingPolicyReviewerLengthRule struct {
	MaxLength int
}

var _ FacingPolicyRule = (*FacingPolicyReviewerLengthRule)(nil)

func (f *FacingPolicyReviewerLengthRule) Check(item *FacingPolicy) []string {
	size := len(item.Reviewer)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingPolicyRequiredTitleRule struct {
	Message string
}

var _ FacingPolicyRule = (*FacingPolicyRequiredTitleRule)(nil)

func (f *FacingPolicyRequiredTitleRule) Check(item *FacingPolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingPolicyAllowedReviewerRule struct {
	Allowed []string
}

var _ FacingPolicyRule = (*FacingPolicyAllowedReviewerRule)(nil)

func (f *FacingPolicyAllowedReviewerRule) Check(item *FacingPolicy) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is missing", item.Reviewer)}
	}
	return []string{}
}

type FacingPolicyScoreRangeRule struct {
	Min float64
	Max float64
}

var _ FacingPolicyRule = (*FacingPolicyScoreRangeRule)(nil)

func (f *FacingPolicyScoreRangeRule) Check(item *FacingPolicy) []string {
	value := item.Score
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingPolicySegmentLengthRule struct {
	MaxLength int
}

var _ FacingPolicyRule = (*FacingPolicySegmentLengthRule)(nil)

func (f *FacingPolicySegmentLengthRule) Check(item *FacingPolicy) []string {
	size := len(item.Segment)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FacingPolicyValidator runs every rule of a facing policy.
type FacingPolicyValidator struct {
	Rules []FacingPolicyRule
}

func (f *FacingPolicyValidator) Validate(item *FacingPolicy) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingPolicyValidator) RequireValid(item *FacingPolicy) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingPolicyValidator) ValidateAll(items []*FacingPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingPolicyValidator() *FacingPolicyValidator {
	return &FacingPolicyValidator{
		Rules: []FacingPolicyRule{
			&FacingPolicyRequiredSegmentRule{Message: "facing policy needs a value"},
			&FacingPolicyReviewerLengthRule{MaxLength: 64},
			&FacingPolicyRequiredTitleRule{Message: "facing policy needs a value"},
			&FacingPolicyAllowedReviewerRule{Allowed: []string{"default"}},
			&FacingPolicyScoreRangeRule{Min: 0.2, Max: 3118.9},
			&FacingPolicySegmentLengthRule{MaxLength: 32},
		},
	}
}

// FacingPolicyStore keeps facing policies by code.
type FacingPolicyStore interface {
	Find(code string) (*FacingPolicy, bool)
	Save(item *FacingPolicy)
	Remove(code string) bool
	List() []*FacingPolicy
}

// MemoryFacingPolicyStore keeps records in memory, in the order they were first saved.
type MemoryFacingPolicyStore struct {
	Items map[string]*FacingPolicy
	Order []string
}

var _ FacingPolicyStore = (*MemoryFacingPolicyStore)(nil)

func (m *MemoryFacingPolicyStore) Find(code string) (*FacingPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingPolicyStore) Save(item *FacingPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingPolicyStore) Remove(code string) bool {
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

func (m *MemoryFacingPolicyStore) List() []*FacingPolicy {
	out := []*FacingPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingPolicyStore() FacingPolicyStore {
	return &MemoryFacingPolicyStore{Items: map[string]*FacingPolicy{}, Order: []string{}}
}

// CachedFacingPolicyStore serves reads from a short-lived cache in front of another store.
type CachedFacingPolicyStore struct {
	Inner  FacingPolicyStore
	Cache  *cache.TTLCache[*FacingPolicy]
	Hits   int
	Misses int
}

var _ FacingPolicyStore = (*CachedFacingPolicyStore)(nil)

func (c *CachedFacingPolicyStore) Find(code string) (*FacingPolicy, bool) {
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

func (c *CachedFacingPolicyStore) Save(item *FacingPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingPolicyStore) List() []*FacingPolicy {
	return c.Inner.List()
}

func NewCachedFacingPolicyStore(inner FacingPolicyStore, ttl int, clockValue clock.Clock) FacingPolicyStore {
	return &CachedFacingPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingPolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingPolicyQuery selects facing policies. Empty fields match all.
type FacingPolicyQuery struct {
	Segment     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (f *FacingPolicyQuery) Matches(item *FacingPolicy) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.StartsAt < f.MinStartsAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingPolicyQuery) Apply(items []*FacingPolicy) []*FacingPolicy {
	matched := collections.Filter(items, func(candidate *FacingPolicy) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingPolicies(store FacingPolicyStore, query *FacingPolicyQuery) []*FacingPolicy {
	return query.Apply(store.List())
}

// FacingPolicyFactor is one step of the facing policy calculation.
type FacingPolicyFactor interface {
	Describe() string
	Adjust(item *FacingPolicy, value float64) float64
}

type PercentFacingPolicyAdjuster struct {
	Percent float64
}

var _ FacingPolicyFactor = (*PercentFacingPolicyAdjuster)(nil)

func (p *PercentFacingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingPolicyAdjuster) Adjust(item *FacingPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFacingPolicyAdjuster struct {
	Minimum float64
}

var _ FacingPolicyFactor = (*MinimumFacingPolicyAdjuster)(nil)

func (m *MinimumFacingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingPolicyAdjuster) Adjust(item *FacingPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFacingPolicyAdjuster struct {
	Cap float64
}

var _ FacingPolicyFactor = (*CapFacingPolicyAdjuster)(nil)

func (c *CapFacingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingPolicyAdjuster) Adjust(item *FacingPolicy, value float64) float64 {
	return min(value, c.Cap)
}

// FacingPolicyEngine runs the facing policy steps in order and keeps a trace of each.
type FacingPolicyEngine struct {
	Steps   []FacingPolicyFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingPolicyEngine) Price(item *FacingPolicy) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FacingPolicyEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingPolicyEngine) EvaluateAll(items []*FacingPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFacingPolicyEngine() *FacingPolicyEngine {
	return &FacingPolicyEngine{
		Steps: []FacingPolicyFactor{
			&PercentFacingPolicyAdjuster{Percent: -17.1},
			&MinimumFacingPolicyAdjuster{Minimum: 25.0},
			&CapFacingPolicyAdjuster{Cap: 33844.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 64360.7,
	}
}

// FacingPolicyView how screens and exports show a facing policy.
type FacingPolicyView struct {
	Code         string
	TitleText    string
	ScoreText    string
	EndsAt       string
	Segment      string
	Reviewer     string
	StartsAt     string
	ChecksumText string
	StatusLabel  string
}

func ToFacingPolicyView(item *FacingPolicy) *FacingPolicyView {
	return &FacingPolicyView{
		Code:         item.Code,
		TitleText:    item.Title,
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		EndsAt:       strconv.Itoa(item.EndsAt),
		Segment:      item.Segment,
		Reviewer:     text.Truncate(item.Reviewer, 40),
		StartsAt:     strconv.Itoa(item.StartsAt),
		ChecksumText: text.Truncate(item.Checksum, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingPolicyViews(items []*FacingPolicy) []*FacingPolicyView {
	views := []*FacingPolicyView{}
	for _, item := range items {
		views = append(views, ToFacingPolicyView(item))
	}
	return views
}

func SumFacingPolicyView(view *FacingPolicyView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedScore + float64(parsedEndsAt) + float64(parsedStartsAt), nil
}

// FacingPolicyReport totals of facing policies by segment.
type FacingPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingPolicyReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingPolicyReport(title string, items []*FacingPolicy, clockValue clock.Clock) *FacingPolicyReport {
	groups := collections.GroupBy(items, func(entry *FacingPolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingPolicy) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func FacingPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// FacingPolicyBudgetFit counts how many amounts fit in a budget of 95290.0, in order.
func FacingPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95290.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
