package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceCheckpointStatus where a clearance checkpoint is in its life cycle.
type ClearanceCheckpointStatus string

const (
	ClearanceCheckpointStatusOpen     ClearanceCheckpointStatus = "open"
	ClearanceCheckpointStatusInReview ClearanceCheckpointStatus = "in_review"
	ClearanceCheckpointStatusResolved ClearanceCheckpointStatus = "resolved"
	ClearanceCheckpointStatusReopened ClearanceCheckpointStatus = "reopened"
	ClearanceCheckpointStatusArchived ClearanceCheckpointStatus = "archived"
)

// ClearanceCheckpoint is one clearance checkpoint, with what the planners need to act on it.
type ClearanceCheckpoint struct {
	Code         string
	Title        string
	Locale       string
	LeadTimeDays int
	Retries      int
	Margin       float64
	Status       ClearanceCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceCheckpoint) IsTerminal() bool {
	switch c.Status {
	case ClearanceCheckpointStatusArchived:
		return true
	}
	return false
}

func (c *ClearanceCheckpoint) CanMoveTo(next ClearanceCheckpointStatus) bool {
	switch c.Status {
	case ClearanceCheckpointStatusOpen:
		switch next {
		case ClearanceCheckpointStatusResolved:
			return true
		}
		return false
	case ClearanceCheckpointStatusInReview:
		switch next {
		case ClearanceCheckpointStatusReopened, ClearanceCheckpointStatusArchived:
			return true
		}
		return false
	case ClearanceCheckpointStatusResolved:
		return next == ClearanceCheckpointStatusReopened || next == ClearanceCheckpointStatusArchived
	case ClearanceCheckpointStatusReopened:
		return next == ClearanceCheckpointStatusArchived
	}
	return false
}

func (c *ClearanceCheckpoint) MoveTo(next ClearanceCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ClearanceCheckpoint) WeightedLoad() float64 {
	return math.Round((c.Margin-float64(c.Retries))*100) / 100
}

func (c *ClearanceCheckpoint) Copy() *ClearanceCheckpoint {
	return &ClearanceCheckpoint{
		Code:         c.Code,
		Title:        c.Title,
		Locale:       c.Locale,
		LeadTimeDays: c.LeadTimeDays,
		Retries:      c.Retries,
		Margin:       c.Margin,
		Status:       c.Status,
	}
}

func (c *ClearanceCheckpoint) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewClearanceCheckpoint starts a clearance checkpoint in status open.
func NewClearanceCheckpoint(code string, title string) *ClearanceCheckpoint {
	return &ClearanceCheckpoint{
		Code:         code,
		Title:        title,
		Locale:       "",
		LeadTimeDays: 0,
		Retries:      0,
		Margin:       0.0,
		Status:       ClearanceCheckpointStatusOpen,
	}
}

// ClearanceCheckpointStore keeps clearance checkpoints by code.
type ClearanceCheckpointStore interface {
	Find(code string) (*ClearanceCheckpoint, bool)
	Save(item *ClearanceCheckpoint)
	Remove(code string) bool
	List() []*ClearanceCheckpoint
}

// MemoryClearanceCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryClearanceCheckpointStore struct {
	Items map[string]*ClearanceCheckpoint
	Order []string
}

var _ ClearanceCheckpointStore = (*MemoryClearanceCheckpointStore)(nil)

