package plan

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualScheduleStatus where a accrual schedule is in its life cycle.
type AccrualScheduleStatus string

const (
	AccrualScheduleStatusDraft     AccrualScheduleStatus = "draft"
	AccrualScheduleStatusPending   AccrualScheduleStatus = "pending"
	AccrualScheduleStatusActive    AccrualScheduleStatus = "active"
	AccrualScheduleStatusSuspended AccrualScheduleStatus = "suspended"
	AccrualScheduleStatusClosed    AccrualScheduleStatus = "closed"
)

// AccrualSchedule is one accrual schedule, with what the planners need to act on it.
type AccrualSchedule struct {
	Code         string
	Label        string
	Minimum      float64
	DiscountRate float64
	ContactEmail string
	Capacity     int
	FloorValue   float64
	Version      int
	BatchSize    int
	Ceiling      float64
	Discount     float64
	Status       AccrualScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualSchedule) IsTerminal() bool {
	switch a.Status {
	case AccrualScheduleStatusClosed:
		return true
	}
	return false
}

func (a *AccrualSchedule) CanMoveTo(next AccrualScheduleStatus) bool {
	switch a.Status {
	case AccrualScheduleStatusDraft:
		switch next {
		case AccrualScheduleStatusActive, AccrualScheduleStatusSuspended:
			return true
		}
		return false
	case AccrualScheduleStatusPending:
		return next == AccrualScheduleStatusSuspended
	case AccrualScheduleStatusActive:
		return next == AccrualScheduleStatusSuspended || next == AccrualScheduleStatusClosed
	case AccrualScheduleStatusSuspended:
		return next == AccrualScheduleStatusClosed
	}
	return false
}

func (a *AccrualSchedule) MoveTo(next AccrualScheduleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual schedule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AccrualSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual schedule", a.Code)
}

func (a *AccrualSchedule) AdjustedLoad() float64 {
	return math.Round((a.DiscountRate+a.FloorValue)*100) / 100
}

func (a *AccrualSchedule) Copy() *AccrualSchedule {
	return &AccrualSchedule{
		Code:         a.Code,
		Label:        a.Label,
		Minimum:      a.Minimum,
		DiscountRate: a.DiscountRate,
		ContactEmail: a.ContactEmail,
		Capacity:     a.Capacity,
		FloorValue:   a.FloorValue,
		Version:      a.Version,
		BatchSize:    a.BatchSize,
		Ceiling:      a.Ceiling,
		Discount:     a.Discount,
		Status:       a.Status,
	}
}

func (a *AccrualSchedule) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualSchedule starts a accrual schedule in status draft.
func NewAccrualSchedule(code string, label string) *AccrualSchedule {
	return &AccrualSchedule{
		Code:         code,
		Label:        label,
		Minimum:      0.0,
		DiscountRate: 0.0,
		ContactEmail: "",
		Capacity:     0,
		FloorValue:   0.0,
		Version:      0,
		BatchSize:    0,
		Ceiling:      0.0,
		Discount:     0.0,
		Status:       AccrualScheduleStatusDraft,
	}
}

// AccrualScheduleRule is a rule a accrual schedule must pass. Check returns its problems, or none.
type AccrualScheduleRule interface {
	Check(item *AccrualSchedule) []string
}

type AccrualScheduleAllowedCodeRule struct {
	Allowed []string
}

var _ AccrualScheduleRule = (*AccrualScheduleAllowedCodeRule)(nil)

func (a *AccrualScheduleAllowedCodeRule) Check(item *AccrualSchedule) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type AccrualScheduleRequiredLabelRule struct {
	Message string
}

var _ AccrualScheduleRule = (*AccrualScheduleRequiredLabelRule)(nil)

