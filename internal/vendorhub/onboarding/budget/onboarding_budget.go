// Package budget holds the onboarding budget records of vendorhub's onboarding work, and the rules, stores,
// and calculations around them.
package budget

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

// OnboardingBudgetStatus where a onboarding budget is in its life cycle.
type OnboardingBudgetStatus string

const (
	OnboardingBudgetStatusNew     OnboardingBudgetStatus = "new"
	OnboardingBudgetStatusQueued  OnboardingBudgetStatus = "queued"
	OnboardingBudgetStatusRunning OnboardingBudgetStatus = "running"
	OnboardingBudgetStatusDone    OnboardingBudgetStatus = "done"
	OnboardingBudgetStatusFailed  OnboardingBudgetStatus = "failed"
)

// OnboardingBudget is a onboarding budget as the onboarding team keeps it.
type OnboardingBudget struct {
	Code        string
	Name        string
	EndsAt      int
	Description string
	Priority    int
	Margin      float64
	Threshold   float64
	Country     string
	Status      OnboardingBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingBudget) IsTerminal() bool {
	switch o.Status {
	case OnboardingBudgetStatusFailed:
		return true
	}
	return false
}

func (o *OnboardingBudget) CanMoveTo(next OnboardingBudgetStatus) bool {
	switch o.Status {
	case OnboardingBudgetStatusNew:
		switch next {
		case OnboardingBudgetStatusQueued, OnboardingBudgetStatusDone:
			return true
		}
		return false
	case OnboardingBudgetStatusQueued:
		switch next {
		case OnboardingBudgetStatusRunning, OnboardingBudgetStatusFailed:
			return true
		}
		return false
	case OnboardingBudgetStatusRunning:
		switch next {
		case OnboardingBudgetStatusDone, OnboardingBudgetStatusFailed:
			return true
		}
		return false
	case OnboardingBudgetStatusDone:
		return next == OnboardingBudgetStatusFailed
	}
	return false
}

func (o *OnboardingBudget) MoveTo(next OnboardingBudgetStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding budget %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.EndsAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingBudget) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OnboardingBudget) NetVolume() float64 {
	return math.Round((float64(o.Priority)-o.Threshold)*100) / 100
}

func (o *OnboardingBudget) Copy() *OnboardingBudget {
	return &OnboardingBudget{
		Code:        o.Code,
		Name:        o.Name,
		EndsAt:      o.EndsAt,
		Description: o.Description,
		Priority:    o.Priority,
		Margin:      o.Margin,
		Threshold:   o.Threshold,
		Country:     o.Country,
		Status:      o.Status,
	}
}

func (o *OnboardingBudget) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOnboardingBudget starts a onboarding budget in status new.
func NewOnboardingBudget(code string, name string) *OnboardingBudget {
	return &OnboardingBudget{
		Code:        code,
		Name:        name,
		EndsAt:      0,
		Description: "",
		Priority:    0,
		Margin:      0.0,
		Threshold:   0.0,
		Country:     "",
		Status:      OnboardingBudgetStatusNew,
	}
}

// OnboardingBudgetRule is a rule a onboarding budget must pass. Check returns its problems, or none.
type OnboardingBudgetRule interface {
	Check(item *OnboardingBudget) []string
}

type OnboardingBudgetCountryLengthRule struct {
	MaxLength int
}

var _ OnboardingBudgetRule = (*OnboardingBudgetCountryLengthRule)(nil)

func (o *OnboardingBudgetCountryLengthRule) Check(item *OnboardingBudget) []string {
	size := len(item.Country)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingBudgetNameLengthRule struct {
	MaxLength int
}

var _ OnboardingBudgetRule = (*OnboardingBudgetNameLengthRule)(nil)

func (o *OnboardingBudgetNameLengthRule) Check(item *OnboardingBudget) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingBudgetRequiredCountryRule struct {
	Message string
}

var _ OnboardingBudgetRule = (*OnboardingBudgetRequiredCountryRule)(nil)

func (o *OnboardingBudgetRequiredCountryRule) Check(item *OnboardingBudget) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OnboardingBudgetValidator runs every rule of a onboarding budget.
type OnboardingBudgetValidator struct {
	Rules []OnboardingBudgetRule
}

func (o *OnboardingBudgetValidator) Validate(item *OnboardingBudget) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingBudgetValidator) RequireValid(item *OnboardingBudget) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingBudgetValidator) ValidateAll(items []*OnboardingBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingBudgetValidator() *OnboardingBudgetValidator {
	return &OnboardingBudgetValidator{
		Rules: []OnboardingBudgetRule{
			&OnboardingBudgetCountryLengthRule{MaxLength: 86400},
			&OnboardingBudgetNameLengthRule{MaxLength: 64},
			&OnboardingBudgetRequiredCountryRule{Message: "onboarding budget needs a value"},
		},
	}
}

// OnboardingBudgetStore keeps onboarding budgets by code.
type OnboardingBudgetStore interface {
	Find(code string) (*OnboardingBudget, bool)
	Save(item *OnboardingBudget)
	Remove(code string) bool
	List() []*OnboardingBudget
}

// MemoryOnboardingBudgetStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingBudgetStore struct {
	Items map[string]*OnboardingBudget
	Order []string
}

var _ OnboardingBudgetStore = (*MemoryOnboardingBudgetStore)(nil)

