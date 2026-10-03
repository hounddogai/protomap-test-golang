package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskSegmentStatus where a task segment is in its life cycle.
type TaskSegmentStatus string

const (
	TaskSegmentStatusIdle     TaskSegmentStatus = "idle"
	TaskSegmentStatusWarming  TaskSegmentStatus = "warming"
	TaskSegmentStatusReady    TaskSegmentStatus = "ready"
	TaskSegmentStatusDraining TaskSegmentStatus = "draining"
	TaskSegmentStatusStopped  TaskSegmentStatus = "stopped"
)

// TaskSegment is a task segment as the task team keeps it.
type TaskSegment struct {
	Code     string
	Title    string
	Attempts int
	Weight   float64
	Quantity int
	Status   TaskSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TaskSegment) IsTerminal() bool {
	switch ts.Status {
	case TaskSegmentStatusStopped:
		return true
	}
	return false
}

func (ts *TaskSegment) CanMoveTo(next TaskSegmentStatus) bool {
	switch ts.Status {
	case TaskSegmentStatusIdle:
		return next == TaskSegmentStatusStopped
	case TaskSegmentStatusWarming:
		return next == TaskSegmentStatusReady || next == TaskSegmentStatusDraining
	case TaskSegmentStatusReady:
		switch next {
		case TaskSegmentStatusDraining, TaskSegmentStatusStopped:
			return true
		}
		return false
	case TaskSegmentStatusDraining:
		return next == TaskSegmentStatusStopped
	}
	return false
}

func (ts *TaskSegment) MoveTo(next TaskSegmentStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("task segment %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	return nil
}

func (ts *TaskSegment) Label() string {
	return fmt.Sprintf("%v / %v", ts.Code, ts.Title)
}

func (ts *TaskSegment) NetLoad() float64 {
	return math.Round((float64(ts.Attempts)+ts.Weight)*100) / 100
}

func (ts *TaskSegment) Copy() *TaskSegment {
	return &TaskSegment{
		Code:     ts.Code,
		Title:    ts.Title,
		Attempts: ts.Attempts,
		Weight:   ts.Weight,
		Quantity: ts.Quantity,
		Status:   ts.Status,
	}
}

func (ts *TaskSegment) GroupKey() string {
	return text.Normalize(ts.Title)
}

// NewTaskSegment starts a task segment in status idle.
func NewTaskSegment(code string, title string) *TaskSegment {
	return &TaskSegment{
		Code:     code,
		Title:    title,
		Attempts: 0,
		Weight:   0.0,
		Quantity: 0,
		Status:   TaskSegmentStatusIdle,
	}
}

// TaskSegmentRule is a rule a task segment must pass. Check returns its problems, or none.
type TaskSegmentRule interface {
	Check(item *TaskSegment) []string
}

type TaskSegmentQuantityRangeRule struct {
	Min int
	Max int
}

var _ TaskSegmentRule = (*TaskSegmentQuantityRangeRule)(nil)

func (tsqrr *TaskSegmentQuantityRangeRule) Check(item *TaskSegment) []string {
	value := item.Quantity
	if value < tsqrr.Min || value > tsqrr.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, tsqrr.Min, tsqrr.Max)}
	}
	return []string{}
}

type TaskSegmentAttemptsRangeRule struct {
	Min int
	Max int
}

var _ TaskSegmentRule = (*TaskSegmentAttemptsRangeRule)(nil)

func (tsarr *TaskSegmentAttemptsRangeRule) Check(item *TaskSegment) []string {
	value := item.Attempts
	problems := []string{}
	if value < tsarr.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, tsarr.Min))
	}
	if value > tsarr.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, tsarr.Max))
	}
	return problems
}

type TaskSegmentCodeLengthRule struct {
	MaxLength int
}

var _ TaskSegmentRule = (*TaskSegmentCodeLengthRule)(nil)

func (tsclr *TaskSegmentCodeLengthRule) Check(item *TaskSegment) []string {
	size := len(item.Code)
	if size > tsclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tsclr.MaxLength)}
	}
	return []string{}
}

type TaskSegmentRequiredTitleRule struct {
	Message string
}

var _ TaskSegmentRule = (*TaskSegmentRequiredTitleRule)(nil)

func (tsrtr *TaskSegmentRequiredTitleRule) Check(item *TaskSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tsrtr.Message}
	}
	return []string{}
}

type TaskSegmentAllowedCodeRule struct {
	Allowed []string
}

var _ TaskSegmentRule = (*TaskSegmentAllowedCodeRule)(nil)

func (tsacr *TaskSegmentAllowedCodeRule) Check(item *TaskSegment) []string {
	if len(tsacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tsacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type TaskSegmentWeightRangeRule struct {
	Min float64
	Max float64
}

var _ TaskSegmentRule = (*TaskSegmentWeightRangeRule)(nil)

func (tswrr *TaskSegmentWeightRangeRule) Check(item *TaskSegment) []string {
	value := item.Weight
	problems := []string{}
	if value < tswrr.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, tswrr.Min))
	}
	if value > tswrr.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, tswrr.Max))
	}
	return problems
}

// TaskSegmentValidator runs every rule of a task segment.
type TaskSegmentValidator struct {
	Rules []TaskSegmentRule
}

