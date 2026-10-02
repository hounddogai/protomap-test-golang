// Package aisleslot holds the regional endless aisle slot records of omnichannel's endless aisle work, and
// the rules, stores, and calculations around them.
package aisleslot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalEndlessAisleSlotStatus where a regional endless aisle slot is in its life cycle.
type RegionalEndlessAisleSlotStatus string

const (
	RegionalEndlessAisleSlotStatusNew     RegionalEndlessAisleSlotStatus = "new"
	RegionalEndlessAisleSlotStatusQueued  RegionalEndlessAisleSlotStatus = "queued"
	RegionalEndlessAisleSlotStatusRunning RegionalEndlessAisleSlotStatus = "running"
	RegionalEndlessAisleSlotStatusDone    RegionalEndlessAisleSlotStatus = "done"
	RegionalEndlessAisleSlotStatusFailed  RegionalEndlessAisleSlotStatus = "failed"
)

// RegionalEndlessAisleSlot is one regional endless aisle slot, with what the planners need to act on it.
type RegionalEndlessAisleSlot struct {
	Code         string
	Name         string
	DiscountRate float64
	Rate         float64
	Cost         float64
	Margin       float64
	Label        string
	Active       bool
	Aisle        string
	VendorID     string
	GraceDays    int
	Status       RegionalEndlessAisleSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalEndlessAisleSlot) IsTerminal() bool {
	switch r.Status {
	case RegionalEndlessAisleSlotStatusFailed:
		return true
	}
	return false
}

