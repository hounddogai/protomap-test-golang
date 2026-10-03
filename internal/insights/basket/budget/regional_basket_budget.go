// Package budget holds the regional basket budget records of insights's basket work, and the rules, stores,
// and calculations around them.
package budget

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

// RegionalBasketBudgetStatus where a regional basket budget is in its life cycle.
type RegionalBasketBudgetStatus string

const (
	RegionalBasketBudgetStatusIdle     RegionalBasketBudgetStatus = "idle"
	RegionalBasketBudgetStatusWarming  RegionalBasketBudgetStatus = "warming"
	RegionalBasketBudgetStatusReady    RegionalBasketBudgetStatus = "ready"
	RegionalBasketBudgetStatusDraining RegionalBasketBudgetStatus = "draining"
	RegionalBasketBudgetStatusStopped  RegionalBasketBudgetStatus = "stopped"
)

// RegionalBasketBudget is a regional basket budget. Its code is unique within a tenant.
type RegionalBasketBudget struct {
	Code            string
	Title           string
	DurationMinutes int
	Visible         bool
	Score           float64
	Limit           int
	GraceDays       int
	Aisle           string
	Status          RegionalBasketBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalBasketBudget) IsTerminal() bool {
	switch r.Status {
	case RegionalBasketBudgetStatusStopped:
		return true
	}
	return false
}

func (r *RegionalBasketBudget) CanMoveTo(next RegionalBasketBudgetStatus) bool {
	switch r.Status {
	case RegionalBasketBudgetStatusIdle:
		switch next {
		case RegionalBasketBudgetStatusReady:
			return true
		}
		return false
	case RegionalBasketBudgetStatusWarming:
		switch next {
		case RegionalBasketBudgetStatusStopped:
			return true
		}
		return false
	case RegionalBasketBudgetStatusReady:
		switch next {
		case RegionalBasketBudgetStatusDraining, RegionalBasketBudgetStatusStopped:
			return true
		}
		return false
	case RegionalBasketBudgetStatusDraining:
		return next == RegionalBasketBudgetStatusStopped
	}
	return false
}

func (r *RegionalBasketBudget) MoveTo(next RegionalBasketBudgetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional basket budget %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalBasketBudget) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RegionalBasketBudget) WeightedVolume() float64 {
	return math.Round(float64(r.Limit)*r.Score*100) / 100
}

func (r *RegionalBasketBudget) Copy() *RegionalBasketBudget {
	return &RegionalBasketBudget{
		Code:            r.Code,
		Title:           r.Title,
		DurationMinutes: r.DurationMinutes,
		Visible:         r.Visible,
		Score:           r.Score,
		Limit:           r.Limit,
		GraceDays:       r.GraceDays,
		Aisle:           r.Aisle,
		Status:          r.Status,
	}
}

func (r *RegionalBasketBudget) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRegionalBasketBudget starts a regional basket budget in status idle.
func NewRegionalBasketBudget(code string, title string) *RegionalBasketBudget {
	return &RegionalBasketBudget{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Visible:         false,
		Score:           0.0,
		Limit:           0,
		GraceDays:       0,
		Aisle:           "",
		Status:          RegionalBasketBudgetStatusIdle,
	}
}

// RegionalBasketBudgetRule is a rule a regional basket budget must pass. Check returns its problems, or none.
type RegionalBasketBudgetRule interface {
	Check(item *RegionalBasketBudget) []string
}

type RegionalBasketBudgetDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ RegionalBasketBudgetRule = (*RegionalBasketBudgetDurationMinutesRangeRule)(nil)

