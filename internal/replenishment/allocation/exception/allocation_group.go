package exception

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

// AllocationGroupStatus where a allocation group is in its life cycle.
type AllocationGroupStatus string

const (
	AllocationGroupStatusPlanned    AllocationGroupStatus = "planned"
	AllocationGroupStatusScheduled  AllocationGroupStatus = "scheduled"
	AllocationGroupStatusInProgress AllocationGroupStatus = "in_progress"
	AllocationGroupStatusCompleted  AllocationGroupStatus = "completed"
	AllocationGroupStatusCancelled  AllocationGroupStatus = "cancelled"
)

// AllocationGroup is a allocation group as the allocation team keeps it.
type AllocationGroup struct {
	Code       string
	Label      string
	Threshold  float64
	FloorValue float64
	Attributes map[string]string
	Status     AllocationGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationGroup) IsTerminal() bool {
	switch a.Status {
	case AllocationGroupStatusCancelled:
		return true
	}
	return false
}

func (a *AllocationGroup) CanMoveTo(next AllocationGroupStatus) bool {
	switch a.Status {
	case AllocationGroupStatusPlanned:
		switch next {
		case AllocationGroupStatusScheduled:
			return true
		}
		return false
	case AllocationGroupStatusScheduled:
		return next == AllocationGroupStatusInProgress || next == AllocationGroupStatusCancelled
	case AllocationGroupStatusInProgress:
		switch next {
		case AllocationGroupStatusCompleted:
			return true
		}
		return false
	case AllocationGroupStatusCompleted:
		switch next {
		case AllocationGroupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationGroup) MoveTo(next AllocationGroupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation group %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "allocation group", a.Code)
}

func (a *AllocationGroup) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AllocationGroup) ProjectedTotal() float64 {
	return math.Round(a.Threshold*a.FloorValue*100) / 100
}

func (a *AllocationGroup) Copy() *AllocationGroup {
	return &AllocationGroup{
		Code:       a.Code,
		Label:      a.Label,
		Threshold:  a.Threshold,
		FloorValue: a.FloorValue,
		Attributes: a.Attributes,
		Status:     a.Status,
	}
}

func (a *AllocationGroup) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationGroup starts a allocation group in status planned.
func NewAllocationGroup(code string, label string) *AllocationGroup {
	return &AllocationGroup{
		Code:       code,
		Label:      label,
		Threshold:  0.0,
		FloorValue: 0.0,
		Attributes: map[string]string{},
		Status:     AllocationGroupStatusPlanned,
	}
}

// AllocationGroupRule is a rule a allocation group must pass. Check returns its problems, or none.
type AllocationGroupRule interface {
	Check(item *AllocationGroup) []string
}

type AllocationGroupFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationGroupRule = (*AllocationGroupFloorValueRangeRule)(nil)

func (a *AllocationGroupFloorValueRangeRule) Check(item *AllocationGroup) []string {
	value := item.FloorValue
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationGroupAllowedLabelRule struct {
	Allowed []string
}

var _ AllocationGroupRule = (*AllocationGroupAllowedLabelRule)(nil)

func (a *AllocationGroupAllowedLabelRule) Check(item *AllocationGroup) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is not allowed", item.Label)}
	}
	return []string{}
}

type AllocationGroupThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationGroupRule = (*AllocationGroupThresholdRangeRule)(nil)

