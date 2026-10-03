package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftPlanStatus where a shift plan is in its life cycle.
type ShiftPlanStatus string

const (
	ShiftPlanStatusOpen     ShiftPlanStatus = "open"
	ShiftPlanStatusInReview ShiftPlanStatus = "in_review"
	ShiftPlanStatusResolved ShiftPlanStatus = "resolved"
	ShiftPlanStatusReopened ShiftPlanStatus = "reopened"
	ShiftPlanStatusArchived ShiftPlanStatus = "archived"
)

// ShiftPlan is the record of a shift plan and its current status.
type ShiftPlan struct {
	Code         string
	Label        string
	Pinned       bool
	Capacity     int
	LeadTimeDays int
	DiscountRate float64
	Reviewer     string
	SKU          string
	Priority     int
	Status       ShiftPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftPlan) IsTerminal() bool {
	switch s.Status {
	case ShiftPlanStatusArchived:
		return true
	}
	return false
}

func (s *ShiftPlan) CanMoveTo(next ShiftPlanStatus) bool {
	switch s.Status {
	case ShiftPlanStatusOpen:
		return next == ShiftPlanStatusArchived
	case ShiftPlanStatusInReview:
		switch next {
		case ShiftPlanStatusReopened:
			return true
		}
		return false
	case ShiftPlanStatusResolved:
		return next == ShiftPlanStatusReopened || next == ShiftPlanStatusArchived
	case ShiftPlanStatusReopened:
		switch next {
		case ShiftPlanStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftPlan) MoveTo(next ShiftPlanStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift plan %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftPlan) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShiftPlan) AdjustedVolume() float64 {
	return math.Round(s.DiscountRate*float64(s.Priority)*100) / 100
}

func (s *ShiftPlan) Copy() *ShiftPlan {
	return &ShiftPlan{
		Code:         s.Code,
		Label:        s.Label,
		Pinned:       s.Pinned,
		Capacity:     s.Capacity,
		LeadTimeDays: s.LeadTimeDays,
		DiscountRate: s.DiscountRate,
		Reviewer:     s.Reviewer,
		SKU:          s.SKU,
		Priority:     s.Priority,
		Status:       s.Status,
	}
}

func (s *ShiftPlan) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShiftPlan starts a shift plan in status open.
func NewShiftPlan(code string, label string) *ShiftPlan {
	return &ShiftPlan{
		Code:         code,
		Label:        label,
		Pinned:       false,
		Capacity:     0,
		LeadTimeDays: 0,
		DiscountRate: 0.0,
		Reviewer:     "",
		SKU:          "",
		Priority:     0,
		Status:       ShiftPlanStatusOpen,
	}
}

// ShiftPlanRule is a rule a shift plan must pass. Check returns its problems, or none.
type ShiftPlanRule interface {
	Check(item *ShiftPlan) []string
}

type ShiftPlanCodeLengthRule struct {
	MaxLength int
}

var _ ShiftPlanRule = (*ShiftPlanCodeLengthRule)(nil)

func (s *ShiftPlanCodeLengthRule) Check(item *ShiftPlan) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftPlanRequiredReviewerRule struct {
	Message string
}

var _ ShiftPlanRule = (*ShiftPlanRequiredReviewerRule)(nil)

func (s *ShiftPlanRequiredReviewerRule) Check(item *ShiftPlan) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftPlanPriorityRangeRule struct {
	Min int
	Max int
}

var _ ShiftPlanRule = (*ShiftPlanPriorityRangeRule)(nil)

func (s *ShiftPlanPriorityRangeRule) Check(item *ShiftPlan) []string {
	value := item.Priority
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, s.Max))
	}
	return problems
}

// ShiftPlanValidator runs every rule of a shift plan.
type ShiftPlanValidator struct {
	Rules []ShiftPlanRule
}

