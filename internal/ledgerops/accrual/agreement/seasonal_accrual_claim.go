package agreement

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalAccrualClaimStatus where a seasonal accrual claim is in its life cycle.
type SeasonalAccrualClaimStatus string

const (
	SeasonalAccrualClaimStatusNew     SeasonalAccrualClaimStatus = "new"
	SeasonalAccrualClaimStatusQueued  SeasonalAccrualClaimStatus = "queued"
	SeasonalAccrualClaimStatusRunning SeasonalAccrualClaimStatus = "running"
	SeasonalAccrualClaimStatusDone    SeasonalAccrualClaimStatus = "done"
	SeasonalAccrualClaimStatusFailed  SeasonalAccrualClaimStatus = "failed"
)

// SeasonalAccrualClaim is the record of a seasonal accrual claim and its current status.
type SeasonalAccrualClaim struct {
	Code   string
	Label  string
	Name   string
	Active bool
	Rate   float64
	Status SeasonalAccrualClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalAccrualClaim) IsTerminal() bool {
	switch s.Status {
	case SeasonalAccrualClaimStatusFailed:
		return true
	}
	return false
}

func (s *SeasonalAccrualClaim) CanMoveTo(next SeasonalAccrualClaimStatus) bool {
	switch s.Status {
	case SeasonalAccrualClaimStatusNew:
		return next == SeasonalAccrualClaimStatusQueued
	case SeasonalAccrualClaimStatusQueued:
		return next == SeasonalAccrualClaimStatusRunning
	case SeasonalAccrualClaimStatusRunning:
		switch next {
		case SeasonalAccrualClaimStatusDone, SeasonalAccrualClaimStatusFailed:
			return true
		}
		return false
	case SeasonalAccrualClaimStatusDone:
		return next == SeasonalAccrualClaimStatusFailed
	}
	return false
}

func (s *SeasonalAccrualClaim) MoveTo(next SeasonalAccrualClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal accrual claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalAccrualClaim) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SeasonalAccrualClaim) MeasuredValue() float64 {
	return s.Rate
}

func (s *SeasonalAccrualClaim) Copy() *SeasonalAccrualClaim {
	return &SeasonalAccrualClaim{
		Code:   s.Code,
		Label:  s.Label,
		Name:   s.Name,
		Active: s.Active,
		Rate:   s.Rate,
		Status: s.Status,
	}
}

func (s *SeasonalAccrualClaim) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalAccrualClaim starts a seasonal accrual claim in status new.
func NewSeasonalAccrualClaim(code string, label string) *SeasonalAccrualClaim {
	return &SeasonalAccrualClaim{
		Code:   code,
		Label:  label,
		Name:   "",
		Active: false,
		Rate:   0.0,
		Status: SeasonalAccrualClaimStatusNew,
	}
}

// SeasonalAccrualClaimRule is a rule a seasonal accrual claim must pass. Check returns its problems, or none.
type SeasonalAccrualClaimRule interface {
	Check(item *SeasonalAccrualClaim) []string
}

type SeasonalAccrualClaimRequiredLabelRule struct {
	Message string
}

var _ SeasonalAccrualClaimRule = (*SeasonalAccrualClaimRequiredLabelRule)(nil)

