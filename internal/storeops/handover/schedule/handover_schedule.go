// Package schedule holds the handover schedule records of storeops's handover work, and the rules, stores,
// and calculations around them.
package schedule

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverScheduleStatus where a handover schedule is in its life cycle.
type HandoverScheduleStatus string

const (
	HandoverScheduleStatusOpen     HandoverScheduleStatus = "open"
	HandoverScheduleStatusInReview HandoverScheduleStatus = "in_review"
	HandoverScheduleStatusResolved HandoverScheduleStatus = "resolved"
	HandoverScheduleStatusReopened HandoverScheduleStatus = "reopened"
	HandoverScheduleStatusArchived HandoverScheduleStatus = "archived"
)

// HandoverSchedule is the record of a handover schedule and its current status.
type HandoverSchedule struct {
	Code      string
	Title     string
	Currency  string
	Threshold float64
	Maximum   float64
	Archived  bool
	Discount  float64
	UpdatedAt int
	Capacity  int
	Ceiling   float64
	Status    HandoverScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverSchedule) IsTerminal() bool {
	switch h.Status {
	case HandoverScheduleStatusArchived:
		return true
	}
	return false
}

func (h *HandoverSchedule) CanMoveTo(next HandoverScheduleStatus) bool {
	switch h.Status {
	case HandoverScheduleStatusOpen:
		return next == HandoverScheduleStatusArchived
	case HandoverScheduleStatusInReview:
		return next == HandoverScheduleStatusReopened
	case HandoverScheduleStatusResolved:
		return next == HandoverScheduleStatusReopened
	case HandoverScheduleStatusReopened:
		return next == HandoverScheduleStatusArchived
	}
	return false
}

func (h *HandoverSchedule) MoveTo(next HandoverScheduleStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover schedule %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverSchedule) Label() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Title)
}

func (h *HandoverSchedule) AdjustedValue() float64 {
	return math.Round((float64(h.UpdatedAt)-h.Discount)*100) / 100
}

func (h *HandoverSchedule) Copy() *HandoverSchedule {
	return &HandoverSchedule{
		Code:      h.Code,
		Title:     h.Title,
		Currency:  h.Currency,
		Threshold: h.Threshold,
		Maximum:   h.Maximum,
		Archived:  h.Archived,
		Discount:  h.Discount,
		UpdatedAt: h.UpdatedAt,
		Capacity:  h.Capacity,
		Ceiling:   h.Ceiling,
		Status:    h.Status,
	}
}

func (h *HandoverSchedule) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoverSchedule starts a handover schedule in status open.
func NewHandoverSchedule(code string, title string) *HandoverSchedule {
	return &HandoverSchedule{
		Code:      code,
		Title:     title,
		Currency:  "",
		Threshold: 0.0,
		Maximum:   0.0,
		Archived:  false,
		Discount:  0.0,
		UpdatedAt: 0,
		Capacity:  0,
		Ceiling:   0.0,
		Status:    HandoverScheduleStatusOpen,
	}
}

// HandoverScheduleRule is a rule a handover schedule must pass. Check returns its problems, or none.
type HandoverScheduleRule interface {
	Check(item *HandoverSchedule) []string
}

type HandoverScheduleRequiredTitleRule struct {
	Message string
}

var _ HandoverScheduleRule = (*HandoverScheduleRequiredTitleRule)(nil)

