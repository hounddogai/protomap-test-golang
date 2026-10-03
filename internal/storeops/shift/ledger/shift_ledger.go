// Package ledger holds the shift ledger records of storeops's shift work, and the rules, stores, and
// calculations around them.
package ledger

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftLedgerStatus where a shift ledger is in its life cycle.
type ShiftLedgerStatus string

const (
	ShiftLedgerStatusPlanned    ShiftLedgerStatus = "planned"
	ShiftLedgerStatusScheduled  ShiftLedgerStatus = "scheduled"
	ShiftLedgerStatusInProgress ShiftLedgerStatus = "in_progress"
	ShiftLedgerStatusCompleted  ShiftLedgerStatus = "completed"
	ShiftLedgerStatusCancelled  ShiftLedgerStatus = "cancelled"
)

// ShiftLedger is one shift ledger, with what the planners need to act on it.
type ShiftLedger struct {
	Code        string
	Label       string
	BasketSize  int
	Description string
	UpdatedAt   int
	Archived    bool
	Country     string
	Status      ShiftLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftLedger) IsTerminal() bool {
	switch s.Status {
	case ShiftLedgerStatusCancelled:
		return true
	}
	return false
}

func (s *ShiftLedger) CanMoveTo(next ShiftLedgerStatus) bool {
	switch s.Status {
	case ShiftLedgerStatusPlanned:
		return next == ShiftLedgerStatusInProgress
	case ShiftLedgerStatusScheduled:
		switch next {
		case ShiftLedgerStatusCompleted, ShiftLedgerStatusCancelled:
			return true
		}
		return false
	case ShiftLedgerStatusInProgress:
		switch next {
		case ShiftLedgerStatusCompleted:
			return true
		}
		return false
	case ShiftLedgerStatusCompleted:
		switch next {
		case ShiftLedgerStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftLedger) MoveTo(next ShiftLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftLedger) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ShiftLedger) NetTotal() float64 {
	return math.Round((float64(s.UpdatedAt)+float64(s.BasketSize))*100) / 100
}

func (s *ShiftLedger) Copy() *ShiftLedger {
	return &ShiftLedger{
		Code:        s.Code,
		Label:       s.Label,
		BasketSize:  s.BasketSize,
		Description: s.Description,
		UpdatedAt:   s.UpdatedAt,
		Archived:    s.Archived,
		Country:     s.Country,
		Status:      s.Status,
	}
}

func (s *ShiftLedger) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewShiftLedger starts a shift ledger in status planned.
func NewShiftLedger(code string, label string) *ShiftLedger {
	return &ShiftLedger{
		Code:        code,
		Label:       label,
		BasketSize:  0,
		Description: "",
		UpdatedAt:   0,
		Archived:    false,
		Country:     "",
		Status:      ShiftLedgerStatusPlanned,
	}
}

// ShiftLedgerRule is a rule a shift ledger must pass. Check returns its problems, or none.
type ShiftLedgerRule interface {
	Check(item *ShiftLedger) []string
}

type ShiftLedgerUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ShiftLedgerRule = (*ShiftLedgerUpdatedAtRangeRule)(nil)

func (s *ShiftLedgerUpdatedAtRangeRule) Check(item *ShiftLedger) []string {
	value := item.UpdatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftLedgerCodeLengthRule struct {
	MaxLength int
}

var _ ShiftLedgerRule = (*ShiftLedgerCodeLengthRule)(nil)

func (s *ShiftLedgerCodeLengthRule) Check(item *ShiftLedger) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftLedgerRequiredCountryRule struct {
	Message string
}

var _ ShiftLedgerRule = (*ShiftLedgerRequiredCountryRule)(nil)

func (s *ShiftLedgerRequiredCountryRule) Check(item *ShiftLedger) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftLedgerLabelLengthRule struct {
	MaxLength int
}

var _ ShiftLedgerRule = (*ShiftLedgerLabelLengthRule)(nil)

func (s *ShiftLedgerLabelLengthRule) Check(item *ShiftLedger) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftLedgerCodePrefixRule struct {
	Prefix string
}

var _ ShiftLedgerRule = (*ShiftLedgerCodePrefixRule)(nil)

func (s *ShiftLedgerCodePrefixRule) Check(item *ShiftLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ShiftLedgerValidator runs every rule of a shift ledger.
type ShiftLedgerValidator struct {
	Rules []ShiftLedgerRule
}

func (s *ShiftLedgerValidator) Validate(item *ShiftLedger) []string {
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

func (s *ShiftLedgerValidator) RequireValid(item *ShiftLedger) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftLedgerValidator) ValidateAll(items []*ShiftLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftLedgerValidator() *ShiftLedgerValidator {
	return &ShiftLedgerValidator{
		Rules: []ShiftLedgerRule{
			&ShiftLedgerUpdatedAtRangeRule{Min: 64, Max: 120},
			&ShiftLedgerCodeLengthRule{MaxLength: 86400},
			&ShiftLedgerRequiredCountryRule{Message: "shift ledger needs an entry"},
			&ShiftLedgerLabelLengthRule{MaxLength: 255},
			&ShiftLedgerCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ShiftLedgerStore keeps shift ledgers by code.
type ShiftLedgerStore interface {
	Find(code string) (*ShiftLedger, bool)
	Save(item *ShiftLedger)
	Remove(code string) bool
	List() []*ShiftLedger
}

// MemoryShiftLedgerStore keeps records in memory, in the order they were first saved.
type MemoryShiftLedgerStore struct {
	Items map[string]*ShiftLedger
	Order []string
}

var _ ShiftLedgerStore = (*MemoryShiftLedgerStore)(nil)

func (m *MemoryShiftLedgerStore) Find(code string) (*ShiftLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftLedgerStore) Save(item *ShiftLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftLedgerStore) Remove(code string) bool {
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

func (m *MemoryShiftLedgerStore) List() []*ShiftLedger {
	out := []*ShiftLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftLedgerStore() ShiftLedgerStore {
	return &MemoryShiftLedgerStore{Items: map[string]*ShiftLedger{}, Order: []string{}}
}

// CachedShiftLedgerStore serves reads from a short-lived cache in front of another store.
type CachedShiftLedgerStore struct {
	Inner  ShiftLedgerStore
	Cache  *cache.TTLCache[*ShiftLedger]
	Hits   int
	Misses int
}

var _ ShiftLedgerStore = (*CachedShiftLedgerStore)(nil)

func (c *CachedShiftLedgerStore) Find(code string) (*ShiftLedger, bool) {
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

func (c *CachedShiftLedgerStore) Save(item *ShiftLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftLedgerStore) List() []*ShiftLedger {
	return c.Inner.List()
}

func NewCachedShiftLedgerStore(inner ShiftLedgerStore, ttl int, clockValue clock.Clock) ShiftLedgerStore {
	return &CachedShiftLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftLedgerQuery selects shift ledgers. Empty fields match all.
type ShiftLedgerQuery struct {
	Country       string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *ShiftLedgerQuery) Matches(item *ShiftLedger) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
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

func (s *ShiftLedgerQuery) Apply(items []*ShiftLedger) []*ShiftLedger {
	matched := collections.Filter(items, func(candidate *ShiftLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftLedgers(store ShiftLedgerStore, query *ShiftLedgerQuery) []*ShiftLedger {
	return query.Apply(store.List())
}

// ShiftLedgerAdjuster is one step of the shift ledger calculation.
type ShiftLedgerAdjuster interface {
	Describe() string
	Adjust(item *ShiftLedger, value float64) float64
}

type FlaggedShiftLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftLedgerAdjuster = (*FlaggedShiftLedgerAdjuster)(nil)

func (f *FlaggedShiftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftLedgerAdjuster) Adjust(item *ShiftLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapShiftLedgerAdjuster struct {
	Cap float64
}

var _ ShiftLedgerAdjuster = (*CapShiftLedgerAdjuster)(nil)

func (c *CapShiftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftLedgerAdjuster) Adjust(item *ShiftLedger, value float64) float64 {
	return min(value, c.Cap)
}

type CountryShiftLedgerAdjuster struct {
	Factors map[string]float64
}

var _ ShiftLedgerAdjuster = (*CountryShiftLedgerAdjuster)(nil)

func (c *CountryShiftLedgerAdjuster) Describe() string {
	return "by country"
}

func (c *CountryShiftLedgerAdjuster) Adjust(item *ShiftLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentShiftLedgerAdjuster struct {
	Percent float64
}

var _ ShiftLedgerAdjuster = (*PercentShiftLedgerAdjuster)(nil)

func (p *PercentShiftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftLedgerAdjuster) Adjust(item *ShiftLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredShiftLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftLedgerAdjuster = (*TieredShiftLedgerAdjuster)(nil)

func (tsla *TieredShiftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsla.Bounds))
}

func (tsla *TieredShiftLedgerAdjuster) Adjust(item *ShiftLedger, value float64) float64 {
	for index := range len(tsla.Bounds) {
		if value <= tsla.Bounds[index] && index < len(tsla.Rates) {
			return value * tsla.Rates[index]
		}
	}
	return value
}

type MinimumShiftLedgerAdjuster struct {
	Minimum float64
}

var _ ShiftLedgerAdjuster = (*MinimumShiftLedgerAdjuster)(nil)

func (m *MinimumShiftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftLedgerAdjuster) Adjust(item *ShiftLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShiftLedgerEngine runs the shift ledger steps in order and keeps a trace of each.
type ShiftLedgerEngine struct {
	Steps   []ShiftLedgerAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftLedgerEngine) Evaluate(item *ShiftLedger) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftLedgerEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftLedgerEngine) EvaluateAll(items []*ShiftLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShiftLedgerEngine(flagsValue *flags.Registry) *ShiftLedgerEngine {
	return &ShiftLedgerEngine{
		Steps: []ShiftLedgerAdjuster{
			&FlaggedShiftLedgerAdjuster{Flags: flagsValue, Flag: "shift-ledger-pending", Percent: 8.1},
			&CapShiftLedgerAdjuster{Cap: 16204.0},
			&CountryShiftLedgerAdjuster{Factors: map[string]float64{"east": 1.3, "online": 1.4}},
			&PercentShiftLedgerAdjuster{Percent: -16.8},
			&TieredShiftLedgerAdjuster{
				Bounds: []float64{3738.0, 6274.0, 8172.0},
				Rates:  []float64{0.92, 1.07, 0.97},
			},
			&MinimumShiftLedgerAdjuster{Minimum: 35.2},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 79719.0,
	}
}

// ShiftLedgerManager moves shift ledgers through their life cycle and keeps a journal of what it did.
type ShiftLedgerManager struct {
	Store     ShiftLedgerStore
	Validator *ShiftLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftLedgerEngine
}

func (s *ShiftLedgerManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftLedgerManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift ledger %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftLedgerStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *ShiftLedgerManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift ledger %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftLedgerStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *ShiftLedgerManager) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift ledger %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftLedgerManager) ReviewStale(cutoff int) int {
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

func NewShiftLedgerManager(store ShiftLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShiftLedgerManager {
	return &ShiftLedgerManager{
		Store:     store,
		Validator: DefaultShiftLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftLedgerEngine(flagsValue),
	}
}

func ShiftLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyShiftLedger names the band a shift ledger score falls in.
func ClassifyShiftLedger(score float64) string {
	if score < 27.6 {
		return "low"
	}
	if score < 79.4 {
		return "minimal"
	}
	return "watch"
}

// NormalizeShiftLedgerCode puts a shift ledger code in its canonical SL- form.
func NormalizeShiftLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SL-") {
		return clean
	}
	return fmt.Sprintf("SL-%v", strings.ReplaceAll(clean, " ", "-"))
}
