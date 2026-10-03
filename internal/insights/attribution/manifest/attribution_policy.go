package manifest

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionPolicyRule is a rule a attribution policy must pass. Check returns its problems, or none.
type AttributionPolicyRule interface {
	Check(item *AttributionPolicy) []string
}

type AttributionPolicyFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ AttributionPolicyRule = (*AttributionPolicyFloorValueRangeRule)(nil)

func (a *AttributionPolicyFloorValueRangeRule) Check(item *AttributionPolicy) []string {
	value := item.FloorValue
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionPolicyAllowedCodeRule struct {
	Allowed []string
}

var _ AttributionPolicyRule = (*AttributionPolicyAllowedCodeRule)(nil)

func (a *AttributionPolicyAllowedCodeRule) Check(item *AttributionPolicy) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type AttributionPolicyRequiredCodeRule struct {
	Message string
}

var _ AttributionPolicyRule = (*AttributionPolicyRequiredCodeRule)(nil)

func (a *AttributionPolicyRequiredCodeRule) Check(item *AttributionPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionPolicyValidator runs every rule of a attribution policy.
type AttributionPolicyValidator struct {
	Rules []AttributionPolicyRule
}

func (a *AttributionPolicyValidator) Validate(item *AttributionPolicy) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AttributionPolicyValidator) RequireValid(item *AttributionPolicy) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionPolicyValidator) ValidateAll(items []*AttributionPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionPolicyValidator() *AttributionPolicyValidator {
	return &AttributionPolicyValidator{
		Rules: []AttributionPolicyRule{
			&AttributionPolicyFloorValueRangeRule{Min: 7.9, Max: 3215.6},
			&AttributionPolicyAllowedCodeRule{Allowed: []string{"batched", "rolling", "rolling"}},
			&AttributionPolicyRequiredCodeRule{Message: "attribution policy needs this field"},
		},
	}
}

// AttributionPolicyStore keeps attribution policies by code.
type AttributionPolicyStore interface {
	Find(code string) (*AttributionPolicy, bool)
	Save(item *AttributionPolicy)
	Remove(code string) bool
	List() []*AttributionPolicy
}

// MemoryAttributionPolicyStore keeps records in memory, in the order they were first saved.
type MemoryAttributionPolicyStore struct {
	Items map[string]*AttributionPolicy
	Order []string
}

var _ AttributionPolicyStore = (*MemoryAttributionPolicyStore)(nil)

func (m *MemoryAttributionPolicyStore) Find(code string) (*AttributionPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionPolicyStore) Save(item *AttributionPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionPolicyStore) Remove(code string) bool {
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

func (m *MemoryAttributionPolicyStore) List() []*AttributionPolicy {
	out := []*AttributionPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionPolicyStore() AttributionPolicyStore {
	return &MemoryAttributionPolicyStore{Items: map[string]*AttributionPolicy{}, Order: []string{}}
}

// CachedAttributionPolicyStore serves reads from a short-lived cache in front of another store.
type CachedAttributionPolicyStore struct {
	Inner  AttributionPolicyStore
	Cache  *cache.TTLCache[*AttributionPolicy]
	Hits   int
	Misses int
}

var _ AttributionPolicyStore = (*CachedAttributionPolicyStore)(nil)

func (c *CachedAttributionPolicyStore) Find(code string) (*AttributionPolicy, bool) {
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

func (c *CachedAttributionPolicyStore) Save(item *AttributionPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionPolicyStore) List() []*AttributionPolicy {
	return c.Inner.List()
}

func NewCachedAttributionPolicyStore(inner AttributionPolicyStore, ttl int, clockValue clock.Clock) AttributionPolicyStore {
	return &CachedAttributionPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionPolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionPolicyQuery selects attribution policies. Empty fields match all.
type AttributionPolicyQuery struct {
	Source       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (a *AttributionPolicyQuery) Matches(item *AttributionPolicy) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.GraceDays < a.MinGraceDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionPolicyQuery) Apply(items []*AttributionPolicy) []*AttributionPolicy {
	matched := collections.Filter(items, func(candidate *AttributionPolicy) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionPolicies(store AttributionPolicyStore, query *AttributionPolicyQuery) []*AttributionPolicy {
	return query.Apply(store.List())
}

// AttributionPolicyFactor is one step of the attribution policy calculation.
type AttributionPolicyFactor interface {
	Describe() string
	Adjust(item *AttributionPolicy, value float64) float64
}

type CapAttributionPolicyAdjuster struct {
	Cap float64
}

var _ AttributionPolicyFactor = (*CapAttributionPolicyAdjuster)(nil)

func (c *CapAttributionPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionPolicyAdjuster) Adjust(item *AttributionPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAttributionPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionPolicyFactor = (*TieredAttributionPolicyAdjuster)(nil)

func (tapa *TieredAttributionPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tapa.Bounds))
}

func (tapa *TieredAttributionPolicyAdjuster) Adjust(item *AttributionPolicy, value float64) float64 {
	for index := range len(tapa.Bounds) {
		if value <= tapa.Bounds[index] && index < len(tapa.Rates) {
			return value * tapa.Rates[index]
		}
	}
	return value
}

type SourceAttributionPolicyAdjuster struct {
	Factors map[string]float64
}

var _ AttributionPolicyFactor = (*SourceAttributionPolicyAdjuster)(nil)

func (s *SourceAttributionPolicyAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAttributionPolicyAdjuster) Adjust(item *AttributionPolicy, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AttributionPolicyEngine runs the attribution policy steps in order and keeps a trace of each.
type AttributionPolicyEngine struct {
	Steps   []AttributionPolicyFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionPolicyEngine) Evaluate(item *AttributionPolicy) float64 {
	current := item.EffectiveExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionPolicyEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionPolicyEngine) EvaluateAll(items []*AttributionPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAttributionPolicyEngine() *AttributionPolicyEngine {
	return &AttributionPolicyEngine{
		Steps: []AttributionPolicyFactor{
			&CapAttributionPolicyAdjuster{Cap: 49819.0},
			&TieredAttributionPolicyAdjuster{
				Bounds: []float64{86.0, 9690.0, 9874.0},
				Rates:  []float64{1.02, 0.86, 0.88},
			},
			&SourceAttributionPolicyAdjuster{
				Factors: map[string]float64{"retail": 0.7, "central": 0.98, "south": 0.9},
			},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 54882.1,
	}
}

// AttributionPolicyManager moves attribution policies through their life cycle and keeps a journal of what it
// did.
type AttributionPolicyManager struct {
	Store     AttributionPolicyStore
	Validator *AttributionPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionPolicyEngine
}

func (a *AttributionPolicyManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionPolicyManager) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution policy %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionPolicyStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AttributionPolicyManager) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution policy %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionPolicyStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AttributionPolicyManager) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution policy %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionPolicyManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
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

func NewAttributionPolicyManager(store AttributionPolicyStore, clockValue clock.Clock) *AttributionPolicyManager {
	return &AttributionPolicyManager{
		Store:     store,
		Validator: DefaultAttributionPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionPolicyEngine(),
	}
}

func AttributionPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// AttributionPolicyBudgetFit counts how many amounts fit in a budget of 66086.0, in order.
func AttributionPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66086.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeAttributionPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AttributionPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
