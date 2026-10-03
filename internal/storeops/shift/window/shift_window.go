// Package window holds the shift window records of storeops's shift work, and the rules, stores, and
// calculations around them.
package window

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftWindowStatus where a shift window is in its life cycle.
type ShiftWindowStatus string

const (
	ShiftWindowStatusIdle     ShiftWindowStatus = "idle"
	ShiftWindowStatusWarming  ShiftWindowStatus = "warming"
	ShiftWindowStatusReady    ShiftWindowStatus = "ready"
	ShiftWindowStatusDraining ShiftWindowStatus = "draining"
	ShiftWindowStatusStopped  ShiftWindowStatus = "stopped"
)

// ShiftWindow is a shift window. Its code is unique within a tenant.
type ShiftWindow struct {
	Code         string
	Label        string
	Tags         []string
	ContactEmail string
	Timezone     string
	GraceDays    int
	Status       ShiftWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftWindow) IsTerminal() bool {
	switch s.Status {
	case ShiftWindowStatusStopped:
		return true
	}
	return false
}

func (s *ShiftWindow) CanMoveTo(next ShiftWindowStatus) bool {
	switch s.Status {
	case ShiftWindowStatusIdle:
		switch next {
		case ShiftWindowStatusWarming, ShiftWindowStatusDraining:
			return true
		}
		return false
	case ShiftWindowStatusWarming:
		switch next {
		case ShiftWindowStatusReady, ShiftWindowStatusStopped:
			return true
		}
		return false
	case ShiftWindowStatusReady:
		switch next {
		case ShiftWindowStatusDraining:
			return true
		}
		return false
	case ShiftWindowStatusDraining:
		return next == ShiftWindowStatusStopped
	}
	return false
}

func (s *ShiftWindow) MoveTo(next ShiftWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftWindow) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ShiftWindow) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShiftWindow) MeasuredValue() float64 {
	return float64(s.GraceDays)
}

func (s *ShiftWindow) Copy() *ShiftWindow {
	return &ShiftWindow{
		Code:         s.Code,
		Label:        s.Label,
		Tags:         s.Tags,
		ContactEmail: s.ContactEmail,
		Timezone:     s.Timezone,
		GraceDays:    s.GraceDays,
		Status:       s.Status,
	}
}

func (s *ShiftWindow) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShiftWindow starts a shift window in status idle.
func NewShiftWindow(code string, label string) *ShiftWindow {
	return &ShiftWindow{
		Code:         code,
		Label:        label,
		Tags:         []string{},
		ContactEmail: "",
		Timezone:     "",
		GraceDays:    0,
		Status:       ShiftWindowStatusIdle,
	}
}

// ShiftWindowRule is a rule a shift window must pass. Check returns its problems, or none.
type ShiftWindowRule interface {
	Check(item *ShiftWindow) []string
}

type ShiftWindowRequiredContactEmailRule struct {
	Message string
}

var _ ShiftWindowRule = (*ShiftWindowRequiredContactEmailRule)(nil)

func (s *ShiftWindowRequiredContactEmailRule) Check(item *ShiftWindow) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftWindowCodePrefixRule struct {
	Prefix string
}

var _ ShiftWindowRule = (*ShiftWindowCodePrefixRule)(nil)

