// Package cycle holds the competitor quote cycle records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package cycle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteCycleStatus where a competitor quote cycle is in its life cycle.
type CompetitorQuoteCycleStatus string

const (
	CompetitorQuoteCycleStatusDraft     CompetitorQuoteCycleStatus = "draft"
	CompetitorQuoteCycleStatusPending   CompetitorQuoteCycleStatus = "pending"
	CompetitorQuoteCycleStatusActive    CompetitorQuoteCycleStatus = "active"
	CompetitorQuoteCycleStatusSuspended CompetitorQuoteCycleStatus = "suspended"
	CompetitorQuoteCycleStatusClosed    CompetitorQuoteCycleStatus = "closed"
)

// CompetitorQuoteCycle is one competitor quote cycle, with what the planners need to act on it.
type CompetitorQuoteCycle struct {
	Code     string
	Name     string
	SKU      string
	Margin   float64
	VendorID string
	Cost     float64
	Segment  string
	Status   CompetitorQuoteCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteCycle) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteCycleStatusClosed:
		return true
	}
	return false
}

func (c *CompetitorQuoteCycle) CanMoveTo(next CompetitorQuoteCycleStatus) bool {
	switch c.Status {
	case CompetitorQuoteCycleStatusDraft:
		switch next {
		case CompetitorQuoteCycleStatusActive:
			return true
		}
		return false
	case CompetitorQuoteCycleStatusPending:
		switch next {
		case CompetitorQuoteCycleStatusSuspended, CompetitorQuoteCycleStatusClosed:
			return true
		}
		return false
	case CompetitorQuoteCycleStatusActive:
		return next == CompetitorQuoteCycleStatusSuspended || next == CompetitorQuoteCycleStatusClosed
	case CompetitorQuoteCycleStatusSuspended:
		switch next {
		case CompetitorQuoteCycleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteCycle) MoveTo(next CompetitorQuoteCycleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote cycle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteCycle) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote cycle", c.Code)
}

func (c *CompetitorQuoteCycle) AdjustedVolume() float64 {
	return math.Round((c.Margin+c.Cost)*100) / 100
}

func (c *CompetitorQuoteCycle) Copy() *CompetitorQuoteCycle {
	return &CompetitorQuoteCycle{
		Code:     c.Code,
		Name:     c.Name,
		SKU:      c.SKU,
		Margin:   c.Margin,
		VendorID: c.VendorID,
		Cost:     c.Cost,
		Segment:  c.Segment,
		Status:   c.Status,
	}
}

func (c *CompetitorQuoteCycle) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCompetitorQuoteCycle starts a competitor quote cycle in status draft.
func NewCompetitorQuoteCycle(code string, name string) *CompetitorQuoteCycle {
	return &CompetitorQuoteCycle{
		Code:     code,
		Name:     name,
		SKU:      "",
		Margin:   0.0,
		VendorID: "",
		Cost:     0.0,
		Segment:  "",
		Status:   CompetitorQuoteCycleStatusDraft,
	}
}

// CompetitorQuoteCycleStore keeps competitor quote cycles by code.
type CompetitorQuoteCycleStore interface {
	Find(code string) (*CompetitorQuoteCycle, bool)
	Save(item *CompetitorQuoteCycle)
	Remove(code string) bool
	List() []*CompetitorQuoteCycle
}

// MemoryCompetitorQuoteCycleStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteCycleStore struct {
	Items map[string]*CompetitorQuoteCycle
	Order []string
}

var _ CompetitorQuoteCycleStore = (*MemoryCompetitorQuoteCycleStore)(nil)

func (m *MemoryCompetitorQuoteCycleStore) Find(code string) (*CompetitorQuoteCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteCycleStore) Save(item *CompetitorQuoteCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteCycleStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteCycleStore) List() []*CompetitorQuoteCycle {
	out := []*CompetitorQuoteCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteCycleStore() CompetitorQuoteCycleStore {
	return &MemoryCompetitorQuoteCycleStore{Items: map[string]*CompetitorQuoteCycle{}, Order: []string{}}
}

// CachedCompetitorQuoteCycleStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteCycleStore struct {
	Inner  CompetitorQuoteCycleStore
	Cache  *cache.TTLCache[*CompetitorQuoteCycle]
	Hits   int
	Misses int
}

var _ CompetitorQuoteCycleStore = (*CachedCompetitorQuoteCycleStore)(nil)

