// Package window holds the catalog feed window records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package window

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedWindowStatus where a catalog feed window is in its life cycle.
type CatalogFeedWindowStatus string

const (
	CatalogFeedWindowStatusDraft     CatalogFeedWindowStatus = "draft"
	CatalogFeedWindowStatusPending   CatalogFeedWindowStatus = "pending"
	CatalogFeedWindowStatusActive    CatalogFeedWindowStatus = "active"
	CatalogFeedWindowStatusSuspended CatalogFeedWindowStatus = "suspended"
	CatalogFeedWindowStatusClosed    CatalogFeedWindowStatus = "closed"
)

// CatalogFeedWindow is one catalog feed window, with what the planners need to act on it.
type CatalogFeedWindow struct {
	Code         string
	Name         string
	Segment      string
	UpdatedAt    int
	GraceDays    int
	LeadTimeDays int
	Notes        string
	Locale       string
	Unit         string
	Category     string
	ReorderPoint int
	Status       CatalogFeedWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedWindow) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedWindowStatusClosed:
		return true
	}
	return false
}

func (c *CatalogFeedWindow) CanMoveTo(next CatalogFeedWindowStatus) bool {
	switch c.Status {
	case CatalogFeedWindowStatusDraft:
		switch next {
		case CatalogFeedWindowStatusPending, CatalogFeedWindowStatusSuspended:
			return true
		}
		return false
	case CatalogFeedWindowStatusPending:
		switch next {
		case CatalogFeedWindowStatusActive, CatalogFeedWindowStatusClosed:
			return true
		}
		return false
	case CatalogFeedWindowStatusActive:
		switch next {
		case CatalogFeedWindowStatusSuspended, CatalogFeedWindowStatusClosed:
			return true
		}
		return false
	case CatalogFeedWindowStatusSuspended:
		return next == CatalogFeedWindowStatusClosed
	}
	return false
}

func (c *CatalogFeedWindow) MoveTo(next CatalogFeedWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedWindow) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CatalogFeedWindow) WeightedValue() float64 {
	return math.Round(float64(c.GraceDays)*float64(c.UpdatedAt)*100) / 100
}

func (c *CatalogFeedWindow) Copy() *CatalogFeedWindow {
	return &CatalogFeedWindow{
		Code:         c.Code,
		Name:         c.Name,
		Segment:      c.Segment,
		UpdatedAt:    c.UpdatedAt,
		GraceDays:    c.GraceDays,
		LeadTimeDays: c.LeadTimeDays,
		Notes:        c.Notes,
		Locale:       c.Locale,
		Unit:         c.Unit,
		Category:     c.Category,
		ReorderPoint: c.ReorderPoint,
		Status:       c.Status,
	}
}

func (c *CatalogFeedWindow) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCatalogFeedWindow starts a catalog feed window in status draft.
func NewCatalogFeedWindow(code string, name string) *CatalogFeedWindow {
	return &CatalogFeedWindow{
		Code:         code,
		Name:         name,
		Segment:      "",
		UpdatedAt:    0,
		GraceDays:    0,
		LeadTimeDays: 0,
		Notes:        "",
		Locale:       "",
		Unit:         "",
		Category:     "",
		ReorderPoint: 0,
		Status:       CatalogFeedWindowStatusDraft,
	}
}

// CatalogFeedWindowStore keeps catalog feed windows by code.
type CatalogFeedWindowStore interface {
	Find(code string) (*CatalogFeedWindow, bool)
	Save(item *CatalogFeedWindow)
	Remove(code string) bool
	List() []*CatalogFeedWindow
}

// MemoryCatalogFeedWindowStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedWindowStore struct {
	Items map[string]*CatalogFeedWindow
	Order []string
}

var _ CatalogFeedWindowStore = (*MemoryCatalogFeedWindowStore)(nil)

func (m *MemoryCatalogFeedWindowStore) Find(code string) (*CatalogFeedWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedWindowStore) Save(item *CatalogFeedWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedWindowStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedWindowStore) List() []*CatalogFeedWindow {
	out := []*CatalogFeedWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedWindowStore() CatalogFeedWindowStore {
	return &MemoryCatalogFeedWindowStore{Items: map[string]*CatalogFeedWindow{}, Order: []string{}}
}

// CachedCatalogFeedWindowStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedWindowStore struct {
	Inner  CatalogFeedWindowStore
	Cache  *cache.TTLCache[*CatalogFeedWindow]
	Hits   int
	Misses int
}

