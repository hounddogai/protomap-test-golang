package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementClaimStatus where a settlement claim is in its life cycle.
type SettlementClaimStatus string

const (
	SettlementClaimStatusIdle     SettlementClaimStatus = "idle"
	SettlementClaimStatusWarming  SettlementClaimStatus = "warming"
	SettlementClaimStatusReady    SettlementClaimStatus = "ready"
	SettlementClaimStatusDraining SettlementClaimStatus = "draining"
	SettlementClaimStatusStopped  SettlementClaimStatus = "stopped"
)

// SettlementClaim is the record of a settlement claim and its current status.
type SettlementClaim struct {
	Code        string
	Label       string
	Weight      float64
	Timezone    string
	Description string
	Locale      string
	Visible     bool
	Status      SettlementClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementClaim) IsTerminal() bool {
	switch s.Status {
	case SettlementClaimStatusStopped:
		return true
	}
	return false
}

func (s *SettlementClaim) CanMoveTo(next SettlementClaimStatus) bool {
	switch s.Status {
	case SettlementClaimStatusIdle:
		return next == SettlementClaimStatusReady
	case SettlementClaimStatusWarming:
		return next == SettlementClaimStatusReady
	case SettlementClaimStatusReady:
		return next == SettlementClaimStatusDraining || next == SettlementClaimStatusStopped
	case SettlementClaimStatusDraining:
		return next == SettlementClaimStatusStopped
	}
	return false
}

func (s *SettlementClaim) MoveTo(next SettlementClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementClaim) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "settlement claim", s.Code)
}

func (s *SettlementClaim) MeasuredValue() float64 {
	return s.Weight
}

func (s *SettlementClaim) Copy() *SettlementClaim {
	return &SettlementClaim{
		Code:        s.Code,
		Label:       s.Label,
		Weight:      s.Weight,
		Timezone:    s.Timezone,
		Description: s.Description,
		Locale:      s.Locale,
		Visible:     s.Visible,
		Status:      s.Status,
	}
}

func (s *SettlementClaim) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSettlementClaim starts a settlement claim in status idle.
func NewSettlementClaim(code string, label string) *SettlementClaim {
	return &SettlementClaim{
		Code:        code,
		Label:       label,
		Weight:      0.0,
		Timezone:    "",
		Description: "",
		Locale:      "",
		Visible:     false,
		Status:      SettlementClaimStatusIdle,
	}
}

// SettlementClaimRule is a rule a settlement claim must pass. Check returns its problems, or none.
type SettlementClaimRule interface {
	Check(item *SettlementClaim) []string
}

type SettlementClaimWeightRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementClaimRule = (*SettlementClaimWeightRangeRule)(nil)

