package metric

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

// OrderProposalAllocationStatus where a order proposal allocation is in its life cycle.
type OrderProposalAllocationStatus string

const (
	OrderProposalAllocationStatusCreated   OrderProposalAllocationStatus = "created"
	OrderProposalAllocationStatusValidated OrderProposalAllocationStatus = "validated"
	OrderProposalAllocationStatusPublished OrderProposalAllocationStatus = "published"
	OrderProposalAllocationStatusRetired   OrderProposalAllocationStatus = "retired"
)

// OrderProposalAllocation is the record of a order proposal allocation and its current status.
type OrderProposalAllocation struct {
	Code       string
	Label      string
	Sequence   int
	UpdatedAt  int
	StartsAt   int
	Visible    bool
	Capacity   int
	Attributes map[string]string
	Margin     float64
	PackSize   int
	Status     OrderProposalAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalAllocation) IsTerminal() bool {
	switch o.Status {
	case OrderProposalAllocationStatusRetired:
		return true
	}
	return false
}

func (o *OrderProposalAllocation) CanMoveTo(next OrderProposalAllocationStatus) bool {
	switch o.Status {
	case OrderProposalAllocationStatusCreated:
		switch next {
		case OrderProposalAllocationStatusRetired:
			return true
		}
		return false
	case OrderProposalAllocationStatusValidated:
		return next == OrderProposalAllocationStatusPublished
	case OrderProposalAllocationStatusPublished:
		return next == OrderProposalAllocationStatusRetired
	}
	return false
}

func (o *OrderProposalAllocation) MoveTo(next OrderProposalAllocationStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal allocation %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OrderProposalAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OrderProposalAllocation) Attribute(key string, fallback string) string {
	found, ok := o.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (o *OrderProposalAllocation) ProjectedVolume() float64 {
	return math.Round(float64(o.PackSize)*float64(o.Capacity)*100) / 100
}

func (o *OrderProposalAllocation) Copy() *OrderProposalAllocation {
	return &OrderProposalAllocation{
		Code:       o.Code,
		Label:      o.Label,
		Sequence:   o.Sequence,
		UpdatedAt:  o.UpdatedAt,
		StartsAt:   o.StartsAt,
		Visible:    o.Visible,
		Capacity:   o.Capacity,
		Attributes: o.Attributes,
		Margin:     o.Margin,
		PackSize:   o.PackSize,
		Status:     o.Status,
	}
}

func (o *OrderProposalAllocation) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOrderProposalAllocation starts a order proposal allocation in status created.
func NewOrderProposalAllocation(code string, label string) *OrderProposalAllocation {
	return &OrderProposalAllocation{
		Code:       code,
		Label:      label,
		Sequence:   0,
		UpdatedAt:  0,
		StartsAt:   0,
		Visible:    false,
		Capacity:   0,
		Attributes: map[string]string{},
		Margin:     0.0,
		PackSize:   0,
		Status:     OrderProposalAllocationStatusCreated,
	}
}

// OrderProposalAllocationRule is a rule a order proposal allocation must pass. Check returns its problems, or
// none.
type OrderProposalAllocationRule interface {
	Check(item *OrderProposalAllocation) []string
}

type OrderProposalAllocationUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalAllocationRule = (*OrderProposalAllocationUpdatedAtRangeRule)(nil)

func (o *OrderProposalAllocationUpdatedAtRangeRule) Check(item *OrderProposalAllocation) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalAllocationCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalAllocationRule = (*OrderProposalAllocationCodeLengthRule)(nil)

func (o *OrderProposalAllocationCodeLengthRule) Check(item *OrderProposalAllocation) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalAllocationRequiredCodeRule struct {
	Message string
}

var _ OrderProposalAllocationRule = (*OrderProposalAllocationRequiredCodeRule)(nil)

func (o *OrderProposalAllocationRequiredCodeRule) Check(item *OrderProposalAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalAllocationValidator runs every rule of a order proposal allocation.
type OrderProposalAllocationValidator struct {
	Rules []OrderProposalAllocationRule
}

func (o *OrderProposalAllocationValidator) Validate(item *OrderProposalAllocation) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalAllocationValidator) RequireValid(item *OrderProposalAllocation) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalAllocationValidator) ValidateAll(items []*OrderProposalAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalAllocationValidator() *OrderProposalAllocationValidator {
	return &OrderProposalAllocationValidator{
		Rules: []OrderProposalAllocationRule{
			&OrderProposalAllocationUpdatedAtRangeRule{Min: 64, Max: 120},
			&OrderProposalAllocationCodeLengthRule{MaxLength: 64},
			&OrderProposalAllocationRequiredCodeRule{Message: "order proposal allocation needs an entry"},
		},
	}
}

// OrderProposalAllocationStore keeps order proposal allocations by code.
type OrderProposalAllocationStore interface {
	Find(code string) (*OrderProposalAllocation, bool)
	Save(item *OrderProposalAllocation)
	Remove(code string) bool
	List() []*OrderProposalAllocation
}

// MemoryOrderProposalAllocationStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalAllocationStore struct {
	Items map[string]*OrderProposalAllocation
	Order []string
}

