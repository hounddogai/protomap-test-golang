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

// ReconciliationPolicyRule is a rule a reconciliation policy must pass. Check returns its problems, or none.
type ReconciliationPolicyRule interface {
	Check(item *ReconciliationPolicy) []string
}

type ReconciliationPolicyRequiredCodeRule struct {
	Message string
}

var _ ReconciliationPolicyRule = (*ReconciliationPolicyRequiredCodeRule)(nil)

func (r *ReconciliationPolicyRequiredCodeRule) Check(item *ReconciliationPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationPolicyChannelLengthRule struct {
	MaxLength int
}

var _ ReconciliationPolicyRule = (*ReconciliationPolicyChannelLengthRule)(nil)

func (r *ReconciliationPolicyChannelLengthRule) Check(item *ReconciliationPolicy) []string {
	size := len(item.Channel)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationPolicyRequiredChecksumRule struct {
	Message string
}

var _ ReconciliationPolicyRule = (*ReconciliationPolicyRequiredChecksumRule)(nil)

func (r *ReconciliationPolicyRequiredChecksumRule) Check(item *ReconciliationPolicy) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationPolicyCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationPolicyRule = (*ReconciliationPolicyCodePrefixRule)(nil)

func (r *ReconciliationPolicyCodePrefixRule) Check(item *ReconciliationPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type ReconciliationPolicyRequiredLabelRule struct {
	Message string
}

var _ ReconciliationPolicyRule = (*ReconciliationPolicyRequiredLabelRule)(nil)

func (r *ReconciliationPolicyRequiredLabelRule) Check(item *ReconciliationPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationPolicyMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationPolicyRule = (*ReconciliationPolicyMinimumRangeRule)(nil)

func (r *ReconciliationPolicyMinimumRangeRule) Check(item *ReconciliationPolicy) []string {
	value := item.Minimum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// ReconciliationPolicyValidator runs every rule of a reconciliation policy.
type ReconciliationPolicyValidator struct {
	Rules []ReconciliationPolicyRule
}

func (r *ReconciliationPolicyValidator) Validate(item *ReconciliationPolicy) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationPolicyValidator) RequireValid(item *ReconciliationPolicy) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationPolicyValidator) ValidateAll(items []*ReconciliationPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationPolicyValidator() *ReconciliationPolicyValidator {
	return &ReconciliationPolicyValidator{
		Rules: []ReconciliationPolicyRule{
			&ReconciliationPolicyRequiredCodeRule{Message: "reconciliation policy needs an entry"},
			&ReconciliationPolicyChannelLengthRule{MaxLength: 120},
			&ReconciliationPolicyRequiredChecksumRule{Message: "reconciliation policy needs this field"},
			&ReconciliationPolicyCodePrefixRule{Prefix: "ACM"},
			&ReconciliationPolicyRequiredLabelRule{Message: "reconciliation policy needs a value"},
			&ReconciliationPolicyMinimumRangeRule{Min: 3.3, Max: 2598.4},
		},
	}
}

// ReconciliationPolicyStore keeps reconciliation policies by code.
type ReconciliationPolicyStore interface {
	Find(code string) (*ReconciliationPolicy, bool)
	Save(item *ReconciliationPolicy)
	Remove(code string) bool
	List() []*ReconciliationPolicy
}

// MemoryReconciliationPolicyStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationPolicyStore struct {
	Items map[string]*ReconciliationPolicy
	Order []string
}

var _ ReconciliationPolicyStore = (*MemoryReconciliationPolicyStore)(nil)

func (m *MemoryReconciliationPolicyStore) Find(code string) (*ReconciliationPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationPolicyStore) Save(item *ReconciliationPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationPolicyStore) Remove(code string) bool {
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

func (m *MemoryReconciliationPolicyStore) List() []*ReconciliationPolicy {
	out := []*ReconciliationPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationPolicyStore() ReconciliationPolicyStore {
	return &MemoryReconciliationPolicyStore{Items: map[string]*ReconciliationPolicy{}, Order: []string{}}
}

// CachedReconciliationPolicyStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationPolicyStore struct {
	Inner  ReconciliationPolicyStore
	Cache  *cache.TTLCache[*ReconciliationPolicy]
	Hits   int
	Misses int
}

var _ ReconciliationPolicyStore = (*CachedReconciliationPolicyStore)(nil)

func (c *CachedReconciliationPolicyStore) Find(code string) (*ReconciliationPolicy, bool) {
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

func (c *CachedReconciliationPolicyStore) Save(item *ReconciliationPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationPolicyStore) List() []*ReconciliationPolicy {
	return c.Inner.List()
}

func NewCachedReconciliationPolicyStore(inner ReconciliationPolicyStore, ttl int, clockValue clock.Clock) ReconciliationPolicyStore {
	return &CachedReconciliationPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationPolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationPolicyQuery selects reconciliation policies. Empty fields match all.
type ReconciliationPolicyQuery struct {
	Channel    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (r *ReconciliationPolicyQuery) Matches(item *ReconciliationPolicy) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Minimum < r.MinMinimum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationPolicyQuery) Apply(items []*ReconciliationPolicy) []*ReconciliationPolicy {
	matched := collections.Filter(items, func(candidate *ReconciliationPolicy) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationPolicies(store ReconciliationPolicyStore, query *ReconciliationPolicyQuery) []*ReconciliationPolicy {
	return query.Apply(store.List())
}

// ReconciliationPolicyModifier is one step of the reconciliation policy calculation.
type ReconciliationPolicyModifier interface {
	Describe() string
	Adjust(item *ReconciliationPolicy, value float64) float64
}

type ChannelReconciliationPolicyAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationPolicyModifier = (*ChannelReconciliationPolicyAdjuster)(nil)

func (c *ChannelReconciliationPolicyAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelReconciliationPolicyAdjuster) Adjust(item *ReconciliationPolicy, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapReconciliationPolicyAdjuster struct {
	Cap float64
}

var _ ReconciliationPolicyModifier = (*CapReconciliationPolicyAdjuster)(nil)

func (c *CapReconciliationPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationPolicyAdjuster) Adjust(item *ReconciliationPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type ReconciliationPolicyMinimumOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationPolicyModifier = (*ReconciliationPolicyMinimumOffsetAdjuster)(nil)

func (r *ReconciliationPolicyMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", r.Weight)
}

func (r *ReconciliationPolicyMinimumOffsetAdjuster) Adjust(item *ReconciliationPolicy, value float64) float64 {
	return value + item.Minimum*r.Weight
}

// ReconciliationPolicyEngine runs the reconciliation policy steps in order and keeps a trace of each.
type ReconciliationPolicyEngine struct {
	Steps   []ReconciliationPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationPolicyEngine) Run(item *ReconciliationPolicy) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationPolicyEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationPolicyEngine) EvaluateAll(items []*ReconciliationPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultReconciliationPolicyEngine() *ReconciliationPolicyEngine {
	return &ReconciliationPolicyEngine{
		Steps: []ReconciliationPolicyModifier{
			&ChannelReconciliationPolicyAdjuster{
				Factors: map[string]float64{"online": 1.4, "north": 0.79, "central": 1.05},
			},
			&CapReconciliationPolicyAdjuster{Cap: 13777.0},
			&ReconciliationPolicyMinimumOffsetAdjuster{Weight: 1.03},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 23346.9,
	}
}

// ReconciliationPolicyService moves reconciliation policies through their life cycle and keeps a journal of
// what it did.
type ReconciliationPolicyService struct {
	Store     ReconciliationPolicyStore
	Validator *ReconciliationPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationPolicyEngine
}

func (r *ReconciliationPolicyService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationPolicyService) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation policy %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationPolicyStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *ReconciliationPolicyService) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation policy %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationPolicyStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *ReconciliationPolicyService) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation policy %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationPolicyService) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationPolicyService(store ReconciliationPolicyStore, clockValue clock.Clock) *ReconciliationPolicyService {
	return &ReconciliationPolicyService{
		Store:     store,
		Validator: DefaultReconciliationPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationPolicyEngine(),
	}
}

func MergeReconciliationPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ReconciliationPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
