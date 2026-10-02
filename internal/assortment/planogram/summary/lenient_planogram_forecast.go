package summary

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

// LenientPlanogramForecastStatus where a lenient planogram forecast is in its life cycle.
type LenientPlanogramForecastStatus string

const (
	LenientPlanogramForecastStatusProposed  LenientPlanogramForecastStatus = "proposed"
	LenientPlanogramForecastStatusApproved  LenientPlanogramForecastStatus = "approved"
	LenientPlanogramForecastStatusRejected  LenientPlanogramForecastStatus = "rejected"
	LenientPlanogramForecastStatusWithdrawn LenientPlanogramForecastStatus = "withdrawn"
)

// LenientPlanogramForecast is a lenient planogram forecast. Its code is unique within a tenant.
type LenientPlanogramForecast struct {
	Code        string
	Name        string
	Reviewer    string
	ExternalRef string
	Score       float64
	BasketSize  int
	Label       string
	VendorID    string
	Capacity    int
	Status      LenientPlanogramForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPlanogramForecast) IsTerminal() bool {
	switch l.Status {
	case LenientPlanogramForecastStatusWithdrawn:
		return true
	}
	return false
}

func (l *LenientPlanogramForecast) CanMoveTo(next LenientPlanogramForecastStatus) bool {
	switch l.Status {
	case LenientPlanogramForecastStatusProposed:
		return next == LenientPlanogramForecastStatusApproved || next == LenientPlanogramForecastStatusWithdrawn
	case LenientPlanogramForecastStatusApproved:
		return next == LenientPlanogramForecastStatusRejected || next == LenientPlanogramForecastStatusWithdrawn
	case LenientPlanogramForecastStatusRejected:
		switch next {
		case LenientPlanogramForecastStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LenientPlanogramForecast) MoveTo(next LenientPlanogramForecastStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient planogram forecast %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientPlanogramForecast) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LenientPlanogramForecast) ProjectedValue() float64 {
	return math.Round((float64(l.BasketSize)+float64(l.Capacity))*100) / 100
}

func (l *LenientPlanogramForecast) Copy() *LenientPlanogramForecast {
	return &LenientPlanogramForecast{
		Code:        l.Code,
		Name:        l.Name,
		Reviewer:    l.Reviewer,
		ExternalRef: l.ExternalRef,
		Score:       l.Score,
		BasketSize:  l.BasketSize,
		Label:       l.Label,
		VendorID:    l.VendorID,
		Capacity:    l.Capacity,
		Status:      l.Status,
	}
}

func (l *LenientPlanogramForecast) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientPlanogramForecast starts a lenient planogram forecast in status proposed.
func NewLenientPlanogramForecast(code string, name string) *LenientPlanogramForecast {
	return &LenientPlanogramForecast{
		Code:        code,
		Name:        name,
		Reviewer:    "",
		ExternalRef: "",
		Score:       0.0,
		BasketSize:  0,
		Label:       "",
		VendorID:    "",
		Capacity:    0,
		Status:      LenientPlanogramForecastStatusProposed,
	}
}

// LenientPlanogramForecastRule is a rule a lenient planogram forecast must pass. Check returns its problems,
// or none.
type LenientPlanogramForecastRule interface {
	Check(item *LenientPlanogramForecast) []string
}

type LenientPlanogramForecastRequiredReviewerRule struct {
	Message string
}

var _ LenientPlanogramForecastRule = (*LenientPlanogramForecastRequiredReviewerRule)(nil)

func (l *LenientPlanogramForecastRequiredReviewerRule) Check(item *LenientPlanogramForecast) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPlanogramForecastCodePrefixRule struct {
	Prefix string
}

var _ LenientPlanogramForecastRule = (*LenientPlanogramForecastCodePrefixRule)(nil)

func (l *LenientPlanogramForecastCodePrefixRule) Check(item *LenientPlanogramForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientPlanogramForecastBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ LenientPlanogramForecastRule = (*LenientPlanogramForecastBasketSizeRangeRule)(nil)

func (l *LenientPlanogramForecastBasketSizeRangeRule) Check(item *LenientPlanogramForecast) []string {
	value := item.BasketSize
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, l.Max))
	}
	return problems
}

type LenientPlanogramForecastScoreRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPlanogramForecastRule = (*LenientPlanogramForecastScoreRangeRule)(nil)

func (l *LenientPlanogramForecastScoreRangeRule) Check(item *LenientPlanogramForecast) []string {
	value := item.Score
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, l.Max))
	}
	return problems
}

type LenientPlanogramForecastRequiredNameRule struct {
	Message string
}

var _ LenientPlanogramForecastRule = (*LenientPlanogramForecastRequiredNameRule)(nil)

func (l *LenientPlanogramForecastRequiredNameRule) Check(item *LenientPlanogramForecast) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientPlanogramForecastValidator runs every rule of a lenient planogram forecast.
type LenientPlanogramForecastValidator struct {
	Rules []LenientPlanogramForecastRule
}

