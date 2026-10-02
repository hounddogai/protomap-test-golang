package policy

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandPolicyRule is a rule a demand policy must pass. Check returns its problems, or none.
type DemandPolicyRule interface {
	Check(item *DemandPolicy) []string
}

type DemandPolicyRequiredVendorIDRule struct {
	Message string
}

var _ DemandPolicyRule = (*DemandPolicyRequiredVendorIDRule)(nil)

func (d *DemandPolicyRequiredVendorIDRule) Check(item *DemandPolicy) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandPolicyRequiredCodeRule struct {
	Message string
}

var _ DemandPolicyRule = (*DemandPolicyRequiredCodeRule)(nil)

func (d *DemandPolicyRequiredCodeRule) Check(item *DemandPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandPolicyAllowedCategoryRule struct {
	Allowed []string
}

var _ DemandPolicyRule = (*DemandPolicyAllowedCategoryRule)(nil)

func (d *DemandPolicyAllowedCategoryRule) Check(item *DemandPolicy) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is above maximum", item.Category)}
	}
	return []string{}
}

// DemandPolicyValidator runs every rule of a demand policy.
type DemandPolicyValidator struct {
	Rules []DemandPolicyRule
}

func (d *DemandPolicyValidator) Validate(item *DemandPolicy) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandPolicyValidator) RequireValid(item *DemandPolicy) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandPolicyValidator) ValidateAll(items []*DemandPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandPolicyValidator() *DemandPolicyValidator {
	return &DemandPolicyValidator{
		Rules: []DemandPolicyRule{
			&DemandPolicyRequiredVendorIDRule{Message: "demand policy needs this field"},
			&DemandPolicyRequiredCodeRule{Message: "demand policy needs a value"},
			&DemandPolicyAllowedCategoryRule{Allowed: []string{"rolling", "pending", "seasonal"}},
		},
	}
}

// DemandPolicyStore keeps demand policies by code.
type DemandPolicyStore interface {
	Find(code string) (*DemandPolicy, bool)
	Save(item *DemandPolicy)
	Remove(code string) bool
	List() []*DemandPolicy
}

// MemoryDemandPolicyStore keeps records in memory, in the order they were first saved.
type MemoryDemandPolicyStore struct {
	Items map[string]*DemandPolicy
	Order []string
}

var _ DemandPolicyStore = (*MemoryDemandPolicyStore)(nil)

func (m *MemoryDemandPolicyStore) Find(code string) (*DemandPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandPolicyStore) Save(item *DemandPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandPolicyStore) Remove(code string) bool {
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

func (m *MemoryDemandPolicyStore) List() []*DemandPolicy {
	out := []*DemandPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandPolicyStore() DemandPolicyStore {
	return &MemoryDemandPolicyStore{Items: map[string]*DemandPolicy{}, Order: []string{}}
}

// CachedDemandPolicyStore serves reads from a short-lived cache in front of another store.
type CachedDemandPolicyStore struct {
	Inner  DemandPolicyStore
	Cache  *cache.TTLCache[*DemandPolicy]
	Hits   int
	Misses int
}

var _ DemandPolicyStore = (*CachedDemandPolicyStore)(nil)

func (c *CachedDemandPolicyStore) Find(code string) (*DemandPolicy, bool) {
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

func (c *CachedDemandPolicyStore) Save(item *DemandPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandPolicyStore) List() []*DemandPolicy {
	return c.Inner.List()
}

func NewCachedDemandPolicyStore(inner DemandPolicyStore, ttl int, clockValue clock.Clock) DemandPolicyStore {
	return &CachedDemandPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandPolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandPolicyQuery selects demand policies. Empty fields match all.
type DemandPolicyQuery struct {
	Category string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (d *DemandPolicyQuery) Matches(item *DemandPolicy) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.Rate < d.MinRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandPolicyQuery) Apply(items []*DemandPolicy) []*DemandPolicy {
	matched := collections.Filter(items, func(candidate *DemandPolicy) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandPolicies(store DemandPolicyStore, query *DemandPolicyQuery) []*DemandPolicy {
	return query.Apply(store.List())
}

// DemandPolicyModifier is one step of the demand policy calculation.
type DemandPolicyModifier interface {
	Describe() string
	Adjust(item *DemandPolicy, value float64) float64
}

type CategoryDemandPolicyAdjuster struct {
	Factors map[string]float64
}

var _ DemandPolicyModifier = (*CategoryDemandPolicyAdjuster)(nil)

func (c *CategoryDemandPolicyAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryDemandPolicyAdjuster) Adjust(item *DemandPolicy, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumDemandPolicyAdjuster struct {
	Minimum float64
}

var _ DemandPolicyModifier = (*MinimumDemandPolicyAdjuster)(nil)

func (m *MinimumDemandPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandPolicyAdjuster) Adjust(item *DemandPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingDemandPolicyAdjuster struct {
	Step float64
}

var _ DemandPolicyModifier = (*RoundingDemandPolicyAdjuster)(nil)

func (r *RoundingDemandPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandPolicyAdjuster) Adjust(item *DemandPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DemandPolicyEngine runs the demand policy steps in order and keeps a trace of each.
type DemandPolicyEngine struct {
	Steps   []DemandPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandPolicyEngine) Price(item *DemandPolicy) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandPolicyEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandPolicyEngine) EvaluateAll(items []*DemandPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandPolicyEngine() *DemandPolicyEngine {
	return &DemandPolicyEngine{
		Steps: []DemandPolicyModifier{
			&CategoryDemandPolicyAdjuster{
				Factors: map[string]float64{"west": 0.74, "east": 1.09, "retail": 1.06},
			},
			&MinimumDemandPolicyAdjuster{Minimum: 39.9},
			&RoundingDemandPolicyAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 85122.0,
	}
}

// DemandPolicyReport totals of demand policies by category.
type DemandPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandPolicyReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDemandPolicyReport(title string, items []*DemandPolicy, clockValue clock.Clock) *DemandPolicyReport {
	groups := collections.GroupBy(items, func(entry *DemandPolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DemandPolicy) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DemandPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DemandPolicyService moves demand policies through their life cycle and keeps a journal of what it did.
type DemandPolicyService struct {
	Store     DemandPolicyStore
	Validator *DemandPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandPolicyEngine
}

func (d *DemandPolicyService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandPolicyService) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand policy %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandPolicyStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DemandPolicyService) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand policy %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandPolicyStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DemandPolicyService) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand policy %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandPolicyService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDemandPolicyService(store DemandPolicyStore, clockValue clock.Clock) *DemandPolicyService {
	return &DemandPolicyService{
		Store:     store,
		Validator: DefaultDemandPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandPolicyEngine(),
	}
}

func MergeDemandPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeDemandPolicy runs the default retry policy against a probe that succeeds late.
func ProbeDemandPolicy() int {
	policyValue := retry.DefaultPolicy("demand-policy")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDemandPolicyCode puts a demand policy code in its canonical DP- form.
func NormalizeDemandPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DP-") {
		return clean
	}
	return fmt.Sprintf("DP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// DemandPolicyBudgetFit counts how many amounts fit in a budget of 45284.0, in order.
func DemandPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45284.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
