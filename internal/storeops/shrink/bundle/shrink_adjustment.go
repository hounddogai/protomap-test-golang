package bundle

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

// ShrinkAdjustmentStatus where a shrink adjustment is in its life cycle.
type ShrinkAdjustmentStatus string

const (
	ShrinkAdjustmentStatusRequested ShrinkAdjustmentStatus = "requested"
	ShrinkAdjustmentStatusGranted   ShrinkAdjustmentStatus = "granted"
	ShrinkAdjustmentStatusRevoked   ShrinkAdjustmentStatus = "revoked"
	ShrinkAdjustmentStatusExpired   ShrinkAdjustmentStatus = "expired"
)

// ShrinkAdjustment is the record of a shrink adjustment and its current status.
type ShrinkAdjustment struct {
	Code         string
	Label        string
	StartsAt     int
	Description  string
	MarginRate   float64
	WindowDays   int
	Approved     bool
	Retries      int
	Title        string
	ContactEmail string
	Status       ShrinkAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkAdjustment) IsTerminal() bool {
	switch s.Status {
	case ShrinkAdjustmentStatusExpired:
		return true
	}
	return false
}

func (s *ShrinkAdjustment) CanMoveTo(next ShrinkAdjustmentStatus) bool {
	switch s.Status {
	case ShrinkAdjustmentStatusRequested:
		switch next {
		case ShrinkAdjustmentStatusRevoked, ShrinkAdjustmentStatusExpired:
			return true
		}
		return false
	case ShrinkAdjustmentStatusGranted:
		switch next {
		case ShrinkAdjustmentStatusRevoked:
			return true
		}
		return false
	case ShrinkAdjustmentStatusRevoked:
		return next == ShrinkAdjustmentStatusExpired
	}
	return false
}

func (s *ShrinkAdjustment) MoveTo(next ShrinkAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShrinkAdjustment) WeightedTotal() float64 {
	return math.Round((float64(s.WindowDays)+float64(s.Retries))*100) / 100
}

