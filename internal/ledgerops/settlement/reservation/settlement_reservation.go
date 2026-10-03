// Package reservation holds the settlement reservation records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package reservation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementReservationStatus where a settlement reservation is in its life cycle.
type SettlementReservationStatus string

const (
	SettlementReservationStatusCreated   SettlementReservationStatus = "created"
	SettlementReservationStatusValidated SettlementReservationStatus = "validated"
	SettlementReservationStatusPublished SettlementReservationStatus = "published"
	SettlementReservationStatusRetired   SettlementReservationStatus = "retired"
)

// SettlementReservation is a settlement reservation. Its code is unique within a tenant.
type SettlementReservation struct {
	Code       string
	Title      string
	Quantity   int
	Aisle      string
	MarginRate float64
	UnitPrice  float64
	Reviewer   string
	Weight     float64
	Approved   bool
	Region     string
	Status     SettlementReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementReservation) IsTerminal() bool {
	switch s.Status {
	case SettlementReservationStatusRetired:
		return true
	}
	return false
}

func (s *SettlementReservation) CanMoveTo(next SettlementReservationStatus) bool {
	switch s.Status {
	case SettlementReservationStatusCreated:
		return next == SettlementReservationStatusRetired
	case SettlementReservationStatusValidated:
		switch next {
		case SettlementReservationStatusPublished, SettlementReservationStatusRetired:
			return true
		}
		return false
	case SettlementReservationStatusPublished:
		return next == SettlementReservationStatusRetired
	}
	return false
}

func (s *SettlementReservation) MoveTo(next SettlementReservationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement reservation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementReservation) Label() string {
	return fmt.Sprintf("%v %v", "settlement reservation", s.Code)
}

func (s *SettlementReservation) EffectiveExposure() float64 {
	return math.Round((s.Weight+s.UnitPrice)*100) / 100
}

func (s *SettlementReservation) Copy() *SettlementReservation {
	return &SettlementReservation{
		Code:       s.Code,
		Title:      s.Title,
		Quantity:   s.Quantity,
		Aisle:      s.Aisle,
		MarginRate: s.MarginRate,
		UnitPrice:  s.UnitPrice,
		Reviewer:   s.Reviewer,
		Weight:     s.Weight,
		Approved:   s.Approved,
		Region:     s.Region,
		Status:     s.Status,
	}
}

func (s *SettlementReservation) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewSettlementReservation starts a settlement reservation in status created.
func NewSettlementReservation(code string, title string) *SettlementReservation {
	return &SettlementReservation{
		Code:       code,
		Title:      title,
		Quantity:   0,
		Aisle:      "",
		MarginRate: 0.0,
		UnitPrice:  0.0,
		Reviewer:   "",
		Weight:     0.0,
		Approved:   false,
		Region:     "",
		Status:     SettlementReservationStatusCreated,
	}
}

// SettlementReservationRule is a rule a settlement reservation must pass. Check returns its problems, or
// none.
type SettlementReservationRule interface {
	Check(item *SettlementReservation) []string
}

type SettlementReservationRequiredCodeRule struct {
	Message string
}

var _ SettlementReservationRule = (*SettlementReservationRequiredCodeRule)(nil)

func (s *SettlementReservationRequiredCodeRule) Check(item *SettlementReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementReservationApprovedGuardRule struct {
	Limit int
}

var _ SettlementReservationRule = (*SettlementReservationApprovedGuardRule)(nil)

func (s *SettlementReservationApprovedGuardRule) Check(item *SettlementReservation) []string {
	if item.Approved && item.Quantity > s.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while approved", item.Quantity, s.Limit)}
	}
	return []string{}
}

type SettlementReservationUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementReservationRule = (*SettlementReservationUnitPriceRangeRule)(nil)

