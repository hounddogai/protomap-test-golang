package rule

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskEstimateStatus where a task estimate is in its life cycle.
type TaskEstimateStatus string

const (
	TaskEstimateStatusDraft     TaskEstimateStatus = "draft"
	TaskEstimateStatusPending   TaskEstimateStatus = "pending"
	TaskEstimateStatusActive    TaskEstimateStatus = "active"
	TaskEstimateStatusSuspended TaskEstimateStatus = "suspended"
	TaskEstimateStatusClosed    TaskEstimateStatus = "closed"
)

// TaskEstimate is the record of a task estimate and its current status.
type TaskEstimate struct {
	Code       string
	Name       string
	Attributes map[string]string
	Weight     float64
	Active     bool
	Aisle      string
	Status     TaskEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (te *TaskEstimate) IsTerminal() bool {
	switch te.Status {
	case TaskEstimateStatusClosed:
		return true
	}
	return false
}

func (te *TaskEstimate) CanMoveTo(next TaskEstimateStatus) bool {
	switch te.Status {
	case TaskEstimateStatusDraft:
		switch next {
		case TaskEstimateStatusPending, TaskEstimateStatusActive:
			return true
		}
		return false
	case TaskEstimateStatusPending:
		switch next {
		case TaskEstimateStatusActive, TaskEstimateStatusClosed:
			return true
		}
		return false
	case TaskEstimateStatusActive:
		switch next {
		case TaskEstimateStatusClosed:
			return true
		}
		return false
	case TaskEstimateStatusSuspended:
		return next == TaskEstimateStatusClosed
	}
	return false
}

func (te *TaskEstimate) MoveTo(next TaskEstimateStatus) error {
	if !te.CanMoveTo(next) {
		return fmt.Errorf("task estimate %v cannot move from %v to %v", te.Code, te.Status, next)
	}
	te.Status = next
	return nil
}

func (te *TaskEstimate) Label() string {
	return fmt.Sprintf("%v %v", "task estimate", te.Code)
}

func (te *TaskEstimate) Attribute(key string, fallback string) string {
	found, ok := te.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (te *TaskEstimate) MeasuredValue() float64 {
	return te.Weight
}

func (te *TaskEstimate) Copy() *TaskEstimate {
	return &TaskEstimate{
		Code:       te.Code,
		Name:       te.Name,
		Attributes: te.Attributes,
		Weight:     te.Weight,
		Active:     te.Active,
		Aisle:      te.Aisle,
		Status:     te.Status,
	}
}

func (te *TaskEstimate) GroupKey() string {
	return text.Normalize(te.Name)
}

// NewTaskEstimate starts a task estimate in status draft.
func NewTaskEstimate(code string, name string) *TaskEstimate {
	return &TaskEstimate{
		Code:       code,
		Name:       name,
		Attributes: map[string]string{},
		Weight:     0.0,
		Active:     false,
		Aisle:      "",
		Status:     TaskEstimateStatusDraft,
	}
}

// TaskEstimateRule is a rule a task estimate must pass. Check returns its problems, or none.
type TaskEstimateRule interface {
	Check(item *TaskEstimate) []string
}

type TaskEstimateAllowedNameRule struct {
	Allowed []string
}

var _ TaskEstimateRule = (*TaskEstimateAllowedNameRule)(nil)

func (teanr *TaskEstimateAllowedNameRule) Check(item *TaskEstimate) []string {
	if len(teanr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(teanr.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

type TaskEstimateRequiredCodeRule struct {
	Message string
}

var _ TaskEstimateRule = (*TaskEstimateRequiredCodeRule)(nil)

func (tercr *TaskEstimateRequiredCodeRule) Check(item *TaskEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tercr.Message}
	}
	return []string{}
}

type TaskEstimateCodeLengthRule struct {
	MaxLength int
}

var _ TaskEstimateRule = (*TaskEstimateCodeLengthRule)(nil)

func (teclr *TaskEstimateCodeLengthRule) Check(item *TaskEstimate) []string {
	size := len(item.Code)
	if size > teclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, teclr.MaxLength)}
	}
	return []string{}
}

type TaskEstimateNameLengthRule struct {
	MaxLength int
}

var _ TaskEstimateRule = (*TaskEstimateNameLengthRule)(nil)

func (tenlr *TaskEstimateNameLengthRule) Check(item *TaskEstimate) []string {
	size := len(item.Name)
	if size > tenlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tenlr.MaxLength)}
	}
	return []string{}
}

