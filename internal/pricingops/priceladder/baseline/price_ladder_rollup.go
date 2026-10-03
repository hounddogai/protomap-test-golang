package baseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderRollupStatus where a price ladder rollup is in its life cycle.
type PriceLadderRollupStatus string

const (
	PriceLadderRollupStatusIdle     PriceLadderRollupStatus = "idle"
	PriceLadderRollupStatusWarming  PriceLadderRollupStatus = "warming"
	PriceLadderRollupStatusReady    PriceLadderRollupStatus = "ready"
	PriceLadderRollupStatusDraining PriceLadderRollupStatus = "draining"
	PriceLadderRollupStatusStopped  PriceLadderRollupStatus = "stopped"
)

// PriceLadderRollup is a price ladder rollup as the price ladder team keeps it.
type PriceLadderRollup struct {
	Code     string
	Title    string
	Attempts int
	SKU      string
	Label    string
	Budget   float64
	Status   PriceLadderRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderRollup) IsTerminal() bool {
	switch p.Status {
	case PriceLadderRollupStatusStopped:
		return true
	}
	return false
}

func (p *PriceLadderRollup) CanMoveTo(next PriceLadderRollupStatus) bool {
	switch p.Status {
	case PriceLadderRollupStatusIdle:
		switch next {
		case PriceLadderRollupStatusDraining, PriceLadderRollupStatusStopped:
			return true
		}
		return false
	case PriceLadderRollupStatusWarming:
		switch next {
		case PriceLadderRollupStatusDraining:
			return true
		}
		return false
	case PriceLadderRollupStatusReady:
		return next == PriceLadderRollupStatusDraining
	case PriceLadderRollupStatusDraining:
		switch next {
		case PriceLadderRollupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderRollup) MoveTo(next PriceLadderRollupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder rollup %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderRollup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PriceLadderRollup) EffectiveVolume() float64 {
	return math.Round((p.Budget-float64(p.Attempts))*100) / 100
}

func (p *PriceLadderRollup) Copy() *PriceLadderRollup {
	return &PriceLadderRollup{
		Code:     p.Code,
		Title:    p.Title,
		Attempts: p.Attempts,
		SKU:      p.SKU,
		Label:    p.Label,
		Budget:   p.Budget,
		Status:   p.Status,
	}
}

func (p *PriceLadderRollup) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceLadderRollup starts a price ladder rollup in status idle.
func NewPriceLadderRollup(code string, title string) *PriceLadderRollup {
	return &PriceLadderRollup{
		Code:     code,
		Title:    title,
		Attempts: 0,
		SKU:      "",
		Label:    "",
		Budget:   0.0,
		Status:   PriceLadderRollupStatusIdle,
	}
}

// PriceLadderRollupRule is a rule a price ladder rollup must pass. Check returns its problems, or none.
type PriceLadderRollupRule interface {
	Check(item *PriceLadderRollup) []string
}

type PriceLadderRollupAllowedSKURule struct {
	Allowed []string
}

var _ PriceLadderRollupRule = (*PriceLadderRollupAllowedSKURule)(nil)

func (p *PriceLadderRollupAllowedSKURule) Check(item *PriceLadderRollup) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is missing", item.SKU)}
	}
	return []string{}
}

type PriceLadderRollupAttemptsRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderRollupRule = (*PriceLadderRollupAttemptsRangeRule)(nil)

