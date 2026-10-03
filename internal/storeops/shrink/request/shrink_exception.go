package request

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkExceptionStatus where a shrink exception is in its life cycle.
type ShrinkExceptionStatus string

const (
	ShrinkExceptionStatusPlanned    ShrinkExceptionStatus = "planned"
	ShrinkExceptionStatusScheduled  ShrinkExceptionStatus = "scheduled"
	ShrinkExceptionStatusInProgress ShrinkExceptionStatus = "in_progress"
	ShrinkExceptionStatusCompleted  ShrinkExceptionStatus = "completed"
	ShrinkExceptionStatusCancelled  ShrinkExceptionStatus = "cancelled"
)

// ShrinkException is a shrink exception as the shrink team keeps it.
type ShrinkException struct {
	Code       string
	Name       string
	Reviewer   string
	Active     bool
	BasketSize int
	Category   string
	Status     ShrinkExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkException) IsTerminal() bool {
	switch s.Status {
	case ShrinkExceptionStatusCancelled:
		return true
	}
	return false
}

func (s *ShrinkException) CanMoveTo(next ShrinkExceptionStatus) bool {
	switch s.Status {
	case ShrinkExceptionStatusPlanned:
		return next == ShrinkExceptionStatusInProgress
	case ShrinkExceptionStatusScheduled:
		return next == ShrinkExceptionStatusInProgress || next == ShrinkExceptionStatusCompleted
	case ShrinkExceptionStatusInProgress:
		return next == ShrinkExceptionStatusCompleted || next == ShrinkExceptionStatusCancelled
	case ShrinkExceptionStatusCompleted:
		return next == ShrinkExceptionStatusCancelled
	}
	return false
}

func (s *ShrinkException) MoveTo(next ShrinkExceptionStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink exception %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkException) Label() string {
	return fmt.Sprintf("%v %v", "shrink exception", s.Code)
}

func (s *ShrinkException) MeasuredValue() float64 {
	return float64(s.BasketSize)
}

func (s *ShrinkException) Copy() *ShrinkException {
	return &ShrinkException{
		Code:       s.Code,
		Name:       s.Name,
		Reviewer:   s.Reviewer,
		Active:     s.Active,
		BasketSize: s.BasketSize,
		Category:   s.Category,
		Status:     s.Status,
	}
}

func (s *ShrinkException) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewShrinkException starts a shrink exception in status planned.
func NewShrinkException(code string, name string) *ShrinkException {
	return &ShrinkException{
		Code:       code,
		Name:       name,
		Reviewer:   "",
		Active:     false,
		BasketSize: 0,
		Category:   "",
		Status:     ShrinkExceptionStatusPlanned,
	}
}

// ShrinkExceptionRule is a rule a shrink exception must pass. Check returns its problems, or none.
type ShrinkExceptionRule interface {
	Check(item *ShrinkException) []string
}

type ShrinkExceptionRequiredReviewerRule struct {
	Message string
}

var _ ShrinkExceptionRule = (*ShrinkExceptionRequiredReviewerRule)(nil)

func (s *ShrinkExceptionRequiredReviewerRule) Check(item *ShrinkException) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkExceptionAllowedReviewerRule struct {
	Allowed []string
}

var _ ShrinkExceptionRule = (*ShrinkExceptionAllowedReviewerRule)(nil)

func (s *ShrinkExceptionAllowedReviewerRule) Check(item *ShrinkException) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is above maximum", item.Reviewer)}
	}
	return []string{}
}

type ShrinkExceptionBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ShrinkExceptionRule = (*ShrinkExceptionBasketSizeRangeRule)(nil)

