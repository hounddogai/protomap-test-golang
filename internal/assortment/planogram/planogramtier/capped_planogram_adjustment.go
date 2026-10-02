package planogramtier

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

// CappedPlanogramAdjustmentStatus where a capped planogram adjustment is in its life cycle.
type CappedPlanogramAdjustmentStatus string

const (
	CappedPlanogramAdjustmentStatusIdle     CappedPlanogramAdjustmentStatus = "idle"
	CappedPlanogramAdjustmentStatusWarming  CappedPlanogramAdjustmentStatus = "warming"
	CappedPlanogramAdjustmentStatusReady    CappedPlanogramAdjustmentStatus = "ready"
	CappedPlanogramAdjustmentStatusDraining CappedPlanogramAdjustmentStatus = "draining"
	CappedPlanogramAdjustmentStatusStopped  CappedPlanogramAdjustmentStatus = "stopped"
)

// CappedPlanogramAdjustment is a capped planogram adjustment. Its code is unique within a tenant.
type CappedPlanogramAdjustment struct {
	Code     string
	Name     string
	Cost     float64
	Active   bool
	Budget   float64
	Amount   float64
	Timezone string
	Reviewer string
	Pinned   bool
	Status   CappedPlanogramAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPlanogramAdjustment) IsTerminal() bool {
	switch c.Status {
	case CappedPlanogramAdjustmentStatusStopped:
		return true
	}
	return false
}

