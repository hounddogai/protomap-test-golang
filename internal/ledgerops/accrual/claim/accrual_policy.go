package claim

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

// AccrualPolicyRule is a rule a accrual policy must pass. Check returns its problems, or none.
type AccrualPolicyRule interface {
	Check(item *AccrualPolicy) []string
}

type AccrualPolicyCodePrefixRule struct {
	Prefix string
}

var _ AccrualPolicyRule = (*AccrualPolicyCodePrefixRule)(nil)

func (a *AccrualPolicyCodePrefixRule) Check(item *AccrualPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualPolicyRateRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualPolicyRule = (*AccrualPolicyRateRangeRule)(nil)

func (a *AccrualPolicyRateRangeRule) Check(item *AccrualPolicy) []string {
	value := item.Rate
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualPolicyTitleLengthRule struct {
	MaxLength int
}

var _ AccrualPolicyRule = (*AccrualPolicyTitleLengthRule)(nil)

func (a *AccrualPolicyTitleLengthRule) Check(item *AccrualPolicy) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualPolicyUnitLengthRule struct {
	MaxLength int
}

var _ AccrualPolicyRule = (*AccrualPolicyUnitLengthRule)(nil)

func (a *AccrualPolicyUnitLengthRule) Check(item *AccrualPolicy) []string {
	size := len(item.Unit)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualPolicyBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ AccrualPolicyRule = (*AccrualPolicyBatchSizeRangeRule)(nil)

func (a *AccrualPolicyBatchSizeRangeRule) Check(item *AccrualPolicy) []string {
	value := item.BatchSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AccrualPolicyValidator runs every rule of a accrual policy.
type AccrualPolicyValidator struct {
	Rules []AccrualPolicyRule
}

func (a *AccrualPolicyValidator) Validate(item *AccrualPolicy) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualPolicyValidator) RequireValid(item *AccrualPolicy) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualPolicyValidator) ValidateAll(items []*AccrualPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualPolicyValidator() *AccrualPolicyValidator {
	return &AccrualPolicyValidator{
		Rules: []AccrualPolicyRule{
			&AccrualPolicyCodePrefixRule{Prefix: "OPS"},
			&AccrualPolicyRateRangeRule{Min: 0.1, Max: 3585.5},
			&AccrualPolicyTitleLengthRule{MaxLength: 86400},
			&AccrualPolicyUnitLengthRule{MaxLength: 3600},
			&AccrualPolicyBatchSizeRangeRule{Min: 16, Max: 64},
		},
	}
}

// AccrualPolicyStore keeps accrual policies by code.
type AccrualPolicyStore interface {
	Find(code string) (*AccrualPolicy, bool)
	Save(item *AccrualPolicy)
	Remove(code string) bool
	List() []*AccrualPolicy
}

// MemoryAccrualPolicyStore keeps records in memory, in the order they were first saved.
type MemoryAccrualPolicyStore struct {
	Items map[string]*AccrualPolicy
	Order []string
}

var _ AccrualPolicyStore = (*MemoryAccrualPolicyStore)(nil)

func (m *MemoryAccrualPolicyStore) Find(code string) (*AccrualPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualPolicyStore) Save(item *AccrualPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualPolicyStore) Remove(code string) bool {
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

func (m *MemoryAccrualPolicyStore) List() []*AccrualPolicy {
	out := []*AccrualPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualPolicyStore() AccrualPolicyStore {
	return &MemoryAccrualPolicyStore{Items: map[string]*AccrualPolicy{}, Order: []string{}}
}

// CachedAccrualPolicyStore serves reads from a short-lived cache in front of another store.
type CachedAccrualPolicyStore struct {
	Inner  AccrualPolicyStore
	Cache  *cache.TTLCache[*AccrualPolicy]
	Hits   int
	Misses int
}

var _ AccrualPolicyStore = (*CachedAccrualPolicyStore)(nil)

func (c *CachedAccrualPolicyStore) Find(code string) (*AccrualPolicy, bool) {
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

func (c *CachedAccrualPolicyStore) Save(item *AccrualPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualPolicyStore) List() []*AccrualPolicy {
	return c.Inner.List()
}

func NewCachedAccrualPolicyStore(inner AccrualPolicyStore, ttl int, clockValue clock.Clock) AccrualPolicyStore {
	return &CachedAccrualPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualPolicyQuery selects accrual policies. Empty fields match all.
type AccrualPolicyQuery struct {
	Unit        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (a *AccrualPolicyQuery) Matches(item *AccrualPolicy) bool {
	if a.Unit != "" && text.Normalize(item.Unit) != text.Normalize(a.Unit) {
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

func (a *AccrualPolicyQuery) Apply(items []*AccrualPolicy) []*AccrualPolicy {
	matched := collections.Filter(items, func(candidate *AccrualPolicy) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualPolicies(store AccrualPolicyStore, query *AccrualPolicyQuery) []*AccrualPolicy {
	return query.Apply(store.List())
}

// AccrualPolicyReport totals of accrual policies by unit.
type AccrualPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualPolicyReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualPolicyReport(title string, items []*AccrualPolicy, clockValue clock.Clock) *AccrualPolicyReport {
	groups := collections.GroupBy(items, func(entry *AccrualPolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualPolicy) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualPolicyManager moves accrual policies through their life cycle and keeps a journal of what it did.
type AccrualPolicyManager struct {
	Store     AccrualPolicyStore
	Validator *AccrualPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AccrualPolicyManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualPolicyManager) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual policy %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualPolicyStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AccrualPolicyManager) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual policy %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualPolicyStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AccrualPolicyManager) Sweep(cutoff int) int {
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

func NewAccrualPolicyManager(store AccrualPolicyStore, clockValue clock.Clock) *AccrualPolicyManager {
	return &AccrualPolicyManager{
		Store:     store,
		Validator: DefaultAccrualPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeAccrualPolicy runs the default retry policy against a probe that succeeds late.
func ProbeAccrualPolicy() int {
	policy := retry.DefaultPolicy("accrual-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AccrualPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// NormalizeAccrualPolicyCode puts a accrual policy code in its canonical AP- form.
func NormalizeAccrualPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AP-") {
		return clean
	}
	return fmt.Sprintf("AP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// AccrualPolicyBudgetFit counts how many amounts fit in a budget of 1814.0, in order.
func AccrualPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1814.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
