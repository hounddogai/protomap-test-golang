package listingschedule

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledListingBudgetStatus where a scheduled listing budget is in its life cycle.
type ScheduledListingBudgetStatus string

const (
	ScheduledListingBudgetStatusOpen     ScheduledListingBudgetStatus = "open"
	ScheduledListingBudgetStatusInReview ScheduledListingBudgetStatus = "in_review"
	ScheduledListingBudgetStatusResolved ScheduledListingBudgetStatus = "resolved"
	ScheduledListingBudgetStatusReopened ScheduledListingBudgetStatus = "reopened"
	ScheduledListingBudgetStatusArchived ScheduledListingBudgetStatus = "archived"
)

// ScheduledListingBudget is a scheduled listing budget. Its code is unique within a tenant.
type ScheduledListingBudget struct {
	Code     string
	Label    string
	Amount   float64
	Visible  bool
	StartsAt int
	Status   ScheduledListingBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledListingBudget) IsTerminal() bool {
	switch s.Status {
	case ScheduledListingBudgetStatusArchived:
		return true
	}
	return false
}

func (s *ScheduledListingBudget) CanMoveTo(next ScheduledListingBudgetStatus) bool {
	switch s.Status {
	case ScheduledListingBudgetStatusOpen:
		return next == ScheduledListingBudgetStatusInReview || next == ScheduledListingBudgetStatusArchived
	case ScheduledListingBudgetStatusInReview:
		switch next {
		case ScheduledListingBudgetStatusReopened, ScheduledListingBudgetStatusArchived:
			return true
		}
		return false
	case ScheduledListingBudgetStatusResolved:
		return next == ScheduledListingBudgetStatusReopened
	case ScheduledListingBudgetStatusReopened:
		switch next {
		case ScheduledListingBudgetStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledListingBudget) MoveTo(next ScheduledListingBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled listing budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledListingBudget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ScheduledListingBudget) ProjectedLoad() float64 {
	return math.Round((s.Amount-float64(s.StartsAt))*100) / 100
}

func (s *ScheduledListingBudget) Copy() *ScheduledListingBudget {
	return &ScheduledListingBudget{
		Code:     s.Code,
		Label:    s.Label,
		Amount:   s.Amount,
		Visible:  s.Visible,
		StartsAt: s.StartsAt,
		Status:   s.Status,
	}
}

func (s *ScheduledListingBudget) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledListingBudget starts a scheduled listing budget in status open.
func NewScheduledListingBudget(code string, label string) *ScheduledListingBudget {
	return &ScheduledListingBudget{
		Code:     code,
		Label:    label,
		Amount:   0.0,
		Visible:  false,
		StartsAt: 0,
		Status:   ScheduledListingBudgetStatusOpen,
	}
}

// ScheduledListingBudgetRule is a rule a scheduled listing budget must pass. Check returns its problems, or
// none.
type ScheduledListingBudgetRule interface {
	Check(item *ScheduledListingBudget) []string
}

type ScheduledListingBudgetCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledListingBudgetRule = (*ScheduledListingBudgetCodeLengthRule)(nil)

func (s *ScheduledListingBudgetCodeLengthRule) Check(item *ScheduledListingBudget) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledListingBudgetCodePrefixRule struct {
	Prefix string
}

var _ ScheduledListingBudgetRule = (*ScheduledListingBudgetCodePrefixRule)(nil)

func (s *ScheduledListingBudgetCodePrefixRule) Check(item *ScheduledListingBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledListingBudgetVisibleGuardRule struct {
	Limit float64
}

var _ ScheduledListingBudgetRule = (*ScheduledListingBudgetVisibleGuardRule)(nil)

func (s *ScheduledListingBudgetVisibleGuardRule) Check(item *ScheduledListingBudget) []string {
	if item.Visible && item.Amount > s.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while visible", item.Amount, s.Limit)}
	}
	return []string{}
}

type ScheduledListingBudgetRequiredLabelRule struct {
	Message string
}

var _ ScheduledListingBudgetRule = (*ScheduledListingBudgetRequiredLabelRule)(nil)

func (s *ScheduledListingBudgetRequiredLabelRule) Check(item *ScheduledListingBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledListingBudgetLabelLengthRule struct {
	MaxLength int
}

var _ ScheduledListingBudgetRule = (*ScheduledListingBudgetLabelLengthRule)(nil)

func (s *ScheduledListingBudgetLabelLengthRule) Check(item *ScheduledListingBudget) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledListingBudgetValidator runs every rule of a scheduled listing budget.
type ScheduledListingBudgetValidator struct {
	Rules []ScheduledListingBudgetRule
}

func (s *ScheduledListingBudgetValidator) Validate(item *ScheduledListingBudget) []string {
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

func (s *ScheduledListingBudgetValidator) RequireValid(item *ScheduledListingBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledListingBudgetValidator) ValidateAll(items []*ScheduledListingBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledListingBudgetValidator() *ScheduledListingBudgetValidator {
	return &ScheduledListingBudgetValidator{
		Rules: []ScheduledListingBudgetRule{
			&ScheduledListingBudgetCodeLengthRule{MaxLength: 86400},
			&ScheduledListingBudgetCodePrefixRule{Prefix: "X"},
			&ScheduledListingBudgetVisibleGuardRule{Limit: 4.6},
			&ScheduledListingBudgetRequiredLabelRule{Message: "scheduled listing budget needs an entry"},
			&ScheduledListingBudgetLabelLengthRule{MaxLength: 86400},
		},
	}
}

// ScheduledListingBudgetStore keeps scheduled listing budgets by code.
type ScheduledListingBudgetStore interface {
	Find(code string) (*ScheduledListingBudget, bool)
	Save(item *ScheduledListingBudget)
	Remove(code string) bool
	List() []*ScheduledListingBudget
}

// MemoryScheduledListingBudgetStore keeps records in memory, in the order they were first saved.
type MemoryScheduledListingBudgetStore struct {
	Items map[string]*ScheduledListingBudget
	Order []string
}

var _ ScheduledListingBudgetStore = (*MemoryScheduledListingBudgetStore)(nil)

func (m *MemoryScheduledListingBudgetStore) Find(code string) (*ScheduledListingBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledListingBudgetStore) Save(item *ScheduledListingBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledListingBudgetStore) Remove(code string) bool {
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

func (m *MemoryScheduledListingBudgetStore) List() []*ScheduledListingBudget {
	out := []*ScheduledListingBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledListingBudgetStore() ScheduledListingBudgetStore {
	return &MemoryScheduledListingBudgetStore{Items: map[string]*ScheduledListingBudget{}, Order: []string{}}
}

// CachedScheduledListingBudgetStore serves reads from a short-lived cache in front of another store.
type CachedScheduledListingBudgetStore struct {
	Inner  ScheduledListingBudgetStore
	Cache  *cache.TTLCache[*ScheduledListingBudget]
	Hits   int
	Misses int
}

var _ ScheduledListingBudgetStore = (*CachedScheduledListingBudgetStore)(nil)

func (c *CachedScheduledListingBudgetStore) Find(code string) (*ScheduledListingBudget, bool) {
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

func (c *CachedScheduledListingBudgetStore) Save(item *ScheduledListingBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledListingBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledListingBudgetStore) List() []*ScheduledListingBudget {
	return c.Inner.List()
}

func NewCachedScheduledListingBudgetStore(inner ScheduledListingBudgetStore, ttl int, clockValue clock.Clock) ScheduledListingBudgetStore {
	return &CachedScheduledListingBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledListingBudget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledListingBudgetQuery selects scheduled listing budgets. Empty fields match all.
type ScheduledListingBudgetQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledListingBudgetQuery) Matches(item *ScheduledListingBudget) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledListingBudgetQuery) Apply(items []*ScheduledListingBudget) []*ScheduledListingBudget {
	matched := collections.Filter(items, func(candidate *ScheduledListingBudget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledListingBudgets(store ScheduledListingBudgetStore, query *ScheduledListingBudgetQuery) []*ScheduledListingBudget {
	return query.Apply(store.List())
}

// ScheduledListingBudgetCoordinator moves scheduled listing budgets through their life cycle and keeps a
// journal of what it did.
type ScheduledListingBudgetCoordinator struct {
	Store     ScheduledListingBudgetStore
	Validator *ScheduledListingBudgetValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledListingBudgetCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledListingBudgetCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled listing budget %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledListingBudgetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *ScheduledListingBudgetCoordinator) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled listing budget %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledListingBudgetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *ScheduledListingBudgetCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewScheduledListingBudgetCoordinator(store ScheduledListingBudgetStore, clockValue clock.Clock) *ScheduledListingBudgetCoordinator {
	return &ScheduledListingBudgetCoordinator{
		Store:     store,
		Validator: DefaultScheduledListingBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyScheduledListingBudget names the band a scheduled listing budget score falls in.
func ClassifyScheduledListingBudget(score float64) string {
	if score < 7.9 {
		return "medium"
	}
	if score < 22.8 {
		return "elevated"
	}
	if score < 74.7 {
		return "low"
	}
	if score < 85.5 {
		return "watch"
	}
	return "critical"
}

// ScheduledListingBudgetBudgetFit counts how many amounts fit in a budget of 97341.0, in order.
func ScheduledListingBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97341.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
