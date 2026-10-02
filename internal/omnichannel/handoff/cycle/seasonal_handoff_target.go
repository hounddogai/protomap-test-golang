package cycle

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

// SeasonalHandoffTargetStatus where a seasonal handoff target is in its life cycle.
type SeasonalHandoffTargetStatus string

const (
	SeasonalHandoffTargetStatusCreated   SeasonalHandoffTargetStatus = "created"
	SeasonalHandoffTargetStatusValidated SeasonalHandoffTargetStatus = "validated"
	SeasonalHandoffTargetStatusPublished SeasonalHandoffTargetStatus = "published"
	SeasonalHandoffTargetStatusRetired   SeasonalHandoffTargetStatus = "retired"
)

// SeasonalHandoffTarget is the record of a seasonal handoff target and its current status.
type SeasonalHandoffTarget struct {
	Code       string
	Name       string
	Title      string
	FloorValue float64
	GraceDays  int
	Summary    string
	Limit      int
	Rate       float64
	Status     SeasonalHandoffTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalHandoffTarget) IsTerminal() bool {
	switch s.Status {
	case SeasonalHandoffTargetStatusRetired:
		return true
	}
	return false
}

func (s *SeasonalHandoffTarget) CanMoveTo(next SeasonalHandoffTargetStatus) bool {
	switch s.Status {
	case SeasonalHandoffTargetStatusCreated:
		switch next {
		case SeasonalHandoffTargetStatusValidated, SeasonalHandoffTargetStatusRetired:
			return true
		}
		return false
	case SeasonalHandoffTargetStatusValidated:
		switch next {
		case SeasonalHandoffTargetStatusRetired:
			return true
		}
		return false
	case SeasonalHandoffTargetStatusPublished:
		return next == SeasonalHandoffTargetStatusRetired
	}
	return false
}

func (s *SeasonalHandoffTarget) MoveTo(next SeasonalHandoffTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal handoff target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalHandoffTarget) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *SeasonalHandoffTarget) NetVolume() float64 {
	return math.Round((s.FloorValue+float64(s.GraceDays))*100) / 100
}

func (s *SeasonalHandoffTarget) Copy() *SeasonalHandoffTarget {
	return &SeasonalHandoffTarget{
		Code:       s.Code,
		Name:       s.Name,
		Title:      s.Title,
		FloorValue: s.FloorValue,
		GraceDays:  s.GraceDays,
		Summary:    s.Summary,
		Limit:      s.Limit,
		Rate:       s.Rate,
		Status:     s.Status,
	}
}

func (s *SeasonalHandoffTarget) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSeasonalHandoffTarget starts a seasonal handoff target in status created.
func NewSeasonalHandoffTarget(code string, name string) *SeasonalHandoffTarget {
	return &SeasonalHandoffTarget{
		Code:       code,
		Name:       name,
		Title:      "",
		FloorValue: 0.0,
		GraceDays:  0,
		Summary:    "",
		Limit:      0,
		Rate:       0.0,
		Status:     SeasonalHandoffTargetStatusCreated,
	}
}

// SeasonalHandoffTargetStore keeps seasonal handoff targets by code.
type SeasonalHandoffTargetStore interface {
	Find(code string) (*SeasonalHandoffTarget, bool)
	Save(item *SeasonalHandoffTarget)
	Remove(code string) bool
	List() []*SeasonalHandoffTarget
}

// MemorySeasonalHandoffTargetStore keeps records in memory, in the order they were first saved.
type MemorySeasonalHandoffTargetStore struct {
	Items map[string]*SeasonalHandoffTarget
	Order []string
}

var _ SeasonalHandoffTargetStore = (*MemorySeasonalHandoffTargetStore)(nil)

