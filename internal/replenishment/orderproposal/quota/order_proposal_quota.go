// Package quota holds the order proposal quota records of replenishment's order proposal work, and the rules,
// stores, and calculations around them.
package quota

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

// OrderProposalQuotaStatus where a order proposal quota is in its life cycle.
type OrderProposalQuotaStatus string

const (
	OrderProposalQuotaStatusPlanned    OrderProposalQuotaStatus = "planned"
	OrderProposalQuotaStatusScheduled  OrderProposalQuotaStatus = "scheduled"
	OrderProposalQuotaStatusInProgress OrderProposalQuotaStatus = "in_progress"
	OrderProposalQuotaStatusCompleted  OrderProposalQuotaStatus = "completed"
	OrderProposalQuotaStatusCancelled  OrderProposalQuotaStatus = "cancelled"
)

// OrderProposalQuota is the record of a order proposal quota and its current status.
type OrderProposalQuota struct {
	Code      string
	Title     string
	Maximum   float64
	Locale    string
	ListPrice float64
	Visible   bool
	Status    OrderProposalQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalQuota) IsTerminal() bool {
	switch o.Status {
	case OrderProposalQuotaStatusCancelled:
		return true
	}
	return false
}

func (o *OrderProposalQuota) CanMoveTo(next OrderProposalQuotaStatus) bool {
	switch o.Status {
	case OrderProposalQuotaStatusPlanned:
		switch next {
		case OrderProposalQuotaStatusScheduled, OrderProposalQuotaStatusInProgress:
			return true
		}
		return false
	case OrderProposalQuotaStatusScheduled:
		return next == OrderProposalQuotaStatusInProgress
	case OrderProposalQuotaStatusInProgress:
		return next == OrderProposalQuotaStatusCompleted || next == OrderProposalQuotaStatusCancelled
	case OrderProposalQuotaStatusCompleted:
		return next == OrderProposalQuotaStatusCancelled
	}
	return false
}

func (o *OrderProposalQuota) MoveTo(next OrderProposalQuotaStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal quota %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalQuota) Label() string {
	return fmt.Sprintf("%v %v", "order proposal quota", o.Code)
}

func (o *OrderProposalQuota) EffectiveTotal() float64 {
	return math.Round((o.Maximum+o.ListPrice)*100) / 100
}

func (o *OrderProposalQuota) Copy() *OrderProposalQuota {
	return &OrderProposalQuota{
		Code:      o.Code,
		Title:     o.Title,
		Maximum:   o.Maximum,
		Locale:    o.Locale,
		ListPrice: o.ListPrice,
		Visible:   o.Visible,
		Status:    o.Status,
	}
}

func (o *OrderProposalQuota) GroupKey() string {
	return text.Normalize(o.Locale)
}

// NewOrderProposalQuota starts a order proposal quota in status planned.
func NewOrderProposalQuota(code string, title string) *OrderProposalQuota {
	return &OrderProposalQuota{
		Code:      code,
		Title:     title,
		Maximum:   0.0,
		Locale:    "",
		ListPrice: 0.0,
		Visible:   false,
		Status:    OrderProposalQuotaStatusPlanned,
	}
}

// OrderProposalQuotaRule is a rule a order proposal quota must pass. Check returns its problems, or none.
type OrderProposalQuotaRule interface {
	Check(item *OrderProposalQuota) []string
}

type OrderProposalQuotaRequiredCodeRule struct {
	Message string
}

var _ OrderProposalQuotaRule = (*OrderProposalQuotaRequiredCodeRule)(nil)