func (r *RegionalEndlessAisleSlot) CanMoveTo(next RegionalEndlessAisleSlotStatus) bool {
	switch r.Status {
	case RegionalEndlessAisleSlotStatusNew:
		return next == RegionalEndlessAisleSlotStatusFailed
	case RegionalEndlessAisleSlotStatusQueued:
		return next == RegionalEndlessAisleSlotStatusRunning
	case RegionalEndlessAisleSlotStatusRunning:
		return next == RegionalEndlessAisleSlotStatusFailed
	case RegionalEndlessAisleSlotStatusDone:
		switch next {
		case RegionalEndlessAisleSlotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalEndlessAisleSlot) MoveTo(next RegionalEndlessAisleSlotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional endless aisle slot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalEndlessAisleSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional endless aisle slot", r.Code)
}

func (r *RegionalEndlessAisleSlot) ProjectedValue() float64 {
	return math.Round((r.Cost-r.Rate)*100) / 100
}

func (r *RegionalEndlessAisleSlot) Copy() *RegionalEndlessAisleSlot {
	return &RegionalEndlessAisleSlot{
		Code:         r.Code,
		Name:         r.Name,
		DiscountRate: r.DiscountRate,
		Rate:         r.Rate,
		Cost:         r.Cost,
		Margin:       r.Margin,
		Label:        r.Label,
		Active:       r.Active,
		Aisle:        r.Aisle,
		VendorID:     r.VendorID,
		GraceDays:    r.GraceDays,
		Status:       r.Status,
	}
}

func (r *RegionalEndlessAisleSlot) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalEndlessAisleSlot starts a regional endless aisle slot in status new.
func NewRegionalEndlessAisleSlot(code string, name string) *RegionalEndlessAisleSlot {
	return &RegionalEndlessAisleSlot{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Rate:         0.0,
		Cost:         0.0,
		Margin:       0.0,
		Label:        "",
		Active:       false,
		Aisle:        "",
		VendorID:     "",
		GraceDays:    0,
		Status:       RegionalEndlessAisleSlotStatusNew,
	}
}

// RegionalEndlessAisleSlotStore keeps regional endless aisle slots by code.
type RegionalEndlessAisleSlotStore interface {
	Find(code string) (*RegionalEndlessAisleSlot, bool)
	Save(item *RegionalEndlessAisleSlot)
	Remove(code string) bool
	List() []*RegionalEndlessAisleSlot
}

// MemoryRegionalEndlessAisleSlotStore keeps records in memory, in the order they were first saved.
type MemoryRegionalEndlessAisleSlotStore struct {
	Items map[string]*RegionalEndlessAisleSlot
	Order []string
}

var _ RegionalEndlessAisleSlotStore = (*MemoryRegionalEndlessAisleSlotStore)(nil)

func (m *MemoryRegionalEndlessAisleSlotStore) Find(code string) (*RegionalEndlessAisleSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalEndlessAisleSlotStore) Save(item *RegionalEndlessAisleSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalEndlessAisleSlotStore) Remove(code string) bool {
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

func (m *MemoryRegionalEndlessAisleSlotStore) List() []*RegionalEndlessAisleSlot {
	out := []*RegionalEndlessAisleSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalEndlessAisleSlotStore() RegionalEndlessAisleSlotStore {
	return &MemoryRegionalEndlessAisleSlotStore{
		Items: map[string]*RegionalEndlessAisleSlot{},
		Order: []string{},
	}
}

// CachedRegionalEndlessAisleSlotStore serves reads from a short-lived cache in front of another store.
type CachedRegionalEndlessAisleSlotStore struct {
	Inner  RegionalEndlessAisleSlotStore
	Cache  *cache.TTLCache[*RegionalEndlessAisleSlot]
	Hits   int
	Misses int
}

var _ RegionalEndlessAisleSlotStore = (*CachedRegionalEndlessAisleSlotStore)(nil)

func (c *CachedRegionalEndlessAisleSlotStore) Find(code string) (*RegionalEndlessAisleSlot, bool) {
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

func (c *CachedRegionalEndlessAisleSlotStore) Save(item *RegionalEndlessAisleSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalEndlessAisleSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalEndlessAisleSlotStore) List() []*RegionalEndlessAisleSlot {
	return c.Inner.List()
}

func NewCachedRegionalEndlessAisleSlotStore(inner RegionalEndlessAisleSlotStore, ttl int, clockValue clock.Clock) RegionalEndlessAisleSlotStore {
	return &CachedRegionalEndlessAisleSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalEndlessAisleSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalEndlessAisleSlotQuery selects regional endless aisle slots. Empty fields match all.
type RegionalEndlessAisleSlotQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (r *RegionalEndlessAisleSlotQuery) Matches(item *RegionalEndlessAisleSlot) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.DiscountRate < r.MinDiscountRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalEndlessAisleSlotQuery) Apply(items []*RegionalEndlessAisleSlot) []*RegionalEndlessAisleSlot {
	matched := collections.Filter(items, func(candidate *RegionalEndlessAisleSlot) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalEndlessAisleSlots(store RegionalEndlessAisleSlotStore, query *RegionalEndlessAisleSlotQuery) []*RegionalEndlessAisleSlot {
	return query.Apply(store.List())
}

// RegionalEndlessAisleSlotModifier is one step of the regional endless aisle slot calculation.
type RegionalEndlessAisleSlotModifier interface {
	Describe() string
	Adjust(item *RegionalEndlessAisleSlot, value float64) float64
}

type RegionalEndlessAisleSlotRateOffsetAdjuster struct {
	Weight float64
}

var _ RegionalEndlessAisleSlotModifier = (*RegionalEndlessAisleSlotRateOffsetAdjuster)(nil)

func (r *RegionalEndlessAisleSlotRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", r.Weight)
}

func (r *RegionalEndlessAisleSlotRateOffsetAdjuster) Adjust(item *RegionalEndlessAisleSlot, value float64) float64 {
	return value + item.Rate*r.Weight
}

type RoundingRegionalEndlessAisleSlotAdjuster struct {
	Step float64
}

var _ RegionalEndlessAisleSlotModifier = (*RoundingRegionalEndlessAisleSlotAdjuster)(nil)

func (r *RoundingRegionalEndlessAisleSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalEndlessAisleSlotAdjuster) Adjust(item *RegionalEndlessAisleSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredRegionalEndlessAisleSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalEndlessAisleSlotModifier = (*TieredRegionalEndlessAisleSlotAdjuster)(nil)

func (treasa *TieredRegionalEndlessAisleSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(treasa.Bounds))
}

func (treasa *TieredRegionalEndlessAisleSlotAdjuster) Adjust(item *RegionalEndlessAisleSlot, value float64) float64 {
	for index := range len(treasa.Bounds) {
		if value <= treasa.Bounds[index] && index < len(treasa.Rates) {
			return value * treasa.Rates[index]
		}
	}
	return value
}

type FlaggedRegionalEndlessAisleSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalEndlessAisleSlotModifier = (*FlaggedRegionalEndlessAisleSlotAdjuster)(nil)

func (f *FlaggedRegionalEndlessAisleSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalEndlessAisleSlotAdjuster) Adjust(item *RegionalEndlessAisleSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameRegionalEndlessAisleSlotAdjuster struct {
	Factors map[string]float64
}

var _ RegionalEndlessAisleSlotModifier = (*NameRegionalEndlessAisleSlotAdjuster)(nil)

func (n *NameRegionalEndlessAisleSlotAdjuster) Describe() string {
	return "by name"
}

func (n *NameRegionalEndlessAisleSlotAdjuster) Adjust(item *RegionalEndlessAisleSlot, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RegionalEndlessAisleSlotEngine runs the regional endless aisle slot steps in order and keeps a trace of
// each.
type RegionalEndlessAisleSlotEngine struct {
	Steps   []RegionalEndlessAisleSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalEndlessAisleSlotEngine) Run(item *RegionalEndlessAisleSlot) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalEndlessAisleSlotEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalEndlessAisleSlotEngine) EvaluateAll(items []*RegionalEndlessAisleSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalEndlessAisleSlotEngine(flagsValue *flags.Registry) *RegionalEndlessAisleSlotEngine {
	return &RegionalEndlessAisleSlotEngine{
		Steps: []RegionalEndlessAisleSlotModifier{
			&RegionalEndlessAisleSlotRateOffsetAdjuster{Weight: 1.57},
			&RoundingRegionalEndlessAisleSlotAdjuster{Step: 1.0},
			&TieredRegionalEndlessAisleSlotAdjuster{
				Bounds: []float64{1743.0, 2865.0, 4686.0, 9262.0},
				Rates:  []float64{1.2, 1.19, 1.13, 0.9},
			},
			&FlaggedRegionalEndlessAisleSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-endless-aisle-slot-batched",
				Percent: 0.4,
			},
			&NameRegionalEndlessAisleSlotAdjuster{
				Factors: map[string]float64{"retail": 0.86, "central": 1.25, "east": 1.22},
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 25799.7,
	}
}

// RegionalEndlessAisleSlotView how screens and exports show a regional endless aisle slot.
type RegionalEndlessAisleSlotView struct {
	Code         string
	NameText     string
	DiscountRate string
	Rate         string
	Cost         string
	Margin       string
	Label        string
	Active       string
	Aisle        string
	VendorID     string
	GraceDays    string
	StatusLabel  string
}

func ToRegionalEndlessAisleSlotView(item *RegionalEndlessAisleSlot) *RegionalEndlessAisleSlotView {
	return &RegionalEndlessAisleSlotView{
		Code:         item.Code,
		NameText:     item.Name,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Label:        item.Label,
		Active:       fmt.Sprintf("%v", item.Active),
		Aisle:        item.Aisle,
		VendorID:     item.VendorID,
		GraceDays:    strconv.Itoa(item.GraceDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalEndlessAisleSlotViews(items []*RegionalEndlessAisleSlot) []*RegionalEndlessAisleSlotView {
	views := []*RegionalEndlessAisleSlotView{}
	for _, item := range items {
		views = append(views, ToRegionalEndlessAisleSlotView(item))
	}
	return views
}

func SumRegionalEndlessAisleSlotView(view *RegionalEndlessAisleSlotView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedDiscountRate + parsedRate + parsedCost, nil
}

// ClassifyRegionalEndlessAisleSlot names the band a regional endless aisle slot score falls in.
func ClassifyRegionalEndlessAisleSlot(score float64) string {
	if score < 60.4 {
		return "critical"
	}
	if score < 80.8 {
		return "low"
	}
	return "minimal"
}

// ProbeRegionalEndlessAisleSlot runs the default retry policy against a probe that succeeds late.
func ProbeRegionalEndlessAisleSlot() int {
	policy := retry.DefaultPolicy("regional-endless-aisle-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
