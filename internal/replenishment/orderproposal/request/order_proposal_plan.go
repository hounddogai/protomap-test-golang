package request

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

// OrderProposalPlanStatus where a order proposal plan is in its life cycle.
type OrderProposalPlanStatus string

const (
	OrderProposalPlanStatusIdle     OrderProposalPlanStatus = "idle"
	OrderProposalPlanStatusWarming  OrderProposalPlanStatus = "warming"
	OrderProposalPlanStatusReady    OrderProposalPlanStatus = "ready"
	OrderProposalPlanStatusDraining OrderProposalPlanStatus = "draining"
	OrderProposalPlanStatusStopped  OrderProposalPlanStatus = "stopped"
)

// OrderProposalPlan is the record of a order proposal plan and its current status.
type OrderProposalPlan struct {
	Code      string
	Name      string
	BatchSize int
	Country   string
	PackSize  int
	Status    OrderProposalPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalPlan) IsTerminal() bool {
	switch o.Status {
	case OrderProposalPlanStatusStopped:
		return true
	}
	return false
}

func (o *OrderProposalPlan) CanMoveTo(next OrderProposalPlanStatus) bool {
	switch o.Status {
	case OrderProposalPlanStatusIdle:
		return next == OrderProposalPlanStatusReady
	case OrderProposalPlanStatusWarming:
		switch next {
		case OrderProposalPlanStatusReady:
			return true
		}
		return false
	case OrderProposalPlanStatusReady:
		return next == OrderProposalPlanStatusStopped
	case OrderProposalPlanStatusDraining:
		switch next {
		case OrderProposalPlanStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalPlan) MoveTo(next OrderProposalPlanStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal plan %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalPlan) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Name)
}

func (o *OrderProposalPlan) EffectiveLoad() float64 {
	return math.Round((float64(o.PackSize)-float64(o.BatchSize))*100) / 100
}

func (o *OrderProposalPlan) Copy() *OrderProposalPlan {
	return &OrderProposalPlan{
		Code:      o.Code,
		Name:      o.Name,
		BatchSize: o.BatchSize,
		Country:   o.Country,
		PackSize:  o.PackSize,
		Status:    o.Status,
	}
}

func (o *OrderProposalPlan) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOrderProposalPlan starts a order proposal plan in status idle.
func NewOrderProposalPlan(code string, name string) *OrderProposalPlan {
	return &OrderProposalPlan{
		Code:      code,
		Name:      name,
		BatchSize: 0,
		Country:   "",
		PackSize:  0,
		Status:    OrderProposalPlanStatusIdle,
	}
}

// OrderProposalPlanRule is a rule a order proposal plan must pass. Check returns its problems, or none.
type OrderProposalPlanRule interface {
	Check(item *OrderProposalPlan) []string
}

type OrderProposalPlanRequiredCodeRule struct {
	Message string
}

var _ OrderProposalPlanRule = (*OrderProposalPlanRequiredCodeRule)(nil)

