// Package bundle holds the strict order proposal bundle records of replenishment's order proposal work, and
// the rules, stores, and calculations around them.
package bundle

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictOrderProposalBundleStatus where a strict order proposal bundle is in its life cycle.
type StrictOrderProposalBundleStatus string

const (
	StrictOrderProposalBundleStatusPlanned    StrictOrderProposalBundleStatus = "planned"
	StrictOrderProposalBundleStatusScheduled  StrictOrderProposalBundleStatus = "scheduled"
	StrictOrderProposalBundleStatusInProgress StrictOrderProposalBundleStatus = "in_progress"
	StrictOrderProposalBundleStatusCompleted  StrictOrderProposalBundleStatus = "completed"
	StrictOrderProposalBundleStatusCancelled  StrictOrderProposalBundleStatus = "cancelled"
)

// StrictOrderProposalBundle is the record of a strict order proposal bundle and its current status.
type StrictOrderProposalBundle struct {
	Code      string
	Label     string
	BatchSize int
	Priority  int
	Amount    float64
	Category  string
	Ratio     float64
	Region    string
	Status    StrictOrderProposalBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictOrderProposalBundle) IsTerminal() bool {
	switch s.Status {
	case StrictOrderProposalBundleStatusCancelled:
		return true
	}
	return false
}

func (s *StrictOrderProposalBundle) CanMoveTo(next StrictOrderProposalBundleStatus) bool {
	switch s.Status {
	case StrictOrderProposalBundleStatusPlanned:
		return next == StrictOrderProposalBundleStatusScheduled || next == StrictOrderProposalBundleStatusInProgress
	case StrictOrderProposalBundleStatusScheduled:
		switch next {
		case StrictOrderProposalBundleStatusCancelled:
			return true
		}
		return false
	case StrictOrderProposalBundleStatusInProgress:
		return next == StrictOrderProposalBundleStatusCompleted || next == StrictOrderProposalBundleStatusCancelled
	case StrictOrderProposalBundleStatusCompleted:
		return next == StrictOrderProposalBundleStatusCancelled
	}
	return false
}

func (s *StrictOrderProposalBundle) MoveTo(next StrictOrderProposalBundleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict order proposal bundle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictOrderProposalBundle) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *StrictOrderProposalBundle) WeightedExposure() float64 {
	return math.Round((float64(s.BatchSize)+s.Ratio)*100) / 100
}

func (s *StrictOrderProposalBundle) Copy() *StrictOrderProposalBundle {
	return &StrictOrderProposalBundle{
		Code:      s.Code,
		Label:     s.Label,
		BatchSize: s.BatchSize,
		Priority:  s.Priority,
		Amount:    s.Amount,
		Category:  s.Category,
		Ratio:     s.Ratio,
		Region:    s.Region,
		Status:    s.Status,
	}
}

func (s *StrictOrderProposalBundle) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStrictOrderProposalBundle starts a strict order proposal bundle in status planned.
func NewStrictOrderProposalBundle(code string, label string) *StrictOrderProposalBundle {
	return &StrictOrderProposalBundle{
		Code:      code,
		Label:     label,
		BatchSize: 0,
		Priority:  0,
		Amount:    0.0,
		Category:  "",
		Ratio:     0.0,
		Region:    "",
		Status:    StrictOrderProposalBundleStatusPlanned,
	}
}

// StrictOrderProposalBundleRule is a rule a strict order proposal bundle must pass. Check returns its
// problems, or none.
type StrictOrderProposalBundleRule interface {
	Check(item *StrictOrderProposalBundle) []string
}

type StrictOrderProposalBundleLabelLengthRule struct {
	MaxLength int
}

var _ StrictOrderProposalBundleRule = (*StrictOrderProposalBundleLabelLengthRule)(nil)

func (s *StrictOrderProposalBundleLabelLengthRule) Check(item *StrictOrderProposalBundle) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictOrderProposalBundleCodeLengthRule struct {
	MaxLength int
}

var _ StrictOrderProposalBundleRule = (*StrictOrderProposalBundleCodeLengthRule)(nil)

func (s *StrictOrderProposalBundleCodeLengthRule) Check(item *StrictOrderProposalBundle) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictOrderProposalBundleRequiredCategoryRule struct {
	Message string
}

var _ StrictOrderProposalBundleRule = (*StrictOrderProposalBundleRequiredCategoryRule)(nil)

func (s *StrictOrderProposalBundleRequiredCategoryRule) Check(item *StrictOrderProposalBundle) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictOrderProposalBundleAllowedCodeRule struct {
	Allowed []string
}

var _ StrictOrderProposalBundleRule = (*StrictOrderProposalBundleAllowedCodeRule)(nil)

