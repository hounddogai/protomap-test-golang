package stockallocation

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockSlotStatus where a safety stock slot is in its life cycle.
type SafetyStockSlotStatus string

const (
	SafetyStockSlotStatusProposed  SafetyStockSlotStatus = "proposed"
	SafetyStockSlotStatusApproved  SafetyStockSlotStatus = "approved"
	SafetyStockSlotStatusRejected  SafetyStockSlotStatus = "rejected"
	SafetyStockSlotStatusWithdrawn SafetyStockSlotStatus = "withdrawn"
)

// SafetyStockSlot is the record of a safety stock slot and its current status.
type SafetyStockSlot struct {
	Code       string
	Label      string
	ShelfCode  string
	Locale     string
	Source     string
	Notes      string
	BasketSize int
	Status     SafetyStockSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockSlot) IsTerminal() bool {
	switch s.Status {
	case SafetyStockSlotStatusWithdrawn:
		return true
	}
	return false
}

func (s *SafetyStockSlot) CanMoveTo(next SafetyStockSlotStatus) bool {
	switch s.Status {
	case SafetyStockSlotStatusProposed:
		switch next {
		case SafetyStockSlotStatusApproved, SafetyStockSlotStatusWithdrawn:
			return true
		}
		return false
	case SafetyStockSlotStatusApproved:
		switch next {
		case SafetyStockSlotStatusRejected:
			return true
		}
		return false
	case SafetyStockSlotStatusRejected:
		return next == SafetyStockSlotStatusWithdrawn
	}
	return false
}

func (s *SafetyStockSlot) MoveTo(next SafetyStockSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "safety stock slot", s.Code)
}

func (s *SafetyStockSlot) MeasuredValue() float64 {
	return float64(s.BasketSize)
}

func (s *SafetyStockSlot) Copy() *SafetyStockSlot {
	return &SafetyStockSlot{
		Code:       s.Code,
		Label:      s.Label,
		ShelfCode:  s.ShelfCode,
		Locale:     s.Locale,
		Source:     s.Source,
		Notes:      s.Notes,
		BasketSize: s.BasketSize,
		Status:     s.Status,
	}
}

func (s *SafetyStockSlot) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSafetyStockSlot starts a safety stock slot in status proposed.
func NewSafetyStockSlot(code string, label string) *SafetyStockSlot {
	return &SafetyStockSlot{
		Code:       code,
		Label:      label,
		ShelfCode:  "",
		Locale:     "",
		Source:     "",
		Notes:      "",
		BasketSize: 0,
		Status:     SafetyStockSlotStatusProposed,
	}
}

// SafetyStockSlotRule is a rule a safety stock slot must pass. Check returns its problems, or none.
type SafetyStockSlotRule interface {
	Check(item *SafetyStockSlot) []string
}

type SafetyStockSlotRequiredLocaleRule struct {
	Message string
}

var _ SafetyStockSlotRule = (*SafetyStockSlotRequiredLocaleRule)(nil)

func (s *SafetyStockSlotRequiredLocaleRule) Check(item *SafetyStockSlot) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockSlotLocaleLengthRule struct {
	MaxLength int
}

var _ SafetyStockSlotRule = (*SafetyStockSlotLocaleLengthRule)(nil)

