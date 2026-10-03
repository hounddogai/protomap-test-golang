// Package group holds the order proposal group records of replenishment's order proposal work, and the rules,
// stores, and calculations around them.
package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalGroupStatus where a order proposal group is in its life cycle.
type OrderProposalGroupStatus string

const (
	OrderProposalGroupStatusDraft     OrderProposalGroupStatus = "draft"
	OrderProposalGroupStatusPending   OrderProposalGroupStatus = "pending"
	OrderProposalGroupStatusActive    OrderProposalGroupStatus = "active"
	OrderProposalGroupStatusSuspended OrderProposalGroupStatus = "suspended"
	OrderProposalGroupStatusClosed    OrderProposalGroupStatus = "closed"
)

// OrderProposalGroup is one order proposal group, with what the planners need to act on it.
type OrderProposalGroup struct {
	Code     string
	Title    string
	Attempts int
	Tags     []string
	Limit    int
	Notes    string
	Currency string
	Approved bool
	Budget   float64
	Status   OrderProposalGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalGroup) IsTerminal() bool {
	switch o.Status {
	case OrderProposalGroupStatusClosed:
		return true
	}
	return false
}

func (o *OrderProposalGroup) CanMoveTo(next OrderProposalGroupStatus) bool {
	switch o.Status {
	case OrderProposalGroupStatusDraft:
		return next == OrderProposalGroupStatusPending || next == OrderProposalGroupStatusClosed
	case OrderProposalGroupStatusPending:
		switch next {
		case OrderProposalGroupStatusSuspended, OrderProposalGroupStatusClosed:
			return true
		}
		return false
	case OrderProposalGroupStatusActive:
		switch next {
		case OrderProposalGroupStatusSuspended, OrderProposalGroupStatusClosed:
			return true
		}
		return false
	case OrderProposalGroupStatusSuspended:
		switch next {
		case OrderProposalGroupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalGroup) MoveTo(next OrderProposalGroupStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal group %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalGroup) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Title)
}

