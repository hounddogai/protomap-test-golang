// Package handoverschedule holds the scheduled handover schedule records of storeops's handover work, and the
// rules, stores, and calculations around them.
package handoverschedule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledHandoverScheduleStatus where a scheduled handover schedule is in its life cycle.
type ScheduledHandoverScheduleStatus string

const (
	ScheduledHandoverScheduleStatusProposed  ScheduledHandoverScheduleStatus = "proposed"
	ScheduledHandoverScheduleStatusApproved  ScheduledHandoverScheduleStatus = "approved"
	ScheduledHandoverScheduleStatusRejected  ScheduledHandoverScheduleStatus = "rejected"
	ScheduledHandoverScheduleStatusWithdrawn ScheduledHandoverScheduleStatus = "withdrawn"
)

// ScheduledHandoverSchedule is a scheduled handover schedule as the handover team keeps it.
type ScheduledHandoverSchedule struct {
	Code     string
	Label    string
	Title    string
	Ceiling  float64
	Cost     float64
	PackSize int
	Status   ScheduledHandoverScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledHandoverSchedule) IsTerminal() bool {
	switch s.Status {
	case ScheduledHandoverScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScheduledHandoverSchedule) CanMoveTo(next ScheduledHandoverScheduleStatus) bool {
	switch s.Status {
	case ScheduledHandoverScheduleStatusProposed:
		return next == ScheduledHandoverScheduleStatusApproved || next == ScheduledHandoverScheduleStatusRejected
	case ScheduledHandoverScheduleStatusApproved:
		return next == ScheduledHandoverScheduleStatusWithdrawn
	case ScheduledHandoverScheduleStatusRejected:
		switch next {
		case ScheduledHandoverScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledHandoverSchedule) MoveTo(next ScheduledHandoverScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled handover schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledHandoverSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ScheduledHandoverSchedule) EffectiveVolume() float64 {
	return math.Round((s.Ceiling+float64(s.PackSize))*100) / 100
}

func (s *ScheduledHandoverSchedule) Copy() *ScheduledHandoverSchedule {
	return &ScheduledHandoverSchedule{
		Code:     s.Code,
		Label:    s.Label,
		Title:    s.Title,
		Ceiling:  s.Ceiling,
		Cost:     s.Cost,
		PackSize: s.PackSize,
		Status:   s.Status,
	}
}

func (s *ScheduledHandoverSchedule) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledHandoverSchedule starts a scheduled handover schedule in status proposed.
func NewScheduledHandoverSchedule(code string, label string) *ScheduledHandoverSchedule {
	return &ScheduledHandoverSchedule{
		Code:     code,
		Label:    label,
		Title:    "",
		Ceiling:  0.0,
		Cost:     0.0,
		PackSize: 0,
		Status:   ScheduledHandoverScheduleStatusProposed,
	}
}

// ScheduledHandoverScheduleRule is a rule a scheduled handover schedule must pass. Check returns its
// problems, or none.
type ScheduledHandoverScheduleRule interface {
	Check(item *ScheduledHandoverSchedule) []string
}

type ScheduledHandoverScheduleLabelLengthRule struct {
	MaxLength int
}

var _ ScheduledHandoverScheduleRule = (*ScheduledHandoverScheduleLabelLengthRule)(nil)

func (s *ScheduledHandoverScheduleLabelLengthRule) Check(item *ScheduledHandoverSchedule) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledHandoverScheduleRequiredLabelRule struct {
	Message string
}

var _ ScheduledHandoverScheduleRule = (*ScheduledHandoverScheduleRequiredLabelRule)(nil)

func (s *ScheduledHandoverScheduleRequiredLabelRule) Check(item *ScheduledHandoverSchedule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledHandoverScheduleCodePrefixRule struct {
	Prefix string
}

var _ ScheduledHandoverScheduleRule = (*ScheduledHandoverScheduleCodePrefixRule)(nil)

func (s *ScheduledHandoverScheduleCodePrefixRule) Check(item *ScheduledHandoverSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledHandoverSchedulePackSizeRangeRule struct {
	Min int
	Max int
}

var _ ScheduledHandoverScheduleRule = (*ScheduledHandoverSchedulePackSizeRangeRule)(nil)

func (s *ScheduledHandoverSchedulePackSizeRangeRule) Check(item *ScheduledHandoverSchedule) []string {
	value := item.PackSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledHandoverScheduleCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledHandoverScheduleRule = (*ScheduledHandoverScheduleCodeLengthRule)(nil)

func (s *ScheduledHandoverScheduleCodeLengthRule) Check(item *ScheduledHandoverSchedule) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledHandoverScheduleCostRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledHandoverScheduleRule = (*ScheduledHandoverScheduleCostRangeRule)(nil)

func (s *ScheduledHandoverScheduleCostRangeRule) Check(item *ScheduledHandoverSchedule) []string {
	value := item.Cost
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, s.Max))
	}
	return problems
}

// ScheduledHandoverScheduleValidator runs every rule of a scheduled handover schedule.
type ScheduledHandoverScheduleValidator struct {
	Rules []ScheduledHandoverScheduleRule
}

func (s *ScheduledHandoverScheduleValidator) Validate(item *ScheduledHandoverSchedule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledHandoverScheduleValidator) RequireValid(item *ScheduledHandoverSchedule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledHandoverScheduleValidator) ValidateAll(items []*ScheduledHandoverSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledHandoverScheduleValidator() *ScheduledHandoverScheduleValidator {
	return &ScheduledHandoverScheduleValidator{
		Rules: []ScheduledHandoverScheduleRule{
			&ScheduledHandoverScheduleLabelLengthRule{MaxLength: 32},
			&ScheduledHandoverScheduleRequiredLabelRule{Message: "scheduled handover schedule needs this field"},
			&ScheduledHandoverScheduleCodePrefixRule{Prefix: "ACM"},
			&ScheduledHandoverSchedulePackSizeRangeRule{Min: 64, Max: 120},
			&ScheduledHandoverScheduleCodeLengthRule{MaxLength: 32},
			&ScheduledHandoverScheduleCostRangeRule{Min: 7.4, Max: 844.3},
		},
	}
}

// ScheduledHandoverScheduleStore keeps scheduled handover schedules by code.
type ScheduledHandoverScheduleStore interface {
	Find(code string) (*ScheduledHandoverSchedule, bool)
	Save(item *ScheduledHandoverSchedule)
	Remove(code string) bool
	List() []*ScheduledHandoverSchedule
}

// MemoryScheduledHandoverScheduleStore keeps records in memory, in the order they were first saved.
type MemoryScheduledHandoverScheduleStore struct {
	Items map[string]*ScheduledHandoverSchedule
	Order []string
}

var _ ScheduledHandoverScheduleStore = (*MemoryScheduledHandoverScheduleStore)(nil)

func (m *MemoryScheduledHandoverScheduleStore) Find(code string) (*ScheduledHandoverSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledHandoverScheduleStore) Save(item *ScheduledHandoverSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledHandoverScheduleStore) Remove(code string) bool {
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

func (m *MemoryScheduledHandoverScheduleStore) List() []*ScheduledHandoverSchedule {
	out := []*ScheduledHandoverSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledHandoverScheduleStore() ScheduledHandoverScheduleStore {
	return &MemoryScheduledHandoverScheduleStore{
		Items: map[string]*ScheduledHandoverSchedule{},
		Order: []string{},
	}
}

// CachedScheduledHandoverScheduleStore serves reads from a short-lived cache in front of another store.
type CachedScheduledHandoverScheduleStore struct {
	Inner  ScheduledHandoverScheduleStore
	Cache  *cache.TTLCache[*ScheduledHandoverSchedule]
	Hits   int
	Misses int
}

var _ ScheduledHandoverScheduleStore = (*CachedScheduledHandoverScheduleStore)(nil)

func (c *CachedScheduledHandoverScheduleStore) Find(code string) (*ScheduledHandoverSchedule, bool) {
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

func (c *CachedScheduledHandoverScheduleStore) Save(item *ScheduledHandoverSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledHandoverScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledHandoverScheduleStore) List() []*ScheduledHandoverSchedule {
	return c.Inner.List()
}

func NewCachedScheduledHandoverScheduleStore(inner ScheduledHandoverScheduleStore, ttl int, clockValue clock.Clock) ScheduledHandoverScheduleStore {
	return &CachedScheduledHandoverScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledHandoverSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledHandoverScheduleQuery selects scheduled handover schedules. Empty fields match all.
type ScheduledHandoverScheduleQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *ScheduledHandoverScheduleQuery) Matches(item *ScheduledHandoverSchedule) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledHandoverScheduleQuery) Apply(items []*ScheduledHandoverSchedule) []*ScheduledHandoverSchedule {
	matched := collections.Filter(items, func(candidate *ScheduledHandoverSchedule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledHandoverSchedules(store ScheduledHandoverScheduleStore, query *ScheduledHandoverScheduleQuery) []*ScheduledHandoverSchedule {
	return query.Apply(store.List())
}

// ScheduledHandoverScheduleCoordinator moves scheduled handover schedules through their life cycle and keeps
// a journal of what it did.
type ScheduledHandoverScheduleCoordinator struct {
	Store     ScheduledHandoverScheduleStore
	Validator *ScheduledHandoverScheduleValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledHandoverScheduleCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledHandoverScheduleCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled handover schedule %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledHandoverScheduleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *ScheduledHandoverScheduleCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled handover schedule %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledHandoverScheduleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *ScheduledHandoverScheduleCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScheduledHandoverScheduleCoordinator(store ScheduledHandoverScheduleStore, clockValue clock.Clock) *ScheduledHandoverScheduleCoordinator {
	return &ScheduledHandoverScheduleCoordinator{
		Store:     store,
		Validator: DefaultScheduledHandoverScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyScheduledHandoverSchedule names the band a scheduled handover schedule score falls in.
func ClassifyScheduledHandoverSchedule(score float64) string {
	if score < 2.0 {
		return "minimal"
	}
	if score < 23.6 {
		return "medium"
	}
	if score < 60.2 {
		return "watch"
	}
	if score < 85.4 {
		return "low"
	}
	return "elevated"
}

// ProbeScheduledHandoverSchedule runs the default retry policy against a probe that succeeds late.
func ProbeScheduledHandoverSchedule() int {
	policy := retry.DefaultPolicy("scheduled-handover-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ScheduledHandoverScheduleBudgetFit counts how many amounts fit in a budget of 15379.0, in order.
func ScheduledHandoverScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15379.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScheduledHandoverScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.28
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