func (c *CachedCompetitorQuoteCycleStore) Find(code string) (*CompetitorQuoteCycle, bool) {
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

func (c *CachedCompetitorQuoteCycleStore) Save(item *CompetitorQuoteCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteCycleStore) List() []*CompetitorQuoteCycle {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteCycleStore(inner CompetitorQuoteCycleStore, ttl int, clockValue clock.Clock) CompetitorQuoteCycleStore {
	return &CachedCompetitorQuoteCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteCycle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteCycleQuery selects competitor quote cycles. Empty fields match all.
type CompetitorQuoteCycleQuery struct {
	Segment  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *CompetitorQuoteCycleQuery) Matches(item *CompetitorQuoteCycle) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Cost < c.MinCost {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteCycleQuery) Apply(items []*CompetitorQuoteCycle) []*CompetitorQuoteCycle {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteCycle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteCycles(store CompetitorQuoteCycleStore, query *CompetitorQuoteCycleQuery) []*CompetitorQuoteCycle {
	return query.Apply(store.List())
}

// CompetitorQuoteCycleFactor is one step of the competitor quote cycle calculation.
type CompetitorQuoteCycleFactor interface {
	Describe() string
	Adjust(item *CompetitorQuoteCycle, value float64) float64
}

type FlaggedCompetitorQuoteCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteCycleFactor = (*FlaggedCompetitorQuoteCycleAdjuster)(nil)

func (f *FlaggedCompetitorQuoteCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteCycleAdjuster) Adjust(item *CompetitorQuoteCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CompetitorQuoteCycleCostOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteCycleFactor = (*CompetitorQuoteCycleCostOffsetAdjuster)(nil)

func (c *CompetitorQuoteCycleCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", c.Weight)
}

func (c *CompetitorQuoteCycleCostOffsetAdjuster) Adjust(item *CompetitorQuoteCycle, value float64) float64 {
	return value + item.Cost*c.Weight
}

type TieredCompetitorQuoteCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteCycleFactor = (*TieredCompetitorQuoteCycleAdjuster)(nil)

func (tcqca *TieredCompetitorQuoteCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqca.Bounds))
}

func (tcqca *TieredCompetitorQuoteCycleAdjuster) Adjust(item *CompetitorQuoteCycle, value float64) float64 {
	for index := range len(tcqca.Bounds) {
		if value <= tcqca.Bounds[index] && index < len(tcqca.Rates) {
			return value * tcqca.Rates[index]
		}
	}
	return value
}

type CapCompetitorQuoteCycleAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteCycleFactor = (*CapCompetitorQuoteCycleAdjuster)(nil)

func (c *CapCompetitorQuoteCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteCycleAdjuster) Adjust(item *CompetitorQuoteCycle, value float64) float64 {
	return min(value, c.Cap)
}

// CompetitorQuoteCycleEngine runs the competitor quote cycle steps in order and keeps a trace of each.
type CompetitorQuoteCycleEngine struct {
	Steps   []CompetitorQuoteCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteCycleEngine) Price(item *CompetitorQuoteCycle) float64 {
	current := item.AdjustedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteCycleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteCycleEngine) EvaluateAll(items []*CompetitorQuoteCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCompetitorQuoteCycleEngine(flagsValue *flags.Registry) *CompetitorQuoteCycleEngine {
	return &CompetitorQuoteCycleEngine{
		Steps: []CompetitorQuoteCycleFactor{
			&FlaggedCompetitorQuoteCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-cycle-primary",
				Percent: -6.7,
			},
			&CompetitorQuoteCycleCostOffsetAdjuster{Weight: 1.8},
			&TieredCompetitorQuoteCycleAdjuster{
				Bounds: []float64{673.0, 2169.0, 6539.0, 9755.0},
				Rates:  []float64{0.86, 1.15, 0.97, 0.9},
			},
			&CapCompetitorQuoteCycleAdjuster{Cap: 20626.0},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 17816.0,
	}
}

// CompetitorQuoteCycleView how screens and exports show a competitor quote cycle.
type CompetitorQuoteCycleView struct {
	Code        string
	Name        string
	SKU         string
	Margin      string
	VendorID    string
	Cost        string
	SegmentText string
	StatusLabel string
}

func ToCompetitorQuoteCycleView(item *CompetitorQuoteCycle) *CompetitorQuoteCycleView {
	return &CompetitorQuoteCycleView{
		Code:        text.Truncate(item.Code, 64),
		Name:        text.Truncate(item.Name, 120),
		SKU:         item.SKU,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		VendorID:    item.VendorID,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		SegmentText: item.Segment,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteCycleViews(items []*CompetitorQuoteCycle) []*CompetitorQuoteCycleView {
	views := []*CompetitorQuoteCycleView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteCycleView(item))
	}
	return views
}

func SumCompetitorQuoteCycleView(view *CompetitorQuoteCycleView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedMargin + parsedCost, nil
}

func CompetitorQuoteCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CompetitorQuoteCycleBudgetFit counts how many amounts fit in a budget of 32383.0, in order.
func CompetitorQuoteCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32383.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
