// Package allocation holds the manual churn allocation records of insights's churn work, and the rules,
// stores, and calculations around them.
package allocation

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

// ManualChurnAllocationStatus where a manual churn allocation is in its life cycle.
type ManualChurnAllocationStatus string

const (
	ManualChurnAllocationStatusPlanned    ManualChurnAllocationStatus = "planned"
	ManualChurnAllocationStatusScheduled  ManualChurnAllocationStatus = "scheduled"
	ManualChurnAllocationStatusInProgress ManualChurnAllocationStatus = "in_progress"
	ManualChurnAllocationStatusCompleted  ManualChurnAllocationStatus = "completed"
	ManualChurnAllocationStatusCancelled  ManualChurnAllocationStatus = "cancelled"
)

// ManualChurnAllocation is one manual churn allocation, with what the planners need to act on it.
type ManualChurnAllocation struct {
	Code      string
	Label     string
	Checksum  string
	ShelfCode string
	Category  string
	Score     float64
	Status    ManualChurnAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualChurnAllocation) IsTerminal() bool {
	switch m.Status {
	case ManualChurnAllocationStatusCancelled:
		return true
	}
	return false
}

func (m *ManualChurnAllocation) CanMoveTo(next ManualChurnAllocationStatus) bool {
	switch m.Status {
	case ManualChurnAllocationStatusPlanned:
		return next == ManualChurnAllocationStatusCompleted
	case ManualChurnAllocationStatusScheduled:
		return next == ManualChurnAllocationStatusCompleted
	case ManualChurnAllocationStatusInProgress:
		return next == ManualChurnAllocationStatusCancelled
	case ManualChurnAllocationStatusCompleted:
		return next == ManualChurnAllocationStatusCancelled
	}
	return false
}

func (m *ManualChurnAllocation) MoveTo(next ManualChurnAllocationStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual churn allocation %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualChurnAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Label)
}

func (m *ManualChurnAllocation) MeasuredValue() float64 {
	return m.Score
}

func (m *ManualChurnAllocation) Copy() *ManualChurnAllocation {
	return &ManualChurnAllocation{
		Code:      m.Code,
		Label:     m.Label,
		Checksum:  m.Checksum,
		ShelfCode: m.ShelfCode,
		Category:  m.Category,
		Score:     m.Score,
		Status:    m.Status,
	}
}

func (m *ManualChurnAllocation) GroupKey() string {
	return text.Normalize(m.Category)
}

// NewManualChurnAllocation starts a manual churn allocation in status planned.
func NewManualChurnAllocation(code string, label string) *ManualChurnAllocation {
	return &ManualChurnAllocation{
		Code:      code,
		Label:     label,
		Checksum:  "",
		ShelfCode: "",
		Category:  "",
		Score:     0.0,
		Status:    ManualChurnAllocationStatusPlanned,
	}
}

// ManualChurnAllocationRule is a rule a manual churn allocation must pass. Check returns its problems, or
// none.
type ManualChurnAllocationRule interface {
	Check(item *ManualChurnAllocation) []string
}

type ManualChurnAllocationScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ManualChurnAllocationRule = (*ManualChurnAllocationScoreRangeRule)(nil)

