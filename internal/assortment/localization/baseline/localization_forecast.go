package baseline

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

// LocalizationForecastStatus where a localization forecast is in its life cycle.
type LocalizationForecastStatus string

const (
	LocalizationForecastStatusPlanned    LocalizationForecastStatus = "planned"
	LocalizationForecastStatusScheduled  LocalizationForecastStatus = "scheduled"
	LocalizationForecastStatusInProgress LocalizationForecastStatus = "in_progress"
	LocalizationForecastStatusCompleted  LocalizationForecastStatus = "completed"
	LocalizationForecastStatusCancelled  LocalizationForecastStatus = "cancelled"
)

// LocalizationForecast is a localization forecast as the localization team keeps it.
type LocalizationForecast struct {
	Code      string
	Title     string
	PromoCode string
	Capacity  int
	Limit     int
	Discount  float64
	Approved  bool
	Rate      float64
	Status    LocalizationForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationForecast) IsTerminal() bool {
	switch l.Status {
	case LocalizationForecastStatusCancelled:
		return true
	}
	return false
}

func (l *LocalizationForecast) CanMoveTo(next LocalizationForecastStatus) bool {
	switch l.Status {
	case LocalizationForecastStatusPlanned:
		return next == LocalizationForecastStatusScheduled || next == LocalizationForecastStatusCancelled
	case LocalizationForecastStatusScheduled:
		switch next {
		case LocalizationForecastStatusCompleted, LocalizationForecastStatusCancelled:
			return true
		}
		return false
	case LocalizationForecastStatusInProgress:
		switch next {
		case LocalizationForecastStatusCompleted:
			return true
		}
		return false
	case LocalizationForecastStatusCompleted:
		return next == LocalizationForecastStatusCancelled
	}
	return false
}

func (l *LocalizationForecast) MoveTo(next LocalizationForecastStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization forecast %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationForecast) Label() string {
	return fmt.Sprintf("%v %v", "localization forecast", l.Code)
}

func (l *LocalizationForecast) ProjectedVolume() float64 {
	return math.Round(float64(l.Limit)*float64(l.Capacity)*100) / 100
}

func (l *LocalizationForecast) Copy() *LocalizationForecast {
	return &LocalizationForecast{
		Code:      l.Code,
		Title:     l.Title,
		PromoCode: l.PromoCode,
		Capacity:  l.Capacity,
		Limit:     l.Limit,
		Discount:  l.Discount,
		Approved:  l.Approved,
		Rate:      l.Rate,
		Status:    l.Status,
	}
}

func (l *LocalizationForecast) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLocalizationForecast starts a localization forecast in status planned.
func NewLocalizationForecast(code string, title string) *LocalizationForecast {
	return &LocalizationForecast{
		Code:      code,
		Title:     title,
		PromoCode: "",
		Capacity:  0,
		Limit:     0,
		Discount:  0.0,
		Approved:  false,
		Rate:      0.0,
		Status:    LocalizationForecastStatusPlanned,
	}
}

// LocalizationForecastRule is a rule a localization forecast must pass. Check returns its problems, or none.
type LocalizationForecastRule interface {
	Check(item *LocalizationForecast) []string
}

type LocalizationForecastDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationForecastRule = (*LocalizationForecastDiscountRangeRule)(nil)