func (tsv *TaskSegmentValidator) Validate(item *TaskSegment) []string {
	problems := []string{}
	for _, rule := range tsv.Rules {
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

func (tsv *TaskSegmentValidator) RequireValid(item *TaskSegment) error {
	problems := tsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsv *TaskSegmentValidator) ValidateAll(items []*TaskSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskSegmentValidator() *TaskSegmentValidator {
	return &TaskSegmentValidator{
		Rules: []TaskSegmentRule{
			&TaskSegmentQuantityRangeRule{Min: 120, Max: 86400},
			&TaskSegmentAttemptsRangeRule{Min: 32, Max: 1000},
			&TaskSegmentCodeLengthRule{MaxLength: 80},
			&TaskSegmentRequiredTitleRule{Message: "task segment needs this field"},
			&TaskSegmentAllowedCodeRule{Allowed: []string{"capped", "primary"}},
			&TaskSegmentWeightRangeRule{Min: 9.8, Max: 3772.9},
		},
	}
}

// TaskSegmentStore keeps task segments by code.
type TaskSegmentStore interface {
	Find(code string) (*TaskSegment, bool)
	Save(item *TaskSegment)
	Remove(code string) bool
	List() []*TaskSegment
}

// MemoryTaskSegmentStore keeps records in memory, in the order they were first saved.
type MemoryTaskSegmentStore struct {
	Items map[string]*TaskSegment
	Order []string
}

var _ TaskSegmentStore = (*MemoryTaskSegmentStore)(nil)

func (m *MemoryTaskSegmentStore) Find(code string) (*TaskSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskSegmentStore) Save(item *TaskSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskSegmentStore) Remove(code string) bool {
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

func (m *MemoryTaskSegmentStore) List() []*TaskSegment {
	out := []*TaskSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskSegmentStore() TaskSegmentStore {
	return &MemoryTaskSegmentStore{Items: map[string]*TaskSegment{}, Order: []string{}}
}

// CachedTaskSegmentStore serves reads from a short-lived cache in front of another store.
type CachedTaskSegmentStore struct {
	Inner  TaskSegmentStore
	Cache  *cache.TTLCache[*TaskSegment]
	Hits   int
	Misses int
}

var _ TaskSegmentStore = (*CachedTaskSegmentStore)(nil)

func (c *CachedTaskSegmentStore) Find(code string) (*TaskSegment, bool) {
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

func (c *CachedTaskSegmentStore) Save(item *TaskSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskSegmentStore) List() []*TaskSegment {
	return c.Inner.List()
}

func NewCachedTaskSegmentStore(inner TaskSegmentStore, ttl int, clockValue clock.Clock) TaskSegmentStore {
	return &CachedTaskSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskSegment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskSegmentQuery selects task segments. Empty fields match all.
type TaskSegmentQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (tsq *TaskSegmentQuery) Matches(item *TaskSegment) bool {
	if tsq.Title != "" && text.Normalize(item.Title) != text.Normalize(tsq.Title) {
		return false
	}
	if item.Quantity < tsq.MinQuantity {
		return false
	}
	if len(tsq.Statuses) > 0 && !slices.Contains(tsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsq *TaskSegmentQuery) Apply(items []*TaskSegment) []*TaskSegment {
	matched := collections.Filter(items, func(candidate *TaskSegment) bool { return tsq.Matches(candidate) })
	if tsq.Limit > 0 && len(matched) > tsq.Limit {
		return collections.Take(matched, tsq.Limit)
	}
	return matched
}

func FindTaskSegments(store TaskSegmentStore, query *TaskSegmentQuery) []*TaskSegment {
	return query.Apply(store.List())
}

// TaskSegmentReport totals of task segments by title.
type TaskSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tsr *TaskSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tsr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tsr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tsr *TaskSegmentReport) Render() string {
	tableValue := table.NewTable(tsr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tsr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskSegmentReport(title string, items []*TaskSegment, clockValue clock.Clock) *TaskSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &TaskSegmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskSegmentCoordinator moves task segments through their life cycle and keeps a journal of what it did.
type TaskSegmentCoordinator struct {
	Store     TaskSegmentStore
	Validator *TaskSegmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (tsc *TaskSegmentCoordinator) note(message string) {
	tsc.Journal = append(tsc.Journal, fmt.Sprintf("%v %v", tsc.Clock.Now(), message))
}

func (tsc *TaskSegmentCoordinator) Start(code string) error {
	item, ok := tsc.Store.Find(code)
	if !ok {
		return fmt.Errorf("task segment %v not found", code)
	}
	if err := tsc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskSegmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tsc.Store.Save(item)
	tsc.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tsc *TaskSegmentCoordinator) Retire(code string, reason string) error {
	item, ok := tsc.Store.Find(code)
	if !ok {
		return fmt.Errorf("task segment %v not found", code)
	}
	if item.IsTerminal() {
		tsc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskSegmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tsc.Store.Save(item)
	tsc.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tsc *TaskSegmentCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range tsc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tsc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tsc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskSegmentCoordinator(store TaskSegmentStore, clockValue clock.Clock) *TaskSegmentCoordinator {
	return &TaskSegmentCoordinator{
		Store:     store,
		Validator: DefaultTaskSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeTaskSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TaskSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeTaskSegmentCode puts a task segment code in its canonical TS- form.
func NormalizeTaskSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TS-") {
		return clean
	}
	return fmt.Sprintf("TS-%v", strings.ReplaceAll(clean, " ", "-"))
}