func (m *MemoryClearanceCheckpointStore) Find(code string) (*ClearanceCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceCheckpointStore) Save(item *ClearanceCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceCheckpointStore) Remove(code string) bool {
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

func (m *MemoryClearanceCheckpointStore) List() []*ClearanceCheckpoint {
	out := []*ClearanceCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceCheckpointStore() ClearanceCheckpointStore {
	return &MemoryClearanceCheckpointStore{Items: map[string]*ClearanceCheckpoint{}, Order: []string{}}
}

// CachedClearanceCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedClearanceCheckpointStore struct {
	Inner  ClearanceCheckpointStore
	Cache  *cache.TTLCache[*ClearanceCheckpoint]
	Hits   int
	Misses int
}

var _ ClearanceCheckpointStore = (*CachedClearanceCheckpointStore)(nil)

func (c *CachedClearanceCheckpointStore) Find(code string) (*ClearanceCheckpoint, bool) {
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

func (c *CachedClearanceCheckpointStore) Save(item *ClearanceCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceCheckpointStore) List() []*ClearanceCheckpoint {
	return c.Inner.List()
}

func NewCachedClearanceCheckpointStore(inner ClearanceCheckpointStore, ttl int, clockValue clock.Clock) ClearanceCheckpointStore {
	return &CachedClearanceCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceCheckpoint](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceCheckpointQuery selects clearance checkpoints. Empty fields match all.
type ClearanceCheckpointQuery struct {
	Locale          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *ClearanceCheckpointQuery) Matches(item *ClearanceCheckpoint) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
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

func (c *ClearanceCheckpointQuery) Apply(items []*ClearanceCheckpoint) []*ClearanceCheckpoint {
	matched := collections.Filter(items, func(candidate *ClearanceCheckpoint) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceCheckpoints(store ClearanceCheckpointStore, query *ClearanceCheckpointQuery) []*ClearanceCheckpoint {
	return query.Apply(store.List())
}

// ClearanceCheckpointStep is one step of the clearance checkpoint calculation.
type ClearanceCheckpointStep interface {
	Describe() string
	Adjust(item *ClearanceCheckpoint, value float64) float64
}

type RoundingClearanceCheckpointAdjuster struct {
	Step float64
}

var _ ClearanceCheckpointStep = (*RoundingClearanceCheckpointAdjuster)(nil)

func (r *RoundingClearanceCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceCheckpointAdjuster) Adjust(item *ClearanceCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ClearanceCheckpointLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceCheckpointStep = (*ClearanceCheckpointLeadTimeDaysOffsetAdjuster)(nil)

func (c *ClearanceCheckpointLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", c.Weight)
}

func (c *ClearanceCheckpointLeadTimeDaysOffsetAdjuster) Adjust(item *ClearanceCheckpoint, value float64) float64 {
	return value + float64(item.LeadTimeDays)*c.Weight
}

type FlaggedClearanceCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceCheckpointStep = (*FlaggedClearanceCheckpointAdjuster)(nil)

func (f *FlaggedClearanceCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceCheckpointAdjuster) Adjust(item *ClearanceCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LocaleClearanceCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ ClearanceCheckpointStep = (*LocaleClearanceCheckpointAdjuster)(nil)

func (l *LocaleClearanceCheckpointAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleClearanceCheckpointAdjuster) Adjust(item *ClearanceCheckpoint, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ClearanceCheckpointEngine runs the clearance checkpoint steps in order and keeps a trace of each.
type ClearanceCheckpointEngine struct {
	Steps   []ClearanceCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceCheckpointEngine) Compute(item *ClearanceCheckpoint) float64 {
	current := item.WeightedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceCheckpointEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceCheckpointEngine) EvaluateAll(items []*ClearanceCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClearanceCheckpointEngine(flagsValue *flags.Registry) *ClearanceCheckpointEngine {
	return &ClearanceCheckpointEngine{
		Steps: []ClearanceCheckpointStep{
			&RoundingClearanceCheckpointAdjuster{Step: 0.1},
			&ClearanceCheckpointLeadTimeDaysOffsetAdjuster{Weight: 0.07},
			&FlaggedClearanceCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-checkpoint-pending",
				Percent: -9.5,
			},
			&LocaleClearanceCheckpointAdjuster{Factors: map[string]float64{"online": 1.0}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 52324.2,
	}
}

// ClearanceCheckpointReport totals of clearance checkpoints by locale.
type ClearanceCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceCheckpointReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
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

func BuildClearanceCheckpointReport(title string, items []*ClearanceCheckpoint, clockValue clock.Clock) *ClearanceCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &ClearanceCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeClearanceCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeClearanceCheckpoint() int {
	policy := retry.DefaultPolicy("clearance-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ClearanceCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func ClearanceCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClearanceCheckpointBudgetFit counts how many amounts fit in a budget of 11935.0, in order.
func ClearanceCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11935.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
