// Package preferenceallocation holds the batched preference allocation records of clienteling's preference
// work, and the rules, stores, and calculations around them.
package preferenceallocation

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

// BatchedPreferenceAllocationStatus where a batched preference allocation is in its life cycle.
type BatchedPreferenceAllocationStatus string

const (
	BatchedPreferenceAllocationStatusPlanned    BatchedPreferenceAllocationStatus = "planned"
	BatchedPreferenceAllocationStatusScheduled  BatchedPreferenceAllocationStatus = "scheduled"
	BatchedPreferenceAllocationStatusInProgress BatchedPreferenceAllocationStatus = "in_progress"
	BatchedPreferenceAllocationStatusCompleted  BatchedPreferenceAllocationStatus = "completed"
	BatchedPreferenceAllocationStatusCancelled  BatchedPreferenceAllocationStatus = "cancelled"
)

// BatchedPreferenceAllocation is a batched preference allocation. Its code is unique within a tenant.
type BatchedPreferenceAllocation struct {
	Code         string
	Name         string
	LeadTimeDays int
	Budget       float64
	Locale       string
	Status       BatchedPreferenceAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedPreferenceAllocation) IsTerminal() bool {
	switch b.Status {
	case BatchedPreferenceAllocationStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedPreferenceAllocation) CanMoveTo(next BatchedPreferenceAllocationStatus) bool {
	switch b.Status {
	case BatchedPreferenceAllocationStatusPlanned:
		switch next {
		case BatchedPreferenceAllocationStatusCancelled:
			return true
		}
		return false
	case BatchedPreferenceAllocationStatusScheduled:
		return next == BatchedPreferenceAllocationStatusInProgress
	case BatchedPreferenceAllocationStatusInProgress:
		switch next {
		case BatchedPreferenceAllocationStatusCompleted:
			return true
		}
		return false
	case BatchedPreferenceAllocationStatusCompleted:
		return next == BatchedPreferenceAllocationStatusCancelled
	}
	return false
}

func (b *BatchedPreferenceAllocation) MoveTo(next BatchedPreferenceAllocationStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched preference allocation %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedPreferenceAllocation) Label() string {
	return fmt.Sprintf("%v %v", "batched preference allocation", b.Code)
}

func (b *BatchedPreferenceAllocation) WeightedValue() float64 {
	return math.Round((b.Budget-float64(b.LeadTimeDays))*100) / 100
}

func (b *BatchedPreferenceAllocation) Copy() *BatchedPreferenceAllocation {
	return &BatchedPreferenceAllocation{
		Code:         b.Code,
		Name:         b.Name,
		LeadTimeDays: b.LeadTimeDays,
		Budget:       b.Budget,
		Locale:       b.Locale,
		Status:       b.Status,
	}
}

func (b *BatchedPreferenceAllocation) GroupKey() string {
	return text.Normalize(b.Locale)
}

// NewBatchedPreferenceAllocation starts a batched preference allocation in status planned.
func NewBatchedPreferenceAllocation(code string, name string) *BatchedPreferenceAllocation {
	return &BatchedPreferenceAllocation{
		Code:         code,
		Name:         name,
		LeadTimeDays: 0,
		Budget:       0.0,
		Locale:       "",
		Status:       BatchedPreferenceAllocationStatusPlanned,
	}
}

// BatchedPreferenceAllocationRule is a rule a batched preference allocation must pass. Check returns its
// problems, or none.
type BatchedPreferenceAllocationRule interface {
	Check(item *BatchedPreferenceAllocation) []string
}

type BatchedPreferenceAllocationLocaleLengthRule struct {
	MaxLength int
}

var _ BatchedPreferenceAllocationRule = (*BatchedPreferenceAllocationLocaleLengthRule)(nil)

func (b *BatchedPreferenceAllocationLocaleLengthRule) Check(item *BatchedPreferenceAllocation) []string {
	size := len(item.Locale)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedPreferenceAllocationCodeLengthRule struct {
	MaxLength int
}

var _ BatchedPreferenceAllocationRule = (*BatchedPreferenceAllocationCodeLengthRule)(nil)

func (b *BatchedPreferenceAllocationCodeLengthRule) Check(item *BatchedPreferenceAllocation) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedPreferenceAllocationCodePrefixRule struct {
	Prefix string
}

var _ BatchedPreferenceAllocationRule = (*BatchedPreferenceAllocationCodePrefixRule)(nil)

func (b *BatchedPreferenceAllocationCodePrefixRule) Check(item *BatchedPreferenceAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedPreferenceAllocationRequiredLocaleRule struct {
	Message string
}

var _ BatchedPreferenceAllocationRule = (*BatchedPreferenceAllocationRequiredLocaleRule)(nil)

func (b *BatchedPreferenceAllocationRequiredLocaleRule) Check(item *BatchedPreferenceAllocation) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedPreferenceAllocationNameLengthRule struct {
	MaxLength int
}

var _ BatchedPreferenceAllocationRule = (*BatchedPreferenceAllocationNameLengthRule)(nil)

func (b *BatchedPreferenceAllocationNameLengthRule) Check(item *BatchedPreferenceAllocation) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedPreferenceAllocationLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ BatchedPreferenceAllocationRule = (*BatchedPreferenceAllocationLeadTimeDaysRangeRule)(nil)

func (b *BatchedPreferenceAllocationLeadTimeDaysRangeRule) Check(item *BatchedPreferenceAllocation) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, b.Max))
	}
	return problems
}