func (o *OrderProposalPlanRequiredCodeRule) Check(item *OrderProposalPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalPlanCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalPlanRule = (*OrderProposalPlanCodePrefixRule)(nil)

func (o *OrderProposalPlanCodePrefixRule) Check(item *OrderProposalPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OrderProposalPlanCountryLengthRule struct {
	MaxLength int
}

var _ OrderProposalPlanRule = (*OrderProposalPlanCountryLengthRule)(nil)

func (o *OrderProposalPlanCountryLengthRule) Check(item *OrderProposalPlan) []string {
	size := len(item.Country)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalPlanAllowedCodeRule struct {
	Allowed []string
}

var _ OrderProposalPlanRule = (*OrderProposalPlanAllowedCodeRule)(nil)

func (o *OrderProposalPlanAllowedCodeRule) Check(item *OrderProposalPlan) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

// OrderProposalPlanValidator runs every rule of a order proposal plan.
type OrderProposalPlanValidator struct {
	Rules []OrderProposalPlanRule
}

func (o *OrderProposalPlanValidator) Validate(item *OrderProposalPlan) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OrderProposalPlanValidator) RequireValid(item *OrderProposalPlan) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalPlanValidator) ValidateAll(items []*OrderProposalPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalPlanValidator() *OrderProposalPlanValidator {
	return &OrderProposalPlanValidator{
		Rules: []OrderProposalPlanRule{
			&OrderProposalPlanRequiredCodeRule{Message: "order proposal plan needs a value"},
			&OrderProposalPlanCodePrefixRule{Prefix: "X"},
			&OrderProposalPlanCountryLengthRule{MaxLength: 16},
			&OrderProposalPlanAllowedCodeRule{Allowed: []string{"legacy", "weighted", "legacy"}},
		},
	}
}

// OrderProposalPlanStore keeps order proposal plans by code.
type OrderProposalPlanStore interface {
	Find(code string) (*OrderProposalPlan, bool)
	Save(item *OrderProposalPlan)
	Remove(code string) bool
	List() []*OrderProposalPlan
}

// MemoryOrderProposalPlanStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalPlanStore struct {
	Items map[string]*OrderProposalPlan
	Order []string
}

var _ OrderProposalPlanStore = (*MemoryOrderProposalPlanStore)(nil)

func (m *MemoryOrderProposalPlanStore) Find(code string) (*OrderProposalPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalPlanStore) Save(item *OrderProposalPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalPlanStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalPlanStore) List() []*OrderProposalPlan {
	out := []*OrderProposalPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalPlanStore() OrderProposalPlanStore {
	return &MemoryOrderProposalPlanStore{Items: map[string]*OrderProposalPlan{}, Order: []string{}}
}

// CachedOrderProposalPlanStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalPlanStore struct {
	Inner  OrderProposalPlanStore
	Cache  *cache.TTLCache[*OrderProposalPlan]
	Hits   int
	Misses int
}

var _ OrderProposalPlanStore = (*CachedOrderProposalPlanStore)(nil)

func (c *CachedOrderProposalPlanStore) Find(code string) (*OrderProposalPlan, bool) {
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

func (c *CachedOrderProposalPlanStore) Save(item *OrderProposalPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalPlanStore) List() []*OrderProposalPlan {
	return c.Inner.List()
}

func NewCachedOrderProposalPlanStore(inner OrderProposalPlanStore, ttl int, clockValue clock.Clock) OrderProposalPlanStore {
	return &CachedOrderProposalPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalPlanQuery selects order proposal plans. Empty fields match all.
type OrderProposalPlanQuery struct {
	Country     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (o *OrderProposalPlanQuery) Matches(item *OrderProposalPlan) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.PackSize < o.MinPackSize {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalPlanQuery) Apply(items []*OrderProposalPlan) []*OrderProposalPlan {
	matched := collections.Filter(items, func(candidate *OrderProposalPlan) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalPlans(store OrderProposalPlanStore, query *OrderProposalPlanQuery) []*OrderProposalPlan {
	return query.Apply(store.List())
}

// OrderProposalPlanAdjuster is one step of the order proposal plan calculation.
type OrderProposalPlanAdjuster interface {
	Describe() string
	Adjust(item *OrderProposalPlan, value float64) float64
}

type PercentOrderProposalPlanAdjuster struct {
	Percent float64
}

var _ OrderProposalPlanAdjuster = (*PercentOrderProposalPlanAdjuster)(nil)

func (p *PercentOrderProposalPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalPlanAdjuster) Adjust(item *OrderProposalPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingOrderProposalPlanAdjuster struct {
	Step float64
}

var _ OrderProposalPlanAdjuster = (*RoundingOrderProposalPlanAdjuster)(nil)

func (r *RoundingOrderProposalPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalPlanAdjuster) Adjust(item *OrderProposalPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryOrderProposalPlanAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalPlanAdjuster = (*CountryOrderProposalPlanAdjuster)(nil)

func (c *CountryOrderProposalPlanAdjuster) Describe() string {
	return "by country"
}

func (c *CountryOrderProposalPlanAdjuster) Adjust(item *OrderProposalPlan, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumOrderProposalPlanAdjuster struct {
	Minimum float64
}

var _ OrderProposalPlanAdjuster = (*MinimumOrderProposalPlanAdjuster)(nil)

func (m *MinimumOrderProposalPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalPlanAdjuster) Adjust(item *OrderProposalPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// OrderProposalPlanEngine runs the order proposal plan steps in order and keeps a trace of each.
type OrderProposalPlanEngine struct {
	Steps   []OrderProposalPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalPlanEngine) Compute(item *OrderProposalPlan) float64 {
	current := item.EffectiveLoad()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OrderProposalPlanEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalPlanEngine) EvaluateAll(items []*OrderProposalPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOrderProposalPlanEngine() *OrderProposalPlanEngine {
	return &OrderProposalPlanEngine{
		Steps: []OrderProposalPlanAdjuster{
			&PercentOrderProposalPlanAdjuster{Percent: -6.7},
			&RoundingOrderProposalPlanAdjuster{Step: 1.0},
			&CountryOrderProposalPlanAdjuster{Factors: map[string]float64{"north": 0.95}},
			&MinimumOrderProposalPlanAdjuster{Minimum: 31.5},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 36137.1,
	}
}

// OrderProposalPlanReport totals of order proposal plans by country.
type OrderProposalPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalPlanReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOrderProposalPlanReport(title string, items []*OrderProposalPlan, clockValue clock.Clock) *OrderProposalPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &OrderProposalPlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalPlanWorkflow moves order proposal plans through their life cycle and keeps a journal of what
// it did.
type OrderProposalPlanWorkflow struct {
	Store     OrderProposalPlanStore
	Validator *OrderProposalPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalPlanEngine
}

func (o *OrderProposalPlanWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalPlanWorkflow) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal plan %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalPlanStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (o *OrderProposalPlanWorkflow) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal plan %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalPlanStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (o *OrderProposalPlanWorkflow) Evaluate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal plan %v not found", code)
	}
	result := o.Engine.Compute(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalPlanWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOrderProposalPlanWorkflow(store OrderProposalPlanStore, clockValue clock.Clock) *OrderProposalPlanWorkflow {
	return &OrderProposalPlanWorkflow{
		Store:     store,
		Validator: DefaultOrderProposalPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalPlanEngine(),
	}
}

// OrderProposalPlanBudgetFit counts how many amounts fit in a budget of 36836.0, in order.
func OrderProposalPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36836.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OrderProposalPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
