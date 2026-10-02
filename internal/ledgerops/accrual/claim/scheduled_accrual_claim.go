// Package claim holds the scheduled accrual claim records of ledgerops's accrual work, and the rules, stores,
// and calculations around them.
package claim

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

// ScheduledAccrualClaimStatus where a scheduled accrual claim is in its life cycle.
type ScheduledAccrualClaimStatus string

const (
	ScheduledAccrualClaimStatusNew     ScheduledAccrualClaimStatus = "new"
	ScheduledAccrualClaimStatusQueued  ScheduledAccrualClaimStatus = "queued"
	ScheduledAccrualClaimStatusRunning ScheduledAccrualClaimStatus = "running"
	ScheduledAccrualClaimStatusDone    ScheduledAccrualClaimStatus = "done"
	ScheduledAccrualClaimStatusFailed  ScheduledAccrualClaimStatus = "failed"
)

// ScheduledAccrualClaim is a scheduled accrual claim. Its code is unique within a tenant.
type ScheduledAccrualClaim struct {
	Code       string
	Title      string
	Budget     float64
	Source     string
	Amount     float64
	StoreID    string
	FloorValue float64
	Channel    string
	Status     ScheduledAccrualClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledAccrualClaim) IsTerminal() bool {
	switch s.Status {
	case ScheduledAccrualClaimStatusFailed:
		return true
	}
	return false
}

func (s *ScheduledAccrualClaim) CanMoveTo(next ScheduledAccrualClaimStatus) bool {
	switch s.Status {
	case ScheduledAccrualClaimStatusNew:
		switch next {
		case ScheduledAccrualClaimStatusDone, ScheduledAccrualClaimStatusFailed:
			return true
		}
		return false
	case ScheduledAccrualClaimStatusQueued:
		switch next {
		case ScheduledAccrualClaimStatusDone:
			return true
		}
		return false
	case ScheduledAccrualClaimStatusRunning:
		switch next {
		case ScheduledAccrualClaimStatusFailed:
			return true
		}
		return false
	case ScheduledAccrualClaimStatusDone:
		return next == ScheduledAccrualClaimStatusFailed
	}
	return false
}

func (s *ScheduledAccrualClaim) MoveTo(next ScheduledAccrualClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled accrual claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledAccrualClaim) Label() string {
	return fmt.Sprintf("%v %v", "scheduled accrual claim", s.Code)
}

func (s *ScheduledAccrualClaim) WeightedValue() float64 {
	return math.Round((s.Budget-s.FloorValue)*100) / 100
}

func (s *ScheduledAccrualClaim) Copy() *ScheduledAccrualClaim {
	return &ScheduledAccrualClaim{
		Code:       s.Code,
		Title:      s.Title,
		Budget:     s.Budget,
		Source:     s.Source,
		Amount:     s.Amount,
		StoreID:    s.StoreID,
		FloorValue: s.FloorValue,
		Channel:    s.Channel,
		Status:     s.Status,
	}
}

func (s *ScheduledAccrualClaim) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledAccrualClaim starts a scheduled accrual claim in status new.
func NewScheduledAccrualClaim(code string, title string) *ScheduledAccrualClaim {
	return &ScheduledAccrualClaim{
		Code:       code,
		Title:      title,
		Budget:     0.0,
		Source:     "",
		Amount:     0.0,
		StoreID:    "",
		FloorValue: 0.0,
		Channel:    "",
		Status:     ScheduledAccrualClaimStatusNew,
	}
}

// ScheduledAccrualClaimRule is a rule a scheduled accrual claim must pass. Check returns its problems, or
// none.
type ScheduledAccrualClaimRule interface {
	Check(item *ScheduledAccrualClaim) []string
}

type ScheduledAccrualClaimBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledAccrualClaimRule = (*ScheduledAccrualClaimBudgetRangeRule)(nil)

