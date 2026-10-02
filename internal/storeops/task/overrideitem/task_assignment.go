package overrideitem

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

// TaskAssignmentStatus where a task assignment is in its life cycle.
type TaskAssignmentStatus string

const (
	TaskAssignmentStatusRequested TaskAssignmentStatus = "requested"
	TaskAssignmentStatusGranted   TaskAssignmentStatus = "granted"
	TaskAssignmentStatusRevoked   TaskAssignmentStatus = "revoked"
	TaskAssignmentStatusExpired   TaskAssignmentStatus = "expired"
)

// TaskAssignment is one task assignment, with what the planners need to act on it.
type TaskAssignment struct {
	Code      string
	Name      string
	Approved  bool
	UnitPrice float64
	Channel   string
	Revision  int
	Status    TaskAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ta *TaskAssignment) IsTerminal() bool {
	switch ta.Status {
	case TaskAssignmentStatusExpired:
		return true
	}
	return false
}

func (ta *TaskAssignment) CanMoveTo(next TaskAssignmentStatus) bool {
	switch ta.Status {
	case TaskAssignmentStatusRequested:
		switch next {
		case TaskAssignmentStatusRevoked:
			return true
		}
		return false
	case TaskAssignmentStatusGranted:
		switch next {
		case TaskAssignmentStatusRevoked, TaskAssignmentStatusExpired:
			return true
		}
		return false
	case TaskAssignmentStatusRevoked:
		return next == TaskAssignmentStatusExpired
	}
	return false
}

func (ta *TaskAssignment) MoveTo(next TaskAssignmentStatus) error {
	if !ta.CanMoveTo(next) {
		return fmt.Errorf("task assignment %v cannot move from %v to %v", ta.Code, ta.Status, next)
	}
	ta.Status = next
	ta.Revision += 1
	return nil
}

func (ta *TaskAssignment) Label() string {
	return fmt.Sprintf("%v %v", "task assignment", ta.Code)
}

func (ta *TaskAssignment) AdjustedExposure() float64 {
	return math.Round((ta.UnitPrice+float64(ta.Revision))*100) / 100
}

func (ta *TaskAssignment) Copy() *TaskAssignment {
	return &TaskAssignment{
		Code:      ta.Code,
		Name:      ta.Name,
		Approved:  ta.Approved,
		UnitPrice: ta.UnitPrice,
		Channel:   ta.Channel,
		Revision:  ta.Revision,
		Status:    ta.Status,
	}
}

func (ta *TaskAssignment) GroupKey() string {
	return text.Normalize(ta.Channel)
}

// NewTaskAssignment starts a task assignment in status requested.
func NewTaskAssignment(code string, name string) *TaskAssignment {
	return &TaskAssignment{
		Code:      code,
		Name:      name,
		Approved:  false,
		UnitPrice: 0.0,
		Channel:   "",
		Revision:  0,
		Status:    TaskAssignmentStatusRequested,
	}
}

// TaskAssignmentRule is a rule a task assignment must pass. Check returns its problems, or none.
type TaskAssignmentRule interface {
	Check(item *TaskAssignment) []string
}

type TaskAssignmentChannelLengthRule struct {
	MaxLength int
}

var _ TaskAssignmentRule = (*TaskAssignmentChannelLengthRule)(nil)

func (taclr *TaskAssignmentChannelLengthRule) Check(item *TaskAssignment) []string {
	size := len(item.Channel)
	if size > taclr.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, taclr.MaxLength)}
	}
	return []string{}
}

type TaskAssignmentRequiredCodeRule struct {
	Message string
}

var _ TaskAssignmentRule = (*TaskAssignmentRequiredCodeRule)(nil)

func (tarcr *TaskAssignmentRequiredCodeRule) Check(item *TaskAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tarcr.Message}
	}
	return []string{}
}

type TaskAssignmentRequiredChannelRule struct {
	Message string
}

var _ TaskAssignmentRule = (*TaskAssignmentRequiredChannelRule)(nil)

func (tarcr *TaskAssignmentRequiredChannelRule) Check(item *TaskAssignment) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{tarcr.Message}
	}
	return []string{}
}

type TaskAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ TaskAssignmentRule = (*TaskAssignmentCodeLengthRule)(nil)

