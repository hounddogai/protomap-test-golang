// Package cycle holds the order proposal cycle records of replenishment's order proposal work, and the rules,
// stores, and calculations around them.
package cycle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalCycleStatus where a order proposal cycle is in its life cycle.
type OrderProposalCycleStatus string

const (
	OrderProposalCycleStatusNew     OrderProposalCycleStatus = "new"
	OrderProposalCycleStatusQueued  OrderProposalCycleStatus = "queued"
	OrderProposalCycleStatusRunning OrderProposalCycleStatus = "running"
	OrderProposalCycleStatusDone    OrderProposalCycleStatus = "done"
	OrderProposalCycleStatusFailed  OrderProposalCycleStatus = "failed"
)

// OrderProposalCycle is one order proposal cycle, with what the planners need to act on it.
type OrderProposalCycle struct {
	Code         string
	Label        string
	StoreID      string
	Margin       float64
	Summary      string
	Threshold    float64
	Currency     string
	PromoCode    string
	ContactEmail string
	Status       OrderProposalCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalCycle) IsTerminal() bool {
	switch o.Status {
	case OrderProposalCycleStatusFailed:
		return true
	}
	return false
}

func (o *OrderProposalCycle) CanMoveTo(next OrderProposalCycleStatus) bool {
	switch o.Status {
	case OrderProposalCycleStatusNew:
		return next == OrderProposalCycleStatusDone || next == OrderProposalCycleStatusFailed
	case OrderProposalCycleStatusQueued:
		return next == OrderProposalCycleStatusRunning
	case OrderProposalCycleStatusRunning:
		return next == OrderProposalCycleStatusFailed
	case OrderProposalCycleStatusDone:
		switch next {
		case OrderProposalCycleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalCycle) MoveTo(next OrderProposalCycleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal cycle %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalCycle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "order proposal cycle", o.Code)
}

func (o *OrderProposalCycle) ProjectedLoad() float64 {
	return math.Round((o.Margin+o.Threshold)*100) / 100
}

func (o *OrderProposalCycle) Copy() *OrderProposalCycle {
	return &OrderProposalCycle{
		Code:         o.Code,
		Label:        o.Label,
		StoreID:      o.StoreID,
		Margin:       o.Margin,
		Summary:      o.Summary,
		Threshold:    o.Threshold,
		Currency:     o.Currency,
		PromoCode:    o.PromoCode,
		ContactEmail: o.ContactEmail,
		Status:       o.Status,
	}
}

func (o *OrderProposalCycle) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOrderProposalCycle starts a order proposal cycle in status new.
func NewOrderProposalCycle(code string, label string) *OrderProposalCycle {
	return &OrderProposalCycle{
		Code:         code,
		Label:        label,
		StoreID:      "",
		Margin:       0.0,
		Summary:      "",
		Threshold:    0.0,
		Currency:     "",
		PromoCode:    "",
		ContactEmail: "",
		Status:       OrderProposalCycleStatusNew,
	}
}

// OrderProposalCycleRule is a rule a order proposal cycle must pass. Check returns its problems, or none.
type OrderProposalCycleRule interface {
	Check(item *OrderProposalCycle) []string
}

type OrderProposalCycleRequiredLabelRule struct {
	Message string
}

var _ OrderProposalCycleRule = (*OrderProposalCycleRequiredLabelRule)(nil)

func (o *OrderProposalCycleRequiredLabelRule) Check(item *OrderProposalCycle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalCycleThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalCycleRule = (*OrderProposalCycleThresholdRangeRule)(nil)

func (o *OrderProposalCycleThresholdRangeRule) Check(item *OrderProposalCycle) []string {
	value := item.Threshold
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalCycleSummaryLengthRule struct {
	MaxLength int
}

var _ OrderProposalCycleRule = (*OrderProposalCycleSummaryLengthRule)(nil)

func (o *OrderProposalCycleSummaryLengthRule) Check(item *OrderProposalCycle) []string {
	size := len(item.Summary)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalCycleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalCycleRule = (*OrderProposalCycleMarginRangeRule)(nil)

func (o *OrderProposalCycleMarginRangeRule) Check(item *OrderProposalCycle) []string {
	value := item.Margin
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, o.Max))
	}
	return problems
}

// OrderProposalCycleValidator runs every rule of a order proposal cycle.
type OrderProposalCycleValidator struct {
	Rules []OrderProposalCycleRule
}

func (o *OrderProposalCycleValidator) Validate(item *OrderProposalCycle) []string {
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

func (o *OrderProposalCycleValidator) RequireValid(item *OrderProposalCycle) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalCycleValidator) ValidateAll(items []*OrderProposalCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalCycleValidator() *OrderProposalCycleValidator {
	return &OrderProposalCycleValidator{
		Rules: []OrderProposalCycleRule{
			&OrderProposalCycleRequiredLabelRule{Message: "order proposal cycle needs this field"},
			&OrderProposalCycleThresholdRangeRule{Min: 3.9, Max: 4131.8},
			&OrderProposalCycleSummaryLengthRule{MaxLength: 86400},
			&OrderProposalCycleMarginRangeRule{Min: 8.9, Max: 2167.7},
		},
	}
}

// OrderProposalCycleStore keeps order proposal cycles by code.
type OrderProposalCycleStore interface {
	Find(code string) (*OrderProposalCycle, bool)
	Save(item *OrderProposalCycle)
	Remove(code string) bool
	List() []*OrderProposalCycle
}

// MemoryOrderProposalCycleStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalCycleStore struct {
	Items map[string]*OrderProposalCycle
	Order []string
}

var _ OrderProposalCycleStore = (*MemoryOrderProposalCycleStore)(nil)

func (m *MemoryOrderProposalCycleStore) Find(code string) (*OrderProposalCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalCycleStore) Save(item *OrderProposalCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalCycleStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalCycleStore) List() []*OrderProposalCycle {
	out := []*OrderProposalCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalCycleStore() OrderProposalCycleStore {
	return &MemoryOrderProposalCycleStore{Items: map[string]*OrderProposalCycle{}, Order: []string{}}
}

// CachedOrderProposalCycleStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalCycleStore struct {
	Inner  OrderProposalCycleStore
	Cache  *cache.TTLCache[*OrderProposalCycle]
	Hits   int
	Misses int
}

var _ OrderProposalCycleStore = (*CachedOrderProposalCycleStore)(nil)

func (c *CachedOrderProposalCycleStore) Find(code string) (*OrderProposalCycle, bool) {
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

func (c *CachedOrderProposalCycleStore) Save(item *OrderProposalCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalCycleStore) List() []*OrderProposalCycle {
	return c.Inner.List()
}

func NewCachedOrderProposalCycleStore(inner OrderProposalCycleStore, ttl int, clockValue clock.Clock) OrderProposalCycleStore {
	return &CachedOrderProposalCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalCycleQuery selects order proposal cycles. Empty fields match all.
type OrderProposalCycleQuery struct {
	Label        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (o *OrderProposalCycleQuery) Matches(item *OrderProposalCycle) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Threshold < o.MinThreshold {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalCycleQuery) Apply(items []*OrderProposalCycle) []*OrderProposalCycle {
	matched := collections.Filter(items, func(candidate *OrderProposalCycle) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalCycles(store OrderProposalCycleStore, query *OrderProposalCycleQuery) []*OrderProposalCycle {
	return query.Apply(store.List())
}

// OrderProposalCycleFactor is one step of the order proposal cycle calculation.
type OrderProposalCycleFactor interface {
	Describe() string
	Adjust(item *OrderProposalCycle, value float64) float64
}

type CapOrderProposalCycleAdjuster struct {
	Cap float64
}

var _ OrderProposalCycleFactor = (*CapOrderProposalCycleAdjuster)(nil)

func (c *CapOrderProposalCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOrderProposalCycleAdjuster) Adjust(item *OrderProposalCycle, value float64) float64 {
	return min(value, c.Cap)
}

type LabelOrderProposalCycleAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalCycleFactor = (*LabelOrderProposalCycleAdjuster)(nil)

func (l *LabelOrderProposalCycleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelOrderProposalCycleAdjuster) Adjust(item *OrderProposalCycle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingOrderProposalCycleAdjuster struct {
	Step float64
}

var _ OrderProposalCycleFactor = (*RoundingOrderProposalCycleAdjuster)(nil)

func (r *RoundingOrderProposalCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalCycleAdjuster) Adjust(item *OrderProposalCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type OrderProposalCycleMarginOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalCycleFactor = (*OrderProposalCycleMarginOffsetAdjuster)(nil)

func (o *OrderProposalCycleMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", o.Weight)
}

func (o *OrderProposalCycleMarginOffsetAdjuster) Adjust(item *OrderProposalCycle, value float64) float64 {
	return value + item.Margin*o.Weight
}

type PercentOrderProposalCycleAdjuster struct {
	Percent float64
}

var _ OrderProposalCycleFactor = (*PercentOrderProposalCycleAdjuster)(nil)

func (p *PercentOrderProposalCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalCycleAdjuster) Adjust(item *OrderProposalCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredOrderProposalCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalCycleFactor = (*TieredOrderProposalCycleAdjuster)(nil)

func (topca *TieredOrderProposalCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topca.Bounds))
}

func (topca *TieredOrderProposalCycleAdjuster) Adjust(item *OrderProposalCycle, value float64) float64 {
	for index := range len(topca.Bounds) {
		if value <= topca.Bounds[index] && index < len(topca.Rates) {
			return value * topca.Rates[index]
		}
	}
	return value
}

// OrderProposalCycleEngine runs the order proposal cycle steps in order and keeps a trace of each.
type OrderProposalCycleEngine struct {
	Steps   []OrderProposalCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalCycleEngine) Evaluate(item *OrderProposalCycle) float64 {
	current := item.ProjectedLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OrderProposalCycleEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalCycleEngine) EvaluateAll(items []*OrderProposalCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOrderProposalCycleEngine() *OrderProposalCycleEngine {
	return &OrderProposalCycleEngine{
		Steps: []OrderProposalCycleFactor{
			&CapOrderProposalCycleAdjuster{Cap: 12685.0},
			&LabelOrderProposalCycleAdjuster{Factors: map[string]float64{"south": 0.82}},
			&RoundingOrderProposalCycleAdjuster{Step: 0.5},
			&OrderProposalCycleMarginOffsetAdjuster{Weight: 0.97},
			&PercentOrderProposalCycleAdjuster{Percent: -14.0},
			&TieredOrderProposalCycleAdjuster{Bounds: []float64{412.0, 5075.0}, Rates: []float64{1.08, 0.96}},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 91795.7,
	}
}

// OrderProposalCycleView how screens and exports show a order proposal cycle.
type OrderProposalCycleView struct {
	Code          string
	LabelText     string
	StoreIDText   string
	Margin        string
	Summary       string
	Threshold     string
	CurrencyText  string
	PromoCodeText string
	ContactEmail  string
	StatusLabel   string
}

func ToOrderProposalCycleView(item *OrderProposalCycle) *OrderProposalCycleView {
	return &OrderProposalCycleView{
		Code:          text.Truncate(item.Code, 120),
		LabelText:     text.Truncate(item.Label, 40),
		StoreIDText:   item.StoreID,
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Summary:       item.Summary,
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		CurrencyText:  item.Currency,
		PromoCodeText: text.Truncate(item.PromoCode, 120),
		ContactEmail:  item.ContactEmail,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalCycleViews(items []*OrderProposalCycle) []*OrderProposalCycleView {
	views := []*OrderProposalCycleView{}
	for _, item := range items {
		views = append(views, ToOrderProposalCycleView(item))
	}
	return views
}

func SumOrderProposalCycleView(view *OrderProposalCycleView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedMargin + parsedThreshold, nil
}

// OrderProposalCycleManager moves order proposal cycles through their life cycle and keeps a journal of what
// it did.
type OrderProposalCycleManager struct {
	Store     OrderProposalCycleStore
	Validator *OrderProposalCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalCycleEngine
}

func (o *OrderProposalCycleManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalCycleManager) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal cycle %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalCycleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (o *OrderProposalCycleManager) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal cycle %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalCycleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (o *OrderProposalCycleManager) Evaluate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal cycle %v not found", code)
	}
	result := o.Engine.Evaluate(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalCycleManager) Scan(cutoff int) int {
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

func NewOrderProposalCycleManager(store OrderProposalCycleStore, clockValue clock.Clock) *OrderProposalCycleManager {
	return &OrderProposalCycleManager{
		Store:     store,
		Validator: DefaultOrderProposalCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalCycleEngine(),
	}
}

func OrderProposalCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func OrderProposalCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeOrderProposalCycleCode puts a order proposal cycle code in its canonical OPC- form.
func NormalizeOrderProposalCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OPC-") {
		return clean
	}
	return fmt.Sprintf("OPC-%v", strings.ReplaceAll(clean, " ", "-"))
}
