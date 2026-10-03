// Package basketwindow holds the manual basket window records of insights's basket work, and the rules,
// stores, and calculations around them.
package basketwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualBasketWindowStatus where a manual basket window is in its life cycle.
type ManualBasketWindowStatus string

const (
	ManualBasketWindowStatusIdle     ManualBasketWindowStatus = "idle"
	ManualBasketWindowStatusWarming  ManualBasketWindowStatus = "warming"
	ManualBasketWindowStatusReady    ManualBasketWindowStatus = "ready"
	ManualBasketWindowStatusDraining ManualBasketWindowStatus = "draining"
	ManualBasketWindowStatusStopped  ManualBasketWindowStatus = "stopped"
)

// ManualBasketWindow is a manual basket window. Its code is unique within a tenant.
type ManualBasketWindow struct {
	Code      string
	Title     string
	ExpiresAt int
	Attempts  int
	Amount    float64
	Status    ManualBasketWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualBasketWindow) IsTerminal() bool {
	switch m.Status {
	case ManualBasketWindowStatusStopped:
		return true
	}
	return false
}

func (m *ManualBasketWindow) CanMoveTo(next ManualBasketWindowStatus) bool {
	switch m.Status {
	case ManualBasketWindowStatusIdle:
		return next == ManualBasketWindowStatusDraining
	case ManualBasketWindowStatusWarming:
		return next == ManualBasketWindowStatusReady || next == ManualBasketWindowStatusStopped
	case ManualBasketWindowStatusReady:
		switch next {
		case ManualBasketWindowStatusDraining, ManualBasketWindowStatusStopped:
			return true
		}
		return false
	case ManualBasketWindowStatusDraining:
		switch next {
		case ManualBasketWindowStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (m *ManualBasketWindow) MoveTo(next ManualBasketWindowStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual basket window %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *ManualBasketWindow) Label() string {
	return fmt.Sprintf("%v %v", "manual basket window", m.Code)
}

func (m *ManualBasketWindow) ProjectedVolume() float64 {
	return math.Round((float64(m.ExpiresAt)-float64(m.Attempts))*100) / 100
}

func (m *ManualBasketWindow) Copy() *ManualBasketWindow {
	return &ManualBasketWindow{
		Code:      m.Code,
		Title:     m.Title,
		ExpiresAt: m.ExpiresAt,
		Attempts:  m.Attempts,
		Amount:    m.Amount,
		Status:    m.Status,
	}
}

func (m *ManualBasketWindow) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewManualBasketWindow starts a manual basket window in status idle.
func NewManualBasketWindow(code string, title string) *ManualBasketWindow {
	return &ManualBasketWindow{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		Attempts:  0,
		Amount:    0.0,
		Status:    ManualBasketWindowStatusIdle,
	}
}

// ManualBasketWindowStore keeps manual basket windows by code.
type ManualBasketWindowStore interface {
	Find(code string) (*ManualBasketWindow, bool)
	Save(item *ManualBasketWindow)
	Remove(code string) bool
	List() []*ManualBasketWindow
}

// MemoryManualBasketWindowStore keeps records in memory, in the order they were first saved.
type MemoryManualBasketWindowStore struct {
	Items map[string]*ManualBasketWindow
	Order []string
}

var _ ManualBasketWindowStore = (*MemoryManualBasketWindowStore)(nil)

func (m *MemoryManualBasketWindowStore) Find(code string) (*ManualBasketWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualBasketWindowStore) Save(item *ManualBasketWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualBasketWindowStore) Remove(code string) bool {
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

func (m *MemoryManualBasketWindowStore) List() []*ManualBasketWindow {
	out := []*ManualBasketWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualBasketWindowStore() ManualBasketWindowStore {
	return &MemoryManualBasketWindowStore{Items: map[string]*ManualBasketWindow{}, Order: []string{}}
}

// CachedManualBasketWindowStore serves reads from a short-lived cache in front of another store.
type CachedManualBasketWindowStore struct {
	Inner  ManualBasketWindowStore
	Cache  *cache.TTLCache[*ManualBasketWindow]
	Hits   int
	Misses int
}

var _ ManualBasketWindowStore = (*CachedManualBasketWindowStore)(nil)

func (c *CachedManualBasketWindowStore) Find(code string) (*ManualBasketWindow, bool) {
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

func (c *CachedManualBasketWindowStore) Save(item *ManualBasketWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualBasketWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualBasketWindowStore) List() []*ManualBasketWindow {
	return c.Inner.List()
}

func NewCachedManualBasketWindowStore(inner ManualBasketWindowStore, ttl int, clockValue clock.Clock) ManualBasketWindowStore {
	return &CachedManualBasketWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualBasketWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualBasketWindowQuery selects manual basket windows. Empty fields match all.
type ManualBasketWindowQuery struct {
	Title        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (m *ManualBasketWindowQuery) Matches(item *ManualBasketWindow) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.ExpiresAt < m.MinExpiresAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualBasketWindowQuery) Apply(items []*ManualBasketWindow) []*ManualBasketWindow {
	matched := collections.Filter(items, func(candidate *ManualBasketWindow) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualBasketWindows(store ManualBasketWindowStore, query *ManualBasketWindowQuery) []*ManualBasketWindow {
	return query.Apply(store.List())
}

// ManualBasketWindowFactor is one step of the manual basket window calculation.
type ManualBasketWindowFactor interface {
	Describe() string
	Adjust(item *ManualBasketWindow, value float64) float64
}

type TitleManualBasketWindowAdjuster struct {
	Factors map[string]float64
}

var _ ManualBasketWindowFactor = (*TitleManualBasketWindowAdjuster)(nil)

func (tmbwa *TitleManualBasketWindowAdjuster) Describe() string {
	return "by title"
}

func (tmbwa *TitleManualBasketWindowAdjuster) Adjust(item *ManualBasketWindow, value float64) float64 {
	factor, ok := tmbwa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ManualBasketWindowExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ ManualBasketWindowFactor = (*ManualBasketWindowExpiresAtOffsetAdjuster)(nil)

func (m *ManualBasketWindowExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", m.Weight)
}

func (m *ManualBasketWindowExpiresAtOffsetAdjuster) Adjust(item *ManualBasketWindow, value float64) float64 {
	return value + float64(item.ExpiresAt)*m.Weight
}

type RoundingManualBasketWindowAdjuster struct {
	Step float64
}

var _ ManualBasketWindowFactor = (*RoundingManualBasketWindowAdjuster)(nil)

func (r *RoundingManualBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualBasketWindowAdjuster) Adjust(item *ManualBasketWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedManualBasketWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualBasketWindowFactor = (*FlaggedManualBasketWindowAdjuster)(nil)

func (f *FlaggedManualBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualBasketWindowAdjuster) Adjust(item *ManualBasketWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapManualBasketWindowAdjuster struct {
	Cap float64
}

var _ ManualBasketWindowFactor = (*CapManualBasketWindowAdjuster)(nil)

func (c *CapManualBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualBasketWindowAdjuster) Adjust(item *ManualBasketWindow, value float64) float64 {
	return min(value, c.Cap)
}

// ManualBasketWindowEngine runs the manual basket window steps in order and keeps a trace of each.
type ManualBasketWindowEngine struct {
	Steps   []ManualBasketWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualBasketWindowEngine) Compute(item *ManualBasketWindow) float64 {
	current := item.ProjectedVolume()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualBasketWindowEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualBasketWindowEngine) EvaluateAll(items []*ManualBasketWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualBasketWindowEngine(flagsValue *flags.Registry) *ManualBasketWindowEngine {
	return &ManualBasketWindowEngine{
		Steps: []ManualBasketWindowFactor{
			&TitleManualBasketWindowAdjuster{
				Factors: map[string]float64{"south": 1.01, "online": 0.82, "east": 0.88},
			},
			&ManualBasketWindowExpiresAtOffsetAdjuster{Weight: 0.64},
			&RoundingManualBasketWindowAdjuster{Step: 0.05},
			&FlaggedManualBasketWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-basket-window-global",
				Percent: -3.6,
			},
			&CapManualBasketWindowAdjuster{Cap: 16653.0},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 54992.9,
	}
}

// ManualBasketWindowReport totals of manual basket windows by title.
type ManualBasketWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualBasketWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualBasketWindowReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualBasketWindowReport(title string, items []*ManualBasketWindow, clockValue clock.Clock) *ManualBasketWindowReport {
	groups := collections.GroupBy(items, func(entry *ManualBasketWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualBasketWindow) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualBasketWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ManualBasketWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ManualBasketWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