func (s *ShiftWindowCodePrefixRule) Check(item *ShiftWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftWindowLabelLengthRule struct {
	MaxLength int
}

var _ ShiftWindowRule = (*ShiftWindowLabelLengthRule)(nil)

func (s *ShiftWindowLabelLengthRule) Check(item *ShiftWindow) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftWindowTimezoneLengthRule struct {
	MaxLength int
}

var _ ShiftWindowRule = (*ShiftWindowTimezoneLengthRule)(nil)

func (s *ShiftWindowTimezoneLengthRule) Check(item *ShiftWindow) []string {
	size := len(item.Timezone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftWindowGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ ShiftWindowRule = (*ShiftWindowGraceDaysRangeRule)(nil)

func (s *ShiftWindowGraceDaysRangeRule) Check(item *ShiftWindow) []string {
	value := item.GraceDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftWindowCodeLengthRule struct {
	MaxLength int
}

var _ ShiftWindowRule = (*ShiftWindowCodeLengthRule)(nil)

func (s *ShiftWindowCodeLengthRule) Check(item *ShiftWindow) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftWindowValidator runs every rule of a shift window.
type ShiftWindowValidator struct {
	Rules []ShiftWindowRule
}

func (s *ShiftWindowValidator) Validate(item *ShiftWindow) []string {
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

func (s *ShiftWindowValidator) RequireValid(item *ShiftWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftWindowValidator) ValidateAll(items []*ShiftWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftWindowValidator() *ShiftWindowValidator {
	return &ShiftWindowValidator{
		Rules: []ShiftWindowRule{
			&ShiftWindowRequiredContactEmailRule{Message: "shift window needs an entry"},
			&ShiftWindowCodePrefixRule{Prefix: "ACM"},
			&ShiftWindowLabelLengthRule{MaxLength: 64},
			&ShiftWindowTimezoneLengthRule{MaxLength: 32},
			&ShiftWindowGraceDaysRangeRule{Min: 64, Max: 1000},
			&ShiftWindowCodeLengthRule{MaxLength: 32},
		},
	}
}

// ShiftWindowStore keeps shift windows by code.
type ShiftWindowStore interface {
	Find(code string) (*ShiftWindow, bool)
	Save(item *ShiftWindow)
	Remove(code string) bool
	List() []*ShiftWindow
}

// MemoryShiftWindowStore keeps records in memory, in the order they were first saved.
type MemoryShiftWindowStore struct {
	Items map[string]*ShiftWindow
	Order []string
}

var _ ShiftWindowStore = (*MemoryShiftWindowStore)(nil)

func (m *MemoryShiftWindowStore) Find(code string) (*ShiftWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftWindowStore) Save(item *ShiftWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftWindowStore) Remove(code string) bool {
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

func (m *MemoryShiftWindowStore) List() []*ShiftWindow {
	out := []*ShiftWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftWindowStore() ShiftWindowStore {
	return &MemoryShiftWindowStore{Items: map[string]*ShiftWindow{}, Order: []string{}}
}

// CachedShiftWindowStore serves reads from a short-lived cache in front of another store.
type CachedShiftWindowStore struct {
	Inner  ShiftWindowStore
	Cache  *cache.TTLCache[*ShiftWindow]
	Hits   int
	Misses int
}

var _ ShiftWindowStore = (*CachedShiftWindowStore)(nil)

func (c *CachedShiftWindowStore) Find(code string) (*ShiftWindow, bool) {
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

func (c *CachedShiftWindowStore) Save(item *ShiftWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftWindowStore) List() []*ShiftWindow {
	return c.Inner.List()
}

func NewCachedShiftWindowStore(inner ShiftWindowStore, ttl int, clockValue clock.Clock) ShiftWindowStore {
	return &CachedShiftWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftWindowQuery selects shift windows. Empty fields match all.
type ShiftWindowQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (s *ShiftWindowQuery) Matches(item *ShiftWindow) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.GraceDays < s.MinGraceDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftWindowQuery) Apply(items []*ShiftWindow) []*ShiftWindow {
	matched := collections.Filter(items, func(candidate *ShiftWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftWindows(store ShiftWindowStore, query *ShiftWindowQuery) []*ShiftWindow {
	return query.Apply(store.List())
}

// ShiftWindowView how screens and exports show a shift window.
type ShiftWindowView struct {
	Code          string
	Label         string
	ContactEmail  string
	Timezone      string
	GraceDaysText string
	StatusLabel   string
}

func ToShiftWindowView(item *ShiftWindow) *ShiftWindowView {
	return &ShiftWindowView{
		Code:          text.Truncate(item.Code, 80),
		Label:         item.Label,
		ContactEmail:  item.ContactEmail,
		Timezone:      text.Truncate(item.Timezone, 40),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShiftWindowViews(items []*ShiftWindow) []*ShiftWindowView {
	views := []*ShiftWindowView{}
	for _, item := range items {
		views = append(views, ToShiftWindowView(item))
	}
	return views
}

func SumShiftWindowView(view *ShiftWindowView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedGraceDays), nil
}

// ShiftWindowWorkflow moves shift windows through their life cycle and keeps a journal of what it did.
type ShiftWindowWorkflow struct {
	Store     ShiftWindowStore
	Validator *ShiftWindowValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftWindowWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftWindowWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift window %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftWindowStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShiftWindowWorkflow) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift window %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftWindowStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShiftWindowWorkflow) ReviewStale(cutoff int) int {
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

func NewShiftWindowWorkflow(store ShiftWindowStore, clockValue clock.Clock) *ShiftWindowWorkflow {
	return &ShiftWindowWorkflow{
		Store:     store,
		Validator: DefaultShiftWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ShiftWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeShiftWindow runs the default retry policy against a probe that succeeds late.
func ProbeShiftWindow() int {
	policy := retry.DefaultPolicy("shift-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