func (s *SettlementClaimWeightRangeRule) Check(item *SettlementClaim) []string {
	value := item.Weight
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementClaimLabelLengthRule struct {
	MaxLength int
}

var _ SettlementClaimRule = (*SettlementClaimLabelLengthRule)(nil)

func (s *SettlementClaimLabelLengthRule) Check(item *SettlementClaim) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementClaimTimezoneLengthRule struct {
	MaxLength int
}

var _ SettlementClaimRule = (*SettlementClaimTimezoneLengthRule)(nil)

func (s *SettlementClaimTimezoneLengthRule) Check(item *SettlementClaim) []string {
	size := len(item.Timezone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementClaimRequiredTimezoneRule struct {
	Message string
}

var _ SettlementClaimRule = (*SettlementClaimRequiredTimezoneRule)(nil)

func (s *SettlementClaimRequiredTimezoneRule) Check(item *SettlementClaim) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementClaimValidator runs every rule of a settlement claim.
type SettlementClaimValidator struct {
	Rules []SettlementClaimRule
}

func (s *SettlementClaimValidator) Validate(item *SettlementClaim) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementClaimValidator) RequireValid(item *SettlementClaim) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementClaimValidator) ValidateAll(items []*SettlementClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementClaimValidator() *SettlementClaimValidator {
	return &SettlementClaimValidator{
		Rules: []SettlementClaimRule{
			&SettlementClaimWeightRangeRule{Min: 3.4, Max: 211.6},
			&SettlementClaimLabelLengthRule{MaxLength: 120},
			&SettlementClaimTimezoneLengthRule{MaxLength: 80},
			&SettlementClaimRequiredTimezoneRule{Message: "settlement claim needs an entry"},
		},
	}
}

// SettlementClaimStore keeps settlement claims by code.
type SettlementClaimStore interface {
	Find(code string) (*SettlementClaim, bool)
	Save(item *SettlementClaim)
	Remove(code string) bool
	List() []*SettlementClaim
}

// MemorySettlementClaimStore keeps records in memory, in the order they were first saved.
type MemorySettlementClaimStore struct {
	Items map[string]*SettlementClaim
	Order []string
}

var _ SettlementClaimStore = (*MemorySettlementClaimStore)(nil)

func (m *MemorySettlementClaimStore) Find(code string) (*SettlementClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementClaimStore) Save(item *SettlementClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementClaimStore) Remove(code string) bool {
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

func (m *MemorySettlementClaimStore) List() []*SettlementClaim {
	out := []*SettlementClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementClaimStore() SettlementClaimStore {
	return &MemorySettlementClaimStore{Items: map[string]*SettlementClaim{}, Order: []string{}}
}

// CachedSettlementClaimStore serves reads from a short-lived cache in front of another store.
type CachedSettlementClaimStore struct {
	Inner  SettlementClaimStore
	Cache  *cache.TTLCache[*SettlementClaim]
	Hits   int
	Misses int
}

var _ SettlementClaimStore = (*CachedSettlementClaimStore)(nil)

func (c *CachedSettlementClaimStore) Find(code string) (*SettlementClaim, bool) {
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

func (c *CachedSettlementClaimStore) Save(item *SettlementClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementClaimStore) List() []*SettlementClaim {
	return c.Inner.List()
}

func NewCachedSettlementClaimStore(inner SettlementClaimStore, ttl int, clockValue clock.Clock) SettlementClaimStore {
	return &CachedSettlementClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementClaimQuery selects settlement claims. Empty fields match all.
type SettlementClaimQuery struct {
	Locale    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *SettlementClaimQuery) Matches(item *SettlementClaim) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementClaimQuery) Apply(items []*SettlementClaim) []*SettlementClaim {
	matched := collections.Filter(items, func(candidate *SettlementClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementClaims(store SettlementClaimStore, query *SettlementClaimQuery) []*SettlementClaim {
	return query.Apply(store.List())
}

// SettlementClaimAdjuster is one step of the settlement claim calculation.
type SettlementClaimAdjuster interface {
	Describe() string
	Adjust(item *SettlementClaim, value float64) float64
}

type SettlementClaimWeightOffsetAdjuster struct {
	Weight float64
}

var _ SettlementClaimAdjuster = (*SettlementClaimWeightOffsetAdjuster)(nil)

func (s *SettlementClaimWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", s.Weight)
}

func (s *SettlementClaimWeightOffsetAdjuster) Adjust(item *SettlementClaim, value float64) float64 {
	return value + item.Weight*s.Weight
}

type FlaggedSettlementClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementClaimAdjuster = (*FlaggedSettlementClaimAdjuster)(nil)

func (f *FlaggedSettlementClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementClaimAdjuster) Adjust(item *SettlementClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSettlementClaimAdjuster struct {
	Cap float64
}

var _ SettlementClaimAdjuster = (*CapSettlementClaimAdjuster)(nil)

func (c *CapSettlementClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementClaimAdjuster) Adjust(item *SettlementClaim, value float64) float64 {
	return min(value, c.Cap)
}

// SettlementClaimEngine runs the settlement claim steps in order and keeps a trace of each.
type SettlementClaimEngine struct {
	Steps   []SettlementClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementClaimEngine) Price(item *SettlementClaim) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SettlementClaimEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementClaimEngine) EvaluateAll(items []*SettlementClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSettlementClaimEngine(flagsValue *flags.Registry) *SettlementClaimEngine {
	return &SettlementClaimEngine{
		Steps: []SettlementClaimAdjuster{
			&SettlementClaimWeightOffsetAdjuster{Weight: 1.11},
			&FlaggedSettlementClaimAdjuster{Flags: flagsValue, Flag: "settlement-claim-fallback", Percent: -7.6},
			&CapSettlementClaimAdjuster{Cap: 49316.0},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 78574.8,
	}
}

// SettlementClaimManager moves settlement claims through their life cycle and keeps a journal of what it did.
type SettlementClaimManager struct {
	Store     SettlementClaimStore
	Validator *SettlementClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementClaimEngine
}

func (s *SettlementClaimManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementClaimManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement claim %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementClaimStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *SettlementClaimManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement claim %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementClaimStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *SettlementClaimManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement claim %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementClaimManager) ReviewStale(cutoff int) int {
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

func NewSettlementClaimManager(store SettlementClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *SettlementClaimManager {
	return &SettlementClaimManager{
		Store:     store,
		Validator: DefaultSettlementClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementClaimEngine(flagsValue),
	}
}

// ClassifySettlementClaim names the band a settlement claim score falls in.
func ClassifySettlementClaim(score float64) string {
	if score < 32.8 {
		return "high"
	}
	if score < 40.9 {
		return "elevated"
	}
	if score < 46.4 {
		return "critical"
	}
	return "watch"
}

func MergeSettlementClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeSettlementClaimCode puts a settlement claim code in its canonical SC- form.
func NormalizeSettlementClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SC-") {
		return clean
	}
	return fmt.Sprintf("SC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeSettlementClaim runs the default retry policy against a probe that succeeds late.
func ProbeSettlementClaim() int {
	policy := retry.DefaultPolicy("settlement-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
