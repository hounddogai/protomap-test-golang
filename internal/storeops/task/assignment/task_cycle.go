package assignment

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

// TaskCycleStatus where a task cycle is in its life cycle.
type TaskCycleStatus string

const (
	TaskCycleStatusNew     TaskCycleStatus = "new"
	TaskCycleStatusQueued  TaskCycleStatus = "queued"
	TaskCycleStatusRunning TaskCycleStatus = "running"
	TaskCycleStatusDone    TaskCycleStatus = "done"
	TaskCycleStatusFailed  TaskCycleStatus = "failed"
)

// TaskCycle is the record of a task cycle and its current status.
type TaskCycle struct {
	Code      string
	Title     string
	Category  string
	Channel   string
	Margin    float64
	UnitPrice float64
	Status    TaskCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tc *TaskCycle) IsTerminal() bool {
	switch tc.Status {
	case TaskCycleStatusFailed:
		return true
	}
	return false
}

func (tc *TaskCycle) CanMoveTo(next TaskCycleStatus) bool {
	switch tc.Status {
	case TaskCycleStatusNew:
		switch next {
		case TaskCycleStatusRunning:
			return true
		}
		return false
	case TaskCycleStatusQueued:
		return next == TaskCycleStatusFailed
	case TaskCycleStatusRunning:
		switch next {
		case TaskCycleStatusFailed:
			return true
		}
		return false
	case TaskCycleStatusDone:
		return next == TaskCycleStatusFailed
	}
	return false
}

func (tc *TaskCycle) MoveTo(next TaskCycleStatus) error {
	if !tc.CanMoveTo(next) {
		return fmt.Errorf("task cycle %v cannot move from %v to %v", tc.Code, tc.Status, next)
	}
	tc.Status = next
	return nil
}

func (tc *TaskCycle) Label() string {
	return fmt.Sprintf("%v %v", "task cycle", tc.Code)
}

func (tc *TaskCycle) ProjectedTotal() float64 {
	return math.Round(tc.Margin*tc.UnitPrice*100) / 100
}

func (tc *TaskCycle) Copy() *TaskCycle {
	return &TaskCycle{
		Code:      tc.Code,
		Title:     tc.Title,
		Category:  tc.Category,
		Channel:   tc.Channel,
		Margin:    tc.Margin,
		UnitPrice: tc.UnitPrice,
		Status:    tc.Status,
	}
}

func (tc *TaskCycle) GroupKey() string {
	return text.Normalize(tc.Category)
}

// NewTaskCycle starts a task cycle in status new.
func NewTaskCycle(code string, title string) *TaskCycle {
	return &TaskCycle{
		Code:      code,
		Title:     title,
		Category:  "",
		Channel:   "",
		Margin:    0.0,
		UnitPrice: 0.0,
		Status:    TaskCycleStatusNew,
	}
}

// TaskCycleRule is a rule a task cycle must pass. Check returns its problems, or none.
type TaskCycleRule interface {
	Check(item *TaskCycle) []string
}

type TaskCycleRequiredCodeRule struct {
	Message string
}

var _ TaskCycleRule = (*TaskCycleRequiredCodeRule)(nil)

func (tcrcr *TaskCycleRequiredCodeRule) Check(item *TaskCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tcrcr.Message}
	}
	return []string{}
}

type TaskCycleRequiredCategoryRule struct {
	Message string
}

var _ TaskCycleRule = (*TaskCycleRequiredCategoryRule)(nil)

func (tcrcr *TaskCycleRequiredCategoryRule) Check(item *TaskCycle) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{tcrcr.Message}
	}
	return []string{}
}

type TaskCycleUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ TaskCycleRule = (*TaskCycleUnitPriceRangeRule)(nil)

func (tcuprr *TaskCycleUnitPriceRangeRule) Check(item *TaskCycle) []string {
	value := item.UnitPrice
	if value < tcuprr.Min || value > tcuprr.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, tcuprr.Min, tcuprr.Max)}
	}
	return []string{}
}

type TaskCycleCategoryLengthRule struct {
	MaxLength int
}

var _ TaskCycleRule = (*TaskCycleCategoryLengthRule)(nil)

func (tcclr *TaskCycleCategoryLengthRule) Check(item *TaskCycle) []string {
	size := len(item.Category)
	if size > tcclr.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, tcclr.MaxLength)}
	}
	return []string{}
}

// TaskCycleValidator runs every rule of a task cycle.
type TaskCycleValidator struct {
	Rules []TaskCycleRule
}