var _ CatalogFeedWindowStore = (*CachedCatalogFeedWindowStore)(nil)

func (c *CachedCatalogFeedWindowStore) Find(code string) (*CatalogFeedWindow, bool) {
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

func (c *CachedCatalogFeedWindowStore) Save(item *CatalogFeedWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedWindowStore) List() []*CatalogFeedWindow {
	return c.Inner.List()
}

func NewCachedCatalogFeedWindowStore(inner CatalogFeedWindowStore, ttl int, clockValue clock.Clock) CatalogFeedWindowStore {
	return &CachedCatalogFeedWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedWindowQuery selects catalog feed windows. Empty fields match all.
type CatalogFeedWindowQuery struct {
	Segment         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *CatalogFeedWindowQuery) Matches(item *CatalogFeedWindow) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedWindowQuery) Apply(items []*CatalogFeedWindow) []*CatalogFeedWindow {
	matched := collections.Filter(items, func(candidate *CatalogFeedWindow) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedWindows(store CatalogFeedWindowStore, query *CatalogFeedWindowQuery) []*CatalogFeedWindow {
	return query.Apply(store.List())
}

// CatalogFeedWindowStep is one step of the catalog feed window calculation.
type CatalogFeedWindowStep interface {
	Describe() string
	Adjust(item *CatalogFeedWindow, value float64) float64
}

type MinimumCatalogFeedWindowAdjuster struct {
	Minimum float64
}

var _ CatalogFeedWindowStep = (*MinimumCatalogFeedWindowAdjuster)(nil)

func (m *MinimumCatalogFeedWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedWindowAdjuster) Adjust(item *CatalogFeedWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SegmentCatalogFeedWindowAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedWindowStep = (*SegmentCatalogFeedWindowAdjuster)(nil)

func (s *SegmentCatalogFeedWindowAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentCatalogFeedWindowAdjuster) Adjust(item *CatalogFeedWindow, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentCatalogFeedWindowAdjuster struct {
	Percent float64
}

var _ CatalogFeedWindowStep = (*PercentCatalogFeedWindowAdjuster)(nil)

func (p *PercentCatalogFeedWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedWindowAdjuster) Adjust(item *CatalogFeedWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCatalogFeedWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedWindowStep = (*TieredCatalogFeedWindowAdjuster)(nil)

func (tcfwa *TieredCatalogFeedWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfwa.Bounds))
}

func (tcfwa *TieredCatalogFeedWindowAdjuster) Adjust(item *CatalogFeedWindow, value float64) float64 {
	for index := range len(tcfwa.Bounds) {
		if value <= tcfwa.Bounds[index] && index < len(tcfwa.Rates) {
			return value * tcfwa.Rates[index]
		}
	}
	return value
}

// CatalogFeedWindowEngine runs the catalog feed window steps in order and keeps a trace of each.
type CatalogFeedWindowEngine struct {
	Steps   []CatalogFeedWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedWindowEngine) Price(item *CatalogFeedWindow) float64 {
	current := item.WeightedValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CatalogFeedWindowEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedWindowEngine) EvaluateAll(items []*CatalogFeedWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCatalogFeedWindowEngine() *CatalogFeedWindowEngine {
	return &CatalogFeedWindowEngine{
		Steps: []CatalogFeedWindowStep{
			&MinimumCatalogFeedWindowAdjuster{Minimum: 18.9},
			&SegmentCatalogFeedWindowAdjuster{
				Factors: map[string]float64{"south": 1.01, "online": 1.28, "west": 0.95},
			},
			&PercentCatalogFeedWindowAdjuster{Percent: -8.0},
			&TieredCatalogFeedWindowAdjuster{
				Bounds: []float64{761.0, 3433.0, 7433.0},
				Rates:  []float64{1.09, 0.9, 1.02},
			},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 33653.3,
	}
}

// CatalogFeedWindowReport totals of catalog feed windows by segment.
type CatalogFeedWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedWindowReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"segment", "count", "total", "share"})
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

func BuildCatalogFeedWindowReport(title string, items []*CatalogFeedWindow, clockValue clock.Clock) *CatalogFeedWindowReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedWindow) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CatalogFeedWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// CatalogFeedWindowBudgetFit counts how many amounts fit in a budget of 17407.0, in order.
func CatalogFeedWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17407.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCatalogFeedWindow runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedWindow() int {
	policy := retry.DefaultPolicy("catalog-feed-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
