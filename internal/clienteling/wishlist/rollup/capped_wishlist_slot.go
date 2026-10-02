package rollup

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

// CappedWishlistSlotStatus where a capped wishlist slot is in its life cycle.
type CappedWishlistSlotStatus string

const (
	CappedWishlistSlotStatusDraft     CappedWishlistSlotStatus = "draft"
	CappedWishlistSlotStatusPending   CappedWishlistSlotStatus = "pending"
	CappedWishlistSlotStatusActive    CappedWishlistSlotStatus = "active"
	CappedWishlistSlotStatusSuspended CappedWishlistSlotStatus = "suspended"
	CappedWishlistSlotStatusClosed    CappedWishlistSlotStatus = "closed"
)

// CappedWishlistSlot is a capped wishlist slot. Its code is unique within a tenant.
type CappedWishlistSlot struct {
	Code       string
	Title      string
	ListPrice  float64
	FloorValue float64
	Phone      string
	Status     CappedWishlistSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedWishlistSlot) IsTerminal() bool {
	switch c.Status {
	case CappedWishlistSlotStatusClosed:
		return true
	}
	return false
}

func (c *CappedWishlistSlot) CanMoveTo(next CappedWishlistSlotStatus) bool {
	switch c.Status {
	case CappedWishlistSlotStatusDraft:
		return next == CappedWishlistSlotStatusPending || next == CappedWishlistSlotStatusClosed
	case CappedWishlistSlotStatusPending:
		switch next {
		case CappedWishlistSlotStatusActive, CappedWishlistSlotStatusSuspended:
			return true
		}
		return false
	case CappedWishlistSlotStatusActive:
		return next == CappedWishlistSlotStatusSuspended || next == CappedWishlistSlotStatusClosed
	case CappedWishlistSlotStatusSuspended:
		switch next {
		case CappedWishlistSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedWishlistSlot) MoveTo(next CappedWishlistSlotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped wishlist slot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedWishlistSlot) Label() string {
	return fmt.Sprintf("%v %v", "capped wishlist slot", c.Code)
}

func (c *CappedWishlistSlot) NetValue() float64 {
	return math.Round((c.ListPrice-c.FloorValue)*100) / 100
}

func (c *CappedWishlistSlot) Copy() *CappedWishlistSlot {
	return &CappedWishlistSlot{
		Code:       c.Code,
		Title:      c.Title,
		ListPrice:  c.ListPrice,
		FloorValue: c.FloorValue,
		Phone:      c.Phone,
		Status:     c.Status,
	}
}

func (c *CappedWishlistSlot) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedWishlistSlot starts a capped wishlist slot in status draft.
func NewCappedWishlistSlot(code string, title string) *CappedWishlistSlot {
	return &CappedWishlistSlot{
		Code:       code,
		Title:      title,
		ListPrice:  0.0,
		FloorValue: 0.0,
		Phone:      "",
		Status:     CappedWishlistSlotStatusDraft,
	}
}

// CappedWishlistSlotStore keeps capped wishlist slots by code.
type CappedWishlistSlotStore interface {
	Find(code string) (*CappedWishlistSlot, bool)
	Save(item *CappedWishlistSlot)
	Remove(code string) bool
	List() []*CappedWishlistSlot
}

// MemoryCappedWishlistSlotStore keeps records in memory, in the order they were first saved.
type MemoryCappedWishlistSlotStore struct {
	Items map[string]*CappedWishlistSlot
	Order []string
}

var _ CappedWishlistSlotStore = (*MemoryCappedWishlistSlotStore)(nil)

func (m *MemoryCappedWishlistSlotStore) Find(code string) (*CappedWishlistSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedWishlistSlotStore) Save(item *CappedWishlistSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedWishlistSlotStore) Remove(code string) bool {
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

func (m *MemoryCappedWishlistSlotStore) List() []*CappedWishlistSlot {
	out := []*CappedWishlistSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedWishlistSlotStore() CappedWishlistSlotStore {
	return &MemoryCappedWishlistSlotStore{Items: map[string]*CappedWishlistSlot{}, Order: []string{}}
}

// CachedCappedWishlistSlotStore serves reads from a short-lived cache in front of another store.
type CachedCappedWishlistSlotStore struct {
	Inner  CappedWishlistSlotStore
	Cache  *cache.TTLCache[*CappedWishlistSlot]
	Hits   int
	Misses int
}

var _ CappedWishlistSlotStore = (*CachedCappedWishlistSlotStore)(nil)

func (c *CachedCappedWishlistSlotStore) Find(code string) (*CappedWishlistSlot, bool) {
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

func (c *CachedCappedWishlistSlotStore) Save(item *CappedWishlistSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedWishlistSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedWishlistSlotStore) List() []*CappedWishlistSlot {
	return c.Inner.List()
}

func NewCachedCappedWishlistSlotStore(inner CappedWishlistSlotStore, ttl int, clockValue clock.Clock) CappedWishlistSlotStore {
	return &CachedCappedWishlistSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedWishlistSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedWishlistSlotQuery selects capped wishlist slots. Empty fields match all.
type CappedWishlistSlotQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (c *CappedWishlistSlotQuery) Matches(item *CappedWishlistSlot) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.ListPrice < c.MinListPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedWishlistSlotQuery) Apply(items []*CappedWishlistSlot) []*CappedWishlistSlot {
	matched := collections.Filter(items, func(candidate *CappedWishlistSlot) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedWishlistSlots(store CappedWishlistSlotStore, query *CappedWishlistSlotQuery) []*CappedWishlistSlot {
	return query.Apply(store.List())
}

// CappedWishlistSlotStep is one step of the capped wishlist slot calculation.
type CappedWishlistSlotStep interface {
	Describe() string
	Adjust(item *CappedWishlistSlot, value float64) float64
}

type FlaggedCappedWishlistSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedWishlistSlotStep = (*FlaggedCappedWishlistSlotAdjuster)(nil)

func (f *FlaggedCappedWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedWishlistSlotAdjuster) Adjust(item *CappedWishlistSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCappedWishlistSlotAdjuster struct {
	Cap float64
}

var _ CappedWishlistSlotStep = (*CapCappedWishlistSlotAdjuster)(nil)

func (c *CapCappedWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedWishlistSlotAdjuster) Adjust(item *CappedWishlistSlot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCappedWishlistSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedWishlistSlotStep = (*TieredCappedWishlistSlotAdjuster)(nil)

func (tcwsa *TieredCappedWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcwsa.Bounds))
}

func (tcwsa *TieredCappedWishlistSlotAdjuster) Adjust(item *CappedWishlistSlot, value float64) float64 {
	for index := range len(tcwsa.Bounds) {
		if value <= tcwsa.Bounds[index] && index < len(tcwsa.Rates) {
			return value * tcwsa.Rates[index]
		}
	}
	return value
}

// CappedWishlistSlotEngine runs the capped wishlist slot steps in order and keeps a trace of each.
type CappedWishlistSlotEngine struct {
	Steps   []CappedWishlistSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedWishlistSlotEngine) Compute(item *CappedWishlistSlot) float64 {
	current := item.NetValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedWishlistSlotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedWishlistSlotEngine) EvaluateAll(items []*CappedWishlistSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedWishlistSlotEngine(flagsValue *flags.Registry) *CappedWishlistSlotEngine {
	return &CappedWishlistSlotEngine{
		Steps: []CappedWishlistSlotStep{
			&FlaggedCappedWishlistSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-wishlist-slot-manual",
				Percent: 4.6,
			},
			&CapCappedWishlistSlotAdjuster{Cap: 17716.0},
			&TieredCappedWishlistSlotAdjuster{
				Bounds: []float64{685.0, 808.0, 971.0, 3559.0},
				Rates:  []float64{0.86, 0.96, 1.11, 1.04},
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 4901.0,
	}
}

// CappedWishlistSlotView how screens and exports show a capped wishlist slot.
type CappedWishlistSlotView struct {
	Code        string
	Title       string
	ListPrice   string
	FloorValue  string
	Phone       string
	StatusLabel string
}

func ToCappedWishlistSlotView(item *CappedWishlistSlot) *CappedWishlistSlotView {
	return &CappedWishlistSlotView{
		Code:        item.Code,
		Title:       item.Title,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Phone:       item.Phone,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedWishlistSlotViews(items []*CappedWishlistSlot) []*CappedWishlistSlotView {
	views := []*CappedWishlistSlotView{}
	for _, item := range items {
		views = append(views, ToCappedWishlistSlotView(item))
	}
	return views
}

func SumCappedWishlistSlotView(view *CappedWishlistSlotView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedListPrice + parsedFloorValue, nil
}

// CappedWishlistSlotReport totals of capped wishlist slots by title.
type CappedWishlistSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedWishlistSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedWishlistSlotReport) Render() string {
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

func BuildCappedWishlistSlotReport(title string, items []*CappedWishlistSlot, clockValue clock.Clock) *CappedWishlistSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &CappedWishlistSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeCappedWishlistSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CappedWishlistSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
