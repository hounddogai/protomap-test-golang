package policy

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

// ScorecardPolicyRule is a rule a scorecard policy must pass. Check returns its problems, or none.
type ScorecardPolicyRule interface {
	Check(item *ScorecardPolicy) []string
}

type ScorecardPolicyAllowedLabelRule struct {
	Allowed []string
}

var _ ScorecardPolicyRule = (*ScorecardPolicyAllowedLabelRule)(nil)

func (s *ScorecardPolicyAllowedLabelRule) Check(item *ScorecardPolicy) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type ScorecardPolicyDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ ScorecardPolicyRule = (*ScorecardPolicyDurationMinutesRangeRule)(nil)

func (s *ScorecardPolicyDurationMinutesRangeRule) Check(item *ScorecardPolicy) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardPolicyBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ScorecardPolicyRule = (*ScorecardPolicyBasketSizeRangeRule)(nil)

func (s *ScorecardPolicyBasketSizeRangeRule) Check(item *ScorecardPolicy) []string {
	value := item.BasketSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardPolicyRequiredLabelRule struct {
	Message string
}

var _ ScorecardPolicyRule = (*ScorecardPolicyRequiredLabelRule)(nil)

func (s *ScorecardPolicyRequiredLabelRule) Check(item *ScorecardPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardPolicyValidator runs every rule of a scorecard policy.
type ScorecardPolicyValidator struct {
	Rules []ScorecardPolicyRule
}

func (s *ScorecardPolicyValidator) Validate(item *ScorecardPolicy) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScorecardPolicyValidator) RequireValid(item *ScorecardPolicy) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardPolicyValidator) ValidateAll(items []*ScorecardPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardPolicyValidator() *ScorecardPolicyValidator {
	return &ScorecardPolicyValidator{
		Rules: []ScorecardPolicyRule{
			&ScorecardPolicyAllowedLabelRule{Allowed: []string{"weighted", "global"}},
			&ScorecardPolicyDurationMinutesRangeRule{Min: 16, Max: 16},
			&ScorecardPolicyBasketSizeRangeRule{Min: 64, Max: 3600},
			&ScorecardPolicyRequiredLabelRule{Message: "scorecard policy needs an entry"},
		},
	}
}

// ScorecardPolicyStore keeps scorecard policies by code.
type ScorecardPolicyStore interface {
	Find(code string) (*ScorecardPolicy, bool)
	Save(item *ScorecardPolicy)
	Remove(code string) bool
	List() []*ScorecardPolicy
}

// MemoryScorecardPolicyStore keeps records in memory, in the order they were first saved.
type MemoryScorecardPolicyStore struct {
	Items map[string]*ScorecardPolicy
	Order []string
}

var _ ScorecardPolicyStore = (*MemoryScorecardPolicyStore)(nil)

func (m *MemoryScorecardPolicyStore) Find(code string) (*ScorecardPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardPolicyStore) Save(item *ScorecardPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardPolicyStore) Remove(code string) bool {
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

func (m *MemoryScorecardPolicyStore) List() []*ScorecardPolicy {
	out := []*ScorecardPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardPolicyStore() ScorecardPolicyStore {
	return &MemoryScorecardPolicyStore{Items: map[string]*ScorecardPolicy{}, Order: []string{}}
}

// CachedScorecardPolicyStore serves reads from a short-lived cache in front of another store.
type CachedScorecardPolicyStore struct {
	Inner  ScorecardPolicyStore
	Cache  *cache.TTLCache[*ScorecardPolicy]
	Hits   int
	Misses int
}

var _ ScorecardPolicyStore = (*CachedScorecardPolicyStore)(nil)

func (c *CachedScorecardPolicyStore) Find(code string) (*ScorecardPolicy, bool) {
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

func (c *CachedScorecardPolicyStore) Save(item *ScorecardPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardPolicyStore) List() []*ScorecardPolicy {
	return c.Inner.List()
}

func NewCachedScorecardPolicyStore(inner ScorecardPolicyStore, ttl int, clockValue clock.Clock) ScorecardPolicyStore {
	return &CachedScorecardPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardPolicyQuery selects scorecard policies. Empty fields match all.
type ScorecardPolicyQuery struct {
	Label         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *ScorecardPolicyQuery) Matches(item *ScorecardPolicy) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.BasketSize < s.MinBasketSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardPolicyQuery) Apply(items []*ScorecardPolicy) []*ScorecardPolicy {
	matched := collections.Filter(items, func(candidate *ScorecardPolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardPolicies(store ScorecardPolicyStore, query *ScorecardPolicyQuery) []*ScorecardPolicy {
	return query.Apply(store.List())
}

// ScorecardPolicyView how screens and exports show a scorecard policy.
type ScorecardPolicyView struct {
	CodeText            string
	Label               string
	Discount            string
	DurationMinutesText string
	BasketSize          string
	StatusLabel         string
}

func ToScorecardPolicyView(item *ScorecardPolicy) *ScorecardPolicyView {
	return &ScorecardPolicyView{
		CodeText:            text.Truncate(item.Code, 40),
		Label:               item.Label,
		Discount:            strconv.FormatFloat(item.Discount, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		BasketSize:          strconv.Itoa(item.BasketSize),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardPolicyViews(items []*ScorecardPolicy) []*ScorecardPolicyView {
	views := []*ScorecardPolicyView{}
	for _, item := range items {
		views = append(views, ToScorecardPolicyView(item))
	}
	return views
}

func SumScorecardPolicyView(view *ScorecardPolicyView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedDiscount + float64(parsedDurationMinutes) + float64(parsedBasketSize), nil
}

// ScorecardPolicyReport totals of scorecard policies by label.
type ScorecardPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardPolicyReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildScorecardPolicyReport(title string, items []*ScorecardPolicy, clockValue clock.Clock) *ScorecardPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &ScorecardPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ScorecardPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ScorecardPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeScorecardPolicyCode puts a scorecard policy code in its canonical SP- form.
func NormalizeScorecardPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SP-") {
		return clean
	}
	return fmt.Sprintf("SP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScorecardPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
