// Package milestone holds the task milestone records of storeops's task work, and the rules, stores, and
// calculations around them.
package milestone

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskMilestoneStatus where a task milestone is in its life cycle.
type TaskMilestoneStatus string

const (
	TaskMilestoneStatusPlanned    TaskMilestoneStatus = "planned"
	TaskMilestoneStatusScheduled  TaskMilestoneStatus = "scheduled"
	TaskMilestoneStatusInProgress TaskMilestoneStatus = "in_progress"
	TaskMilestoneStatusCompleted  TaskMilestoneStatus = "completed"
	TaskMilestoneStatusCancelled  TaskMilestoneStatus = "cancelled"
)

// TaskMilestone is one task milestone, with what the planners need to act on it.
type TaskMilestone struct {
	Code        string
	Label       string
	ExpiresAt   int
	Active      bool
	GraceDays   int
	ExternalRef string
	StartsAt    int
	Quantity    int
	Revision    int
	Status      TaskMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tm *TaskMilestone) IsTerminal() bool {
	switch tm.Status {
	case TaskMilestoneStatusCancelled:
		return true
	}
	return false
}

func (tm *TaskMilestone) CanMoveTo(next TaskMilestoneStatus) bool {
	switch tm.Status {
	case TaskMilestoneStatusPlanned:
		return next == TaskMilestoneStatusScheduled
	case TaskMilestoneStatusScheduled:
		return next == TaskMilestoneStatusCompleted || next == TaskMilestoneStatusCancelled
	case TaskMilestoneStatusInProgress:
		switch next {
		case TaskMilestoneStatusCancelled:
			return true
		}
		return false
	case TaskMilestoneStatusCompleted:
		switch next {
		case TaskMilestoneStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tm *TaskMilestone) MoveTo(next TaskMilestoneStatus) error {
	if !tm.CanMoveTo(next) {
		return fmt.Errorf("task milestone %v cannot move from %v to %v", tm.Code, tm.Status, next)
	}
	tm.Status = next
	tm.ExpiresAt = int(time.Now().Unix())
	tm.Revision += 1
	return nil
}

func (tm *TaskMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "task milestone", tm.Code)
}

func (tm *TaskMilestone) ProjectedTotal() float64 {
	return math.Round(float64(tm.Quantity)*float64(tm.Revision)*100) / 100
}

func (tm *TaskMilestone) Copy() *TaskMilestone {
	return &TaskMilestone{
		Code:        tm.Code,
		Label:       tm.Label,
		ExpiresAt:   tm.ExpiresAt,
		Active:      tm.Active,
		GraceDays:   tm.GraceDays,
		ExternalRef: tm.ExternalRef,
		StartsAt:    tm.StartsAt,
		Quantity:    tm.Quantity,
		Revision:    tm.Revision,
		Status:      tm.Status,
	}
}

func (tm *TaskMilestone) GroupKey() string {
	return text.Normalize(tm.Label)
}

// NewTaskMilestone starts a task milestone in status planned.
func NewTaskMilestone(code string, label string) *TaskMilestone {
	return &TaskMilestone{
		Code:        code,
		Label:       label,
		ExpiresAt:   0,
		Active:      false,
		GraceDays:   0,
		ExternalRef: "",
		StartsAt:    0,
		Quantity:    0,
		Revision:    0,
		Status:      TaskMilestoneStatusPlanned,
	}
}

// TaskMilestoneRule is a rule a task milestone must pass. Check returns its problems, or none.
type TaskMilestoneRule interface {
	Check(item *TaskMilestone) []string
}

type TaskMilestoneExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ TaskMilestoneRule = (*TaskMilestoneExpiresAtRangeRule)(nil)

func (tmearr *TaskMilestoneExpiresAtRangeRule) Check(item *TaskMilestone) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < tmearr.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, tmearr.Min))
	}
	if value > tmearr.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, tmearr.Max))
	}
	return problems
}

type TaskMilestoneGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ TaskMilestoneRule = (*TaskMilestoneGraceDaysRangeRule)(nil)

func (tmgdrr *TaskMilestoneGraceDaysRangeRule) Check(item *TaskMilestone) []string {
	value := item.GraceDays
	if value < tmgdrr.Min || value > tmgdrr.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, tmgdrr.Min, tmgdrr.Max)}
	}
	return []string{}
}

type TaskMilestoneAllowedLabelRule struct {
	Allowed []string
}

var _ TaskMilestoneRule = (*TaskMilestoneAllowedLabelRule)(nil)