func (m *MemoryOnboardingBudgetStore) Find(code string) (*OnboardingBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingBudgetStore) Save(item *OnboardingBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingBudgetStore) Remove(code string) bool {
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

func (m *MemoryOnboardingBudgetStore) List() []*OnboardingBudget {
	out := []*OnboardingBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingBudgetStore() OnboardingBudgetStore {
	return &MemoryOnboardingBudgetStore{Items: map[string]*OnboardingBudget{}, Order: []string{}}
}

// CachedOnboardingBudgetStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingBudgetStore struct {
	Inner  OnboardingBudgetStore
	Cache  *cache.TTLCache[*OnboardingBudget]
	Hits   int
	Misses int
}

var _ OnboardingBudgetStore = (*CachedOnboardingBudgetStore)(nil)

func (c *CachedOnboardingBudgetStore) Find(code string) (*OnboardingBudget, bool) {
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

func (c *CachedOnboardingBudgetStore) Save(item *OnboardingBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingBudgetStore) List() []*OnboardingBudget {
	return c.Inner.List()
}

func NewCachedOnboardingBudgetStore(inner OnboardingBudgetStore, ttl int, clockValue clock.Clock) OnboardingBudgetStore {
	return &CachedOnboardingBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingBudgetQuery selects onboarding budgets. Empty fields match all.
type OnboardingBudgetQuery struct {
	Country   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (o *OnboardingBudgetQuery) Matches(item *OnboardingBudget) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.Margin < o.MinMargin {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingBudgetQuery) Apply(items []*OnboardingBudget) []*OnboardingBudget {
	matched := collections.Filter(items, func(candidate *OnboardingBudget) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingBudgets(store OnboardingBudgetStore, query *OnboardingBudgetQuery) []*OnboardingBudget {
	return query.Apply(store.List())
}

// OnboardingBudgetModifier is one step of the onboarding budget calculation.
type OnboardingBudgetModifier interface {
	Describe() string
	Adjust(item *OnboardingBudget, value float64) float64
}

type RoundingOnboardingBudgetAdjuster struct {
	Step float64
}

var _ OnboardingBudgetModifier = (*RoundingOnboardingBudgetAdjuster)(nil)

func (r *RoundingOnboardingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingBudgetAdjuster) Adjust(item *OnboardingBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumOnboardingBudgetAdjuster struct {
	Minimum float64
}

var _ OnboardingBudgetModifier = (*MinimumOnboardingBudgetAdjuster)(nil)

func (m *MinimumOnboardingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingBudgetAdjuster) Adjust(item *OnboardingBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredOnboardingBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingBudgetModifier = (*TieredOnboardingBudgetAdjuster)(nil)

func (toba *TieredOnboardingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toba.Bounds))
}

func (toba *TieredOnboardingBudgetAdjuster) Adjust(item *OnboardingBudget, value float64) float64 {
	for index := range len(toba.Bounds) {
		if value <= toba.Bounds[index] && index < len(toba.Rates) {
			return value * toba.Rates[index]
		}
	}
	return value
}

type PercentOnboardingBudgetAdjuster struct {
	Percent float64
}

var _ OnboardingBudgetModifier = (*PercentOnboardingBudgetAdjuster)(nil)

func (p *PercentOnboardingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingBudgetAdjuster) Adjust(item *OnboardingBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CountryOnboardingBudgetAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingBudgetModifier = (*CountryOnboardingBudgetAdjuster)(nil)

func (c *CountryOnboardingBudgetAdjuster) Describe() string {
	return "by country"
}

func (c *CountryOnboardingBudgetAdjuster) Adjust(item *OnboardingBudget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type OnboardingBudgetPriorityOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingBudgetModifier = (*OnboardingBudgetPriorityOffsetAdjuster)(nil)

func (o *OnboardingBudgetPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", o.Weight)
}

func (o *OnboardingBudgetPriorityOffsetAdjuster) Adjust(item *OnboardingBudget, value float64) float64 {
	return value + float64(item.Priority)*o.Weight
}

// OnboardingBudgetEngine runs the onboarding budget steps in order and keeps a trace of each.
type OnboardingBudgetEngine struct {
	Steps   []OnboardingBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingBudgetEngine) Run(item *OnboardingBudget) float64 {
	current := item.NetVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingBudgetEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingBudgetEngine) EvaluateAll(items []*OnboardingBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOnboardingBudgetEngine() *OnboardingBudgetEngine {
	return &OnboardingBudgetEngine{
		Steps: []OnboardingBudgetModifier{
			&RoundingOnboardingBudgetAdjuster{Step: 0.05},
			&MinimumOnboardingBudgetAdjuster{Minimum: 40.5},
			&TieredOnboardingBudgetAdjuster{
				Bounds: []float64{1702.0, 4546.0, 8319.0},
				Rates:  []float64{0.9, 0.92, 0.84},
			},
			&PercentOnboardingBudgetAdjuster{Percent: 3.4},
			&CountryOnboardingBudgetAdjuster{Factors: map[string]float64{"west": 0.74}},
			&OnboardingBudgetPriorityOffsetAdjuster{Weight: 0.99},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 75635.5,
	}
}

// OnboardingBudgetWorkflow moves onboarding budgets through their life cycle and keeps a journal of what it
// did.
type OnboardingBudgetWorkflow struct {
	Store     OnboardingBudgetStore
	Validator *OnboardingBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingBudgetEngine
}

func (o *OnboardingBudgetWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingBudgetWorkflow) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding budget %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingBudgetStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (o *OnboardingBudgetWorkflow) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding budget %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingBudgetStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (o *OnboardingBudgetWorkflow) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding budget %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingBudgetWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingBudgetWorkflow(store OnboardingBudgetStore, clockValue clock.Clock) *OnboardingBudgetWorkflow {
	return &OnboardingBudgetWorkflow{
		Store:     store,
		Validator: DefaultOnboardingBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingBudgetEngine(),
	}
}

// NormalizeOnboardingBudgetCode puts a onboarding budget code in its canonical OB- form.
func NormalizeOnboardingBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OB-") {
		return clean
	}
	return fmt.Sprintf("OB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func OnboardingBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OnboardingBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
