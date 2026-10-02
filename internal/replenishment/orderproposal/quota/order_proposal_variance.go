package quota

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

// OrderProposalVarianceStatus where a order proposal variance is in its life cycle.
type OrderProposalVarianceStatus string

const (
	OrderProposalVarianceStatusOpen     OrderProposalVarianceStatus = "open"
	OrderProposalVarianceStatusInReview OrderProposalVarianceStatus = "in_review"
	OrderProposalVarianceStatusResolved OrderProposalVarianceStatus = "resolved"
	OrderProposalVarianceStatusReopened OrderProposalVarianceStatus = "reopened"
	OrderProposalVarianceStatusArchived OrderProposalVarianceStatus = "archived"
)

// OrderProposalVariance is a order proposal variance. Its code is unique within a tenant.
type OrderProposalVariance struct {
	Code       string
	Name       string
	WindowDays int
	Retries    int
	EndsAt     int
	Version    int
	Title      string
	Quantity   int
	Status     OrderProposalVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalVariance) IsTerminal() bool {
	switch o.Status {
	case OrderProposalVarianceStatusArchived:
		return true
	}
	return false
}

func (o *OrderProposalVariance) CanMoveTo(next OrderProposalVarianceStatus) bool {
	switch o.Status {
	case OrderProposalVarianceStatusOpen:
		return next == OrderProposalVarianceStatusResolved || next == OrderProposalVarianceStatusReopened
	case OrderProposalVarianceStatusInReview:
		switch next {
		case OrderProposalVarianceStatusReopened, OrderProposalVarianceStatusArchived:
			return true
		}
		return false
	case OrderProposalVarianceStatusResolved:
		switch next {
		case OrderProposalVarianceStatusReopened, OrderProposalVarianceStatusArchived:
			return true
		}
		return false
	case OrderProposalVarianceStatusReopened:
		switch next {
		case OrderProposalVarianceStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalVariance) MoveTo(next OrderProposalVarianceStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal variance %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.EndsAt = int(time.Now().Unix())
	o.Version += 1
	return nil
}

func (o *OrderProposalVariance) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OrderProposalVariance) WeightedExposure() float64 {
	return math.Round(float64(o.WindowDays)*float64(o.Retries)*100) / 100
}

func (o *OrderProposalVariance) Copy() *OrderProposalVariance {
	return &OrderProposalVariance{
		Code:       o.Code,
		Name:       o.Name,
		WindowDays: o.WindowDays,
		Retries:    o.Retries,
		EndsAt:     o.EndsAt,
		Version:    o.Version,
		Title:      o.Title,
		Quantity:   o.Quantity,
		Status:     o.Status,
	}
}

func (o *OrderProposalVariance) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOrderProposalVariance starts a order proposal variance in status open.
func NewOrderProposalVariance(code string, name string) *OrderProposalVariance {
	return &OrderProposalVariance{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Retries:    0,
		EndsAt:     0,
		Version:    0,
		Title:      "",
		Quantity:   0,
		Status:     OrderProposalVarianceStatusOpen,
	}
}

// OrderProposalVarianceRule is a rule a order proposal variance must pass. Check returns its problems, or
// none.
type OrderProposalVarianceRule interface {
	Check(item *OrderProposalVariance) []string
}

type OrderProposalVarianceRequiredCodeRule struct {
	Message string
}

var _ OrderProposalVarianceRule = (*OrderProposalVarianceRequiredCodeRule)(nil)

func (o *OrderProposalVarianceRequiredCodeRule) Check(item *OrderProposalVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalVarianceCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalVarianceRule = (*OrderProposalVarianceCodePrefixRule)(nil)

func (o *OrderProposalVarianceCodePrefixRule) Check(item *OrderProposalVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OrderProposalVarianceRetriesRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalVarianceRule = (*OrderProposalVarianceRetriesRangeRule)(nil)

func (o *OrderProposalVarianceRetriesRangeRule) Check(item *OrderProposalVariance) []string {
	value := item.Retries
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalVarianceTitleLengthRule struct {
	MaxLength int
}

var _ OrderProposalVarianceRule = (*OrderProposalVarianceTitleLengthRule)(nil)

func (o *OrderProposalVarianceTitleLengthRule) Check(item *OrderProposalVariance) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalVarianceWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalVarianceRule = (*OrderProposalVarianceWindowDaysRangeRule)(nil)

func (o *OrderProposalVarianceWindowDaysRangeRule) Check(item *OrderProposalVariance) []string {
	value := item.WindowDays
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, o.Max))
	}
	return problems
}

// OrderProposalVarianceValidator runs every rule of a order proposal variance.
type OrderProposalVarianceValidator struct {
	Rules []OrderProposalVarianceRule
}

func (o *OrderProposalVarianceValidator) Validate(item *OrderProposalVariance) []string {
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

func (o *OrderProposalVarianceValidator) RequireValid(item *OrderProposalVariance) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalVarianceValidator) ValidateAll(items []*OrderProposalVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalVarianceValidator() *OrderProposalVarianceValidator {
	return &OrderProposalVarianceValidator{
		Rules: []OrderProposalVarianceRule{
			&OrderProposalVarianceRequiredCodeRule{Message: "order proposal variance needs an entry"},
			&OrderProposalVarianceCodePrefixRule{Prefix: "ACM"},
			&OrderProposalVarianceRetriesRangeRule{Min: 80, Max: 1000},
			&OrderProposalVarianceTitleLengthRule{MaxLength: 1000},
			&OrderProposalVarianceWindowDaysRangeRule{Min: 32, Max: 120},
		},
	}
}

// OrderProposalVarianceStore keeps order proposal variances by code.
type OrderProposalVarianceStore interface {
	Find(code string) (*OrderProposalVariance, bool)
	Save(item *OrderProposalVariance)
	Remove(code string) bool
	List() []*OrderProposalVariance
}

// MemoryOrderProposalVarianceStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalVarianceStore struct {
	Items map[string]*OrderProposalVariance
	Order []string
}

var _ OrderProposalVarianceStore = (*MemoryOrderProposalVarianceStore)(nil)

func (m *MemoryOrderProposalVarianceStore) Find(code string) (*OrderProposalVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalVarianceStore) Save(item *OrderProposalVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalVarianceStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalVarianceStore) List() []*OrderProposalVariance {
	out := []*OrderProposalVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalVarianceStore() OrderProposalVarianceStore {
	return &MemoryOrderProposalVarianceStore{Items: map[string]*OrderProposalVariance{}, Order: []string{}}
}

// CachedOrderProposalVarianceStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalVarianceStore struct {
	Inner  OrderProposalVarianceStore
	Cache  *cache.TTLCache[*OrderProposalVariance]
	Hits   int
	Misses int
}

var _ OrderProposalVarianceStore = (*CachedOrderProposalVarianceStore)(nil)

func (c *CachedOrderProposalVarianceStore) Find(code string) (*OrderProposalVariance, bool) {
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

func (c *CachedOrderProposalVarianceStore) Save(item *OrderProposalVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalVarianceStore) List() []*OrderProposalVariance {
	return c.Inner.List()
}

func NewCachedOrderProposalVarianceStore(inner OrderProposalVarianceStore, ttl int, clockValue clock.Clock) OrderProposalVarianceStore {
	return &CachedOrderProposalVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalVarianceQuery selects order proposal variances. Empty fields match all.
type OrderProposalVarianceQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (o *OrderProposalVarianceQuery) Matches(item *OrderProposalVariance) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.Retries < o.MinRetries {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalVarianceQuery) Apply(items []*OrderProposalVariance) []*OrderProposalVariance {
	matched := collections.Filter(items, func(candidate *OrderProposalVariance) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalVariances(store OrderProposalVarianceStore, query *OrderProposalVarianceQuery) []*OrderProposalVariance {
	return query.Apply(store.List())
}

// OrderProposalVarianceAdjuster is one step of the order proposal variance calculation.
type OrderProposalVarianceAdjuster interface {
	Describe() string
	Adjust(item *OrderProposalVariance, value float64) float64
}

type TieredOrderProposalVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalVarianceAdjuster = (*TieredOrderProposalVarianceAdjuster)(nil)

func (topva *TieredOrderProposalVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topva.Bounds))
}

func (topva *TieredOrderProposalVarianceAdjuster) Adjust(item *OrderProposalVariance, value float64) float64 {
	for index := range len(topva.Bounds) {
		if value <= topva.Bounds[index] && index < len(topva.Rates) {
			return value * topva.Rates[index]
		}
	}
	return value
}

type OrderProposalVarianceEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalVarianceAdjuster = (*OrderProposalVarianceEndsAtOffsetAdjuster)(nil)

func (o *OrderProposalVarianceEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", o.Weight)
}

func (o *OrderProposalVarianceEndsAtOffsetAdjuster) Adjust(item *OrderProposalVariance, value float64) float64 {
	return value + float64(item.EndsAt)*o.Weight
}

type FlaggedOrderProposalVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OrderProposalVarianceAdjuster = (*FlaggedOrderProposalVarianceAdjuster)(nil)

func (f *FlaggedOrderProposalVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOrderProposalVarianceAdjuster) Adjust(item *OrderProposalVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentOrderProposalVarianceAdjuster struct {
	Percent float64
}

var _ OrderProposalVarianceAdjuster = (*PercentOrderProposalVarianceAdjuster)(nil)

func (p *PercentOrderProposalVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalVarianceAdjuster) Adjust(item *OrderProposalVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OrderProposalVarianceEngine runs the order proposal variance steps in order and keeps a trace of each.
type OrderProposalVarianceEngine struct {
	Steps   []OrderProposalVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalVarianceEngine) Compute(item *OrderProposalVariance) float64 {
	current := item.WeightedExposure()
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

func (o *OrderProposalVarianceEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalVarianceEngine) EvaluateAll(items []*OrderProposalVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOrderProposalVarianceEngine(flagsValue *flags.Registry) *OrderProposalVarianceEngine {
	return &OrderProposalVarianceEngine{
		Steps: []OrderProposalVarianceAdjuster{
			&TieredOrderProposalVarianceAdjuster{
				Bounds: []float64{2886.0, 4160.0, 4522.0},
				Rates:  []float64{0.85, 1.05, 1.13},
			},
			&OrderProposalVarianceEndsAtOffsetAdjuster{Weight: 1.18},
			&FlaggedOrderProposalVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "order-proposal-variance-batched",
				Percent: 9.9,
			},
			&PercentOrderProposalVarianceAdjuster{Percent: 14.8},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 17328.9,
	}
}

// OrderProposalVarianceReport totals of order proposal variances by name.
type OrderProposalVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalVarianceReport) Render() string {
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

func BuildOrderProposalVarianceReport(title string, items []*OrderProposalVariance, clockValue clock.Clock) *OrderProposalVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &OrderProposalVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalVarianceBudgetFit counts how many amounts fit in a budget of 88824.0, in order.
func OrderProposalVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88824.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OrderProposalVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