func (a *AllocationGroupThresholdRangeRule) Check(item *AllocationGroup) []string {
	value := item.Threshold
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AllocationGroupValidator runs every rule of a allocation group.
type AllocationGroupValidator struct {
	Rules []AllocationGroupRule
}

func (a *AllocationGroupValidator) Validate(item *AllocationGroup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationGroupValidator) RequireValid(item *AllocationGroup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationGroupValidator) ValidateAll(items []*AllocationGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationGroupValidator() *AllocationGroupValidator {
	return &AllocationGroupValidator{
		Rules: []AllocationGroupRule{
			&AllocationGroupFloorValueRangeRule{Min: 2.1, Max: 2156.8},
			&AllocationGroupAllowedLabelRule{Allowed: []string{"manual", "tiered", "capped"}},
			&AllocationGroupThresholdRangeRule{Min: 1.9, Max: 4640.5},
		},
	}
}

// AllocationGroupStore keeps allocation groups by code.
type AllocationGroupStore interface {
	Find(code string) (*AllocationGroup, bool)
	Save(item *AllocationGroup)
	Remove(code string) bool
	List() []*AllocationGroup
}

// MemoryAllocationGroupStore keeps records in memory, in the order they were first saved.
type MemoryAllocationGroupStore struct {
	Items map[string]*AllocationGroup
	Order []string
}

var _ AllocationGroupStore = (*MemoryAllocationGroupStore)(nil)

func (m *MemoryAllocationGroupStore) Find(code string) (*AllocationGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationGroupStore) Save(item *AllocationGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationGroupStore) Remove(code string) bool {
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

func (m *MemoryAllocationGroupStore) List() []*AllocationGroup {
	out := []*AllocationGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationGroupStore() AllocationGroupStore {
	return &MemoryAllocationGroupStore{Items: map[string]*AllocationGroup{}, Order: []string{}}
}

// CachedAllocationGroupStore serves reads from a short-lived cache in front of another store.
type CachedAllocationGroupStore struct {
	Inner  AllocationGroupStore
	Cache  *cache.TTLCache[*AllocationGroup]
	Hits   int
	Misses int
}

var _ AllocationGroupStore = (*CachedAllocationGroupStore)(nil)

func (c *CachedAllocationGroupStore) Find(code string) (*AllocationGroup, bool) {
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

func (c *CachedAllocationGroupStore) Save(item *AllocationGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationGroupStore) List() []*AllocationGroup {
	return c.Inner.List()
}

func NewCachedAllocationGroupStore(inner AllocationGroupStore, ttl int, clockValue clock.Clock) AllocationGroupStore {
	return &CachedAllocationGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationGroupQuery selects allocation groups. Empty fields match all.
type AllocationGroupQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (a *AllocationGroupQuery) Matches(item *AllocationGroup) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.FloorValue < a.MinFloorValue {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationGroupQuery) Apply(items []*AllocationGroup) []*AllocationGroup {
	matched := collections.Filter(items, func(candidate *AllocationGroup) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationGroups(store AllocationGroupStore, query *AllocationGroupQuery) []*AllocationGroup {
	return query.Apply(store.List())
}

// AllocationGroupStep is one step of the allocation group calculation.
type AllocationGroupStep interface {
	Describe() string
	Adjust(item *AllocationGroup, value float64) float64
}

type AllocationGroupThresholdOffsetAdjuster struct {
	Weight float64
}

var _ AllocationGroupStep = (*AllocationGroupThresholdOffsetAdjuster)(nil)

func (a *AllocationGroupThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", a.Weight)
}

func (a *AllocationGroupThresholdOffsetAdjuster) Adjust(item *AllocationGroup, value float64) float64 {
	return value + item.Threshold*a.Weight
}

type CapAllocationGroupAdjuster struct {
	Cap float64
}

var _ AllocationGroupStep = (*CapAllocationGroupAdjuster)(nil)

func (c *CapAllocationGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationGroupAdjuster) Adjust(item *AllocationGroup, value float64) float64 {
	return min(value, c.Cap)
}

type LabelAllocationGroupAdjuster struct {
	Factors map[string]float64
}

var _ AllocationGroupStep = (*LabelAllocationGroupAdjuster)(nil)

func (l *LabelAllocationGroupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAllocationGroupAdjuster) Adjust(item *AllocationGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AllocationGroupEngine runs the allocation group steps in order and keeps a trace of each.
type AllocationGroupEngine struct {
	Steps   []AllocationGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationGroupEngine) Compute(item *AllocationGroup) float64 {
	current := item.ProjectedTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationGroupEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationGroupEngine) EvaluateAll(items []*AllocationGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAllocationGroupEngine() *AllocationGroupEngine {
	return &AllocationGroupEngine{
		Steps: []AllocationGroupStep{
			&AllocationGroupThresholdOffsetAdjuster{Weight: 1.97},
			&CapAllocationGroupAdjuster{Cap: 38175.0},
			&LabelAllocationGroupAdjuster{Factors: map[string]float64{"central": 0.83}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 46964.7,
	}
}

// AllocationGroupReport totals of allocation groups by label.
type AllocationGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationGroupReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationGroupReport(title string, items []*AllocationGroup, clockValue clock.Clock) *AllocationGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &AllocationGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AllocationGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AllocationGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func AllocationGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// AllocationGroupBudgetFit counts how many amounts fit in a budget of 45512.0, in order.
func AllocationGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45512.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
