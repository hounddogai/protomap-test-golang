// Package request holds the order proposal request records of replenishment's order proposal work, and the
// rules, stores, and calculations around them.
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

// OrderProposalRequestStatus where a order proposal request is in its life cycle.
type OrderProposalRequestStatus string

const (
	OrderProposalRequestStatusIdle     OrderProposalRequestStatus = "idle"
	OrderProposalRequestStatusWarming  OrderProposalRequestStatus = "warming"
	OrderProposalRequestStatusReady    OrderProposalRequestStatus = "ready"
	OrderProposalRequestStatusDraining OrderProposalRequestStatus = "draining"
	OrderProposalRequestStatusStopped  OrderProposalRequestStatus = "stopped"
)

// OrderProposalRequest is the record of a order proposal request and its current status.
type OrderProposalRequest struct {
	Code         string
	Name         string
	MarginRate   float64
	LeadTimeDays int
	Weight       float64
	Status       OrderProposalRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalRequest) IsTerminal() bool {
	switch o.Status {
	case OrderProposalRequestStatusStopped:
		return true
	}
	return false
}

func (o *OrderProposalRequest) CanMoveTo(next OrderProposalRequestStatus) bool {
	switch o.Status {
	case OrderProposalRequestStatusIdle:
		switch next {
		case OrderProposalRequestStatusWarming, OrderProposalRequestStatusStopped:
			return true
		}
		return false
	case OrderProposalRequestStatusWarming:
		return next == OrderProposalRequestStatusDraining
	case OrderProposalRequestStatusReady:
		return next == OrderProposalRequestStatusDraining || next == OrderProposalRequestStatusStopped
	case OrderProposalRequestStatusDraining:
		return next == OrderProposalRequestStatusStopped
	}
	return false
}

func (o *OrderProposalRequest) MoveTo(next OrderProposalRequestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal request %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalRequest) Label() string {
	return fmt.Sprintf("%v %v", "order proposal request", o.Code)
}

func (o *OrderProposalRequest) WeightedVolume() float64 {
	return math.Round((float64(o.LeadTimeDays)-o.Weight)*100) / 100
}

func (o *OrderProposalRequest) Copy() *OrderProposalRequest {
	return &OrderProposalRequest{
		Code:         o.Code,
		Name:         o.Name,
		MarginRate:   o.MarginRate,
		LeadTimeDays: o.LeadTimeDays,
		Weight:       o.Weight,
		Status:       o.Status,
	}
}

func (o *OrderProposalRequest) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOrderProposalRequest starts a order proposal request in status idle.
func NewOrderProposalRequest(code string, name string) *OrderProposalRequest {
	return &OrderProposalRequest{
		Code:         code,
		Name:         name,
		MarginRate:   0.0,
		LeadTimeDays: 0,
		Weight:       0.0,
		Status:       OrderProposalRequestStatusIdle,
	}
}

// OrderProposalRequestRule is a rule a order proposal request must pass. Check returns its problems, or none.
type OrderProposalRequestRule interface {
	Check(item *OrderProposalRequest) []string
}

type OrderProposalRequestRequiredNameRule struct {
	Message string
}

var _ OrderProposalRequestRule = (*OrderProposalRequestRequiredNameRule)(nil)

