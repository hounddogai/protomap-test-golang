// Package agreement holds the shift agreement records of storeops's shift work, and the rules, stores, and
// calculations around them.
package agreement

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

// ShiftAgreementStatus where a shift agreement is in its life cycle.
type ShiftAgreementStatus string

const (
	ShiftAgreementStatusOpen     ShiftAgreementStatus = "open"
	ShiftAgreementStatusInReview ShiftAgreementStatus = "in_review"
	ShiftAgreementStatusResolved ShiftAgreementStatus = "resolved"
	ShiftAgreementStatusReopened ShiftAgreementStatus = "reopened"
	ShiftAgreementStatusArchived ShiftAgreementStatus = "archived"
)

// ShiftAgreement is one shift agreement, with what the planners need to act on it.
type ShiftAgreement struct {
	Code            string
	Label           string
	StoreID         string
	FloorValue      float64
	DurationMinutes int
	TaxCode         string
	Approved        bool
	Currency        string
	Unit            string
	Weight          float64
	Status          ShiftAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftAgreement) IsTerminal() bool {
	switch s.Status {
	case ShiftAgreementStatusArchived:
		return true
	}
	return false
}

func (s *ShiftAgreement) CanMoveTo(next ShiftAgreementStatus) bool {
	switch s.Status {
	case ShiftAgreementStatusOpen:
		return next == ShiftAgreementStatusResolved
	case ShiftAgreementStatusInReview:
		return next == ShiftAgreementStatusArchived
	case ShiftAgreementStatusResolved:
		return next == ShiftAgreementStatusReopened || next == ShiftAgreementStatusArchived
	case ShiftAgreementStatusReopened:
		switch next {
		case ShiftAgreementStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftAgreement) MoveTo(next ShiftAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ShiftAgreement) EffectiveVolume() float64 {
	return math.Round((s.Weight-float64(s.DurationMinutes))*100) / 100
}

func (s *ShiftAgreement) Copy() *ShiftAgreement {
	return &ShiftAgreement{
		Code:            s.Code,
		Label:           s.Label,
		StoreID:         s.StoreID,
		FloorValue:      s.FloorValue,
		DurationMinutes: s.DurationMinutes,
		TaxCode:         s.TaxCode,
		Approved:        s.Approved,
		Currency:        s.Currency,
		Unit:            s.Unit,
		Weight:          s.Weight,
		Status:          s.Status,
	}
}

func (s *ShiftAgreement) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewShiftAgreement starts a shift agreement in status open.
func NewShiftAgreement(code string, label string) *ShiftAgreement {
	return &ShiftAgreement{
		Code:            code,
		Label:           label,
		StoreID:         "",
		FloorValue:      0.0,
		DurationMinutes: 0,
		TaxCode:         "",
		Approved:        false,
		Currency:        "",
		Unit:            "",
		Weight:          0.0,
		Status:          ShiftAgreementStatusOpen,
	}
}

// ShiftAgreementRule is a rule a shift agreement must pass. Check returns its problems, or none.
type ShiftAgreementRule interface {
	Check(item *ShiftAgreement) []string
}

type ShiftAgreementRequiredLabelRule struct {
	Message string
}

var _ ShiftAgreementRule = (*ShiftAgreementRequiredLabelRule)(nil)

func (s *ShiftAgreementRequiredLabelRule) Check(item *ShiftAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftAgreementRequiredStoreIDRule struct {
	Message string
}

var _ ShiftAgreementRule = (*ShiftAgreementRequiredStoreIDRule)(nil)

func (s *ShiftAgreementRequiredStoreIDRule) Check(item *ShiftAgreement) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftAgreementDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ ShiftAgreementRule = (*ShiftAgreementDurationMinutesRangeRule)(nil)

func (s *ShiftAgreementDurationMinutesRangeRule) Check(item *ShiftAgreement) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftAgreementApprovedGuardRule struct {
	Limit float64
}

var _ ShiftAgreementRule = (*ShiftAgreementApprovedGuardRule)(nil)

func (s *ShiftAgreementApprovedGuardRule) Check(item *ShiftAgreement) []string {
	if item.Approved && item.FloorValue > s.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while approved", item.FloorValue, s.Limit)}
	}
	return []string{}
}

type ShiftAgreementLabelLengthRule struct {
	MaxLength int
}

var _ ShiftAgreementRule = (*ShiftAgreementLabelLengthRule)(nil)

func (s *ShiftAgreementLabelLengthRule) Check(item *ShiftAgreement) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftAgreementCodeLengthRule struct {
	MaxLength int
}

var _ ShiftAgreementRule = (*ShiftAgreementCodeLengthRule)(nil)

func (s *ShiftAgreementCodeLengthRule) Check(item *ShiftAgreement) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftAgreementValidator runs every rule of a shift agreement.
type ShiftAgreementValidator struct {
	Rules []ShiftAgreementRule
}

func (s *ShiftAgreementValidator) Validate(item *ShiftAgreement) []string {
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

func (s *ShiftAgreementValidator) RequireValid(item *ShiftAgreement) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftAgreementValidator) ValidateAll(items []*ShiftAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftAgreementValidator() *ShiftAgreementValidator {
	return &ShiftAgreementValidator{
		Rules: []ShiftAgreementRule{
			&ShiftAgreementRequiredLabelRule{Message: "shift agreement needs this field"},
			&ShiftAgreementRequiredStoreIDRule{Message: "shift agreement needs this field"},
			&ShiftAgreementDurationMinutesRangeRule{Min: 16, Max: 255},
			&ShiftAgreementApprovedGuardRule{Limit: 4.1},
			&ShiftAgreementLabelLengthRule{MaxLength: 80},
			&ShiftAgreementCodeLengthRule{MaxLength: 16},
		},
	}
}

// ShiftAgreementStore keeps shift agreements by code.
type ShiftAgreementStore interface {
	Find(code string) (*ShiftAgreement, bool)
	Save(item *ShiftAgreement)
	Remove(code string) bool
	List() []*ShiftAgreement
}

// MemoryShiftAgreementStore keeps records in memory, in the order they were first saved.
type MemoryShiftAgreementStore struct {
	Items map[string]*ShiftAgreement
	Order []string
}

var _ ShiftAgreementStore = (*MemoryShiftAgreementStore)(nil)

func (m *MemoryShiftAgreementStore) Find(code string) (*ShiftAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftAgreementStore) Save(item *ShiftAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftAgreementStore) Remove(code string) bool {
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

func (m *MemoryShiftAgreementStore) List() []*ShiftAgreement {
	out := []*ShiftAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftAgreementStore() ShiftAgreementStore {
	return &MemoryShiftAgreementStore{Items: map[string]*ShiftAgreement{}, Order: []string{}}
}

// CachedShiftAgreementStore serves reads from a short-lived cache in front of another store.
type CachedShiftAgreementStore struct {
	Inner  ShiftAgreementStore
	Cache  *cache.TTLCache[*ShiftAgreement]
	Hits   int
	Misses int
}

var _ ShiftAgreementStore = (*CachedShiftAgreementStore)(nil)

func (c *CachedShiftAgreementStore) Find(code string) (*ShiftAgreement, bool) {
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

func (c *CachedShiftAgreementStore) Save(item *ShiftAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftAgreementStore) List() []*ShiftAgreement {
	return c.Inner.List()
}

func NewCachedShiftAgreementStore(inner ShiftAgreementStore, ttl int, clockValue clock.Clock) ShiftAgreementStore {
	return &CachedShiftAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftAgreementQuery selects shift agreements. Empty fields match all.
type ShiftAgreementQuery struct {
	Unit          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (s *ShiftAgreementQuery) Matches(item *ShiftAgreement) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.FloorValue < s.MinFloorValue {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftAgreementQuery) Apply(items []*ShiftAgreement) []*ShiftAgreement {
	matched := collections.Filter(items, func(candidate *ShiftAgreement) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftAgreements(store ShiftAgreementStore, query *ShiftAgreementQuery) []*ShiftAgreement {
	return query.Apply(store.List())
}

// ShiftAgreementView how screens and exports show a shift agreement.
type ShiftAgreementView struct {
	Code            string
	LabelText       string
	StoreID         string
	FloorValue      string
	DurationMinutes string
	TaxCode         string
	Approved        string
	CurrencyText    string
	Unit            string
	Weight          string
	StatusLabel     string
}

func ToShiftAgreementView(item *ShiftAgreement) *ShiftAgreementView {
	return &ShiftAgreementView{
		Code:            text.Truncate(item.Code, 80),
		LabelText:       item.Label,
		StoreID:         item.StoreID,
		FloorValue:      strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		TaxCode:         text.Truncate(item.TaxCode, 40),
		Approved:        fmt.Sprintf("%v", item.Approved),
		CurrencyText:    item.Currency,
		Unit:            item.Unit,
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToShiftAgreementViews(items []*ShiftAgreement) []*ShiftAgreementView {
	views := []*ShiftAgreementView{}
	for _, item := range items {
		views = append(views, ToShiftAgreementView(item))
	}
	return views
}

func SumShiftAgreementView(view *ShiftAgreementView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedFloorValue + float64(parsedDurationMinutes) + parsedWeight, nil
}

// ShiftAgreementCoordinator moves shift agreements through their life cycle and keeps a journal of what it
// did.
type ShiftAgreementCoordinator struct {
	Store     ShiftAgreementStore
	Validator *ShiftAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftAgreementCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftAgreementCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift agreement %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftAgreementStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *ShiftAgreementCoordinator) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift agreement %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftAgreementStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *ShiftAgreementCoordinator) Audit(cutoff int) int {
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

func NewShiftAgreementCoordinator(store ShiftAgreementStore, clockValue clock.Clock) *ShiftAgreementCoordinator {
	return &ShiftAgreementCoordinator{
		Store:     store,
		Validator: DefaultShiftAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ShiftAgreementBudgetFit counts how many amounts fit in a budget of 55786.0, in order.
func ShiftAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55786.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ShiftAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