func (s *ScheduledAccrualClaimBudgetRangeRule) Check(item *ScheduledAccrualClaim) []string {
	value := item.Budget
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledAccrualClaimSourceLengthRule struct {
	MaxLength int
}

var _ ScheduledAccrualClaimRule = (*ScheduledAccrualClaimSourceLengthRule)(nil)

func (s *ScheduledAccrualClaimSourceLengthRule) Check(item *ScheduledAccrualClaim) []string {
	size := len(item.Source)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledAccrualClaimFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledAccrualClaimRule = (*ScheduledAccrualClaimFloorValueRangeRule)(nil)

func (s *ScheduledAccrualClaimFloorValueRangeRule) Check(item *ScheduledAccrualClaim) []string {
	value := item.FloorValue
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ScheduledAccrualClaimValidator runs every rule of a scheduled accrual claim.
type ScheduledAccrualClaimValidator struct {
	Rules []ScheduledAccrualClaimRule
}

func (s *ScheduledAccrualClaimValidator) Validate(item *ScheduledAccrualClaim) []string {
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

func (s *ScheduledAccrualClaimValidator) RequireValid(item *ScheduledAccrualClaim) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledAccrualClaimValidator) ValidateAll(items []*ScheduledAccrualClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledAccrualClaimValidator() *ScheduledAccrualClaimValidator {
	return &ScheduledAccrualClaimValidator{
		Rules: []ScheduledAccrualClaimRule{
			&ScheduledAccrualClaimBudgetRangeRule{Min: 6.8, Max: 394.9},
			&ScheduledAccrualClaimSourceLengthRule{MaxLength: 3600},
			&ScheduledAccrualClaimFloorValueRangeRule{Min: 1.3, Max: 202.8},
		},
	}
}

// ScheduledAccrualClaimStore keeps scheduled accrual claims by code.
type ScheduledAccrualClaimStore interface {
	Find(code string) (*ScheduledAccrualClaim, bool)
	Save(item *ScheduledAccrualClaim)
	Remove(code string) bool
	List() []*ScheduledAccrualClaim
}

// MemoryScheduledAccrualClaimStore keeps records in memory, in the order they were first saved.
type MemoryScheduledAccrualClaimStore struct {
	Items map[string]*ScheduledAccrualClaim
	Order []string
}

var _ ScheduledAccrualClaimStore = (*MemoryScheduledAccrualClaimStore)(nil)

func (m *MemoryScheduledAccrualClaimStore) Find(code string) (*ScheduledAccrualClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledAccrualClaimStore) Save(item *ScheduledAccrualClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledAccrualClaimStore) Remove(code string) bool {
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

func (m *MemoryScheduledAccrualClaimStore) List() []*ScheduledAccrualClaim {
	out := []*ScheduledAccrualClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledAccrualClaimStore() ScheduledAccrualClaimStore {
	return &MemoryScheduledAccrualClaimStore{Items: map[string]*ScheduledAccrualClaim{}, Order: []string{}}
}

// CachedScheduledAccrualClaimStore serves reads from a short-lived cache in front of another store.
type CachedScheduledAccrualClaimStore struct {
	Inner  ScheduledAccrualClaimStore
	Cache  *cache.TTLCache[*ScheduledAccrualClaim]
	Hits   int
	Misses int
}

var _ ScheduledAccrualClaimStore = (*CachedScheduledAccrualClaimStore)(nil)

func (c *CachedScheduledAccrualClaimStore) Find(code string) (*ScheduledAccrualClaim, bool) {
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

func (c *CachedScheduledAccrualClaimStore) Save(item *ScheduledAccrualClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledAccrualClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledAccrualClaimStore) List() []*ScheduledAccrualClaim {
	return c.Inner.List()
}

func NewCachedScheduledAccrualClaimStore(inner ScheduledAccrualClaimStore, ttl int, clockValue clock.Clock) ScheduledAccrualClaimStore {
	return &CachedScheduledAccrualClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledAccrualClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledAccrualClaimQuery selects scheduled accrual claims. Empty fields match all.
type ScheduledAccrualClaimQuery struct {
	Source    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledAccrualClaimQuery) Matches(item *ScheduledAccrualClaim) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledAccrualClaimQuery) Apply(items []*ScheduledAccrualClaim) []*ScheduledAccrualClaim {
	matched := collections.Filter(items, func(candidate *ScheduledAccrualClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledAccrualClaims(store ScheduledAccrualClaimStore, query *ScheduledAccrualClaimQuery) []*ScheduledAccrualClaim {
	return query.Apply(store.List())
}

// ScheduledAccrualClaimFactor is one step of the scheduled accrual claim calculation.
type ScheduledAccrualClaimFactor interface {
	Describe() string
	Adjust(item *ScheduledAccrualClaim, value float64) float64
}

type CapScheduledAccrualClaimAdjuster struct {
	Cap float64
}

var _ ScheduledAccrualClaimFactor = (*CapScheduledAccrualClaimAdjuster)(nil)

func (c *CapScheduledAccrualClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledAccrualClaimAdjuster) Adjust(item *ScheduledAccrualClaim, value float64) float64 {
	return min(value, c.Cap)
}

type ScheduledAccrualClaimFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledAccrualClaimFactor = (*ScheduledAccrualClaimFloorValueOffsetAdjuster)(nil)

func (s *ScheduledAccrualClaimFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", s.Weight)
}

func (s *ScheduledAccrualClaimFloorValueOffsetAdjuster) Adjust(item *ScheduledAccrualClaim, value float64) float64 {
	return value + item.FloorValue*s.Weight
}

type TieredScheduledAccrualClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledAccrualClaimFactor = (*TieredScheduledAccrualClaimAdjuster)(nil)

func (tsaca *TieredScheduledAccrualClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaca.Bounds))
}

func (tsaca *TieredScheduledAccrualClaimAdjuster) Adjust(item *ScheduledAccrualClaim, value float64) float64 {
	for index := range len(tsaca.Bounds) {
		if value <= tsaca.Bounds[index] && index < len(tsaca.Rates) {
			return value * tsaca.Rates[index]
		}
	}
	return value
}

// ScheduledAccrualClaimEngine runs the scheduled accrual claim steps in order and keeps a trace of each.
type ScheduledAccrualClaimEngine struct {
	Steps   []ScheduledAccrualClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledAccrualClaimEngine) Evaluate(item *ScheduledAccrualClaim) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScheduledAccrualClaimEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledAccrualClaimEngine) EvaluateAll(items []*ScheduledAccrualClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScheduledAccrualClaimEngine() *ScheduledAccrualClaimEngine {
	return &ScheduledAccrualClaimEngine{
		Steps: []ScheduledAccrualClaimFactor{
			&CapScheduledAccrualClaimAdjuster{Cap: 37014.0},
			&ScheduledAccrualClaimFloorValueOffsetAdjuster{Weight: 1.8},
			&TieredScheduledAccrualClaimAdjuster{
				Bounds: []float64{1086.0, 1990.0, 5647.0, 7074.0},
				Rates:  []float64{0.84, 0.98, 1.06, 0.95},
			},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 8662.4,
	}
}

// ScheduledAccrualClaimWorkflow moves scheduled accrual claims through their life cycle and keeps a journal
// of what it did.
type ScheduledAccrualClaimWorkflow struct {
	Store     ScheduledAccrualClaimStore
	Validator *ScheduledAccrualClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledAccrualClaimEngine
}

func (s *ScheduledAccrualClaimWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledAccrualClaimWorkflow) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled accrual claim %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledAccrualClaimStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ScheduledAccrualClaimWorkflow) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled accrual claim %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledAccrualClaimStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ScheduledAccrualClaimWorkflow) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled accrual claim %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledAccrualClaimWorkflow) Audit(cutoff int) int {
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

func NewScheduledAccrualClaimWorkflow(store ScheduledAccrualClaimStore, clockValue clock.Clock) *ScheduledAccrualClaimWorkflow {
	return &ScheduledAccrualClaimWorkflow{
		Store:     store,
		Validator: DefaultScheduledAccrualClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledAccrualClaimEngine(),
	}
}

func ScheduledAccrualClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeScheduledAccrualClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