func (o *OrderProposalGroup) HasTag(tag string) bool {
	for _, candidate := range o.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (o *OrderProposalGroup) WeightedValue() float64 {
	return math.Round((o.Budget-float64(o.Attempts))*100) / 100
}

func (o *OrderProposalGroup) Copy() *OrderProposalGroup {
	return &OrderProposalGroup{
		Code:     o.Code,
		Title:    o.Title,
		Attempts: o.Attempts,
		Tags:     o.Tags,
		Limit:    o.Limit,
		Notes:    o.Notes,
		Currency: o.Currency,
		Approved: o.Approved,
		Budget:   o.Budget,
		Status:   o.Status,
	}
}

func (o *OrderProposalGroup) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOrderProposalGroup starts a order proposal group in status draft.
func NewOrderProposalGroup(code string, title string) *OrderProposalGroup {
	return &OrderProposalGroup{
		Code:     code,
		Title:    title,
		Attempts: 0,
		Tags:     []string{},
		Limit:    0,
		Notes:    "",
		Currency: "",
		Approved: false,
		Budget:   0.0,
		Status:   OrderProposalGroupStatusDraft,
	}
}

// OrderProposalGroupRule is a rule a order proposal group must pass. Check returns its problems, or none.
type OrderProposalGroupRule interface {
	Check(item *OrderProposalGroup) []string
}

type OrderProposalGroupLimitRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalGroupRule = (*OrderProposalGroupLimitRangeRule)(nil)

func (o *OrderProposalGroupLimitRangeRule) Check(item *OrderProposalGroup) []string {
	value := item.Limit
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalGroupAttemptsRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalGroupRule = (*OrderProposalGroupAttemptsRangeRule)(nil)

func (o *OrderProposalGroupAttemptsRangeRule) Check(item *OrderProposalGroup) []string {
	value := item.Attempts
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalGroupRequiredNotesRule struct {
	Message string
}

var _ OrderProposalGroupRule = (*OrderProposalGroupRequiredNotesRule)(nil)

func (o *OrderProposalGroupRequiredNotesRule) Check(item *OrderProposalGroup) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalGroupNotesLengthRule struct {
	MaxLength int
}

var _ OrderProposalGroupRule = (*OrderProposalGroupNotesLengthRule)(nil)

func (o *OrderProposalGroupNotesLengthRule) Check(item *OrderProposalGroup) []string {
	size := len(item.Notes)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalGroupCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalGroupRule = (*OrderProposalGroupCodeLengthRule)(nil)

func (o *OrderProposalGroupCodeLengthRule) Check(item *OrderProposalGroup) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OrderProposalGroupValidator runs every rule of a order proposal group.
type OrderProposalGroupValidator struct {
	Rules []OrderProposalGroupRule
}

func (o *OrderProposalGroupValidator) Validate(item *OrderProposalGroup) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalGroupValidator) RequireValid(item *OrderProposalGroup) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalGroupValidator) ValidateAll(items []*OrderProposalGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalGroupValidator() *OrderProposalGroupValidator {
	return &OrderProposalGroupValidator{
		Rules: []OrderProposalGroupRule{
			&OrderProposalGroupLimitRangeRule{Min: 32, Max: 80},
			&OrderProposalGroupAttemptsRangeRule{Min: 120, Max: 1000},
			&OrderProposalGroupRequiredNotesRule{Message: "order proposal group needs an entry"},
			&OrderProposalGroupNotesLengthRule{MaxLength: 16},
			&OrderProposalGroupCodeLengthRule{MaxLength: 3600},
		},
	}
}

// OrderProposalGroupStore keeps order proposal groups by code.
type OrderProposalGroupStore interface {
	Find(code string) (*OrderProposalGroup, bool)
	Save(item *OrderProposalGroup)
	Remove(code string) bool
	List() []*OrderProposalGroup
}

// MemoryOrderProposalGroupStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalGroupStore struct {
	Items map[string]*OrderProposalGroup
	Order []string
}

var _ OrderProposalGroupStore = (*MemoryOrderProposalGroupStore)(nil)

func (m *MemoryOrderProposalGroupStore) Find(code string) (*OrderProposalGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalGroupStore) Save(item *OrderProposalGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalGroupStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalGroupStore) List() []*OrderProposalGroup {
	out := []*OrderProposalGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalGroupStore() OrderProposalGroupStore {
	return &MemoryOrderProposalGroupStore{Items: map[string]*OrderProposalGroup{}, Order: []string{}}
}

// CachedOrderProposalGroupStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalGroupStore struct {
	Inner  OrderProposalGroupStore
	Cache  *cache.TTLCache[*OrderProposalGroup]
	Hits   int
	Misses int
}

var _ OrderProposalGroupStore = (*CachedOrderProposalGroupStore)(nil)

func (c *CachedOrderProposalGroupStore) Find(code string) (*OrderProposalGroup, bool) {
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

func (c *CachedOrderProposalGroupStore) Save(item *OrderProposalGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalGroupStore) List() []*OrderProposalGroup {
	return c.Inner.List()
}

func NewCachedOrderProposalGroupStore(inner OrderProposalGroupStore, ttl int, clockValue clock.Clock) OrderProposalGroupStore {
	return &CachedOrderProposalGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalGroup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalGroupQuery selects order proposal groups. Empty fields match all.
type OrderProposalGroupQuery struct {
	Title    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (o *OrderProposalGroupQuery) Matches(item *OrderProposalGroup) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Limit < o.MinLimit {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalGroupQuery) Apply(items []*OrderProposalGroup) []*OrderProposalGroup {
	matched := collections.Filter(items, func(candidate *OrderProposalGroup) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalGroups(store OrderProposalGroupStore, query *OrderProposalGroupQuery) []*OrderProposalGroup {
	return query.Apply(store.List())
}

// OrderProposalGroupAdjuster is one step of the order proposal group calculation.
type OrderProposalGroupAdjuster interface {
	Describe() string
	Adjust(item *OrderProposalGroup, value float64) float64
}

type TieredOrderProposalGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalGroupAdjuster = (*TieredOrderProposalGroupAdjuster)(nil)

func (topga *TieredOrderProposalGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topga.Bounds))
}

func (topga *TieredOrderProposalGroupAdjuster) Adjust(item *OrderProposalGroup, value float64) float64 {
	for index := range len(topga.Bounds) {
		if value <= topga.Bounds[index] && index < len(topga.Rates) {
			return value * topga.Rates[index]
		}
	}
	return value
}

type MinimumOrderProposalGroupAdjuster struct {
	Minimum float64
}

var _ OrderProposalGroupAdjuster = (*MinimumOrderProposalGroupAdjuster)(nil)

func (m *MinimumOrderProposalGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalGroupAdjuster) Adjust(item *OrderProposalGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentOrderProposalGroupAdjuster struct {
	Percent float64
}

var _ OrderProposalGroupAdjuster = (*PercentOrderProposalGroupAdjuster)(nil)

func (p *PercentOrderProposalGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalGroupAdjuster) Adjust(item *OrderProposalGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type OrderProposalGroupLimitOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalGroupAdjuster = (*OrderProposalGroupLimitOffsetAdjuster)(nil)

func (o *OrderProposalGroupLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", o.Weight)
}

func (o *OrderProposalGroupLimitOffsetAdjuster) Adjust(item *OrderProposalGroup, value float64) float64 {
	return value + float64(item.Limit)*o.Weight
}

type RoundingOrderProposalGroupAdjuster struct {
	Step float64
}

var _ OrderProposalGroupAdjuster = (*RoundingOrderProposalGroupAdjuster)(nil)

func (r *RoundingOrderProposalGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalGroupAdjuster) Adjust(item *OrderProposalGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// OrderProposalGroupEngine runs the order proposal group steps in order and keeps a trace of each.
type OrderProposalGroupEngine struct {
	Steps   []OrderProposalGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalGroupEngine) Evaluate(item *OrderProposalGroup) float64 {
	current := item.WeightedValue()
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

func (o *OrderProposalGroupEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalGroupEngine) EvaluateAll(items []*OrderProposalGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOrderProposalGroupEngine() *OrderProposalGroupEngine {
	return &OrderProposalGroupEngine{
		Steps: []OrderProposalGroupAdjuster{
			&TieredOrderProposalGroupAdjuster{
				Bounds: []float64{2741.0, 3982.0, 5259.0, 5942.0},
				Rates:  []float64{1.0, 1.18, 1.18, 1.03},
			},
			&MinimumOrderProposalGroupAdjuster{Minimum: 11.3},
			&PercentOrderProposalGroupAdjuster{Percent: 18.4},
			&OrderProposalGroupLimitOffsetAdjuster{Weight: 0.64},
			&RoundingOrderProposalGroupAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 55769.9,
	}
}

// OrderProposalGroupReport totals of order proposal groups by title.
type OrderProposalGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalGroupReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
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

func BuildOrderProposalGroupReport(title string, items []*OrderProposalGroup, clockValue clock.Clock) *OrderProposalGroupReport {
	groups := collections.GroupBy(items, func(entry *OrderProposalGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OrderProposalGroup) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &OrderProposalGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeOrderProposalGroup runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalGroup() int {
	policy := retry.DefaultPolicy("order-proposal-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeOrderProposalGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyOrderProposalGroup names the band a order proposal group score falls in.
func ClassifyOrderProposalGroup(score float64) string {
	if score < 26.3 {
		return "watch"
	}
	if score < 39.7 {
		return "medium"
	}
	if score < 92.1 {
		return "high"
	}
	return "elevated"
}