func (l *LenientPlanogramForecastValidator) Validate(item *LenientPlanogramForecast) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientPlanogramForecastValidator) RequireValid(item *LenientPlanogramForecast) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPlanogramForecastValidator) ValidateAll(items []*LenientPlanogramForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPlanogramForecastValidator() *LenientPlanogramForecastValidator {
	return &LenientPlanogramForecastValidator{
		Rules: []LenientPlanogramForecastRule{
			&LenientPlanogramForecastRequiredReviewerRule{Message: "lenient planogram forecast needs an entry"},
			&LenientPlanogramForecastCodePrefixRule{Prefix: "Q"},
			&LenientPlanogramForecastBasketSizeRangeRule{Min: 1000, Max: 86400},
			&LenientPlanogramForecastScoreRangeRule{Min: 8.6, Max: 1089.6},
			&LenientPlanogramForecastRequiredNameRule{Message: "lenient planogram forecast needs a value"},
		},
	}
}

// LenientPlanogramForecastStore keeps lenient planogram forecasts by code.
type LenientPlanogramForecastStore interface {
	Find(code string) (*LenientPlanogramForecast, bool)
	Save(item *LenientPlanogramForecast)
	Remove(code string) bool
	List() []*LenientPlanogramForecast
}

// MemoryLenientPlanogramForecastStore keeps records in memory, in the order they were first saved.
type MemoryLenientPlanogramForecastStore struct {
	Items map[string]*LenientPlanogramForecast
	Order []string
}

var _ LenientPlanogramForecastStore = (*MemoryLenientPlanogramForecastStore)(nil)

func (m *MemoryLenientPlanogramForecastStore) Find(code string) (*LenientPlanogramForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPlanogramForecastStore) Save(item *LenientPlanogramForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPlanogramForecastStore) Remove(code string) bool {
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

func (m *MemoryLenientPlanogramForecastStore) List() []*LenientPlanogramForecast {
	out := []*LenientPlanogramForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPlanogramForecastStore() LenientPlanogramForecastStore {
	return &MemoryLenientPlanogramForecastStore{
		Items: map[string]*LenientPlanogramForecast{},
		Order: []string{},
	}
}

// CachedLenientPlanogramForecastStore serves reads from a short-lived cache in front of another store.
type CachedLenientPlanogramForecastStore struct {
	Inner  LenientPlanogramForecastStore
	Cache  *cache.TTLCache[*LenientPlanogramForecast]
	Hits   int
	Misses int
}

var _ LenientPlanogramForecastStore = (*CachedLenientPlanogramForecastStore)(nil)

func (c *CachedLenientPlanogramForecastStore) Find(code string) (*LenientPlanogramForecast, bool) {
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

func (c *CachedLenientPlanogramForecastStore) Save(item *LenientPlanogramForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPlanogramForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPlanogramForecastStore) List() []*LenientPlanogramForecast {
	return c.Inner.List()
}

func NewCachedLenientPlanogramForecastStore(inner LenientPlanogramForecastStore, ttl int, clockValue clock.Clock) LenientPlanogramForecastStore {
	return &CachedLenientPlanogramForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPlanogramForecast](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPlanogramForecastQuery selects lenient planogram forecasts. Empty fields match all.
type LenientPlanogramForecastQuery struct {
	Name        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (l *LenientPlanogramForecastQuery) Matches(item *LenientPlanogramForecast) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Capacity < l.MinCapacity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPlanogramForecastQuery) Apply(items []*LenientPlanogramForecast) []*LenientPlanogramForecast {
	matched := collections.Filter(items, func(candidate *LenientPlanogramForecast) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPlanogramForecasts(store LenientPlanogramForecastStore, query *LenientPlanogramForecastQuery) []*LenientPlanogramForecast {
	return query.Apply(store.List())
}

// LenientPlanogramForecastReport totals of lenient planogram forecasts by name.
type LenientPlanogramForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientPlanogramForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientPlanogramForecastReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientPlanogramForecastReport(title string, items []*LenientPlanogramForecast, clockValue clock.Clock) *LenientPlanogramForecastReport {
	groups := collections.GroupBy(items, func(entry *LenientPlanogramForecast) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientPlanogramForecast) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientPlanogramForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientPlanogramForecastService moves lenient planogram forecasts through their life cycle and keeps a
// journal of what it did.
type LenientPlanogramForecastService struct {
	Store     LenientPlanogramForecastStore
	Validator *LenientPlanogramForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientPlanogramForecastService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientPlanogramForecastService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient planogram forecast %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientPlanogramForecastStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LenientPlanogramForecastService) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient planogram forecast %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientPlanogramForecastStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LenientPlanogramForecastService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientPlanogramForecastService(store LenientPlanogramForecastStore, clockValue clock.Clock) *LenientPlanogramForecastService {
	return &LenientPlanogramForecastService{
		Store:     store,
		Validator: DefaultLenientPlanogramForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeLenientPlanogramForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientPlanogramForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeLenientPlanogramForecast runs the default retry policy against a probe that succeeds late.
func ProbeLenientPlanogramForecast() int {
	policy := retry.DefaultPolicy("lenient-planogram-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LenientPlanogramForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
