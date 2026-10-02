package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyClearancePolicyRule is a rule a legacy clearance policy must pass. Check returns its problems, or
// none.
type LegacyClearancePolicyRule interface {
	Check(item *LegacyClearancePolicy) []string
}

type LegacyClearancePolicyTitleLengthRule struct {
	MaxLength int
}

var _ LegacyClearancePolicyRule = (*LegacyClearancePolicyTitleLengthRule)(nil)

func (l *LegacyClearancePolicyTitleLengthRule) Check(item *LegacyClearancePolicy) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyClearancePolicyCodePrefixRule struct {
	Prefix string
}

var _ LegacyClearancePolicyRule = (*LegacyClearancePolicyCodePrefixRule)(nil)

func (l *LegacyClearancePolicyCodePrefixRule) Check(item *LegacyClearancePolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyClearancePolicyRequiredTaxCodeRule struct {
	Message string
}

var _ LegacyClearancePolicyRule = (*LegacyClearancePolicyRequiredTaxCodeRule)(nil)

func (l *LegacyClearancePolicyRequiredTaxCodeRule) Check(item *LegacyClearancePolicy) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyClearancePolicyAllowedTaxCodeRule struct {
	Allowed []string
}

var _ LegacyClearancePolicyRule = (*LegacyClearancePolicyAllowedTaxCodeRule)(nil)

func (l *LegacyClearancePolicyAllowedTaxCodeRule) Check(item *LegacyClearancePolicy) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is too long", item.TaxCode)}
	}
	return []string{}
}

// LegacyClearancePolicyValidator runs every rule of a legacy clearance policy.
type LegacyClearancePolicyValidator struct {
	Rules []LegacyClearancePolicyRule
}