func (s *SettlementReservationUnitPriceRangeRule) Check(item *SettlementReservation) []string {
	value := item.UnitPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SettlementReservationValidator runs every rule of a settlement reservation.
type SettlementReservationValidator struct {
	Rules []SettlementReservationRule
}

func (s *SettlementReservationValidator) Validate(item *SettlementReservation) []string {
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

func (s *SettlementReservationValidator) RequireValid(item *SettlementReservation) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementReservationValidator) ValidateAll(items []*SettlementReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementReservationValidator() *SettlementReservationValidator {
	return &SettlementReservationValidator{
		Rules: []SettlementReservationRule{
			&SettlementReservationRequiredCodeRule{Message: "settlement reservation needs a value"},
			&SettlementReservationApprovedGuardRule{Limit: 255},
			&SettlementReservationUnitPriceRangeRule{Min: 7.6, Max: 4937.9},
		},
	}
}

// SettlementReservationStore keeps settlement reservations by code.
type SettlementReservationStore interface {
	Find(code string) (*SettlementReservation, bool)
	Save(item *SettlementReservation)
	Remove(code string) bool
	List() []*SettlementReservation
}

// MemorySettlementReservationStore keeps records in memory, in the order they were first saved.
type MemorySettlementReservationStore struct {
	Items map[string]*SettlementReservation
	Order []string
}

var _ SettlementReservationStore = (*MemorySettlementReservationStore)(nil)

func (m *MemorySettlementReservationStore) Find(code string) (*SettlementReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementReservationStore) Save(item *SettlementReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementReservationStore) Remove(code string) bool {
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

func (m *MemorySettlementReservationStore) List() []*SettlementReservation {
	out := []*SettlementReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementReservationStore() SettlementReservationStore {
	return &MemorySettlementReservationStore{Items: map[string]*SettlementReservation{}, Order: []string{}}
}

// CachedSettlementReservationStore serves reads from a short-lived cache in front of another store.
type CachedSettlementReservationStore struct {
	Inner  SettlementReservationStore
	Cache  *cache.TTLCache[*SettlementReservation]
	Hits   int
	Misses int
}

var _ SettlementReservationStore = (*CachedSettlementReservationStore)(nil)

func (c *CachedSettlementReservationStore) Find(code string) (*SettlementReservation, bool) {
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

func (c *CachedSettlementReservationStore) Save(item *SettlementReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementReservationStore) List() []*SettlementReservation {
	return c.Inner.List()
}

func NewCachedSettlementReservationStore(inner SettlementReservationStore, ttl int, clockValue clock.Clock) SettlementReservationStore {
	return &CachedSettlementReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementReservationQuery selects settlement reservations. Empty fields match all.
type SettlementReservationQuery struct {
	Region        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *SettlementReservationQuery) Matches(item *SettlementReservation) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementReservationQuery) Apply(items []*SettlementReservation) []*SettlementReservation {
	matched := collections.Filter(items, func(candidate *SettlementReservation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementReservations(store SettlementReservationStore, query *SettlementReservationQuery) []*SettlementReservation {
	return query.Apply(store.List())
}

// SettlementReservationView how screens and exports show a settlement reservation.
type SettlementReservationView struct {
	Code         string
	TitleText    string
	Quantity     string
	AisleText    string
	MarginRate   string
	UnitPrice    string
	ReviewerText string
	WeightText   string
	ApprovedText string
	Region       string
	StatusLabel  string
}

func ToSettlementReservationView(item *SettlementReservation) *SettlementReservationView {
	return &SettlementReservationView{
		Code:         item.Code,
		TitleText:    item.Title,
		Quantity:     strconv.Itoa(item.Quantity),
		AisleText:    item.Aisle,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ReviewerText: text.Truncate(item.Reviewer, 80),
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Region:       item.Region,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementReservationViews(items []*SettlementReservation) []*SettlementReservationView {
	views := []*SettlementReservationView{}
	for _, item := range items {
		views = append(views, ToSettlementReservationView(item))
	}
	return views
}

func SumSettlementReservationView(view *SettlementReservationView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedQuantity) + parsedMarginRate + parsedUnitPrice, nil
}

// SettlementReservationManager moves settlement reservations through their life cycle and keeps a journal of
// what it did.
type SettlementReservationManager struct {
	Store     SettlementReservationStore
	Validator *SettlementReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SettlementReservationManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementReservationManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement reservation %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementReservationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *SettlementReservationManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement reservation %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementReservationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *SettlementReservationManager) Audit(cutoff int) int {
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

func NewSettlementReservationManager(store SettlementReservationStore, clockValue clock.Clock) *SettlementReservationManager {
	return &SettlementReservationManager{
		Store:     store,
		Validator: DefaultSettlementReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func SettlementReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeSettlementReservation runs the default retry policy against a probe that succeeds late.
func ProbeSettlementReservation() int {
	policy := retry.DefaultPolicy("settlement-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