func (tmalr *TaskMilestoneAllowedLabelRule) Check(item *TaskMilestone) []string {
	if len(tmalr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tmalr.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

// TaskMilestoneValidator runs every rule of a task milestone.
type TaskMilestoneValidator struct {
	Rules []TaskMilestoneRule
}

func (tmv *TaskMilestoneValidator) Validate(item *TaskMilestone) []string {
	problems := []string{}
	for _, rule := range tmv.Rules {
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

func (tmv *TaskMilestoneValidator) RequireValid(item *TaskMilestone) error {
	problems := tmv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tmv *TaskMilestoneValidator) ValidateAll(items []*TaskMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tmv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskMilestoneValidator() *TaskMilestoneValidator {
	return &TaskMilestoneValidator{
		Rules: []TaskMilestoneRule{
			&TaskMilestoneExpiresAtRangeRule{Min: 255, Max: 3600},
			&TaskMilestoneGraceDaysRangeRule{Min: 80, Max: 86400},
			&TaskMilestoneAllowedLabelRule{Allowed: []string{}},
		},
	}
}

// TaskMilestoneStore keeps task milestones by code.
type TaskMilestoneStore interface {
	Find(code string) (*TaskMilestone, bool)
	Save(item *TaskMilestone)
	Remove(code string) bool
	List() []*TaskMilestone
}

// MemoryTaskMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryTaskMilestoneStore struct {
	Items map[string]*TaskMilestone
	Order []string
}

var _ TaskMilestoneStore = (*MemoryTaskMilestoneStore)(nil)

func (m *MemoryTaskMilestoneStore) Find(code string) (*TaskMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskMilestoneStore) Save(item *TaskMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskMilestoneStore) Remove(code string) bool {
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

func (m *MemoryTaskMilestoneStore) List() []*TaskMilestone {
	out := []*TaskMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskMilestoneStore() TaskMilestoneStore {
	return &MemoryTaskMilestoneStore{Items: map[string]*TaskMilestone{}, Order: []string{}}
}

// CachedTaskMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedTaskMilestoneStore struct {
	Inner  TaskMilestoneStore
	Cache  *cache.TTLCache[*TaskMilestone]
	Hits   int
	Misses int
}

var _ TaskMilestoneStore = (*CachedTaskMilestoneStore)(nil)

func (c *CachedTaskMilestoneStore) Find(code string) (*TaskMilestone, bool) {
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

func (c *CachedTaskMilestoneStore) Save(item *TaskMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskMilestoneStore) List() []*TaskMilestone {
	return c.Inner.List()
}

func NewCachedTaskMilestoneStore(inner TaskMilestoneStore, ttl int, clockValue clock.Clock) TaskMilestoneStore {
	return &CachedTaskMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskMilestone](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskMilestoneQuery selects task milestones. Empty fields match all.
type TaskMilestoneQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (tmq *TaskMilestoneQuery) Matches(item *TaskMilestone) bool {
	if tmq.Label != "" && text.Normalize(item.Label) != text.Normalize(tmq.Label) {
		return false
	}
	if item.GraceDays < tmq.MinGraceDays {
		return false
	}
	if len(tmq.Statuses) > 0 && !slices.Contains(tmq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tmq *TaskMilestoneQuery) Apply(items []*TaskMilestone) []*TaskMilestone {
	matched := collections.Filter(items, func(candidate *TaskMilestone) bool { return tmq.Matches(candidate) })
	if tmq.Limit > 0 && len(matched) > tmq.Limit {
		return collections.Take(matched, tmq.Limit)
	}
	return matched
}

func FindTaskMilestones(store TaskMilestoneStore, query *TaskMilestoneQuery) []*TaskMilestone {
	return query.Apply(store.List())
}

// TaskMilestoneAdjuster is one step of the task milestone calculation.
type TaskMilestoneAdjuster interface {
	Describe() string
	Adjust(item *TaskMilestone, value float64) float64
}

type LabelTaskMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ TaskMilestoneAdjuster = (*LabelTaskMilestoneAdjuster)(nil)

func (l *LabelTaskMilestoneAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTaskMilestoneAdjuster) Adjust(item *TaskMilestone, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredTaskMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskMilestoneAdjuster = (*TieredTaskMilestoneAdjuster)(nil)

func (ttma *TieredTaskMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttma.Bounds))
}

func (ttma *TieredTaskMilestoneAdjuster) Adjust(item *TaskMilestone, value float64) float64 {
	for index := range len(ttma.Bounds) {
		if value <= ttma.Bounds[index] && index < len(ttma.Rates) {
			return value * ttma.Rates[index]
		}
	}
	return value
}

type PercentTaskMilestoneAdjuster struct {
	Percent float64
}

var _ TaskMilestoneAdjuster = (*PercentTaskMilestoneAdjuster)(nil)

func (p *PercentTaskMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskMilestoneAdjuster) Adjust(item *TaskMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedTaskMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskMilestoneAdjuster = (*FlaggedTaskMilestoneAdjuster)(nil)

func (f *FlaggedTaskMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskMilestoneAdjuster) Adjust(item *TaskMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumTaskMilestoneAdjuster struct {
	Minimum float64
}

var _ TaskMilestoneAdjuster = (*MinimumTaskMilestoneAdjuster)(nil)

func (m *MinimumTaskMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskMilestoneAdjuster) Adjust(item *TaskMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapTaskMilestoneAdjuster struct {
	Cap float64
}

var _ TaskMilestoneAdjuster = (*CapTaskMilestoneAdjuster)(nil)

func (c *CapTaskMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskMilestoneAdjuster) Adjust(item *TaskMilestone, value float64) float64 {
	return min(value, c.Cap)
}

// TaskMilestoneEngine runs the task milestone steps in order and keeps a trace of each.
type TaskMilestoneEngine struct {
	Steps   []TaskMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tme *TaskMilestoneEngine) Evaluate(item *TaskMilestone) float64 {
	current := item.ProjectedTotal()
	tme.Trace = []string{}
	for index := range len(tme.Steps) {
		step := tme.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tme.Trace = append(tme.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tme.Floor {
		return tme.Floor
	}
	if current > tme.Ceiling {
		return tme.Ceiling
	}
	return current
}

func (tme *TaskMilestoneEngine) Explain() string {
	return strings.Join(tme.Trace, "\n")
}

func (tme *TaskMilestoneEngine) EvaluateAll(items []*TaskMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tme.Evaluate(item)
	}
	return results
}

func DefaultTaskMilestoneEngine(flagsValue *flags.Registry) *TaskMilestoneEngine {
	return &TaskMilestoneEngine{
		Steps: []TaskMilestoneAdjuster{
			&LabelTaskMilestoneAdjuster{
				Factors: map[string]float64{"south": 1.19, "online": 1.17, "west": 1.24},
			},
			&TieredTaskMilestoneAdjuster{Bounds: []float64{3148.0, 3314.0}, Rates: []float64{0.87, 1.08}},
			&PercentTaskMilestoneAdjuster{Percent: 18.6},
			&FlaggedTaskMilestoneAdjuster{Flags: flagsValue, Flag: "task-milestone-capped", Percent: 4.7},
			&MinimumTaskMilestoneAdjuster{Minimum: 34.8},
			&CapTaskMilestoneAdjuster{Cap: 40945.0},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 87801.7,
	}
}

// TaskMilestoneView how screens and exports show a task milestone.
type TaskMilestoneView struct {
	Code         string
	Label        string
	ExpiresAt    string
	Active       string
	GraceDays    string
	ExternalRef  string
	StartsAtText string
	Quantity     string
	Revision     string
	StatusLabel  string
}

func ToTaskMilestoneView(item *TaskMilestone) *TaskMilestoneView {
	return &TaskMilestoneView{
		Code:         item.Code,
		Label:        item.Label,
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		Active:       fmt.Sprintf("%v", item.Active),
		GraceDays:    strconv.Itoa(item.GraceDays),
		ExternalRef:  text.Truncate(item.ExternalRef, 40),
		StartsAtText: strconv.Itoa(item.StartsAt),
		Quantity:     strconv.Itoa(item.Quantity),
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTaskMilestoneViews(items []*TaskMilestone) []*TaskMilestoneView {
	views := []*TaskMilestoneView{}
	for _, item := range items {
		views = append(views, ToTaskMilestoneView(item))
	}
	return views
}

func SumTaskMilestoneView(view *TaskMilestoneView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedGraceDays) + float64(parsedStartsAt), nil
}

// TaskMilestoneCoordinator moves task milestones through their life cycle and keeps a journal of what it did.
type TaskMilestoneCoordinator struct {
	Store     TaskMilestoneStore
	Validator *TaskMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskMilestoneEngine
}

func (tmc *TaskMilestoneCoordinator) note(message string) {
	tmc.Journal = append(tmc.Journal, fmt.Sprintf("%v %v", tmc.Clock.Now(), message))
}

func (tmc *TaskMilestoneCoordinator) Advance(code string) error {
	item, ok := tmc.Store.Find(code)
	if !ok {
		return fmt.Errorf("task milestone %v not found", code)
	}
	if err := tmc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskMilestoneStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tmc.Store.Save(item)
	tmc.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (tmc *TaskMilestoneCoordinator) Settle(code string, reason string) error {
	item, ok := tmc.Store.Find(code)
	if !ok {
		return fmt.Errorf("task milestone %v not found", code)
	}
	if item.IsTerminal() {
		tmc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskMilestoneStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tmc.Store.Save(item)
	tmc.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (tmc *TaskMilestoneCoordinator) Quote(code string) (float64, error) {
	item, ok := tmc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task milestone %v not found", code)
	}
	result := tmc.Engine.Evaluate(item)
	tmc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tmc *TaskMilestoneCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tmc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := tmc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tmc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskMilestoneCoordinator(store TaskMilestoneStore, clockValue clock.Clock, flagsValue *flags.Registry) *TaskMilestoneCoordinator {
	return &TaskMilestoneCoordinator{
		Store:     store,
		Validator: DefaultTaskMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskMilestoneEngine(flagsValue),
	}
}

func TaskMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeTaskMilestone runs the default retry policy against a probe that succeeds late.
func ProbeTaskMilestone() int {
	policy := retry.DefaultPolicy("task-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// TaskMilestoneBudgetFit counts how many amounts fit in a budget of 46724.0, in order.
func TaskMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46724.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeTaskMilestoneCode puts a task milestone code in its canonical TM- form.
func NormalizeTaskMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TM-") {
		return clean
	}
	return fmt.Sprintf("TM-%v", strings.ReplaceAll(clean, " ", "-"))
}
