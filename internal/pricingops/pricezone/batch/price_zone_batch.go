// Package batch holds the price zone batch records of pricingops's price zone work, and the rules, stores,
// and calculations around them.
package batch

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

// PriceZoneBatchStatus where a price zone batch is in its life cycle.
type PriceZoneBatchStatus string

const (
	PriceZoneBatchStatusNew     PriceZoneBatchStatus = "new"
	PriceZoneBatchStatusQueued  PriceZoneBatchStatus = "queued"
	PriceZoneBatchStatusRunning PriceZoneBatchStatus = "running"
	PriceZoneBatchStatusDone    PriceZoneBatchStatus = "done"
	PriceZoneBatchStatusFailed  PriceZoneBatchStatus = "failed"
)

// PriceZoneBatch is one price zone batch, with what the planners need to act on it.
type PriceZoneBatch struct {
	Code            string
	Name            string
	Category        string
	DurationMinutes int
	BatchSize       int
	Channel         string
	Cost            float64
	Source          string
	Status          PriceZoneBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneBatch) IsTerminal() bool {
	switch p.Status {
	case PriceZoneBatchStatusFailed:
		return true
	}
	return false
}

func (p *PriceZoneBatch) CanMoveTo(next PriceZoneBatchStatus) bool {
	switch p.Status {
	case PriceZoneBatchStatusNew:
		switch next {
		case PriceZoneBatchStatusDone:
			return true
		}
		return false
	case PriceZoneBatchStatusQueued:
		return next == PriceZoneBatchStatusRunning || next == PriceZoneBatchStatusFailed
	case PriceZoneBatchStatusRunning:
		return next == PriceZoneBatchStatusDone || next == PriceZoneBatchStatusFailed
	case PriceZoneBatchStatusDone:
		switch next {
		case PriceZoneBatchStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneBatch) MoveTo(next PriceZoneBatchStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone batch %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneBatch) Label() string {
	return fmt.Sprintf("%v %v", "price zone batch", p.Code)
}

func (p *PriceZoneBatch) AdjustedValue() float64 {
	return math.Round((float64(p.DurationMinutes)+p.Cost)*100) / 100
}

func (p *PriceZoneBatch) Copy() *PriceZoneBatch {
	return &PriceZoneBatch{
		Code:            p.Code,
		Name:            p.Name,
		Category:        p.Category,
		DurationMinutes: p.DurationMinutes,
		BatchSize:       p.BatchSize,
		Channel:         p.Channel,
		Cost:            p.Cost,
		Source:          p.Source,
		Status:          p.Status,
	}
}

func (p *PriceZoneBatch) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPriceZoneBatch starts a price zone batch in status new.
func NewPriceZoneBatch(code string, name string) *PriceZoneBatch {
	return &PriceZoneBatch{
		Code:            code,
		Name:            name,
		Category:        "",
		DurationMinutes: 0,
		BatchSize:       0,
		Channel:         "",
		Cost:            0.0,
		Source:          "",
		Status:          PriceZoneBatchStatusNew,
	}
}

// PriceZoneBatchRule is a rule a price zone batch must pass. Check returns its problems, or none.
type PriceZoneBatchRule interface {
	Check(item *PriceZoneBatch) []string
}

type PriceZoneBatchCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneBatchRule = (*PriceZoneBatchCodeLengthRule)(nil)

func (p *PriceZoneBatchCodeLengthRule) Check(item *PriceZoneBatch) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneBatchCategoryLengthRule struct {
	MaxLength int
}

var _ PriceZoneBatchRule = (*PriceZoneBatchCategoryLengthRule)(nil)

func (p *PriceZoneBatchCategoryLengthRule) Check(item *PriceZoneBatch) []string {
	size := len(item.Category)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneBatchRequiredCodeRule struct {
	Message string
}

var _ PriceZoneBatchRule = (*PriceZoneBatchRequiredCodeRule)(nil)

func (p *PriceZoneBatchRequiredCodeRule) Check(item *PriceZoneBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneBatchBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneBatchRule = (*PriceZoneBatchBatchSizeRangeRule)(nil)

func (p *PriceZoneBatchBatchSizeRangeRule) Check(item *PriceZoneBatch) []string {
	value := item.BatchSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneBatchNameLengthRule struct {
	MaxLength int
}

var _ PriceZoneBatchRule = (*PriceZoneBatchNameLengthRule)(nil)

func (p *PriceZoneBatchNameLengthRule) Check(item *PriceZoneBatch) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneBatchValidator runs every rule of a price zone batch.
type PriceZoneBatchValidator struct {
	Rules []PriceZoneBatchRule
}

func (p *PriceZoneBatchValidator) Validate(item *PriceZoneBatch) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceZoneBatchValidator) RequireValid(item *PriceZoneBatch) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneBatchValidator) ValidateAll(items []*PriceZoneBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneBatchValidator() *PriceZoneBatchValidator {
	return &PriceZoneBatchValidator{
		Rules: []PriceZoneBatchRule{
			&PriceZoneBatchCodeLengthRule{MaxLength: 64},
			&PriceZoneBatchCategoryLengthRule{MaxLength: 255},
			&PriceZoneBatchRequiredCodeRule{Message: "price zone batch needs this field"},
			&PriceZoneBatchBatchSizeRangeRule{Min: 16, Max: 64},
			&PriceZoneBatchNameLengthRule{MaxLength: 3600},
		},
	}
}

// PriceZoneBatchStore keeps price zone batches by code.
type PriceZoneBatchStore interface {
	Find(code string) (*PriceZoneBatch, bool)
	Save(item *PriceZoneBatch)
	Remove(code string) bool
	List() []*PriceZoneBatch
}

// MemoryPriceZoneBatchStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneBatchStore struct {
	Items map[string]*PriceZoneBatch
	Order []string
}

var _ PriceZoneBatchStore = (*MemoryPriceZoneBatchStore)(nil)

func (m *MemoryPriceZoneBatchStore) Find(code string) (*PriceZoneBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneBatchStore) Save(item *PriceZoneBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneBatchStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneBatchStore) List() []*PriceZoneBatch {
	out := []*PriceZoneBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneBatchStore() PriceZoneBatchStore {
	return &MemoryPriceZoneBatchStore{Items: map[string]*PriceZoneBatch{}, Order: []string{}}
}

// CachedPriceZoneBatchStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneBatchStore struct {
	Inner  PriceZoneBatchStore
	Cache  *cache.TTLCache[*PriceZoneBatch]
	Hits   int
	Misses int
}

var _ PriceZoneBatchStore = (*CachedPriceZoneBatchStore)(nil)

func (c *CachedPriceZoneBatchStore) Find(code string) (*PriceZoneBatch, bool) {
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

func (c *CachedPriceZoneBatchStore) Save(item *PriceZoneBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneBatchStore) List() []*PriceZoneBatch {
	return c.Inner.List()
}

func NewCachedPriceZoneBatchStore(inner PriceZoneBatchStore, ttl int, clockValue clock.Clock) PriceZoneBatchStore {
	return &CachedPriceZoneBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneBatchQuery selects price zone batches. Empty fields match all.
type PriceZoneBatchQuery struct {
	Category     string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (p *PriceZoneBatchQuery) Matches(item *PriceZoneBatch) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.BatchSize < p.MinBatchSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneBatchQuery) Apply(items []*PriceZoneBatch) []*PriceZoneBatch {
	matched := collections.Filter(items, func(candidate *PriceZoneBatch) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneBatches(store PriceZoneBatchStore, query *PriceZoneBatchQuery) []*PriceZoneBatch {
	return query.Apply(store.List())
}

// PriceZoneBatchStep is one step of the price zone batch calculation.
type PriceZoneBatchStep interface {
	Describe() string
	Adjust(item *PriceZoneBatch, value float64) float64
}

type TieredPriceZoneBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneBatchStep = (*TieredPriceZoneBatchAdjuster)(nil)

func (tpzba *TieredPriceZoneBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzba.Bounds))
}

func (tpzba *TieredPriceZoneBatchAdjuster) Adjust(item *PriceZoneBatch, value float64) float64 {
	for index := range len(tpzba.Bounds) {
		if value <= tpzba.Bounds[index] && index < len(tpzba.Rates) {
			return value * tpzba.Rates[index]
		}
	}
	return value
}

type CapPriceZoneBatchAdjuster struct {
	Cap float64
}

var _ PriceZoneBatchStep = (*CapPriceZoneBatchAdjuster)(nil)

func (c *CapPriceZoneBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneBatchAdjuster) Adjust(item *PriceZoneBatch, value float64) float64 {
	return min(value, c.Cap)
}

type CategoryPriceZoneBatchAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneBatchStep = (*CategoryPriceZoneBatchAdjuster)(nil)

func (c *CategoryPriceZoneBatchAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryPriceZoneBatchAdjuster) Adjust(item *PriceZoneBatch, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentPriceZoneBatchAdjuster struct {
	Percent float64
}

var _ PriceZoneBatchStep = (*PercentPriceZoneBatchAdjuster)(nil)

func (p *PercentPriceZoneBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneBatchAdjuster) Adjust(item *PriceZoneBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPriceZoneBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneBatchStep = (*FlaggedPriceZoneBatchAdjuster)(nil)

func (f *FlaggedPriceZoneBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneBatchAdjuster) Adjust(item *PriceZoneBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PriceZoneBatchCostOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneBatchStep = (*PriceZoneBatchCostOffsetAdjuster)(nil)

func (p *PriceZoneBatchCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PriceZoneBatchCostOffsetAdjuster) Adjust(item *PriceZoneBatch, value float64) float64 {
	return value + item.Cost*p.Weight
}

// PriceZoneBatchEngine runs the price zone batch steps in order and keeps a trace of each.
type PriceZoneBatchEngine struct {
	Steps   []PriceZoneBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneBatchEngine) Run(item *PriceZoneBatch) float64 {
	current := item.AdjustedValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceZoneBatchEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneBatchEngine) EvaluateAll(items []*PriceZoneBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceZoneBatchEngine(flagsValue *flags.Registry) *PriceZoneBatchEngine {
	return &PriceZoneBatchEngine{
		Steps: []PriceZoneBatchStep{
			&TieredPriceZoneBatchAdjuster{
				Bounds: []float64{1193.0, 3287.0, 3487.0, 4360.0},
				Rates:  []float64{0.92, 0.9, 1.02, 1.07},
			},
			&CapPriceZoneBatchAdjuster{Cap: 15905.0},
			&CategoryPriceZoneBatchAdjuster{Factors: map[string]float64{"west": 1.21}},
			&PercentPriceZoneBatchAdjuster{Percent: 9.3},
			&FlaggedPriceZoneBatchAdjuster{Flags: flagsValue, Flag: "price-zone-batch-fallback", Percent: 9.6},
			&PriceZoneBatchCostOffsetAdjuster{Weight: 0.63},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 84592.4,
	}
}

// PriceZoneBatchReport totals of price zone batches by category.
type PriceZoneBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneBatchReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPriceZoneBatchReport(title string, items []*PriceZoneBatch, clockValue clock.Clock) *PriceZoneBatchReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneBatch) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PriceZoneBatchService moves price zone batches through their life cycle and keeps a journal of what it did.
type PriceZoneBatchService struct {
	Store     PriceZoneBatchStore
	Validator *PriceZoneBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneBatchEngine
}

func (p *PriceZoneBatchService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneBatchService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone batch %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneBatchStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PriceZoneBatchService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone batch %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneBatchStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PriceZoneBatchService) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone batch %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneBatchService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPriceZoneBatchService(store PriceZoneBatchStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceZoneBatchService {
	return &PriceZoneBatchService{
		Store:     store,
		Validator: DefaultPriceZoneBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneBatchEngine(flagsValue),
	}
}

// ProbePriceZoneBatch runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneBatch() int {
	policy := retry.DefaultPolicy("price-zone-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceZoneBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePriceZoneBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PriceZoneBatchBudgetFit counts how many amounts fit in a budget of 22401.0, in order.
func PriceZoneBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22401.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