func (a *AccrualScheduleRequiredLabelRule) Check(item *AccrualSchedule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualScheduleRequiredCodeRule struct {
	Message string
}

var _ AccrualScheduleRule = (*AccrualScheduleRequiredCodeRule)(nil)

func (a *AccrualScheduleRequiredCodeRule) Check(item *AccrualSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualScheduleContactEmailLengthRule struct {
	MaxLength int
}

var _ AccrualScheduleRule = (*AccrualScheduleContactEmailLengthRule)(nil)

func (a *AccrualScheduleContactEmailLengthRule) Check(item *AccrualSchedule) []string {
	size := len(item.ContactEmail)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualScheduleCodeLengthRule struct {
	MaxLength int
}

var _ AccrualScheduleRule = (*AccrualScheduleCodeLengthRule)(nil)

func (a *AccrualScheduleCodeLengthRule) Check(item *AccrualSchedule) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualScheduleDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualScheduleRule = (*AccrualScheduleDiscountRateRangeRule)(nil)

func (a *AccrualScheduleDiscountRateRangeRule) Check(item *AccrualSchedule) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, a.Max))
	}
	return problems
}

// AccrualScheduleValidator runs every rule of a accrual schedule.
type AccrualScheduleValidator struct {
	Rules []AccrualScheduleRule
}