func (o *OrderProposalRequestRequiredNameRule) Check(item *OrderProposalRequest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalRequestWeightRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalRequestRule = (*OrderProposalRequestWeightRangeRule)(nil)

func (o *OrderProposalRequestWeightRangeRule) Check(item *OrderProposalRequest) []string {
	value := item.Weight
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalRequestCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalRequestRule = (*OrderProposalRequestCodePrefixRule)(nil)

func (o *OrderProposalRequestCodePrefixRule) Check(item *OrderProposalRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OrderProposalRequestNameLengthRule struct {
	MaxLength int
}

var _ OrderProposalRequestRule = (*OrderProposalRequestNameLengthRule)(nil)

func (o *OrderProposalRequestNameLengthRule) Check(item *OrderProposalRequest) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalRequestLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalRequestRule = (*OrderProposalRequestLeadTimeDaysRangeRule)(nil)

func (o *OrderProposalRequestLeadTimeDaysRangeRule) Check(item *OrderProposalRequest) []string {
	value := item.LeadTimeDays
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalRequestMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalRequestRule = (*OrderProposalRequestMarginRateRangeRule)(nil)

func (o *OrderProposalRequestMarginRateRangeRule) Check(item *OrderProposalRequest) []string {
	value := item.MarginRate
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, o.Max))
	}
	return problems
}

// OrderProposalRequestValidator runs every rule of a order proposal request.
type OrderProposalRequestValidator struct {
	Rules []OrderProposalRequestRule
}

func (o *OrderProposalRequestValidator) Validate(item *OrderProposalRequest) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalRequestValidator) RequireValid(item *OrderProposalRequest) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalRequestValidator) ValidateAll(items []*OrderProposalRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalRequestValidator() *OrderProposalRequestValidator {
	return &OrderProposalRequestValidator{
		Rules: []OrderProposalRequestRule{
			&OrderProposalRequestRequiredNameRule{Message: "order proposal request needs an entry"},
			&OrderProposalRequestWeightRangeRule{Min: 1.4, Max: 3692.9},
			&OrderProposalRequestCodePrefixRule{Prefix: "REF"},
			&OrderProposalRequestNameLengthRule{MaxLength: 16},
			&OrderProposalRequestLeadTimeDaysRangeRule{Min: 80, Max: 120},
			&OrderProposalRequestMarginRateRangeRule{Min: 3.9, Max: 1969.3},
		},
	}
}

// OrderProposalRequestStore keeps order proposal requests by code.
type OrderProposalRequestStore interface {
	Find(code string) (*OrderProposalRequest, bool)
	Save(item *OrderProposalRequest)
	Remove(code string) bool
	List() []*OrderProposalRequest
}

// MemoryOrderProposalRequestStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalRequestStore struct {
	Items map[string]*OrderProposalRequest
	Order []string
}

var _ OrderProposalRequestStore = (*MemoryOrderProposalRequestStore)(nil)

func (m *MemoryOrderProposalRequestStore) Find(code string) (*OrderProposalRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalRequestStore) Save(item *OrderProposalRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalRequestStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalRequestStore) List() []*OrderProposalRequest {
	out := []*OrderProposalRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalRequestStore() OrderProposalRequestStore {
	return &MemoryOrderProposalRequestStore{Items: map[string]*OrderProposalRequest{}, Order: []string{}}
}

// CachedOrderProposalRequestStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalRequestStore struct {
	Inner  OrderProposalRequestStore
	Cache  *cache.TTLCache[*OrderProposalRequest]
	Hits   int
	Misses int
}

var _ OrderProposalRequestStore = (*CachedOrderProposalRequestStore)(nil)