func (l *LegacyClearancePolicyValidator) Validate(item *LegacyClearancePolicy) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LegacyClearancePolicyValidator) RequireValid(item *LegacyClearancePolicy) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyClearancePolicyValidator) ValidateAll(items []*LegacyClearancePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyClearancePolicyValidator() *LegacyClearancePolicyValidator {
	return &LegacyClearancePolicyValidator{
		Rules: []LegacyClearancePolicyRule{
			&LegacyClearancePolicyTitleLengthRule{MaxLength: 80},
			&LegacyClearancePolicyCodePrefixRule{Prefix: "ACM"},
			&LegacyClearancePolicyRequiredTaxCodeRule{Message: "legacy clearance policy needs a value"},
			&LegacyClearancePolicyAllowedTaxCodeRule{Allowed: []string{"capped"}},
		},
	}
}

// LegacyClearancePolicyStore keeps legacy clearance policies by code.
type LegacyClearancePolicyStore interface {
	Find(code string) (*LegacyClearancePolicy, bool)
	Save(item *LegacyClearancePolicy)
	Remove(code string) bool
	List() []*LegacyClearancePolicy
}

// MemoryLegacyClearancePolicyStore keeps records in memory, in the order they were first saved.
type MemoryLegacyClearancePolicyStore struct {
	Items map[string]*LegacyClearancePolicy
	Order []string
}

var _ LegacyClearancePolicyStore = (*MemoryLegacyClearancePolicyStore)(nil)

func (m *MemoryLegacyClearancePolicyStore) Find(code string) (*LegacyClearancePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyClearancePolicyStore) Save(item *LegacyClearancePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyClearancePolicyStore) Remove(code string) bool {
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

func (m *MemoryLegacyClearancePolicyStore) List() []*LegacyClearancePolicy {
	out := []*LegacyClearancePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyClearancePolicyStore() LegacyClearancePolicyStore {
	return &MemoryLegacyClearancePolicyStore{Items: map[string]*LegacyClearancePolicy{}, Order: []string{}}
}

// CachedLegacyClearancePolicyStore serves reads from a short-lived cache in front of another store.
type CachedLegacyClearancePolicyStore struct {
	Inner  LegacyClearancePolicyStore
	Cache  *cache.TTLCache[*LegacyClearancePolicy]
	Hits   int
	Misses int
}

var _ LegacyClearancePolicyStore = (*CachedLegacyClearancePolicyStore)(nil)

func (c *CachedLegacyClearancePolicyStore) Find(code string) (*LegacyClearancePolicy, bool) {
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

func (c *CachedLegacyClearancePolicyStore) Save(item *LegacyClearancePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyClearancePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyClearancePolicyStore) List() []*LegacyClearancePolicy {
	return c.Inner.List()
}

func NewCachedLegacyClearancePolicyStore(inner LegacyClearancePolicyStore, ttl int, clockValue clock.Clock) LegacyClearancePolicyStore {
	return &CachedLegacyClearancePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyClearancePolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyClearancePolicyQuery selects legacy clearance policies. Empty fields match all.
type LegacyClearancePolicyQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (l *LegacyClearancePolicyQuery) Matches(item *LegacyClearancePolicy) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Retries < l.MinRetries {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyClearancePolicyQuery) Apply(items []*LegacyClearancePolicy) []*LegacyClearancePolicy {
	matched := collections.Filter(items, func(candidate *LegacyClearancePolicy) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyClearancePolicies(store LegacyClearancePolicyStore, query *LegacyClearancePolicyQuery) []*LegacyClearancePolicy {
	return query.Apply(store.List())
}

// LegacyClearancePolicyModifier is one step of the legacy clearance policy calculation.
type LegacyClearancePolicyModifier interface {
	Describe() string
	Adjust(item *LegacyClearancePolicy, value float64) float64
}

type RoundingLegacyClearancePolicyAdjuster struct {
	Step float64
}

var _ LegacyClearancePolicyModifier = (*RoundingLegacyClearancePolicyAdjuster)(nil)

func (r *RoundingLegacyClearancePolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyClearancePolicyAdjuster) Adjust(item *LegacyClearancePolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LegacyClearancePolicyThresholdOffsetAdjuster struct {
	Weight float64
}

var _ LegacyClearancePolicyModifier = (*LegacyClearancePolicyThresholdOffsetAdjuster)(nil)

func (l *LegacyClearancePolicyThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", l.Weight)
}

func (l *LegacyClearancePolicyThresholdOffsetAdjuster) Adjust(item *LegacyClearancePolicy, value float64) float64 {
	return value + item.Threshold*l.Weight
}

type TitleLegacyClearancePolicyAdjuster struct {
	Factors map[string]float64
}

var _ LegacyClearancePolicyModifier = (*TitleLegacyClearancePolicyAdjuster)(nil)

func (tlcpa *TitleLegacyClearancePolicyAdjuster) Describe() string {
	return "by title"
}

func (tlcpa *TitleLegacyClearancePolicyAdjuster) Adjust(item *LegacyClearancePolicy, value float64) float64 {
	factor, ok := tlcpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLegacyClearancePolicyAdjuster struct {
	Minimum float64
}

var _ LegacyClearancePolicyModifier = (*MinimumLegacyClearancePolicyAdjuster)(nil)

func (m *MinimumLegacyClearancePolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyClearancePolicyAdjuster) Adjust(item *LegacyClearancePolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLegacyClearancePolicyAdjuster struct {
	Percent float64
}

var _ LegacyClearancePolicyModifier = (*PercentLegacyClearancePolicyAdjuster)(nil)

func (p *PercentLegacyClearancePolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyClearancePolicyAdjuster) Adjust(item *LegacyClearancePolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LegacyClearancePolicyEngine runs the legacy clearance policy steps in order and keeps a trace of each.
type LegacyClearancePolicyEngine struct {
	Steps   []LegacyClearancePolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyClearancePolicyEngine) Price(item *LegacyClearancePolicy) float64 {
	current := item.ProjectedValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacyClearancePolicyEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyClearancePolicyEngine) EvaluateAll(items []*LegacyClearancePolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyClearancePolicyEngine() *LegacyClearancePolicyEngine {
	return &LegacyClearancePolicyEngine{
		Steps: []LegacyClearancePolicyModifier{
			&RoundingLegacyClearancePolicyAdjuster{Step: 0.05},
			&LegacyClearancePolicyThresholdOffsetAdjuster{Weight: 0.63},
			&TitleLegacyClearancePolicyAdjuster{Factors: map[string]float64{"south": 1.19}},
			&MinimumLegacyClearancePolicyAdjuster{Minimum: 18.4},
			&PercentLegacyClearancePolicyAdjuster{Percent: -16.6},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 10914.4,
	}
}

// LegacyClearancePolicyReport totals of legacy clearance policies by title.
type LegacyClearancePolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyClearancePolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyClearancePolicyReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyClearancePolicyReport(title string, items []*LegacyClearancePolicy, clockValue clock.Clock) *LegacyClearancePolicyReport {
	groups := collections.GroupBy(items, func(entry *LegacyClearancePolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyClearancePolicy) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyClearancePolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyClearancePolicyService moves legacy clearance policies through their life cycle and keeps a journal
// of what it did.
type LegacyClearancePolicyService struct {
	Store     LegacyClearancePolicyStore
	Validator *LegacyClearancePolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyClearancePolicyEngine
}

func (l *LegacyClearancePolicyService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyClearancePolicyService) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy clearance policy %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyClearancePolicyStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LegacyClearancePolicyService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy clearance policy %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyClearancePolicyStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LegacyClearancePolicyService) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy clearance policy %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyClearancePolicyService) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLegacyClearancePolicyService(store LegacyClearancePolicyStore, clockValue clock.Clock) *LegacyClearancePolicyService {
	return &LegacyClearancePolicyService{
		Store:     store,
		Validator: DefaultLegacyClearancePolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyClearancePolicyEngine(),
	}
}

func LegacyClearancePolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LegacyClearancePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func LegacyClearancePolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