var _ OrderProposalAllocationStore = (*MemoryOrderProposalAllocationStore)(nil)

func (m *MemoryOrderProposalAllocationStore) Find(code string) (*OrderProposalAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalAllocationStore) Save(item *OrderProposalAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalAllocationStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalAllocationStore) List() []*OrderProposalAllocation {
	out := []*OrderProposalAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalAllocationStore() OrderProposalAllocationStore {
	return &MemoryOrderProposalAllocationStore{Items: map[string]*OrderProposalAllocation{}, Order: []string{}}
}

// CachedOrderProposalAllocationStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalAllocationStore struct {
	Inner  OrderProposalAllocationStore
	Cache  *cache.TTLCache[*OrderProposalAllocation]
	Hits   int
	Misses int
}

var _ OrderProposalAllocationStore = (*CachedOrderProposalAllocationStore)(nil)

func (c *CachedOrderProposalAllocationStore) Find(code string) (*OrderProposalAllocation, bool) {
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

func (c *CachedOrderProposalAllocationStore) Save(item *OrderProposalAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalAllocationStore) List() []*OrderProposalAllocation {
	return c.Inner.List()
}

func NewCachedOrderProposalAllocationStore(inner OrderProposalAllocationStore, ttl int, clockValue clock.Clock) OrderProposalAllocationStore {
	return &CachedOrderProposalAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalAllocationQuery selects order proposal allocations. Empty fields match all.
type OrderProposalAllocationQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (o *OrderProposalAllocationQuery) Matches(item *OrderProposalAllocation) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.UpdatedAt < o.MinUpdatedAt {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalAllocationQuery) Apply(items []*OrderProposalAllocation) []*OrderProposalAllocation {
	matched := collections.Filter(items, func(candidate *OrderProposalAllocation) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalAllocations(store OrderProposalAllocationStore, query *OrderProposalAllocationQuery) []*OrderProposalAllocation {
	return query.Apply(store.List())
}

// OrderProposalAllocationModifier is one step of the order proposal allocation calculation.
type OrderProposalAllocationModifier interface {
	Describe() string
	Adjust(item *OrderProposalAllocation, value float64) float64
}

type PercentOrderProposalAllocationAdjuster struct {
	Percent float64
}

var _ OrderProposalAllocationModifier = (*PercentOrderProposalAllocationAdjuster)(nil)

func (p *PercentOrderProposalAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalAllocationAdjuster) Adjust(item *OrderProposalAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumOrderProposalAllocationAdjuster struct {
	Minimum float64
}

var _ OrderProposalAllocationModifier = (*MinimumOrderProposalAllocationAdjuster)(nil)

func (m *MinimumOrderProposalAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalAllocationAdjuster) Adjust(item *OrderProposalAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingOrderProposalAllocationAdjuster struct {
	Step float64
}

var _ OrderProposalAllocationModifier = (*RoundingOrderProposalAllocationAdjuster)(nil)

func (r *RoundingOrderProposalAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalAllocationAdjuster) Adjust(item *OrderProposalAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOrderProposalAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OrderProposalAllocationModifier = (*FlaggedOrderProposalAllocationAdjuster)(nil)

func (f *FlaggedOrderProposalAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOrderProposalAllocationAdjuster) Adjust(item *OrderProposalAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelOrderProposalAllocationAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalAllocationModifier = (*LabelOrderProposalAllocationAdjuster)(nil)

func (l *LabelOrderProposalAllocationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelOrderProposalAllocationAdjuster) Adjust(item *OrderProposalAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapOrderProposalAllocationAdjuster struct {
	Cap float64
}

var _ OrderProposalAllocationModifier = (*CapOrderProposalAllocationAdjuster)(nil)

func (c *CapOrderProposalAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOrderProposalAllocationAdjuster) Adjust(item *OrderProposalAllocation, value float64) float64 {
	return min(value, c.Cap)
}

// OrderProposalAllocationEngine runs the order proposal allocation steps in order and keeps a trace of each.
type OrderProposalAllocationEngine struct {
	Steps   []OrderProposalAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalAllocationEngine) Run(item *OrderProposalAllocation) float64 {
	current := item.ProjectedVolume()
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

func (o *OrderProposalAllocationEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalAllocationEngine) EvaluateAll(items []*OrderProposalAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOrderProposalAllocationEngine(flagsValue *flags.Registry) *OrderProposalAllocationEngine {
	return &OrderProposalAllocationEngine{
		Steps: []OrderProposalAllocationModifier{
			&PercentOrderProposalAllocationAdjuster{Percent: -1.4},
			&MinimumOrderProposalAllocationAdjuster{Minimum: 5.1},
			&RoundingOrderProposalAllocationAdjuster{Step: 0.25},
			&FlaggedOrderProposalAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "order-proposal-allocation-rolling",
				Percent: 9.9,
			},
			&LabelOrderProposalAllocationAdjuster{
				Factors: map[string]float64{"online": 1.27, "north": 1.1, "central": 1.1},
			},
			&CapOrderProposalAllocationAdjuster{Cap: 25997.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 92940.2,
	}
}

// OrderProposalAllocationView how screens and exports show a order proposal allocation.
type OrderProposalAllocationView struct {
	Code         string
	Label        string
	Sequence     string
	UpdatedAt    string
	StartsAtText string
	VisibleText  string
	Capacity     string
	Margin       string
	PackSizeText string
	StatusLabel  string
}

func ToOrderProposalAllocationView(item *OrderProposalAllocation) *OrderProposalAllocationView {
	return &OrderProposalAllocationView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 120),
		Sequence:     strconv.Itoa(item.Sequence),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		StartsAtText: strconv.Itoa(item.StartsAt),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		Capacity:     strconv.Itoa(item.Capacity),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		PackSizeText: strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalAllocationViews(items []*OrderProposalAllocation) []*OrderProposalAllocationView {
	views := []*OrderProposalAllocationView{}
	for _, item := range items {
		views = append(views, ToOrderProposalAllocationView(item))
	}
	return views
}

func SumOrderProposalAllocationView(view *OrderProposalAllocationView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedSequence) + float64(parsedUpdatedAt) + float64(parsedStartsAt), nil
}

// OrderProposalAllocationReport totals of order proposal allocations by label.
type OrderProposalAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalAllocationReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"label", "count", "total", "share"})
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

func BuildOrderProposalAllocationReport(title string, items []*OrderProposalAllocation, clockValue clock.Clock) *OrderProposalAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &OrderProposalAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalAllocationWorkflow moves order proposal allocations through their life cycle and keeps a
// journal of what it did.
type OrderProposalAllocationWorkflow struct {
	Store     OrderProposalAllocationStore
	Validator *OrderProposalAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalAllocationEngine
}

func (o *OrderProposalAllocationWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalAllocationWorkflow) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal allocation %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalAllocationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OrderProposalAllocationWorkflow) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal allocation %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalAllocationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OrderProposalAllocationWorkflow) Evaluate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal allocation %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalAllocationWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewOrderProposalAllocationWorkflow(store OrderProposalAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *OrderProposalAllocationWorkflow {
	return &OrderProposalAllocationWorkflow{
		Store:     store,
		Validator: DefaultOrderProposalAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalAllocationEngine(flagsValue),
	}
}

func MergeOrderProposalAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OrderProposalAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// OrderProposalAllocationBudgetFit counts how many amounts fit in a budget of 5292.0, in order.
func OrderProposalAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5292.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyOrderProposalAllocation names the band a order proposal allocation score falls in.
func ClassifyOrderProposalAllocation(score float64) string {
	if score < 11.8 {
		return "low"
	}
	if score < 17.8 {
		return "high"
	}
	if score < 91.1 {
		return "watch"
	}
	return "critical"
}
