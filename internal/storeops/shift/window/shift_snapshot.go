package window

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

// ShiftSnapshotStatus where a shift snapshot is in its life cycle.
type ShiftSnapshotStatus string

const (
	ShiftSnapshotStatusDraft     ShiftSnapshotStatus = "draft"
	ShiftSnapshotStatusPending   ShiftSnapshotStatus = "pending"
	ShiftSnapshotStatusActive    ShiftSnapshotStatus = "active"
	ShiftSnapshotStatusSuspended ShiftSnapshotStatus = "suspended"
	ShiftSnapshotStatusClosed    ShiftSnapshotStatus = "closed"
)

// ShiftSnapshot is one shift snapshot, with what the planners need to act on it.
type ShiftSnapshot struct {
	Code       string
	Label      string
	Quantity   int
	FloorValue float64
	PromoCode  string
	Tags       []string
	Reviewer   string
	UpdatedAt  int
	Segment    string
	Status     ShiftSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftSnapshot) IsTerminal() bool {
	switch s.Status {
	case ShiftSnapshotStatusClosed:
		return true
	}
	return false
}

func (s *ShiftSnapshot) CanMoveTo(next ShiftSnapshotStatus) bool {
	switch s.Status {
	case ShiftSnapshotStatusDraft:
		switch next {
		case ShiftSnapshotStatusClosed:
			return true
		}
		return false
	case ShiftSnapshotStatusPending:
		return next == ShiftSnapshotStatusSuspended || next == ShiftSnapshotStatusClosed
	case ShiftSnapshotStatusActive:
		return next == ShiftSnapshotStatusSuspended || next == ShiftSnapshotStatusClosed
	case ShiftSnapshotStatusSuspended:
		switch next {
		case ShiftSnapshotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftSnapshot) MoveTo(next ShiftSnapshotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift snapshot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ShiftSnapshot) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShiftSnapshot) WeightedTotal() float64 {
	return math.Round((s.FloorValue+float64(s.Quantity))*100) / 100
}

func (s *ShiftSnapshot) Copy() *ShiftSnapshot {
	return &ShiftSnapshot{
		Code:       s.Code,
		Label:      s.Label,
		Quantity:   s.Quantity,
		FloorValue: s.FloorValue,
		PromoCode:  s.PromoCode,
		Tags:       s.Tags,
		Reviewer:   s.Reviewer,
		UpdatedAt:  s.UpdatedAt,
		Segment:    s.Segment,
		Status:     s.Status,
	}
}

func (s *ShiftSnapshot) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewShiftSnapshot starts a shift snapshot in status draft.
func NewShiftSnapshot(code string, label string) *ShiftSnapshot {
	return &ShiftSnapshot{
		Code:       code,
		Label:      label,
		Quantity:   0,
		FloorValue: 0.0,
		PromoCode:  "",
		Tags:       []string{},
		Reviewer:   "",
		UpdatedAt:  0,
		Segment:    "",
		Status:     ShiftSnapshotStatusDraft,
	}
}

// ShiftSnapshotRule is a rule a shift snapshot must pass. Check returns its problems, or none.
type ShiftSnapshotRule interface {
	Check(item *ShiftSnapshot) []string
}

type ShiftSnapshotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ShiftSnapshotRule = (*ShiftSnapshotTagsLimitRule)(nil)

func (s *ShiftSnapshotTagsLimitRule) Check(item *ShiftSnapshot) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ShiftSnapshotReviewerLengthRule struct {
	MaxLength int
}

var _ ShiftSnapshotRule = (*ShiftSnapshotReviewerLengthRule)(nil)

func (s *ShiftSnapshotReviewerLengthRule) Check(item *ShiftSnapshot) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftSnapshotLabelLengthRule struct {
	MaxLength int
}

var _ ShiftSnapshotRule = (*ShiftSnapshotLabelLengthRule)(nil)

func (s *ShiftSnapshotLabelLengthRule) Check(item *ShiftSnapshot) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftSnapshotPromoCodeLengthRule struct {
	MaxLength int
}

var _ ShiftSnapshotRule = (*ShiftSnapshotPromoCodeLengthRule)(nil)

func (s *ShiftSnapshotPromoCodeLengthRule) Check(item *ShiftSnapshot) []string {
	size := len(item.PromoCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftSnapshotRequiredLabelRule struct {
	Message string
}

var _ ShiftSnapshotRule = (*ShiftSnapshotRequiredLabelRule)(nil)

func (s *ShiftSnapshotRequiredLabelRule) Check(item *ShiftSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftSnapshotRequiredReviewerRule struct {
	Message string
}

var _ ShiftSnapshotRule = (*ShiftSnapshotRequiredReviewerRule)(nil)

func (s *ShiftSnapshotRequiredReviewerRule) Check(item *ShiftSnapshot) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftSnapshotValidator runs every rule of a shift snapshot.
type ShiftSnapshotValidator struct {
	Rules []ShiftSnapshotRule
}

func (s *ShiftSnapshotValidator) Validate(item *ShiftSnapshot) []string {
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

func (s *ShiftSnapshotValidator) RequireValid(item *ShiftSnapshot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftSnapshotValidator) ValidateAll(items []*ShiftSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftSnapshotValidator() *ShiftSnapshotValidator {
	return &ShiftSnapshotValidator{
		Rules: []ShiftSnapshotRule{
			&ShiftSnapshotTagsLimitRule{MaxCount: 120, Banned: []string{"primary"}},
			&ShiftSnapshotReviewerLengthRule{MaxLength: 86400},
			&ShiftSnapshotLabelLengthRule{MaxLength: 32},
			&ShiftSnapshotPromoCodeLengthRule{MaxLength: 3600},
			&ShiftSnapshotRequiredLabelRule{Message: "shift snapshot needs this field"},
			&ShiftSnapshotRequiredReviewerRule{Message: "shift snapshot needs an entry"},
		},
	}
}

// ShiftSnapshotStore keeps shift snapshots by code.
type ShiftSnapshotStore interface {
	Find(code string) (*ShiftSnapshot, bool)
	Save(item *ShiftSnapshot)
	Remove(code string) bool
	List() []*ShiftSnapshot
}

// MemoryShiftSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryShiftSnapshotStore struct {
	Items map[string]*ShiftSnapshot
	Order []string
}

var _ ShiftSnapshotStore = (*MemoryShiftSnapshotStore)(nil)

func (m *MemoryShiftSnapshotStore) Find(code string) (*ShiftSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftSnapshotStore) Save(item *ShiftSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftSnapshotStore) Remove(code string) bool {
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

func (m *MemoryShiftSnapshotStore) List() []*ShiftSnapshot {
	out := []*ShiftSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftSnapshotStore() ShiftSnapshotStore {
	return &MemoryShiftSnapshotStore{Items: map[string]*ShiftSnapshot{}, Order: []string{}}
}

// CachedShiftSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedShiftSnapshotStore struct {
	Inner  ShiftSnapshotStore
	Cache  *cache.TTLCache[*ShiftSnapshot]
	Hits   int
	Misses int
}

var _ ShiftSnapshotStore = (*CachedShiftSnapshotStore)(nil)

func (c *CachedShiftSnapshotStore) Find(code string) (*ShiftSnapshot, bool) {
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

func (c *CachedShiftSnapshotStore) Save(item *ShiftSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftSnapshotStore) List() []*ShiftSnapshot {
	return c.Inner.List()
}

func NewCachedShiftSnapshotStore(inner ShiftSnapshotStore, ttl int, clockValue clock.Clock) ShiftSnapshotStore {
	return &CachedShiftSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftSnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftSnapshotQuery selects shift snapshots. Empty fields match all.
type ShiftSnapshotQuery struct {
	Segment     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (s *ShiftSnapshotQuery) Matches(item *ShiftSnapshot) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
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

func (s *ShiftSnapshotQuery) Apply(items []*ShiftSnapshot) []*ShiftSnapshot {
	matched := collections.Filter(items, func(candidate *ShiftSnapshot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftSnapshots(store ShiftSnapshotStore, query *ShiftSnapshotQuery) []*ShiftSnapshot {
	return query.Apply(store.List())
}

// ShiftSnapshotManager moves shift snapshots through their life cycle and keeps a journal of what it did.
type ShiftSnapshotManager struct {
	Store     ShiftSnapshotStore
	Validator *ShiftSnapshotValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftSnapshotManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftSnapshotManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift snapshot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftSnapshotStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShiftSnapshotManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift snapshot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftSnapshotStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShiftSnapshotManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewShiftSnapshotManager(store ShiftSnapshotStore, clockValue clock.Clock) *ShiftSnapshotManager {
	return &ShiftSnapshotManager{
		Store:     store,
		Validator: DefaultShiftSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ShiftSnapshotBudgetFit counts how many amounts fit in a budget of 55413.0, in order.
func ShiftSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55413.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyShiftSnapshot names the band a shift snapshot score falls in.
func ClassifyShiftSnapshot(score float64) string {
	if score < 7.0 {
		return "low"
	}
	if score < 58.6 {
		return "high"
	}
	return "elevated"
}
