package digest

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

// GlobalPickupSlotWindowStatus where a global pickup slot window is in its life cycle.
type GlobalPickupSlotWindowStatus string

const (
	GlobalPickupSlotWindowStatusProposed  GlobalPickupSlotWindowStatus = "proposed"
	GlobalPickupSlotWindowStatusApproved  GlobalPickupSlotWindowStatus = "approved"
	GlobalPickupSlotWindowStatusRejected  GlobalPickupSlotWindowStatus = "rejected"
	GlobalPickupSlotWindowStatusWithdrawn GlobalPickupSlotWindowStatus = "withdrawn"
)

// GlobalPickupSlotWindow is a global pickup slot window as the pickup slot team keeps it.
type GlobalPickupSlotWindow struct {
	Code     string
	Name     string
	Approved bool
	Category string
	Margin   float64
	Status   GlobalPickupSlotWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalPickupSlotWindow) IsTerminal() bool {
	switch g.Status {
	case GlobalPickupSlotWindowStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalPickupSlotWindow) CanMoveTo(next GlobalPickupSlotWindowStatus) bool {
	switch g.Status {
	case GlobalPickupSlotWindowStatusProposed:
		return next == GlobalPickupSlotWindowStatusApproved || next == GlobalPickupSlotWindowStatusRejected
	case GlobalPickupSlotWindowStatusApproved:
		switch next {
		case GlobalPickupSlotWindowStatusWithdrawn:
			return true
		}
		return false
	case GlobalPickupSlotWindowStatusRejected:
		switch next {
		case GlobalPickupSlotWindowStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalPickupSlotWindow) MoveTo(next GlobalPickupSlotWindowStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global pickup slot window %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalPickupSlotWindow) Label() string {
	return fmt.Sprintf("%v %v", "global pickup slot window", g.Code)
}

func (g *GlobalPickupSlotWindow) MeasuredValue() float64 {
	return g.Margin
}

func (g *GlobalPickupSlotWindow) Copy() *GlobalPickupSlotWindow {
	return &GlobalPickupSlotWindow{
		Code:     g.Code,
		Name:     g.Name,
		Approved: g.Approved,
		Category: g.Category,
		Margin:   g.Margin,
		Status:   g.Status,
	}
}

func (g *GlobalPickupSlotWindow) GroupKey() string {
	return text.Normalize(g.Category)
}

// NewGlobalPickupSlotWindow starts a global pickup slot window in status proposed.
func NewGlobalPickupSlotWindow(code string, name string) *GlobalPickupSlotWindow {
	return &GlobalPickupSlotWindow{
		Code:     code,
		Name:     name,
		Approved: false,
		Category: "",
		Margin:   0.0,
		Status:   GlobalPickupSlotWindowStatusProposed,
	}
}

// GlobalPickupSlotWindowStore keeps global pickup slot windows by code.
type GlobalPickupSlotWindowStore interface {
	Find(code string) (*GlobalPickupSlotWindow, bool)
	Save(item *GlobalPickupSlotWindow)
	Remove(code string) bool
	List() []*GlobalPickupSlotWindow
}

// MemoryGlobalPickupSlotWindowStore keeps records in memory, in the order they were first saved.
type MemoryGlobalPickupSlotWindowStore struct {
	Items map[string]*GlobalPickupSlotWindow
	Order []string
}

var _ GlobalPickupSlotWindowStore = (*MemoryGlobalPickupSlotWindowStore)(nil)

func (m *MemoryGlobalPickupSlotWindowStore) Find(code string) (*GlobalPickupSlotWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalPickupSlotWindowStore) Save(item *GlobalPickupSlotWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalPickupSlotWindowStore) Remove(code string) bool {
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

func (m *MemoryGlobalPickupSlotWindowStore) List() []*GlobalPickupSlotWindow {
	out := []*GlobalPickupSlotWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalPickupSlotWindowStore() GlobalPickupSlotWindowStore {
	return &MemoryGlobalPickupSlotWindowStore{Items: map[string]*GlobalPickupSlotWindow{}, Order: []string{}}
}

// CachedGlobalPickupSlotWindowStore serves reads from a short-lived cache in front of another store.
type CachedGlobalPickupSlotWindowStore struct {
	Inner  GlobalPickupSlotWindowStore
	Cache  *cache.TTLCache[*GlobalPickupSlotWindow]
	Hits   int
	Misses int
}

var _ GlobalPickupSlotWindowStore = (*CachedGlobalPickupSlotWindowStore)(nil)

func (c *CachedGlobalPickupSlotWindowStore) Find(code string) (*GlobalPickupSlotWindow, bool) {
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

func (c *CachedGlobalPickupSlotWindowStore) Save(item *GlobalPickupSlotWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalPickupSlotWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalPickupSlotWindowStore) List() []*GlobalPickupSlotWindow {
	return c.Inner.List()
}

func NewCachedGlobalPickupSlotWindowStore(inner GlobalPickupSlotWindowStore, ttl int, clockValue clock.Clock) GlobalPickupSlotWindowStore {
	return &CachedGlobalPickupSlotWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalPickupSlotWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalPickupSlotWindowQuery selects global pickup slot windows. Empty fields match all.
type GlobalPickupSlotWindowQuery struct {
	Category  string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (g *GlobalPickupSlotWindowQuery) Matches(item *GlobalPickupSlotWindow) bool {
	if g.Category != "" && text.Normalize(item.Category) != text.Normalize(g.Category) {
		return false
	}
	if item.Margin < g.MinMargin {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalPickupSlotWindowQuery) Apply(items []*GlobalPickupSlotWindow) []*GlobalPickupSlotWindow {
	matched := collections.Filter(items, func(candidate *GlobalPickupSlotWindow) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalPickupSlotWindows(store GlobalPickupSlotWindowStore, query *GlobalPickupSlotWindowQuery) []*GlobalPickupSlotWindow {
	return query.Apply(store.List())
}

// GlobalPickupSlotWindowFactor is one step of the global pickup slot window calculation.
type GlobalPickupSlotWindowFactor interface {
	Describe() string
	Adjust(item *GlobalPickupSlotWindow, value float64) float64
}

type GlobalPickupSlotWindowMarginOffsetAdjuster struct {
	Weight float64
}

var _ GlobalPickupSlotWindowFactor = (*GlobalPickupSlotWindowMarginOffsetAdjuster)(nil)

func (g *GlobalPickupSlotWindowMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", g.Weight)
}

func (g *GlobalPickupSlotWindowMarginOffsetAdjuster) Adjust(item *GlobalPickupSlotWindow, value float64) float64 {
	return value + item.Margin*g.Weight
}

type TieredGlobalPickupSlotWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalPickupSlotWindowFactor = (*TieredGlobalPickupSlotWindowAdjuster)(nil)

func (tgpswa *TieredGlobalPickupSlotWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgpswa.Bounds))
}

func (tgpswa *TieredGlobalPickupSlotWindowAdjuster) Adjust(item *GlobalPickupSlotWindow, value float64) float64 {
	for index := range len(tgpswa.Bounds) {
		if value <= tgpswa.Bounds[index] && index < len(tgpswa.Rates) {
			return value * tgpswa.Rates[index]
		}
	}
	return value
}

type RoundingGlobalPickupSlotWindowAdjuster struct {
	Step float64
}

var _ GlobalPickupSlotWindowFactor = (*RoundingGlobalPickupSlotWindowAdjuster)(nil)

func (r *RoundingGlobalPickupSlotWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalPickupSlotWindowAdjuster) Adjust(item *GlobalPickupSlotWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// GlobalPickupSlotWindowEngine runs the global pickup slot window steps in order and keeps a trace of each.
type GlobalPickupSlotWindowEngine struct {
	Steps   []GlobalPickupSlotWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalPickupSlotWindowEngine) Run(item *GlobalPickupSlotWindow) float64 {
	current := item.MeasuredValue()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalPickupSlotWindowEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalPickupSlotWindowEngine) EvaluateAll(items []*GlobalPickupSlotWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalPickupSlotWindowEngine() *GlobalPickupSlotWindowEngine {
	return &GlobalPickupSlotWindowEngine{
		Steps: []GlobalPickupSlotWindowFactor{
			&GlobalPickupSlotWindowMarginOffsetAdjuster{Weight: 1.47},
			&TieredGlobalPickupSlotWindowAdjuster{
				Bounds: []float64{527.0, 3066.0, 8936.0, 9019.0},
				Rates:  []float64{0.86, 0.94, 0.98, 0.97},
			},
			&RoundingGlobalPickupSlotWindowAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 92923.4,
	}
}

// GlobalPickupSlotWindowView how screens and exports show a global pickup slot window.
type GlobalPickupSlotWindowView struct {
	Code         string
	Name         string
	Approved     string
	CategoryText string
	MarginText   string
	StatusLabel  string
}

func ToGlobalPickupSlotWindowView(item *GlobalPickupSlotWindow) *GlobalPickupSlotWindowView {
	return &GlobalPickupSlotWindowView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		Approved:     fmt.Sprintf("%v", item.Approved),
		CategoryText: item.Category,
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalPickupSlotWindowViews(items []*GlobalPickupSlotWindow) []*GlobalPickupSlotWindowView {
	views := []*GlobalPickupSlotWindowView{}
	for _, item := range items {
		views = append(views, ToGlobalPickupSlotWindowView(item))
	}
	return views
}

func SumGlobalPickupSlotWindowView(view *GlobalPickupSlotWindowView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

// GlobalPickupSlotWindowReport totals of global pickup slot windows by category.
type GlobalPickupSlotWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalPickupSlotWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalPickupSlotWindowReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalPickupSlotWindowReport(title string, items []*GlobalPickupSlotWindow, clockValue clock.Clock) *GlobalPickupSlotWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &GlobalPickupSlotWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeGlobalPickupSlotWindow runs the default retry policy against a probe that succeeds late.
func ProbeGlobalPickupSlotWindow() int {
	policy := retry.DefaultPolicy("global-pickup-slot-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalPickupSlotWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyGlobalPickupSlotWindow names the band a global pickup slot window score falls in.
func ClassifyGlobalPickupSlotWindow(score float64) string {
	if score < 9.2 {
		return "minimal"
	}
	if score < 43.4 {
		return "ok"
	}
	if score < 79.4 {
		return "medium"
	}
	return "critical"
}
