package tiertemplate

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierLedgerStatus where a seller tier ledger is in its life cycle.
type SellerTierLedgerStatus string

const (
	SellerTierLedgerStatusPlanned    SellerTierLedgerStatus = "planned"
	SellerTierLedgerStatusScheduled  SellerTierLedgerStatus = "scheduled"
	SellerTierLedgerStatusInProgress SellerTierLedgerStatus = "in_progress"
	SellerTierLedgerStatusCompleted  SellerTierLedgerStatus = "completed"
	SellerTierLedgerStatusCancelled  SellerTierLedgerStatus = "cancelled"
)

// SellerTierLedger is a seller tier ledger as the seller tier team keeps it.
type SellerTierLedger struct {
	Code       string
	Title      string
	MarginRate float64
	Summary    string
	TaxCode    string
	Country    string
	ExpiresAt  int
	Status     SellerTierLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierLedger) IsTerminal() bool {
	switch s.Status {
	case SellerTierLedgerStatusCancelled:
		return true
	}
	return false
}

func (s *SellerTierLedger) CanMoveTo(next SellerTierLedgerStatus) bool {
	switch s.Status {
	case SellerTierLedgerStatusPlanned:
		return next == SellerTierLedgerStatusScheduled
	case SellerTierLedgerStatusScheduled:
		return next == SellerTierLedgerStatusCompleted
	case SellerTierLedgerStatusInProgress:
		switch next {
		case SellerTierLedgerStatusCompleted, SellerTierLedgerStatusCancelled:
			return true
		}
		return false
	case SellerTierLedgerStatusCompleted:
		return next == SellerTierLedgerStatusCancelled
	}
	return false
}

func (s *SellerTierLedger) MoveTo(next SellerTierLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierLedger) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SellerTierLedger) EffectiveValue() float64 {
	return math.Round((float64(s.ExpiresAt)+s.MarginRate)*100) / 100
}

func (s *SellerTierLedger) Copy() *SellerTierLedger {
	return &SellerTierLedger{
		Code:       s.Code,
		Title:      s.Title,
		MarginRate: s.MarginRate,
		Summary:    s.Summary,
		TaxCode:    s.TaxCode,
		Country:    s.Country,
		ExpiresAt:  s.ExpiresAt,
		Status:     s.Status,
	}
}

func (s *SellerTierLedger) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSellerTierLedger starts a seller tier ledger in status planned.
func NewSellerTierLedger(code string, title string) *SellerTierLedger {
	return &SellerTierLedger{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		Summary:    "",
		TaxCode:    "",
		Country:    "",
		ExpiresAt:  0,
		Status:     SellerTierLedgerStatusPlanned,
	}
}

// SellerTierLedgerRule is a rule a seller tier ledger must pass. Check returns its problems, or none.
type SellerTierLedgerRule interface {
	Check(item *SellerTierLedger) []string
}

type SellerTierLedgerRequiredSummaryRule struct {
	Message string
}

var _ SellerTierLedgerRule = (*SellerTierLedgerRequiredSummaryRule)(nil)

func (s *SellerTierLedgerRequiredSummaryRule) Check(item *SellerTierLedger) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierLedgerSummaryLengthRule struct {
	MaxLength int
}

var _ SellerTierLedgerRule = (*SellerTierLedgerSummaryLengthRule)(nil)

func (s *SellerTierLedgerSummaryLengthRule) Check(item *SellerTierLedger) []string {
	size := len(item.Summary)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierLedgerExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SellerTierLedgerRule = (*SellerTierLedgerExpiresAtRangeRule)(nil)

func (s *SellerTierLedgerExpiresAtRangeRule) Check(item *SellerTierLedger) []string {
	value := item.ExpiresAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierLedgerAllowedTaxCodeRule struct {
	Allowed []string
}

var _ SellerTierLedgerRule = (*SellerTierLedgerAllowedTaxCodeRule)(nil)

func (s *SellerTierLedgerAllowedTaxCodeRule) Check(item *SellerTierLedger) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is not allowed", item.TaxCode)}
	}
	return []string{}
}

type SellerTierLedgerTaxCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierLedgerRule = (*SellerTierLedgerTaxCodeLengthRule)(nil)