func (a *AccrualScheduleValidator) Validate(item *AccrualSchedule) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualScheduleValidator) RequireValid(item *AccrualSchedule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualScheduleValidator) ValidateAll(items []*AccrualSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualScheduleValidator() *AccrualScheduleValidator {
	return &AccrualScheduleValidator{
		Rules: []AccrualScheduleRule{
			&AccrualScheduleAllowedCodeRule{Allowed: []string{}},
			&AccrualScheduleRequiredLabelRule{Message: "accrual schedule needs this field"},
			&AccrualScheduleRequiredCodeRule{Message: "accrual schedule needs a value"},
			&AccrualScheduleContactEmailLengthRule{MaxLength: 64},
			&AccrualScheduleCodeLengthRule{MaxLength: 120},
			&AccrualScheduleDiscountRateRangeRule{Min: 9.1, Max: 656.4},
		},
	}
}

// AccrualScheduleStore keeps accrual schedules by code.
type AccrualScheduleStore interface {
	Find(code string) (*AccrualSchedule, bool)
	Save(item *AccrualSchedule)
	Remove(code string) bool
	List() []*AccrualSchedule
}

// MemoryAccrualScheduleStore keeps records in memory, in the order they were first saved.
type MemoryAccrualScheduleStore struct {
	Items map[string]*AccrualSchedule
	Order []string
}

var _ AccrualScheduleStore = (*MemoryAccrualScheduleStore)(nil)

func (m *MemoryAccrualScheduleStore) Find(code string) (*AccrualSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualScheduleStore) Save(item *AccrualSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualScheduleStore) Remove(code string) bool {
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

func (m *MemoryAccrualScheduleStore) List() []*AccrualSchedule {
	out := []*AccrualSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualScheduleStore() AccrualScheduleStore {
	return &MemoryAccrualScheduleStore{Items: map[string]*AccrualSchedule{}, Order: []string{}}
}

// CachedAccrualScheduleStore serves reads from a short-lived cache in front of another store.
type CachedAccrualScheduleStore struct {
	Inner  AccrualScheduleStore
	Cache  *cache.TTLCache[*AccrualSchedule]
	Hits   int
	Misses int
}

var _ AccrualScheduleStore = (*CachedAccrualScheduleStore)(nil)

func (c *CachedAccrualScheduleStore) Find(code string) (*AccrualSchedule, bool) {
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

func (c *CachedAccrualScheduleStore) Save(item *AccrualSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualScheduleStore) List() []*AccrualSchedule {
	return c.Inner.List()
}

func NewCachedAccrualScheduleStore(inner AccrualScheduleStore, ttl int, clockValue clock.Clock) AccrualScheduleStore {
	return &CachedAccrualScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualSchedule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualScheduleQuery selects accrual schedules. Empty fields match all.
type AccrualScheduleQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (a *AccrualScheduleQuery) Matches(item *AccrualSchedule) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Discount < a.MinDiscount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualScheduleQuery) Apply(items []*AccrualSchedule) []*AccrualSchedule {
	matched := collections.Filter(items, func(candidate *AccrualSchedule) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualSchedules(store AccrualScheduleStore, query *AccrualScheduleQuery) []*AccrualSchedule {
	return query.Apply(store.List())
}

// AccrualScheduleAdjuster is one step of the accrual schedule calculation.
type AccrualScheduleAdjuster interface {
	Describe() string
	Adjust(item *AccrualSchedule, value float64) float64
}

type RoundingAccrualScheduleAdjuster struct {
	Step float64
}

var _ AccrualScheduleAdjuster = (*RoundingAccrualScheduleAdjuster)(nil)

func (r *RoundingAccrualScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualScheduleAdjuster) Adjust(item *AccrualSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapAccrualScheduleAdjuster struct {
	Cap float64
}

var _ AccrualScheduleAdjuster = (*CapAccrualScheduleAdjuster)(nil)

func (c *CapAccrualScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualScheduleAdjuster) Adjust(item *AccrualSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAccrualScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualScheduleAdjuster = (*TieredAccrualScheduleAdjuster)(nil)

func (tasa *TieredAccrualScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAccrualScheduleAdjuster) Adjust(item *AccrualSchedule, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

type LabelAccrualScheduleAdjuster struct {
	Factors map[string]float64
}

var _ AccrualScheduleAdjuster = (*LabelAccrualScheduleAdjuster)(nil)

func (l *LabelAccrualScheduleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAccrualScheduleAdjuster) Adjust(item *AccrualSchedule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAccrualScheduleAdjuster struct {
	Percent float64
}

var _ AccrualScheduleAdjuster = (*PercentAccrualScheduleAdjuster)(nil)

func (p *PercentAccrualScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualScheduleAdjuster) Adjust(item *AccrualSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type AccrualScheduleDiscountOffsetAdjuster struct {
	Weight float64
}

var _ AccrualScheduleAdjuster = (*AccrualScheduleDiscountOffsetAdjuster)(nil)

func (a *AccrualScheduleDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", a.Weight)
}

func (a *AccrualScheduleDiscountOffsetAdjuster) Adjust(item *AccrualSchedule, value float64) float64 {
	return value + item.Discount*a.Weight
}

// AccrualScheduleEngine runs the accrual schedule steps in order and keeps a trace of each.
type AccrualScheduleEngine struct {
	Steps   []AccrualScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualScheduleEngine) Evaluate(item *AccrualSchedule) float64 {
	current := item.AdjustedLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualScheduleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualScheduleEngine) EvaluateAll(items []*AccrualSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualScheduleEngine() *AccrualScheduleEngine {
	return &AccrualScheduleEngine{
		Steps: []AccrualScheduleAdjuster{
			&RoundingAccrualScheduleAdjuster{Step: 0.05},
			&CapAccrualScheduleAdjuster{Cap: 25828.0},
			&TieredAccrualScheduleAdjuster{
				Bounds: []float64{6008.0, 6435.0, 9972.0},
				Rates:  []float64{1.2, 1.08, 0.96},
			},
			&LabelAccrualScheduleAdjuster{Factors: map[string]float64{"west": 1.26, "retail": 1.05}},
			&PercentAccrualScheduleAdjuster{Percent: -6.9},
			&AccrualScheduleDiscountOffsetAdjuster{Weight: 0.27},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 87570.0,
	}
}

// AccrualScheduleManager moves accrual schedules through their life cycle and keeps a journal of what it did.
type AccrualScheduleManager struct {
	Store     AccrualScheduleStore
	Validator *AccrualScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualScheduleEngine
}

func (a *AccrualScheduleManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualScheduleManager) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual schedule %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualScheduleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AccrualScheduleManager) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual schedule %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualScheduleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AccrualScheduleManager) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual schedule %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualScheduleManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAccrualScheduleManager(store AccrualScheduleStore, clockValue clock.Clock) *AccrualScheduleManager {
	return &AccrualScheduleManager{
		Store:     store,
		Validator: DefaultAccrualScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualScheduleEngine(),
	}
}

func AccrualScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AccrualScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