func (o *OrderProposalQuotaRequiredCodeRule) Check(item *OrderProposalQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalQuotaListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalQuotaRule = (*OrderProposalQuotaListPriceRangeRule)(nil)

func (o *OrderProposalQuotaListPriceRangeRule) Check(item *OrderProposalQuota) []string {
	value := item.ListPrice
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalQuotaCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalQuotaRule = (*OrderProposalQuotaCodePrefixRule)(nil)

func (o *OrderProposalQuotaCodePrefixRule) Check(item *OrderProposalQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

// OrderProposalQuotaValidator runs every rule of a order proposal quota.
type OrderProposalQuotaValidator struct {
	Rules []OrderProposalQuotaRule
}

func (o *OrderProposalQuotaValidator) Validate(item *OrderProposalQuota) []string {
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

func (o *OrderProposalQuotaValidator) RequireValid(item *OrderProposalQuota) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalQuotaValidator) ValidateAll(items []*OrderProposalQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalQuotaValidator() *OrderProposalQuotaValidator {
	return &OrderProposalQuotaValidator{
		Rules: []OrderProposalQuotaRule{
			&OrderProposalQuotaRequiredCodeRule{Message: "order proposal quota needs a value"},
			&OrderProposalQuotaListPriceRangeRule{Min: 0.7, Max: 1494.3},
			&OrderProposalQuotaCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// OrderProposalQuotaStore keeps order proposal quotas by code.
type OrderProposalQuotaStore interface {
	Find(code string) (*OrderProposalQuota, bool)
	Save(item *OrderProposalQuota)
	Remove(code string) bool
	List() []*OrderProposalQuota
}

// MemoryOrderProposalQuotaStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalQuotaStore struct {
	Items map[string]*OrderProposalQuota
	Order []string
}

var _ OrderProposalQuotaStore = (*MemoryOrderProposalQuotaStore)(nil)

func (m *MemoryOrderProposalQuotaStore) Find(code string) (*OrderProposalQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalQuotaStore) Save(item *OrderProposalQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalQuotaStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalQuotaStore) List() []*OrderProposalQuota {
	out := []*OrderProposalQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalQuotaStore() OrderProposalQuotaStore {
	return &MemoryOrderProposalQuotaStore{Items: map[string]*OrderProposalQuota{}, Order: []string{}}
}

// CachedOrderProposalQuotaStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalQuotaStore struct {
	Inner  OrderProposalQuotaStore
	Cache  *cache.TTLCache[*OrderProposalQuota]
	Hits   int
	Misses int
}

var _ OrderProposalQuotaStore = (*CachedOrderProposalQuotaStore)(nil)

func (c *CachedOrderProposalQuotaStore) Find(code string) (*OrderProposalQuota, bool) {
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

func (c *CachedOrderProposalQuotaStore) Save(item *OrderProposalQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalQuotaStore) List() []*OrderProposalQuota {
	return c.Inner.List()
}

func NewCachedOrderProposalQuotaStore(inner OrderProposalQuotaStore, ttl int, clockValue clock.Clock) OrderProposalQuotaStore {
	return &CachedOrderProposalQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalQuotaQuery selects order proposal quotas. Empty fields match all.
type OrderProposalQuotaQuery struct {
	Locale     string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (o *OrderProposalQuotaQuery) Matches(item *OrderProposalQuota) bool {
	if o.Locale != "" && text.Normalize(item.Locale) != text.Normalize(o.Locale) {
		return false
	}
	if item.Maximum < o.MinMaximum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalQuotaQuery) Apply(items []*OrderProposalQuota) []*OrderProposalQuota {
	matched := collections.Filter(items, func(candidate *OrderProposalQuota) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalQuotas(store OrderProposalQuotaStore, query *OrderProposalQuotaQuery) []*OrderProposalQuota {
	return query.Apply(store.List())
}

// OrderProposalQuotaModifier is one step of the order proposal quota calculation.
type OrderProposalQuotaModifier interface {
	Describe() string
	Adjust(item *OrderProposalQuota, value float64) float64
}

type LocaleOrderProposalQuotaAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalQuotaModifier = (*LocaleOrderProposalQuotaAdjuster)(nil)

func (l *LocaleOrderProposalQuotaAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleOrderProposalQuotaAdjuster) Adjust(item *OrderProposalQuota, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type OrderProposalQuotaListPriceOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalQuotaModifier = (*OrderProposalQuotaListPriceOffsetAdjuster)(nil)

func (o *OrderProposalQuotaListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", o.Weight)
}

func (o *OrderProposalQuotaListPriceOffsetAdjuster) Adjust(item *OrderProposalQuota, value float64) float64 {
	return value + item.ListPrice*o.Weight
}

type RoundingOrderProposalQuotaAdjuster struct {
	Step float64
}

var _ OrderProposalQuotaModifier = (*RoundingOrderProposalQuotaAdjuster)(nil)

func (r *RoundingOrderProposalQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalQuotaAdjuster) Adjust(item *OrderProposalQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// OrderProposalQuotaEngine runs the order proposal quota steps in order and keeps a trace of each.
type OrderProposalQuotaEngine struct {
	Steps   []OrderProposalQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalQuotaEngine) Run(item *OrderProposalQuota) float64 {
	current := item.EffectiveTotal()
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

func (o *OrderProposalQuotaEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalQuotaEngine) EvaluateAll(items []*OrderProposalQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOrderProposalQuotaEngine() *OrderProposalQuotaEngine {
	return &OrderProposalQuotaEngine{
		Steps: []OrderProposalQuotaModifier{
			&LocaleOrderProposalQuotaAdjuster{
				Factors: map[string]float64{"central": 1.0, "west": 1.22, "retail": 1.09},
			},
			&OrderProposalQuotaListPriceOffsetAdjuster{Weight: 1.41},
			&RoundingOrderProposalQuotaAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 77742.2,
	}
}

// OrderProposalQuotaReport totals of order proposal quotas by locale.
type OrderProposalQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalQuotaReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"locale", "count", "total", "share"})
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

func BuildOrderProposalQuotaReport(title string, items []*OrderProposalQuota, clockValue clock.Clock) *OrderProposalQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &OrderProposalQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalQuotaWorkflow moves order proposal quotas through their life cycle and keeps a journal of what
// it did.
type OrderProposalQuotaWorkflow struct {
	Store     OrderProposalQuotaStore
	Validator *OrderProposalQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalQuotaEngine
}

func (o *OrderProposalQuotaWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalQuotaWorkflow) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal quota %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalQuotaStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (o *OrderProposalQuotaWorkflow) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal quota %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalQuotaStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (o *OrderProposalQuotaWorkflow) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal quota %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalQuotaWorkflow) Sweep(cutoff int) int {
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

func NewOrderProposalQuotaWorkflow(store OrderProposalQuotaStore, clockValue clock.Clock) *OrderProposalQuotaWorkflow {
	return &OrderProposalQuotaWorkflow{
		Store:     store,
		Validator: DefaultOrderProposalQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalQuotaEngine(),
	}
}

func OrderProposalQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// OrderProposalQuotaBudgetFit counts how many amounts fit in a budget of 46146.0, in order.
func OrderProposalQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46146.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOrderProposalQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