func (s *SellerTierLedgerTaxCodeLengthRule) Check(item *SellerTierLedger) []string {
	size := len(item.TaxCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierLedgerMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierLedgerRule = (*SellerTierLedgerMarginRateRangeRule)(nil)

func (s *SellerTierLedgerMarginRateRangeRule) Check(item *SellerTierLedger) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SellerTierLedgerValidator runs every rule of a seller tier ledger.
type SellerTierLedgerValidator struct {
	Rules []SellerTierLedgerRule
}

func (s *SellerTierLedgerValidator) Validate(item *SellerTierLedger) []string {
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

func (s *SellerTierLedgerValidator) RequireValid(item *SellerTierLedger) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierLedgerValidator) ValidateAll(items []*SellerTierLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierLedgerValidator() *SellerTierLedgerValidator {
	return &SellerTierLedgerValidator{
		Rules: []SellerTierLedgerRule{
			&SellerTierLedgerRequiredSummaryRule{Message: "seller tier ledger needs a value"},
			&SellerTierLedgerSummaryLengthRule{MaxLength: 32},
			&SellerTierLedgerExpiresAtRangeRule{Min: 64, Max: 1000},
			&SellerTierLedgerAllowedTaxCodeRule{Allowed: []string{"strict", "rolling", "seasonal"}},
			&SellerTierLedgerTaxCodeLengthRule{MaxLength: 16},
			&SellerTierLedgerMarginRateRangeRule{Min: 5.4, Max: 212.4},
		},
	}
}

// SellerTierLedgerStore keeps seller tier ledgers by code.
type SellerTierLedgerStore interface {
	Find(code string) (*SellerTierLedger, bool)
	Save(item *SellerTierLedger)
	Remove(code string) bool
	List() []*SellerTierLedger
}

// MemorySellerTierLedgerStore keeps records in memory, in the order they were first saved.
type MemorySellerTierLedgerStore struct {
	Items map[string]*SellerTierLedger
	Order []string
}

var _ SellerTierLedgerStore = (*MemorySellerTierLedgerStore)(nil)

func (m *MemorySellerTierLedgerStore) Find(code string) (*SellerTierLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierLedgerStore) Save(item *SellerTierLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierLedgerStore) Remove(code string) bool {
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

func (m *MemorySellerTierLedgerStore) List() []*SellerTierLedger {
	out := []*SellerTierLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierLedgerStore() SellerTierLedgerStore {
	return &MemorySellerTierLedgerStore{Items: map[string]*SellerTierLedger{}, Order: []string{}}
}

// CachedSellerTierLedgerStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierLedgerStore struct {
	Inner  SellerTierLedgerStore
	Cache  *cache.TTLCache[*SellerTierLedger]
	Hits   int
	Misses int
}

var _ SellerTierLedgerStore = (*CachedSellerTierLedgerStore)(nil)

func (c *CachedSellerTierLedgerStore) Find(code string) (*SellerTierLedger, bool) {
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

func (c *CachedSellerTierLedgerStore) Save(item *SellerTierLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierLedgerStore) List() []*SellerTierLedger {
	return c.Inner.List()
}

func NewCachedSellerTierLedgerStore(inner SellerTierLedgerStore, ttl int, clockValue clock.Clock) SellerTierLedgerStore {
	return &CachedSellerTierLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierLedger](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierLedgerQuery selects seller tier ledgers. Empty fields match all.
type SellerTierLedgerQuery struct {
	Country       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *SellerTierLedgerQuery) Matches(item *SellerTierLedger) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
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

func (s *SellerTierLedgerQuery) Apply(items []*SellerTierLedger) []*SellerTierLedger {
	matched := collections.Filter(items, func(candidate *SellerTierLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierLedgers(store SellerTierLedgerStore, query *SellerTierLedgerQuery) []*SellerTierLedger {
	return query.Apply(store.List())
}

// SellerTierLedgerStep is one step of the seller tier ledger calculation.
type SellerTierLedgerStep interface {
	Describe() string
	Adjust(item *SellerTierLedger, value float64) float64
}

type CountrySellerTierLedgerAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierLedgerStep = (*CountrySellerTierLedgerAdjuster)(nil)

func (c *CountrySellerTierLedgerAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySellerTierLedgerAdjuster) Adjust(item *SellerTierLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapSellerTierLedgerAdjuster struct {
	Cap float64
}

var _ SellerTierLedgerStep = (*CapSellerTierLedgerAdjuster)(nil)

func (c *CapSellerTierLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierLedgerAdjuster) Adjust(item *SellerTierLedger, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingSellerTierLedgerAdjuster struct {
	Step float64
}

var _ SellerTierLedgerStep = (*RoundingSellerTierLedgerAdjuster)(nil)

func (r *RoundingSellerTierLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierLedgerAdjuster) Adjust(item *SellerTierLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumSellerTierLedgerAdjuster struct {
	Minimum float64
}

var _ SellerTierLedgerStep = (*MinimumSellerTierLedgerAdjuster)(nil)

func (m *MinimumSellerTierLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierLedgerAdjuster) Adjust(item *SellerTierLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SellerTierLedgerEngine runs the seller tier ledger steps in order and keeps a trace of each.
type SellerTierLedgerEngine struct {
	Steps   []SellerTierLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierLedgerEngine) Price(item *SellerTierLedger) float64 {
	current := item.EffectiveValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SellerTierLedgerEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierLedgerEngine) EvaluateAll(items []*SellerTierLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSellerTierLedgerEngine() *SellerTierLedgerEngine {
	return &SellerTierLedgerEngine{
		Steps: []SellerTierLedgerStep{
			&CountrySellerTierLedgerAdjuster{Factors: map[string]float64{"south": 0.84}},
			&CapSellerTierLedgerAdjuster{Cap: 1164.0},
			&RoundingSellerTierLedgerAdjuster{Step: 0.1},
			&MinimumSellerTierLedgerAdjuster{Minimum: 2.8},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 25647.0,
	}
}

// SellerTierLedgerManager moves seller tier ledgers through their life cycle and keeps a journal of what it
// did.
type SellerTierLedgerManager struct {
	Store     SellerTierLedgerStore
	Validator *SellerTierLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierLedgerEngine
}

func (s *SellerTierLedgerManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierLedgerManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier ledger %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierLedgerStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SellerTierLedgerManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier ledger %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierLedgerStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SellerTierLedgerManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier ledger %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierLedgerManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewSellerTierLedgerManager(store SellerTierLedgerStore, clockValue clock.Clock) *SellerTierLedgerManager {
	return &SellerTierLedgerManager{
		Store:     store,
		Validator: DefaultSellerTierLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierLedgerEngine(),
	}
}

// ClassifySellerTierLedger names the band a seller tier ledger score falls in.
func ClassifySellerTierLedger(score float64) string {
	if score < 12.5 {
		return "minimal"
	}
	if score < 85.3 {
		return "elevated"
	}
	return "watch"
}

func SellerTierLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
