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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictOrderProposalLedgerStatus where a strict order proposal ledger is in its life cycle.
type StrictOrderProposalLedgerStatus string

const (
	StrictOrderProposalLedgerStatusRequested StrictOrderProposalLedgerStatus = "requested"
	StrictOrderProposalLedgerStatusGranted   StrictOrderProposalLedgerStatus = "granted"
	StrictOrderProposalLedgerStatusRevoked   StrictOrderProposalLedgerStatus = "revoked"
	StrictOrderProposalLedgerStatusExpired   StrictOrderProposalLedgerStatus = "expired"
)

// StrictOrderProposalLedger is one strict order proposal ledger, with what the planners need to act on it.
type StrictOrderProposalLedger struct {
	Code         string
	Name         string
	ExpiresAt    int
	Phone        string
	Category     string
	Timezone     string
	StoreID      string
	TaxCode      string
	ReorderPoint int
	Revision     int
	Status       StrictOrderProposalLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictOrderProposalLedger) IsTerminal() bool {
	switch s.Status {
	case StrictOrderProposalLedgerStatusExpired:
		return true
	}
	return false
}

func (s *StrictOrderProposalLedger) CanMoveTo(next StrictOrderProposalLedgerStatus) bool {
	switch s.Status {
	case StrictOrderProposalLedgerStatusRequested:
		switch next {
		case StrictOrderProposalLedgerStatusRevoked:
			return true
		}
		return false
	case StrictOrderProposalLedgerStatusGranted:
		return next == StrictOrderProposalLedgerStatusRevoked || next == StrictOrderProposalLedgerStatusExpired
	case StrictOrderProposalLedgerStatusRevoked:
		return next == StrictOrderProposalLedgerStatusExpired
	}
	return false
}

func (s *StrictOrderProposalLedger) MoveTo(next StrictOrderProposalLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict order proposal ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *StrictOrderProposalLedger) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *StrictOrderProposalLedger) NetExposure() float64 {
	return math.Round((float64(s.Revision)+float64(s.ReorderPoint))*100) / 100
}

func (s *StrictOrderProposalLedger) Copy() *StrictOrderProposalLedger {
	return &StrictOrderProposalLedger{
		Code:         s.Code,
		Name:         s.Name,
		ExpiresAt:    s.ExpiresAt,
		Phone:        s.Phone,
		Category:     s.Category,
		Timezone:     s.Timezone,
		StoreID:      s.StoreID,
		TaxCode:      s.TaxCode,
		ReorderPoint: s.ReorderPoint,
		Revision:     s.Revision,
		Status:       s.Status,
	}
}

func (s *StrictOrderProposalLedger) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStrictOrderProposalLedger starts a strict order proposal ledger in status requested.
func NewStrictOrderProposalLedger(code string, name string) *StrictOrderProposalLedger {
	return &StrictOrderProposalLedger{
		Code:         code,
		Name:         name,
		ExpiresAt:    0,
		Phone:        "",
		Category:     "",
		Timezone:     "",
		StoreID:      "",
		TaxCode:      "",
		ReorderPoint: 0,
		Revision:     0,
		Status:       StrictOrderProposalLedgerStatusRequested,
	}
}

// StrictOrderProposalLedgerRule is a rule a strict order proposal ledger must pass. Check returns its
// problems, or none.
type StrictOrderProposalLedgerRule interface {
	Check(item *StrictOrderProposalLedger) []string
}

type StrictOrderProposalLedgerRequiredCodeRule struct {
	Message string
}

var _ StrictOrderProposalLedgerRule = (*StrictOrderProposalLedgerRequiredCodeRule)(nil)

