package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftDraftStatus where a shift draft is in its life cycle.
type ShiftDraftStatus string

const (
	ShiftDraftStatusIdle     ShiftDraftStatus = "idle"
	ShiftDraftStatusWarming  ShiftDraftStatus = "warming"
	ShiftDraftStatusReady    ShiftDraftStatus = "ready"
	ShiftDraftStatusDraining ShiftDraftStatus = "draining"
	ShiftDraftStatusStopped  ShiftDraftStatus = "stopped"
)

// ShiftDraft is a shift draft as the shift team keeps it.
type ShiftDraft struct {
	Code      string
	Name      string
	ListPrice float64
	Locale    string
	Visible   bool
	PromoCode string
	Status    ShiftDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftDraft) IsTerminal() bool {
	switch s.Status {
	case ShiftDraftStatusStopped:
		return true
	}
	return false
}

func (s *ShiftDraft) CanMoveTo(next ShiftDraftStatus) bool {
	switch s.Status {
	case ShiftDraftStatusIdle:
		switch next {
		case ShiftDraftStatusWarming:
			return true
		}
		return false
	case ShiftDraftStatusWarming:
		switch next {
		case ShiftDraftStatusReady:
			return true
		}
		return false
	case ShiftDraftStatusReady:
		return next == ShiftDraftStatusDraining || next == ShiftDraftStatusStopped
	case ShiftDraftStatusDraining:
		return next == ShiftDraftStatusStopped
	}
	return false
}

func (s *ShiftDraft) MoveTo(next ShiftDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftDraft) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ShiftDraft) MeasuredValue() float64 {
	return s.ListPrice
}

func (s *ShiftDraft) Copy() *ShiftDraft {
	return &ShiftDraft{
		Code:      s.Code,
		Name:      s.Name,
		ListPrice: s.ListPrice,
		Locale:    s.Locale,
		Visible:   s.Visible,
		PromoCode: s.PromoCode,
		Status:    s.Status,
	}
}

func (s *ShiftDraft) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewShiftDraft starts a shift draft in status idle.
func NewShiftDraft(code string, name string) *ShiftDraft {
	return &ShiftDraft{
		Code:      code,
		Name:      name,
		ListPrice: 0.0,
		Locale:    "",
		Visible:   false,
		PromoCode: "",
		Status:    ShiftDraftStatusIdle,
	}
}

// ShiftDraftRule is a rule a shift draft must pass. Check returns its problems, or none.
type ShiftDraftRule interface {
	Check(item *ShiftDraft) []string
}

type ShiftDraftListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftDraftRule = (*ShiftDraftListPriceRangeRule)(nil)

