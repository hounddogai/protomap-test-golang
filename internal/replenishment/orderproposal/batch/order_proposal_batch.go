// Package batch holds the order proposal batch records of replenishment's order proposal work, and the rules,
// stores, and calculations around them.
package batch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalBatchStatus where a order proposal batch is in its life cycle.
type OrderProposalBatchStatus string

const (
	OrderProposalBatchStatusNew     OrderProposalBatchStatus = "new"
	OrderProposalBatchStatusQueued  OrderProposalBatchStatus = "queued"
	OrderProposalBatchStatusRunning OrderProposalBatchStatus = "running"
	OrderProposalBatchStatusDone    OrderProposalBatchStatus = "done"
	OrderProposalBatchStatusFailed  OrderProposalBatchStatus = "failed"
)

// OrderProposalBatch is the record of a order proposal batch and its current status.
type OrderProposalBatch struct {
	Code     string
	Name     string
	Margin   float64
	Tags     []string
	Checksum string
	Status   OrderProposalBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalBatch) IsTerminal() bool {
	switch o.Status {
	case OrderProposalBatchStatusFailed:
		return true
	}
	return false
}

func (o *OrderProposalBatch) CanMoveTo(next OrderProposalBatchStatus) bool {
	switch o.Status {
	case OrderProposalBatchStatusNew:
		switch next {
		case OrderProposalBatchStatusQueued, OrderProposalBatchStatusDone:
			return true
		}
		return false
	case OrderProposalBatchStatusQueued:
		switch next {
		case OrderProposalBatchStatusDone, OrderProposalBatchStatusFailed:
			return true
		}
		return false
	case OrderProposalBatchStatusRunning:
		switch next {
		case OrderProposalBatchStatusFailed:
			return true
		}
		return false
	case OrderProposalBatchStatusDone:
		switch next {
		case OrderProposalBatchStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalBatch) MoveTo(next OrderProposalBatchStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal batch %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalBatch) Label() string {
	return fmt.Sprintf("%v %v", "order proposal batch", o.Code)
}

func (o *OrderProposalBatch) HasTag(tag string) bool {
	for _, candidate := range o.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (o *OrderProposalBatch) MeasuredValue() float64 {
	return o.Margin
}

func (o *OrderProposalBatch) Copy() *OrderProposalBatch {
	return &OrderProposalBatch{
		Code:     o.Code,
		Name:     o.Name,
		Margin:   o.Margin,
		Tags:     o.Tags,
		Checksum: o.Checksum,
		Status:   o.Status,
	}
}

func (o *OrderProposalBatch) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOrderProposalBatch starts a order proposal batch in status new.
func NewOrderProposalBatch(code string, name string) *OrderProposalBatch {
	return &OrderProposalBatch{
		Code:     code,
		Name:     name,
		Margin:   0.0,
		Tags:     []string{},
		Checksum: "",
		Status:   OrderProposalBatchStatusNew,
	}
}

// OrderProposalBatchRule is a rule a order proposal batch must pass. Check returns its problems, or none.
type OrderProposalBatchRule interface {
	Check(item *OrderProposalBatch) []string
}

type OrderProposalBatchNameLengthRule struct {
	MaxLength int
}

var _ OrderProposalBatchRule = (*OrderProposalBatchNameLengthRule)(nil)

func (o *OrderProposalBatchNameLengthRule) Check(item *OrderProposalBatch) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalBatchRequiredNameRule struct {
	Message string
}

var _ OrderProposalBatchRule = (*OrderProposalBatchRequiredNameRule)(nil)

func (o *OrderProposalBatchRequiredNameRule) Check(item *OrderProposalBatch) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalBatchRequiredCodeRule struct {
	Message string
}

var _ OrderProposalBatchRule = (*OrderProposalBatchRequiredCodeRule)(nil)

func (o *OrderProposalBatchRequiredCodeRule) Check(item *OrderProposalBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalBatchMarginRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalBatchRule = (*OrderProposalBatchMarginRangeRule)(nil)

func (o *OrderProposalBatchMarginRangeRule) Check(item *OrderProposalBatch) []string {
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

type OrderProposalBatchTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ OrderProposalBatchRule = (*OrderProposalBatchTagsLimitRule)(nil)

func (o *OrderProposalBatchTagsLimitRule) Check(item *OrderProposalBatch) []string {
	problems := []string{}
	if len(item.Tags) > o.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), o.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(o.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// OrderProposalBatchValidator runs every rule of a order proposal batch.
type OrderProposalBatchValidator struct {
	Rules []OrderProposalBatchRule
}

func (o *OrderProposalBatchValidator) Validate(item *OrderProposalBatch) []string {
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

func (o *OrderProposalBatchValidator) RequireValid(item *OrderProposalBatch) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalBatchValidator) ValidateAll(items []*OrderProposalBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalBatchValidator() *OrderProposalBatchValidator {
	return &OrderProposalBatchValidator{
		Rules: []OrderProposalBatchRule{
			&OrderProposalBatchNameLengthRule{MaxLength: 32},
			&OrderProposalBatchRequiredNameRule{Message: "order proposal batch needs a value"},
			&OrderProposalBatchRequiredCodeRule{Message: "order proposal batch needs an entry"},
			&OrderProposalBatchMarginRangeRule{Min: 8.7, Max: 3906.4},
			&OrderProposalBatchTagsLimitRule{MaxCount: 80, Banned: []string{"regional", "default", "scheduled"}},
		},
	}
}

// OrderProposalBatchStore keeps order proposal batches by code.
type OrderProposalBatchStore interface {
	Find(code string) (*OrderProposalBatch, bool)
	Save(item *OrderProposalBatch)
	Remove(code string) bool
	List() []*OrderProposalBatch
}

// MemoryOrderProposalBatchStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalBatchStore struct {
	Items map[string]*OrderProposalBatch
	Order []string
}

var _ OrderProposalBatchStore = (*MemoryOrderProposalBatchStore)(nil)

func (m *MemoryOrderProposalBatchStore) Find(code string) (*OrderProposalBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalBatchStore) Save(item *OrderProposalBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalBatchStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalBatchStore) List() []*OrderProposalBatch {
	out := []*OrderProposalBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalBatchStore() OrderProposalBatchStore {
	return &MemoryOrderProposalBatchStore{Items: map[string]*OrderProposalBatch{}, Order: []string{}}
}

// CachedOrderProposalBatchStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalBatchStore struct {
	Inner  OrderProposalBatchStore
	Cache  *cache.TTLCache[*OrderProposalBatch]
	Hits   int
	Misses int
}

var _ OrderProposalBatchStore = (*CachedOrderProposalBatchStore)(nil)

func (c *CachedOrderProposalBatchStore) Find(code string) (*OrderProposalBatch, bool) {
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

func (c *CachedOrderProposalBatchStore) Save(item *OrderProposalBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalBatchStore) List() []*OrderProposalBatch {
	return c.Inner.List()
}

func NewCachedOrderProposalBatchStore(inner OrderProposalBatchStore, ttl int, clockValue clock.Clock) OrderProposalBatchStore {
	return &CachedOrderProposalBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalBatchQuery selects order proposal batches. Empty fields match all.
type OrderProposalBatchQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (o *OrderProposalBatchQuery) Matches(item *OrderProposalBatch) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.Margin < o.MinMargin {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalBatchQuery) Apply(items []*OrderProposalBatch) []*OrderProposalBatch {
	matched := collections.Filter(items, func(candidate *OrderProposalBatch) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalBatches(store OrderProposalBatchStore, query *OrderProposalBatchQuery) []*OrderProposalBatch {
	return query.Apply(store.List())
}

// OrderProposalBatchFactor is one step of the order proposal batch calculation.
type OrderProposalBatchFactor interface {
	Describe() string
	Adjust(item *OrderProposalBatch, value float64) float64
}

type TieredOrderProposalBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalBatchFactor = (*TieredOrderProposalBatchAdjuster)(nil)

func (topba *TieredOrderProposalBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topba.Bounds))
}

func (topba *TieredOrderProposalBatchAdjuster) Adjust(item *OrderProposalBatch, value float64) float64 {
	for index := range len(topba.Bounds) {
		if value <= topba.Bounds[index] && index < len(topba.Rates) {
			return value * topba.Rates[index]
		}
	}
	return value
}

type PercentOrderProposalBatchAdjuster struct {
	Percent float64
}

var _ OrderProposalBatchFactor = (*PercentOrderProposalBatchAdjuster)(nil)

func (p *PercentOrderProposalBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalBatchAdjuster) Adjust(item *OrderProposalBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type OrderProposalBatchMarginOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalBatchFactor = (*OrderProposalBatchMarginOffsetAdjuster)(nil)

func (o *OrderProposalBatchMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", o.Weight)
}

func (o *OrderProposalBatchMarginOffsetAdjuster) Adjust(item *OrderProposalBatch, value float64) float64 {
	return value + item.Margin*o.Weight
}

type NameOrderProposalBatchAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalBatchFactor = (*NameOrderProposalBatchAdjuster)(nil)

func (n *NameOrderProposalBatchAdjuster) Describe() string {
	return "by name"
}

func (n *NameOrderProposalBatchAdjuster) Adjust(item *OrderProposalBatch, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapOrderProposalBatchAdjuster struct {
	Cap float64
}

var _ OrderProposalBatchFactor = (*CapOrderProposalBatchAdjuster)(nil)

func (c *CapOrderProposalBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOrderProposalBatchAdjuster) Adjust(item *OrderProposalBatch, value float64) float64 {
	return min(value, c.Cap)
}

// OrderProposalBatchEngine runs the order proposal batch steps in order and keeps a trace of each.
type OrderProposalBatchEngine struct {
	Steps   []OrderProposalBatchFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalBatchEngine) Evaluate(item *OrderProposalBatch) float64 {
	current := item.MeasuredValue()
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

func (o *OrderProposalBatchEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalBatchEngine) EvaluateAll(items []*OrderProposalBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOrderProposalBatchEngine() *OrderProposalBatchEngine {
	return &OrderProposalBatchEngine{
		Steps: []OrderProposalBatchFactor{
			&TieredOrderProposalBatchAdjuster{Bounds: []float64{16.0, 3163.0}, Rates: []float64{0.82, 1.02}},
			&PercentOrderProposalBatchAdjuster{Percent: 0.7},
			&OrderProposalBatchMarginOffsetAdjuster{Weight: 1.83},
			&NameOrderProposalBatchAdjuster{Factors: map[string]float64{"retail": 1.21}},
			&CapOrderProposalBatchAdjuster{Cap: 38963.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 40109.1,
	}
}

// OrderProposalBatchView how screens and exports show a order proposal batch.
type OrderProposalBatchView struct {
	Code        string
	Name        string
	Margin      string
	Checksum    string
	StatusLabel string
}

func ToOrderProposalBatchView(item *OrderProposalBatch) *OrderProposalBatchView {
	return &OrderProposalBatchView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 64),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Checksum:    text.Truncate(item.Checksum, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalBatchViews(items []*OrderProposalBatch) []*OrderProposalBatchView {
	views := []*OrderProposalBatchView{}
	for _, item := range items {
		views = append(views, ToOrderProposalBatchView(item))
	}
	return views
}

func SumOrderProposalBatchView(view *OrderProposalBatchView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

// OrderProposalBatchCoordinator moves order proposal batches through their life cycle and keeps a journal of
// what it did.
type OrderProposalBatchCoordinator struct {
	Store     OrderProposalBatchStore
	Validator *OrderProposalBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalBatchEngine
}

func (o *OrderProposalBatchCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalBatchCoordinator) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal batch %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalBatchStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (o *OrderProposalBatchCoordinator) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal batch %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalBatchStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (o *OrderProposalBatchCoordinator) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal batch %v not found", code)
	}
	result := o.Engine.Evaluate(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalBatchCoordinator) Sweep(cutoff int) int {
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

func NewOrderProposalBatchCoordinator(store OrderProposalBatchStore, clockValue clock.Clock) *OrderProposalBatchCoordinator {
	return &OrderProposalBatchCoordinator{
		Store:     store,
		Validator: DefaultOrderProposalBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalBatchEngine(),
	}
}

// ProbeOrderProposalBatch runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalBatch() int {
	policy := retry.DefaultPolicy("order-proposal-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func OrderProposalBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeOrderProposalBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