func (s *StrictOrderProposalLedgerRequiredCodeRule) Check(item *StrictOrderProposalLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictOrderProposalLedgerCategoryLengthRule struct {
	MaxLength int
}

var _ StrictOrderProposalLedgerRule = (*StrictOrderProposalLedgerCategoryLengthRule)(nil)

func (s *StrictOrderProposalLedgerCategoryLengthRule) Check(item *StrictOrderProposalLedger) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictOrderProposalLedgerCodePrefixRule struct {
	Prefix string
}

var _ StrictOrderProposalLedgerRule = (*StrictOrderProposalLedgerCodePrefixRule)(nil)

func (s *StrictOrderProposalLedgerCodePrefixRule) Check(item *StrictOrderProposalLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictOrderProposalLedgerExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ StrictOrderProposalLedgerRule = (*StrictOrderProposalLedgerExpiresAtRangeRule)(nil)

func (s *StrictOrderProposalLedgerExpiresAtRangeRule) Check(item *StrictOrderProposalLedger) []string {
	value := item.ExpiresAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// StrictOrderProposalLedgerValidator runs every rule of a strict order proposal ledger.
type StrictOrderProposalLedgerValidator struct {
	Rules []StrictOrderProposalLedgerRule
}

func (s *StrictOrderProposalLedgerValidator) Validate(item *StrictOrderProposalLedger) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictOrderProposalLedgerValidator) RequireValid(item *StrictOrderProposalLedger) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictOrderProposalLedgerValidator) ValidateAll(items []*StrictOrderProposalLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictOrderProposalLedgerValidator() *StrictOrderProposalLedgerValidator {
	return &StrictOrderProposalLedgerValidator{
		Rules: []StrictOrderProposalLedgerRule{
			&StrictOrderProposalLedgerRequiredCodeRule{Message: "strict order proposal ledger needs an entry"},
			&StrictOrderProposalLedgerCategoryLengthRule{MaxLength: 3600},
			&StrictOrderProposalLedgerCodePrefixRule{Prefix: "X"},
			&StrictOrderProposalLedgerExpiresAtRangeRule{Min: 16, Max: 86400},
		},
	}
}

// StrictOrderProposalLedgerStore keeps strict order proposal ledgers by code.
type StrictOrderProposalLedgerStore interface {
	Find(code string) (*StrictOrderProposalLedger, bool)
	Save(item *StrictOrderProposalLedger)
	Remove(code string) bool
	List() []*StrictOrderProposalLedger
}

// MemoryStrictOrderProposalLedgerStore keeps records in memory, in the order they were first saved.
type MemoryStrictOrderProposalLedgerStore struct {
	Items map[string]*StrictOrderProposalLedger
	Order []string
}

var _ StrictOrderProposalLedgerStore = (*MemoryStrictOrderProposalLedgerStore)(nil)

func (m *MemoryStrictOrderProposalLedgerStore) Find(code string) (*StrictOrderProposalLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictOrderProposalLedgerStore) Save(item *StrictOrderProposalLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictOrderProposalLedgerStore) Remove(code string) bool {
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

func (m *MemoryStrictOrderProposalLedgerStore) List() []*StrictOrderProposalLedger {
	out := []*StrictOrderProposalLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictOrderProposalLedgerStore() StrictOrderProposalLedgerStore {
	return &MemoryStrictOrderProposalLedgerStore{
		Items: map[string]*StrictOrderProposalLedger{},
		Order: []string{},
	}
}

// CachedStrictOrderProposalLedgerStore serves reads from a short-lived cache in front of another store.
type CachedStrictOrderProposalLedgerStore struct {
	Inner  StrictOrderProposalLedgerStore
	Cache  *cache.TTLCache[*StrictOrderProposalLedger]
	Hits   int
	Misses int
}

var _ StrictOrderProposalLedgerStore = (*CachedStrictOrderProposalLedgerStore)(nil)

func (c *CachedStrictOrderProposalLedgerStore) Find(code string) (*StrictOrderProposalLedger, bool) {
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

func (c *CachedStrictOrderProposalLedgerStore) Save(item *StrictOrderProposalLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictOrderProposalLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictOrderProposalLedgerStore) List() []*StrictOrderProposalLedger {
	return c.Inner.List()
}

func NewCachedStrictOrderProposalLedgerStore(inner StrictOrderProposalLedgerStore, ttl int, clockValue clock.Clock) StrictOrderProposalLedgerStore {
	return &CachedStrictOrderProposalLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictOrderProposalLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictOrderProposalLedgerQuery selects strict order proposal ledgers. Empty fields match all.
type StrictOrderProposalLedgerQuery struct {
	Category        string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *StrictOrderProposalLedgerQuery) Matches(item *StrictOrderProposalLedger) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictOrderProposalLedgerQuery) Apply(items []*StrictOrderProposalLedger) []*StrictOrderProposalLedger {
	matched := collections.Filter(items, func(candidate *StrictOrderProposalLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictOrderProposalLedgers(store StrictOrderProposalLedgerStore, query *StrictOrderProposalLedgerQuery) []*StrictOrderProposalLedger {
	return query.Apply(store.List())
}

// StrictOrderProposalLedgerFactor is one step of the strict order proposal ledger calculation.
type StrictOrderProposalLedgerFactor interface {
	Describe() string
	Adjust(item *StrictOrderProposalLedger, value float64) float64
}

type MinimumStrictOrderProposalLedgerAdjuster struct {
	Minimum float64
}

var _ StrictOrderProposalLedgerFactor = (*MinimumStrictOrderProposalLedgerAdjuster)(nil)

func (m *MinimumStrictOrderProposalLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictOrderProposalLedgerAdjuster) Adjust(item *StrictOrderProposalLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type StrictOrderProposalLedgerReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ StrictOrderProposalLedgerFactor = (*StrictOrderProposalLedgerReorderPointOffsetAdjuster)(nil)

func (s *StrictOrderProposalLedgerReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", s.Weight)
}

func (s *StrictOrderProposalLedgerReorderPointOffsetAdjuster) Adjust(item *StrictOrderProposalLedger, value float64) float64 {
	return value + float64(item.ReorderPoint)*s.Weight
}

type FlaggedStrictOrderProposalLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictOrderProposalLedgerFactor = (*FlaggedStrictOrderProposalLedgerAdjuster)(nil)

func (f *FlaggedStrictOrderProposalLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictOrderProposalLedgerAdjuster) Adjust(item *StrictOrderProposalLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentStrictOrderProposalLedgerAdjuster struct {
	Percent float64
}

var _ StrictOrderProposalLedgerFactor = (*PercentStrictOrderProposalLedgerAdjuster)(nil)

func (p *PercentStrictOrderProposalLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictOrderProposalLedgerAdjuster) Adjust(item *StrictOrderProposalLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredStrictOrderProposalLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictOrderProposalLedgerFactor = (*TieredStrictOrderProposalLedgerAdjuster)(nil)

func (tsopla *TieredStrictOrderProposalLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsopla.Bounds))
}

func (tsopla *TieredStrictOrderProposalLedgerAdjuster) Adjust(item *StrictOrderProposalLedger, value float64) float64 {
	for index := range len(tsopla.Bounds) {
		if value <= tsopla.Bounds[index] && index < len(tsopla.Rates) {
			return value * tsopla.Rates[index]
		}
	}
	return value
}

type CapStrictOrderProposalLedgerAdjuster struct {
	Cap float64
}

var _ StrictOrderProposalLedgerFactor = (*CapStrictOrderProposalLedgerAdjuster)(nil)

func (c *CapStrictOrderProposalLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictOrderProposalLedgerAdjuster) Adjust(item *StrictOrderProposalLedger, value float64) float64 {
	return min(value, c.Cap)
}

// StrictOrderProposalLedgerEngine runs the strict order proposal ledger steps in order and keeps a trace of
// each.
type StrictOrderProposalLedgerEngine struct {
	Steps   []StrictOrderProposalLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictOrderProposalLedgerEngine) Evaluate(item *StrictOrderProposalLedger) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictOrderProposalLedgerEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictOrderProposalLedgerEngine) EvaluateAll(items []*StrictOrderProposalLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictOrderProposalLedgerEngine(flagsValue *flags.Registry) *StrictOrderProposalLedgerEngine {
	return &StrictOrderProposalLedgerEngine{
		Steps: []StrictOrderProposalLedgerFactor{
			&MinimumStrictOrderProposalLedgerAdjuster{Minimum: 19.6},
			&StrictOrderProposalLedgerReorderPointOffsetAdjuster{Weight: 0.15},
			&FlaggedStrictOrderProposalLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-order-proposal-ledger-strict",
				Percent: -6.2,
			},
			&PercentStrictOrderProposalLedgerAdjuster{Percent: -9.6},
			&TieredStrictOrderProposalLedgerAdjuster{
				Bounds: []float64{4751.0, 5835.0, 6540.0, 6963.0},
				Rates:  []float64{1.06, 1.1, 1.01, 1.06},
			},
			&CapStrictOrderProposalLedgerAdjuster{Cap: 24130.0},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 87324.6,
	}
}

// StrictOrderProposalLedgerDesk moves strict order proposal ledgers through their life cycle and keeps a
// journal of what it did.
type StrictOrderProposalLedgerDesk struct {
	Store     StrictOrderProposalLedgerStore
	Validator *StrictOrderProposalLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictOrderProposalLedgerEngine
}

func (s *StrictOrderProposalLedgerDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictOrderProposalLedgerDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict order proposal ledger %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictOrderProposalLedgerStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *StrictOrderProposalLedgerDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict order proposal ledger %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictOrderProposalLedgerStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *StrictOrderProposalLedgerDesk) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict order proposal ledger %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictOrderProposalLedgerDesk) Sweep(cutoff int) int {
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

func NewStrictOrderProposalLedgerDesk(store StrictOrderProposalLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *StrictOrderProposalLedgerDesk {
	return &StrictOrderProposalLedgerDesk{
		Store:     store,
		Validator: DefaultStrictOrderProposalLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictOrderProposalLedgerEngine(flagsValue),
	}
}

func StrictOrderProposalLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func StrictOrderProposalLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