func (c *CachedOrderProposalRequestStore) Find(code string) (*OrderProposalRequest, bool) {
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

func (c *CachedOrderProposalRequestStore) Save(item *OrderProposalRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalRequestStore) List() []*OrderProposalRequest {
	return c.Inner.List()
}

func NewCachedOrderProposalRequestStore(inner OrderProposalRequestStore, ttl int, clockValue clock.Clock) OrderProposalRequestStore {
	return &CachedOrderProposalRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalRequestQuery selects order proposal requests. Empty fields match all.
type OrderProposalRequestQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (o *OrderProposalRequestQuery) Matches(item *OrderProposalRequest) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.Weight < o.MinWeight {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalRequestQuery) Apply(items []*OrderProposalRequest) []*OrderProposalRequest {
	matched := collections.Filter(items, func(candidate *OrderProposalRequest) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalRequests(store OrderProposalRequestStore, query *OrderProposalRequestQuery) []*OrderProposalRequest {
	return query.Apply(store.List())
}

// OrderProposalRequestFactor is one step of the order proposal request calculation.
type OrderProposalRequestFactor interface {
	Describe() string
	Adjust(item *OrderProposalRequest, value float64) float64
}

type TieredOrderProposalRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalRequestFactor = (*TieredOrderProposalRequestAdjuster)(nil)

func (topra *TieredOrderProposalRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topra.Bounds))
}

func (topra *TieredOrderProposalRequestAdjuster) Adjust(item *OrderProposalRequest, value float64) float64 {
	for index := range len(topra.Bounds) {
		if value <= topra.Bounds[index] && index < len(topra.Rates) {
			return value * topra.Rates[index]
		}
	}
	return value
}

type PercentOrderProposalRequestAdjuster struct {
	Percent float64
}

var _ OrderProposalRequestFactor = (*PercentOrderProposalRequestAdjuster)(nil)

func (p *PercentOrderProposalRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalRequestAdjuster) Adjust(item *OrderProposalRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingOrderProposalRequestAdjuster struct {
	Step float64
}

var _ OrderProposalRequestFactor = (*RoundingOrderProposalRequestAdjuster)(nil)

func (r *RoundingOrderProposalRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalRequestAdjuster) Adjust(item *OrderProposalRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// OrderProposalRequestEngine runs the order proposal request steps in order and keeps a trace of each.
type OrderProposalRequestEngine struct {
	Steps   []OrderProposalRequestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalRequestEngine) Evaluate(item *OrderProposalRequest) float64 {
	current := item.WeightedVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OrderProposalRequestEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalRequestEngine) EvaluateAll(items []*OrderProposalRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOrderProposalRequestEngine() *OrderProposalRequestEngine {
	return &OrderProposalRequestEngine{
		Steps: []OrderProposalRequestFactor{
			&TieredOrderProposalRequestAdjuster{
				Bounds: []float64{559.0, 1942.0, 8460.0},
				Rates:  []float64{0.84, 1.12, 1.03},
			},
			&PercentOrderProposalRequestAdjuster{Percent: -9.9},
			&RoundingOrderProposalRequestAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 2942.5,
	}
}

// OrderProposalRequestReport totals of order proposal requests by name.
type OrderProposalRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalRequestReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"name", "count", "total", "share"})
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

func BuildOrderProposalRequestReport(title string, items []*OrderProposalRequest, clockValue clock.Clock) *OrderProposalRequestReport {
	groups := collections.GroupBy(items, func(entry *OrderProposalRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OrderProposalRequest) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &OrderProposalRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalRequestWorkflow moves order proposal requests through their life cycle and keeps a journal of
// what it did.
type OrderProposalRequestWorkflow struct {
	Store     OrderProposalRequestStore
	Validator *OrderProposalRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalRequestEngine
}

func (o *OrderProposalRequestWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalRequestWorkflow) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal request %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalRequestStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (o *OrderProposalRequestWorkflow) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal request %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalRequestStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (o *OrderProposalRequestWorkflow) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal request %v not found", code)
	}
	result := o.Engine.Evaluate(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalRequestWorkflow) Sweep(cutoff int) int {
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

func NewOrderProposalRequestWorkflow(store OrderProposalRequestStore, clockValue clock.Clock) *OrderProposalRequestWorkflow {
	return &OrderProposalRequestWorkflow{
		Store:     store,
		Validator: DefaultOrderProposalRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalRequestEngine(),
	}
}

// ClassifyOrderProposalRequest names the band a order proposal request score falls in.
func ClassifyOrderProposalRequest(score float64) string {
	if score < 24.0 {
		return "elevated"
	}
	if score < 62.2 {
		return "ok"
	}
	return "medium"
}

// OrderProposalRequestBudgetFit counts how many amounts fit in a budget of 23991.0, in order.
func OrderProposalRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23991.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OrderProposalRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
