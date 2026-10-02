package agreement

import (
	"fmt"
	"maps"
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

// FunnelPolicyRule is a rule a funnel policy must pass. Check returns its problems, or none.
type FunnelPolicyRule interface {
	Check(item *FunnelPolicy) []string
}

type FunnelPolicyPhoneLengthRule struct {
	MaxLength int
}

var _ FunnelPolicyRule = (*FunnelPolicyPhoneLengthRule)(nil)

func (f *FunnelPolicyPhoneLengthRule) Check(item *FunnelPolicy) []string {
	size := len(item.Phone)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelPolicyBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ FunnelPolicyRule = (*FunnelPolicyBasketSizeRangeRule)(nil)

func (f *FunnelPolicyBasketSizeRangeRule) Check(item *FunnelPolicy) []string {
	value := item.BasketSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelPolicyRequiredCodeRule struct {
	Message string
}

var _ FunnelPolicyRule = (*FunnelPolicyRequiredCodeRule)(nil)

func (f *FunnelPolicyRequiredCodeRule) Check(item *FunnelPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelPolicyCodePrefixRule struct {
	Prefix string
}

var _ FunnelPolicyRule = (*FunnelPolicyCodePrefixRule)(nil)

func (f *FunnelPolicyCodePrefixRule) Check(item *FunnelPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FunnelPolicyValidator runs every rule of a funnel policy.
type FunnelPolicyValidator struct {
	Rules []FunnelPolicyRule
}

func (f *FunnelPolicyValidator) Validate(item *FunnelPolicy) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelPolicyValidator) RequireValid(item *FunnelPolicy) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelPolicyValidator) ValidateAll(items []*FunnelPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelPolicyValidator() *FunnelPolicyValidator {
	return &FunnelPolicyValidator{
		Rules: []FunnelPolicyRule{
			&FunnelPolicyPhoneLengthRule{MaxLength: 32},
			&FunnelPolicyBasketSizeRangeRule{Min: 120, Max: 3600},
			&FunnelPolicyRequiredCodeRule{Message: "funnel policy needs a value"},
			&FunnelPolicyCodePrefixRule{Prefix: "REF"},
		},
	}
}

// FunnelPolicyStore keeps funnel policies by code.
type FunnelPolicyStore interface {
	Find(code string) (*FunnelPolicy, bool)
	Save(item *FunnelPolicy)
	Remove(code string) bool
	List() []*FunnelPolicy
}

// MemoryFunnelPolicyStore keeps records in memory, in the order they were first saved.
type MemoryFunnelPolicyStore struct {
	Items map[string]*FunnelPolicy
	Order []string
}

var _ FunnelPolicyStore = (*MemoryFunnelPolicyStore)(nil)

func (m *MemoryFunnelPolicyStore) Find(code string) (*FunnelPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelPolicyStore) Save(item *FunnelPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelPolicyStore) Remove(code string) bool {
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

func (m *MemoryFunnelPolicyStore) List() []*FunnelPolicy {
	out := []*FunnelPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelPolicyStore() FunnelPolicyStore {
	return &MemoryFunnelPolicyStore{Items: map[string]*FunnelPolicy{}, Order: []string{}}
}

// CachedFunnelPolicyStore serves reads from a short-lived cache in front of another store.
type CachedFunnelPolicyStore struct {
	Inner  FunnelPolicyStore
	Cache  *cache.TTLCache[*FunnelPolicy]
	Hits   int
	Misses int
}

var _ FunnelPolicyStore = (*CachedFunnelPolicyStore)(nil)

func (c *CachedFunnelPolicyStore) Find(code string) (*FunnelPolicy, bool) {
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

func (c *CachedFunnelPolicyStore) Save(item *FunnelPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelPolicyStore) List() []*FunnelPolicy {
	return c.Inner.List()
}

func NewCachedFunnelPolicyStore(inner FunnelPolicyStore, ttl int, clockValue clock.Clock) FunnelPolicyStore {
	return &CachedFunnelPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelPolicyQuery selects funnel policies. Empty fields match all.
type FunnelPolicyQuery struct {
	Label       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (f *FunnelPolicyQuery) Matches(item *FunnelPolicy) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Sequence < f.MinSequence {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelPolicyQuery) Apply(items []*FunnelPolicy) []*FunnelPolicy {
	matched := collections.Filter(items, func(candidate *FunnelPolicy) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelPolicies(store FunnelPolicyStore, query *FunnelPolicyQuery) []*FunnelPolicy {
	return query.Apply(store.List())
}

// FunnelPolicyModifier is one step of the funnel policy calculation.
type FunnelPolicyModifier interface {
	Describe() string
	Adjust(item *FunnelPolicy, value float64) float64
}

type TieredFunnelPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelPolicyModifier = (*TieredFunnelPolicyAdjuster)(nil)

func (tfpa *TieredFunnelPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfpa.Bounds))
}

func (tfpa *TieredFunnelPolicyAdjuster) Adjust(item *FunnelPolicy, value float64) float64 {
	for index := range len(tfpa.Bounds) {
		if value <= tfpa.Bounds[index] && index < len(tfpa.Rates) {
			return value * tfpa.Rates[index]
		}
	}
	return value
}

type FunnelPolicyVersionOffsetAdjuster struct {
	Weight float64
}

var _ FunnelPolicyModifier = (*FunnelPolicyVersionOffsetAdjuster)(nil)

func (f *FunnelPolicyVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", f.Weight)
}

func (f *FunnelPolicyVersionOffsetAdjuster) Adjust(item *FunnelPolicy, value float64) float64 {
	return value + float64(item.Version)*f.Weight
}

type PercentFunnelPolicyAdjuster struct {
	Percent float64
}

var _ FunnelPolicyModifier = (*PercentFunnelPolicyAdjuster)(nil)

func (p *PercentFunnelPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelPolicyAdjuster) Adjust(item *FunnelPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FunnelPolicyEngine runs the funnel policy steps in order and keeps a trace of each.
type FunnelPolicyEngine struct {
	Steps   []FunnelPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelPolicyEngine) Evaluate(item *FunnelPolicy) float64 {
	current := item.AdjustedValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FunnelPolicyEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelPolicyEngine) EvaluateAll(items []*FunnelPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFunnelPolicyEngine() *FunnelPolicyEngine {
	return &FunnelPolicyEngine{
		Steps: []FunnelPolicyModifier{
			&TieredFunnelPolicyAdjuster{Bounds: []float64{2808.0, 8688.0}, Rates: []float64{1.16, 0.93}},
			&FunnelPolicyVersionOffsetAdjuster{Weight: 1.57},
			&PercentFunnelPolicyAdjuster{Percent: 18.9},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 57071.9,
	}
}

// FunnelPolicyView how screens and exports show a funnel policy.
type FunnelPolicyView struct {
	CodeText       string
	Label          string
	BasketSizeText string
	Phone          string
	Sequence       string
	Version        string
	StatusLabel    string
}

func ToFunnelPolicyView(item *FunnelPolicy) *FunnelPolicyView {
	return &FunnelPolicyView{
		CodeText:       item.Code,
		Label:          text.Truncate(item.Label, 120),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Phone:          text.Truncate(item.Phone, 40),
		Sequence:       strconv.Itoa(item.Sequence),
		Version:        strconv.Itoa(item.Version),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelPolicyViews(items []*FunnelPolicy) []*FunnelPolicyView {
	views := []*FunnelPolicyView{}
	for _, item := range items {
		views = append(views, ToFunnelPolicyView(item))
	}
	return views
}

func SumFunnelPolicyView(view *FunnelPolicyView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedSequence) + float64(parsedVersion), nil
}

// FunnelPolicyReport totals of funnel policies by label.
type FunnelPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelPolicyReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFunnelPolicyReport(title string, items []*FunnelPolicy, clockValue clock.Clock) *FunnelPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &FunnelPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FunnelPolicyService moves funnel policies through their life cycle and keeps a journal of what it did.
type FunnelPolicyService struct {
	Store     FunnelPolicyStore
	Validator *FunnelPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelPolicyEngine
}

func (f *FunnelPolicyService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelPolicyService) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel policy %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelPolicyStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FunnelPolicyService) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel policy %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelPolicyStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FunnelPolicyService) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel policy %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelPolicyService) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFunnelPolicyService(store FunnelPolicyStore, clockValue clock.Clock) *FunnelPolicyService {
	return &FunnelPolicyService{
		Store:     store,
		Validator: DefaultFunnelPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelPolicyEngine(),
	}
}

// ProbeFunnelPolicy runs the default retry policy against a probe that succeeds late.
func ProbeFunnelPolicy() int {
	policy := retry.DefaultPolicy("funnel-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeFunnelPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FunnelPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
