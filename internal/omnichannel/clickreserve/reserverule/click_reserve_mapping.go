package reserverule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveMappingStatus where a click reserve mapping is in its life cycle.
type ClickReserveMappingStatus string

const (
	ClickReserveMappingStatusDraft     ClickReserveMappingStatus = "draft"
	ClickReserveMappingStatusPending   ClickReserveMappingStatus = "pending"
	ClickReserveMappingStatusActive    ClickReserveMappingStatus = "active"
	ClickReserveMappingStatusSuspended ClickReserveMappingStatus = "suspended"
	ClickReserveMappingStatusClosed    ClickReserveMappingStatus = "closed"
)

// ClickReserveMapping is a click reserve mapping as the click reserve team keeps it.
type ClickReserveMapping struct {
	Code      string
	Title     string
	UnitPrice float64
	Timezone  string
	Pinned    bool
	GraceDays int
	PromoCode string
	Margin    float64
	Status    ClickReserveMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveMapping) IsTerminal() bool {
	switch c.Status {
	case ClickReserveMappingStatusClosed:
		return true
	}
	return false
}

func (c *ClickReserveMapping) CanMoveTo(next ClickReserveMappingStatus) bool {
	switch c.Status {
	case ClickReserveMappingStatusDraft:
		return next == ClickReserveMappingStatusSuspended
	case ClickReserveMappingStatusPending:
		return next == ClickReserveMappingStatusClosed
	case ClickReserveMappingStatusActive:
		return next == ClickReserveMappingStatusClosed
	case ClickReserveMappingStatusSuspended:
		switch next {
		case ClickReserveMappingStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveMapping) MoveTo(next ClickReserveMappingStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve mapping %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveMapping) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ClickReserveMapping) ProjectedValue() float64 {
	return math.Round(c.Margin*float64(c.GraceDays)*100) / 100
}

func (c *ClickReserveMapping) Copy() *ClickReserveMapping {
	return &ClickReserveMapping{
		Code:      c.Code,
		Title:     c.Title,
		UnitPrice: c.UnitPrice,
		Timezone:  c.Timezone,
		Pinned:    c.Pinned,
		GraceDays: c.GraceDays,
		PromoCode: c.PromoCode,
		Margin:    c.Margin,
		Status:    c.Status,
	}
}

func (c *ClickReserveMapping) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClickReserveMapping starts a click reserve mapping in status draft.
func NewClickReserveMapping(code string, title string) *ClickReserveMapping {
	return &ClickReserveMapping{
		Code:      code,
		Title:     title,
		UnitPrice: 0.0,
		Timezone:  "",
		Pinned:    false,
		GraceDays: 0,
		PromoCode: "",
		Margin:    0.0,
		Status:    ClickReserveMappingStatusDraft,
	}
}

// ClickReserveMappingStore keeps click reserve mappings by code.
type ClickReserveMappingStore interface {
	Find(code string) (*ClickReserveMapping, bool)
	Save(item *ClickReserveMapping)
	Remove(code string) bool
	List() []*ClickReserveMapping
}

// MemoryClickReserveMappingStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveMappingStore struct {
	Items map[string]*ClickReserveMapping
	Order []string
}

var _ ClickReserveMappingStore = (*MemoryClickReserveMappingStore)(nil)

