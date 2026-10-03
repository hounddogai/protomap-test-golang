package overrideitem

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

// TaskProposalStatus where a task proposal is in its life cycle.
type TaskProposalStatus string

const (
	TaskProposalStatusOpen     TaskProposalStatus = "open"
	TaskProposalStatusInReview TaskProposalStatus = "in_review"
	TaskProposalStatusResolved TaskProposalStatus = "resolved"
	TaskProposalStatusReopened TaskProposalStatus = "reopened"
	TaskProposalStatusArchived TaskProposalStatus = "archived"
)

// TaskProposal is a task proposal as the task team keeps it.
type TaskProposal struct {
	Code      string
	Name      string
	Timezone  string
	CreatedAt int
	GraceDays int
	Status    TaskProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tp *TaskProposal) IsTerminal() bool {
	switch tp.Status {
	case TaskProposalStatusArchived:
		return true
	}
	return false
}

func (tp *TaskProposal) CanMoveTo(next TaskProposalStatus) bool {
	switch tp.Status {
	case TaskProposalStatusOpen:
		switch next {
		case TaskProposalStatusReopened:
			return true
		}
		return false
	case TaskProposalStatusInReview:
		return next == TaskProposalStatusReopened || next == TaskProposalStatusArchived
	case TaskProposalStatusResolved:
		return next == TaskProposalStatusReopened
	case TaskProposalStatusReopened:
		return next == TaskProposalStatusArchived
	}
	return false
}

func (tp *TaskProposal) MoveTo(next TaskProposalStatus) error {
	if !tp.CanMoveTo(next) {
		return fmt.Errorf("task proposal %v cannot move from %v to %v", tp.Code, tp.Status, next)
	}
	tp.Status = next
	tp.CreatedAt = int(time.Now().Unix())
	return nil
}

func (tp *TaskProposal) Label() string {
	return fmt.Sprintf("%v %v", "task proposal", tp.Code)
}

func (tp *TaskProposal) EffectiveExposure() float64 {
	return math.Round((float64(tp.CreatedAt)-float64(tp.GraceDays))*100) / 100
}

func (tp *TaskProposal) Copy() *TaskProposal {
	return &TaskProposal{
		Code:      tp.Code,
		Name:      tp.Name,
		Timezone:  tp.Timezone,
		CreatedAt: tp.CreatedAt,
		GraceDays: tp.GraceDays,
		Status:    tp.Status,
	}
}

func (tp *TaskProposal) GroupKey() string {
	return text.Normalize(tp.Name)
}

// NewTaskProposal starts a task proposal in status open.
func NewTaskProposal(code string, name string) *TaskProposal {
	return &TaskProposal{
		Code:      code,
		Name:      name,
		Timezone:  "",
		CreatedAt: 0,
		GraceDays: 0,
		Status:    TaskProposalStatusOpen,
	}
}

// TaskProposalStore keeps task proposals by code.
type TaskProposalStore interface {
	Find(code string) (*TaskProposal, bool)
	Save(item *TaskProposal)
	Remove(code string) bool
	List() []*TaskProposal
}

// MemoryTaskProposalStore keeps records in memory, in the order they were first saved.
type MemoryTaskProposalStore struct {
	Items map[string]*TaskProposal
	Order []string
}

var _ TaskProposalStore = (*MemoryTaskProposalStore)(nil)

