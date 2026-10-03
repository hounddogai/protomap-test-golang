package group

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

// LenientDemandForecastStatus where a lenient demand forecast is in its life cycle.
type LenientDemandForecastStatus string

const (
	LenientDemandForecastStatusRequested LenientDemandForecastStatus = "requested"
	LenientDemandForecastStatusGranted   LenientDemandForecastStatus = "granted"
	LenientDemandForecastStatusRevoked   LenientDemandForecastStatus = "revoked"
	LenientDemandForecastStatusExpired   LenientDemandForecastStatus = "expired"
)

// LenientDemandForecast is the record of a lenient demand forecast and its current status.
type LenientDemandForecast struct {
	Code        string
	Title       string
	Score       float64
	Description string
	ListPrice   float64
	Amount      float64
	Status      LenientDemandForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientDemandForecast) IsTerminal() bool {
	switch l.Status {
	case LenientDemandForecastStatusExpired:
		return true
	}
	return false
}

func (l *LenientDemandForecast) CanMoveTo(next LenientDemandForecastStatus) bool {
	switch l.Status {
	case LenientDemandForecastStatusRequested:
		switch next {
		case LenientDemandForecastStatusRevoked:
			return true
		}
		return false
	case LenientDemandForecastStatusGranted:
		return next == LenientDemandForecastStatusExpired
	case LenientDemandForecastStatusRevoked:
		switch next {
		case LenientDemandForecastStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LenientDemandForecast) MoveTo(next LenientDemandForecastStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient demand forecast %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientDemandForecast) Label() string {
	return fmt.Sprintf("%v %v", "lenient demand forecast", l.Code)
}

func (l *LenientDemandForecast) AdjustedVolume() float64 {
	return math.Round((l.Amount+l.Score)*100) / 100
}

func (l *LenientDemandForecast) Copy() *LenientDemandForecast {
	return &LenientDemandForecast{
		Code:        l.Code,
		Title:       l.Title,
		Score:       l.Score,
		Description: l.Description,
		ListPrice:   l.ListPrice,
		Amount:      l.Amount,
		Status:      l.Status,
	}
}

func (l *LenientDemandForecast) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLenientDemandForecast starts a lenient demand forecast in status requested.
func NewLenientDemandForecast(code string, title string) *LenientDemandForecast {
	return &LenientDemandForecast{
		Code:        code,
		Title:       title,
		Score:       0.0,
		Description: "",
		ListPrice:   0.0,
		Amount:      0.0,
		Status:      LenientDemandForecastStatusRequested,
	}
}

// LenientDemandForecastRule is a rule a lenient demand forecast must pass. Check returns its problems, or
// none.
type LenientDemandForecastRule interface {
	Check(item *LenientDemandForecast) []string
}

type LenientDemandForecastRequiredTitleRule struct {
	Message string
}

var _ LenientDemandForecastRule = (*LenientDemandForecastRequiredTitleRule)(nil)

func (l *LenientDemandForecastRequiredTitleRule) Check(item *LenientDemandForecast) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientDemandForecastTitleLengthRule struct {
	MaxLength int
}

var _ LenientDemandForecastRule = (*LenientDemandForecastTitleLengthRule)(nil)

func (l *LenientDemandForecastTitleLengthRule) Check(item *LenientDemandForecast) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientDemandForecastScoreRangeRule struct {
	Min float64
	Max float64
}

var _ LenientDemandForecastRule = (*LenientDemandForecastScoreRangeRule)(nil)

func (l *LenientDemandForecastScoreRangeRule) Check(item *LenientDemandForecast) []string {
	value := item.Score
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientDemandForecastCodeLengthRule struct {
	MaxLength int
}

var _ LenientDemandForecastRule = (*LenientDemandForecastCodeLengthRule)(nil)

func (l *LenientDemandForecastCodeLengthRule) Check(item *LenientDemandForecast) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientDemandForecastRequiredDescriptionRule struct {
	Message string
}

var _ LenientDemandForecastRule = (*LenientDemandForecastRequiredDescriptionRule)(nil)

func (l *LenientDemandForecastRequiredDescriptionRule) Check(item *LenientDemandForecast) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientDemandForecastListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LenientDemandForecastRule = (*LenientDemandForecastListPriceRangeRule)(nil)

func (l *LenientDemandForecastListPriceRangeRule) Check(item *LenientDemandForecast) []string {
	value := item.ListPrice
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientDemandForecastValidator runs every rule of a lenient demand forecast.
type LenientDemandForecastValidator struct {
	Rules []LenientDemandForecastRule
}

func (l *LenientDemandForecastValidator) Validate(item *LenientDemandForecast) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientDemandForecastValidator) RequireValid(item *LenientDemandForecast) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientDemandForecastValidator) ValidateAll(items []*LenientDemandForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientDemandForecastValidator() *LenientDemandForecastValidator {
	return &LenientDemandForecastValidator{
		Rules: []LenientDemandForecastRule{
			&LenientDemandForecastRequiredTitleRule{Message: "lenient demand forecast needs this field"},
			&LenientDemandForecastTitleLengthRule{MaxLength: 16},
			&LenientDemandForecastScoreRangeRule{Min: 1.9, Max: 4895.8},
			&LenientDemandForecastCodeLengthRule{MaxLength: 1000},
			&LenientDemandForecastRequiredDescriptionRule{Message: "lenient demand forecast needs a value"},
			&LenientDemandForecastListPriceRangeRule{Min: 3.6, Max: 2235.3},
		},
	}
}

// LenientDemandForecastStore keeps lenient demand forecasts by code.
type LenientDemandForecastStore interface {
	Find(code string) (*LenientDemandForecast, bool)
	Save(item *LenientDemandForecast)
	Remove(code string) bool
	List() []*LenientDemandForecast
}

// MemoryLenientDemandForecastStore keeps records in memory, in the order they were first saved.
type MemoryLenientDemandForecastStore struct {
	Items map[string]*LenientDemandForecast
	Order []string
}

var _ LenientDemandForecastStore = (*MemoryLenientDemandForecastStore)(nil)

func (m *MemoryLenientDemandForecastStore) Find(code string) (*LenientDemandForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientDemandForecastStore) Save(item *LenientDemandForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientDemandForecastStore) Remove(code string) bool {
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

func (m *MemoryLenientDemandForecastStore) List() []*LenientDemandForecast {
	out := []*LenientDemandForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientDemandForecastStore() LenientDemandForecastStore {
	return &MemoryLenientDemandForecastStore{Items: map[string]*LenientDemandForecast{}, Order: []string{}}
}

// CachedLenientDemandForecastStore serves reads from a short-lived cache in front of another store.
type CachedLenientDemandForecastStore struct {
	Inner  LenientDemandForecastStore
	Cache  *cache.TTLCache[*LenientDemandForecast]
	Hits   int
	Misses int
}

var _ LenientDemandForecastStore = (*CachedLenientDemandForecastStore)(nil)

func (c *CachedLenientDemandForecastStore) Find(code string) (*LenientDemandForecast, bool) {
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

func (c *CachedLenientDemandForecastStore) Save(item *LenientDemandForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientDemandForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientDemandForecastStore) List() []*LenientDemandForecast {
	return c.Inner.List()
}

func NewCachedLenientDemandForecastStore(inner LenientDemandForecastStore, ttl int, clockValue clock.Clock) LenientDemandForecastStore {
	return &CachedLenientDemandForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientDemandForecast](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientDemandForecastQuery selects lenient demand forecasts. Empty fields match all.
type LenientDemandForecastQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *LenientDemandForecastQuery) Matches(item *LenientDemandForecast) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientDemandForecastQuery) Apply(items []*LenientDemandForecast) []*LenientDemandForecast {
	matched := collections.Filter(items, func(candidate *LenientDemandForecast) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientDemandForecasts(store LenientDemandForecastStore, query *LenientDemandForecastQuery) []*LenientDemandForecast {
	return query.Apply(store.List())
}

// LenientDemandForecastView how screens and exports show a lenient demand forecast.
type LenientDemandForecastView struct {
	CodeText    string
	Title       string
	Score       string
	Description string
	ListPrice   string
	Amount      string
	StatusLabel string
}

func ToLenientDemandForecastView(item *LenientDemandForecast) *LenientDemandForecastView {
	return &LenientDemandForecastView{
		CodeText:    text.Truncate(item.Code, 120),
		Title:       item.Title,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		Description: text.Truncate(item.Description, 80),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientDemandForecastViews(items []*LenientDemandForecast) []*LenientDemandForecastView {
	views := []*LenientDemandForecastView{}
	for _, item := range items {
		views = append(views, ToLenientDemandForecastView(item))
	}
	return views
}

func SumLenientDemandForecastView(view *LenientDemandForecastView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedScore + parsedListPrice + parsedAmount, nil
}

// LenientDemandForecastReport totals of lenient demand forecasts by title.
type LenientDemandForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientDemandForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientDemandForecastReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildLenientDemandForecastReport(title string, items []*LenientDemandForecast, clockValue clock.Clock) *LenientDemandForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &LenientDemandForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LenientDemandForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func LenientDemandForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