func (s *ShiftPlanValidator) Validate(item *ShiftPlan) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShiftPlanValidator) RequireValid(item *ShiftPlan) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftPlanValidator) ValidateAll(items []*ShiftPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftPlanValidator() *ShiftPlanValidator {
	return &ShiftPlanValidator{
		Rules: []ShiftPlanRule{
			&ShiftPlanCodeLengthRule{MaxLength: 1000},
			&ShiftPlanRequiredReviewerRule{Message: "shift plan needs an entry"},
			&ShiftPlanPriorityRangeRule{Min: 64, Max: 80},
		},
	}
}

// ShiftPlanStore keeps shift plans by code.
type ShiftPlanStore interface {
	Find(code string) (*ShiftPlan, bool)
	Save(item *ShiftPlan)
	Remove(code string) bool
	List() []*ShiftPlan
}

// MemoryShiftPlanStore keeps records in memory, in the order they were first saved.
type MemoryShiftPlanStore struct {
	Items map[string]*ShiftPlan
	Order []string
}

var _ ShiftPlanStore = (*MemoryShiftPlanStore)(nil)

func (m *MemoryShiftPlanStore) Find(code string) (*ShiftPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftPlanStore) Save(item *ShiftPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftPlanStore) Remove(code string) bool {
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

func (m *MemoryShiftPlanStore) List() []*ShiftPlan {
	out := []*ShiftPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftPlanStore() ShiftPlanStore {
	return &MemoryShiftPlanStore{Items: map[string]*ShiftPlan{}, Order: []string{}}
}

// CachedShiftPlanStore serves reads from a short-lived cache in front of another store.
type CachedShiftPlanStore struct {
	Inner  ShiftPlanStore
	Cache  *cache.TTLCache[*ShiftPlan]
	Hits   int
	Misses int
}

var _ ShiftPlanStore = (*CachedShiftPlanStore)(nil)

func (c *CachedShiftPlanStore) Find(code string) (*ShiftPlan, bool) {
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

func (c *CachedShiftPlanStore) Save(item *ShiftPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftPlanStore) List() []*ShiftPlan {
	return c.Inner.List()
}

func NewCachedShiftPlanStore(inner ShiftPlanStore, ttl int, clockValue clock.Clock) ShiftPlanStore {
	return &CachedShiftPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftPlanQuery selects shift plans. Empty fields match all.
type ShiftPlanQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *ShiftPlanQuery) Matches(item *ShiftPlan) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftPlanQuery) Apply(items []*ShiftPlan) []*ShiftPlan {
	matched := collections.Filter(items, func(candidate *ShiftPlan) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftPlans(store ShiftPlanStore, query *ShiftPlanQuery) []*ShiftPlan {
	return query.Apply(store.List())
}

// ShiftPlanAdjuster is one step of the shift plan calculation.
type ShiftPlanAdjuster interface {
	Describe() string
	Adjust(item *ShiftPlan, value float64) float64
}

type PercentShiftPlanAdjuster struct {
	Percent float64
}

var _ ShiftPlanAdjuster = (*PercentShiftPlanAdjuster)(nil)

func (p *PercentShiftPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftPlanAdjuster) Adjust(item *ShiftPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ShiftPlanDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ ShiftPlanAdjuster = (*ShiftPlanDiscountRateOffsetAdjuster)(nil)

func (s *ShiftPlanDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", s.Weight)
}

func (s *ShiftPlanDiscountRateOffsetAdjuster) Adjust(item *ShiftPlan, value float64) float64 {
	return value + item.DiscountRate*s.Weight
}

type CapShiftPlanAdjuster struct {
	Cap float64
}

var _ ShiftPlanAdjuster = (*CapShiftPlanAdjuster)(nil)

func (c *CapShiftPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftPlanAdjuster) Adjust(item *ShiftPlan, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumShiftPlanAdjuster struct {
	Minimum float64
}

var _ ShiftPlanAdjuster = (*MinimumShiftPlanAdjuster)(nil)

func (m *MinimumShiftPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftPlanAdjuster) Adjust(item *ShiftPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredShiftPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftPlanAdjuster = (*TieredShiftPlanAdjuster)(nil)

func (tspa *TieredShiftPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredShiftPlanAdjuster) Adjust(item *ShiftPlan, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

// ShiftPlanEngine runs the shift plan steps in order and keeps a trace of each.
type ShiftPlanEngine struct {
	Steps   []ShiftPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftPlanEngine) Run(item *ShiftPlan) float64 {
	current := item.AdjustedVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftPlanEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftPlanEngine) EvaluateAll(items []*ShiftPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShiftPlanEngine() *ShiftPlanEngine {
	return &ShiftPlanEngine{
		Steps: []ShiftPlanAdjuster{
			&PercentShiftPlanAdjuster{Percent: 7.3},
			&ShiftPlanDiscountRateOffsetAdjuster{Weight: 0.04},
			&CapShiftPlanAdjuster{Cap: 28852.0},
			&MinimumShiftPlanAdjuster{Minimum: 6.7},
			&TieredShiftPlanAdjuster{
				Bounds: []float64{1689.0, 2001.0, 3363.0},
				Rates:  []float64{1.11, 0.89, 0.87},
			},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 72375.0,
	}
}

// ShiftPlanView how screens and exports show a shift plan.
type ShiftPlanView struct {
	Code         string
	LabelText    string
	Pinned       string
	CapacityText string
	LeadTimeDays string
	DiscountRate string
	Reviewer     string
	SKU          string
	Priority     string
	StatusLabel  string
}

func ToShiftPlanView(item *ShiftPlan) *ShiftPlanView {
	return &ShiftPlanView{
		Code:         item.Code,
		LabelText:    item.Label,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		CapacityText: strconv.Itoa(item.Capacity),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Reviewer:     text.Truncate(item.Reviewer, 120),
		SKU:          item.SKU,
		Priority:     strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShiftPlanViews(items []*ShiftPlan) []*ShiftPlanView {
	views := []*ShiftPlanView{}
	for _, item := range items {
		views = append(views, ToShiftPlanView(item))
	}
	return views
}

func SumShiftPlanView(view *ShiftPlanView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedLeadTimeDays) + parsedDiscountRate, nil
}

// ProbeShiftPlan runs the default retry policy against a probe that succeeds late.
func ProbeShiftPlan() int {
	policy := retry.DefaultPolicy("shift-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeShiftPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
