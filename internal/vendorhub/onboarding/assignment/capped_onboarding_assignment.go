// Package assignment holds the capped onboarding assignment records of vendorhub's onboarding work, and the
// rules, stores, and calculations around them.
package assignment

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

// CappedOnboardingAssignmentStatus where a capped onboarding assignment is in its life cycle.
type CappedOnboardingAssignmentStatus string

const (
	CappedOnboardingAssignmentStatusIdle     CappedOnboardingAssignmentStatus = "idle"
	CappedOnboardingAssignmentStatusWarming  CappedOnboardingAssignmentStatus = "warming"
	CappedOnboardingAssignmentStatusReady    CappedOnboardingAssignmentStatus = "ready"
	CappedOnboardingAssignmentStatusDraining CappedOnboardingAssignmentStatus = "draining"
	CappedOnboardingAssignmentStatusStopped  CappedOnboardingAssignmentStatus = "stopped"
)

// CappedOnboardingAssignment is one capped onboarding assignment, with what the planners need to act on it.
type CappedOnboardingAssignment struct {
	Code         string
	Label        string
	Source       string
	Visible      bool
	LeadTimeDays int
	Status       CappedOnboardingAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedOnboardingAssignment) IsTerminal() bool {
	switch c.Status {
	case CappedOnboardingAssignmentStatusStopped:
		return true
	}
	return false
}

func (c *CappedOnboardingAssignment) CanMoveTo(next CappedOnboardingAssignmentStatus) bool {
	switch c.Status {
	case CappedOnboardingAssignmentStatusIdle:
		return next == CappedOnboardingAssignmentStatusWarming || next == CappedOnboardingAssignmentStatusStopped
	case CappedOnboardingAssignmentStatusWarming:
		return next == CappedOnboardingAssignmentStatusStopped
	case CappedOnboardingAssignmentStatusReady:
		return next == CappedOnboardingAssignmentStatusStopped
	case CappedOnboardingAssignmentStatusDraining:
		switch next {
		case CappedOnboardingAssignmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CappedOnboardingAssignment) MoveTo(next CappedOnboardingAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped onboarding assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedOnboardingAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "capped onboarding assignment", c.Code)
}

func (c *CappedOnboardingAssignment) MeasuredValue() float64 {
	return float64(c.LeadTimeDays)
}

func (c *CappedOnboardingAssignment) Copy() *CappedOnboardingAssignment {
	return &CappedOnboardingAssignment{
		Code:         c.Code,
		Label:        c.Label,
		Source:       c.Source,
		Visible:      c.Visible,
		LeadTimeDays: c.LeadTimeDays,
		Status:       c.Status,
	}
}

func (c *CappedOnboardingAssignment) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCappedOnboardingAssignment starts a capped onboarding assignment in status idle.
func NewCappedOnboardingAssignment(code string, label string) *CappedOnboardingAssignment {
	return &CappedOnboardingAssignment{
		Code:         code,
		Label:        label,
		Source:       "",
		Visible:      false,
		LeadTimeDays: 0,
		Status:       CappedOnboardingAssignmentStatusIdle,
	}
}

// CappedOnboardingAssignmentRule is a rule a capped onboarding assignment must pass. Check returns its
// problems, or none.
type CappedOnboardingAssignmentRule interface {
	Check(item *CappedOnboardingAssignment) []string
}

type CappedOnboardingAssignmentSourceLengthRule struct {
	MaxLength int
}

var _ CappedOnboardingAssignmentRule = (*CappedOnboardingAssignmentSourceLengthRule)(nil)

func (c *CappedOnboardingAssignmentSourceLengthRule) Check(item *CappedOnboardingAssignment) []string {
	size := len(item.Source)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedOnboardingAssignmentVisibleGuardRule struct {
	Limit int
}

var _ CappedOnboardingAssignmentRule = (*CappedOnboardingAssignmentVisibleGuardRule)(nil)

func (c *CappedOnboardingAssignmentVisibleGuardRule) Check(item *CappedOnboardingAssignment) []string {
	if item.Visible && item.LeadTimeDays > c.Limit {
		return []string{fmt.Sprintf("lead time days %v exceeds %v while visible", item.LeadTimeDays, c.Limit)}
	}
	return []string{}
}

type CappedOnboardingAssignmentCodePrefixRule struct {
	Prefix string
}

var _ CappedOnboardingAssignmentRule = (*CappedOnboardingAssignmentCodePrefixRule)(nil)

func (c *CappedOnboardingAssignmentCodePrefixRule) Check(item *CappedOnboardingAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedOnboardingAssignmentLabelLengthRule struct {
	MaxLength int
}

var _ CappedOnboardingAssignmentRule = (*CappedOnboardingAssignmentLabelLengthRule)(nil)

func (c *CappedOnboardingAssignmentLabelLengthRule) Check(item *CappedOnboardingAssignment) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedOnboardingAssignmentLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ CappedOnboardingAssignmentRule = (*CappedOnboardingAssignmentLeadTimeDaysRangeRule)(nil)

func (c *CappedOnboardingAssignmentLeadTimeDaysRangeRule) Check(item *CappedOnboardingAssignment) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, c.Max))
	}
	return problems
}

