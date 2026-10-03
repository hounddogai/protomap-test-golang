package slot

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

// EndlessAisleRollupStatus where a endless aisle rollup is in its life cycle.
type EndlessAisleRollupStatus string

const (
	EndlessAisleRollupStatusRequested EndlessAisleRollupStatus = "requested"
	EndlessAisleRollupStatusGranted   EndlessAisleRollupStatus = "granted"
	EndlessAisleRollupStatusRevoked   EndlessAisleRollupStatus = "revoked"
	EndlessAisleRollupStatusExpired   EndlessAisleRollupStatus = "expired"
)

// EndlessAisleRollup is the record of a endless aisle rollup and its current status.
type EndlessAisleRollup struct {
	Code      string
	Label     string
	Budget    float64
	Timezone  string
	ShelfCode string
	Status    EndlessAisleRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleRollup) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleRollupStatusExpired:
		return true
	}
	return false
}

func (e *EndlessAisleRollup) CanMoveTo(next EndlessAisleRollupStatus) bool {
	switch e.Status {
	case EndlessAisleRollupStatusRequested:
		return next == EndlessAisleRollupStatusRevoked || next == EndlessAisleRollupStatusExpired
	case EndlessAisleRollupStatusGranted:
		return next == EndlessAisleRollupStatusRevoked
	case EndlessAisleRollupStatusRevoked:
		return next == EndlessAisleRollupStatusExpired
	}
	return false
}

func (e *EndlessAisleRollup) MoveTo(next EndlessAisleRollupStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle rollup %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleRollup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Label)
}

func (e *EndlessAisleRollup) MeasuredValue() float64 {
	return e.Budget
}

func (e *EndlessAisleRollup) Copy() *EndlessAisleRollup {
	return &EndlessAisleRollup{
		Code:      e.Code,
		Label:     e.Label,
		Budget:    e.Budget,
		Timezone:  e.Timezone,
		ShelfCode: e.ShelfCode,
		Status:    e.Status,
	}
}

func (e *EndlessAisleRollup) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewEndlessAisleRollup starts a endless aisle rollup in status requested.
func NewEndlessAisleRollup(code string, label string) *EndlessAisleRollup {
	return &EndlessAisleRollup{
		Code:      code,
		Label:     label,
		Budget:    0.0,
		Timezone:  "",
		ShelfCode: "",
		Status:    EndlessAisleRollupStatusRequested,
	}
}

// EndlessAisleRollupRule is a rule a endless aisle rollup must pass. Check returns its problems, or none.
type EndlessAisleRollupRule interface {
	Check(item *EndlessAisleRollup) []string
}

type EndlessAisleRollupLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleRollupRule = (*EndlessAisleRollupLabelLengthRule)(nil)

func (e *EndlessAisleRollupLabelLengthRule) Check(item *EndlessAisleRollup) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleRollupCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleRollupRule = (*EndlessAisleRollupCodeLengthRule)(nil)

func (e *EndlessAisleRollupCodeLengthRule) Check(item *EndlessAisleRollup) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleRollupTimezoneLengthRule struct {
	MaxLength int
}

var _ EndlessAisleRollupRule = (*EndlessAisleRollupTimezoneLengthRule)(nil)

func (e *EndlessAisleRollupTimezoneLengthRule) Check(item *EndlessAisleRollup) []string {
	size := len(item.Timezone)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleRollupRequiredShelfCodeRule struct {
	Message string
}

var _ EndlessAisleRollupRule = (*EndlessAisleRollupRequiredShelfCodeRule)(nil)

func (e *EndlessAisleRollupRequiredShelfCodeRule) Check(item *EndlessAisleRollup) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleRollupRequiredLabelRule struct {
	Message string
}

var _ EndlessAisleRollupRule = (*EndlessAisleRollupRequiredLabelRule)(nil)

func (e *EndlessAisleRollupRequiredLabelRule) Check(item *EndlessAisleRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// EndlessAisleRollupValidator runs every rule of a endless aisle rollup.
type EndlessAisleRollupValidator struct {
	Rules []EndlessAisleRollupRule
}

func (e *EndlessAisleRollupValidator) Validate(item *EndlessAisleRollup) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleRollupValidator) RequireValid(item *EndlessAisleRollup) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleRollupValidator) ValidateAll(items []*EndlessAisleRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleRollupValidator() *EndlessAisleRollupValidator {
	return &EndlessAisleRollupValidator{
		Rules: []EndlessAisleRollupRule{
			&EndlessAisleRollupLabelLengthRule{MaxLength: 1000},
			&EndlessAisleRollupCodeLengthRule{MaxLength: 80},
			&EndlessAisleRollupTimezoneLengthRule{MaxLength: 1000},
			&EndlessAisleRollupRequiredShelfCodeRule{Message: "endless aisle rollup needs an entry"},
			&EndlessAisleRollupRequiredLabelRule{Message: "endless aisle rollup needs an entry"},
		},
	}
}

// EndlessAisleRollupStore keeps endless aisle rollups by code.
type EndlessAisleRollupStore interface {
	Find(code string) (*EndlessAisleRollup, bool)
	Save(item *EndlessAisleRollup)
	Remove(code string) bool
	List() []*EndlessAisleRollup
}

// MemoryEndlessAisleRollupStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleRollupStore struct {
	Items map[string]*EndlessAisleRollup
	Order []string
}

