// Package draft holds the task draft records of storeops's task work, and the rules, stores, and calculations
// around them.
package draft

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

// TaskDraftStatus where a task draft is in its life cycle.
type TaskDraftStatus string

const (
	TaskDraftStatusRequested TaskDraftStatus = "requested"
	TaskDraftStatusGranted   TaskDraftStatus = "granted"
	TaskDraftStatusRevoked   TaskDraftStatus = "revoked"
	TaskDraftStatusExpired   TaskDraftStatus = "expired"
)

// TaskDraft is one task draft, with what the planners need to act on it.
type TaskDraft struct {
	Code     string
	Title    string
	Checksum string
	Budget   float64
	Unit     string
	Attempts int
	Cost     float64
	Maximum  float64
	Status   TaskDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (td *TaskDraft) IsTerminal() bool {
	switch td.Status {
	case TaskDraftStatusExpired:
		return true
	}
	return false
}

func (td *TaskDraft) CanMoveTo(next TaskDraftStatus) bool {
	switch td.Status {
	case TaskDraftStatusRequested:
		return next == TaskDraftStatusGranted
	case TaskDraftStatusGranted:
		switch next {
		case TaskDraftStatusRevoked, TaskDraftStatusExpired:
			return true
		}
		return false
	case TaskDraftStatusRevoked:
		return next == TaskDraftStatusExpired
	}
	return false
}

func (td *TaskDraft) MoveTo(next TaskDraftStatus) error {
	if !td.CanMoveTo(next) {
		return fmt.Errorf("task draft %v cannot move from %v to %v", td.Code, td.Status, next)
	}
	td.Status = next
	return nil
}

func (td *TaskDraft) Label() string {
	return fmt.Sprintf("%v (%v)", td.Code, td.Title)
}

func (td *TaskDraft) WeightedTotal() float64 {
	return math.Round(td.Budget*float64(td.Attempts)*100) / 100
}

func (td *TaskDraft) Copy() *TaskDraft {
	return &TaskDraft{
		Code:     td.Code,
		Title:    td.Title,
		Checksum: td.Checksum,
		Budget:   td.Budget,
		Unit:     td.Unit,
		Attempts: td.Attempts,
		Cost:     td.Cost,
		Maximum:  td.Maximum,
		Status:   td.Status,
	}
}

func (td *TaskDraft) GroupKey() string {
	return text.Normalize(td.Unit)
}

// NewTaskDraft starts a task draft in status requested.
func NewTaskDraft(code string, title string) *TaskDraft {
	return &TaskDraft{
		Code:     code,
		Title:    title,
		Checksum: "",
		Budget:   0.0,
		Unit:     "",
		Attempts: 0,
		Cost:     0.0,
		Maximum:  0.0,
		Status:   TaskDraftStatusRequested,
	}
}

// TaskDraftRule is a rule a task draft must pass. Check returns its problems, or none.
type TaskDraftRule interface {
	Check(item *TaskDraft) []string
}

type TaskDraftUnitLengthRule struct {
	MaxLength int
}

var _ TaskDraftRule = (*TaskDraftUnitLengthRule)(nil)

func (tdulr *TaskDraftUnitLengthRule) Check(item *TaskDraft) []string {
	size := len(item.Unit)
	if size > tdulr.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, tdulr.MaxLength)}
	}
	return []string{}
}

type TaskDraftCodeLengthRule struct {
	MaxLength int
}

var _ TaskDraftRule = (*TaskDraftCodeLengthRule)(nil)

func (tdclr *TaskDraftCodeLengthRule) Check(item *TaskDraft) []string {
	size := len(item.Code)
	if size > tdclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tdclr.MaxLength)}
	}
	return []string{}
}

type TaskDraftBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ TaskDraftRule = (*TaskDraftBudgetRangeRule)(nil)

func (tdbrr *TaskDraftBudgetRangeRule) Check(item *TaskDraft) []string {
	value := item.Budget
	problems := []string{}
	if value < tdbrr.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, tdbrr.Min))
	}
	if value > tdbrr.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, tdbrr.Max))
	}
	return problems
}

type TaskDraftRequiredUnitRule struct {
	Message string
}

var _ TaskDraftRule = (*TaskDraftRequiredUnitRule)(nil)

func (tdrur *TaskDraftRequiredUnitRule) Check(item *TaskDraft) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{tdrur.Message}
	}
	return []string{}
}

type TaskDraftRequiredCodeRule struct {
	Message string
}

var _ TaskDraftRule = (*TaskDraftRequiredCodeRule)(nil)