func (m *MemoryClickReserveMappingStore) Find(code string) (*ClickReserveMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveMappingStore) Save(item *ClickReserveMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveMappingStore) Remove(code string) bool {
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

func (m *MemoryClickReserveMappingStore) List() []*ClickReserveMapping {
	out := []*ClickReserveMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveMappingStore() ClickReserveMappingStore {
	return &MemoryClickReserveMappingStore{Items: map[string]*ClickReserveMapping{}, Order: []string{}}
}

// CachedClickReserveMappingStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveMappingStore struct {
	Inner  ClickReserveMappingStore
	Cache  *cache.TTLCache[*ClickReserveMapping]
	Hits   int
	Misses int
}

var _ ClickReserveMappingStore = (*CachedClickReserveMappingStore)(nil)

func (c *CachedClickReserveMappingStore) Find(code string) (*ClickReserveMapping, bool) {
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

func (c *CachedClickReserveMappingStore) Save(item *ClickReserveMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveMappingStore) List() []*ClickReserveMapping {
	return c.Inner.List()
}

func NewCachedClickReserveMappingStore(inner ClickReserveMappingStore, ttl int, clockValue clock.Clock) ClickReserveMappingStore {
	return &CachedClickReserveMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveMappingQuery selects click reserve mappings. Empty fields match all.
type ClickReserveMappingQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *ClickReserveMappingQuery) Matches(item *ClickReserveMapping) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveMappingQuery) Apply(items []*ClickReserveMapping) []*ClickReserveMapping {
	matched := collections.Filter(items, func(candidate *ClickReserveMapping) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveMappings(store ClickReserveMappingStore, query *ClickReserveMappingQuery) []*ClickReserveMapping {
	return query.Apply(store.List())
}

// ClickReserveMappingModifier is one step of the click reserve mapping calculation.
type ClickReserveMappingModifier interface {
	Describe() string
	Adjust(item *ClickReserveMapping, value float64) float64
}

type TieredClickReserveMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveMappingModifier = (*TieredClickReserveMappingAdjuster)(nil)

func (tcrma *TieredClickReserveMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrma.Bounds))
}

func (tcrma *TieredClickReserveMappingAdjuster) Adjust(item *ClickReserveMapping, value float64) float64 {
	for index := range len(tcrma.Bounds) {
		if value <= tcrma.Bounds[index] && index < len(tcrma.Rates) {
			return value * tcrma.Rates[index]
		}
	}
	return value
}

type CapClickReserveMappingAdjuster struct {
	Cap float64
}

var _ ClickReserveMappingModifier = (*CapClickReserveMappingAdjuster)(nil)

func (c *CapClickReserveMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveMappingAdjuster) Adjust(item *ClickReserveMapping, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedClickReserveMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveMappingModifier = (*FlaggedClickReserveMappingAdjuster)(nil)

func (f *FlaggedClickReserveMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveMappingAdjuster) Adjust(item *ClickReserveMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ClickReserveMappingEngine runs the click reserve mapping steps in order and keeps a trace of each.
type ClickReserveMappingEngine struct {
	Steps   []ClickReserveMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveMappingEngine) Compute(item *ClickReserveMapping) float64 {
	current := item.ProjectedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClickReserveMappingEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveMappingEngine) EvaluateAll(items []*ClickReserveMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClickReserveMappingEngine(flagsValue *flags.Registry) *ClickReserveMappingEngine {
	return &ClickReserveMappingEngine{
		Steps: []ClickReserveMappingModifier{
			&TieredClickReserveMappingAdjuster{
				Bounds: []float64{2802.0, 8563.0, 9350.0},
				Rates:  []float64{0.87, 1.04, 0.99},
			},
			&CapClickReserveMappingAdjuster{Cap: 45508.0},
			&FlaggedClickReserveMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-mapping-pending",
				Percent: -7.3,
			},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 95444.4,
	}
}

// ClickReserveMappingView how screens and exports show a click reserve mapping.
type ClickReserveMappingView struct {
	CodeText      string
	Title         string
	UnitPrice     string
	TimezoneText  string
	PinnedText    string
	GraceDaysText string
	PromoCode     string
	Margin        string
	StatusLabel   string
}

func ToClickReserveMappingView(item *ClickReserveMapping) *ClickReserveMappingView {
	return &ClickReserveMappingView{
		CodeText:      item.Code,
		Title:         item.Title,
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		TimezoneText:  text.Truncate(item.Timezone, 120),
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		PromoCode:     item.PromoCode,
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveMappingViews(items []*ClickReserveMapping) []*ClickReserveMappingView {
	views := []*ClickReserveMappingView{}
	for _, item := range items {
		views = append(views, ToClickReserveMappingView(item))
	}
	return views
}

func SumClickReserveMappingView(view *ClickReserveMappingView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedUnitPrice + float64(parsedGraceDays) + parsedMargin, nil
}

// ClickReserveMappingReport totals of click reserve mappings by title.
type ClickReserveMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveMappingReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClickReserveMappingReport(title string, items []*ClickReserveMapping, clockValue clock.Clock) *ClickReserveMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &ClickReserveMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveMappingBudgetFit counts how many amounts fit in a budget of 14814.0, in order.
func ClickReserveMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14814.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReserveMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ClassifyClickReserveMapping names the band a click reserve mapping score falls in.
func ClassifyClickReserveMapping(score float64) string {
	if score < 42.4 {
		return "low"
	}
	if score < 45.9 {
		return "critical"
	}
	if score < 65.2 {
		return "watch"
	}
	return "elevated"
}
