package plandraft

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

// GlobalPromoPlanScheduleStatus where a global promo plan schedule is in its life cycle.
type GlobalPromoPlanScheduleStatus string

const (
	GlobalPromoPlanScheduleStatusProposed  GlobalPromoPlanScheduleStatus = "proposed"
	GlobalPromoPlanScheduleStatusApproved  GlobalPromoPlanScheduleStatus = "approved"
	GlobalPromoPlanScheduleStatusRejected  GlobalPromoPlanScheduleStatus = "rejected"
	GlobalPromoPlanScheduleStatusWithdrawn GlobalPromoPlanScheduleStatus = "withdrawn"
)

// GlobalPromoPlanSchedule is one global promo plan schedule, with what the planners need to act on it.
type GlobalPromoPlanSchedule struct {
	Code       string
	Label      string
	Segment    string
	OwnerID    string
	Quantity   int
	Tags       []string
	MarginRate float64
	Category   string
	Archived   bool
	Status     GlobalPromoPlanScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalPromoPlanSchedule) IsTerminal() bool {
	switch g.Status {
	case GlobalPromoPlanScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalPromoPlanSchedule) CanMoveTo(next GlobalPromoPlanScheduleStatus) bool {
	switch g.Status {
	case GlobalPromoPlanScheduleStatusProposed:
		switch next {
		case GlobalPromoPlanScheduleStatusApproved, GlobalPromoPlanScheduleStatusRejected:
			return true
		}
		return false
	case GlobalPromoPlanScheduleStatusApproved:
		switch next {
		case GlobalPromoPlanScheduleStatusRejected, GlobalPromoPlanScheduleStatusWithdrawn:
			return true
		}
		return false
	case GlobalPromoPlanScheduleStatusRejected:
		switch next {
		case GlobalPromoPlanScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalPromoPlanSchedule) MoveTo(next GlobalPromoPlanScheduleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global promo plan schedule %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalPromoPlanSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global promo plan schedule", g.Code)
}

func (g *GlobalPromoPlanSchedule) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalPromoPlanSchedule) AdjustedExposure() float64 {
	return math.Round(float64(g.Quantity)*g.MarginRate*100) / 100
}

func (g *GlobalPromoPlanSchedule) Copy() *GlobalPromoPlanSchedule {
	return &GlobalPromoPlanSchedule{
		Code:       g.Code,
		Label:      g.Label,
		Segment:    g.Segment,
		OwnerID:    g.OwnerID,
		Quantity:   g.Quantity,
		Tags:       g.Tags,
		MarginRate: g.MarginRate,
		Category:   g.Category,
		Archived:   g.Archived,
		Status:     g.Status,
	}
}

func (g *GlobalPromoPlanSchedule) GroupKey() string {
	return text.Normalize(g.Segment)
}

// NewGlobalPromoPlanSchedule starts a global promo plan schedule in status proposed.
func NewGlobalPromoPlanSchedule(code string, label string) *GlobalPromoPlanSchedule {
	return &GlobalPromoPlanSchedule{
		Code:       code,
		Label:      label,
		Segment:    "",
		OwnerID:    "",
		Quantity:   0,
		Tags:       []string{},
		MarginRate: 0.0,
		Category:   "",
		Archived:   false,
		Status:     GlobalPromoPlanScheduleStatusProposed,
	}
}

// GlobalPromoPlanScheduleStore keeps global promo plan schedules by code.
type GlobalPromoPlanScheduleStore interface {
	Find(code string) (*GlobalPromoPlanSchedule, bool)
	Save(item *GlobalPromoPlanSchedule)
	Remove(code string) bool
	List() []*GlobalPromoPlanSchedule
}

// MemoryGlobalPromoPlanScheduleStore keeps records in memory, in the order they were first saved.
type MemoryGlobalPromoPlanScheduleStore struct {
	Items map[string]*GlobalPromoPlanSchedule
	Order []string
}

var _ GlobalPromoPlanScheduleStore = (*MemoryGlobalPromoPlanScheduleStore)(nil)

func (m *MemoryGlobalPromoPlanScheduleStore) Find(code string) (*GlobalPromoPlanSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalPromoPlanScheduleStore) Save(item *GlobalPromoPlanSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalPromoPlanScheduleStore) Remove(code string) bool {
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

func (m *MemoryGlobalPromoPlanScheduleStore) List() []*GlobalPromoPlanSchedule {
	out := []*GlobalPromoPlanSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalPromoPlanScheduleStore() GlobalPromoPlanScheduleStore {
	return &MemoryGlobalPromoPlanScheduleStore{Items: map[string]*GlobalPromoPlanSchedule{}, Order: []string{}}
}

// CachedGlobalPromoPlanScheduleStore serves reads from a short-lived cache in front of another store.
type CachedGlobalPromoPlanScheduleStore struct {
	Inner  GlobalPromoPlanScheduleStore
	Cache  *cache.TTLCache[*GlobalPromoPlanSchedule]
	Hits   int
	Misses int
}

var _ GlobalPromoPlanScheduleStore = (*CachedGlobalPromoPlanScheduleStore)(nil)

func (c *CachedGlobalPromoPlanScheduleStore) Find(code string) (*GlobalPromoPlanSchedule, bool) {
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

func (c *CachedGlobalPromoPlanScheduleStore) Save(item *GlobalPromoPlanSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalPromoPlanScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalPromoPlanScheduleStore) List() []*GlobalPromoPlanSchedule {
	return c.Inner.List()
}

func NewCachedGlobalPromoPlanScheduleStore(inner GlobalPromoPlanScheduleStore, ttl int, clockValue clock.Clock) GlobalPromoPlanScheduleStore {
	return &CachedGlobalPromoPlanScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalPromoPlanSchedule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalPromoPlanScheduleQuery selects global promo plan schedules. Empty fields match all.
type GlobalPromoPlanScheduleQuery struct {
	Segment     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (g *GlobalPromoPlanScheduleQuery) Matches(item *GlobalPromoPlanSchedule) bool {
	if g.Segment != "" && text.Normalize(item.Segment) != text.Normalize(g.Segment) {
		return false
	}
	if item.Quantity < g.MinQuantity {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalPromoPlanScheduleQuery) Apply(items []*GlobalPromoPlanSchedule) []*GlobalPromoPlanSchedule {
	matched := collections.Filter(items, func(candidate *GlobalPromoPlanSchedule) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalPromoPlanSchedules(store GlobalPromoPlanScheduleStore, query *GlobalPromoPlanScheduleQuery) []*GlobalPromoPlanSchedule {
	return query.Apply(store.List())
}

// GlobalPromoPlanScheduleAdjuster is one step of the global promo plan schedule calculation.
type GlobalPromoPlanScheduleAdjuster interface {
	Describe() string
	Adjust(item *GlobalPromoPlanSchedule, value float64) float64
}

type CapGlobalPromoPlanScheduleAdjuster struct {
	Cap float64
}

var _ GlobalPromoPlanScheduleAdjuster = (*CapGlobalPromoPlanScheduleAdjuster)(nil)

func (c *CapGlobalPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalPromoPlanScheduleAdjuster) Adjust(item *GlobalPromoPlanSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type GlobalPromoPlanScheduleQuantityOffsetAdjuster struct {
	Weight float64
}

var _ GlobalPromoPlanScheduleAdjuster = (*GlobalPromoPlanScheduleQuantityOffsetAdjuster)(nil)

func (g *GlobalPromoPlanScheduleQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", g.Weight)
}

func (g *GlobalPromoPlanScheduleQuantityOffsetAdjuster) Adjust(item *GlobalPromoPlanSchedule, value float64) float64 {
	return value + float64(item.Quantity)*g.Weight
}

type PercentGlobalPromoPlanScheduleAdjuster struct {
	Percent float64
}

var _ GlobalPromoPlanScheduleAdjuster = (*PercentGlobalPromoPlanScheduleAdjuster)(nil)

func (p *PercentGlobalPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalPromoPlanScheduleAdjuster) Adjust(item *GlobalPromoPlanSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumGlobalPromoPlanScheduleAdjuster struct {
	Minimum float64
}

var _ GlobalPromoPlanScheduleAdjuster = (*MinimumGlobalPromoPlanScheduleAdjuster)(nil)

func (m *MinimumGlobalPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalPromoPlanScheduleAdjuster) Adjust(item *GlobalPromoPlanSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingGlobalPromoPlanScheduleAdjuster struct {
	Step float64
}

var _ GlobalPromoPlanScheduleAdjuster = (*RoundingGlobalPromoPlanScheduleAdjuster)(nil)

func (r *RoundingGlobalPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalPromoPlanScheduleAdjuster) Adjust(item *GlobalPromoPlanSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedGlobalPromoPlanScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalPromoPlanScheduleAdjuster = (*FlaggedGlobalPromoPlanScheduleAdjuster)(nil)

func (f *FlaggedGlobalPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalPromoPlanScheduleAdjuster) Adjust(item *GlobalPromoPlanSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalPromoPlanScheduleEngine runs the global promo plan schedule steps in order and keeps a trace of each.
type GlobalPromoPlanScheduleEngine struct {
	Steps   []GlobalPromoPlanScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalPromoPlanScheduleEngine) Compute(item *GlobalPromoPlanSchedule) float64 {
	current := item.AdjustedExposure()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalPromoPlanScheduleEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalPromoPlanScheduleEngine) EvaluateAll(items []*GlobalPromoPlanSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalPromoPlanScheduleEngine(flagsValue *flags.Registry) *GlobalPromoPlanScheduleEngine {
	return &GlobalPromoPlanScheduleEngine{
		Steps: []GlobalPromoPlanScheduleAdjuster{
			&CapGlobalPromoPlanScheduleAdjuster{Cap: 35552.0},
			&GlobalPromoPlanScheduleQuantityOffsetAdjuster{Weight: 0.49},
			&PercentGlobalPromoPlanScheduleAdjuster{Percent: -19.9},
			&MinimumGlobalPromoPlanScheduleAdjuster{Minimum: 35.8},
			&RoundingGlobalPromoPlanScheduleAdjuster{Step: 0.1},
			&FlaggedGlobalPromoPlanScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "global-promo-plan-schedule-global",
				Percent: -2.8,
			},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 47764.5,
	}
}

// GlobalPromoPlanScheduleView how screens and exports show a global promo plan schedule.
type GlobalPromoPlanScheduleView struct {
	CodeText     string
	LabelText    string
	SegmentText  string
	OwnerID      string
	Quantity     string
	MarginRate   string
	Category     string
	ArchivedText string
	StatusLabel  string
}

func ToGlobalPromoPlanScheduleView(item *GlobalPromoPlanSchedule) *GlobalPromoPlanScheduleView {
	return &GlobalPromoPlanScheduleView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		SegmentText:  item.Segment,
		OwnerID:      item.OwnerID,
		Quantity:     strconv.Itoa(item.Quantity),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Category:     text.Truncate(item.Category, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalPromoPlanScheduleViews(items []*GlobalPromoPlanSchedule) []*GlobalPromoPlanScheduleView {
	views := []*GlobalPromoPlanScheduleView{}
	for _, item := range items {
		views = append(views, ToGlobalPromoPlanScheduleView(item))
	}
	return views
}

func SumGlobalPromoPlanScheduleView(view *GlobalPromoPlanScheduleView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedQuantity) + parsedMarginRate, nil
}

// GlobalPromoPlanScheduleReport totals of global promo plan schedules by segment.
type GlobalPromoPlanScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalPromoPlanScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalPromoPlanScheduleReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"segment", "count", "total", "share"})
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

func BuildGlobalPromoPlanScheduleReport(title string, items []*GlobalPromoPlanSchedule, clockValue clock.Clock) *GlobalPromoPlanScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &GlobalPromoPlanScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalPromoPlanScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func GlobalPromoPlanScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