var _ EndlessAisleRollupStore = (*MemoryEndlessAisleRollupStore)(nil)

func (m *MemoryEndlessAisleRollupStore) Find(code string) (*EndlessAisleRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleRollupStore) Save(item *EndlessAisleRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleRollupStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleRollupStore) List() []*EndlessAisleRollup {
	out := []*EndlessAisleRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleRollupStore() EndlessAisleRollupStore {
	return &MemoryEndlessAisleRollupStore{Items: map[string]*EndlessAisleRollup{}, Order: []string{}}
}

// CachedEndlessAisleRollupStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleRollupStore struct {
	Inner  EndlessAisleRollupStore
	Cache  *cache.TTLCache[*EndlessAisleRollup]
	Hits   int
	Misses int
}

var _ EndlessAisleRollupStore = (*CachedEndlessAisleRollupStore)(nil)

func (c *CachedEndlessAisleRollupStore) Find(code string) (*EndlessAisleRollup, bool) {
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

func (c *CachedEndlessAisleRollupStore) Save(item *EndlessAisleRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleRollupStore) List() []*EndlessAisleRollup {
	return c.Inner.List()
}

func NewCachedEndlessAisleRollupStore(inner EndlessAisleRollupStore, ttl int, clockValue clock.Clock) EndlessAisleRollupStore {
	return &CachedEndlessAisleRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleRollup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleRollupQuery selects endless aisle rollups. Empty fields match all.
type EndlessAisleRollupQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (e *EndlessAisleRollupQuery) Matches(item *EndlessAisleRollup) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.Budget < e.MinBudget {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleRollupQuery) Apply(items []*EndlessAisleRollup) []*EndlessAisleRollup {
	matched := collections.Filter(items, func(candidate *EndlessAisleRollup) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleRollups(store EndlessAisleRollupStore, query *EndlessAisleRollupQuery) []*EndlessAisleRollup {
	return query.Apply(store.List())
}

// EndlessAisleRollupAdjuster is one step of the endless aisle rollup calculation.
type EndlessAisleRollupAdjuster interface {
	Describe() string
	Adjust(item *EndlessAisleRollup, value float64) float64
}

type LabelEndlessAisleRollupAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleRollupAdjuster = (*LabelEndlessAisleRollupAdjuster)(nil)

func (l *LabelEndlessAisleRollupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelEndlessAisleRollupAdjuster) Adjust(item *EndlessAisleRollup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentEndlessAisleRollupAdjuster struct {
	Percent float64
}

var _ EndlessAisleRollupAdjuster = (*PercentEndlessAisleRollupAdjuster)(nil)

func (p *PercentEndlessAisleRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleRollupAdjuster) Adjust(item *EndlessAisleRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumEndlessAisleRollupAdjuster struct {
	Minimum float64
}

var _ EndlessAisleRollupAdjuster = (*MinimumEndlessAisleRollupAdjuster)(nil)

func (m *MinimumEndlessAisleRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumEndlessAisleRollupAdjuster) Adjust(item *EndlessAisleRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingEndlessAisleRollupAdjuster struct {
	Step float64
}

var _ EndlessAisleRollupAdjuster = (*RoundingEndlessAisleRollupAdjuster)(nil)

func (r *RoundingEndlessAisleRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleRollupAdjuster) Adjust(item *EndlessAisleRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// EndlessAisleRollupEngine runs the endless aisle rollup steps in order and keeps a trace of each.
type EndlessAisleRollupEngine struct {
	Steps   []EndlessAisleRollupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleRollupEngine) Run(item *EndlessAisleRollup) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleRollupEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleRollupEngine) EvaluateAll(items []*EndlessAisleRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultEndlessAisleRollupEngine() *EndlessAisleRollupEngine {
	return &EndlessAisleRollupEngine{
		Steps: []EndlessAisleRollupAdjuster{
			&LabelEndlessAisleRollupAdjuster{
				Factors: map[string]float64{"west": 0.81, "online": 1.01, "south": 0.8},
			},
			&PercentEndlessAisleRollupAdjuster{Percent: 5.0},
			&MinimumEndlessAisleRollupAdjuster{Minimum: 10.2},
			&RoundingEndlessAisleRollupAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 3759.5,
	}
}

// EndlessAisleRollupWorkflow moves endless aisle rollups through their life cycle and keeps a journal of what
// it did.
type EndlessAisleRollupWorkflow struct {
	Store     EndlessAisleRollupStore
	Validator *EndlessAisleRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleRollupEngine
}

func (e *EndlessAisleRollupWorkflow) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleRollupWorkflow) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle rollup %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleRollupStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (e *EndlessAisleRollupWorkflow) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle rollup %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleRollupStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (e *EndlessAisleRollupWorkflow) Estimate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle rollup %v not found", code)
	}
	result := e.Engine.Run(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleRollupWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleRollupWorkflow(store EndlessAisleRollupStore, clockValue clock.Clock) *EndlessAisleRollupWorkflow {
	return &EndlessAisleRollupWorkflow{
		Store:     store,
		Validator: DefaultEndlessAisleRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleRollupEngine(),
	}
}

func EndlessAisleRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// EndlessAisleRollupBudgetFit counts how many amounts fit in a budget of 88677.0, in order.
func EndlessAisleRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88677.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
