package variance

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

// FeeAllocationStatus where a fee allocation is in its life cycle.
type FeeAllocationStatus string

const (
	FeeAllocationStatusOpen     FeeAllocationStatus = "open"
	FeeAllocationStatusInReview FeeAllocationStatus = "in_review"
	FeeAllocationStatusResolved FeeAllocationStatus = "resolved"
	FeeAllocationStatusReopened FeeAllocationStatus = "reopened"
	FeeAllocationStatusArchived FeeAllocationStatus = "archived"
)

// FeeAllocation is a fee allocation as the fee team keeps it.
type FeeAllocation struct {
	Code        string
	Name        string
	Ratio       float64
	Tags        []string
	Description string
	Status      FeeAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeAllocation) IsTerminal() bool {
	switch f.Status {
	case FeeAllocationStatusArchived:
		return true
	}
	return false
}

func (f *FeeAllocation) CanMoveTo(next FeeAllocationStatus) bool {
	switch f.Status {
	case FeeAllocationStatusOpen:
		return next == FeeAllocationStatusResolved || next == FeeAllocationStatusArchived
	case FeeAllocationStatusInReview:
		return next == FeeAllocationStatusReopened || next == FeeAllocationStatusArchived
	case FeeAllocationStatusResolved:
		return next == FeeAllocationStatusReopened || next == FeeAllocationStatusArchived
	case FeeAllocationStatusReopened:
		return next == FeeAllocationStatusArchived
	}
	return false
}

func (f *FeeAllocation) MoveTo(next FeeAllocationStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee allocation %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeAllocation) Label() string {
	return fmt.Sprintf("%v %v", "fee allocation", f.Code)
}

func (f *FeeAllocation) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FeeAllocation) MeasuredValue() float64 {
	return f.Ratio
}

func (f *FeeAllocation) Copy() *FeeAllocation {
	return &FeeAllocation{
		Code:        f.Code,
		Name:        f.Name,
		Ratio:       f.Ratio,
		Tags:        f.Tags,
		Description: f.Description,
		Status:      f.Status,
	}
}

func (f *FeeAllocation) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFeeAllocation starts a fee allocation in status open.
func NewFeeAllocation(code string, name string) *FeeAllocation {
	return &FeeAllocation{
		Code:        code,
		Name:        name,
		Ratio:       0.0,
		Tags:        []string{},
		Description: "",
		Status:      FeeAllocationStatusOpen,
	}
}

// FeeAllocationRule is a rule a fee allocation must pass. Check returns its problems, or none.
type FeeAllocationRule interface {
	Check(item *FeeAllocation) []string
}

type FeeAllocationRequiredCodeRule struct {
	Message string
}

var _ FeeAllocationRule = (*FeeAllocationRequiredCodeRule)(nil)

