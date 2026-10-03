package bundle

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

// BatchedShrinkMilestoneStatus where a batched shrink milestone is in its life cycle.
type BatchedShrinkMilestoneStatus string

const (
	BatchedShrinkMilestoneStatusDraft     BatchedShrinkMilestoneStatus = "draft"
	BatchedShrinkMilestoneStatusPending   BatchedShrinkMilestoneStatus = "pending"
	BatchedShrinkMilestoneStatusActive    BatchedShrinkMilestoneStatus = "active"
	BatchedShrinkMilestoneStatusSuspended BatchedShrinkMilestoneStatus = "suspended"
	BatchedShrinkMilestoneStatusClosed    BatchedShrinkMilestoneStatus = "closed"
)

// BatchedShrinkMilestone is a batched shrink milestone as the shrink team keeps it.
type BatchedShrinkMilestone struct {
	Code         string
	Title        string
	Cost         float64
	DiscountRate float64
	Brand        string
	GraceDays    int
	Status       BatchedShrinkMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedShrinkMilestone) IsTerminal() bool {
	switch b.Status {
	case BatchedShrinkMilestoneStatusClosed:
		return true
	}
	return false
}

func (b *BatchedShrinkMilestone) CanMoveTo(next BatchedShrinkMilestoneStatus) bool {
	switch b.Status {
	case BatchedShrinkMilestoneStatusDraft:
		return next == BatchedShrinkMilestoneStatusPending
	case BatchedShrinkMilestoneStatusPending:
		switch next {
		case BatchedShrinkMilestoneStatusActive, BatchedShrinkMilestoneStatusSuspended:
			return true
		}
		return false
	case BatchedShrinkMilestoneStatusActive:
		switch next {
		case BatchedShrinkMilestoneStatusSuspended, BatchedShrinkMilestoneStatusClosed:
			return true
		}
		return false
	case BatchedShrinkMilestoneStatusSuspended:
		return next == BatchedShrinkMilestoneStatusClosed
	}
	return false
}

func (b *BatchedShrinkMilestone) MoveTo(next BatchedShrinkMilestoneStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched shrink milestone %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedShrinkMilestone) Label() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Title)
}

func (b *BatchedShrinkMilestone) NetTotal() float64 {
	return math.Round((float64(b.GraceDays)-b.DiscountRate)*100) / 100
}

func (b *BatchedShrinkMilestone) Copy() *BatchedShrinkMilestone {
	return &BatchedShrinkMilestone{
		Code:         b.Code,
		Title:        b.Title,
		Cost:         b.Cost,
		DiscountRate: b.DiscountRate,
		Brand:        b.Brand,
		GraceDays:    b.GraceDays,
		Status:       b.Status,
	}
}

func (b *BatchedShrinkMilestone) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedShrinkMilestone starts a batched shrink milestone in status draft.
func NewBatchedShrinkMilestone(code string, title string) *BatchedShrinkMilestone {
	return &BatchedShrinkMilestone{
		Code:         code,
		Title:        title,
		Cost:         0.0,
		DiscountRate: 0.0,
		Brand:        "",
		GraceDays:    0,
		Status:       BatchedShrinkMilestoneStatusDraft,
	}
}

// BatchedShrinkMilestoneRule is a rule a batched shrink milestone must pass. Check returns its problems, or
// none.
type BatchedShrinkMilestoneRule interface {
	Check(item *BatchedShrinkMilestone) []string
}

type BatchedShrinkMilestoneAllowedBrandRule struct {
	Allowed []string
}

var _ BatchedShrinkMilestoneRule = (*BatchedShrinkMilestoneAllowedBrandRule)(nil)

func (b *BatchedShrinkMilestoneAllowedBrandRule) Check(item *BatchedShrinkMilestone) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is expired", item.Brand)}
	}
	return []string{}
}

type BatchedShrinkMilestoneCodePrefixRule struct {
	Prefix string
}

var _ BatchedShrinkMilestoneRule = (*BatchedShrinkMilestoneCodePrefixRule)(nil)