func (r *RegionalBasketBudgetDurationMinutesRangeRule) Check(item *RegionalBasketBudget) []string {
	value := item.DurationMinutes
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalBasketBudgetRequiredCodeRule struct {
	Message string
}

var _ RegionalBasketBudgetRule = (*RegionalBasketBudgetRequiredCodeRule)(nil)

func (r *RegionalBasketBudgetRequiredCodeRule) Check(item *RegionalBasketBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalBasketBudgetScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalBasketBudgetRule = (*RegionalBasketBudgetScoreRangeRule)(nil)

func (r *RegionalBasketBudgetScoreRangeRule) Check(item *RegionalBasketBudget) []string {
	value := item.Score
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalBasketBudgetRequiredAisleRule struct {
	Message string
}

var _ RegionalBasketBudgetRule = (*RegionalBasketBudgetRequiredAisleRule)(nil)

func (r *RegionalBasketBudgetRequiredAisleRule) Check(item *RegionalBasketBudget) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalBasketBudgetRequiredTitleRule struct {
	Message string
}

var _ RegionalBasketBudgetRule = (*RegionalBasketBudgetRequiredTitleRule)(nil)

func (r *RegionalBasketBudgetRequiredTitleRule) Check(item *RegionalBasketBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalBasketBudgetTitleLengthRule struct {
	MaxLength int
}

var _ RegionalBasketBudgetRule = (*RegionalBasketBudgetTitleLengthRule)(nil)

func (r *RegionalBasketBudgetTitleLengthRule) Check(item *RegionalBasketBudget) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalBasketBudgetValidator runs every rule of a regional basket budget.
type RegionalBasketBudgetValidator struct {
	Rules []RegionalBasketBudgetRule
}

func (r *RegionalBasketBudgetValidator) Validate(item *RegionalBasketBudget) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalBasketBudgetValidator) RequireValid(item *RegionalBasketBudget) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalBasketBudgetValidator) ValidateAll(items []*RegionalBasketBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalBasketBudgetValidator() *RegionalBasketBudgetValidator {
	return &RegionalBasketBudgetValidator{
		Rules: []RegionalBasketBudgetRule{
			&RegionalBasketBudgetDurationMinutesRangeRule{Min: 1000, Max: 86400},
			&RegionalBasketBudgetRequiredCodeRule{Message: "regional basket budget needs this field"},
			&RegionalBasketBudgetScoreRangeRule{Min: 7.7, Max: 4225.4},
			&RegionalBasketBudgetRequiredAisleRule{Message: "regional basket budget needs this field"},
			&RegionalBasketBudgetRequiredTitleRule{Message: "regional basket budget needs this field"},
			&RegionalBasketBudgetTitleLengthRule{MaxLength: 3600},
		},
	}
}

// RegionalBasketBudgetStore keeps regional basket budgets by code.
type RegionalBasketBudgetStore interface {
	Find(code string) (*RegionalBasketBudget, bool)
	Save(item *RegionalBasketBudget)
	Remove(code string) bool
	List() []*RegionalBasketBudget
}

// MemoryRegionalBasketBudgetStore keeps records in memory, in the order they were first saved.
type MemoryRegionalBasketBudgetStore struct {
	Items map[string]*RegionalBasketBudget
	Order []string
}

var _ RegionalBasketBudgetStore = (*MemoryRegionalBasketBudgetStore)(nil)

func (m *MemoryRegionalBasketBudgetStore) Find(code string) (*RegionalBasketBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalBasketBudgetStore) Save(item *RegionalBasketBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalBasketBudgetStore) Remove(code string) bool {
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

func (m *MemoryRegionalBasketBudgetStore) List() []*RegionalBasketBudget {
	out := []*RegionalBasketBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalBasketBudgetStore() RegionalBasketBudgetStore {
	return &MemoryRegionalBasketBudgetStore{Items: map[string]*RegionalBasketBudget{}, Order: []string{}}
}

// CachedRegionalBasketBudgetStore serves reads from a short-lived cache in front of another store.
type CachedRegionalBasketBudgetStore struct {
	Inner  RegionalBasketBudgetStore
	Cache  *cache.TTLCache[*RegionalBasketBudget]
	Hits   int
	Misses int
}

var _ RegionalBasketBudgetStore = (*CachedRegionalBasketBudgetStore)(nil)

func (c *CachedRegionalBasketBudgetStore) Find(code string) (*RegionalBasketBudget, bool) {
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

func (c *CachedRegionalBasketBudgetStore) Save(item *RegionalBasketBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalBasketBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalBasketBudgetStore) List() []*RegionalBasketBudget {
	return c.Inner.List()
}

func NewCachedRegionalBasketBudgetStore(inner RegionalBasketBudgetStore, ttl int, clockValue clock.Clock) RegionalBasketBudgetStore {
	return &CachedRegionalBasketBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalBasketBudget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalBasketBudgetQuery selects regional basket budgets. Empty fields match all.
type RegionalBasketBudgetQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (r *RegionalBasketBudgetQuery) Matches(item *RegionalBasketBudget) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Score < r.MinScore {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalBasketBudgetQuery) Apply(items []*RegionalBasketBudget) []*RegionalBasketBudget {
	matched := collections.Filter(items, func(candidate *RegionalBasketBudget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalBasketBudgets(store RegionalBasketBudgetStore, query *RegionalBasketBudgetQuery) []*RegionalBasketBudget {
	return query.Apply(store.List())
}

// RegionalBasketBudgetView how screens and exports show a regional basket budget.
type RegionalBasketBudgetView struct {
	Code                string
	Title               string
	DurationMinutesText string
	Visible             string
	ScoreText           string
	Limit               string
	GraceDays           string
	AisleText           string
	StatusLabel         string
}

func ToRegionalBasketBudgetView(item *RegionalBasketBudget) *RegionalBasketBudgetView {
	return &RegionalBasketBudgetView{
		Code:                item.Code,
		Title:               text.Truncate(item.Title, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Visible:             fmt.Sprintf("%v", item.Visible),
		ScoreText:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		Limit:               strconv.Itoa(item.Limit),
		GraceDays:           strconv.Itoa(item.GraceDays),
		AisleText:           item.Aisle,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalBasketBudgetViews(items []*RegionalBasketBudget) []*RegionalBasketBudgetView {
	views := []*RegionalBasketBudgetView{}
	for _, item := range items {
		views = append(views, ToRegionalBasketBudgetView(item))
	}
	return views
}

func SumRegionalBasketBudgetView(view *RegionalBasketBudgetView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedScore + float64(parsedLimit), nil
}

// RegionalBasketBudgetReport totals of regional basket budgets by title.
type RegionalBasketBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalBasketBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalBasketBudgetReport) Render() string {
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

func BuildRegionalBasketBudgetReport(title string, items []*RegionalBasketBudget, clockValue clock.Clock) *RegionalBasketBudgetReport {
	groups := collections.GroupBy(items, func(entry *RegionalBasketBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalBasketBudget) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalBasketBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeRegionalBasketBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RegionalBasketBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeRegionalBasketBudget runs the default retry policy against a probe that succeeds late.
func ProbeRegionalBasketBudget() int {
	policy := retry.DefaultPolicy("regional-basket-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