func (m *ManualChurnAllocationScoreRangeRule) Check(item *ManualChurnAllocation) []string {
	value := item.Score
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualChurnAllocationRequiredLabelRule struct {
	Message string
}

var _ ManualChurnAllocationRule = (*ManualChurnAllocationRequiredLabelRule)(nil)

func (m *ManualChurnAllocationRequiredLabelRule) Check(item *ManualChurnAllocation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualChurnAllocationRequiredCodeRule struct {
	Message string
}

var _ ManualChurnAllocationRule = (*ManualChurnAllocationRequiredCodeRule)(nil)

func (m *ManualChurnAllocationRequiredCodeRule) Check(item *ManualChurnAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualChurnAllocationValidator runs every rule of a manual churn allocation.
type ManualChurnAllocationValidator struct {
	Rules []ManualChurnAllocationRule
}

func (m *ManualChurnAllocationValidator) Validate(item *ManualChurnAllocation) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualChurnAllocationValidator) RequireValid(item *ManualChurnAllocation) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualChurnAllocationValidator) ValidateAll(items []*ManualChurnAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualChurnAllocationValidator() *ManualChurnAllocationValidator {
	return &ManualChurnAllocationValidator{
		Rules: []ManualChurnAllocationRule{
			&ManualChurnAllocationScoreRangeRule{Min: 0.1, Max: 4558.4},
			&ManualChurnAllocationRequiredLabelRule{Message: "manual churn allocation needs an entry"},
			&ManualChurnAllocationRequiredCodeRule{Message: "manual churn allocation needs an entry"},
		},
	}
}

// ManualChurnAllocationStore keeps manual churn allocations by code.
type ManualChurnAllocationStore interface {
	Find(code string) (*ManualChurnAllocation, bool)
	Save(item *ManualChurnAllocation)
	Remove(code string) bool
	List() []*ManualChurnAllocation
}

// MemoryManualChurnAllocationStore keeps records in memory, in the order they were first saved.
type MemoryManualChurnAllocationStore struct {
	Items map[string]*ManualChurnAllocation
	Order []string
}

var _ ManualChurnAllocationStore = (*MemoryManualChurnAllocationStore)(nil)

func (m *MemoryManualChurnAllocationStore) Find(code string) (*ManualChurnAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualChurnAllocationStore) Save(item *ManualChurnAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualChurnAllocationStore) Remove(code string) bool {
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

func (m *MemoryManualChurnAllocationStore) List() []*ManualChurnAllocation {
	out := []*ManualChurnAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualChurnAllocationStore() ManualChurnAllocationStore {
	return &MemoryManualChurnAllocationStore{Items: map[string]*ManualChurnAllocation{}, Order: []string{}}
}

// CachedManualChurnAllocationStore serves reads from a short-lived cache in front of another store.
type CachedManualChurnAllocationStore struct {
	Inner  ManualChurnAllocationStore
	Cache  *cache.TTLCache[*ManualChurnAllocation]
	Hits   int
	Misses int
}

var _ ManualChurnAllocationStore = (*CachedManualChurnAllocationStore)(nil)

func (c *CachedManualChurnAllocationStore) Find(code string) (*ManualChurnAllocation, bool) {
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

func (c *CachedManualChurnAllocationStore) Save(item *ManualChurnAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualChurnAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualChurnAllocationStore) List() []*ManualChurnAllocation {
	return c.Inner.List()
}

func NewCachedManualChurnAllocationStore(inner ManualChurnAllocationStore, ttl int, clockValue clock.Clock) ManualChurnAllocationStore {
	return &CachedManualChurnAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualChurnAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualChurnAllocationQuery selects manual churn allocations. Empty fields match all.
type ManualChurnAllocationQuery struct {
	Category string
	MinScore float64
	Statuses []string
	Limit    int
}

func (m *ManualChurnAllocationQuery) Matches(item *ManualChurnAllocation) bool {
	if m.Category != "" && text.Normalize(item.Category) != text.Normalize(m.Category) {
		return false
	}
	if item.Score < m.MinScore {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualChurnAllocationQuery) Apply(items []*ManualChurnAllocation) []*ManualChurnAllocation {
	matched := collections.Filter(items, func(candidate *ManualChurnAllocation) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualChurnAllocations(store ManualChurnAllocationStore, query *ManualChurnAllocationQuery) []*ManualChurnAllocation {
	return query.Apply(store.List())
}

// ManualChurnAllocationModifier is one step of the manual churn allocation calculation.
type ManualChurnAllocationModifier interface {
	Describe() string
	Adjust(item *ManualChurnAllocation, value float64) float64
}

type CapManualChurnAllocationAdjuster struct {
	Cap float64
}

var _ ManualChurnAllocationModifier = (*CapManualChurnAllocationAdjuster)(nil)

func (c *CapManualChurnAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualChurnAllocationAdjuster) Adjust(item *ManualChurnAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type TieredManualChurnAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualChurnAllocationModifier = (*TieredManualChurnAllocationAdjuster)(nil)

func (tmcaa *TieredManualChurnAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmcaa.Bounds))
}

func (tmcaa *TieredManualChurnAllocationAdjuster) Adjust(item *ManualChurnAllocation, value float64) float64 {
	for index := range len(tmcaa.Bounds) {
		if value <= tmcaa.Bounds[index] && index < len(tmcaa.Rates) {
			return value * tmcaa.Rates[index]
		}
	}
	return value
}

type PercentManualChurnAllocationAdjuster struct {
	Percent float64
}

var _ ManualChurnAllocationModifier = (*PercentManualChurnAllocationAdjuster)(nil)

func (p *PercentManualChurnAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualChurnAllocationAdjuster) Adjust(item *ManualChurnAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingManualChurnAllocationAdjuster struct {
	Step float64
}

var _ ManualChurnAllocationModifier = (*RoundingManualChurnAllocationAdjuster)(nil)

func (r *RoundingManualChurnAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualChurnAllocationAdjuster) Adjust(item *ManualChurnAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedManualChurnAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualChurnAllocationModifier = (*FlaggedManualChurnAllocationAdjuster)(nil)

func (f *FlaggedManualChurnAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualChurnAllocationAdjuster) Adjust(item *ManualChurnAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ManualChurnAllocationEngine runs the manual churn allocation steps in order and keeps a trace of each.
type ManualChurnAllocationEngine struct {
	Steps   []ManualChurnAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualChurnAllocationEngine) Evaluate(item *ManualChurnAllocation) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualChurnAllocationEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualChurnAllocationEngine) EvaluateAll(items []*ManualChurnAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualChurnAllocationEngine(flagsValue *flags.Registry) *ManualChurnAllocationEngine {
	return &ManualChurnAllocationEngine{
		Steps: []ManualChurnAllocationModifier{
			&CapManualChurnAllocationAdjuster{Cap: 18171.0},
			&TieredManualChurnAllocationAdjuster{
				Bounds: []float64{8031.0, 8730.0},
				Rates:  []float64{1.14, 0.85},
			},
			&PercentManualChurnAllocationAdjuster{Percent: -19.2},
			&RoundingManualChurnAllocationAdjuster{Step: 0.05},
			&FlaggedManualChurnAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-churn-allocation-adaptive",
				Percent: -9.8,
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 37131.8,
	}
}

// ManualChurnAllocationView how screens and exports show a manual churn allocation.
type ManualChurnAllocationView struct {
	CodeText    string
	Label       string
	Checksum    string
	ShelfCode   string
	Category    string
	Score       string
	StatusLabel string
}

func ToManualChurnAllocationView(item *ManualChurnAllocation) *ManualChurnAllocationView {
	return &ManualChurnAllocationView{
		CodeText:    item.Code,
		Label:       text.Truncate(item.Label, 40),
		Checksum:    item.Checksum,
		ShelfCode:   text.Truncate(item.ShelfCode, 40),
		Category:    item.Category,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualChurnAllocationViews(items []*ManualChurnAllocation) []*ManualChurnAllocationView {
	views := []*ManualChurnAllocationView{}
	for _, item := range items {
		views = append(views, ToManualChurnAllocationView(item))
	}
	return views
}

func SumManualChurnAllocationView(view *ManualChurnAllocationView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// ManualChurnAllocationReport totals of manual churn allocations by category.
type ManualChurnAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualChurnAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualChurnAllocationReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualChurnAllocationReport(title string, items []*ManualChurnAllocation, clockValue clock.Clock) *ManualChurnAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ManualChurnAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualChurnAllocationCoordinator moves manual churn allocations through their life cycle and keeps a
// journal of what it did.
type ManualChurnAllocationCoordinator struct {
	Store     ManualChurnAllocationStore
	Validator *ManualChurnAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualChurnAllocationEngine
}

func (m *ManualChurnAllocationCoordinator) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualChurnAllocationCoordinator) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual churn allocation %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualChurnAllocationStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *ManualChurnAllocationCoordinator) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual churn allocation %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualChurnAllocationStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *ManualChurnAllocationCoordinator) Evaluate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual churn allocation %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualChurnAllocationCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualChurnAllocationCoordinator(store ManualChurnAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualChurnAllocationCoordinator {
	return &ManualChurnAllocationCoordinator{
		Store:     store,
		Validator: DefaultManualChurnAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualChurnAllocationEngine(flagsValue),
	}
}

// ManualChurnAllocationBudgetFit counts how many amounts fit in a budget of 29981.0, in order.
func ManualChurnAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29981.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualChurnAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func ManualChurnAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeManualChurnAllocation runs the default retry policy against a probe that succeeds late.
func ProbeManualChurnAllocation() int {
	policy := retry.DefaultPolicy("manual-churn-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