func (b *BatchedShrinkMilestoneCodePrefixRule) Check(item *BatchedShrinkMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedShrinkMilestoneBrandLengthRule struct {
	MaxLength int
}

var _ BatchedShrinkMilestoneRule = (*BatchedShrinkMilestoneBrandLengthRule)(nil)

func (b *BatchedShrinkMilestoneBrandLengthRule) Check(item *BatchedShrinkMilestone) []string {
	size := len(item.Brand)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedShrinkMilestoneCostRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedShrinkMilestoneRule = (*BatchedShrinkMilestoneCostRangeRule)(nil)

func (b *BatchedShrinkMilestoneCostRangeRule) Check(item *BatchedShrinkMilestone) []string {
	value := item.Cost
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, b.Max))
	}
	return problems
}

// BatchedShrinkMilestoneValidator runs every rule of a batched shrink milestone.
type BatchedShrinkMilestoneValidator struct {
	Rules []BatchedShrinkMilestoneRule
}

func (b *BatchedShrinkMilestoneValidator) Validate(item *BatchedShrinkMilestone) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedShrinkMilestoneValidator) RequireValid(item *BatchedShrinkMilestone) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedShrinkMilestoneValidator) ValidateAll(items []*BatchedShrinkMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedShrinkMilestoneValidator() *BatchedShrinkMilestoneValidator {
	return &BatchedShrinkMilestoneValidator{
		Rules: []BatchedShrinkMilestoneRule{
			&BatchedShrinkMilestoneAllowedBrandRule{Allowed: []string{}},
			&BatchedShrinkMilestoneCodePrefixRule{Prefix: "OPS"},
			&BatchedShrinkMilestoneBrandLengthRule{MaxLength: 255},
			&BatchedShrinkMilestoneCostRangeRule{Min: 0.9, Max: 1045.8},
		},
	}
}

// BatchedShrinkMilestoneStore keeps batched shrink milestones by code.
type BatchedShrinkMilestoneStore interface {
	Find(code string) (*BatchedShrinkMilestone, bool)
	Save(item *BatchedShrinkMilestone)
	Remove(code string) bool
	List() []*BatchedShrinkMilestone
}

// MemoryBatchedShrinkMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryBatchedShrinkMilestoneStore struct {
	Items map[string]*BatchedShrinkMilestone
	Order []string
}

var _ BatchedShrinkMilestoneStore = (*MemoryBatchedShrinkMilestoneStore)(nil)

