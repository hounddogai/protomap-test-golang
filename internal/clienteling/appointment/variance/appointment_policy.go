package variance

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

// AppointmentPolicyRule is a rule a appointment policy must pass. Check returns its problems, or none.
type AppointmentPolicyRule interface {
	Check(item *AppointmentPolicy) []string
}

type AppointmentPolicyMarginRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentPolicyRule = (*AppointmentPolicyMarginRangeRule)(nil)

func (a *AppointmentPolicyMarginRangeRule) Check(item *AppointmentPolicy) []string {
	value := item.Margin
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentPolicyEndsAtRangeRule struct {
	Min int
	Max int
}

var _ AppointmentPolicyRule = (*AppointmentPolicyEndsAtRangeRule)(nil)

func (a *AppointmentPolicyEndsAtRangeRule) Check(item *AppointmentPolicy) []string {
	value := item.EndsAt
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentPolicyCostRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentPolicyRule = (*AppointmentPolicyCostRangeRule)(nil)

func (a *AppointmentPolicyCostRangeRule) Check(item *AppointmentPolicy) []string {
	value := item.Cost
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AppointmentPolicyValidator runs every rule of a appointment policy.
type AppointmentPolicyValidator struct {
	Rules []AppointmentPolicyRule
}

func (a *AppointmentPolicyValidator) Validate(item *AppointmentPolicy) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentPolicyValidator) RequireValid(item *AppointmentPolicy) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentPolicyValidator) ValidateAll(items []*AppointmentPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentPolicyValidator() *AppointmentPolicyValidator {
	return &AppointmentPolicyValidator{
		Rules: []AppointmentPolicyRule{
			&AppointmentPolicyMarginRangeRule{Min: 4.5, Max: 1323.0},
			&AppointmentPolicyEndsAtRangeRule{Min: 3600, Max: 86400},
			&AppointmentPolicyCostRangeRule{Min: 6.6, Max: 1534.2},
		},
	}
}

// AppointmentPolicyStore keeps appointment policies by code.
type AppointmentPolicyStore interface {
	Find(code string) (*AppointmentPolicy, bool)
	Save(item *AppointmentPolicy)
	Remove(code string) bool
	List() []*AppointmentPolicy
}

// MemoryAppointmentPolicyStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentPolicyStore struct {
	Items map[string]*AppointmentPolicy
	Order []string
}

var _ AppointmentPolicyStore = (*MemoryAppointmentPolicyStore)(nil)

func (m *MemoryAppointmentPolicyStore) Find(code string) (*AppointmentPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentPolicyStore) Save(item *AppointmentPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentPolicyStore) Remove(code string) bool {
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

func (m *MemoryAppointmentPolicyStore) List() []*AppointmentPolicy {
	out := []*AppointmentPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentPolicyStore() AppointmentPolicyStore {
	return &MemoryAppointmentPolicyStore{Items: map[string]*AppointmentPolicy{}, Order: []string{}}
}

// CachedAppointmentPolicyStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentPolicyStore struct {
	Inner  AppointmentPolicyStore
	Cache  *cache.TTLCache[*AppointmentPolicy]
	Hits   int
	Misses int
}

var _ AppointmentPolicyStore = (*CachedAppointmentPolicyStore)(nil)

func (c *CachedAppointmentPolicyStore) Find(code string) (*AppointmentPolicy, bool) {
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

func (c *CachedAppointmentPolicyStore) Save(item *AppointmentPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentPolicyStore) List() []*AppointmentPolicy {
	return c.Inner.List()
}

func NewCachedAppointmentPolicyStore(inner AppointmentPolicyStore, ttl int, clockValue clock.Clock) AppointmentPolicyStore {
	return &CachedAppointmentPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentPolicyQuery selects appointment policies. Empty fields match all.
type AppointmentPolicyQuery struct {
	Category    string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (a *AppointmentPolicyQuery) Matches(item *AppointmentPolicy) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Sequence < a.MinSequence {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentPolicyQuery) Apply(items []*AppointmentPolicy) []*AppointmentPolicy {
	matched := collections.Filter(items, func(candidate *AppointmentPolicy) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentPolicies(store AppointmentPolicyStore, query *AppointmentPolicyQuery) []*AppointmentPolicy {
	return query.Apply(store.List())
}

// AppointmentPolicyModifier is one step of the appointment policy calculation.
type AppointmentPolicyModifier interface {
	Describe() string
	Adjust(item *AppointmentPolicy, value float64) float64
}

type CategoryAppointmentPolicyAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentPolicyModifier = (*CategoryAppointmentPolicyAdjuster)(nil)

func (c *CategoryAppointmentPolicyAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryAppointmentPolicyAdjuster) Adjust(item *AppointmentPolicy, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapAppointmentPolicyAdjuster struct {
	Cap float64
}

var _ AppointmentPolicyModifier = (*CapAppointmentPolicyAdjuster)(nil)

func (c *CapAppointmentPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentPolicyAdjuster) Adjust(item *AppointmentPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAppointmentPolicyAdjuster struct {
	Minimum float64
}

var _ AppointmentPolicyModifier = (*MinimumAppointmentPolicyAdjuster)(nil)

func (m *MinimumAppointmentPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentPolicyAdjuster) Adjust(item *AppointmentPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AppointmentPolicyEngine runs the appointment policy steps in order and keeps a trace of each.
type AppointmentPolicyEngine struct {
	Steps   []AppointmentPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentPolicyEngine) Price(item *AppointmentPolicy) float64 {
	current := item.AdjustedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentPolicyEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentPolicyEngine) EvaluateAll(items []*AppointmentPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAppointmentPolicyEngine() *AppointmentPolicyEngine {
	return &AppointmentPolicyEngine{
		Steps: []AppointmentPolicyModifier{
			&CategoryAppointmentPolicyAdjuster{Factors: map[string]float64{"south": 1.23}},
			&CapAppointmentPolicyAdjuster{Cap: 18037.0},
			&MinimumAppointmentPolicyAdjuster{Minimum: 31.3},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 77046.3,
	}
}

// AppointmentPolicyWorkflow moves appointment policies through their life cycle and keeps a journal of what
// it did.
type AppointmentPolicyWorkflow struct {
	Store     AppointmentPolicyStore
	Validator *AppointmentPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentPolicyEngine
}

func (a *AppointmentPolicyWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentPolicyWorkflow) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment policy %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentPolicyStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AppointmentPolicyWorkflow) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment policy %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentPolicyStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AppointmentPolicyWorkflow) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment policy %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentPolicyWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAppointmentPolicyWorkflow(store AppointmentPolicyStore, clockValue clock.Clock) *AppointmentPolicyWorkflow {
	return &AppointmentPolicyWorkflow{
		Store:     store,
		Validator: DefaultAppointmentPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentPolicyEngine(),
	}
}

// ProbeAppointmentPolicy runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentPolicy() int {
	policy := retry.DefaultPolicy("appointment-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAppointmentPolicy names the band a appointment policy score falls in.
func ClassifyAppointmentPolicy(score float64) string {
	if score < 9.1 {
		return "watch"
	}
	if score < 12.7 {
		return "high"
	}
	if score < 52.7 {
		return "minimal"
	}
	if score < 99.2 {
		return "low"
	}
	return "ok"
}