// CappedOnboardingAssignmentValidator runs every rule of a capped onboarding assignment.
type CappedOnboardingAssignmentValidator struct {
	Rules []CappedOnboardingAssignmentRule
}

func (c *CappedOnboardingAssignmentValidator) Validate(item *CappedOnboardingAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedOnboardingAssignmentValidator) RequireValid(item *CappedOnboardingAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedOnboardingAssignmentValidator) ValidateAll(items []*CappedOnboardingAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedOnboardingAssignmentValidator() *CappedOnboardingAssignmentValidator {
	return &CappedOnboardingAssignmentValidator{
		Rules: []CappedOnboardingAssignmentRule{
			&CappedOnboardingAssignmentSourceLengthRule{MaxLength: 255},
			&CappedOnboardingAssignmentVisibleGuardRule{Limit: 32},
			&CappedOnboardingAssignmentCodePrefixRule{Prefix: "ACM"},
			&CappedOnboardingAssignmentLabelLengthRule{MaxLength: 32},
			&CappedOnboardingAssignmentLeadTimeDaysRangeRule{Min: 80, Max: 1000},
		},
	}
}

// CappedOnboardingAssignmentStore keeps capped onboarding assignments by code.
type CappedOnboardingAssignmentStore interface {
	Find(code string) (*CappedOnboardingAssignment, bool)
	Save(item *CappedOnboardingAssignment)
	Remove(code string) bool
	List() []*CappedOnboardingAssignment
}

// MemoryCappedOnboardingAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryCappedOnboardingAssignmentStore struct {
	Items map[string]*CappedOnboardingAssignment
	Order []string
}

var _ CappedOnboardingAssignmentStore = (*MemoryCappedOnboardingAssignmentStore)(nil)