func (h *HandoverScheduleRequiredTitleRule) Check(item *HandoverSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverScheduleCurrencyLengthRule struct {
	MaxLength int
}

var _ HandoverScheduleRule = (*HandoverScheduleCurrencyLengthRule)(nil)

func (h *HandoverScheduleCurrencyLengthRule) Check(item *HandoverSchedule) []string {
	size := len(item.Currency)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverScheduleUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ HandoverScheduleRule = (*HandoverScheduleUpdatedAtRangeRule)(nil)

func (h *HandoverScheduleUpdatedAtRangeRule) Check(item *HandoverSchedule) []string {
	value := item.UpdatedAt
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverScheduleAllowedCodeRule struct {
	Allowed []string
}

var _ HandoverScheduleRule = (*HandoverScheduleAllowedCodeRule)(nil)

func (h *HandoverScheduleAllowedCodeRule) Check(item *HandoverSchedule) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type HandoverScheduleArchivedGuardRule struct {
	Limit float64
}

var _ HandoverScheduleRule = (*HandoverScheduleArchivedGuardRule)(nil)

func (h *HandoverScheduleArchivedGuardRule) Check(item *HandoverSchedule) []string {
	if item.Archived && item.Threshold > h.Limit {
		return []string{fmt.Sprintf("threshold %v exceeds %v while archived", item.Threshold, h.Limit)}
	}
	return []string{}
}

type HandoverScheduleThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverScheduleRule = (*HandoverScheduleThresholdRangeRule)(nil)

func (h *HandoverScheduleThresholdRangeRule) Check(item *HandoverSchedule) []string {
	value := item.Threshold
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

// HandoverScheduleValidator runs every rule of a handover schedule.
type HandoverScheduleValidator struct {
	Rules []HandoverScheduleRule
}

func (h *HandoverScheduleValidator) Validate(item *HandoverSchedule) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverScheduleValidator) RequireValid(item *HandoverSchedule) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverScheduleValidator) ValidateAll(items []*HandoverSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverScheduleValidator() *HandoverScheduleValidator {
	return &HandoverScheduleValidator{
		Rules: []HandoverScheduleRule{
			&HandoverScheduleRequiredTitleRule{Message: "handover schedule needs a value"},
			&HandoverScheduleCurrencyLengthRule{MaxLength: 1000},
			&HandoverScheduleUpdatedAtRangeRule{Min: 80, Max: 255},
			&HandoverScheduleAllowedCodeRule{Allowed: []string{"default", "manual", "tiered"}},
			&HandoverScheduleArchivedGuardRule{Limit: 6.8},
			&HandoverScheduleThresholdRangeRule{Min: 5.4, Max: 188.7},
		},
	}
}

// HandoverScheduleStore keeps handover schedules by code.
type HandoverScheduleStore interface {
	Find(code string) (*HandoverSchedule, bool)
	Save(item *HandoverSchedule)
	Remove(code string) bool
	List() []*HandoverSchedule
}

// MemoryHandoverScheduleStore keeps records in memory, in the order they were first saved.
type MemoryHandoverScheduleStore struct {
	Items map[string]*HandoverSchedule
	Order []string
}

var _ HandoverScheduleStore = (*MemoryHandoverScheduleStore)(nil)

func (m *MemoryHandoverScheduleStore) Find(code string) (*HandoverSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverScheduleStore) Save(item *HandoverSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverScheduleStore) Remove(code string) bool {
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

func (m *MemoryHandoverScheduleStore) List() []*HandoverSchedule {
	out := []*HandoverSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverScheduleStore() HandoverScheduleStore {
	return &MemoryHandoverScheduleStore{Items: map[string]*HandoverSchedule{}, Order: []string{}}
}

// CachedHandoverScheduleStore serves reads from a short-lived cache in front of another store.
type CachedHandoverScheduleStore struct {
	Inner  HandoverScheduleStore
	Cache  *cache.TTLCache[*HandoverSchedule]
	Hits   int
	Misses int
}

var _ HandoverScheduleStore = (*CachedHandoverScheduleStore)(nil)

func (c *CachedHandoverScheduleStore) Find(code string) (*HandoverSchedule, bool) {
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

func (c *CachedHandoverScheduleStore) Save(item *HandoverSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverScheduleStore) List() []*HandoverSchedule {
	return c.Inner.List()
}

func NewCachedHandoverScheduleStore(inner HandoverScheduleStore, ttl int, clockValue clock.Clock) HandoverScheduleStore {
	return &CachedHandoverScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverSchedule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverScheduleQuery selects handover schedules. Empty fields match all.
type HandoverScheduleQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (h *HandoverScheduleQuery) Matches(item *HandoverSchedule) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.Capacity < h.MinCapacity {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverScheduleQuery) Apply(items []*HandoverSchedule) []*HandoverSchedule {
	matched := collections.Filter(items, func(candidate *HandoverSchedule) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverSchedules(store HandoverScheduleStore, query *HandoverScheduleQuery) []*HandoverSchedule {
	return query.Apply(store.List())
}

// HandoverScheduleFactor is one step of the handover schedule calculation.
type HandoverScheduleFactor interface {
	Describe() string
	Adjust(item *HandoverSchedule, value float64) float64
}

type HandoverScheduleCapacityOffsetAdjuster struct {
	Weight float64
}

var _ HandoverScheduleFactor = (*HandoverScheduleCapacityOffsetAdjuster)(nil)

func (h *HandoverScheduleCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", h.Weight)
}

func (h *HandoverScheduleCapacityOffsetAdjuster) Adjust(item *HandoverSchedule, value float64) float64 {
	return value + float64(item.Capacity)*h.Weight
}

type PercentHandoverScheduleAdjuster struct {
	Percent float64
}

var _ HandoverScheduleFactor = (*PercentHandoverScheduleAdjuster)(nil)

func (p *PercentHandoverScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverScheduleAdjuster) Adjust(item *HandoverSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingHandoverScheduleAdjuster struct {
	Step float64
}

var _ HandoverScheduleFactor = (*RoundingHandoverScheduleAdjuster)(nil)

func (r *RoundingHandoverScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverScheduleAdjuster) Adjust(item *HandoverSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredHandoverScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverScheduleFactor = (*TieredHandoverScheduleAdjuster)(nil)

func (thsa *TieredHandoverScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thsa.Bounds))
}

func (thsa *TieredHandoverScheduleAdjuster) Adjust(item *HandoverSchedule, value float64) float64 {
	for index := range len(thsa.Bounds) {
		if value <= thsa.Bounds[index] && index < len(thsa.Rates) {
			return value * thsa.Rates[index]
		}
	}
	return value
}

type TitleHandoverScheduleAdjuster struct {
	Factors map[string]float64
}

var _ HandoverScheduleFactor = (*TitleHandoverScheduleAdjuster)(nil)

func (thsa *TitleHandoverScheduleAdjuster) Describe() string {
	return "by title"
}

func (thsa *TitleHandoverScheduleAdjuster) Adjust(item *HandoverSchedule, value float64) float64 {
	factor, ok := thsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapHandoverScheduleAdjuster struct {
	Cap float64
}

var _ HandoverScheduleFactor = (*CapHandoverScheduleAdjuster)(nil)

func (c *CapHandoverScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverScheduleAdjuster) Adjust(item *HandoverSchedule, value float64) float64 {
	return min(value, c.Cap)
}

// HandoverScheduleEngine runs the handover schedule steps in order and keeps a trace of each.
type HandoverScheduleEngine struct {
	Steps   []HandoverScheduleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverScheduleEngine) Compute(item *HandoverSchedule) float64 {
	current := item.AdjustedValue()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverScheduleEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverScheduleEngine) EvaluateAll(items []*HandoverSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoverScheduleEngine() *HandoverScheduleEngine {
	return &HandoverScheduleEngine{
		Steps: []HandoverScheduleFactor{
			&HandoverScheduleCapacityOffsetAdjuster{Weight: 1.07},
			&PercentHandoverScheduleAdjuster{Percent: 17.3},
			&RoundingHandoverScheduleAdjuster{Step: 0.1},
			&TieredHandoverScheduleAdjuster{Bounds: []float64{1911.0, 9112.0}, Rates: []float64{0.83, 1.06}},
			&TitleHandoverScheduleAdjuster{Factors: map[string]float64{"online": 1.3, "north": 0.73}},
			&CapHandoverScheduleAdjuster{Cap: 10433.0},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 79953.3,
	}
}

// HandoverScheduleService moves handover schedules through their life cycle and keeps a journal of what it
// did.
type HandoverScheduleService struct {
	Store     HandoverScheduleStore
	Validator *HandoverScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverScheduleEngine
}

func (h *HandoverScheduleService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverScheduleService) Submit(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover schedule %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverScheduleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (h *HandoverScheduleService) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover schedule %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverScheduleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (h *HandoverScheduleService) Quote(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover schedule %v not found", code)
	}
	result := h.Engine.Compute(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverScheduleService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoverScheduleService(store HandoverScheduleStore, clockValue clock.Clock) *HandoverScheduleService {
	return &HandoverScheduleService{
		Store:     store,
		Validator: DefaultHandoverScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverScheduleEngine(),
	}
}

func MergeHandoverScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoverScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