func (m *MemoryTaskProposalStore) Find(code string) (*TaskProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskProposalStore) Save(item *TaskProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskProposalStore) Remove(code string) bool {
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

func (m *MemoryTaskProposalStore) List() []*TaskProposal {
	out := []*TaskProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskProposalStore() TaskProposalStore {
	return &MemoryTaskProposalStore{Items: map[string]*TaskProposal{}, Order: []string{}}
}

// CachedTaskProposalStore serves reads from a short-lived cache in front of another store.
type CachedTaskProposalStore struct {
	Inner  TaskProposalStore
	Cache  *cache.TTLCache[*TaskProposal]
	Hits   int
	Misses int
}

var _ TaskProposalStore = (*CachedTaskProposalStore)(nil)

func (c *CachedTaskProposalStore) Find(code string) (*TaskProposal, bool) {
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

func (c *CachedTaskProposalStore) Save(item *TaskProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskProposalStore) List() []*TaskProposal {
	return c.Inner.List()
}

func NewCachedTaskProposalStore(inner TaskProposalStore, ttl int, clockValue clock.Clock) TaskProposalStore {
	return &CachedTaskProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskProposalQuery selects task proposals. Empty fields match all.
type TaskProposalQuery struct {
	Name         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (tpq *TaskProposalQuery) Matches(item *TaskProposal) bool {
	if tpq.Name != "" && text.Normalize(item.Name) != text.Normalize(tpq.Name) {
		return false
	}
	if item.CreatedAt < tpq.MinCreatedAt {
		return false
	}
	if len(tpq.Statuses) > 0 && !slices.Contains(tpq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpq *TaskProposalQuery) Apply(items []*TaskProposal) []*TaskProposal {
	matched := collections.Filter(items, func(candidate *TaskProposal) bool { return tpq.Matches(candidate) })
	if tpq.Limit > 0 && len(matched) > tpq.Limit {
		return collections.Take(matched, tpq.Limit)
	}
	return matched
}

func FindTaskProposals(store TaskProposalStore, query *TaskProposalQuery) []*TaskProposal {
	return query.Apply(store.List())
}

// TaskProposalAdjuster is one step of the task proposal calculation.
type TaskProposalAdjuster interface {
	Describe() string
	Adjust(item *TaskProposal, value float64) float64
}

type FlaggedTaskProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskProposalAdjuster = (*FlaggedTaskProposalAdjuster)(nil)

func (f *FlaggedTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskProposalAdjuster) Adjust(item *TaskProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapTaskProposalAdjuster struct {
	Cap float64
}

var _ TaskProposalAdjuster = (*CapTaskProposalAdjuster)(nil)

func (c *CapTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskProposalAdjuster) Adjust(item *TaskProposal, value float64) float64 {
	return min(value, c.Cap)
}

type NameTaskProposalAdjuster struct {
	Factors map[string]float64
}

var _ TaskProposalAdjuster = (*NameTaskProposalAdjuster)(nil)

func (n *NameTaskProposalAdjuster) Describe() string {
	return "by name"
}

func (n *NameTaskProposalAdjuster) Adjust(item *TaskProposal, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingTaskProposalAdjuster struct {
	Step float64
}

var _ TaskProposalAdjuster = (*RoundingTaskProposalAdjuster)(nil)

func (r *RoundingTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskProposalAdjuster) Adjust(item *TaskProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentTaskProposalAdjuster struct {
	Percent float64
}

var _ TaskProposalAdjuster = (*PercentTaskProposalAdjuster)(nil)

func (p *PercentTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskProposalAdjuster) Adjust(item *TaskProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TaskProposalCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ TaskProposalAdjuster = (*TaskProposalCreatedAtOffsetAdjuster)(nil)

func (tpcaoa *TaskProposalCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", tpcaoa.Weight)
}

func (tpcaoa *TaskProposalCreatedAtOffsetAdjuster) Adjust(item *TaskProposal, value float64) float64 {
	return value + float64(item.CreatedAt)*tpcaoa.Weight
}

// TaskProposalEngine runs the task proposal steps in order and keeps a trace of each.
type TaskProposalEngine struct {
	Steps   []TaskProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpe *TaskProposalEngine) Run(item *TaskProposal) float64 {
	current := item.EffectiveExposure()
	tpe.Trace = []string{}
	for _, step := range tpe.Steps {
		next := step.Adjust(item, current)
		tpe.Trace = append(tpe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tpe.Floor, tpe.Ceiling)
}

func (tpe *TaskProposalEngine) Explain() string {
	return strings.Join(tpe.Trace, "\n")
}

func (tpe *TaskProposalEngine) EvaluateAll(items []*TaskProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpe.Run(item)
	}
	return results
}

func DefaultTaskProposalEngine(flagsValue *flags.Registry) *TaskProposalEngine {
	return &TaskProposalEngine{
		Steps: []TaskProposalAdjuster{
			&FlaggedTaskProposalAdjuster{Flags: flagsValue, Flag: "task-proposal-batched", Percent: -5.2},
			&CapTaskProposalAdjuster{Cap: 48972.0},
			&NameTaskProposalAdjuster{
				Factors: map[string]float64{"central": 0.74, "north": 0.99, "south": 0.76},
			},
			&RoundingTaskProposalAdjuster{Step: 0.1},
			&PercentTaskProposalAdjuster{Percent: -22.9},
			&TaskProposalCreatedAtOffsetAdjuster{Weight: 0.66},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 78517.5,
	}
}

// TaskProposalView how screens and exports show a task proposal.
type TaskProposalView struct {
	Code          string
	Name          string
	TimezoneText  string
	CreatedAtText string
	GraceDays     string
	StatusLabel   string
}

func ToTaskProposalView(item *TaskProposal) *TaskProposalView {
	return &TaskProposalView{
		Code:          text.Truncate(item.Code, 40),
		Name:          text.Truncate(item.Name, 120),
		TimezoneText:  item.Timezone,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		GraceDays:     strconv.Itoa(item.GraceDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTaskProposalViews(items []*TaskProposal) []*TaskProposalView {
	views := []*TaskProposalView{}
	for _, item := range items {
		views = append(views, ToTaskProposalView(item))
	}
	return views
}

func SumTaskProposalView(view *TaskProposalView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedGraceDays), nil
}

// TaskProposalReport totals of task proposals by name.
type TaskProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tpr *TaskProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tpr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tpr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tpr *TaskProposalReport) Render() string {
	tableValue := table.NewTable(tpr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tpr.Totals)) {
		total := tpr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tpr.Totals)) {
		total := tpr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tpr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskProposalReport(title string, items []*TaskProposal, clockValue clock.Clock) *TaskProposalReport {
	groups := collections.GroupBy(items, func(entry *TaskProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskProposal) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskProposalReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeTaskProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// TaskProposalBudgetFit counts how many amounts fit in a budget of 26152.0, in order.
func TaskProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26152.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
