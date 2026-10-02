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

// SeasonalStylistForecastStatus where a seasonal stylist forecast is in its life cycle.
type SeasonalStylistForecastStatus string

const (
	SeasonalStylistForecastStatusCreated   SeasonalStylistForecastStatus = "created"
	SeasonalStylistForecastStatusValidated SeasonalStylistForecastStatus = "validated"
	SeasonalStylistForecastStatusPublished SeasonalStylistForecastStatus = "published"
	SeasonalStylistForecastStatusRetired   SeasonalStylistForecastStatus = "retired"
)

// SeasonalStylistForecast is the record of a seasonal stylist forecast and its current status.
type SeasonalStylistForecast struct {
	Code    string
	Label   string
	Name    string
	Summary string
	Ceiling float64
	Status  SeasonalStylistForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalStylistForecast) IsTerminal() bool {
	switch s.Status {
	case SeasonalStylistForecastStatusRetired:
		return true
	}
	return false
}

func (s *SeasonalStylistForecast) CanMoveTo(next SeasonalStylistForecastStatus) bool {
	switch s.Status {
	case SeasonalStylistForecastStatusCreated:
		switch next {
		case SeasonalStylistForecastStatusRetired:
			return true
		}
		return false
	case SeasonalStylistForecastStatusValidated:
		switch next {
		case SeasonalStylistForecastStatusRetired:
			return true
		}
		return false
	case SeasonalStylistForecastStatusPublished:
		return next == SeasonalStylistForecastStatusRetired
	}
	return false
}

func (s *SeasonalStylistForecast) MoveTo(next SeasonalStylistForecastStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal stylist forecast %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalStylistForecast) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SeasonalStylistForecast) MeasuredValue() float64 {
	return s.Ceiling
}

func (s *SeasonalStylistForecast) Copy() *SeasonalStylistForecast {
	return &SeasonalStylistForecast{
		Code:    s.Code,
		Label:   s.Label,
		Name:    s.Name,
		Summary: s.Summary,
		Ceiling: s.Ceiling,
		Status:  s.Status,
	}
}

func (s *SeasonalStylistForecast) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalStylistForecast starts a seasonal stylist forecast in status created.
func NewSeasonalStylistForecast(code string, label string) *SeasonalStylistForecast {
	return &SeasonalStylistForecast{
		Code:    code,
		Label:   label,
		Name:    "",
		Summary: "",
		Ceiling: 0.0,
		Status:  SeasonalStylistForecastStatusCreated,
	}
}

// SeasonalStylistForecastStore keeps seasonal stylist forecasts by code.
type SeasonalStylistForecastStore interface {
	Find(code string) (*SeasonalStylistForecast, bool)
	Save(item *SeasonalStylistForecast)
	Remove(code string) bool
	List() []*SeasonalStylistForecast
}

// MemorySeasonalStylistForecastStore keeps records in memory, in the order they were first saved.
type MemorySeasonalStylistForecastStore struct {
	Items map[string]*SeasonalStylistForecast
	Order []string
}

var _ SeasonalStylistForecastStore = (*MemorySeasonalStylistForecastStore)(nil)

func (m *MemorySeasonalStylistForecastStore) Find(code string) (*SeasonalStylistForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalStylistForecastStore) Save(item *SeasonalStylistForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalStylistForecastStore) Remove(code string) bool {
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

func (m *MemorySeasonalStylistForecastStore) List() []*SeasonalStylistForecast {
	out := []*SeasonalStylistForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalStylistForecastStore() SeasonalStylistForecastStore {
	return &MemorySeasonalStylistForecastStore{Items: map[string]*SeasonalStylistForecast{}, Order: []string{}}
}

// CachedSeasonalStylistForecastStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalStylistForecastStore struct {
	Inner  SeasonalStylistForecastStore
	Cache  *cache.TTLCache[*SeasonalStylistForecast]
	Hits   int
	Misses int
}

var _ SeasonalStylistForecastStore = (*CachedSeasonalStylistForecastStore)(nil)

func (c *CachedSeasonalStylistForecastStore) Find(code string) (*SeasonalStylistForecast, bool) {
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

func (c *CachedSeasonalStylistForecastStore) Save(item *SeasonalStylistForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalStylistForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalStylistForecastStore) List() []*SeasonalStylistForecast {
	return c.Inner.List()
}

func NewCachedSeasonalStylistForecastStore(inner SeasonalStylistForecastStore, ttl int, clockValue clock.Clock) SeasonalStylistForecastStore {
	return &CachedSeasonalStylistForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalStylistForecast](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalStylistForecastQuery selects seasonal stylist forecasts. Empty fields match all.
type SeasonalStylistForecastQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *SeasonalStylistForecastQuery) Matches(item *SeasonalStylistForecast) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalStylistForecastQuery) Apply(items []*SeasonalStylistForecast) []*SeasonalStylistForecast {
	matched := collections.Filter(items, func(candidate *SeasonalStylistForecast) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalStylistForecasts(store SeasonalStylistForecastStore, query *SeasonalStylistForecastQuery) []*SeasonalStylistForecast {
	return query.Apply(store.List())
}

// SeasonalStylistForecastView how screens and exports show a seasonal stylist forecast.
type SeasonalStylistForecastView struct {
	Code        string
	LabelText   string
	Name        string
	SummaryText string
	Ceiling     string
	StatusLabel string
}

func ToSeasonalStylistForecastView(item *SeasonalStylistForecast) *SeasonalStylistForecastView {
	return &SeasonalStylistForecastView{
		Code:        text.Truncate(item.Code, 40),
		LabelText:   text.Truncate(item.Label, 80),
		Name:        text.Truncate(item.Name, 120),
		SummaryText: item.Summary,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalStylistForecastViews(items []*SeasonalStylistForecast) []*SeasonalStylistForecastView {
	views := []*SeasonalStylistForecastView{}
	for _, item := range items {
		views = append(views, ToSeasonalStylistForecastView(item))
	}
	return views
}

func SumSeasonalStylistForecastView(view *SeasonalStylistForecastView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCeiling, nil
}

// SeasonalStylistForecastReport totals of seasonal stylist forecasts by label.
type SeasonalStylistForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalStylistForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalStylistForecastReport) Render() string {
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

func BuildSeasonalStylistForecastReport(title string, items []*SeasonalStylistForecast, clockValue clock.Clock) *SeasonalStylistForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &SeasonalStylistForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalStylistForecastBudgetFit counts how many amounts fit in a budget of 22488.0, in order.
func SeasonalStylistForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22488.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SeasonalStylistForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func SeasonalStylistForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeSeasonalStylistForecast runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalStylistForecast() int {
	policy := retry.DefaultPolicy("seasonal-stylist-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