func (s *SafetyStockSlotLocaleLengthRule) Check(item *SafetyStockSlot) []string {
	size := len(item.Locale)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockSlotCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockSlotRule = (*SafetyStockSlotCodePrefixRule)(nil)

func (s *SafetyStockSlotCodePrefixRule) Check(item *SafetyStockSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SafetyStockSlotLabelLengthRule struct {
	MaxLength int
}

var _ SafetyStockSlotRule = (*SafetyStockSlotLabelLengthRule)(nil)

func (s *SafetyStockSlotLabelLengthRule) Check(item *SafetyStockSlot) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockSlotRequiredShelfCodeRule struct {
	Message string
}

var _ SafetyStockSlotRule = (*SafetyStockSlotRequiredShelfCodeRule)(nil)

func (s *SafetyStockSlotRequiredShelfCodeRule) Check(item *SafetyStockSlot) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockSlotValidator runs every rule of a safety stock slot.
type SafetyStockSlotValidator struct {
	Rules []SafetyStockSlotRule
}

func (s *SafetyStockSlotValidator) Validate(item *SafetyStockSlot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockSlotValidator) RequireValid(item *SafetyStockSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockSlotValidator) ValidateAll(items []*SafetyStockSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockSlotValidator() *SafetyStockSlotValidator {
	return &SafetyStockSlotValidator{
		Rules: []SafetyStockSlotRule{
			&SafetyStockSlotRequiredLocaleRule{Message: "safety stock slot needs this field"},
			&SafetyStockSlotLocaleLengthRule{MaxLength: 255},
			&SafetyStockSlotCodePrefixRule{Prefix: "OPS"},
			&SafetyStockSlotLabelLengthRule{MaxLength: 32},
			&SafetyStockSlotRequiredShelfCodeRule{Message: "safety stock slot needs this field"},
		},
	}
}

// SafetyStockSlotStore keeps safety stock slots by code.
type SafetyStockSlotStore interface {
	Find(code string) (*SafetyStockSlot, bool)
	Save(item *SafetyStockSlot)
	Remove(code string) bool
	List() []*SafetyStockSlot
}

// MemorySafetyStockSlotStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockSlotStore struct {
	Items map[string]*SafetyStockSlot
	Order []string
}

var _ SafetyStockSlotStore = (*MemorySafetyStockSlotStore)(nil)

func (m *MemorySafetyStockSlotStore) Find(code string) (*SafetyStockSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockSlotStore) Save(item *SafetyStockSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockSlotStore) Remove(code string) bool {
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

func (m *MemorySafetyStockSlotStore) List() []*SafetyStockSlot {
	out := []*SafetyStockSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockSlotStore() SafetyStockSlotStore {
	return &MemorySafetyStockSlotStore{Items: map[string]*SafetyStockSlot{}, Order: []string{}}
}

// CachedSafetyStockSlotStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockSlotStore struct {
	Inner  SafetyStockSlotStore
	Cache  *cache.TTLCache[*SafetyStockSlot]
	Hits   int
	Misses int
}

var _ SafetyStockSlotStore = (*CachedSafetyStockSlotStore)(nil)

func (c *CachedSafetyStockSlotStore) Find(code string) (*SafetyStockSlot, bool) {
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

func (c *CachedSafetyStockSlotStore) Save(item *SafetyStockSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockSlotStore) List() []*SafetyStockSlot {
	return c.Inner.List()
}

func NewCachedSafetyStockSlotStore(inner SafetyStockSlotStore, ttl int, clockValue clock.Clock) SafetyStockSlotStore {
	return &CachedSafetyStockSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockSlot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockSlotQuery selects safety stock slots. Empty fields match all.
type SafetyStockSlotQuery struct {
	Locale        string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *SafetyStockSlotQuery) Matches(item *SafetyStockSlot) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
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

func (s *SafetyStockSlotQuery) Apply(items []*SafetyStockSlot) []*SafetyStockSlot {
	matched := collections.Filter(items, func(candidate *SafetyStockSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockSlots(store SafetyStockSlotStore, query *SafetyStockSlotQuery) []*SafetyStockSlot {
	return query.Apply(store.List())
}

// SafetyStockSlotDesk moves safety stock slots through their life cycle and keeps a journal of what it did.
type SafetyStockSlotDesk struct {
	Store     SafetyStockSlotStore
	Validator *SafetyStockSlotValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SafetyStockSlotDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockSlotDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock slot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockSlotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *SafetyStockSlotDesk) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock slot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockSlotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *SafetyStockSlotDesk) Audit(cutoff int) int {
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

func NewSafetyStockSlotDesk(store SafetyStockSlotStore, clockValue clock.Clock) *SafetyStockSlotDesk {
	return &SafetyStockSlotDesk{
		Store:     store,
		Validator: DefaultSafetyStockSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// SafetyStockSlotBudgetFit counts how many amounts fit in a budget of 51111.0, in order.
func SafetyStockSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51111.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeSafetyStockSlotCode puts a safety stock slot code in its canonical SSS- form.
func NormalizeSafetyStockSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSS-") {
		return clean
	}
	return fmt.Sprintf("SSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SafetyStockSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifySafetyStockSlot names the band a safety stock slot score falls in.
func ClassifySafetyStockSlot(score float64) string {
	if score < 29.3 {
		return "critical"
	}
	if score < 52.0 {
		return "medium"
	}
	if score < 64.6 {
		return "elevated"
	}
	return "minimal"
}