func (p *PriceLadderRollupAttemptsRangeRule) Check(item *PriceLadderRollup) []string {
	value := item.Attempts
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderRollupBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderRollupRule = (*PriceLadderRollupBudgetRangeRule)(nil)

func (p *PriceLadderRollupBudgetRangeRule) Check(item *PriceLadderRollup) []string {
	value := item.Budget
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderRollupRequiredLabelRule struct {
	Message string
}

var _ PriceLadderRollupRule = (*PriceLadderRollupRequiredLabelRule)(nil)

func (p *PriceLadderRollupRequiredLabelRule) Check(item *PriceLadderRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderRollupCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderRollupRule = (*PriceLadderRollupCodeLengthRule)(nil)

func (p *PriceLadderRollupCodeLengthRule) Check(item *PriceLadderRollup) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderRollupValidator runs every rule of a price ladder rollup.
type PriceLadderRollupValidator struct {
	Rules []PriceLadderRollupRule
}

func (p *PriceLadderRollupValidator) Validate(item *PriceLadderRollup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceLadderRollupValidator) RequireValid(item *PriceLadderRollup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderRollupValidator) ValidateAll(items []*PriceLadderRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderRollupValidator() *PriceLadderRollupValidator {
	return &PriceLadderRollupValidator{
		Rules: []PriceLadderRollupRule{
			&PriceLadderRollupAllowedSKURule{Allowed: []string{"weighted"}},
			&PriceLadderRollupAttemptsRangeRule{Min: 16, Max: 32},
			&PriceLadderRollupBudgetRangeRule{Min: 6.4, Max: 3413.3},
			&PriceLadderRollupRequiredLabelRule{Message: "price ladder rollup needs a value"},
			&PriceLadderRollupCodeLengthRule{MaxLength: 86400},
		},
	}
}

// PriceLadderRollupStore keeps price ladder rollups by code.
type PriceLadderRollupStore interface {
	Find(code string) (*PriceLadderRollup, bool)
	Save(item *PriceLadderRollup)
	Remove(code string) bool
	List() []*PriceLadderRollup
}

// MemoryPriceLadderRollupStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderRollupStore struct {
	Items map[string]*PriceLadderRollup
	Order []string
}

var _ PriceLadderRollupStore = (*MemoryPriceLadderRollupStore)(nil)

func (m *MemoryPriceLadderRollupStore) Find(code string) (*PriceLadderRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderRollupStore) Save(item *PriceLadderRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderRollupStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderRollupStore) List() []*PriceLadderRollup {
	out := []*PriceLadderRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderRollupStore() PriceLadderRollupStore {
	return &MemoryPriceLadderRollupStore{Items: map[string]*PriceLadderRollup{}, Order: []string{}}
}

// CachedPriceLadderRollupStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderRollupStore struct {
	Inner  PriceLadderRollupStore
	Cache  *cache.TTLCache[*PriceLadderRollup]
	Hits   int
	Misses int
}

var _ PriceLadderRollupStore = (*CachedPriceLadderRollupStore)(nil)

func (c *CachedPriceLadderRollupStore) Find(code string) (*PriceLadderRollup, bool) {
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

func (c *CachedPriceLadderRollupStore) Save(item *PriceLadderRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderRollupStore) List() []*PriceLadderRollup {
	return c.Inner.List()
}

func NewCachedPriceLadderRollupStore(inner PriceLadderRollupStore, ttl int, clockValue clock.Clock) PriceLadderRollupStore {
	return &CachedPriceLadderRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderRollupQuery selects price ladder rollups. Empty fields match all.
type PriceLadderRollupQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (p *PriceLadderRollupQuery) Matches(item *PriceLadderRollup) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Budget < p.MinBudget {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderRollupQuery) Apply(items []*PriceLadderRollup) []*PriceLadderRollup {
	matched := collections.Filter(items, func(candidate *PriceLadderRollup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderRollups(store PriceLadderRollupStore, query *PriceLadderRollupQuery) []*PriceLadderRollup {
	return query.Apply(store.List())
}

// PriceLadderRollupStep is one step of the price ladder rollup calculation.
type PriceLadderRollupStep interface {
	Describe() string
	Adjust(item *PriceLadderRollup, value float64) float64
}

type TieredPriceLadderRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderRollupStep = (*TieredPriceLadderRollupAdjuster)(nil)

func (tplra *TieredPriceLadderRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplra.Bounds))
}

func (tplra *TieredPriceLadderRollupAdjuster) Adjust(item *PriceLadderRollup, value float64) float64 {
	for index := range len(tplra.Bounds) {
		if value <= tplra.Bounds[index] && index < len(tplra.Rates) {
			return value * tplra.Rates[index]
		}
	}
	return value
}

type MinimumPriceLadderRollupAdjuster struct {
	Minimum float64
}

var _ PriceLadderRollupStep = (*MinimumPriceLadderRollupAdjuster)(nil)

func (m *MinimumPriceLadderRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderRollupAdjuster) Adjust(item *PriceLadderRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPriceLadderRollupAdjuster struct {
	Cap float64
}

var _ PriceLadderRollupStep = (*CapPriceLadderRollupAdjuster)(nil)

func (c *CapPriceLadderRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderRollupAdjuster) Adjust(item *PriceLadderRollup, value float64) float64 {
	return min(value, c.Cap)
}

type PercentPriceLadderRollupAdjuster struct {
	Percent float64
}

var _ PriceLadderRollupStep = (*PercentPriceLadderRollupAdjuster)(nil)

func (p *PercentPriceLadderRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderRollupAdjuster) Adjust(item *PriceLadderRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PriceLadderRollupAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderRollupStep = (*PriceLadderRollupAttemptsOffsetAdjuster)(nil)

func (p *PriceLadderRollupAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", p.Weight)
}

func (p *PriceLadderRollupAttemptsOffsetAdjuster) Adjust(item *PriceLadderRollup, value float64) float64 {
	return value + float64(item.Attempts)*p.Weight
}

// PriceLadderRollupEngine runs the price ladder rollup steps in order and keeps a trace of each.
type PriceLadderRollupEngine struct {
	Steps   []PriceLadderRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderRollupEngine) Compute(item *PriceLadderRollup) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceLadderRollupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderRollupEngine) EvaluateAll(items []*PriceLadderRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceLadderRollupEngine() *PriceLadderRollupEngine {
	return &PriceLadderRollupEngine{
		Steps: []PriceLadderRollupStep{
			&TieredPriceLadderRollupAdjuster{
				Bounds: []float64{74.0, 6288.0, 7481.0},
				Rates:  []float64{1.16, 0.85, 1.0},
			},
			&MinimumPriceLadderRollupAdjuster{Minimum: 16.7},
			&CapPriceLadderRollupAdjuster{Cap: 48473.0},
			&PercentPriceLadderRollupAdjuster{Percent: 23.1},
			&PriceLadderRollupAttemptsOffsetAdjuster{Weight: 0.72},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 17840.9,
	}
}

// PriceLadderRollupWorkflow moves price ladder rollups through their life cycle and keeps a journal of what
// it did.
type PriceLadderRollupWorkflow struct {
	Store     PriceLadderRollupStore
	Validator *PriceLadderRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceLadderRollupEngine
}

func (p *PriceLadderRollupWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderRollupWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder rollup %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderRollupStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PriceLadderRollupWorkflow) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder rollup %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderRollupStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PriceLadderRollupWorkflow) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price ladder rollup %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceLadderRollupWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPriceLadderRollupWorkflow(store PriceLadderRollupStore, clockValue clock.Clock) *PriceLadderRollupWorkflow {
	return &PriceLadderRollupWorkflow{
		Store:     store,
		Validator: DefaultPriceLadderRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceLadderRollupEngine(),
	}
}

func PriceLadderRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// PriceLadderRollupBudgetFit counts how many amounts fit in a budget of 41132.0, in order.
func PriceLadderRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41132.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePriceLadderRollupCode puts a price ladder rollup code in its canonical PLR- form.
func NormalizePriceLadderRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLR-") {
		return clean
	}
	return fmt.Sprintf("PLR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePriceLadderRollup runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderRollup() int {
	policy := retry.DefaultPolicy("price-ladder-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