func (s *ShrinkExceptionBasketSizeRangeRule) Check(item *ShrinkException) []string {
	value := item.BasketSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShrinkExceptionCodePrefixRule struct {
	Prefix string
}

var _ ShrinkExceptionRule = (*ShrinkExceptionCodePrefixRule)(nil)

func (s *ShrinkExceptionCodePrefixRule) Check(item *ShrinkException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkExceptionReviewerLengthRule struct {
	MaxLength int
}

var _ ShrinkExceptionRule = (*ShrinkExceptionReviewerLengthRule)(nil)

func (s *ShrinkExceptionReviewerLengthRule) Check(item *ShrinkException) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkExceptionCategoryLengthRule struct {
	MaxLength int
}

var _ ShrinkExceptionRule = (*ShrinkExceptionCategoryLengthRule)(nil)

func (s *ShrinkExceptionCategoryLengthRule) Check(item *ShrinkException) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkExceptionValidator runs every rule of a shrink exception.
type ShrinkExceptionValidator struct {
	Rules []ShrinkExceptionRule
}

func (s *ShrinkExceptionValidator) Validate(item *ShrinkException) []string {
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

func (s *ShrinkExceptionValidator) RequireValid(item *ShrinkException) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkExceptionValidator) ValidateAll(items []*ShrinkException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkExceptionValidator() *ShrinkExceptionValidator {
	return &ShrinkExceptionValidator{
		Rules: []ShrinkExceptionRule{
			&ShrinkExceptionRequiredReviewerRule{Message: "shrink exception needs an entry"},
			&ShrinkExceptionAllowedReviewerRule{Allowed: []string{"tiered", "tiered", "default"}},
			&ShrinkExceptionBasketSizeRangeRule{Min: 3600, Max: 3600},
			&ShrinkExceptionCodePrefixRule{Prefix: "OPS"},
			&ShrinkExceptionReviewerLengthRule{MaxLength: 1000},
			&ShrinkExceptionCategoryLengthRule{MaxLength: 64},
		},
	}
}

// ShrinkExceptionStore keeps shrink exceptions by code.
type ShrinkExceptionStore interface {
	Find(code string) (*ShrinkException, bool)
	Save(item *ShrinkException)
	Remove(code string) bool
	List() []*ShrinkException
}

// MemoryShrinkExceptionStore keeps records in memory, in the order they were first saved.
type MemoryShrinkExceptionStore struct {
	Items map[string]*ShrinkException
	Order []string
}

var _ ShrinkExceptionStore = (*MemoryShrinkExceptionStore)(nil)

func (m *MemoryShrinkExceptionStore) Find(code string) (*ShrinkException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkExceptionStore) Save(item *ShrinkException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkExceptionStore) Remove(code string) bool {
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

func (m *MemoryShrinkExceptionStore) List() []*ShrinkException {
	out := []*ShrinkException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkExceptionStore() ShrinkExceptionStore {
	return &MemoryShrinkExceptionStore{Items: map[string]*ShrinkException{}, Order: []string{}}
}

// CachedShrinkExceptionStore serves reads from a short-lived cache in front of another store.
type CachedShrinkExceptionStore struct {
	Inner  ShrinkExceptionStore
	Cache  *cache.TTLCache[*ShrinkException]
	Hits   int
	Misses int
}

var _ ShrinkExceptionStore = (*CachedShrinkExceptionStore)(nil)

func (c *CachedShrinkExceptionStore) Find(code string) (*ShrinkException, bool) {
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

func (c *CachedShrinkExceptionStore) Save(item *ShrinkException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkExceptionStore) List() []*ShrinkException {
	return c.Inner.List()
}

func NewCachedShrinkExceptionStore(inner ShrinkExceptionStore, ttl int, clockValue clock.Clock) ShrinkExceptionStore {
	return &CachedShrinkExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkException](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkExceptionQuery selects shrink exceptions. Empty fields match all.
type ShrinkExceptionQuery struct {
	Category      string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *ShrinkExceptionQuery) Matches(item *ShrinkException) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.BasketSize < s.MinBasketSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkExceptionQuery) Apply(items []*ShrinkException) []*ShrinkException {
	matched := collections.Filter(items, func(candidate *ShrinkException) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkExceptions(store ShrinkExceptionStore, query *ShrinkExceptionQuery) []*ShrinkException {
	return query.Apply(store.List())
}

// ShrinkExceptionDesk moves shrink exceptions through their life cycle and keeps a journal of what it did.
type ShrinkExceptionDesk struct {
	Store     ShrinkExceptionStore
	Validator *ShrinkExceptionValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShrinkExceptionDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkExceptionDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink exception %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkExceptionStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *ShrinkExceptionDesk) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink exception %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkExceptionStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *ShrinkExceptionDesk) Audit(cutoff int) int {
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

func NewShrinkExceptionDesk(store ShrinkExceptionStore, clockValue clock.Clock) *ShrinkExceptionDesk {
	return &ShrinkExceptionDesk{
		Store:     store,
		Validator: DefaultShrinkExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ShrinkExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MergeShrinkExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ShrinkExceptionBudgetFit counts how many amounts fit in a budget of 46644.0, in order.
func ShrinkExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46644.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