func (s *SeasonalAccrualClaimRequiredLabelRule) Check(item *SeasonalAccrualClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalAccrualClaimCodePrefixRule struct {
	Prefix string
}

var _ SeasonalAccrualClaimRule = (*SeasonalAccrualClaimCodePrefixRule)(nil)

func (s *SeasonalAccrualClaimCodePrefixRule) Check(item *SeasonalAccrualClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalAccrualClaimLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalAccrualClaimRule = (*SeasonalAccrualClaimLabelLengthRule)(nil)

func (s *SeasonalAccrualClaimLabelLengthRule) Check(item *SeasonalAccrualClaim) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAccrualClaimRateRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalAccrualClaimRule = (*SeasonalAccrualClaimRateRangeRule)(nil)

func (s *SeasonalAccrualClaimRateRangeRule) Check(item *SeasonalAccrualClaim) []string {
	value := item.Rate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalAccrualClaimAllowedNameRule struct {
	Allowed []string
}

var _ SeasonalAccrualClaimRule = (*SeasonalAccrualClaimAllowedNameRule)(nil)

func (s *SeasonalAccrualClaimAllowedNameRule) Check(item *SeasonalAccrualClaim) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

// SeasonalAccrualClaimValidator runs every rule of a seasonal accrual claim.
type SeasonalAccrualClaimValidator struct {
	Rules []SeasonalAccrualClaimRule
}

func (s *SeasonalAccrualClaimValidator) Validate(item *SeasonalAccrualClaim) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalAccrualClaimValidator) RequireValid(item *SeasonalAccrualClaim) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalAccrualClaimValidator) ValidateAll(items []*SeasonalAccrualClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalAccrualClaimValidator() *SeasonalAccrualClaimValidator {
	return &SeasonalAccrualClaimValidator{
		Rules: []SeasonalAccrualClaimRule{
			&SeasonalAccrualClaimRequiredLabelRule{Message: "seasonal accrual claim needs this field"},
			&SeasonalAccrualClaimCodePrefixRule{Prefix: "OPS"},
			&SeasonalAccrualClaimLabelLengthRule{MaxLength: 120},
			&SeasonalAccrualClaimRateRangeRule{Min: 2.9, Max: 1823.2},
			&SeasonalAccrualClaimAllowedNameRule{Allowed: []string{"scheduled", "pending", "global"}},
		},
	}
}

// SeasonalAccrualClaimStore keeps seasonal accrual claims by code.
type SeasonalAccrualClaimStore interface {
	Find(code string) (*SeasonalAccrualClaim, bool)
	Save(item *SeasonalAccrualClaim)
	Remove(code string) bool
	List() []*SeasonalAccrualClaim
}

// MemorySeasonalAccrualClaimStore keeps records in memory, in the order they were first saved.
type MemorySeasonalAccrualClaimStore struct {
	Items map[string]*SeasonalAccrualClaim
	Order []string
}

var _ SeasonalAccrualClaimStore = (*MemorySeasonalAccrualClaimStore)(nil)

func (m *MemorySeasonalAccrualClaimStore) Find(code string) (*SeasonalAccrualClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalAccrualClaimStore) Save(item *SeasonalAccrualClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalAccrualClaimStore) Remove(code string) bool {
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

func (m *MemorySeasonalAccrualClaimStore) List() []*SeasonalAccrualClaim {
	out := []*SeasonalAccrualClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalAccrualClaimStore() SeasonalAccrualClaimStore {
	return &MemorySeasonalAccrualClaimStore{Items: map[string]*SeasonalAccrualClaim{}, Order: []string{}}
}

// CachedSeasonalAccrualClaimStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalAccrualClaimStore struct {
	Inner  SeasonalAccrualClaimStore
	Cache  *cache.TTLCache[*SeasonalAccrualClaim]
	Hits   int
	Misses int
}

var _ SeasonalAccrualClaimStore = (*CachedSeasonalAccrualClaimStore)(nil)

func (c *CachedSeasonalAccrualClaimStore) Find(code string) (*SeasonalAccrualClaim, bool) {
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

func (c *CachedSeasonalAccrualClaimStore) Save(item *SeasonalAccrualClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalAccrualClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalAccrualClaimStore) List() []*SeasonalAccrualClaim {
	return c.Inner.List()
}

func NewCachedSeasonalAccrualClaimStore(inner SeasonalAccrualClaimStore, ttl int, clockValue clock.Clock) SeasonalAccrualClaimStore {
	return &CachedSeasonalAccrualClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalAccrualClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalAccrualClaimQuery selects seasonal accrual claims. Empty fields match all.
type SeasonalAccrualClaimQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (s *SeasonalAccrualClaimQuery) Matches(item *SeasonalAccrualClaim) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Rate < s.MinRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalAccrualClaimQuery) Apply(items []*SeasonalAccrualClaim) []*SeasonalAccrualClaim {
	matched := collections.Filter(items, func(candidate *SeasonalAccrualClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalAccrualClaims(store SeasonalAccrualClaimStore, query *SeasonalAccrualClaimQuery) []*SeasonalAccrualClaim {
	return query.Apply(store.List())
}

// SeasonalAccrualClaimStep is one step of the seasonal accrual claim calculation.
type SeasonalAccrualClaimStep interface {
	Describe() string
	Adjust(item *SeasonalAccrualClaim, value float64) float64
}

type RoundingSeasonalAccrualClaimAdjuster struct {
	Step float64
}

var _ SeasonalAccrualClaimStep = (*RoundingSeasonalAccrualClaimAdjuster)(nil)

func (r *RoundingSeasonalAccrualClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalAccrualClaimAdjuster) Adjust(item *SeasonalAccrualClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentSeasonalAccrualClaimAdjuster struct {
	Percent float64
}

var _ SeasonalAccrualClaimStep = (*PercentSeasonalAccrualClaimAdjuster)(nil)

func (p *PercentSeasonalAccrualClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalAccrualClaimAdjuster) Adjust(item *SeasonalAccrualClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSeasonalAccrualClaimAdjuster struct {
	Cap float64
}

var _ SeasonalAccrualClaimStep = (*CapSeasonalAccrualClaimAdjuster)(nil)

func (c *CapSeasonalAccrualClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalAccrualClaimAdjuster) Adjust(item *SeasonalAccrualClaim, value float64) float64 {
	return min(value, c.Cap)
}

type LabelSeasonalAccrualClaimAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalAccrualClaimStep = (*LabelSeasonalAccrualClaimAdjuster)(nil)

func (l *LabelSeasonalAccrualClaimAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSeasonalAccrualClaimAdjuster) Adjust(item *SeasonalAccrualClaim, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumSeasonalAccrualClaimAdjuster struct {
	Minimum float64
}

var _ SeasonalAccrualClaimStep = (*MinimumSeasonalAccrualClaimAdjuster)(nil)

func (m *MinimumSeasonalAccrualClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalAccrualClaimAdjuster) Adjust(item *SeasonalAccrualClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSeasonalAccrualClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalAccrualClaimStep = (*TieredSeasonalAccrualClaimAdjuster)(nil)

func (tsaca *TieredSeasonalAccrualClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaca.Bounds))
}

func (tsaca *TieredSeasonalAccrualClaimAdjuster) Adjust(item *SeasonalAccrualClaim, value float64) float64 {
	for index := range len(tsaca.Bounds) {
		if value <= tsaca.Bounds[index] && index < len(tsaca.Rates) {
			return value * tsaca.Rates[index]
		}
	}
	return value
}

// SeasonalAccrualClaimEngine runs the seasonal accrual claim steps in order and keeps a trace of each.
type SeasonalAccrualClaimEngine struct {
	Steps   []SeasonalAccrualClaimStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalAccrualClaimEngine) Price(item *SeasonalAccrualClaim) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalAccrualClaimEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalAccrualClaimEngine) EvaluateAll(items []*SeasonalAccrualClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalAccrualClaimEngine() *SeasonalAccrualClaimEngine {
	return &SeasonalAccrualClaimEngine{
		Steps: []SeasonalAccrualClaimStep{
			&RoundingSeasonalAccrualClaimAdjuster{Step: 0.5},
			&PercentSeasonalAccrualClaimAdjuster{Percent: 9.3},
			&CapSeasonalAccrualClaimAdjuster{Cap: 27570.0},
			&LabelSeasonalAccrualClaimAdjuster{
				Factors: map[string]float64{"online": 1.18, "retail": 0.99, "north": 1.1},
			},
			&MinimumSeasonalAccrualClaimAdjuster{Minimum: 48.9},
			&TieredSeasonalAccrualClaimAdjuster{
				Bounds: []float64{4169.0, 9112.0, 9509.0, 9603.0},
				Rates:  []float64{1.06, 0.82, 1.04, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 93468.8,
	}
}

// SeasonalAccrualClaimWorkflow moves seasonal accrual claims through their life cycle and keeps a journal of
// what it did.
type SeasonalAccrualClaimWorkflow struct {
	Store     SeasonalAccrualClaimStore
	Validator *SeasonalAccrualClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalAccrualClaimEngine
}

func (s *SeasonalAccrualClaimWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalAccrualClaimWorkflow) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal accrual claim %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalAccrualClaimStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *SeasonalAccrualClaimWorkflow) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal accrual claim %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalAccrualClaimStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *SeasonalAccrualClaimWorkflow) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal accrual claim %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalAccrualClaimWorkflow) Audit(cutoff int) int {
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

func NewSeasonalAccrualClaimWorkflow(store SeasonalAccrualClaimStore, clockValue clock.Clock) *SeasonalAccrualClaimWorkflow {
	return &SeasonalAccrualClaimWorkflow{
		Store:     store,
		Validator: DefaultSeasonalAccrualClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalAccrualClaimEngine(),
	}
}

func SeasonalAccrualClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifySeasonalAccrualClaim names the band a seasonal accrual claim score falls in.
func ClassifySeasonalAccrualClaim(score float64) string {
	if score < 11.8 {
		return "high"
	}
	if score < 70.0 {
		return "watch"
	}
	if score < 87.4 {
		return "ok"
	}
	return "minimal"
}