func (tcv *TaskCycleValidator) Validate(item *TaskCycle) []string {
	problems := []string{}
	for _, rule := range tcv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcv *TaskCycleValidator) RequireValid(item *TaskCycle) error {
	problems := tcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcv *TaskCycleValidator) ValidateAll(items []*TaskCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskCycleValidator() *TaskCycleValidator {
	return &TaskCycleValidator{
		Rules: []TaskCycleRule{
			&TaskCycleRequiredCodeRule{Message: "task cycle needs an entry"},
			&TaskCycleRequiredCategoryRule{Message: "task cycle needs a value"},
			&TaskCycleUnitPriceRangeRule{Min: 6.9, Max: 2973.8},
			&TaskCycleCategoryLengthRule{MaxLength: 1000},
		},
	}
}

// TaskCycleStore keeps task cycles by code.
type TaskCycleStore interface {
	Find(code string) (*TaskCycle, bool)
	Save(item *TaskCycle)
	Remove(code string) bool
	List() []*TaskCycle
}

// MemoryTaskCycleStore keeps records in memory, in the order they were first saved.
type MemoryTaskCycleStore struct {
	Items map[string]*TaskCycle
	Order []string
}

var _ TaskCycleStore = (*MemoryTaskCycleStore)(nil)

func (m *MemoryTaskCycleStore) Find(code string) (*TaskCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskCycleStore) Save(item *TaskCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskCycleStore) Remove(code string) bool {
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

func (m *MemoryTaskCycleStore) List() []*TaskCycle {
	out := []*TaskCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskCycleStore() TaskCycleStore {
	return &MemoryTaskCycleStore{Items: map[string]*TaskCycle{}, Order: []string{}}
}

// CachedTaskCycleStore serves reads from a short-lived cache in front of another store.
type CachedTaskCycleStore struct {
	Inner  TaskCycleStore
	Cache  *cache.TTLCache[*TaskCycle]
	Hits   int
	Misses int
}

var _ TaskCycleStore = (*CachedTaskCycleStore)(nil)

func (c *CachedTaskCycleStore) Find(code string) (*TaskCycle, bool) {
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

func (c *CachedTaskCycleStore) Save(item *TaskCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskCycleStore) List() []*TaskCycle {
	return c.Inner.List()
}

func NewCachedTaskCycleStore(inner TaskCycleStore, ttl int, clockValue clock.Clock) TaskCycleStore {
	return &CachedTaskCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskCycleQuery selects task cycles. Empty fields match all.
type TaskCycleQuery struct {
	Category     string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (tcq *TaskCycleQuery) Matches(item *TaskCycle) bool {
	if tcq.Category != "" && text.Normalize(item.Category) != text.Normalize(tcq.Category) {
		return false
	}
	if item.UnitPrice < tcq.MinUnitPrice {
		return false
	}
	if len(tcq.Statuses) > 0 && !slices.Contains(tcq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tcq *TaskCycleQuery) Apply(items []*TaskCycle) []*TaskCycle {
	matched := collections.Filter(items, func(candidate *TaskCycle) bool { return tcq.Matches(candidate) })
	if tcq.Limit > 0 && len(matched) > tcq.Limit {
		return collections.Take(matched, tcq.Limit)
	}
	return matched
}

func FindTaskCycles(store TaskCycleStore, query *TaskCycleQuery) []*TaskCycle {
	return query.Apply(store.List())
}

// TaskCycleAdjuster is one step of the task cycle calculation.
type TaskCycleAdjuster interface {
	Describe() string
	Adjust(item *TaskCycle, value float64) float64
}

type CapTaskCycleAdjuster struct {
	Cap float64
}

var _ TaskCycleAdjuster = (*CapTaskCycleAdjuster)(nil)

func (c *CapTaskCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskCycleAdjuster) Adjust(item *TaskCycle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredTaskCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskCycleAdjuster = (*TieredTaskCycleAdjuster)(nil)

func (ttca *TieredTaskCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttca.Bounds))
}

func (ttca *TieredTaskCycleAdjuster) Adjust(item *TaskCycle, value float64) float64 {
	for index := range len(ttca.Bounds) {
		if value <= ttca.Bounds[index] && index < len(ttca.Rates) {
			return value * ttca.Rates[index]
		}
	}
	return value
}

type PercentTaskCycleAdjuster struct {
	Percent float64
}

var _ TaskCycleAdjuster = (*PercentTaskCycleAdjuster)(nil)

func (p *PercentTaskCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskCycleAdjuster) Adjust(item *TaskCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TaskCycleUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ TaskCycleAdjuster = (*TaskCycleUnitPriceOffsetAdjuster)(nil)

func (tcupoa *TaskCycleUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", tcupoa.Weight)
}

func (tcupoa *TaskCycleUnitPriceOffsetAdjuster) Adjust(item *TaskCycle, value float64) float64 {
	return value + item.UnitPrice*tcupoa.Weight
}

type RoundingTaskCycleAdjuster struct {
	Step float64
}

var _ TaskCycleAdjuster = (*RoundingTaskCycleAdjuster)(nil)

func (r *RoundingTaskCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskCycleAdjuster) Adjust(item *TaskCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumTaskCycleAdjuster struct {
	Minimum float64
}

var _ TaskCycleAdjuster = (*MinimumTaskCycleAdjuster)(nil)

func (m *MinimumTaskCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskCycleAdjuster) Adjust(item *TaskCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// TaskCycleEngine runs the task cycle steps in order and keeps a trace of each.
type TaskCycleEngine struct {
	Steps   []TaskCycleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tce *TaskCycleEngine) Compute(item *TaskCycle) float64 {
	current := item.ProjectedTotal()
	tce.Trace = []string{}
	for index := range len(tce.Steps) {
		step := tce.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tce.Trace = append(tce.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tce.Floor {
		return tce.Floor
	}
	if current > tce.Ceiling {
		return tce.Ceiling
	}
	return current
}

func (tce *TaskCycleEngine) Explain() string {
	return strings.Join(tce.Trace, "\n")
}

func (tce *TaskCycleEngine) EvaluateAll(items []*TaskCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tce.Compute(item)
	}
	return results
}

func DefaultTaskCycleEngine() *TaskCycleEngine {
	return &TaskCycleEngine{
		Steps: []TaskCycleAdjuster{
			&CapTaskCycleAdjuster{Cap: 33191.0},
			&TieredTaskCycleAdjuster{
				Bounds: []float64{1232.0, 1957.0, 5123.0},
				Rates:  []float64{1.0, 1.04, 1.2},
			},
			&PercentTaskCycleAdjuster{Percent: -16.3},
			&TaskCycleUnitPriceOffsetAdjuster{Weight: 1.44},
			&RoundingTaskCycleAdjuster{Step: 0.05},
			&MinimumTaskCycleAdjuster{Minimum: 7.5},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 53170.5,
	}
}

// TaskCycleView how screens and exports show a task cycle.
type TaskCycleView struct {
	Code          string
	Title         string
	Category      string
	Channel       string
	Margin        string
	UnitPriceText string
	StatusLabel   string
}

func ToTaskCycleView(item *TaskCycle) *TaskCycleView {
	return &TaskCycleView{
		Code:          text.Truncate(item.Code, 64),
		Title:         item.Title,
		Category:      text.Truncate(item.Category, 80),
		Channel:       item.Channel,
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTaskCycleViews(items []*TaskCycle) []*TaskCycleView {
	views := []*TaskCycleView{}
	for _, item := range items {
		views = append(views, ToTaskCycleView(item))
	}
	return views
}

func SumTaskCycleView(view *TaskCycleView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedMargin + parsedUnitPrice, nil
}

// TaskCycleWorkflow moves task cycles through their life cycle and keeps a journal of what it did.
type TaskCycleWorkflow struct {
	Store     TaskCycleStore
	Validator *TaskCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskCycleEngine
}

func (tcw *TaskCycleWorkflow) note(message string) {
	tcw.Journal = append(tcw.Journal, fmt.Sprintf("%v %v", tcw.Clock.Now(), message))
}

func (tcw *TaskCycleWorkflow) Start(code string) error {
	item, ok := tcw.Store.Find(code)
	if !ok {
		return fmt.Errorf("task cycle %v not found", code)
	}
	if err := tcw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskCycleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tcw.Store.Save(item)
	tcw.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (tcw *TaskCycleWorkflow) Retire(code string, reason string) error {
	item, ok := tcw.Store.Find(code)
	if !ok {
		return fmt.Errorf("task cycle %v not found", code)
	}
	if item.IsTerminal() {
		tcw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskCycleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tcw.Store.Save(item)
	tcw.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (tcw *TaskCycleWorkflow) Evaluate(code string) (float64, error) {
	item, ok := tcw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task cycle %v not found", code)
	}
	result := tcw.Engine.Compute(item)
	tcw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tcw *TaskCycleWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range tcw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tcw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tcw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskCycleWorkflow(store TaskCycleStore, clockValue clock.Clock) *TaskCycleWorkflow {
	return &TaskCycleWorkflow{
		Store:     store,
		Validator: DefaultTaskCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskCycleEngine(),
	}
}

func TaskCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func MergeTaskCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TaskCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