func (m *MemoryCappedOnboardingAssignmentStore) Find(code string) (*CappedOnboardingAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedOnboardingAssignmentStore) Save(item *CappedOnboardingAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedOnboardingAssignmentStore) Remove(code string) bool {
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

func (m *MemoryCappedOnboardingAssignmentStore) List() []*CappedOnboardingAssignment {
	out := []*CappedOnboardingAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedOnboardingAssignmentStore() CappedOnboardingAssignmentStore {
	return &MemoryCappedOnboardingAssignmentStore{
		Items: map[string]*CappedOnboardingAssignment{},
		Order: []string{},
	}
}

// CachedCappedOnboardingAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedCappedOnboardingAssignmentStore struct {
	Inner  CappedOnboardingAssignmentStore
	Cache  *cache.TTLCache[*CappedOnboardingAssignment]
	Hits   int
	Misses int
}

var _ CappedOnboardingAssignmentStore = (*CachedCappedOnboardingAssignmentStore)(nil)

func (c *CachedCappedOnboardingAssignmentStore) Find(code string) (*CappedOnboardingAssignment, bool) {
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

func (c *CachedCappedOnboardingAssignmentStore) Save(item *CappedOnboardingAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedOnboardingAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedOnboardingAssignmentStore) List() []*CappedOnboardingAssignment {
	return c.Inner.List()
}

func NewCachedCappedOnboardingAssignmentStore(inner CappedOnboardingAssignmentStore, ttl int, clockValue clock.Clock) CappedOnboardingAssignmentStore {
	return &CachedCappedOnboardingAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedOnboardingAssignment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedOnboardingAssignmentQuery selects capped onboarding assignments. Empty fields match all.
type CappedOnboardingAssignmentQuery struct {
	Source          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *CappedOnboardingAssignmentQuery) Matches(item *CappedOnboardingAssignment) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedOnboardingAssignmentQuery) Apply(items []*CappedOnboardingAssignment) []*CappedOnboardingAssignment {
	matched := collections.Filter(items, func(candidate *CappedOnboardingAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedOnboardingAssignments(store CappedOnboardingAssignmentStore, query *CappedOnboardingAssignmentQuery) []*CappedOnboardingAssignment {
	return query.Apply(store.List())
}

// CappedOnboardingAssignmentStep is one step of the capped onboarding assignment calculation.
type CappedOnboardingAssignmentStep interface {
	Describe() string
	Adjust(item *CappedOnboardingAssignment, value float64) float64
}

type FlaggedCappedOnboardingAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedOnboardingAssignmentStep = (*FlaggedCappedOnboardingAssignmentAdjuster)(nil)

func (f *FlaggedCappedOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedOnboardingAssignmentAdjuster) Adjust(item *CappedOnboardingAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCappedOnboardingAssignmentAdjuster struct {
	Minimum float64
}

var _ CappedOnboardingAssignmentStep = (*MinimumCappedOnboardingAssignmentAdjuster)(nil)

func (m *MinimumCappedOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedOnboardingAssignmentAdjuster) Adjust(item *CappedOnboardingAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceCappedOnboardingAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ CappedOnboardingAssignmentStep = (*SourceCappedOnboardingAssignmentAdjuster)(nil)

func (s *SourceCappedOnboardingAssignmentAdjuster) Describe() string {
	return "by source"
}

func (s *SourceCappedOnboardingAssignmentAdjuster) Adjust(item *CappedOnboardingAssignment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCappedOnboardingAssignmentAdjuster struct {
	Cap float64
}

var _ CappedOnboardingAssignmentStep = (*CapCappedOnboardingAssignmentAdjuster)(nil)

func (c *CapCappedOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedOnboardingAssignmentAdjuster) Adjust(item *CappedOnboardingAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCappedOnboardingAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedOnboardingAssignmentStep = (*TieredCappedOnboardingAssignmentAdjuster)(nil)

func (tcoaa *TieredCappedOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcoaa.Bounds))
}

func (tcoaa *TieredCappedOnboardingAssignmentAdjuster) Adjust(item *CappedOnboardingAssignment, value float64) float64 {
	for index := range len(tcoaa.Bounds) {
		if value <= tcoaa.Bounds[index] && index < len(tcoaa.Rates) {
			return value * tcoaa.Rates[index]
		}
	}
	return value
}

// CappedOnboardingAssignmentEngine runs the capped onboarding assignment steps in order and keeps a trace of
// each.
type CappedOnboardingAssignmentEngine struct {
	Steps   []CappedOnboardingAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedOnboardingAssignmentEngine) Evaluate(item *CappedOnboardingAssignment) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedOnboardingAssignmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedOnboardingAssignmentEngine) EvaluateAll(items []*CappedOnboardingAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedOnboardingAssignmentEngine(flagsValue *flags.Registry) *CappedOnboardingAssignmentEngine {
	return &CappedOnboardingAssignmentEngine{
		Steps: []CappedOnboardingAssignmentStep{
			&FlaggedCappedOnboardingAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-onboarding-assignment-strict",
				Percent: 0.9,
			},
			&MinimumCappedOnboardingAssignmentAdjuster{Minimum: 15.7},
			&SourceCappedOnboardingAssignmentAdjuster{Factors: map[string]float64{"retail": 1.22}},
			&CapCappedOnboardingAssignmentAdjuster{Cap: 42483.0},
			&TieredCappedOnboardingAssignmentAdjuster{
				Bounds: []float64{2697.0, 3723.0},
				Rates:  []float64{1.11, 0.84},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 36248.9,
	}
}

// CappedOnboardingAssignmentWorkflow moves capped onboarding assignments through their life cycle and keeps a
// journal of what it did.
type CappedOnboardingAssignmentWorkflow struct {
	Store     CappedOnboardingAssignmentStore
	Validator *CappedOnboardingAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedOnboardingAssignmentEngine
}

func (c *CappedOnboardingAssignmentWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedOnboardingAssignmentWorkflow) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped onboarding assignment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedOnboardingAssignmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *CappedOnboardingAssignmentWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped onboarding assignment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedOnboardingAssignmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *CappedOnboardingAssignmentWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped onboarding assignment %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedOnboardingAssignmentWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedOnboardingAssignmentWorkflow(store CappedOnboardingAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedOnboardingAssignmentWorkflow {
	return &CappedOnboardingAssignmentWorkflow{
		Store:     store,
		Validator: DefaultCappedOnboardingAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedOnboardingAssignmentEngine(flagsValue),
	}
}

func CappedOnboardingAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func CappedOnboardingAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeCappedOnboardingAssignmentCode puts a capped onboarding assignment code in its canonical COA-
// form.
func NormalizeCappedOnboardingAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "COA-") {
		return clean
	}
	return fmt.Sprintf("COA-%v", strings.ReplaceAll(clean, " ", "-"))
}
