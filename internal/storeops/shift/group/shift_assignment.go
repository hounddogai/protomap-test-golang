package group

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftAssignmentStatus where a shift assignment is in its life cycle.
type ShiftAssignmentStatus string

const (
	ShiftAssignmentStatusPlanned    ShiftAssignmentStatus = "planned"
	ShiftAssignmentStatusScheduled  ShiftAssignmentStatus = "scheduled"
	ShiftAssignmentStatusInProgress ShiftAssignmentStatus = "in_progress"
	ShiftAssignmentStatusCompleted  ShiftAssignmentStatus = "completed"
	ShiftAssignmentStatusCancelled  ShiftAssignmentStatus = "cancelled"
)

// ShiftAssignment is the record of a shift assignment and its current status.
type ShiftAssignment struct {
	Code       string
	Name       string
	StartsAt   int
	WindowDays int
	Sequence   int
	Status     ShiftAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftAssignment) IsTerminal() bool {
	switch s.Status {
	case ShiftAssignmentStatusCancelled:
		return true
	}
	return false
}

func (s *ShiftAssignment) CanMoveTo(next ShiftAssignmentStatus) bool {
	switch s.Status {
	case ShiftAssignmentStatusPlanned:
		switch next {
		case ShiftAssignmentStatusInProgress:
			return true
		}
		return false
	case ShiftAssignmentStatusScheduled:
		switch next {
		case ShiftAssignmentStatusCompleted:
			return true
		}
		return false
	case ShiftAssignmentStatusInProgress:
		return next == ShiftAssignmentStatusCompleted
	case ShiftAssignmentStatusCompleted:
		return next == ShiftAssignmentStatusCancelled
	}
	return false
}

func (s *ShiftAssignment) MoveTo(next ShiftAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftAssignment) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ShiftAssignment) ProjectedVolume() float64 {
	return math.Round((float64(s.StartsAt)+float64(s.Sequence))*100) / 100
}

func (s *ShiftAssignment) Copy() *ShiftAssignment {
	return &ShiftAssignment{
		Code:       s.Code,
		Name:       s.Name,
		StartsAt:   s.StartsAt,
		WindowDays: s.WindowDays,
		Sequence:   s.Sequence,
		Status:     s.Status,
	}
}

func (s *ShiftAssignment) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftAssignment starts a shift assignment in status planned.
func NewShiftAssignment(code string, name string) *ShiftAssignment {
	return &ShiftAssignment{
		Code:       code,
		Name:       name,
		StartsAt:   0,
		WindowDays: 0,
		Sequence:   0,
		Status:     ShiftAssignmentStatusPlanned,
	}
}

// ShiftAssignmentRule is a rule a shift assignment must pass. Check returns its problems, or none.
type ShiftAssignmentRule interface {
	Check(item *ShiftAssignment) []string
}

type ShiftAssignmentNameLengthRule struct {
	MaxLength int
}

var _ ShiftAssignmentRule = (*ShiftAssignmentNameLengthRule)(nil)

func (s *ShiftAssignmentNameLengthRule) Check(item *ShiftAssignment) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftAssignmentAllowedNameRule struct {
	Allowed []string
}

var _ ShiftAssignmentRule = (*ShiftAssignmentAllowedNameRule)(nil)

func (s *ShiftAssignmentAllowedNameRule) Check(item *ShiftAssignment) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

type ShiftAssignmentSequenceRangeRule struct {
	Min int
	Max int
}

var _ ShiftAssignmentRule = (*ShiftAssignmentSequenceRangeRule)(nil)