func (tdrcr *TaskDraftRequiredCodeRule) Check(item *TaskDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tdrcr.Message}
	}
	return []string{}
}

// TaskDraftValidator runs every rule of a task draft.
type TaskDraftValidator struct {
	Rules []TaskDraftRule
}

func (tdv *TaskDraftValidator) Validate(item *TaskDraft) []string {
	problems := []string{}
	for _, rule := range tdv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tdv *TaskDraftValidator) RequireValid(item *TaskDraft) error {
	problems := tdv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tdv *TaskDraftValidator) ValidateAll(items []*TaskDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tdv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskDraftValidator() *TaskDraftValidator {
	return &TaskDraftValidator{
		Rules: []TaskDraftRule{
			&TaskDraftUnitLengthRule{MaxLength: 120},
			&TaskDraftCodeLengthRule{MaxLength: 64},
			&TaskDraftBudgetRangeRule{Min: 2.5, Max: 3795.0},
			&TaskDraftRequiredUnitRule{Message: "task draft needs an entry"},
			&TaskDraftRequiredCodeRule{Message: "task draft needs this field"},
		},
	}
}

// TaskDraftStore keeps task drafts by code.
type TaskDraftStore interface {
	Find(code string) (*TaskDraft, bool)
	Save(item *TaskDraft)
	Remove(code string) bool
	List() []*TaskDraft
}

// MemoryTaskDraftStore keeps records in memory, in the order they were first saved.
type MemoryTaskDraftStore struct {
	Items map[string]*TaskDraft
	Order []string
}

var _ TaskDraftStore = (*MemoryTaskDraftStore)(nil)

func (m *MemoryTaskDraftStore) Find(code string) (*TaskDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskDraftStore) Save(item *TaskDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskDraftStore) Remove(code string) bool {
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

func (m *MemoryTaskDraftStore) List() []*TaskDraft {
	out := []*TaskDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskDraftStore() TaskDraftStore {
	return &MemoryTaskDraftStore{Items: map[string]*TaskDraft{}, Order: []string{}}
}

// CachedTaskDraftStore serves reads from a short-lived cache in front of another store.
type CachedTaskDraftStore struct {
	Inner  TaskDraftStore
	Cache  *cache.TTLCache[*TaskDraft]
	Hits   int
	Misses int
}

var _ TaskDraftStore = (*CachedTaskDraftStore)(nil)

func (c *CachedTaskDraftStore) Find(code string) (*TaskDraft, bool) {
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

func (c *CachedTaskDraftStore) Save(item *TaskDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskDraftStore) List() []*TaskDraft {
	return c.Inner.List()
}

func NewCachedTaskDraftStore(inner TaskDraftStore, ttl int, clockValue clock.Clock) TaskDraftStore {
	return &CachedTaskDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskDraftQuery selects task drafts. Empty fields match all.
type TaskDraftQuery struct {
	Unit      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (tdq *TaskDraftQuery) Matches(item *TaskDraft) bool {
	if tdq.Unit != "" && text.Normalize(item.Unit) != text.Normalize(tdq.Unit) {
		return false
	}
	if item.Budget < tdq.MinBudget {
		return false
	}
	if len(tdq.Statuses) > 0 && !slices.Contains(tdq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tdq *TaskDraftQuery) Apply(items []*TaskDraft) []*TaskDraft {
	matched := collections.Filter(items, func(candidate *TaskDraft) bool { return tdq.Matches(candidate) })
	if tdq.Limit > 0 && len(matched) > tdq.Limit {
		return collections.Take(matched, tdq.Limit)
	}
	return matched
}

func FindTaskDrafts(store TaskDraftStore, query *TaskDraftQuery) []*TaskDraft {
	return query.Apply(store.List())
}

// TaskDraftStep is one step of the task draft calculation.
type TaskDraftStep interface {
	Describe() string
	Adjust(item *TaskDraft, value float64) float64
}

type CapTaskDraftAdjuster struct {
	Cap float64
}

var _ TaskDraftStep = (*CapTaskDraftAdjuster)(nil)

func (c *CapTaskDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskDraftAdjuster) Adjust(item *TaskDraft, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingTaskDraftAdjuster struct {
	Step float64
}

var _ TaskDraftStep = (*RoundingTaskDraftAdjuster)(nil)

func (r *RoundingTaskDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskDraftAdjuster) Adjust(item *TaskDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentTaskDraftAdjuster struct {
	Percent float64
}

var _ TaskDraftStep = (*PercentTaskDraftAdjuster)(nil)

func (p *PercentTaskDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskDraftAdjuster) Adjust(item *TaskDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type UnitTaskDraftAdjuster struct {
	Factors map[string]float64
}

var _ TaskDraftStep = (*UnitTaskDraftAdjuster)(nil)

func (u *UnitTaskDraftAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitTaskDraftAdjuster) Adjust(item *TaskDraft, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TaskDraftCostOffsetAdjuster struct {
	Weight float64
}

var _ TaskDraftStep = (*TaskDraftCostOffsetAdjuster)(nil)

func (tdcoa *TaskDraftCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", tdcoa.Weight)
}

func (tdcoa *TaskDraftCostOffsetAdjuster) Adjust(item *TaskDraft, value float64) float64 {
	return value + item.Cost*tdcoa.Weight
}

// TaskDraftEngine runs the task draft steps in order and keeps a trace of each.
type TaskDraftEngine struct {
	Steps   []TaskDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tde *TaskDraftEngine) Evaluate(item *TaskDraft) float64 {
	current := item.WeightedTotal()
	tde.Trace = []string{}
	for index := range len(tde.Steps) {
		step := tde.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tde.Trace = append(tde.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tde.Floor {
		return tde.Floor
	}
	if current > tde.Ceiling {
		return tde.Ceiling
	}
	return current
}

func (tde *TaskDraftEngine) Explain() string {
	return strings.Join(tde.Trace, "\n")
}

func (tde *TaskDraftEngine) EvaluateAll(items []*TaskDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tde.Evaluate(item)
	}
	return results
}

func DefaultTaskDraftEngine() *TaskDraftEngine {
	return &TaskDraftEngine{
		Steps: []TaskDraftStep{
			&CapTaskDraftAdjuster{Cap: 29603.0},
			&RoundingTaskDraftAdjuster{Step: 0.25},
			&PercentTaskDraftAdjuster{Percent: -9.1},
			&UnitTaskDraftAdjuster{Factors: map[string]float64{"online": 0.81, "west": 0.75}},
			&TaskDraftCostOffsetAdjuster{Weight: 1.7},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 10796.8,
	}
}

// TaskDraftView how screens and exports show a task draft.
type TaskDraftView struct {
	Code         string
	TitleText    string
	ChecksumText string
	BudgetText   string
	Unit         string
	Attempts     string
	Cost         string
	Maximum      string
	StatusLabel  string
}

func ToTaskDraftView(item *TaskDraft) *TaskDraftView {
	return &TaskDraftView{
		Code:         text.Truncate(item.Code, 80),
		TitleText:    text.Truncate(item.Title, 64),
		ChecksumText: item.Checksum,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Unit:         item.Unit,
		Attempts:     strconv.Itoa(item.Attempts),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTaskDraftViews(items []*TaskDraft) []*TaskDraftView {
	views := []*TaskDraftView{}
	for _, item := range items {
		views = append(views, ToTaskDraftView(item))
	}
	return views
}

func SumTaskDraftView(view *TaskDraftView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedBudget + float64(parsedAttempts) + parsedCost, nil
}

// TaskDraftWorkflow moves task drafts through their life cycle and keeps a journal of what it did.
type TaskDraftWorkflow struct {
	Store     TaskDraftStore
	Validator *TaskDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskDraftEngine
}

func (tdw *TaskDraftWorkflow) note(message string) {
	tdw.Journal = append(tdw.Journal, fmt.Sprintf("%v %v", tdw.Clock.Now(), message))
}

func (tdw *TaskDraftWorkflow) Submit(code string) error {
	item, ok := tdw.Store.Find(code)
	if !ok {
		return fmt.Errorf("task draft %v not found", code)
	}
	if err := tdw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tdw.Store.Save(item)
	tdw.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tdw *TaskDraftWorkflow) Settle(code string, reason string) error {
	item, ok := tdw.Store.Find(code)
	if !ok {
		return fmt.Errorf("task draft %v not found", code)
	}
	if item.IsTerminal() {
		tdw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tdw.Store.Save(item)
	tdw.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tdw *TaskDraftWorkflow) Estimate(code string) (float64, error) {
	item, ok := tdw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task draft %v not found", code)
	}
	result := tdw.Engine.Evaluate(item)
	tdw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tdw *TaskDraftWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tdw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tdw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tdw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskDraftWorkflow(store TaskDraftStore, clockValue clock.Clock) *TaskDraftWorkflow {
	return &TaskDraftWorkflow{
		Store:     store,
		Validator: DefaultTaskDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskDraftEngine(),
	}
}

func TaskDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TaskDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