func (s *ShiftDraftListPriceRangeRule) Check(item *ShiftDraft) []string {
	value := item.ListPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftDraftCodeLengthRule struct {
	MaxLength int
}

var _ ShiftDraftRule = (*ShiftDraftCodeLengthRule)(nil)

func (s *ShiftDraftCodeLengthRule) Check(item *ShiftDraft) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftDraftCodePrefixRule struct {
	Prefix string
}

var _ ShiftDraftRule = (*ShiftDraftCodePrefixRule)(nil)

func (s *ShiftDraftCodePrefixRule) Check(item *ShiftDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftDraftAllowedCodeRule struct {
	Allowed []string
}

var _ ShiftDraftRule = (*ShiftDraftAllowedCodeRule)(nil)

func (s *ShiftDraftAllowedCodeRule) Check(item *ShiftDraft) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type ShiftDraftPromoCodeLengthRule struct {
	MaxLength int
}

var _ ShiftDraftRule = (*ShiftDraftPromoCodeLengthRule)(nil)

func (s *ShiftDraftPromoCodeLengthRule) Check(item *ShiftDraft) []string {
	size := len(item.PromoCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftDraftValidator runs every rule of a shift draft.
type ShiftDraftValidator struct {
	Rules []ShiftDraftRule
}

func (s *ShiftDraftValidator) Validate(item *ShiftDraft) []string {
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

func (s *ShiftDraftValidator) RequireValid(item *ShiftDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftDraftValidator) ValidateAll(items []*ShiftDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftDraftValidator() *ShiftDraftValidator {
	return &ShiftDraftValidator{
		Rules: []ShiftDraftRule{
			&ShiftDraftListPriceRangeRule{Min: 7.4, Max: 1953.7},
			&ShiftDraftCodeLengthRule{MaxLength: 255},
			&ShiftDraftCodePrefixRule{Prefix: "X"},
			&ShiftDraftAllowedCodeRule{Allowed: []string{}},
			&ShiftDraftPromoCodeLengthRule{MaxLength: 80},
		},
	}
}

// ShiftDraftStore keeps shift drafts by code.
type ShiftDraftStore interface {
	Find(code string) (*ShiftDraft, bool)
	Save(item *ShiftDraft)
	Remove(code string) bool
	List() []*ShiftDraft
}

// MemoryShiftDraftStore keeps records in memory, in the order they were first saved.
type MemoryShiftDraftStore struct {
	Items map[string]*ShiftDraft
	Order []string
}

var _ ShiftDraftStore = (*MemoryShiftDraftStore)(nil)

func (m *MemoryShiftDraftStore) Find(code string) (*ShiftDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftDraftStore) Save(item *ShiftDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftDraftStore) Remove(code string) bool {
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

func (m *MemoryShiftDraftStore) List() []*ShiftDraft {
	out := []*ShiftDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftDraftStore() ShiftDraftStore {
	return &MemoryShiftDraftStore{Items: map[string]*ShiftDraft{}, Order: []string{}}
}

// CachedShiftDraftStore serves reads from a short-lived cache in front of another store.
type CachedShiftDraftStore struct {
	Inner  ShiftDraftStore
	Cache  *cache.TTLCache[*ShiftDraft]
	Hits   int
	Misses int
}

var _ ShiftDraftStore = (*CachedShiftDraftStore)(nil)

func (c *CachedShiftDraftStore) Find(code string) (*ShiftDraft, bool) {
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

func (c *CachedShiftDraftStore) Save(item *ShiftDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftDraftStore) List() []*ShiftDraft {
	return c.Inner.List()
}

func NewCachedShiftDraftStore(inner ShiftDraftStore, ttl int, clockValue clock.Clock) ShiftDraftStore {
	return &CachedShiftDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftDraftQuery selects shift drafts. Empty fields match all.
type ShiftDraftQuery struct {
	Locale       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *ShiftDraftQuery) Matches(item *ShiftDraft) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftDraftQuery) Apply(items []*ShiftDraft) []*ShiftDraft {
	matched := collections.Filter(items, func(candidate *ShiftDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftDrafts(store ShiftDraftStore, query *ShiftDraftQuery) []*ShiftDraft {
	return query.Apply(store.List())
}

// ShiftDraftView how screens and exports show a shift draft.
type ShiftDraftView struct {
	Code        string
	NameText    string
	ListPrice   string
	Locale      string
	Visible     string
	PromoCode   string
	StatusLabel string
}

func ToShiftDraftView(item *ShiftDraft) *ShiftDraftView {
	return &ShiftDraftView{
		Code:        item.Code,
		NameText:    item.Name,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Locale:      item.Locale,
		Visible:     fmt.Sprintf("%v", item.Visible),
		PromoCode:   item.PromoCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShiftDraftViews(items []*ShiftDraft) []*ShiftDraftView {
	views := []*ShiftDraftView{}
	for _, item := range items {
		views = append(views, ToShiftDraftView(item))
	}
	return views
}

func SumShiftDraftView(view *ShiftDraftView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// ShiftDraftManager moves shift drafts through their life cycle and keeps a journal of what it did.
type ShiftDraftManager struct {
	Store     ShiftDraftStore
	Validator *ShiftDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftDraftManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftDraftManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift draft %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftDraftStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShiftDraftManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift draft %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftDraftStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShiftDraftManager) ReviewStale(cutoff int) int {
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

func NewShiftDraftManager(store ShiftDraftStore, clockValue clock.Clock) *ShiftDraftManager {
	return &ShiftDraftManager{
		Store:     store,
		Validator: DefaultShiftDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeShiftDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShiftDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