func (f *FeeAllocationRequiredCodeRule) Check(item *FeeAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeAllocationAllowedCodeRule struct {
	Allowed []string
}

var _ FeeAllocationRule = (*FeeAllocationAllowedCodeRule)(nil)

func (f *FeeAllocationAllowedCodeRule) Check(item *FeeAllocation) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type FeeAllocationRequiredDescriptionRule struct {
	Message string
}

var _ FeeAllocationRule = (*FeeAllocationRequiredDescriptionRule)(nil)

func (f *FeeAllocationRequiredDescriptionRule) Check(item *FeeAllocation) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeAllocationRatioRangeRule struct {
	Min float64
	Max float64
}

var _ FeeAllocationRule = (*FeeAllocationRatioRangeRule)(nil)

func (f *FeeAllocationRatioRangeRule) Check(item *FeeAllocation) []string {
	value := item.Ratio
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FeeAllocationValidator runs every rule of a fee allocation.
type FeeAllocationValidator struct {
	Rules []FeeAllocationRule
}

func (f *FeeAllocationValidator) Validate(item *FeeAllocation) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeAllocationValidator) RequireValid(item *FeeAllocation) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeAllocationValidator) ValidateAll(items []*FeeAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeAllocationValidator() *FeeAllocationValidator {
	return &FeeAllocationValidator{
		Rules: []FeeAllocationRule{
			&FeeAllocationRequiredCodeRule{Message: "fee allocation needs this field"},
			&FeeAllocationAllowedCodeRule{Allowed: []string{}},
			&FeeAllocationRequiredDescriptionRule{Message: "fee allocation needs a value"},
			&FeeAllocationRatioRangeRule{Min: 7.1, Max: 1409.6},
		},
	}
}

// FeeAllocationStore keeps fee allocations by code.
type FeeAllocationStore interface {
	Find(code string) (*FeeAllocation, bool)
	Save(item *FeeAllocation)
	Remove(code string) bool
	List() []*FeeAllocation
}

// MemoryFeeAllocationStore keeps records in memory, in the order they were first saved.
type MemoryFeeAllocationStore struct {
	Items map[string]*FeeAllocation
	Order []string
}

var _ FeeAllocationStore = (*MemoryFeeAllocationStore)(nil)

func (m *MemoryFeeAllocationStore) Find(code string) (*FeeAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeAllocationStore) Save(item *FeeAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeAllocationStore) Remove(code string) bool {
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

func (m *MemoryFeeAllocationStore) List() []*FeeAllocation {
	out := []*FeeAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeAllocationStore() FeeAllocationStore {
	return &MemoryFeeAllocationStore{Items: map[string]*FeeAllocation{}, Order: []string{}}
}

// CachedFeeAllocationStore serves reads from a short-lived cache in front of another store.
type CachedFeeAllocationStore struct {
	Inner  FeeAllocationStore
	Cache  *cache.TTLCache[*FeeAllocation]
	Hits   int
	Misses int
}

var _ FeeAllocationStore = (*CachedFeeAllocationStore)(nil)

func (c *CachedFeeAllocationStore) Find(code string) (*FeeAllocation, bool) {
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

func (c *CachedFeeAllocationStore) Save(item *FeeAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeAllocationStore) List() []*FeeAllocation {
	return c.Inner.List()
}

func NewCachedFeeAllocationStore(inner FeeAllocationStore, ttl int, clockValue clock.Clock) FeeAllocationStore {
	return &CachedFeeAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeAllocation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeAllocationQuery selects fee allocations. Empty fields match all.
type FeeAllocationQuery struct {
	Name     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (f *FeeAllocationQuery) Matches(item *FeeAllocation) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Ratio < f.MinRatio {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeAllocationQuery) Apply(items []*FeeAllocation) []*FeeAllocation {
	matched := collections.Filter(items, func(candidate *FeeAllocation) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeAllocations(store FeeAllocationStore, query *FeeAllocationQuery) []*FeeAllocation {
	return query.Apply(store.List())
}

// FeeAllocationModifier is one step of the fee allocation calculation.
type FeeAllocationModifier interface {
	Describe() string
	Adjust(item *FeeAllocation, value float64) float64
}

type FlaggedFeeAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeAllocationModifier = (*FlaggedFeeAllocationAdjuster)(nil)

func (f *FlaggedFeeAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeAllocationAdjuster) Adjust(item *FeeAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentFeeAllocationAdjuster struct {
	Percent float64
}

var _ FeeAllocationModifier = (*PercentFeeAllocationAdjuster)(nil)

func (p *PercentFeeAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeAllocationAdjuster) Adjust(item *FeeAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FeeAllocationRatioOffsetAdjuster struct {
	Weight float64
}

var _ FeeAllocationModifier = (*FeeAllocationRatioOffsetAdjuster)(nil)

func (f *FeeAllocationRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", f.Weight)
}

func (f *FeeAllocationRatioOffsetAdjuster) Adjust(item *FeeAllocation, value float64) float64 {
	return value + item.Ratio*f.Weight
}

// FeeAllocationEngine runs the fee allocation steps in order and keeps a trace of each.
type FeeAllocationEngine struct {
	Steps   []FeeAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeAllocationEngine) Compute(item *FeeAllocation) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeAllocationEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeAllocationEngine) EvaluateAll(items []*FeeAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFeeAllocationEngine(flagsValue *flags.Registry) *FeeAllocationEngine {
	return &FeeAllocationEngine{
		Steps: []FeeAllocationModifier{
			&FlaggedFeeAllocationAdjuster{Flags: flagsValue, Flag: "fee-allocation-tiered", Percent: -4.9},
			&PercentFeeAllocationAdjuster{Percent: -16.6},
			&FeeAllocationRatioOffsetAdjuster{Weight: 0.86},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 30774.9,
	}
}

// FeeAllocationView how screens and exports show a fee allocation.
type FeeAllocationView struct {
	CodeText    string
	Name        string
	Ratio       string
	Description string
	StatusLabel string
}

func ToFeeAllocationView(item *FeeAllocation) *FeeAllocationView {
	return &FeeAllocationView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Description: item.Description,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeAllocationViews(items []*FeeAllocation) []*FeeAllocationView {
	views := []*FeeAllocationView{}
	for _, item := range items {
		views = append(views, ToFeeAllocationView(item))
	}
	return views
}

func SumFeeAllocationView(view *FeeAllocationView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedRatio, nil
}

// FeeAllocationReport totals of fee allocations by name.
type FeeAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeAllocationReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeAllocationReport(title string, items []*FeeAllocation, clockValue clock.Clock) *FeeAllocationReport {
	groups := collections.GroupBy(items, func(entry *FeeAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FeeAllocation) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FeeAllocationReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeAllocationDesk moves fee allocations through their life cycle and keeps a journal of what it did.
type FeeAllocationDesk struct {
	Store     FeeAllocationStore
	Validator *FeeAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeAllocationEngine
}

func (f *FeeAllocationDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeAllocationDesk) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee allocation %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeAllocationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FeeAllocationDesk) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee allocation %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeAllocationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FeeAllocationDesk) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee allocation %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeAllocationDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFeeAllocationDesk(store FeeAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *FeeAllocationDesk {
	return &FeeAllocationDesk{
		Store:     store,
		Validator: DefaultFeeAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeAllocationEngine(flagsValue),
	}
}

// FeeAllocationBudgetFit counts how many amounts fit in a budget of 86344.0, in order.
func FeeAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86344.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeFeeAllocation runs the default retry policy against a probe that succeeds late.
func ProbeFeeAllocation() int {
	policy := retry.DefaultPolicy("fee-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeFeeAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
