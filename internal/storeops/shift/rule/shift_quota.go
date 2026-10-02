package rule

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftQuotaStatus where a shift quota is in its life cycle.
type ShiftQuotaStatus string

const (
	ShiftQuotaStatusIdle     ShiftQuotaStatus = "idle"
	ShiftQuotaStatusWarming  ShiftQuotaStatus = "warming"
	ShiftQuotaStatusReady    ShiftQuotaStatus = "ready"
	ShiftQuotaStatusDraining ShiftQuotaStatus = "draining"
	ShiftQuotaStatusStopped  ShiftQuotaStatus = "stopped"
)

// ShiftQuota is a shift quota as the shift team keeps it.
type ShiftQuota struct {
	Code         string
	Name         string
	Checksum     string
	Visible      bool
	Unit         string
	Category     string
	ContactEmail string
	Timezone     string
	Quantity     int
	Status       ShiftQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftQuota) IsTerminal() bool {
	switch s.Status {
	case ShiftQuotaStatusStopped:
		return true
	}
	return false
}

func (s *ShiftQuota) CanMoveTo(next ShiftQuotaStatus) bool {
	switch s.Status {
	case ShiftQuotaStatusIdle:
		switch next {
		case ShiftQuotaStatusDraining:
			return true
		}
		return false
	case ShiftQuotaStatusWarming:
		switch next {
		case ShiftQuotaStatusDraining, ShiftQuotaStatusStopped:
			return true
		}
		return false
	case ShiftQuotaStatusReady:
		switch next {
		case ShiftQuotaStatusDraining:
			return true
		}
		return false
	case ShiftQuotaStatusDraining:
		switch next {
		case ShiftQuotaStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftQuota) MoveTo(next ShiftQuotaStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift quota %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftQuota) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ShiftQuota) MeasuredValue() float64 {
	return float64(s.Quantity)
}

func (s *ShiftQuota) Copy() *ShiftQuota {
	return &ShiftQuota{
		Code:         s.Code,
		Name:         s.Name,
		Checksum:     s.Checksum,
		Visible:      s.Visible,
		Unit:         s.Unit,
		Category:     s.Category,
		ContactEmail: s.ContactEmail,
		Timezone:     s.Timezone,
		Quantity:     s.Quantity,
		Status:       s.Status,
	}
}

func (s *ShiftQuota) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewShiftQuota starts a shift quota in status idle.
func NewShiftQuota(code string, name string) *ShiftQuota {
	return &ShiftQuota{
		Code:         code,
		Name:         name,
		Checksum:     "",
		Visible:      false,
		Unit:         "",
		Category:     "",
		ContactEmail: "",
		Timezone:     "",
		Quantity:     0,
		Status:       ShiftQuotaStatusIdle,
	}
}

// ShiftQuotaRule is a rule a shift quota must pass. Check returns its problems, or none.
type ShiftQuotaRule interface {
	Check(item *ShiftQuota) []string
}

type ShiftQuotaQuantityRangeRule struct {
	Min int
	Max int
}

var _ ShiftQuotaRule = (*ShiftQuotaQuantityRangeRule)(nil)

func (s *ShiftQuotaQuantityRangeRule) Check(item *ShiftQuota) []string {
	value := item.Quantity
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftQuotaCodePrefixRule struct {
	Prefix string
}

var _ ShiftQuotaRule = (*ShiftQuotaCodePrefixRule)(nil)

func (s *ShiftQuotaCodePrefixRule) Check(item *ShiftQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftQuotaUnitLengthRule struct {
	MaxLength int
}

var _ ShiftQuotaRule = (*ShiftQuotaUnitLengthRule)(nil)

func (s *ShiftQuotaUnitLengthRule) Check(item *ShiftQuota) []string {
	size := len(item.Unit)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftQuotaRequiredCodeRule struct {
	Message string
}

var _ ShiftQuotaRule = (*ShiftQuotaRequiredCodeRule)(nil)

func (s *ShiftQuotaRequiredCodeRule) Check(item *ShiftQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftQuotaVisibleGuardRule struct {
	Limit int
}

var _ ShiftQuotaRule = (*ShiftQuotaVisibleGuardRule)(nil)

func (s *ShiftQuotaVisibleGuardRule) Check(item *ShiftQuota) []string {
	if item.Visible && item.Quantity > s.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while visible", item.Quantity, s.Limit)}
	}
	return []string{}
}

// ShiftQuotaValidator runs every rule of a shift quota.
type ShiftQuotaValidator struct {
	Rules []ShiftQuotaRule
}

func (s *ShiftQuotaValidator) Validate(item *ShiftQuota) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (s *ShiftQuotaValidator) RequireValid(item *ShiftQuota) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftQuotaValidator) ValidateAll(items []*ShiftQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftQuotaValidator() *ShiftQuotaValidator {
	return &ShiftQuotaValidator{
		Rules: []ShiftQuotaRule{
			&ShiftQuotaQuantityRangeRule{Min: 64, Max: 1000},
			&ShiftQuotaCodePrefixRule{Prefix: "X"},
			&ShiftQuotaUnitLengthRule{MaxLength: 80},
			&ShiftQuotaRequiredCodeRule{Message: "shift quota needs this field"},
			&ShiftQuotaVisibleGuardRule{Limit: 86400},
		},
	}
}

// ShiftQuotaStore keeps shift quotas by code.
type ShiftQuotaStore interface {
	Find(code string) (*ShiftQuota, bool)
	Save(item *ShiftQuota)
	Remove(code string) bool
	List() []*ShiftQuota
}

// MemoryShiftQuotaStore keeps records in memory, in the order they were first saved.
type MemoryShiftQuotaStore struct {
	Items map[string]*ShiftQuota
	Order []string
}

var _ ShiftQuotaStore = (*MemoryShiftQuotaStore)(nil)

func (m *MemoryShiftQuotaStore) Find(code string) (*ShiftQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftQuotaStore) Save(item *ShiftQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftQuotaStore) Remove(code string) bool {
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

func (m *MemoryShiftQuotaStore) List() []*ShiftQuota {
	out := []*ShiftQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftQuotaStore() ShiftQuotaStore {
	return &MemoryShiftQuotaStore{Items: map[string]*ShiftQuota{}, Order: []string{}}
}

// CachedShiftQuotaStore serves reads from a short-lived cache in front of another store.
type CachedShiftQuotaStore struct {
	Inner  ShiftQuotaStore
	Cache  *cache.TTLCache[*ShiftQuota]
	Hits   int
	Misses int
}

var _ ShiftQuotaStore = (*CachedShiftQuotaStore)(nil)

func (c *CachedShiftQuotaStore) Find(code string) (*ShiftQuota, bool) {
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

func (c *CachedShiftQuotaStore) Save(item *ShiftQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftQuotaStore) List() []*ShiftQuota {
	return c.Inner.List()
}

func NewCachedShiftQuotaStore(inner ShiftQuotaStore, ttl int, clockValue clock.Clock) ShiftQuotaStore {
	return &CachedShiftQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftQuotaQuery selects shift quotas. Empty fields match all.
type ShiftQuotaQuery struct {
	Unit        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (s *ShiftQuotaQuery) Matches(item *ShiftQuota) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.Quantity < s.MinQuantity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftQuotaQuery) Apply(items []*ShiftQuota) []*ShiftQuota {
	matched := collections.Filter(items, func(candidate *ShiftQuota) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftQuotas(store ShiftQuotaStore, query *ShiftQuotaQuery) []*ShiftQuota {
	return query.Apply(store.List())
}

// ShiftQuotaDesk moves shift quotas through their life cycle and keeps a journal of what it did.
type ShiftQuotaDesk struct {
	Store     ShiftQuotaStore
	Validator *ShiftQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftQuotaDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftQuotaDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift quota %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftQuotaStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShiftQuotaDesk) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift quota %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftQuotaStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShiftQuotaDesk) Sweep(cutoff int) int {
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

func NewShiftQuotaDesk(store ShiftQuotaStore, clockValue clock.Clock) *ShiftQuotaDesk {
	return &ShiftQuotaDesk{
		Store:     store,
		Validator: DefaultShiftQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeShiftQuota runs the default retry policy against a probe that succeeds late.
func ProbeShiftQuota() int {
	policy := retry.DefaultPolicy("shift-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ShiftQuotaBudgetFit counts how many amounts fit in a budget of 61336.0, in order.
func ShiftQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61336.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyShiftQuota names the band a shift quota score falls in.
func ClassifyShiftQuota(score float64) string {
	if score < 34.8 {
		return "critical"
	}
	if score < 80.8 {
		return "medium"
	}
	if score < 87.0 {
		return "low"
	}
	return "ok"
}

func ShiftQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