func (c *CappedPlanogramAdjustment) CanMoveTo(next CappedPlanogramAdjustmentStatus) bool {
	switch c.Status {
	case CappedPlanogramAdjustmentStatusIdle:
		switch next {
		case CappedPlanogramAdjustmentStatusDraining, CappedPlanogramAdjustmentStatusStopped:
			return true
		}
		return false
	case CappedPlanogramAdjustmentStatusWarming:
		return next == CappedPlanogramAdjustmentStatusReady || next == CappedPlanogramAdjustmentStatusStopped
	case CappedPlanogramAdjustmentStatusReady:
		switch next {
		case CappedPlanogramAdjustmentStatusDraining, CappedPlanogramAdjustmentStatusStopped:
			return true
		}
		return false
	case CappedPlanogramAdjustmentStatusDraining:
		switch next {
		case CappedPlanogramAdjustmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CappedPlanogramAdjustment) MoveTo(next CappedPlanogramAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped planogram adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedPlanogramAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "capped planogram adjustment", c.Code)
}

func (c *CappedPlanogramAdjustment) ProjectedVolume() float64 {
	return math.Round(c.Cost*c.Budget*100) / 100
}

func (c *CappedPlanogramAdjustment) Copy() *CappedPlanogramAdjustment {
	return &CappedPlanogramAdjustment{
		Code:     c.Code,
		Name:     c.Name,
		Cost:     c.Cost,
		Active:   c.Active,
		Budget:   c.Budget,
		Amount:   c.Amount,
		Timezone: c.Timezone,
		Reviewer: c.Reviewer,
		Pinned:   c.Pinned,
		Status:   c.Status,
	}
}

func (c *CappedPlanogramAdjustment) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCappedPlanogramAdjustment starts a capped planogram adjustment in status idle.
func NewCappedPlanogramAdjustment(code string, name string) *CappedPlanogramAdjustment {
	return &CappedPlanogramAdjustment{
		Code:     code,
		Name:     name,
		Cost:     0.0,
		Active:   false,
		Budget:   0.0,
		Amount:   0.0,
		Timezone: "",
		Reviewer: "",
		Pinned:   false,
		Status:   CappedPlanogramAdjustmentStatusIdle,
	}
}

// CappedPlanogramAdjustmentRule is a rule a capped planogram adjustment must pass. Check returns its
// problems, or none.
type CappedPlanogramAdjustmentRule interface {
	Check(item *CappedPlanogramAdjustment) []string
}

type CappedPlanogramAdjustmentBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ CappedPlanogramAdjustmentRule = (*CappedPlanogramAdjustmentBudgetRangeRule)(nil)

func (c *CappedPlanogramAdjustmentBudgetRangeRule) Check(item *CappedPlanogramAdjustment) []string {
	value := item.Budget
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedPlanogramAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ CappedPlanogramAdjustmentRule = (*CappedPlanogramAdjustmentCodePrefixRule)(nil)

func (c *CappedPlanogramAdjustmentCodePrefixRule) Check(item *CappedPlanogramAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedPlanogramAdjustmentTimezoneLengthRule struct {
	MaxLength int
}

var _ CappedPlanogramAdjustmentRule = (*CappedPlanogramAdjustmentTimezoneLengthRule)(nil)

func (c *CappedPlanogramAdjustmentTimezoneLengthRule) Check(item *CappedPlanogramAdjustment) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedPlanogramAdjustmentActiveGuardRule struct {
	Limit float64
}

var _ CappedPlanogramAdjustmentRule = (*CappedPlanogramAdjustmentActiveGuardRule)(nil)

func (c *CappedPlanogramAdjustmentActiveGuardRule) Check(item *CappedPlanogramAdjustment) []string {
	if item.Active && item.Cost > c.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while active", item.Cost, c.Limit)}
	}
	return []string{}
}

// CappedPlanogramAdjustmentValidator runs every rule of a capped planogram adjustment.
type CappedPlanogramAdjustmentValidator struct {
	Rules []CappedPlanogramAdjustmentRule
}

func (c *CappedPlanogramAdjustmentValidator) Validate(item *CappedPlanogramAdjustment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedPlanogramAdjustmentValidator) RequireValid(item *CappedPlanogramAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPlanogramAdjustmentValidator) ValidateAll(items []*CappedPlanogramAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPlanogramAdjustmentValidator() *CappedPlanogramAdjustmentValidator {
	return &CappedPlanogramAdjustmentValidator{
		Rules: []CappedPlanogramAdjustmentRule{
			&CappedPlanogramAdjustmentBudgetRangeRule{Min: 8.6, Max: 4686.4},
			&CappedPlanogramAdjustmentCodePrefixRule{Prefix: "REF"},
			&CappedPlanogramAdjustmentTimezoneLengthRule{MaxLength: 64},
			&CappedPlanogramAdjustmentActiveGuardRule{Limit: 9.9},
		},
	}
}

// CappedPlanogramAdjustmentStore keeps capped planogram adjustments by code.
type CappedPlanogramAdjustmentStore interface {
	Find(code string) (*CappedPlanogramAdjustment, bool)
	Save(item *CappedPlanogramAdjustment)
	Remove(code string) bool
	List() []*CappedPlanogramAdjustment
}

// MemoryCappedPlanogramAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryCappedPlanogramAdjustmentStore struct {
	Items map[string]*CappedPlanogramAdjustment
	Order []string
}

var _ CappedPlanogramAdjustmentStore = (*MemoryCappedPlanogramAdjustmentStore)(nil)

func (m *MemoryCappedPlanogramAdjustmentStore) Find(code string) (*CappedPlanogramAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedPlanogramAdjustmentStore) Save(item *CappedPlanogramAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedPlanogramAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryCappedPlanogramAdjustmentStore) List() []*CappedPlanogramAdjustment {
	out := []*CappedPlanogramAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedPlanogramAdjustmentStore() CappedPlanogramAdjustmentStore {
	return &MemoryCappedPlanogramAdjustmentStore{
		Items: map[string]*CappedPlanogramAdjustment{},
		Order: []string{},
	}
}

// CachedCappedPlanogramAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedCappedPlanogramAdjustmentStore struct {
	Inner  CappedPlanogramAdjustmentStore
	Cache  *cache.TTLCache[*CappedPlanogramAdjustment]
	Hits   int
	Misses int
}

var _ CappedPlanogramAdjustmentStore = (*CachedCappedPlanogramAdjustmentStore)(nil)

func (c *CachedCappedPlanogramAdjustmentStore) Find(code string) (*CappedPlanogramAdjustment, bool) {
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

func (c *CachedCappedPlanogramAdjustmentStore) Save(item *CappedPlanogramAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedPlanogramAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedPlanogramAdjustmentStore) List() []*CappedPlanogramAdjustment {
	return c.Inner.List()
}

func NewCachedCappedPlanogramAdjustmentStore(inner CappedPlanogramAdjustmentStore, ttl int, clockValue clock.Clock) CappedPlanogramAdjustmentStore {
	return &CachedCappedPlanogramAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedPlanogramAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedPlanogramAdjustmentQuery selects capped planogram adjustments. Empty fields match all.
type CappedPlanogramAdjustmentQuery struct {
	Name      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CappedPlanogramAdjustmentQuery) Matches(item *CappedPlanogramAdjustment) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedPlanogramAdjustmentQuery) Apply(items []*CappedPlanogramAdjustment) []*CappedPlanogramAdjustment {
	matched := collections.Filter(items, func(candidate *CappedPlanogramAdjustment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedPlanogramAdjustments(store CappedPlanogramAdjustmentStore, query *CappedPlanogramAdjustmentQuery) []*CappedPlanogramAdjustment {
	return query.Apply(store.List())
}

// CappedPlanogramAdjustmentStep is one step of the capped planogram adjustment calculation.
type CappedPlanogramAdjustmentStep interface {
	Describe() string
	Adjust(item *CappedPlanogramAdjustment, value float64) float64
}

type FlaggedCappedPlanogramAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedPlanogramAdjustmentStep = (*FlaggedCappedPlanogramAdjustmentAdjuster)(nil)

func (f *FlaggedCappedPlanogramAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedPlanogramAdjustmentAdjuster) Adjust(item *CappedPlanogramAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCappedPlanogramAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedPlanogramAdjustmentStep = (*TieredCappedPlanogramAdjustmentAdjuster)(nil)

func (tcpaa *TieredCappedPlanogramAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpaa.Bounds))
}

func (tcpaa *TieredCappedPlanogramAdjustmentAdjuster) Adjust(item *CappedPlanogramAdjustment, value float64) float64 {
	for index := range len(tcpaa.Bounds) {
		if value <= tcpaa.Bounds[index] && index < len(tcpaa.Rates) {
			return value * tcpaa.Rates[index]
		}
	}
	return value
}

type PercentCappedPlanogramAdjustmentAdjuster struct {
	Percent float64
}

var _ CappedPlanogramAdjustmentStep = (*PercentCappedPlanogramAdjustmentAdjuster)(nil)

func (p *PercentCappedPlanogramAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedPlanogramAdjustmentAdjuster) Adjust(item *CappedPlanogramAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CappedPlanogramAdjustmentAmountOffsetAdjuster struct {
	Weight float64
}

var _ CappedPlanogramAdjustmentStep = (*CappedPlanogramAdjustmentAmountOffsetAdjuster)(nil)

func (c *CappedPlanogramAdjustmentAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", c.Weight)
}

func (c *CappedPlanogramAdjustmentAmountOffsetAdjuster) Adjust(item *CappedPlanogramAdjustment, value float64) float64 {
	return value + item.Amount*c.Weight
}

// CappedPlanogramAdjustmentEngine runs the capped planogram adjustment steps in order and keeps a trace of
// each.
type CappedPlanogramAdjustmentEngine struct {
	Steps   []CappedPlanogramAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedPlanogramAdjustmentEngine) Compute(item *CappedPlanogramAdjustment) float64 {
	current := item.ProjectedVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CappedPlanogramAdjustmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedPlanogramAdjustmentEngine) EvaluateAll(items []*CappedPlanogramAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedPlanogramAdjustmentEngine(flagsValue *flags.Registry) *CappedPlanogramAdjustmentEngine {
	return &CappedPlanogramAdjustmentEngine{
		Steps: []CappedPlanogramAdjustmentStep{
			&FlaggedCappedPlanogramAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-planogram-adjustment-rolling",
				Percent: -5.8,
			},
			&TieredCappedPlanogramAdjustmentAdjuster{
				Bounds: []float64{3786.0, 6546.0, 7779.0, 9743.0},
				Rates:  []float64{1.05, 0.82, 0.95, 1.06},
			},
			&PercentCappedPlanogramAdjustmentAdjuster{Percent: -11.4},
			&CappedPlanogramAdjustmentAmountOffsetAdjuster{Weight: 0.06},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 15004.8,
	}
}

// CappedPlanogramAdjustmentReport totals of capped planogram adjustments by name.
type CappedPlanogramAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedPlanogramAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedPlanogramAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCappedPlanogramAdjustmentReport(title string, items []*CappedPlanogramAdjustment, clockValue clock.Clock) *CappedPlanogramAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &CappedPlanogramAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedPlanogramAdjustmentManager moves capped planogram adjustments through their life cycle and keeps a
// journal of what it did.
type CappedPlanogramAdjustmentManager struct {
	Store     CappedPlanogramAdjustmentStore
	Validator *CappedPlanogramAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedPlanogramAdjustmentEngine
}

func (c *CappedPlanogramAdjustmentManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedPlanogramAdjustmentManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped planogram adjustment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedPlanogramAdjustmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *CappedPlanogramAdjustmentManager) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped planogram adjustment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedPlanogramAdjustmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *CappedPlanogramAdjustmentManager) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped planogram adjustment %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedPlanogramAdjustmentManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedPlanogramAdjustmentManager(store CappedPlanogramAdjustmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedPlanogramAdjustmentManager {
	return &CappedPlanogramAdjustmentManager{
		Store:     store,
		Validator: DefaultCappedPlanogramAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedPlanogramAdjustmentEngine(flagsValue),
	}
}

func CappedPlanogramAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCappedPlanogramAdjustment names the band a capped planogram adjustment score falls in.
func ClassifyCappedPlanogramAdjustment(score float64) string {
	if score < 45.1 {
		return "high"
	}
	if score < 57.1 {
		return "watch"
	}
	if score < 66.7 {
		return "ok"
	}
	return "low"
}

func CappedPlanogramAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