func (l *LocalizationForecastDiscountRangeRule) Check(item *LocalizationForecast) []string {
	value := item.Discount
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationForecastPromoCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationForecastRule = (*LocalizationForecastPromoCodeLengthRule)(nil)

func (l *LocalizationForecastPromoCodeLengthRule) Check(item *LocalizationForecast) []string {
	size := len(item.PromoCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationForecastAllowedCodeRule struct {
	Allowed []string
}

var _ LocalizationForecastRule = (*LocalizationForecastAllowedCodeRule)(nil)

func (l *LocalizationForecastAllowedCodeRule) Check(item *LocalizationForecast) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type LocalizationForecastCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationForecastRule = (*LocalizationForecastCodeLengthRule)(nil)

func (l *LocalizationForecastCodeLengthRule) Check(item *LocalizationForecast) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationForecastLimitRangeRule struct {
	Min int
	Max int
}

var _ LocalizationForecastRule = (*LocalizationForecastLimitRangeRule)(nil)

func (l *LocalizationForecastLimitRangeRule) Check(item *LocalizationForecast) []string {
	value := item.Limit
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LocalizationForecastValidator runs every rule of a localization forecast.
type LocalizationForecastValidator struct {
	Rules []LocalizationForecastRule
}

func (l *LocalizationForecastValidator) Validate(item *LocalizationForecast) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationForecastValidator) RequireValid(item *LocalizationForecast) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationForecastValidator) ValidateAll(items []*LocalizationForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationForecastValidator() *LocalizationForecastValidator {
	return &LocalizationForecastValidator{
		Rules: []LocalizationForecastRule{
			&LocalizationForecastDiscountRangeRule{Min: 3.1, Max: 593.8},
			&LocalizationForecastPromoCodeLengthRule{MaxLength: 64},
			&LocalizationForecastAllowedCodeRule{Allowed: []string{"batched", "weighted"}},
			&LocalizationForecastCodeLengthRule{MaxLength: 16},
			&LocalizationForecastLimitRangeRule{Min: 120, Max: 120},
		},
	}
}

// LocalizationForecastStore keeps localization forecasts by code.
type LocalizationForecastStore interface {
	Find(code string) (*LocalizationForecast, bool)
	Save(item *LocalizationForecast)
	Remove(code string) bool
	List() []*LocalizationForecast
}

// MemoryLocalizationForecastStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationForecastStore struct {
	Items map[string]*LocalizationForecast
	Order []string
}

var _ LocalizationForecastStore = (*MemoryLocalizationForecastStore)(nil)

func (m *MemoryLocalizationForecastStore) Find(code string) (*LocalizationForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationForecastStore) Save(item *LocalizationForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationForecastStore) Remove(code string) bool {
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

func (m *MemoryLocalizationForecastStore) List() []*LocalizationForecast {
	out := []*LocalizationForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationForecastStore() LocalizationForecastStore {
	return &MemoryLocalizationForecastStore{Items: map[string]*LocalizationForecast{}, Order: []string{}}
}

// CachedLocalizationForecastStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationForecastStore struct {
	Inner  LocalizationForecastStore
	Cache  *cache.TTLCache[*LocalizationForecast]
	Hits   int
	Misses int
}

var _ LocalizationForecastStore = (*CachedLocalizationForecastStore)(nil)

func (c *CachedLocalizationForecastStore) Find(code string) (*LocalizationForecast, bool) {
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

func (c *CachedLocalizationForecastStore) Save(item *LocalizationForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationForecastStore) List() []*LocalizationForecast {
	return c.Inner.List()
}

func NewCachedLocalizationForecastStore(inner LocalizationForecastStore, ttl int, clockValue clock.Clock) LocalizationForecastStore {
	return &CachedLocalizationForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationForecast](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationForecastQuery selects localization forecasts. Empty fields match all.
type LocalizationForecastQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (l *LocalizationForecastQuery) Matches(item *LocalizationForecast) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Rate < l.MinRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationForecastQuery) Apply(items []*LocalizationForecast) []*LocalizationForecast {
	matched := collections.Filter(items, func(candidate *LocalizationForecast) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationForecasts(store LocalizationForecastStore, query *LocalizationForecastQuery) []*LocalizationForecast {
	return query.Apply(store.List())
}

// LocalizationForecastView how screens and exports show a localization forecast.
type LocalizationForecastView struct {
	Code         string
	TitleText    string
	PromoCode    string
	Capacity     string
	Limit        string
	Discount     string
	ApprovedText string
	RateText     string
	StatusLabel  string
}

func ToLocalizationForecastView(item *LocalizationForecast) *LocalizationForecastView {
	return &LocalizationForecastView{
		Code:         text.Truncate(item.Code, 40),
		TitleText:    item.Title,
		PromoCode:    item.PromoCode,
		Capacity:     strconv.Itoa(item.Capacity),
		Limit:        strconv.Itoa(item.Limit),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationForecastViews(items []*LocalizationForecast) []*LocalizationForecastView {
	views := []*LocalizationForecastView{}
	for _, item := range items {
		views = append(views, ToLocalizationForecastView(item))
	}
	return views
}

func SumLocalizationForecastView(view *LocalizationForecastView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedLimit) + parsedDiscount, nil
}

// LocalizationForecastReport totals of localization forecasts by title.
type LocalizationForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationForecastReport) Render() string {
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

func BuildLocalizationForecastReport(title string, items []*LocalizationForecast, clockValue clock.Clock) *LocalizationForecastReport {
	groups := collections.GroupBy(items, func(entry *LocalizationForecast) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LocalizationForecast) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LocalizationForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeLocalizationForecast runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationForecast() int {
	policy := retry.DefaultPolicy("localization-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LocalizationForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeLocalizationForecastCode puts a localization forecast code in its canonical LF- form.
func NormalizeLocalizationForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LF-") {
		return clean
	}
	return fmt.Sprintf("LF-%v", strings.ReplaceAll(clean, " ", "-"))
}