func (taclr *TaskAssignmentCodeLengthRule) Check(item *TaskAssignment) []string {
	size := len(item.Code)
	if size > taclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, taclr.MaxLength)}
	}
	return []string{}
}

type TaskAssignmentRequiredNameRule struct {
	Message string
}

var _ TaskAssignmentRule = (*TaskAssignmentRequiredNameRule)(nil)

func (tarnr *TaskAssignmentRequiredNameRule) Check(item *TaskAssignment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tarnr.Message}
	}
	return []string{}
}

type TaskAssignmentApprovedGuardRule struct {
	Limit float64
}

var _ TaskAssignmentRule = (*TaskAssignmentApprovedGuardRule)(nil)

func (taagr *TaskAssignmentApprovedGuardRule) Check(item *TaskAssignment) []string {
	if item.Approved && item.UnitPrice > taagr.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while approved", item.UnitPrice, taagr.Limit)}
	}
	return []string{}
}

// TaskAssignmentValidator runs every rule of a task assignment.
type TaskAssignmentValidator struct {
	Rules []TaskAssignmentRule
}

func (tav *TaskAssignmentValidator) Validate(item *TaskAssignment) []string {
	problems := []string{}
	for _, rule := range tav.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (tav *TaskAssignmentValidator) RequireValid(item *TaskAssignment) error {
	problems := tav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tav *TaskAssignmentValidator) ValidateAll(items []*TaskAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskAssignmentValidator() *TaskAssignmentValidator {
	return &TaskAssignmentValidator{
		Rules: []TaskAssignmentRule{
			&TaskAssignmentChannelLengthRule{MaxLength: 64},
			&TaskAssignmentRequiredCodeRule{Message: "task assignment needs a value"},
			&TaskAssignmentRequiredChannelRule{Message: "task assignment needs a value"},
			&TaskAssignmentCodeLengthRule{MaxLength: 64},
			&TaskAssignmentRequiredNameRule{Message: "task assignment needs an entry"},
			&TaskAssignmentApprovedGuardRule{Limit: 3.2},
		},
	}
}

// TaskAssignmentStore keeps task assignments by code.
type TaskAssignmentStore interface {
	Find(code string) (*TaskAssignment, bool)
	Save(item *TaskAssignment)
	Remove(code string) bool
	List() []*TaskAssignment
}

// MemoryTaskAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryTaskAssignmentStore struct {
	Items map[string]*TaskAssignment
	Order []string
}

var _ TaskAssignmentStore = (*MemoryTaskAssignmentStore)(nil)

func (m *MemoryTaskAssignmentStore) Find(code string) (*TaskAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskAssignmentStore) Save(item *TaskAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskAssignmentStore) Remove(code string) bool {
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

func (m *MemoryTaskAssignmentStore) List() []*TaskAssignment {
	out := []*TaskAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskAssignmentStore() TaskAssignmentStore {
	return &MemoryTaskAssignmentStore{Items: map[string]*TaskAssignment{}, Order: []string{}}
}

// CachedTaskAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedTaskAssignmentStore struct {
	Inner  TaskAssignmentStore
	Cache  *cache.TTLCache[*TaskAssignment]
	Hits   int
	Misses int
}

var _ TaskAssignmentStore = (*CachedTaskAssignmentStore)(nil)

func (c *CachedTaskAssignmentStore) Find(code string) (*TaskAssignment, bool) {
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

func (c *CachedTaskAssignmentStore) Save(item *TaskAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskAssignmentStore) List() []*TaskAssignment {
	return c.Inner.List()
}

func NewCachedTaskAssignmentStore(inner TaskAssignmentStore, ttl int, clockValue clock.Clock) TaskAssignmentStore {
	return &CachedTaskAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskAssignment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskAssignmentQuery selects task assignments. Empty fields match all.
type TaskAssignmentQuery struct {
	Channel      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (taq *TaskAssignmentQuery) Matches(item *TaskAssignment) bool {
	if taq.Channel != "" && text.Normalize(item.Channel) != text.Normalize(taq.Channel) {
		return false
	}
	if item.UnitPrice < taq.MinUnitPrice {
		return false
	}
	if len(taq.Statuses) > 0 && !slices.Contains(taq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (taq *TaskAssignmentQuery) Apply(items []*TaskAssignment) []*TaskAssignment {
	matched := collections.Filter(items, func(candidate *TaskAssignment) bool { return taq.Matches(candidate) })
	if taq.Limit > 0 && len(matched) > taq.Limit {
		return collections.Take(matched, taq.Limit)
	}
	return matched
}

func FindTaskAssignments(store TaskAssignmentStore, query *TaskAssignmentQuery) []*TaskAssignment {
	return query.Apply(store.List())
}

// TaskAssignmentModifier is one step of the task assignment calculation.
type TaskAssignmentModifier interface {
	Describe() string
	Adjust(item *TaskAssignment, value float64) float64
}

type MinimumTaskAssignmentAdjuster struct {
	Minimum float64
}

var _ TaskAssignmentModifier = (*MinimumTaskAssignmentAdjuster)(nil)

func (m *MinimumTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskAssignmentAdjuster) Adjust(item *TaskAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredTaskAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskAssignmentModifier = (*TieredTaskAssignmentAdjuster)(nil)

func (ttaa *TieredTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttaa.Bounds))
}

func (ttaa *TieredTaskAssignmentAdjuster) Adjust(item *TaskAssignment, value float64) float64 {
	for index := range len(ttaa.Bounds) {
		if value <= ttaa.Bounds[index] && index < len(ttaa.Rates) {
			return value * ttaa.Rates[index]
		}
	}
	return value
}

type PercentTaskAssignmentAdjuster struct {
	Percent float64
}

var _ TaskAssignmentModifier = (*PercentTaskAssignmentAdjuster)(nil)

func (p *PercentTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskAssignmentAdjuster) Adjust(item *TaskAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelTaskAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ TaskAssignmentModifier = (*ChannelTaskAssignmentAdjuster)(nil)

func (c *ChannelTaskAssignmentAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelTaskAssignmentAdjuster) Adjust(item *TaskAssignment, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTaskAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskAssignmentModifier = (*FlaggedTaskAssignmentAdjuster)(nil)

func (f *FlaggedTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskAssignmentAdjuster) Adjust(item *TaskAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// TaskAssignmentEngine runs the task assignment steps in order and keeps a trace of each.
type TaskAssignmentEngine struct {
	Steps   []TaskAssignmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tae *TaskAssignmentEngine) Evaluate(item *TaskAssignment) float64 {
	current := item.AdjustedExposure()
	tae.Trace = []string{}
	for _, step := range tae.Steps {
		next := step.Adjust(item, current)
		tae.Trace = append(tae.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tae.Floor, tae.Ceiling)
}

func (tae *TaskAssignmentEngine) Explain() string {
	return strings.Join(tae.Trace, "\n")
}

func (tae *TaskAssignmentEngine) EvaluateAll(items []*TaskAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tae.Evaluate(item)
	}
	return results
}

func DefaultTaskAssignmentEngine(flagsValue *flags.Registry) *TaskAssignmentEngine {
	return &TaskAssignmentEngine{
		Steps: []TaskAssignmentModifier{
			&MinimumTaskAssignmentAdjuster{Minimum: 48.4},
			&TieredTaskAssignmentAdjuster{Bounds: []float64{2649.0, 3679.0}, Rates: []float64{0.98, 1.07}},
			&PercentTaskAssignmentAdjuster{Percent: 10.7},
			&ChannelTaskAssignmentAdjuster{Factors: map[string]float64{"retail": 1.38, "central": 1.33}},
			&FlaggedTaskAssignmentAdjuster{Flags: flagsValue, Flag: "task-assignment-fallback", Percent: 7.6},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 43260.1,
	}
}

// TaskAssignmentReport totals of task assignments by channel.
type TaskAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tar *TaskAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tar.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tar.Totals[key] })
	return collections.Take(ranked, count)
}

func (tar *TaskAssignmentReport) Render() string {
	tableValue := table.NewTable(tar.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tar.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskAssignmentReport(title string, items []*TaskAssignment, clockValue clock.Clock) *TaskAssignmentReport {
	groups := collections.GroupBy(items, func(entry *TaskAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskAssignment) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskAssignmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskAssignmentBudgetFit counts how many amounts fit in a budget of 9919.0, in order.
func TaskAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9919.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TaskAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