func (s *ShiftAssignmentSequenceRangeRule) Check(item *ShiftAssignment) []string {
	value := item.Sequence
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftAssignmentRequiredCodeRule struct {
	Message string
}

var _ ShiftAssignmentRule = (*ShiftAssignmentRequiredCodeRule)(nil)

func (s *ShiftAssignmentRequiredCodeRule) Check(item *ShiftAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftAssignmentValidator runs every rule of a shift assignment.
type ShiftAssignmentValidator struct {
	Rules []ShiftAssignmentRule
}

func (s *ShiftAssignmentValidator) Validate(item *ShiftAssignment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftAssignmentValidator) RequireValid(item *ShiftAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftAssignmentValidator) ValidateAll(items []*ShiftAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftAssignmentValidator() *ShiftAssignmentValidator {
	return &ShiftAssignmentValidator{
		Rules: []ShiftAssignmentRule{
			&ShiftAssignmentNameLengthRule{MaxLength: 1000},
			&ShiftAssignmentAllowedNameRule{Allowed: []string{"regional", "regional"}},
			&ShiftAssignmentSequenceRangeRule{Min: 16, Max: 1000},
			&ShiftAssignmentRequiredCodeRule{Message: "shift assignment needs this field"},
		},
	}
}

// ShiftAssignmentStore keeps shift assignments by code.
type ShiftAssignmentStore interface {
	Find(code string) (*ShiftAssignment, bool)
	Save(item *ShiftAssignment)
	Remove(code string) bool
	List() []*ShiftAssignment
}

// MemoryShiftAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryShiftAssignmentStore struct {
	Items map[string]*ShiftAssignment
	Order []string
}

var _ ShiftAssignmentStore = (*MemoryShiftAssignmentStore)(nil)

func (m *MemoryShiftAssignmentStore) Find(code string) (*ShiftAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftAssignmentStore) Save(item *ShiftAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftAssignmentStore) Remove(code string) bool {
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

func (m *MemoryShiftAssignmentStore) List() []*ShiftAssignment {
	out := []*ShiftAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftAssignmentStore() ShiftAssignmentStore {
	return &MemoryShiftAssignmentStore{Items: map[string]*ShiftAssignment{}, Order: []string{}}
}

// CachedShiftAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedShiftAssignmentStore struct {
	Inner  ShiftAssignmentStore
	Cache  *cache.TTLCache[*ShiftAssignment]
	Hits   int
	Misses int
}

var _ ShiftAssignmentStore = (*CachedShiftAssignmentStore)(nil)

func (c *CachedShiftAssignmentStore) Find(code string) (*ShiftAssignment, bool) {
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

func (c *CachedShiftAssignmentStore) Save(item *ShiftAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftAssignmentStore) List() []*ShiftAssignment {
	return c.Inner.List()
}

func NewCachedShiftAssignmentStore(inner ShiftAssignmentStore, ttl int, clockValue clock.Clock) ShiftAssignmentStore {
	return &CachedShiftAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftAssignment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftAssignmentQuery selects shift assignments. Empty fields match all.
type ShiftAssignmentQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *ShiftAssignmentQuery) Matches(item *ShiftAssignment) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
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

func (s *ShiftAssignmentQuery) Apply(items []*ShiftAssignment) []*ShiftAssignment {
	matched := collections.Filter(items, func(candidate *ShiftAssignment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftAssignments(store ShiftAssignmentStore, query *ShiftAssignmentQuery) []*ShiftAssignment {
	return query.Apply(store.List())
}

// ShiftAssignmentView how screens and exports show a shift assignment.
type ShiftAssignmentView struct {
	CodeText       string
	NameText       string
	StartsAtText   string
	WindowDaysText string
	Sequence       string
	StatusLabel    string
}

func ToShiftAssignmentView(item *ShiftAssignment) *ShiftAssignmentView {
	return &ShiftAssignmentView{
		CodeText:       item.Code,
		NameText:       text.Truncate(item.Name, 120),
		StartsAtText:   strconv.Itoa(item.StartsAt),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Sequence:       strconv.Itoa(item.Sequence),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToShiftAssignmentViews(items []*ShiftAssignment) []*ShiftAssignmentView {
	views := []*ShiftAssignmentView{}
	for _, item := range items {
		views = append(views, ToShiftAssignmentView(item))
	}
	return views
}

func SumShiftAssignmentView(view *ShiftAssignmentView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedWindowDays) + float64(parsedSequence), nil
}

// ShiftAssignmentCoordinator moves shift assignments through their life cycle and keeps a journal of what it
// did.
type ShiftAssignmentCoordinator struct {
	Store     ShiftAssignmentStore
	Validator *ShiftAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftAssignmentCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftAssignmentCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift assignment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftAssignmentStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *ShiftAssignmentCoordinator) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift assignment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftAssignmentStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *ShiftAssignmentCoordinator) Audit(cutoff int) int {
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

func NewShiftAssignmentCoordinator(store ShiftAssignmentStore, clockValue clock.Clock) *ShiftAssignmentCoordinator {
	return &ShiftAssignmentCoordinator{
		Store:     store,
		Validator: DefaultShiftAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ShiftAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ShiftAssignmentBudgetFit counts how many amounts fit in a budget of 80290.0, in order.
func ShiftAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80290.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyShiftAssignment names the band a shift assignment score falls in.
func ClassifyShiftAssignment(score float64) string {
	if score < 60.4 {
		return "watch"
	}
	if score < 82.0 {
		return "medium"
	}
	return "low"
}

func ShiftAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
