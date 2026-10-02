package preference

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackMetricStatus where a chargeback metric is in its life cycle.
type ChargebackMetricStatus string

const (
	ChargebackMetricStatusOpen     ChargebackMetricStatus = "open"
	ChargebackMetricStatusInReview ChargebackMetricStatus = "in_review"
	ChargebackMetricStatusResolved ChargebackMetricStatus = "resolved"
	ChargebackMetricStatusReopened ChargebackMetricStatus = "reopened"
	ChargebackMetricStatusArchived ChargebackMetricStatus = "archived"
)

// ChargebackMetric is one chargeback metric, with what the planners need to act on it.
type ChargebackMetric struct {
	Code     string
	Name     string
	Segment  string
	Archived bool
	Discount float64
	Status   ChargebackMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackMetric) IsTerminal() bool {
	switch c.Status {
	case ChargebackMetricStatusArchived:
		return true
	}
	return false
}

func (c *ChargebackMetric) CanMoveTo(next ChargebackMetricStatus) bool {
	switch c.Status {
	case ChargebackMetricStatusOpen:
		return next == ChargebackMetricStatusInReview || next == ChargebackMetricStatusReopened
	case ChargebackMetricStatusInReview:
		switch next {
		case ChargebackMetricStatusReopened:
			return true
		}
		return false
	case ChargebackMetricStatusResolved:
		switch next {
		case ChargebackMetricStatusReopened:
			return true
		}
		return false
	case ChargebackMetricStatusReopened:
		switch next {
		case ChargebackMetricStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackMetric) MoveTo(next ChargebackMetricStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback metric %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackMetric) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *ChargebackMetric) MeasuredValue() float64 {
	return c.Discount
}

func (c *ChargebackMetric) Copy() *ChargebackMetric {
	return &ChargebackMetric{
		Code:     c.Code,
		Name:     c.Name,
		Segment:  c.Segment,
		Archived: c.Archived,
		Discount: c.Discount,
		Status:   c.Status,
	}
}

func (c *ChargebackMetric) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewChargebackMetric starts a chargeback metric in status open.
func NewChargebackMetric(code string, name string) *ChargebackMetric {
	return &ChargebackMetric{
		Code:     code,
		Name:     name,
		Segment:  "",
		Archived: false,
		Discount: 0.0,
		Status:   ChargebackMetricStatusOpen,
	}
}

// ChargebackMetricStore keeps chargeback metrics by code.
type ChargebackMetricStore interface {
	Find(code string) (*ChargebackMetric, bool)
	Save(item *ChargebackMetric)
	Remove(code string) bool
	List() []*ChargebackMetric
}

// MemoryChargebackMetricStore keeps records in memory, in the order they were first saved.
type MemoryChargebackMetricStore struct {
	Items map[string]*ChargebackMetric
	Order []string
}

var _ ChargebackMetricStore = (*MemoryChargebackMetricStore)(nil)

func (m *MemoryChargebackMetricStore) Find(code string) (*ChargebackMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackMetricStore) Save(item *ChargebackMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackMetricStore) Remove(code string) bool {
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

func (m *MemoryChargebackMetricStore) List() []*ChargebackMetric {
	out := []*ChargebackMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackMetricStore() ChargebackMetricStore {
	return &MemoryChargebackMetricStore{Items: map[string]*ChargebackMetric{}, Order: []string{}}
}

// CachedChargebackMetricStore serves reads from a short-lived cache in front of another store.
type CachedChargebackMetricStore struct {
	Inner  ChargebackMetricStore
	Cache  *cache.TTLCache[*ChargebackMetric]
	Hits   int
	Misses int
}

var _ ChargebackMetricStore = (*CachedChargebackMetricStore)(nil)

func (c *CachedChargebackMetricStore) Find(code string) (*ChargebackMetric, bool) {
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

func (c *CachedChargebackMetricStore) Save(item *ChargebackMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackMetricStore) List() []*ChargebackMetric {
	return c.Inner.List()
}

func NewCachedChargebackMetricStore(inner ChargebackMetricStore, ttl int, clockValue clock.Clock) ChargebackMetricStore {
	return &CachedChargebackMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackMetric](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackMetricQuery selects chargeback metrics. Empty fields match all.
type ChargebackMetricQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *ChargebackMetricQuery) Matches(item *ChargebackMetric) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackMetricQuery) Apply(items []*ChargebackMetric) []*ChargebackMetric {
	matched := collections.Filter(items, func(candidate *ChargebackMetric) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackMetrics(store ChargebackMetricStore, query *ChargebackMetricQuery) []*ChargebackMetric {
	return query.Apply(store.List())
}

// ChargebackMetricFactor is one step of the chargeback metric calculation.
type ChargebackMetricFactor interface {
	Describe() string
	Adjust(item *ChargebackMetric, value float64) float64
}

type TieredChargebackMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackMetricFactor = (*TieredChargebackMetricAdjuster)(nil)

func (tcma *TieredChargebackMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredChargebackMetricAdjuster) Adjust(item *ChargebackMetric, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

type ChargebackMetricDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackMetricFactor = (*ChargebackMetricDiscountOffsetAdjuster)(nil)

func (c *ChargebackMetricDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *ChargebackMetricDiscountOffsetAdjuster) Adjust(item *ChargebackMetric, value float64) float64 {
	return value + item.Discount*c.Weight
}

type FlaggedChargebackMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackMetricFactor = (*FlaggedChargebackMetricAdjuster)(nil)

func (f *FlaggedChargebackMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackMetricAdjuster) Adjust(item *ChargebackMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingChargebackMetricAdjuster struct {
	Step float64
}

var _ ChargebackMetricFactor = (*RoundingChargebackMetricAdjuster)(nil)

func (r *RoundingChargebackMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackMetricAdjuster) Adjust(item *ChargebackMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChargebackMetricAdjuster struct {
	Minimum float64
}

var _ ChargebackMetricFactor = (*MinimumChargebackMetricAdjuster)(nil)

func (m *MinimumChargebackMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackMetricAdjuster) Adjust(item *ChargebackMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ChargebackMetricEngine runs the chargeback metric steps in order and keeps a trace of each.
type ChargebackMetricEngine struct {
	Steps   []ChargebackMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackMetricEngine) Price(item *ChargebackMetric) float64 {
	current := item.MeasuredValue()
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

func (c *ChargebackMetricEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackMetricEngine) EvaluateAll(items []*ChargebackMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChargebackMetricEngine(flagsValue *flags.Registry) *ChargebackMetricEngine {
	return &ChargebackMetricEngine{
		Steps: []ChargebackMetricFactor{
			&TieredChargebackMetricAdjuster{
				Bounds: []float64{2344.0, 2777.0, 5029.0, 6939.0},
				Rates:  []float64{1.15, 1.13, 0.95, 1.15},
			},
			&ChargebackMetricDiscountOffsetAdjuster{Weight: 1.17},
			&FlaggedChargebackMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-metric-seasonal",
				Percent: 1.7,
			},
			&RoundingChargebackMetricAdjuster{Step: 5.0},
			&MinimumChargebackMetricAdjuster{Minimum: 31.0},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 59551.0,
	}
}

// ChargebackMetricView how screens and exports show a chargeback metric.
type ChargebackMetricView struct {
	CodeText    string
	NameText    string
	Segment     string
	Archived    string
	Discount    string
	StatusLabel string
}

func ToChargebackMetricView(item *ChargebackMetric) *ChargebackMetricView {
	return &ChargebackMetricView{
		CodeText:    item.Code,
		NameText:    text.Truncate(item.Name, 80),
		Segment:     item.Segment,
		Archived:    fmt.Sprintf("%v", item.Archived),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackMetricViews(items []*ChargebackMetric) []*ChargebackMetricView {
	views := []*ChargebackMetricView{}
	for _, item := range items {
		views = append(views, ToChargebackMetricView(item))
	}
	return views
}

func SumChargebackMetricView(view *ChargebackMetricView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

// ChargebackMetricBudgetFit counts how many amounts fit in a budget of 63862.0, in order.
func ChargebackMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63862.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeChargebackMetricCode puts a chargeback metric code in its canonical CM- form.
func NormalizeChargebackMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}
