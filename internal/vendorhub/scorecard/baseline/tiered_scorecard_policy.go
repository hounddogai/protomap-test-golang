package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredScorecardPolicyRule is a rule a tiered scorecard policy must pass. Check returns its problems, or
// none.
type TieredScorecardPolicyRule interface {
	Check(item *TieredScorecardPolicy) []string
}

type TieredScorecardPolicyRequiredNameRule struct {
	Message string
}

var _ TieredScorecardPolicyRule = (*TieredScorecardPolicyRequiredNameRule)(nil)

func (tsprnr *TieredScorecardPolicyRequiredNameRule) Check(item *TieredScorecardPolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tsprnr.Message}
	}
	return []string{}
}

type TieredScorecardPolicyRequiredCodeRule struct {
	Message string
}

var _ TieredScorecardPolicyRule = (*TieredScorecardPolicyRequiredCodeRule)(nil)

func (tsprcr *TieredScorecardPolicyRequiredCodeRule) Check(item *TieredScorecardPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tsprcr.Message}
	}
	return []string{}
}

type TieredScorecardPolicyThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ TieredScorecardPolicyRule = (*TieredScorecardPolicyThresholdRangeRule)(nil)

func (tsptrr *TieredScorecardPolicyThresholdRangeRule) Check(item *TieredScorecardPolicy) []string {
	value := item.Threshold
	if value < tsptrr.Min || value > tsptrr.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, tsptrr.Min, tsptrr.Max)}
	}
	return []string{}
}

type TieredScorecardPolicyAllowedCodeRule struct {
	Allowed []string
}

var _ TieredScorecardPolicyRule = (*TieredScorecardPolicyAllowedCodeRule)(nil)