func (s *ShrinkAdjustment) Copy() *ShrinkAdjustment {
	return &ShrinkAdjustment{
		Code:         s.Code,
		Label:        s.Label,
		StartsAt:     s.StartsAt,
		Description:  s.Description,
		MarginRate:   s.MarginRate,
		WindowDays:   s.WindowDays,
		Approved:     s.Approved,
		Retries:      s.Retries,
		Title:        s.Title,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *ShrinkAdjustment) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShrinkAdjustment starts a shrink adjustment in status requested.
func NewShrinkAdjustment(code string, label string) *ShrinkAdjustment {
	return &ShrinkAdjustment{
		Code:         code,
		Label:        label,
		StartsAt:     0,
		Description:  "",
		MarginRate:   0.0,
		WindowDays:   0,
		Approved:     false,
		Retries:      0,
		Title:        "",
		ContactEmail: "",
		Status:       ShrinkAdjustmentStatusRequested,
	}
}

// ShrinkAdjustmentRule is a rule a shrink adjustment must pass. Check returns its problems, or none.
type ShrinkAdjustmentRule interface {
	Check(item *ShrinkAdjustment) []string
}

type ShrinkAdjustmentApprovedGuardRule struct {
	Limit int
}

var _ ShrinkAdjustmentRule = (*ShrinkAdjustmentApprovedGuardRule)(nil)

func (s *ShrinkAdjustmentApprovedGuardRule) Check(item *ShrinkAdjustment) []string {
	if item.Approved && item.StartsAt > s.Limit {
		return []string{fmt.Sprintf("starts at %v exceeds %v while approved", item.StartsAt, s.Limit)}
	}
	return []string{}
}

type ShrinkAdjustmentRetriesRangeRule struct {
	Min int
	Max int
}

var _ ShrinkAdjustmentRule = (*ShrinkAdjustmentRetriesRangeRule)(nil)

func (s *ShrinkAdjustmentRetriesRangeRule) Check(item *ShrinkAdjustment) []string {
	value := item.Retries
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkAdjustmentRule = (*ShrinkAdjustmentCodeLengthRule)(nil)

func (s *ShrinkAdjustmentCodeLengthRule) Check(item *ShrinkAdjustment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkAdjustmentStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ShrinkAdjustmentRule = (*ShrinkAdjustmentStartsAtRangeRule)(nil)

func (s *ShrinkAdjustmentStartsAtRangeRule) Check(item *ShrinkAdjustment) []string {
	value := item.StartsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkAdjustmentMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShrinkAdjustmentRule = (*ShrinkAdjustmentMarginRateRangeRule)(nil)

func (s *ShrinkAdjustmentMarginRateRangeRule) Check(item *ShrinkAdjustment) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShrinkAdjustmentValidator runs every rule of a shrink adjustment.
type ShrinkAdjustmentValidator struct {
	Rules []ShrinkAdjustmentRule
}

func (s *ShrinkAdjustmentValidator) Validate(item *ShrinkAdjustment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkAdjustmentValidator) RequireValid(item *ShrinkAdjustment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkAdjustmentValidator) ValidateAll(items []*ShrinkAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkAdjustmentValidator() *ShrinkAdjustmentValidator {
	return &ShrinkAdjustmentValidator{
		Rules: []ShrinkAdjustmentRule{
			&ShrinkAdjustmentApprovedGuardRule{Limit: 32},
			&ShrinkAdjustmentRetriesRangeRule{Min: 120, Max: 255},
			&ShrinkAdjustmentCodeLengthRule{MaxLength: 255},
			&ShrinkAdjustmentStartsAtRangeRule{Min: 32, Max: 255},
			&ShrinkAdjustmentMarginRateRangeRule{Min: 5.9, Max: 2208.5},
		},
	}
}

// ShrinkAdjustmentStore keeps shrink adjustments by code.
type ShrinkAdjustmentStore interface {
	Find(code string) (*ShrinkAdjustment, bool)
	Save(item *ShrinkAdjustment)
	Remove(code string) bool
	List() []*ShrinkAdjustment
}

// MemoryShrinkAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryShrinkAdjustmentStore struct {
	Items map[string]*ShrinkAdjustment
	Order []string
}

var _ ShrinkAdjustmentStore = (*MemoryShrinkAdjustmentStore)(nil)

func (m *MemoryShrinkAdjustmentStore) Find(code string) (*ShrinkAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkAdjustmentStore) Save(item *ShrinkAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryShrinkAdjustmentStore) List() []*ShrinkAdjustment {
	out := []*ShrinkAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkAdjustmentStore() ShrinkAdjustmentStore {
	return &MemoryShrinkAdjustmentStore{Items: map[string]*ShrinkAdjustment{}, Order: []string{}}
}

// CachedShrinkAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedShrinkAdjustmentStore struct {
	Inner  ShrinkAdjustmentStore
	Cache  *cache.TTLCache[*ShrinkAdjustment]
	Hits   int
	Misses int
}

var _ ShrinkAdjustmentStore = (*CachedShrinkAdjustmentStore)(nil)

func (c *CachedShrinkAdjustmentStore) Find(code string) (*ShrinkAdjustment, bool) {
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

func (c *CachedShrinkAdjustmentStore) Save(item *ShrinkAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkAdjustmentStore) List() []*ShrinkAdjustment {
	return c.Inner.List()
}

func NewCachedShrinkAdjustmentStore(inner ShrinkAdjustmentStore, ttl int, clockValue clock.Clock) ShrinkAdjustmentStore {
	return &CachedShrinkAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkAdjustmentQuery selects shrink adjustments. Empty fields match all.
type ShrinkAdjustmentQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *ShrinkAdjustmentQuery) Matches(item *ShrinkAdjustment) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkAdjustmentQuery) Apply(items []*ShrinkAdjustment) []*ShrinkAdjustment {
	matched := collections.Filter(items, func(candidate *ShrinkAdjustment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkAdjustments(store ShrinkAdjustmentStore, query *ShrinkAdjustmentQuery) []*ShrinkAdjustment {
	return query.Apply(store.List())
}

// ShrinkAdjustmentCoordinator moves shrink adjustments through their life cycle and keeps a journal of what
// it did.
type ShrinkAdjustmentCoordinator struct {
	Store     ShrinkAdjustmentStore
	Validator *ShrinkAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShrinkAdjustmentCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkAdjustmentCoordinator) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink adjustment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkAdjustmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *ShrinkAdjustmentCoordinator) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink adjustment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkAdjustmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *ShrinkAdjustmentCoordinator) Scan(cutoff int) int {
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

func NewShrinkAdjustmentCoordinator(store ShrinkAdjustmentStore, clockValue clock.Clock) *ShrinkAdjustmentCoordinator {
	return &ShrinkAdjustmentCoordinator{
		Store:     store,
		Validator: DefaultShrinkAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyShrinkAdjustment names the band a shrink adjustment score falls in.
func ClassifyShrinkAdjustment(score float64) string {
	if score < 6.0 {
		return "medium"
	}
	if score < 32.4 {
		return "elevated"
	}
	if score < 59.6 {
		return "watch"
	}
	if score < 73.3 {
		return "high"
	}
	return "minimal"
}

// ShrinkAdjustmentBudgetFit counts how many amounts fit in a budget of 88954.0, in order.
func ShrinkAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88954.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeShrinkAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeShrinkAdjustmentCode puts a shrink adjustment code in its canonical SA- form.
func NormalizeShrinkAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SA-") {
		return clean
	}
	return fmt.Sprintf("SA-%v", strings.ReplaceAll(clean, " ", "-"))
}