func (m *MemoryBatchedShrinkMilestoneStore) Find(code string) (*BatchedShrinkMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedShrinkMilestoneStore) Save(item *BatchedShrinkMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedShrinkMilestoneStore) Remove(code string) bool {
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

func (m *MemoryBatchedShrinkMilestoneStore) List() []*BatchedShrinkMilestone {
	out := []*BatchedShrinkMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedShrinkMilestoneStore() BatchedShrinkMilestoneStore {
	return &MemoryBatchedShrinkMilestoneStore{Items: map[string]*BatchedShrinkMilestone{}, Order: []string{}}
}

// CachedBatchedShrinkMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedBatchedShrinkMilestoneStore struct {
	Inner  BatchedShrinkMilestoneStore
	Cache  *cache.TTLCache[*BatchedShrinkMilestone]
	Hits   int
	Misses int
}

var _ BatchedShrinkMilestoneStore = (*CachedBatchedShrinkMilestoneStore)(nil)

func (c *CachedBatchedShrinkMilestoneStore) Find(code string) (*BatchedShrinkMilestone, bool) {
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

func (c *CachedBatchedShrinkMilestoneStore) Save(item *BatchedShrinkMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedShrinkMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedShrinkMilestoneStore) List() []*BatchedShrinkMilestone {
	return c.Inner.List()
}

func NewCachedBatchedShrinkMilestoneStore(inner BatchedShrinkMilestoneStore, ttl int, clockValue clock.Clock) BatchedShrinkMilestoneStore {
	return &CachedBatchedShrinkMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedShrinkMilestone](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedShrinkMilestoneQuery selects batched shrink milestones. Empty fields match all.
type BatchedShrinkMilestoneQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (b *BatchedShrinkMilestoneQuery) Matches(item *BatchedShrinkMilestone) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.DiscountRate < b.MinDiscountRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedShrinkMilestoneQuery) Apply(items []*BatchedShrinkMilestone) []*BatchedShrinkMilestone {
	matched := collections.Filter(items, func(candidate *BatchedShrinkMilestone) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedShrinkMilestones(store BatchedShrinkMilestoneStore, query *BatchedShrinkMilestoneQuery) []*BatchedShrinkMilestone {
	return query.Apply(store.List())
}

// BatchedShrinkMilestoneAdjuster is one step of the batched shrink milestone calculation.
type BatchedShrinkMilestoneAdjuster interface {
	Describe() string
	Adjust(item *BatchedShrinkMilestone, value float64) float64
}

type TitleBatchedShrinkMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ BatchedShrinkMilestoneAdjuster = (*TitleBatchedShrinkMilestoneAdjuster)(nil)

func (tbsma *TitleBatchedShrinkMilestoneAdjuster) Describe() string {
	return "by title"
}

func (tbsma *TitleBatchedShrinkMilestoneAdjuster) Adjust(item *BatchedShrinkMilestone, value float64) float64 {
	factor, ok := tbsma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentBatchedShrinkMilestoneAdjuster struct {
	Percent float64
}

var _ BatchedShrinkMilestoneAdjuster = (*PercentBatchedShrinkMilestoneAdjuster)(nil)

func (p *PercentBatchedShrinkMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedShrinkMilestoneAdjuster) Adjust(item *BatchedShrinkMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumBatchedShrinkMilestoneAdjuster struct {
	Minimum float64
}

var _ BatchedShrinkMilestoneAdjuster = (*MinimumBatchedShrinkMilestoneAdjuster)(nil)

func (m *MinimumBatchedShrinkMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedShrinkMilestoneAdjuster) Adjust(item *BatchedShrinkMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BatchedShrinkMilestoneEngine runs the batched shrink milestone steps in order and keeps a trace of each.
type BatchedShrinkMilestoneEngine struct {
	Steps   []BatchedShrinkMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedShrinkMilestoneEngine) Evaluate(item *BatchedShrinkMilestone) float64 {
	current := item.NetTotal()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedShrinkMilestoneEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedShrinkMilestoneEngine) EvaluateAll(items []*BatchedShrinkMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBatchedShrinkMilestoneEngine() *BatchedShrinkMilestoneEngine {
	return &BatchedShrinkMilestoneEngine{
		Steps: []BatchedShrinkMilestoneAdjuster{
			&TitleBatchedShrinkMilestoneAdjuster{
				Factors: map[string]float64{"east": 1.03, "central": 1.19, "online": 1.24},
			},
			&PercentBatchedShrinkMilestoneAdjuster{Percent: -23.4},
			&MinimumBatchedShrinkMilestoneAdjuster{Minimum: 14.2},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 33629.3,
	}
}

// BatchedShrinkMilestoneReport totals of batched shrink milestones by title.
type BatchedShrinkMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedShrinkMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedShrinkMilestoneReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedShrinkMilestoneReport(title string, items []*BatchedShrinkMilestone, clockValue clock.Clock) *BatchedShrinkMilestoneReport {
	groups := collections.GroupBy(items, func(entry *BatchedShrinkMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedShrinkMilestone) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedShrinkMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedShrinkMilestoneWorkflow moves batched shrink milestones through their life cycle and keeps a journal
// of what it did.
type BatchedShrinkMilestoneWorkflow struct {
	Store     BatchedShrinkMilestoneStore
	Validator *BatchedShrinkMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedShrinkMilestoneEngine
}

func (b *BatchedShrinkMilestoneWorkflow) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedShrinkMilestoneWorkflow) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched shrink milestone %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedShrinkMilestoneStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (b *BatchedShrinkMilestoneWorkflow) Complete(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched shrink milestone %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedShrinkMilestoneStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (b *BatchedShrinkMilestoneWorkflow) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched shrink milestone %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedShrinkMilestoneWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBatchedShrinkMilestoneWorkflow(store BatchedShrinkMilestoneStore, clockValue clock.Clock) *BatchedShrinkMilestoneWorkflow {
	return &BatchedShrinkMilestoneWorkflow{
		Store:     store,
		Validator: DefaultBatchedShrinkMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedShrinkMilestoneEngine(),
	}
}

func BatchedShrinkMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeBatchedShrinkMilestone runs the default retry policy against a probe that succeeds late.
func ProbeBatchedShrinkMilestone() int {
	policy := retry.DefaultPolicy("batched-shrink-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// BatchedShrinkMilestoneBudgetFit counts how many amounts fit in a budget of 31162.0, in order.
func BatchedShrinkMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31162.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