func (s *StrictOrderProposalBundleAllowedCodeRule) Check(item *StrictOrderProposalBundle) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

// StrictOrderProposalBundleValidator runs every rule of a strict order proposal bundle.
type StrictOrderProposalBundleValidator struct {
	Rules []StrictOrderProposalBundleRule
}

func (s *StrictOrderProposalBundleValidator) Validate(item *StrictOrderProposalBundle) []string {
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

func (s *StrictOrderProposalBundleValidator) RequireValid(item *StrictOrderProposalBundle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictOrderProposalBundleValidator) ValidateAll(items []*StrictOrderProposalBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictOrderProposalBundleValidator() *StrictOrderProposalBundleValidator {
	return &StrictOrderProposalBundleValidator{
		Rules: []StrictOrderProposalBundleRule{
			&StrictOrderProposalBundleLabelLengthRule{MaxLength: 255},
			&StrictOrderProposalBundleCodeLengthRule{MaxLength: 64},
			&StrictOrderProposalBundleRequiredCategoryRule{
				Message: "strict order proposal bundle needs an entry",
			},
			&StrictOrderProposalBundleAllowedCodeRule{Allowed: []string{"strict"}},
		},
	}
}

// StrictOrderProposalBundleStore keeps strict order proposal bundles by code.
type StrictOrderProposalBundleStore interface {
	Find(code string) (*StrictOrderProposalBundle, bool)
	Save(item *StrictOrderProposalBundle)
	Remove(code string) bool
	List() []*StrictOrderProposalBundle
}

// MemoryStrictOrderProposalBundleStore keeps records in memory, in the order they were first saved.
type MemoryStrictOrderProposalBundleStore struct {
	Items map[string]*StrictOrderProposalBundle
	Order []string
}

var _ StrictOrderProposalBundleStore = (*MemoryStrictOrderProposalBundleStore)(nil)

func (m *MemoryStrictOrderProposalBundleStore) Find(code string) (*StrictOrderProposalBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictOrderProposalBundleStore) Save(item *StrictOrderProposalBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictOrderProposalBundleStore) Remove(code string) bool {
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

func (m *MemoryStrictOrderProposalBundleStore) List() []*StrictOrderProposalBundle {
	out := []*StrictOrderProposalBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictOrderProposalBundleStore() StrictOrderProposalBundleStore {
	return &MemoryStrictOrderProposalBundleStore{
		Items: map[string]*StrictOrderProposalBundle{},
		Order: []string{},
	}
}

// CachedStrictOrderProposalBundleStore serves reads from a short-lived cache in front of another store.
type CachedStrictOrderProposalBundleStore struct {
	Inner  StrictOrderProposalBundleStore
	Cache  *cache.TTLCache[*StrictOrderProposalBundle]
	Hits   int
	Misses int
}

var _ StrictOrderProposalBundleStore = (*CachedStrictOrderProposalBundleStore)(nil)

func (c *CachedStrictOrderProposalBundleStore) Find(code string) (*StrictOrderProposalBundle, bool) {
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

func (c *CachedStrictOrderProposalBundleStore) Save(item *StrictOrderProposalBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictOrderProposalBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictOrderProposalBundleStore) List() []*StrictOrderProposalBundle {
	return c.Inner.List()
}

func NewCachedStrictOrderProposalBundleStore(inner StrictOrderProposalBundleStore, ttl int, clockValue clock.Clock) StrictOrderProposalBundleStore {
	return &CachedStrictOrderProposalBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictOrderProposalBundle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictOrderProposalBundleQuery selects strict order proposal bundles. Empty fields match all.
type StrictOrderProposalBundleQuery struct {
	Category     string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *StrictOrderProposalBundleQuery) Matches(item *StrictOrderProposalBundle) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictOrderProposalBundleQuery) Apply(items []*StrictOrderProposalBundle) []*StrictOrderProposalBundle {
	matched := collections.Filter(items, func(candidate *StrictOrderProposalBundle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictOrderProposalBundles(store StrictOrderProposalBundleStore, query *StrictOrderProposalBundleQuery) []*StrictOrderProposalBundle {
	return query.Apply(store.List())
}

// StrictOrderProposalBundleModifier is one step of the strict order proposal bundle calculation.
type StrictOrderProposalBundleModifier interface {
	Describe() string
	Adjust(item *StrictOrderProposalBundle, value float64) float64
}

type StrictOrderProposalBundleAmountOffsetAdjuster struct {
	Weight float64
}

var _ StrictOrderProposalBundleModifier = (*StrictOrderProposalBundleAmountOffsetAdjuster)(nil)

func (s *StrictOrderProposalBundleAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", s.Weight)
}

func (s *StrictOrderProposalBundleAmountOffsetAdjuster) Adjust(item *StrictOrderProposalBundle, value float64) float64 {
	return value + item.Amount*s.Weight
}

type MinimumStrictOrderProposalBundleAdjuster struct {
	Minimum float64
}

var _ StrictOrderProposalBundleModifier = (*MinimumStrictOrderProposalBundleAdjuster)(nil)

func (m *MinimumStrictOrderProposalBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictOrderProposalBundleAdjuster) Adjust(item *StrictOrderProposalBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredStrictOrderProposalBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictOrderProposalBundleModifier = (*TieredStrictOrderProposalBundleAdjuster)(nil)

func (tsopba *TieredStrictOrderProposalBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsopba.Bounds))
}

func (tsopba *TieredStrictOrderProposalBundleAdjuster) Adjust(item *StrictOrderProposalBundle, value float64) float64 {
	for index := range len(tsopba.Bounds) {
		if value <= tsopba.Bounds[index] && index < len(tsopba.Rates) {
			return value * tsopba.Rates[index]
		}
	}
	return value
}

type CategoryStrictOrderProposalBundleAdjuster struct {
	Factors map[string]float64
}

var _ StrictOrderProposalBundleModifier = (*CategoryStrictOrderProposalBundleAdjuster)(nil)

func (c *CategoryStrictOrderProposalBundleAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryStrictOrderProposalBundleAdjuster) Adjust(item *StrictOrderProposalBundle, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStrictOrderProposalBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictOrderProposalBundleModifier = (*FlaggedStrictOrderProposalBundleAdjuster)(nil)

func (f *FlaggedStrictOrderProposalBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictOrderProposalBundleAdjuster) Adjust(item *StrictOrderProposalBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingStrictOrderProposalBundleAdjuster struct {
	Step float64
}

var _ StrictOrderProposalBundleModifier = (*RoundingStrictOrderProposalBundleAdjuster)(nil)

func (r *RoundingStrictOrderProposalBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictOrderProposalBundleAdjuster) Adjust(item *StrictOrderProposalBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// StrictOrderProposalBundleEngine runs the strict order proposal bundle steps in order and keeps a trace of
// each.
type StrictOrderProposalBundleEngine struct {
	Steps   []StrictOrderProposalBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictOrderProposalBundleEngine) Evaluate(item *StrictOrderProposalBundle) float64 {
	current := item.WeightedExposure()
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

func (s *StrictOrderProposalBundleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictOrderProposalBundleEngine) EvaluateAll(items []*StrictOrderProposalBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictOrderProposalBundleEngine(flagsValue *flags.Registry) *StrictOrderProposalBundleEngine {
	return &StrictOrderProposalBundleEngine{
		Steps: []StrictOrderProposalBundleModifier{
			&StrictOrderProposalBundleAmountOffsetAdjuster{Weight: 1.58},
			&MinimumStrictOrderProposalBundleAdjuster{Minimum: 2.6},
			&TieredStrictOrderProposalBundleAdjuster{
				Bounds: []float64{2403.0, 9957.0},
				Rates:  []float64{1.05, 0.81},
			},
			&CategoryStrictOrderProposalBundleAdjuster{Factors: map[string]float64{"central": 1.21}},
			&FlaggedStrictOrderProposalBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-order-proposal-bundle-capped",
				Percent: 1.5,
			},
			&RoundingStrictOrderProposalBundleAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 17820.4,
	}
}

// StrictOrderProposalBundleManager moves strict order proposal bundles through their life cycle and keeps a
// journal of what it did.
type StrictOrderProposalBundleManager struct {
	Store     StrictOrderProposalBundleStore
	Validator *StrictOrderProposalBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictOrderProposalBundleEngine
}

func (s *StrictOrderProposalBundleManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictOrderProposalBundleManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict order proposal bundle %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictOrderProposalBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *StrictOrderProposalBundleManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict order proposal bundle %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictOrderProposalBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *StrictOrderProposalBundleManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict order proposal bundle %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictOrderProposalBundleManager) Audit(cutoff int) int {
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

func NewStrictOrderProposalBundleManager(store StrictOrderProposalBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *StrictOrderProposalBundleManager {
	return &StrictOrderProposalBundleManager{
		Store:     store,
		Validator: DefaultStrictOrderProposalBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictOrderProposalBundleEngine(flagsValue),
	}
}

// StrictOrderProposalBundleBudgetFit counts how many amounts fit in a budget of 10549.0, in order.
func StrictOrderProposalBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 10549.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyStrictOrderProposalBundle names the band a strict order proposal bundle score falls in.
func ClassifyStrictOrderProposalBundle(score float64) string {
	if score < 19.0 {
		return "low"
	}
	if score < 64.1 {
		return "elevated"
	}
	return "watch"
}