// BatchedPreferenceAllocationValidator runs every rule of a batched preference allocation.
type BatchedPreferenceAllocationValidator struct {
	Rules []BatchedPreferenceAllocationRule
}

func (b *BatchedPreferenceAllocationValidator) Validate(item *BatchedPreferenceAllocation) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedPreferenceAllocationValidator) RequireValid(item *BatchedPreferenceAllocation) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedPreferenceAllocationValidator) ValidateAll(items []*BatchedPreferenceAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedPreferenceAllocationValidator() *BatchedPreferenceAllocationValidator {
	return &BatchedPreferenceAllocationValidator{
		Rules: []BatchedPreferenceAllocationRule{
			&BatchedPreferenceAllocationLocaleLengthRule{MaxLength: 120},
			&BatchedPreferenceAllocationCodeLengthRule{MaxLength: 64},
			&BatchedPreferenceAllocationCodePrefixRule{Prefix: "X"},
			&BatchedPreferenceAllocationRequiredLocaleRule{
				Message: "batched preference allocation needs an entry",
			},
			&BatchedPreferenceAllocationNameLengthRule{MaxLength: 1000},
			&BatchedPreferenceAllocationLeadTimeDaysRangeRule{Min: 120, Max: 3600},
		},
	}
}

// BatchedPreferenceAllocationStore keeps batched preference allocations by code.
type BatchedPreferenceAllocationStore interface {
	Find(code string) (*BatchedPreferenceAllocation, bool)
	Save(item *BatchedPreferenceAllocation)
	Remove(code string) bool
	List() []*BatchedPreferenceAllocation
}

// MemoryBatchedPreferenceAllocationStore keeps records in memory, in the order they were first saved.
type MemoryBatchedPreferenceAllocationStore struct {
	Items map[string]*BatchedPreferenceAllocation
	Order []string
}

var _ BatchedPreferenceAllocationStore = (*MemoryBatchedPreferenceAllocationStore)(nil)

func (m *MemoryBatchedPreferenceAllocationStore) Find(code string) (*BatchedPreferenceAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedPreferenceAllocationStore) Save(item *BatchedPreferenceAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedPreferenceAllocationStore) Remove(code string) bool {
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

func (m *MemoryBatchedPreferenceAllocationStore) List() []*BatchedPreferenceAllocation {
	out := []*BatchedPreferenceAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedPreferenceAllocationStore() BatchedPreferenceAllocationStore {
	return &MemoryBatchedPreferenceAllocationStore{
		Items: map[string]*BatchedPreferenceAllocation{},
		Order: []string{},
	}
}

// CachedBatchedPreferenceAllocationStore serves reads from a short-lived cache in front of another store.
type CachedBatchedPreferenceAllocationStore struct {
	Inner  BatchedPreferenceAllocationStore
	Cache  *cache.TTLCache[*BatchedPreferenceAllocation]
	Hits   int
	Misses int
}

var _ BatchedPreferenceAllocationStore = (*CachedBatchedPreferenceAllocationStore)(nil)

func (c *CachedBatchedPreferenceAllocationStore) Find(code string) (*BatchedPreferenceAllocation, bool) {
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

func (c *CachedBatchedPreferenceAllocationStore) Save(item *BatchedPreferenceAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedPreferenceAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedPreferenceAllocationStore) List() []*BatchedPreferenceAllocation {
	return c.Inner.List()
}

func NewCachedBatchedPreferenceAllocationStore(inner BatchedPreferenceAllocationStore, ttl int, clockValue clock.Clock) BatchedPreferenceAllocationStore {
	return &CachedBatchedPreferenceAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedPreferenceAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedPreferenceAllocationQuery selects batched preference allocations. Empty fields match all.
type BatchedPreferenceAllocationQuery struct {
	Locale          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (b *BatchedPreferenceAllocationQuery) Matches(item *BatchedPreferenceAllocation) bool {
	if b.Locale != "" && text.Normalize(item.Locale) != text.Normalize(b.Locale) {
		return false
	}
	if item.LeadTimeDays < b.MinLeadTimeDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedPreferenceAllocationQuery) Apply(items []*BatchedPreferenceAllocation) []*BatchedPreferenceAllocation {
	matched := collections.Filter(items, func(candidate *BatchedPreferenceAllocation) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedPreferenceAllocations(store BatchedPreferenceAllocationStore, query *BatchedPreferenceAllocationQuery) []*BatchedPreferenceAllocation {
	return query.Apply(store.List())
}

// BatchedPreferenceAllocationStep is one step of the batched preference allocation calculation.
type BatchedPreferenceAllocationStep interface {
	Describe() string
	Adjust(item *BatchedPreferenceAllocation, value float64) float64
}

type CapBatchedPreferenceAllocationAdjuster struct {
	Cap float64
}

var _ BatchedPreferenceAllocationStep = (*CapBatchedPreferenceAllocationAdjuster)(nil)

func (c *CapBatchedPreferenceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedPreferenceAllocationAdjuster) Adjust(item *BatchedPreferenceAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type TieredBatchedPreferenceAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedPreferenceAllocationStep = (*TieredBatchedPreferenceAllocationAdjuster)(nil)

func (tbpaa *TieredBatchedPreferenceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbpaa.Bounds))
}

func (tbpaa *TieredBatchedPreferenceAllocationAdjuster) Adjust(item *BatchedPreferenceAllocation, value float64) float64 {
	for index := range len(tbpaa.Bounds) {
		if value <= tbpaa.Bounds[index] && index < len(tbpaa.Rates) {
			return value * tbpaa.Rates[index]
		}
	}
	return value
}

type RoundingBatchedPreferenceAllocationAdjuster struct {
	Step float64
}

var _ BatchedPreferenceAllocationStep = (*RoundingBatchedPreferenceAllocationAdjuster)(nil)

func (r *RoundingBatchedPreferenceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedPreferenceAllocationAdjuster) Adjust(item *BatchedPreferenceAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BatchedPreferenceAllocationEngine runs the batched preference allocation steps in order and keeps a trace
// of each.
type BatchedPreferenceAllocationEngine struct {
	Steps   []BatchedPreferenceAllocationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedPreferenceAllocationEngine) Run(item *BatchedPreferenceAllocation) float64 {
	current := item.WeightedValue()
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

func (b *BatchedPreferenceAllocationEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedPreferenceAllocationEngine) EvaluateAll(items []*BatchedPreferenceAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedPreferenceAllocationEngine() *BatchedPreferenceAllocationEngine {
	return &BatchedPreferenceAllocationEngine{
		Steps: []BatchedPreferenceAllocationStep{
			&CapBatchedPreferenceAllocationAdjuster{Cap: 13948.0},
			&TieredBatchedPreferenceAllocationAdjuster{
				Bounds: []float64{386.0, 9156.0, 9635.0},
				Rates:  []float64{1.0, 1.19, 1.07},
			},
			&RoundingBatchedPreferenceAllocationAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 65695.6,
	}
}

// BatchedPreferenceAllocationView how screens and exports show a batched preference allocation.
type BatchedPreferenceAllocationView struct {
	Code         string
	Name         string
	LeadTimeDays string
	Budget       string
	Locale       string
	StatusLabel  string
}

func ToBatchedPreferenceAllocationView(item *BatchedPreferenceAllocation) *BatchedPreferenceAllocationView {
	return &BatchedPreferenceAllocationView{
		Code:         text.Truncate(item.Code, 80),
		Name:         item.Name,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Locale:       item.Locale,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedPreferenceAllocationViews(items []*BatchedPreferenceAllocation) []*BatchedPreferenceAllocationView {
	views := []*BatchedPreferenceAllocationView{}
	for _, item := range items {
		views = append(views, ToBatchedPreferenceAllocationView(item))
	}
	return views
}

func SumBatchedPreferenceAllocationView(view *BatchedPreferenceAllocationView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedBudget, nil
}

// BatchedPreferenceAllocationReport totals of batched preference allocations by locale.
type BatchedPreferenceAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedPreferenceAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedPreferenceAllocationReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"locale", "count", "total", "share"})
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

func BuildBatchedPreferenceAllocationReport(title string, items []*BatchedPreferenceAllocation, clockValue clock.Clock) *BatchedPreferenceAllocationReport {
	groups := collections.GroupBy(items, func(entry *BatchedPreferenceAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedPreferenceAllocation) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedPreferenceAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeBatchedPreferenceAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func BatchedPreferenceAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func BatchedPreferenceAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
