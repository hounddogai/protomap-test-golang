package preference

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

// ShrinkMilestoneStatus where a shrink milestone is in its life cycle.
type ShrinkMilestoneStatus string

const (
	ShrinkMilestoneStatusIdle     ShrinkMilestoneStatus = "idle"
	ShrinkMilestoneStatusWarming  ShrinkMilestoneStatus = "warming"
	ShrinkMilestoneStatusReady    ShrinkMilestoneStatus = "ready"
	ShrinkMilestoneStatusDraining ShrinkMilestoneStatus = "draining"
	ShrinkMilestoneStatusStopped  ShrinkMilestoneStatus = "stopped"
)

// ShrinkMilestone is the record of a shrink milestone and its current status.
type ShrinkMilestone struct {
	Code         string
	Label        string
	ContactEmail string
	LeadTimeDays int
	Name         string
	EndsAt       int
	Currency     string
	Status       ShrinkMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkMilestone) IsTerminal() bool {
	switch s.Status {
	case ShrinkMilestoneStatusStopped:
		return true
	}
	return false
}

func (s *ShrinkMilestone) CanMoveTo(next ShrinkMilestoneStatus) bool {
	switch s.Status {
	case ShrinkMilestoneStatusIdle:
		switch next {
		case ShrinkMilestoneStatusReady, ShrinkMilestoneStatusDraining:
			return true
		}
		return false
	case ShrinkMilestoneStatusWarming:
		switch next {
		case ShrinkMilestoneStatusReady, ShrinkMilestoneStatusStopped:
			return true
		}
		return false
	case ShrinkMilestoneStatusReady:
		return next == ShrinkMilestoneStatusStopped
	case ShrinkMilestoneStatusDraining:
		switch next {
		case ShrinkMilestoneStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkMilestone) MoveTo(next ShrinkMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShrinkMilestone) AdjustedLoad() float64 {
	return math.Round((float64(s.EndsAt)+float64(s.LeadTimeDays))*100) / 100
}

func (s *ShrinkMilestone) Copy() *ShrinkMilestone {
	return &ShrinkMilestone{
		Code:         s.Code,
		Label:        s.Label,
		ContactEmail: s.ContactEmail,
		LeadTimeDays: s.LeadTimeDays,
		Name:         s.Name,
		EndsAt:       s.EndsAt,
		Currency:     s.Currency,
		Status:       s.Status,
	}
}

func (s *ShrinkMilestone) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShrinkMilestone starts a shrink milestone in status idle.
func NewShrinkMilestone(code string, label string) *ShrinkMilestone {
	return &ShrinkMilestone{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		LeadTimeDays: 0,
		Name:         "",
		EndsAt:       0,
		Currency:     "",
		Status:       ShrinkMilestoneStatusIdle,
	}
}

// ShrinkMilestoneRule is a rule a shrink milestone must pass. Check returns its problems, or none.
type ShrinkMilestoneRule interface {
	Check(item *ShrinkMilestone) []string
}

type ShrinkMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ ShrinkMilestoneRule = (*ShrinkMilestoneLabelLengthRule)(nil)

func (s *ShrinkMilestoneLabelLengthRule) Check(item *ShrinkMilestone) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkMilestoneEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ShrinkMilestoneRule = (*ShrinkMilestoneEndsAtRangeRule)(nil)

func (s *ShrinkMilestoneEndsAtRangeRule) Check(item *ShrinkMilestone) []string {
	value := item.EndsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkMilestoneCodePrefixRule struct {
	Prefix string
}

var _ ShrinkMilestoneRule = (*ShrinkMilestoneCodePrefixRule)(nil)

func (s *ShrinkMilestoneCodePrefixRule) Check(item *ShrinkMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkMilestoneRequiredCodeRule struct {
	Message string
}

var _ ShrinkMilestoneRule = (*ShrinkMilestoneRequiredCodeRule)(nil)

func (s *ShrinkMilestoneRequiredCodeRule) Check(item *ShrinkMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkMilestoneAllowedContactEmailRule struct {
	Allowed []string
}

var _ ShrinkMilestoneRule = (*ShrinkMilestoneAllowedContactEmailRule)(nil)

func (s *ShrinkMilestoneAllowedContactEmailRule) Check(item *ShrinkMilestone) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is above maximum", item.ContactEmail)}
	}
	return []string{}
}

// ShrinkMilestoneValidator runs every rule of a shrink milestone.
type ShrinkMilestoneValidator struct {
	Rules []ShrinkMilestoneRule
}

func (s *ShrinkMilestoneValidator) Validate(item *ShrinkMilestone) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkMilestoneValidator) RequireValid(item *ShrinkMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkMilestoneValidator) ValidateAll(items []*ShrinkMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkMilestoneValidator() *ShrinkMilestoneValidator {
	return &ShrinkMilestoneValidator{
		Rules: []ShrinkMilestoneRule{
			&ShrinkMilestoneLabelLengthRule{MaxLength: 16},
			&ShrinkMilestoneEndsAtRangeRule{Min: 120, Max: 120},
			&ShrinkMilestoneCodePrefixRule{Prefix: "X"},
			&ShrinkMilestoneRequiredCodeRule{Message: "shrink milestone needs this field"},
			&ShrinkMilestoneAllowedContactEmailRule{Allowed: []string{"pending", "regional", "tiered"}},
		},
	}
}

// ShrinkMilestoneStore keeps shrink milestones by code.
type ShrinkMilestoneStore interface {
	Find(code string) (*ShrinkMilestone, bool)
	Save(item *ShrinkMilestone)
	Remove(code string) bool
	List() []*ShrinkMilestone
}

// MemoryShrinkMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryShrinkMilestoneStore struct {
	Items map[string]*ShrinkMilestone
	Order []string
}

var _ ShrinkMilestoneStore = (*MemoryShrinkMilestoneStore)(nil)

func (m *MemoryShrinkMilestoneStore) Find(code string) (*ShrinkMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkMilestoneStore) Save(item *ShrinkMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkMilestoneStore) Remove(code string) bool {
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

func (m *MemoryShrinkMilestoneStore) List() []*ShrinkMilestone {
	out := []*ShrinkMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkMilestoneStore() ShrinkMilestoneStore {
	return &MemoryShrinkMilestoneStore{Items: map[string]*ShrinkMilestone{}, Order: []string{}}
}

// CachedShrinkMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedShrinkMilestoneStore struct {
	Inner  ShrinkMilestoneStore
	Cache  *cache.TTLCache[*ShrinkMilestone]
	Hits   int
	Misses int
}

var _ ShrinkMilestoneStore = (*CachedShrinkMilestoneStore)(nil)

func (c *CachedShrinkMilestoneStore) Find(code string) (*ShrinkMilestone, bool) {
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

func (c *CachedShrinkMilestoneStore) Save(item *ShrinkMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkMilestoneStore) List() []*ShrinkMilestone {
	return c.Inner.List()
}

func NewCachedShrinkMilestoneStore(inner ShrinkMilestoneStore, ttl int, clockValue clock.Clock) ShrinkMilestoneStore {
	return &CachedShrinkMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkMilestoneQuery selects shrink milestones. Empty fields match all.
type ShrinkMilestoneQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ShrinkMilestoneQuery) Matches(item *ShrinkMilestone) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkMilestoneQuery) Apply(items []*ShrinkMilestone) []*ShrinkMilestone {
	matched := collections.Filter(items, func(candidate *ShrinkMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkMilestones(store ShrinkMilestoneStore, query *ShrinkMilestoneQuery) []*ShrinkMilestone {
	return query.Apply(store.List())
}

// ShrinkMilestoneService moves shrink milestones through their life cycle and keeps a journal of what it did.
type ShrinkMilestoneService struct {
	Store     ShrinkMilestoneStore
	Validator *ShrinkMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShrinkMilestoneService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkMilestoneService) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink milestone %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkMilestoneStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShrinkMilestoneService) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink milestone %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkMilestoneStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShrinkMilestoneService) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewShrinkMilestoneService(store ShrinkMilestoneStore, clockValue clock.Clock) *ShrinkMilestoneService {
	return &ShrinkMilestoneService{
		Store:     store,
		Validator: DefaultShrinkMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ShrinkMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeShrinkMilestoneCode puts a shrink milestone code in its canonical SM- form.
func NormalizeShrinkMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SM-") {
		return clean
	}
	return fmt.Sprintf("SM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ShrinkMilestoneBudgetFit counts how many amounts fit in a budget of 48173.0, in order.
func ShrinkMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48173.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeShrinkMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