func (m *MemorySeasonalHandoffTargetStore) Find(code string) (*SeasonalHandoffTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalHandoffTargetStore) Save(item *SeasonalHandoffTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalHandoffTargetStore) Remove(code string) bool {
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

func (m *MemorySeasonalHandoffTargetStore) List() []*SeasonalHandoffTarget {
	out := []*SeasonalHandoffTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalHandoffTargetStore() SeasonalHandoffTargetStore {
	return &MemorySeasonalHandoffTargetStore{Items: map[string]*SeasonalHandoffTarget{}, Order: []string{}}
}

// CachedSeasonalHandoffTargetStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalHandoffTargetStore struct {
	Inner  SeasonalHandoffTargetStore
	Cache  *cache.TTLCache[*SeasonalHandoffTarget]
	Hits   int
	Misses int
}

var _ SeasonalHandoffTargetStore = (*CachedSeasonalHandoffTargetStore)(nil)

func (c *CachedSeasonalHandoffTargetStore) Find(code string) (*SeasonalHandoffTarget, bool) {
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

func (c *CachedSeasonalHandoffTargetStore) Save(item *SeasonalHandoffTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalHandoffTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalHandoffTargetStore) List() []*SeasonalHandoffTarget {
	return c.Inner.List()
}

func NewCachedSeasonalHandoffTargetStore(inner SeasonalHandoffTargetStore, ttl int, clockValue clock.Clock) SeasonalHandoffTargetStore {
	return &CachedSeasonalHandoffTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalHandoffTarget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalHandoffTargetQuery selects seasonal handoff targets. Empty fields match all.
type SeasonalHandoffTargetQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (s *SeasonalHandoffTargetQuery) Matches(item *SeasonalHandoffTarget) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Rate < s.MinRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalHandoffTargetQuery) Apply(items []*SeasonalHandoffTarget) []*SeasonalHandoffTarget {
	matched := collections.Filter(items, func(candidate *SeasonalHandoffTarget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalHandoffTargets(store SeasonalHandoffTargetStore, query *SeasonalHandoffTargetQuery) []*SeasonalHandoffTarget {
	return query.Apply(store.List())
}

// SeasonalHandoffTargetFactor is one step of the seasonal handoff target calculation.
type SeasonalHandoffTargetFactor interface {
	Describe() string
	Adjust(item *SeasonalHandoffTarget, value float64) float64
}

type TieredSeasonalHandoffTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalHandoffTargetFactor = (*TieredSeasonalHandoffTargetAdjuster)(nil)

func (tshta *TieredSeasonalHandoffTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tshta.Bounds))
}

func (tshta *TieredSeasonalHandoffTargetAdjuster) Adjust(item *SeasonalHandoffTarget, value float64) float64 {
	for index := range len(tshta.Bounds) {
		if value <= tshta.Bounds[index] && index < len(tshta.Rates) {
			return value * tshta.Rates[index]
		}
	}
	return value
}

type MinimumSeasonalHandoffTargetAdjuster struct {
	Minimum float64
}

var _ SeasonalHandoffTargetFactor = (*MinimumSeasonalHandoffTargetAdjuster)(nil)

func (m *MinimumSeasonalHandoffTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalHandoffTargetAdjuster) Adjust(item *SeasonalHandoffTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SeasonalHandoffTargetLimitOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalHandoffTargetFactor = (*SeasonalHandoffTargetLimitOffsetAdjuster)(nil)

func (s *SeasonalHandoffTargetLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", s.Weight)
}

func (s *SeasonalHandoffTargetLimitOffsetAdjuster) Adjust(item *SeasonalHandoffTarget, value float64) float64 {
	return value + float64(item.Limit)*s.Weight
}

// SeasonalHandoffTargetEngine runs the seasonal handoff target steps in order and keeps a trace of each.
type SeasonalHandoffTargetEngine struct {
	Steps   []SeasonalHandoffTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalHandoffTargetEngine) Price(item *SeasonalHandoffTarget) float64 {
	current := item.NetVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalHandoffTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalHandoffTargetEngine) EvaluateAll(items []*SeasonalHandoffTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalHandoffTargetEngine() *SeasonalHandoffTargetEngine {
	return &SeasonalHandoffTargetEngine{
		Steps: []SeasonalHandoffTargetFactor{
			&TieredSeasonalHandoffTargetAdjuster{
				Bounds: []float64{2053.0, 8285.0},
				Rates:  []float64{1.09, 0.98},
			},
			&MinimumSeasonalHandoffTargetAdjuster{Minimum: 19.5},
			&SeasonalHandoffTargetLimitOffsetAdjuster{Weight: 1.22},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 35523.4,
	}
}

// SeasonalHandoffTargetView how screens and exports show a seasonal handoff target.
type SeasonalHandoffTargetView struct {
	Code        string
	Name        string
	Title       string
	FloorValue  string
	GraceDays   string
	SummaryText string
	Limit       string
	RateText    string
	StatusLabel string
}

func ToSeasonalHandoffTargetView(item *SeasonalHandoffTarget) *SeasonalHandoffTargetView {
	return &SeasonalHandoffTargetView{
		Code:        item.Code,
		Name:        item.Name,
		Title:       item.Title,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		SummaryText: item.Summary,
		Limit:       strconv.Itoa(item.Limit),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalHandoffTargetViews(items []*SeasonalHandoffTarget) []*SeasonalHandoffTargetView {
	views := []*SeasonalHandoffTargetView{}
	for _, item := range items {
		views = append(views, ToSeasonalHandoffTargetView(item))
	}
	return views
}

func SumSeasonalHandoffTargetView(view *SeasonalHandoffTargetView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedFloorValue + float64(parsedGraceDays) + float64(parsedLimit), nil
}

// SeasonalHandoffTargetReport totals of seasonal handoff targets by name.
type SeasonalHandoffTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalHandoffTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalHandoffTargetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildSeasonalHandoffTargetReport(title string, items []*SeasonalHandoffTarget, clockValue clock.Clock) *SeasonalHandoffTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &SeasonalHandoffTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeSeasonalHandoffTargetCode puts a seasonal handoff target code in its canonical SHT- form.
func NormalizeSeasonalHandoffTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SHT-") {
		return clean
	}
	return fmt.Sprintf("SHT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SeasonalHandoffTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifySeasonalHandoffTarget names the band a seasonal handoff target score falls in.
func ClassifySeasonalHandoffTarget(score float64) string {
	if score < 11.7 {
		return "minimal"
	}
	if score < 28.5 {
		return "elevated"
	}
	if score < 78.4 {
		return "critical"
	}
	if score < 93.5 {
		return "medium"
	}
	return "low"
}

// ProbeSeasonalHandoffTarget runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalHandoffTarget() int {
	policy := retry.DefaultPolicy("seasonal-handoff-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
