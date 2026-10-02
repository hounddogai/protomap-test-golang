package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedOnboardingGroupStatus where a weighted onboarding group is in its life cycle.
type WeightedOnboardingGroupStatus string

const (
	WeightedOnboardingGroupStatusPlanned    WeightedOnboardingGroupStatus = "planned"
	WeightedOnboardingGroupStatusScheduled  WeightedOnboardingGroupStatus = "scheduled"
	WeightedOnboardingGroupStatusInProgress WeightedOnboardingGroupStatus = "in_progress"
	WeightedOnboardingGroupStatusCompleted  WeightedOnboardingGroupStatus = "completed"
	WeightedOnboardingGroupStatusCancelled  WeightedOnboardingGroupStatus = "cancelled"
)

// WeightedOnboardingGroup is a weighted onboarding group as the onboarding team keeps it.
type WeightedOnboardingGroup struct {
	Code      string
	Title     string
	Cost      float64
	Discount  float64
	Version   int
	ListPrice float64
	Status    WeightedOnboardingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedOnboardingGroup) IsTerminal() bool {
	switch w.Status {
	case WeightedOnboardingGroupStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedOnboardingGroup) CanMoveTo(next WeightedOnboardingGroupStatus) bool {
	switch w.Status {
	case WeightedOnboardingGroupStatusPlanned:
		switch next {
		case WeightedOnboardingGroupStatusScheduled:
			return true
		}
		return false
	case WeightedOnboardingGroupStatusScheduled:
		return next == WeightedOnboardingGroupStatusCompleted || next == WeightedOnboardingGroupStatusCancelled
	case WeightedOnboardingGroupStatusInProgress:
		switch next {
		case WeightedOnboardingGroupStatusCancelled:
			return true
		}
		return false
	case WeightedOnboardingGroupStatusCompleted:
		switch next {
		case WeightedOnboardingGroupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedOnboardingGroup) MoveTo(next WeightedOnboardingGroupStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted onboarding group %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Version += 1
	return nil
}

func (w *WeightedOnboardingGroup) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Title)
}

func (w *WeightedOnboardingGroup) WeightedTotal() float64 {
	return math.Round((float64(w.Version)-w.ListPrice)*100) / 100
}

func (w *WeightedOnboardingGroup) Copy() *WeightedOnboardingGroup {
	return &WeightedOnboardingGroup{
		Code:      w.Code,
		Title:     w.Title,
		Cost:      w.Cost,
		Discount:  w.Discount,
		Version:   w.Version,
		ListPrice: w.ListPrice,
		Status:    w.Status,
	}
}

func (w *WeightedOnboardingGroup) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedOnboardingGroup starts a weighted onboarding group in status planned.
func NewWeightedOnboardingGroup(code string, title string) *WeightedOnboardingGroup {
	return &WeightedOnboardingGroup{
		Code:      code,
		Title:     title,
		Cost:      0.0,
		Discount:  0.0,
		Version:   0,
		ListPrice: 0.0,
		Status:    WeightedOnboardingGroupStatusPlanned,
	}
}

// WeightedOnboardingGroupRule is a rule a weighted onboarding group must pass. Check returns its problems, or
// none.
type WeightedOnboardingGroupRule interface {
	Check(item *WeightedOnboardingGroup) []string
}

type WeightedOnboardingGroupDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedOnboardingGroupRule = (*WeightedOnboardingGroupDiscountRangeRule)(nil)

func (w *WeightedOnboardingGroupDiscountRangeRule) Check(item *WeightedOnboardingGroup) []string {
	value := item.Discount
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedOnboardingGroupAllowedTitleRule struct {
	Allowed []string
}

var _ WeightedOnboardingGroupRule = (*WeightedOnboardingGroupAllowedTitleRule)(nil)

func (w *WeightedOnboardingGroupAllowedTitleRule) Check(item *WeightedOnboardingGroup) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type WeightedOnboardingGroupListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedOnboardingGroupRule = (*WeightedOnboardingGroupListPriceRangeRule)(nil)

func (w *WeightedOnboardingGroupListPriceRangeRule) Check(item *WeightedOnboardingGroup) []string {
	value := item.ListPrice
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedOnboardingGroupRequiredCodeRule struct {
	Message string
}

var _ WeightedOnboardingGroupRule = (*WeightedOnboardingGroupRequiredCodeRule)(nil)

func (w *WeightedOnboardingGroupRequiredCodeRule) Check(item *WeightedOnboardingGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedOnboardingGroupValidator runs every rule of a weighted onboarding group.
type WeightedOnboardingGroupValidator struct {
	Rules []WeightedOnboardingGroupRule
}

func (w *WeightedOnboardingGroupValidator) Validate(item *WeightedOnboardingGroup) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedOnboardingGroupValidator) RequireValid(item *WeightedOnboardingGroup) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedOnboardingGroupValidator) ValidateAll(items []*WeightedOnboardingGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedOnboardingGroupValidator() *WeightedOnboardingGroupValidator {
	return &WeightedOnboardingGroupValidator{
		Rules: []WeightedOnboardingGroupRule{
			&WeightedOnboardingGroupDiscountRangeRule{Min: 6.9, Max: 3569.3},
			&WeightedOnboardingGroupAllowedTitleRule{Allowed: []string{"legacy", "lenient", "primary"}},
			&WeightedOnboardingGroupListPriceRangeRule{Min: 3.1, Max: 2517.2},
			&WeightedOnboardingGroupRequiredCodeRule{Message: "weighted onboarding group needs an entry"},
		},
	}
}

// WeightedOnboardingGroupStore keeps weighted onboarding groups by code.
type WeightedOnboardingGroupStore interface {
	Find(code string) (*WeightedOnboardingGroup, bool)
	Save(item *WeightedOnboardingGroup)
	Remove(code string) bool
	List() []*WeightedOnboardingGroup
}

// MemoryWeightedOnboardingGroupStore keeps records in memory, in the order they were first saved.
type MemoryWeightedOnboardingGroupStore struct {
	Items map[string]*WeightedOnboardingGroup
	Order []string
}

var _ WeightedOnboardingGroupStore = (*MemoryWeightedOnboardingGroupStore)(nil)

func (m *MemoryWeightedOnboardingGroupStore) Find(code string) (*WeightedOnboardingGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedOnboardingGroupStore) Save(item *WeightedOnboardingGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedOnboardingGroupStore) Remove(code string) bool {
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

func (m *MemoryWeightedOnboardingGroupStore) List() []*WeightedOnboardingGroup {
	out := []*WeightedOnboardingGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedOnboardingGroupStore() WeightedOnboardingGroupStore {
	return &MemoryWeightedOnboardingGroupStore{Items: map[string]*WeightedOnboardingGroup{}, Order: []string{}}
}

// CachedWeightedOnboardingGroupStore serves reads from a short-lived cache in front of another store.
type CachedWeightedOnboardingGroupStore struct {
	Inner  WeightedOnboardingGroupStore
	Cache  *cache.TTLCache[*WeightedOnboardingGroup]
	Hits   int
	Misses int
}

var _ WeightedOnboardingGroupStore = (*CachedWeightedOnboardingGroupStore)(nil)

func (c *CachedWeightedOnboardingGroupStore) Find(code string) (*WeightedOnboardingGroup, bool) {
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

func (c *CachedWeightedOnboardingGroupStore) Save(item *WeightedOnboardingGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedOnboardingGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedOnboardingGroupStore) List() []*WeightedOnboardingGroup {
	return c.Inner.List()
}

func NewCachedWeightedOnboardingGroupStore(inner WeightedOnboardingGroupStore, ttl int, clockValue clock.Clock) WeightedOnboardingGroupStore {
	return &CachedWeightedOnboardingGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedOnboardingGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedOnboardingGroupQuery selects weighted onboarding groups. Empty fields match all.
type WeightedOnboardingGroupQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (w *WeightedOnboardingGroupQuery) Matches(item *WeightedOnboardingGroup) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.Cost < w.MinCost {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedOnboardingGroupQuery) Apply(items []*WeightedOnboardingGroup) []*WeightedOnboardingGroup {
	matched := collections.Filter(items, func(candidate *WeightedOnboardingGroup) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedOnboardingGroups(store WeightedOnboardingGroupStore, query *WeightedOnboardingGroupQuery) []*WeightedOnboardingGroup {
	return query.Apply(store.List())
}

// WeightedOnboardingGroupStep is one step of the weighted onboarding group calculation.
type WeightedOnboardingGroupStep interface {
	Describe() string
	Adjust(item *WeightedOnboardingGroup, value float64) float64
}

type PercentWeightedOnboardingGroupAdjuster struct {
	Percent float64
}

var _ WeightedOnboardingGroupStep = (*PercentWeightedOnboardingGroupAdjuster)(nil)

func (p *PercentWeightedOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedOnboardingGroupAdjuster) Adjust(item *WeightedOnboardingGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedOnboardingGroupAdjuster struct {
	Step float64
}

var _ WeightedOnboardingGroupStep = (*RoundingWeightedOnboardingGroupAdjuster)(nil)

func (r *RoundingWeightedOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedOnboardingGroupAdjuster) Adjust(item *WeightedOnboardingGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumWeightedOnboardingGroupAdjuster struct {
	Minimum float64
}

var _ WeightedOnboardingGroupStep = (*MinimumWeightedOnboardingGroupAdjuster)(nil)

func (m *MinimumWeightedOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedOnboardingGroupAdjuster) Adjust(item *WeightedOnboardingGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type WeightedOnboardingGroupCostOffsetAdjuster struct {
	Weight float64
}

var _ WeightedOnboardingGroupStep = (*WeightedOnboardingGroupCostOffsetAdjuster)(nil)

func (w *WeightedOnboardingGroupCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", w.Weight)
}

func (w *WeightedOnboardingGroupCostOffsetAdjuster) Adjust(item *WeightedOnboardingGroup, value float64) float64 {
	return value + item.Cost*w.Weight
}

type FlaggedWeightedOnboardingGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedOnboardingGroupStep = (*FlaggedWeightedOnboardingGroupAdjuster)(nil)

func (f *FlaggedWeightedOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedOnboardingGroupAdjuster) Adjust(item *WeightedOnboardingGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredWeightedOnboardingGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedOnboardingGroupStep = (*TieredWeightedOnboardingGroupAdjuster)(nil)

func (twoga *TieredWeightedOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twoga.Bounds))
}

func (twoga *TieredWeightedOnboardingGroupAdjuster) Adjust(item *WeightedOnboardingGroup, value float64) float64 {
	for index := range len(twoga.Bounds) {
		if value <= twoga.Bounds[index] && index < len(twoga.Rates) {
			return value * twoga.Rates[index]
		}
	}
	return value
}

// WeightedOnboardingGroupEngine runs the weighted onboarding group steps in order and keeps a trace of each.
type WeightedOnboardingGroupEngine struct {
	Steps   []WeightedOnboardingGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedOnboardingGroupEngine) Price(item *WeightedOnboardingGroup) float64 {
	current := item.WeightedTotal()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedOnboardingGroupEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedOnboardingGroupEngine) EvaluateAll(items []*WeightedOnboardingGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedOnboardingGroupEngine(flagsValue *flags.Registry) *WeightedOnboardingGroupEngine {
	return &WeightedOnboardingGroupEngine{
		Steps: []WeightedOnboardingGroupStep{
			&PercentWeightedOnboardingGroupAdjuster{Percent: 7.8},
			&RoundingWeightedOnboardingGroupAdjuster{Step: 1.0},
			&MinimumWeightedOnboardingGroupAdjuster{Minimum: 29.5},
			&WeightedOnboardingGroupCostOffsetAdjuster{Weight: 1.1},
			&FlaggedWeightedOnboardingGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-onboarding-group-batched",
				Percent: -9.5,
			},
			&TieredWeightedOnboardingGroupAdjuster{
				Bounds: []float64{536.0, 2082.0, 9800.0},
				Rates:  []float64{0.88, 1.14, 1.19},
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 30994.0,
	}
}

// WeightedOnboardingGroupView how screens and exports show a weighted onboarding group.
type WeightedOnboardingGroupView struct {
	Code          string
	TitleText     string
	Cost          string
	DiscountText  string
	Version       string
	ListPriceText string
	StatusLabel   string
}

func ToWeightedOnboardingGroupView(item *WeightedOnboardingGroup) *WeightedOnboardingGroupView {
	return &WeightedOnboardingGroupView{
		Code:          text.Truncate(item.Code, 120),
		TitleText:     item.Title,
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DiscountText:  strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Version:       strconv.Itoa(item.Version),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedOnboardingGroupViews(items []*WeightedOnboardingGroup) []*WeightedOnboardingGroupView {
	views := []*WeightedOnboardingGroupView{}
	for _, item := range items {
		views = append(views, ToWeightedOnboardingGroupView(item))
	}
	return views
}

func SumWeightedOnboardingGroupView(view *WeightedOnboardingGroupView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedCost + parsedDiscount + float64(parsedVersion), nil
}

// WeightedOnboardingGroupReport totals of weighted onboarding groups by title.
type WeightedOnboardingGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedOnboardingGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedOnboardingGroupReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedOnboardingGroupReport(title string, items []*WeightedOnboardingGroup, clockValue clock.Clock) *WeightedOnboardingGroupReport {
	groups := collections.GroupBy(items, func(entry *WeightedOnboardingGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedOnboardingGroup) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedOnboardingGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeWeightedOnboardingGroup runs the default retry policy against a probe that succeeds late.
func ProbeWeightedOnboardingGroup() int {
	policy := retry.DefaultPolicy("weighted-onboarding-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedOnboardingGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func WeightedOnboardingGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func WeightedOnboardingGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
