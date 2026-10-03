package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskSlotStatus where a task slot is in its life cycle.
type TaskSlotStatus string

const (
	TaskSlotStatusDraft     TaskSlotStatus = "draft"
	TaskSlotStatusPending   TaskSlotStatus = "pending"
	TaskSlotStatusActive    TaskSlotStatus = "active"
	TaskSlotStatusSuspended TaskSlotStatus = "suspended"
	TaskSlotStatusClosed    TaskSlotStatus = "closed"
)

// TaskSlot is the record of a task slot and its current status.
type TaskSlot struct {
	Code     string
	Label    string
	Approved bool
	Attempts int
	Cost     float64
	Budget   float64
	Brand    string
	Summary  string
	Status   TaskSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TaskSlot) IsTerminal() bool {
	switch ts.Status {
	case TaskSlotStatusClosed:
		return true
	}
	return false
}

func (ts *TaskSlot) CanMoveTo(next TaskSlotStatus) bool {
	switch ts.Status {
	case TaskSlotStatusDraft:
		switch next {
		case TaskSlotStatusPending:
			return true
		}
		return false
	case TaskSlotStatusPending:
		return next == TaskSlotStatusSuspended
	case TaskSlotStatusActive:
		switch next {
		case TaskSlotStatusClosed:
			return true
		}
		return false
	case TaskSlotStatusSuspended:
		switch next {
		case TaskSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (ts *TaskSlot) MoveTo(next TaskSlotStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("task slot %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	return nil
}

func (ts *TaskSlot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", ts.Code, ts.Label)
}

func (ts *TaskSlot) ProjectedTotal() float64 {
	return math.Round((ts.Budget+float64(ts.Attempts))*100) / 100
}

func (ts *TaskSlot) Copy() *TaskSlot {
	return &TaskSlot{
		Code:     ts.Code,
		Label:    ts.Label,
		Approved: ts.Approved,
		Attempts: ts.Attempts,
		Cost:     ts.Cost,
		Budget:   ts.Budget,
		Brand:    ts.Brand,
		Summary:  ts.Summary,
		Status:   ts.Status,
	}
}

func (ts *TaskSlot) GroupKey() string {
	return text.Normalize(ts.Label)
}

// NewTaskSlot starts a task slot in status draft.
func NewTaskSlot(code string, label string) *TaskSlot {
	return &TaskSlot{
		Code:     code,
		Label:    label,
		Approved: false,
		Attempts: 0,
		Cost:     0.0,
		Budget:   0.0,
		Brand:    "",
		Summary:  "",
		Status:   TaskSlotStatusDraft,
	}
}

// TaskSlotStore keeps task slots by code.
type TaskSlotStore interface {
	Find(code string) (*TaskSlot, bool)
	Save(item *TaskSlot)
	Remove(code string) bool
	List() []*TaskSlot
}

// MemoryTaskSlotStore keeps records in memory, in the order they were first saved.
type MemoryTaskSlotStore struct {
	Items map[string]*TaskSlot
	Order []string
}

var _ TaskSlotStore = (*MemoryTaskSlotStore)(nil)

func (m *MemoryTaskSlotStore) Find(code string) (*TaskSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskSlotStore) Save(item *TaskSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskSlotStore) Remove(code string) bool {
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

func (m *MemoryTaskSlotStore) List() []*TaskSlot {
	out := []*TaskSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskSlotStore() TaskSlotStore {
	return &MemoryTaskSlotStore{Items: map[string]*TaskSlot{}, Order: []string{}}
}

// CachedTaskSlotStore serves reads from a short-lived cache in front of another store.
type CachedTaskSlotStore struct {
	Inner  TaskSlotStore
	Cache  *cache.TTLCache[*TaskSlot]
	Hits   int
	Misses int
}

var _ TaskSlotStore = (*CachedTaskSlotStore)(nil)

func (c *CachedTaskSlotStore) Find(code string) (*TaskSlot, bool) {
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

func (c *CachedTaskSlotStore) Save(item *TaskSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskSlotStore) List() []*TaskSlot {
	return c.Inner.List()
}

func NewCachedTaskSlotStore(inner TaskSlotStore, ttl int, clockValue clock.Clock) TaskSlotStore {
	return &CachedTaskSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskSlot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskSlotQuery selects task slots. Empty fields match all.
type TaskSlotQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (tsq *TaskSlotQuery) Matches(item *TaskSlot) bool {
	if tsq.Label != "" && text.Normalize(item.Label) != text.Normalize(tsq.Label) {
		return false
	}
	if item.Budget < tsq.MinBudget {
		return false
	}
	if len(tsq.Statuses) > 0 && !slices.Contains(tsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsq *TaskSlotQuery) Apply(items []*TaskSlot) []*TaskSlot {
	matched := collections.Filter(items, func(candidate *TaskSlot) bool { return tsq.Matches(candidate) })
	if tsq.Limit > 0 && len(matched) > tsq.Limit {
		return collections.Take(matched, tsq.Limit)
	}
	return matched
}

func FindTaskSlots(store TaskSlotStore, query *TaskSlotQuery) []*TaskSlot {
	return query.Apply(store.List())
}

// TaskSlotStep is one step of the task slot calculation.
type TaskSlotStep interface {
	Describe() string
	Adjust(item *TaskSlot, value float64) float64
}

type TieredTaskSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskSlotStep = (*TieredTaskSlotAdjuster)(nil)

func (ttsa *TieredTaskSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttsa.Bounds))
}

func (ttsa *TieredTaskSlotAdjuster) Adjust(item *TaskSlot, value float64) float64 {
	for index := range len(ttsa.Bounds) {
		if value <= ttsa.Bounds[index] && index < len(ttsa.Rates) {
			return value * ttsa.Rates[index]
		}
	}
	return value
}

type CapTaskSlotAdjuster struct {
	Cap float64
}

var _ TaskSlotStep = (*CapTaskSlotAdjuster)(nil)

func (c *CapTaskSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskSlotAdjuster) Adjust(item *TaskSlot, value float64) float64 {
	return min(value, c.Cap)
}

type LabelTaskSlotAdjuster struct {
	Factors map[string]float64
}

var _ TaskSlotStep = (*LabelTaskSlotAdjuster)(nil)

func (l *LabelTaskSlotAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTaskSlotAdjuster) Adjust(item *TaskSlot, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumTaskSlotAdjuster struct {
	Minimum float64
}

var _ TaskSlotStep = (*MinimumTaskSlotAdjuster)(nil)

func (m *MinimumTaskSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskSlotAdjuster) Adjust(item *TaskSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTaskSlotAdjuster struct {
	Step float64
}

var _ TaskSlotStep = (*RoundingTaskSlotAdjuster)(nil)

func (r *RoundingTaskSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskSlotAdjuster) Adjust(item *TaskSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentTaskSlotAdjuster struct {
	Percent float64
}

var _ TaskSlotStep = (*PercentTaskSlotAdjuster)(nil)

func (p *PercentTaskSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskSlotAdjuster) Adjust(item *TaskSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TaskSlotEngine runs the task slot steps in order and keeps a trace of each.
type TaskSlotEngine struct {
	Steps   []TaskSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tse *TaskSlotEngine) Compute(item *TaskSlot) float64 {
	current := item.ProjectedTotal()
	tse.Trace = []string{}
	for _, step := range tse.Steps {
		next := step.Adjust(item, current)
		tse.Trace = append(tse.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tse.Floor, tse.Ceiling)
}

func (tse *TaskSlotEngine) Explain() string {
	return strings.Join(tse.Trace, "\n")
}

func (tse *TaskSlotEngine) EvaluateAll(items []*TaskSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tse.Compute(item)
	}
	return results
}

func DefaultTaskSlotEngine() *TaskSlotEngine {
	return &TaskSlotEngine{
		Steps: []TaskSlotStep{
			&TieredTaskSlotAdjuster{
				Bounds: []float64{2108.0, 4810.0, 6744.0, 7483.0},
				Rates:  []float64{0.92, 0.93, 1.19, 0.88},
			},
			&CapTaskSlotAdjuster{Cap: 19551.0},
			&LabelTaskSlotAdjuster{Factors: map[string]float64{"east": 0.93, "west": 1.12, "online": 1.14}},
			&MinimumTaskSlotAdjuster{Minimum: 8.5},
			&RoundingTaskSlotAdjuster{Step: 0.05},
			&PercentTaskSlotAdjuster{Percent: 5.3},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 94592.9,
	}
}

// TaskSlotView how screens and exports show a task slot.
type TaskSlotView struct {
	Code        string
	Label       string
	Approved    string
	Attempts    string
	Cost        string
	Budget      string
	Brand       string
	SummaryText string
	StatusLabel string
}

func ToTaskSlotView(item *TaskSlot) *TaskSlotView {
	return &TaskSlotView{
		Code:        item.Code,
		Label:       item.Label,
		Approved:    fmt.Sprintf("%v", item.Approved),
		Attempts:    strconv.Itoa(item.Attempts),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Brand:       item.Brand,
		SummaryText: text.Truncate(item.Summary, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTaskSlotViews(items []*TaskSlot) []*TaskSlotView {
	views := []*TaskSlotView{}
	for _, item := range items {
		views = append(views, ToTaskSlotView(item))
	}
	return views
}

func SumTaskSlotView(view *TaskSlotView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedAttempts) + parsedCost + parsedBudget, nil
}

func TaskSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// TaskSlotBudgetFit counts how many amounts fit in a budget of 72993.0, in order.
func TaskSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72993.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyTaskSlot names the band a task slot score falls in.
func ClassifyTaskSlot(score float64) string {
	if score < 62.3 {
		return "low"
	}
	if score < 81.4 {
		return "high"
	}
	return "elevated"
}

func MergeTaskSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
