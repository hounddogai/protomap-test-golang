// Package estimate holds the delisting estimate records of assortment's delisting work, and the rules,
// stores, and calculations around them.
package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingEstimateStatus where a delisting estimate is in its life cycle.
type DelistingEstimateStatus string

const (
	DelistingEstimateStatusDraft     DelistingEstimateStatus = "draft"
	DelistingEstimateStatusPending   DelistingEstimateStatus = "pending"
	DelistingEstimateStatusActive    DelistingEstimateStatus = "active"
	DelistingEstimateStatusSuspended DelistingEstimateStatus = "suspended"
	DelistingEstimateStatusClosed    DelistingEstimateStatus = "closed"
)

// DelistingEstimate is a delisting estimate as the delisting team keeps it.
type DelistingEstimate struct {
	Code         string
	Label        string
	ContactEmail string
	EndsAt       int
	Discount     float64
	Description  string
	MarginRate   float64
	BasketSize   int
	WindowDays   int
	Status       DelistingEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingEstimate) IsTerminal() bool {
	switch d.Status {
	case DelistingEstimateStatusClosed:
		return true
	}
	return false
}

func (d *DelistingEstimate) CanMoveTo(next DelistingEstimateStatus) bool {
	switch d.Status {
	case DelistingEstimateStatusDraft:
		switch next {
		case DelistingEstimateStatusClosed:
			return true
		}
		return false
	case DelistingEstimateStatusPending:
		switch next {
		case DelistingEstimateStatusClosed:
			return true
		}
		return false
	case DelistingEstimateStatusActive:
		return next == DelistingEstimateStatusSuspended
	case DelistingEstimateStatusSuspended:
		switch next {
		case DelistingEstimateStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingEstimate) MoveTo(next DelistingEstimateStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting estimate %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DelistingEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting estimate", d.Code)
}

func (d *DelistingEstimate) NetVolume() float64 {
	return math.Round(d.Discount*float64(d.BasketSize)*100) / 100
}

func (d *DelistingEstimate) Copy() *DelistingEstimate {
	return &DelistingEstimate{
		Code:         d.Code,
		Label:        d.Label,
		ContactEmail: d.ContactEmail,
		EndsAt:       d.EndsAt,
		Discount:     d.Discount,
		Description:  d.Description,
		MarginRate:   d.MarginRate,
		BasketSize:   d.BasketSize,
		WindowDays:   d.WindowDays,
		Status:       d.Status,
	}
}

func (d *DelistingEstimate) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingEstimate starts a delisting estimate in status draft.
func NewDelistingEstimate(code string, label string) *DelistingEstimate {
	return &DelistingEstimate{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		EndsAt:       0,
		Discount:     0.0,
		Description:  "",
		MarginRate:   0.0,
		BasketSize:   0,
		WindowDays:   0,
		Status:       DelistingEstimateStatusDraft,
	}
}

// DelistingEstimateRule is a rule a delisting estimate must pass. Check returns its problems, or none.
type DelistingEstimateRule interface {
	Check(item *DelistingEstimate) []string
}

type DelistingEstimateRequiredLabelRule struct {
	Message string
}

var _ DelistingEstimateRule = (*DelistingEstimateRequiredLabelRule)(nil)

func (d *DelistingEstimateRequiredLabelRule) Check(item *DelistingEstimate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingEstimateLabelLengthRule struct {
	MaxLength int
}

var _ DelistingEstimateRule = (*DelistingEstimateLabelLengthRule)(nil)

func (d *DelistingEstimateLabelLengthRule) Check(item *DelistingEstimate) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingEstimateEndsAtRangeRule struct {
	Min int
	Max int
}

var _ DelistingEstimateRule = (*DelistingEstimateEndsAtRangeRule)(nil)

func (d *DelistingEstimateEndsAtRangeRule) Check(item *DelistingEstimate) []string {
	value := item.EndsAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DelistingEstimateValidator runs every rule of a delisting estimate.
type DelistingEstimateValidator struct {
	Rules []DelistingEstimateRule
}

func (d *DelistingEstimateValidator) Validate(item *DelistingEstimate) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingEstimateValidator) RequireValid(item *DelistingEstimate) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingEstimateValidator) ValidateAll(items []*DelistingEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingEstimateValidator() *DelistingEstimateValidator {
	return &DelistingEstimateValidator{
		Rules: []DelistingEstimateRule{
			&DelistingEstimateRequiredLabelRule{Message: "delisting estimate needs a value"},
			&DelistingEstimateLabelLengthRule{MaxLength: 86400},
			&DelistingEstimateEndsAtRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// DelistingEstimateStore keeps delisting estimates by code.
type DelistingEstimateStore interface {
	Find(code string) (*DelistingEstimate, bool)
	Save(item *DelistingEstimate)
	Remove(code string) bool
	List() []*DelistingEstimate
}

// MemoryDelistingEstimateStore keeps records in memory, in the order they were first saved.
type MemoryDelistingEstimateStore struct {
	Items map[string]*DelistingEstimate
	Order []string
}

var _ DelistingEstimateStore = (*MemoryDelistingEstimateStore)(nil)

func (m *MemoryDelistingEstimateStore) Find(code string) (*DelistingEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingEstimateStore) Save(item *DelistingEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingEstimateStore) Remove(code string) bool {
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

func (m *MemoryDelistingEstimateStore) List() []*DelistingEstimate {
	out := []*DelistingEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingEstimateStore() DelistingEstimateStore {
	return &MemoryDelistingEstimateStore{Items: map[string]*DelistingEstimate{}, Order: []string{}}
}

// CachedDelistingEstimateStore serves reads from a short-lived cache in front of another store.
type CachedDelistingEstimateStore struct {
	Inner  DelistingEstimateStore
	Cache  *cache.TTLCache[*DelistingEstimate]
	Hits   int
	Misses int
}

var _ DelistingEstimateStore = (*CachedDelistingEstimateStore)(nil)

func (c *CachedDelistingEstimateStore) Find(code string) (*DelistingEstimate, bool) {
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

func (c *CachedDelistingEstimateStore) Save(item *DelistingEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingEstimateStore) List() []*DelistingEstimate {
	return c.Inner.List()
}

func NewCachedDelistingEstimateStore(inner DelistingEstimateStore, ttl int, clockValue clock.Clock) DelistingEstimateStore {
	return &CachedDelistingEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingEstimateQuery selects delisting estimates. Empty fields match all.
type DelistingEstimateQuery struct {
	Label     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (d *DelistingEstimateQuery) Matches(item *DelistingEstimate) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.EndsAt < d.MinEndsAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingEstimateQuery) Apply(items []*DelistingEstimate) []*DelistingEstimate {
	matched := collections.Filter(items, func(candidate *DelistingEstimate) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingEstimates(store DelistingEstimateStore, query *DelistingEstimateQuery) []*DelistingEstimate {
	return query.Apply(store.List())
}

// DelistingEstimateFactor is one step of the delisting estimate calculation.
type DelistingEstimateFactor interface {
	Describe() string
	Adjust(item *DelistingEstimate, value float64) float64
}

type DelistingEstimateDiscountOffsetAdjuster struct {
	Weight float64
}

var _ DelistingEstimateFactor = (*DelistingEstimateDiscountOffsetAdjuster)(nil)

func (d *DelistingEstimateDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", d.Weight)
}

func (d *DelistingEstimateDiscountOffsetAdjuster) Adjust(item *DelistingEstimate, value float64) float64 {
	return value + item.Discount*d.Weight
}

type FlaggedDelistingEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingEstimateFactor = (*FlaggedDelistingEstimateAdjuster)(nil)

func (f *FlaggedDelistingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingEstimateAdjuster) Adjust(item *DelistingEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDelistingEstimateAdjuster struct {
	Cap float64
}

var _ DelistingEstimateFactor = (*CapDelistingEstimateAdjuster)(nil)

func (c *CapDelistingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDelistingEstimateAdjuster) Adjust(item *DelistingEstimate, value float64) float64 {
	return min(value, c.Cap)
}

// DelistingEstimateEngine runs the delisting estimate steps in order and keeps a trace of each.
type DelistingEstimateEngine struct {
	Steps   []DelistingEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingEstimateEngine) Price(item *DelistingEstimate) float64 {
	current := item.NetVolume()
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

func (d *DelistingEstimateEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingEstimateEngine) EvaluateAll(items []*DelistingEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDelistingEstimateEngine(flagsValue *flags.Registry) *DelistingEstimateEngine {
	return &DelistingEstimateEngine{
		Steps: []DelistingEstimateFactor{
			&DelistingEstimateDiscountOffsetAdjuster{Weight: 1.03},
			&FlaggedDelistingEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-estimate-legacy",
				Percent: 5.5,
			},
			&CapDelistingEstimateAdjuster{Cap: 41945.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 83344.7,
	}
}

// DelistingEstimateReport totals of delisting estimates by label.
type DelistingEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingEstimateReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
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

func BuildDelistingEstimateReport(title string, items []*DelistingEstimate, clockValue clock.Clock) *DelistingEstimateReport {
	groups := collections.GroupBy(items, func(entry *DelistingEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingEstimate) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DelistingEstimateBudgetFit counts how many amounts fit in a budget of 72349.0, in order.
func DelistingEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72349.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeDelistingEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeDelistingEstimate runs the default retry policy against a probe that succeeds late.
func ProbeDelistingEstimate() int {
	policy := retry.DefaultPolicy("delisting-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DelistingEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
