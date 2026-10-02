package entry

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultReconciliationBudgetStatus where a default reconciliation budget is in its life cycle.
type DefaultReconciliationBudgetStatus string

const (
	DefaultReconciliationBudgetStatusOpen     DefaultReconciliationBudgetStatus = "open"
	DefaultReconciliationBudgetStatusInReview DefaultReconciliationBudgetStatus = "in_review"
	DefaultReconciliationBudgetStatusResolved DefaultReconciliationBudgetStatus = "resolved"
	DefaultReconciliationBudgetStatusReopened DefaultReconciliationBudgetStatus = "reopened"
	DefaultReconciliationBudgetStatusArchived DefaultReconciliationBudgetStatus = "archived"
)

// DefaultReconciliationBudget is a default reconciliation budget. Its code is unique within a tenant.
type DefaultReconciliationBudget struct {
	Code      string
	Label     string
	ListPrice float64
	Capacity  int
	Source    string
	ExpiresAt int
	Revision  int
	Status    DefaultReconciliationBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultReconciliationBudget) IsTerminal() bool {
	switch d.Status {
	case DefaultReconciliationBudgetStatusArchived:
		return true
	}
	return false
}

func (d *DefaultReconciliationBudget) CanMoveTo(next DefaultReconciliationBudgetStatus) bool {
	switch d.Status {
	case DefaultReconciliationBudgetStatusOpen:
		return next == DefaultReconciliationBudgetStatusResolved || next == DefaultReconciliationBudgetStatusArchived
	case DefaultReconciliationBudgetStatusInReview:
		switch next {
		case DefaultReconciliationBudgetStatusResolved, DefaultReconciliationBudgetStatusArchived:
			return true
		}
		return false
	case DefaultReconciliationBudgetStatusResolved:
		return next == DefaultReconciliationBudgetStatusReopened
	case DefaultReconciliationBudgetStatusReopened:
		switch next {
		case DefaultReconciliationBudgetStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultReconciliationBudget) MoveTo(next DefaultReconciliationBudgetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default reconciliation budget %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	d.Revision += 1
	return nil
}

func (d *DefaultReconciliationBudget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DefaultReconciliationBudget) NetValue() float64 {
	return math.Round((d.ListPrice-float64(d.Revision))*100) / 100
}

func (d *DefaultReconciliationBudget) Copy() *DefaultReconciliationBudget {
	return &DefaultReconciliationBudget{
		Code:      d.Code,
		Label:     d.Label,
		ListPrice: d.ListPrice,
		Capacity:  d.Capacity,
		Source:    d.Source,
		ExpiresAt: d.ExpiresAt,
		Revision:  d.Revision,
		Status:    d.Status,
	}
}

func (d *DefaultReconciliationBudget) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDefaultReconciliationBudget starts a default reconciliation budget in status open.
func NewDefaultReconciliationBudget(code string, label string) *DefaultReconciliationBudget {
	return &DefaultReconciliationBudget{
		Code:      code,
		Label:     label,
		ListPrice: 0.0,
		Capacity:  0,
		Source:    "",
		ExpiresAt: 0,
		Revision:  0,
		Status:    DefaultReconciliationBudgetStatusOpen,
	}
}

// DefaultReconciliationBudgetRule is a rule a default reconciliation budget must pass. Check returns its
// problems, or none.
type DefaultReconciliationBudgetRule interface {
	Check(item *DefaultReconciliationBudget) []string
}

type DefaultReconciliationBudgetCodePrefixRule struct {
	Prefix string
}

var _ DefaultReconciliationBudgetRule = (*DefaultReconciliationBudgetCodePrefixRule)(nil)

func (d *DefaultReconciliationBudgetCodePrefixRule) Check(item *DefaultReconciliationBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultReconciliationBudgetAllowedSourceRule struct {
	Allowed []string
}

var _ DefaultReconciliationBudgetRule = (*DefaultReconciliationBudgetAllowedSourceRule)(nil)

func (d *DefaultReconciliationBudgetAllowedSourceRule) Check(item *DefaultReconciliationBudget) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is too long", item.Source)}
	}
	return []string{}
}

type DefaultReconciliationBudgetListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultReconciliationBudgetRule = (*DefaultReconciliationBudgetListPriceRangeRule)(nil)

func (d *DefaultReconciliationBudgetListPriceRangeRule) Check(item *DefaultReconciliationBudget) []string {
	value := item.ListPrice
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultReconciliationBudgetRevisionRangeRule struct {
	Min int
	Max int
}

var _ DefaultReconciliationBudgetRule = (*DefaultReconciliationBudgetRevisionRangeRule)(nil)

func (d *DefaultReconciliationBudgetRevisionRangeRule) Check(item *DefaultReconciliationBudget) []string {
	value := item.Revision
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultReconciliationBudgetValidator runs every rule of a default reconciliation budget.
type DefaultReconciliationBudgetValidator struct {
	Rules []DefaultReconciliationBudgetRule
}

func (d *DefaultReconciliationBudgetValidator) Validate(item *DefaultReconciliationBudget) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultReconciliationBudgetValidator) RequireValid(item *DefaultReconciliationBudget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultReconciliationBudgetValidator) ValidateAll(items []*DefaultReconciliationBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultReconciliationBudgetValidator() *DefaultReconciliationBudgetValidator {
	return &DefaultReconciliationBudgetValidator{
		Rules: []DefaultReconciliationBudgetRule{
			&DefaultReconciliationBudgetCodePrefixRule{Prefix: "X"},
			&DefaultReconciliationBudgetAllowedSourceRule{Allowed: []string{"legacy", "legacy"}},
			&DefaultReconciliationBudgetListPriceRangeRule{Min: 4.0, Max: 3183.9},
			&DefaultReconciliationBudgetRevisionRangeRule{Min: 32, Max: 80},
		},
	}
}

// DefaultReconciliationBudgetStore keeps default reconciliation budgets by code.
type DefaultReconciliationBudgetStore interface {
	Find(code string) (*DefaultReconciliationBudget, bool)
	Save(item *DefaultReconciliationBudget)
	Remove(code string) bool
	List() []*DefaultReconciliationBudget
}

// MemoryDefaultReconciliationBudgetStore keeps records in memory, in the order they were first saved.
type MemoryDefaultReconciliationBudgetStore struct {
	Items map[string]*DefaultReconciliationBudget
	Order []string
}

var _ DefaultReconciliationBudgetStore = (*MemoryDefaultReconciliationBudgetStore)(nil)

func (m *MemoryDefaultReconciliationBudgetStore) Find(code string) (*DefaultReconciliationBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultReconciliationBudgetStore) Save(item *DefaultReconciliationBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultReconciliationBudgetStore) Remove(code string) bool {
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

func (m *MemoryDefaultReconciliationBudgetStore) List() []*DefaultReconciliationBudget {
	out := []*DefaultReconciliationBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultReconciliationBudgetStore() DefaultReconciliationBudgetStore {
	return &MemoryDefaultReconciliationBudgetStore{
		Items: map[string]*DefaultReconciliationBudget{},
		Order: []string{},
	}
}

// CachedDefaultReconciliationBudgetStore serves reads from a short-lived cache in front of another store.
type CachedDefaultReconciliationBudgetStore struct {
	Inner  DefaultReconciliationBudgetStore
	Cache  *cache.TTLCache[*DefaultReconciliationBudget]
	Hits   int
	Misses int
}

var _ DefaultReconciliationBudgetStore = (*CachedDefaultReconciliationBudgetStore)(nil)

func (c *CachedDefaultReconciliationBudgetStore) Find(code string) (*DefaultReconciliationBudget, bool) {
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

func (c *CachedDefaultReconciliationBudgetStore) Save(item *DefaultReconciliationBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultReconciliationBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultReconciliationBudgetStore) List() []*DefaultReconciliationBudget {
	return c.Inner.List()
}

func NewCachedDefaultReconciliationBudgetStore(inner DefaultReconciliationBudgetStore, ttl int, clockValue clock.Clock) DefaultReconciliationBudgetStore {
	return &CachedDefaultReconciliationBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultReconciliationBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultReconciliationBudgetQuery selects default reconciliation budgets. Empty fields match all.
type DefaultReconciliationBudgetQuery struct {
	Source      string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (d *DefaultReconciliationBudgetQuery) Matches(item *DefaultReconciliationBudget) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
		return false
	}
	if item.Revision < d.MinRevision {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultReconciliationBudgetQuery) Apply(items []*DefaultReconciliationBudget) []*DefaultReconciliationBudget {
	matched := collections.Filter(items, func(candidate *DefaultReconciliationBudget) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultReconciliationBudgets(store DefaultReconciliationBudgetStore, query *DefaultReconciliationBudgetQuery) []*DefaultReconciliationBudget {
	return query.Apply(store.List())
}

// DefaultReconciliationBudgetStep is one step of the default reconciliation budget calculation.
type DefaultReconciliationBudgetStep interface {
	Describe() string
	Adjust(item *DefaultReconciliationBudget, value float64) float64
}

type SourceDefaultReconciliationBudgetAdjuster struct {
	Factors map[string]float64
}

var _ DefaultReconciliationBudgetStep = (*SourceDefaultReconciliationBudgetAdjuster)(nil)

func (s *SourceDefaultReconciliationBudgetAdjuster) Describe() string {
	return "by source"
}

func (s *SourceDefaultReconciliationBudgetAdjuster) Adjust(item *DefaultReconciliationBudget, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedDefaultReconciliationBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultReconciliationBudgetStep = (*FlaggedDefaultReconciliationBudgetAdjuster)(nil)

func (f *FlaggedDefaultReconciliationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultReconciliationBudgetAdjuster) Adjust(item *DefaultReconciliationBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredDefaultReconciliationBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultReconciliationBudgetStep = (*TieredDefaultReconciliationBudgetAdjuster)(nil)

func (tdrba *TieredDefaultReconciliationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdrba.Bounds))
}

func (tdrba *TieredDefaultReconciliationBudgetAdjuster) Adjust(item *DefaultReconciliationBudget, value float64) float64 {
	for index := range len(tdrba.Bounds) {
		if value <= tdrba.Bounds[index] && index < len(tdrba.Rates) {
			return value * tdrba.Rates[index]
		}
	}
	return value
}

type PercentDefaultReconciliationBudgetAdjuster struct {
	Percent float64
}

var _ DefaultReconciliationBudgetStep = (*PercentDefaultReconciliationBudgetAdjuster)(nil)

func (p *PercentDefaultReconciliationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultReconciliationBudgetAdjuster) Adjust(item *DefaultReconciliationBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultReconciliationBudgetEngine runs the default reconciliation budget steps in order and keeps a trace
// of each.
type DefaultReconciliationBudgetEngine struct {
	Steps   []DefaultReconciliationBudgetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultReconciliationBudgetEngine) Evaluate(item *DefaultReconciliationBudget) float64 {
	current := item.NetValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultReconciliationBudgetEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultReconciliationBudgetEngine) EvaluateAll(items []*DefaultReconciliationBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultReconciliationBudgetEngine(flagsValue *flags.Registry) *DefaultReconciliationBudgetEngine {
	return &DefaultReconciliationBudgetEngine{
		Steps: []DefaultReconciliationBudgetStep{
			&SourceDefaultReconciliationBudgetAdjuster{Factors: map[string]float64{"south": 1.05}},
			&FlaggedDefaultReconciliationBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "default-reconciliation-budget-manual",
				Percent: 2.6,
			},
			&TieredDefaultReconciliationBudgetAdjuster{
				Bounds: []float64{2418.0, 2650.0, 5510.0, 6129.0},
				Rates:  []float64{1.16, 0.88, 0.97, 0.99},
			},
			&PercentDefaultReconciliationBudgetAdjuster{Percent: -3.7},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 71421.1,
	}
}

// DefaultReconciliationBudgetReport totals of default reconciliation budgets by source.
type DefaultReconciliationBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultReconciliationBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultReconciliationBudgetReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"source", "count", "total", "share"})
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

func BuildDefaultReconciliationBudgetReport(title string, items []*DefaultReconciliationBudget, clockValue clock.Clock) *DefaultReconciliationBudgetReport {
	groups := collections.GroupBy(items, func(entryValue *DefaultReconciliationBudget) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *DefaultReconciliationBudget) float64 { return entryValue.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultReconciliationBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultReconciliationBudgetCoordinator moves default reconciliation budgets through their life cycle and
// keeps a journal of what it did.
type DefaultReconciliationBudgetCoordinator struct {
	Store     DefaultReconciliationBudgetStore
	Validator *DefaultReconciliationBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultReconciliationBudgetEngine
}

func (d *DefaultReconciliationBudgetCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultReconciliationBudgetCoordinator) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default reconciliation budget %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultReconciliationBudgetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (d *DefaultReconciliationBudgetCoordinator) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default reconciliation budget %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultReconciliationBudgetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (d *DefaultReconciliationBudgetCoordinator) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default reconciliation budget %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultReconciliationBudgetCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewDefaultReconciliationBudgetCoordinator(store DefaultReconciliationBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultReconciliationBudgetCoordinator {
	return &DefaultReconciliationBudgetCoordinator{
		Store:     store,
		Validator: DefaultDefaultReconciliationBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultReconciliationBudgetEngine(flagsValue),
	}
}

func DefaultReconciliationBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// DefaultReconciliationBudgetBudgetFit counts how many amounts fit in a budget of 91337.0, in order.
func DefaultReconciliationBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91337.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