type TaskEstimateCodePrefixRule struct {
	Prefix string
}

var _ TaskEstimateRule = (*TaskEstimateCodePrefixRule)(nil)

func (tecpr *TaskEstimateCodePrefixRule) Check(item *TaskEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tecpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tecpr.Prefix)}
	}
	return []string{}
}

type TaskEstimateAisleLengthRule struct {
	MaxLength int
}

var _ TaskEstimateRule = (*TaskEstimateAisleLengthRule)(nil)

func (tealr *TaskEstimateAisleLengthRule) Check(item *TaskEstimate) []string {
	size := len(item.Aisle)
	if size > tealr.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, tealr.MaxLength)}
	}
	return []string{}
}

// TaskEstimateValidator runs every rule of a task estimate.
type TaskEstimateValidator struct {
	Rules []TaskEstimateRule
}

func (tev *TaskEstimateValidator) Validate(item *TaskEstimate) []string {
	problems := []string{}
	for _, ruleValue := range tev.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tev *TaskEstimateValidator) RequireValid(item *TaskEstimate) error {
	problems := tev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tev *TaskEstimateValidator) ValidateAll(items []*TaskEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskEstimateValidator() *TaskEstimateValidator {
	return &TaskEstimateValidator{
		Rules: []TaskEstimateRule{
			&TaskEstimateAllowedNameRule{Allowed: []string{}},
			&TaskEstimateRequiredCodeRule{Message: "task estimate needs an entry"},
			&TaskEstimateCodeLengthRule{MaxLength: 32},
			&TaskEstimateNameLengthRule{MaxLength: 1000},
			&TaskEstimateCodePrefixRule{Prefix: "REF"},
			&TaskEstimateAisleLengthRule{MaxLength: 32},
		},
	}
}

// TaskEstimateStore keeps task estimates by code.
type TaskEstimateStore interface {
	Find(code string) (*TaskEstimate, bool)
	Save(item *TaskEstimate)
	Remove(code string) bool
	List() []*TaskEstimate
}

// MemoryTaskEstimateStore keeps records in memory, in the order they were first saved.
type MemoryTaskEstimateStore struct {
	Items map[string]*TaskEstimate
	Order []string
}

var _ TaskEstimateStore = (*MemoryTaskEstimateStore)(nil)

func (m *MemoryTaskEstimateStore) Find(code string) (*TaskEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskEstimateStore) Save(item *TaskEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskEstimateStore) Remove(code string) bool {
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

func (m *MemoryTaskEstimateStore) List() []*TaskEstimate {
	out := []*TaskEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskEstimateStore() TaskEstimateStore {
	return &MemoryTaskEstimateStore{Items: map[string]*TaskEstimate{}, Order: []string{}}
}

// CachedTaskEstimateStore serves reads from a short-lived cache in front of another store.
type CachedTaskEstimateStore struct {
	Inner  TaskEstimateStore
	Cache  *cache.TTLCache[*TaskEstimate]
	Hits   int
	Misses int
}

var _ TaskEstimateStore = (*CachedTaskEstimateStore)(nil)

func (c *CachedTaskEstimateStore) Find(code string) (*TaskEstimate, bool) {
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

func (c *CachedTaskEstimateStore) Save(item *TaskEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskEstimateStore) List() []*TaskEstimate {
	return c.Inner.List()
}

func NewCachedTaskEstimateStore(inner TaskEstimateStore, ttl int, clockValue clock.Clock) TaskEstimateStore {
	return &CachedTaskEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskEstimate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskEstimateQuery selects task estimates. Empty fields match all.
type TaskEstimateQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (teq *TaskEstimateQuery) Matches(item *TaskEstimate) bool {
	if teq.Name != "" && text.Normalize(item.Name) != text.Normalize(teq.Name) {
		return false
	}
	if item.Weight < teq.MinWeight {
		return false
	}
	if len(teq.Statuses) > 0 && !slices.Contains(teq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (teq *TaskEstimateQuery) Apply(items []*TaskEstimate) []*TaskEstimate {
	matched := collections.Filter(items, func(candidate *TaskEstimate) bool { return teq.Matches(candidate) })
	if teq.Limit > 0 && len(matched) > teq.Limit {
		return collections.Take(matched, teq.Limit)
	}
	return matched
}

func FindTaskEstimates(store TaskEstimateStore, query *TaskEstimateQuery) []*TaskEstimate {
	return query.Apply(store.List())
}

// TaskEstimateModifier is one step of the task estimate calculation.
type TaskEstimateModifier interface {
	Describe() string
	Adjust(item *TaskEstimate, value float64) float64
}

type TieredTaskEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskEstimateModifier = (*TieredTaskEstimateAdjuster)(nil)

func (ttea *TieredTaskEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttea.Bounds))
}

func (ttea *TieredTaskEstimateAdjuster) Adjust(item *TaskEstimate, value float64) float64 {
	for index := range len(ttea.Bounds) {
		if value <= ttea.Bounds[index] && index < len(ttea.Rates) {
			return value * ttea.Rates[index]
		}
	}
	return value
}

type TaskEstimateWeightOffsetAdjuster struct {
	Weight float64
}

var _ TaskEstimateModifier = (*TaskEstimateWeightOffsetAdjuster)(nil)

func (tewoa *TaskEstimateWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", tewoa.Weight)
}

func (tewoa *TaskEstimateWeightOffsetAdjuster) Adjust(item *TaskEstimate, value float64) float64 {
	return value + item.Weight*tewoa.Weight
}

type MinimumTaskEstimateAdjuster struct {
	Minimum float64
}

var _ TaskEstimateModifier = (*MinimumTaskEstimateAdjuster)(nil)

func (m *MinimumTaskEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskEstimateAdjuster) Adjust(item *TaskEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// TaskEstimateEngine runs the task estimate steps in order and keeps a trace of each.
type TaskEstimateEngine struct {
	Steps   []TaskEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tee *TaskEstimateEngine) Price(item *TaskEstimate) float64 {
	current := item.MeasuredValue()
	tee.Trace = []string{}
	for index := range len(tee.Steps) {
		step := tee.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tee.Trace = append(tee.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tee.Floor {
		return tee.Floor
	}
	if current > tee.Ceiling {
		return tee.Ceiling
	}
	return current
}

func (tee *TaskEstimateEngine) Explain() string {
	return strings.Join(tee.Trace, "\n")
}

func (tee *TaskEstimateEngine) EvaluateAll(items []*TaskEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tee.Price(item)
	}
	return results
}

func DefaultTaskEstimateEngine() *TaskEstimateEngine {
	return &TaskEstimateEngine{
		Steps: []TaskEstimateModifier{
			&TieredTaskEstimateAdjuster{Bounds: []float64{3938.0, 7241.0}, Rates: []float64{1.05, 0.83}},
			&TaskEstimateWeightOffsetAdjuster{Weight: 0.6},
			&MinimumTaskEstimateAdjuster{Minimum: 44.9},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 71259.8,
	}
}

// TaskEstimateManager moves task estimates through their life cycle and keeps a journal of what it did.
type TaskEstimateManager struct {
	Store     TaskEstimateStore
	Validator *TaskEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskEstimateEngine
}

func (tem *TaskEstimateManager) note(message string) {
	tem.Journal = append(tem.Journal, fmt.Sprintf("%v %v", tem.Clock.Now(), message))
}

func (tem *TaskEstimateManager) Open(code string) error {
	item, ok := tem.Store.Find(code)
	if !ok {
		return fmt.Errorf("task estimate %v not found", code)
	}
	if err := tem.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskEstimateStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tem.Store.Save(item)
	tem.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (tem *TaskEstimateManager) Close(code string, reason string) error {
	item, ok := tem.Store.Find(code)
	if !ok {
		return fmt.Errorf("task estimate %v not found", code)
	}
	if item.IsTerminal() {
		tem.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskEstimateStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tem.Store.Save(item)
	tem.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (tem *TaskEstimateManager) Estimate(code string) (float64, error) {
	item, ok := tem.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task estimate %v not found", code)
	}
	result := tem.Engine.Price(item)
	tem.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tem *TaskEstimateManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tem.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tem.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tem.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskEstimateManager(store TaskEstimateStore, clockValue clock.Clock) *TaskEstimateManager {
	return &TaskEstimateManager{
		Store:     store,
		Validator: DefaultTaskEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskEstimateEngine(),
	}
}

func TaskEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeTaskEstimate runs the default retry policy against a probe that succeeds late.
func ProbeTaskEstimate() int {
	policy := retry.DefaultPolicy("task-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