func (tspacr *TieredScorecardPolicyAllowedCodeRule) Check(item *TieredScorecardPolicy) []string {
	if len(tspacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tspacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

// TieredScorecardPolicyValidator runs every rule of a tiered scorecard policy.
type TieredScorecardPolicyValidator struct {
	Rules []TieredScorecardPolicyRule
}

func (tspv *TieredScorecardPolicyValidator) Validate(item *TieredScorecardPolicy) []string {
	problems := []string{}
	for _, rule := range tspv.Rules {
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

func (tspv *TieredScorecardPolicyValidator) RequireValid(item *TieredScorecardPolicy) error {
	problems := tspv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tspv *TieredScorecardPolicyValidator) ValidateAll(items []*TieredScorecardPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tspv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredScorecardPolicyValidator() *TieredScorecardPolicyValidator {
	return &TieredScorecardPolicyValidator{
		Rules: []TieredScorecardPolicyRule{
			&TieredScorecardPolicyRequiredNameRule{Message: "tiered scorecard policy needs this field"},
			&TieredScorecardPolicyRequiredCodeRule{Message: "tiered scorecard policy needs this field"},
			&TieredScorecardPolicyThresholdRangeRule{Min: 3.7, Max: 2480.8},
			&TieredScorecardPolicyAllowedCodeRule{Allowed: []string{"lenient", "adaptive", "strict"}},
		},
	}
}

// TieredScorecardPolicyStore keeps tiered scorecard policies by code.
type TieredScorecardPolicyStore interface {
	Find(code string) (*TieredScorecardPolicy, bool)
	Save(item *TieredScorecardPolicy)
	Remove(code string) bool
	List() []*TieredScorecardPolicy
}

// MemoryTieredScorecardPolicyStore keeps records in memory, in the order they were first saved.
type MemoryTieredScorecardPolicyStore struct {
	Items map[string]*TieredScorecardPolicy
	Order []string
}

var _ TieredScorecardPolicyStore = (*MemoryTieredScorecardPolicyStore)(nil)

func (m *MemoryTieredScorecardPolicyStore) Find(code string) (*TieredScorecardPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredScorecardPolicyStore) Save(item *TieredScorecardPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredScorecardPolicyStore) Remove(code string) bool {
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

func (m *MemoryTieredScorecardPolicyStore) List() []*TieredScorecardPolicy {
	out := []*TieredScorecardPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredScorecardPolicyStore() TieredScorecardPolicyStore {
	return &MemoryTieredScorecardPolicyStore{Items: map[string]*TieredScorecardPolicy{}, Order: []string{}}
}

// CachedTieredScorecardPolicyStore serves reads from a short-lived cache in front of another store.
type CachedTieredScorecardPolicyStore struct {
	Inner  TieredScorecardPolicyStore
	Cache  *cache.TTLCache[*TieredScorecardPolicy]
	Hits   int
	Misses int
}

var _ TieredScorecardPolicyStore = (*CachedTieredScorecardPolicyStore)(nil)

func (c *CachedTieredScorecardPolicyStore) Find(code string) (*TieredScorecardPolicy, bool) {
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

func (c *CachedTieredScorecardPolicyStore) Save(item *TieredScorecardPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredScorecardPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredScorecardPolicyStore) List() []*TieredScorecardPolicy {
	return c.Inner.List()
}

func NewCachedTieredScorecardPolicyStore(inner TieredScorecardPolicyStore, ttl int, clockValue clock.Clock) TieredScorecardPolicyStore {
	return &CachedTieredScorecardPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredScorecardPolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredScorecardPolicyQuery selects tiered scorecard policies. Empty fields match all.
type TieredScorecardPolicyQuery struct {
	Category    string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (tspq *TieredScorecardPolicyQuery) Matches(item *TieredScorecardPolicy) bool {
	if tspq.Category != "" && text.Normalize(item.Category) != text.Normalize(tspq.Category) {
		return false
	}
	if item.Discount < tspq.MinDiscount {
		return false
	}
	if len(tspq.Statuses) > 0 && !slices.Contains(tspq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tspq *TieredScorecardPolicyQuery) Apply(items []*TieredScorecardPolicy) []*TieredScorecardPolicy {
	matched := collections.Filter(items, func(candidate *TieredScorecardPolicy) bool { return tspq.Matches(candidate) })
	if tspq.Limit > 0 && len(matched) > tspq.Limit {
		return collections.Take(matched, tspq.Limit)
	}
	return matched
}

func FindTieredScorecardPolicies(store TieredScorecardPolicyStore, query *TieredScorecardPolicyQuery) []*TieredScorecardPolicy {
	return query.Apply(store.List())
}

// TieredScorecardPolicyModifier is one step of the tiered scorecard policy calculation.
type TieredScorecardPolicyModifier interface {
	Describe() string
	Adjust(item *TieredScorecardPolicy, value float64) float64
}

type PercentTieredScorecardPolicyAdjuster struct {
	Percent float64
}

var _ TieredScorecardPolicyModifier = (*PercentTieredScorecardPolicyAdjuster)(nil)

func (p *PercentTieredScorecardPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredScorecardPolicyAdjuster) Adjust(item *TieredScorecardPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapTieredScorecardPolicyAdjuster struct {
	Cap float64
}

var _ TieredScorecardPolicyModifier = (*CapTieredScorecardPolicyAdjuster)(nil)

func (c *CapTieredScorecardPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredScorecardPolicyAdjuster) Adjust(item *TieredScorecardPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type TieredTieredScorecardPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredScorecardPolicyModifier = (*TieredTieredScorecardPolicyAdjuster)(nil)

func (ttspa *TieredTieredScorecardPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttspa.Bounds))
}

func (ttspa *TieredTieredScorecardPolicyAdjuster) Adjust(item *TieredScorecardPolicy, value float64) float64 {
	for index := range len(ttspa.Bounds) {
		if value <= ttspa.Bounds[index] && index < len(ttspa.Rates) {
			return value * ttspa.Rates[index]
		}
	}
	return value
}

type FlaggedTieredScorecardPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredScorecardPolicyModifier = (*FlaggedTieredScorecardPolicyAdjuster)(nil)

func (f *FlaggedTieredScorecardPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredScorecardPolicyAdjuster) Adjust(item *TieredScorecardPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredScorecardPolicyBudgetOffsetAdjuster struct {
	Weight float64
}

var _ TieredScorecardPolicyModifier = (*TieredScorecardPolicyBudgetOffsetAdjuster)(nil)

func (tspboa *TieredScorecardPolicyBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", tspboa.Weight)
}

func (tspboa *TieredScorecardPolicyBudgetOffsetAdjuster) Adjust(item *TieredScorecardPolicy, value float64) float64 {
	return value + item.Budget*tspboa.Weight
}

type CategoryTieredScorecardPolicyAdjuster struct {
	Factors map[string]float64
}

var _ TieredScorecardPolicyModifier = (*CategoryTieredScorecardPolicyAdjuster)(nil)

func (c *CategoryTieredScorecardPolicyAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryTieredScorecardPolicyAdjuster) Adjust(item *TieredScorecardPolicy, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TieredScorecardPolicyEngine runs the tiered scorecard policy steps in order and keeps a trace of each.
type TieredScorecardPolicyEngine struct {
	Steps   []TieredScorecardPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tspe *TieredScorecardPolicyEngine) Evaluate(item *TieredScorecardPolicy) float64 {
	current := item.WeightedExposure()
	tspe.Trace = []string{}
	for _, step := range tspe.Steps {
		next := step.Adjust(item, current)
		tspe.Trace = append(tspe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tspe.Floor, tspe.Ceiling)
}

func (tspe *TieredScorecardPolicyEngine) Explain() string {
	return strings.Join(tspe.Trace, "\n")
}

func (tspe *TieredScorecardPolicyEngine) EvaluateAll(items []*TieredScorecardPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tspe.Evaluate(item)
	}
	return results
}

func DefaultTieredScorecardPolicyEngine(flagsValue *flags.Registry) *TieredScorecardPolicyEngine {
	return &TieredScorecardPolicyEngine{
		Steps: []TieredScorecardPolicyModifier{
			&PercentTieredScorecardPolicyAdjuster{Percent: -0.8},
			&CapTieredScorecardPolicyAdjuster{Cap: 38641.0},
			&TieredTieredScorecardPolicyAdjuster{Bounds: []float64{354.0, 4341.0}, Rates: []float64{1.13, 0.88}},
			&FlaggedTieredScorecardPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-scorecard-policy-regional",
				Percent: -7.0,
			},
			&TieredScorecardPolicyBudgetOffsetAdjuster{Weight: 0.13},
			&CategoryTieredScorecardPolicyAdjuster{Factors: map[string]float64{"central": 1.3}},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 60973.2,
	}
}

// TieredScorecardPolicyReport totals of tiered scorecard policies by category.
type TieredScorecardPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tspr *TieredScorecardPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tspr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tspr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tspr *TieredScorecardPolicyReport) Render() string {
	tableValue := table.NewTable(tspr.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tspr.Totals)) {
		total := tspr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tspr.Totals)) {
		total := tspr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tspr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredScorecardPolicyReport(title string, items []*TieredScorecardPolicy, clockValue clock.Clock) *TieredScorecardPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &TieredScorecardPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredScorecardPolicyCoordinator moves tiered scorecard policies through their life cycle and keeps a
// journal of what it did.
type TieredScorecardPolicyCoordinator struct {
	Store     TieredScorecardPolicyStore
	Validator *TieredScorecardPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredScorecardPolicyEngine
}

func (tspc *TieredScorecardPolicyCoordinator) note(message string) {
	tspc.Journal = append(tspc.Journal, fmt.Sprintf("%v %v", tspc.Clock.Now(), message))
}

func (tspc *TieredScorecardPolicyCoordinator) Open(code string) error {
	item, ok := tspc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered scorecard policy %v not found", code)
	}
	if err := tspc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredScorecardPolicyStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tspc.Store.Save(item)
	tspc.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tspc *TieredScorecardPolicyCoordinator) Complete(code string, reason string) error {
	item, ok := tspc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered scorecard policy %v not found", code)
	}
	if item.IsTerminal() {
		tspc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredScorecardPolicyStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tspc.Store.Save(item)
	tspc.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tspc *TieredScorecardPolicyCoordinator) Score(code string) (float64, error) {
	item, ok := tspc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered scorecard policy %v not found", code)
	}
	result := tspc.Engine.Evaluate(item)
	tspc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tspc *TieredScorecardPolicyCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tspc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tspc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tspc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredScorecardPolicyCoordinator(store TieredScorecardPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *TieredScorecardPolicyCoordinator {
	return &TieredScorecardPolicyCoordinator{
		Store:     store,
		Validator: DefaultTieredScorecardPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredScorecardPolicyEngine(flagsValue),
	}
}

func TieredScorecardPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// TieredScorecardPolicyBudgetFit counts how many amounts fit in a budget of 19335.0, in order.
func TieredScorecardPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19335.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
