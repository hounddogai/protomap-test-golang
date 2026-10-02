package mapping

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

// AdaptiveShiftBatchStatus where a adaptive shift batch is in its life cycle.
type AdaptiveShiftBatchStatus string

const (
	AdaptiveShiftBatchStatusNew     AdaptiveShiftBatchStatus = "new"
	AdaptiveShiftBatchStatusQueued  AdaptiveShiftBatchStatus = "queued"
	AdaptiveShiftBatchStatusRunning AdaptiveShiftBatchStatus = "running"
	AdaptiveShiftBatchStatusDone    AdaptiveShiftBatchStatus = "done"
	AdaptiveShiftBatchStatusFailed  AdaptiveShiftBatchStatus = "failed"
)

// AdaptiveShiftBatch is a adaptive shift batch as the shift team keeps it.
type AdaptiveShiftBatch struct {
	Code      string
	Name      string
	Summary   string
	Currency  string
	Category  string
	Weight    float64
	Title     string
	BatchSize int
	Score     float64
	Ratio     float64
	Channel   string
	Status    AdaptiveShiftBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveShiftBatch) IsTerminal() bool {
	switch a.Status {
	case AdaptiveShiftBatchStatusFailed:
		return true
	}
	return false
}

func (a *AdaptiveShiftBatch) CanMoveTo(next AdaptiveShiftBatchStatus) bool {
	switch a.Status {
	case AdaptiveShiftBatchStatusNew:
		switch next {
		case AdaptiveShiftBatchStatusRunning, AdaptiveShiftBatchStatusFailed:
			return true
		}
		return false
	case AdaptiveShiftBatchStatusQueued:
		return next == AdaptiveShiftBatchStatusRunning || next == AdaptiveShiftBatchStatusDone
	case AdaptiveShiftBatchStatusRunning:
		switch next {
		case AdaptiveShiftBatchStatusFailed:
			return true
		}
		return false
	case AdaptiveShiftBatchStatusDone:
		return next == AdaptiveShiftBatchStatusFailed
	}
	return false
}

func (a *AdaptiveShiftBatch) MoveTo(next AdaptiveShiftBatchStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive shift batch %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveShiftBatch) Label() string {
	return fmt.Sprintf("%v %v", "adaptive shift batch", a.Code)
}

func (a *AdaptiveShiftBatch) AdjustedValue() float64 {
	return math.Round(a.Weight*a.Ratio*100) / 100
}

func (a *AdaptiveShiftBatch) Copy() *AdaptiveShiftBatch {
	return &AdaptiveShiftBatch{
		Code:      a.Code,
		Name:      a.Name,
		Summary:   a.Summary,
		Currency:  a.Currency,
		Category:  a.Category,
		Weight:    a.Weight,
		Title:     a.Title,
		BatchSize: a.BatchSize,
		Score:     a.Score,
		Ratio:     a.Ratio,
		Channel:   a.Channel,
		Status:    a.Status,
	}
}

func (a *AdaptiveShiftBatch) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAdaptiveShiftBatch starts a adaptive shift batch in status new.
func NewAdaptiveShiftBatch(code string, name string) *AdaptiveShiftBatch {
	return &AdaptiveShiftBatch{
		Code:      code,
		Name:      name,
		Summary:   "",
		Currency:  "",
		Category:  "",
		Weight:    0.0,
		Title:     "",
		BatchSize: 0,
		Score:     0.0,
		Ratio:     0.0,
		Channel:   "",
		Status:    AdaptiveShiftBatchStatusNew,
	}
}

// AdaptiveShiftBatchRule is a rule a adaptive shift batch must pass. Check returns its problems, or none.
type AdaptiveShiftBatchRule interface {
	Check(item *AdaptiveShiftBatch) []string
}

type AdaptiveShiftBatchWeightRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveShiftBatchRule = (*AdaptiveShiftBatchWeightRangeRule)(nil)

func (a *AdaptiveShiftBatchWeightRangeRule) Check(item *AdaptiveShiftBatch) []string {
	value := item.Weight
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveShiftBatchScoreRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveShiftBatchRule = (*AdaptiveShiftBatchScoreRangeRule)(nil)

func (a *AdaptiveShiftBatchScoreRangeRule) Check(item *AdaptiveShiftBatch) []string {
	value := item.Score
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveShiftBatchBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveShiftBatchRule = (*AdaptiveShiftBatchBatchSizeRangeRule)(nil)

func (a *AdaptiveShiftBatchBatchSizeRangeRule) Check(item *AdaptiveShiftBatch) []string {
	value := item.BatchSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AdaptiveShiftBatchValidator runs every rule of a adaptive shift batch.
type AdaptiveShiftBatchValidator struct {
	Rules []AdaptiveShiftBatchRule
}

func (a *AdaptiveShiftBatchValidator) Validate(item *AdaptiveShiftBatch) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveShiftBatchValidator) RequireValid(item *AdaptiveShiftBatch) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveShiftBatchValidator) ValidateAll(items []*AdaptiveShiftBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveShiftBatchValidator() *AdaptiveShiftBatchValidator {
	return &AdaptiveShiftBatchValidator{
		Rules: []AdaptiveShiftBatchRule{
			&AdaptiveShiftBatchWeightRangeRule{Min: 5.6, Max: 1386.1},
			&AdaptiveShiftBatchScoreRangeRule{Min: 1.4, Max: 260.2},
			&AdaptiveShiftBatchBatchSizeRangeRule{Min: 120, Max: 120},
		},
	}
}

// AdaptiveShiftBatchStore keeps adaptive shift batches by code.
type AdaptiveShiftBatchStore interface {
	Find(code string) (*AdaptiveShiftBatch, bool)
	Save(item *AdaptiveShiftBatch)
	Remove(code string) bool
	List() []*AdaptiveShiftBatch
}

// MemoryAdaptiveShiftBatchStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveShiftBatchStore struct {
	Items map[string]*AdaptiveShiftBatch
	Order []string
}

var _ AdaptiveShiftBatchStore = (*MemoryAdaptiveShiftBatchStore)(nil)

func (m *MemoryAdaptiveShiftBatchStore) Find(code string) (*AdaptiveShiftBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveShiftBatchStore) Save(item *AdaptiveShiftBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveShiftBatchStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveShiftBatchStore) List() []*AdaptiveShiftBatch {
	out := []*AdaptiveShiftBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveShiftBatchStore() AdaptiveShiftBatchStore {
	return &MemoryAdaptiveShiftBatchStore{Items: map[string]*AdaptiveShiftBatch{}, Order: []string{}}
}

// CachedAdaptiveShiftBatchStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveShiftBatchStore struct {
	Inner  AdaptiveShiftBatchStore
	Cache  *cache.TTLCache[*AdaptiveShiftBatch]
	Hits   int
	Misses int
}

var _ AdaptiveShiftBatchStore = (*CachedAdaptiveShiftBatchStore)(nil)

func (c *CachedAdaptiveShiftBatchStore) Find(code string) (*AdaptiveShiftBatch, bool) {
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

func (c *CachedAdaptiveShiftBatchStore) Save(item *AdaptiveShiftBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveShiftBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveShiftBatchStore) List() []*AdaptiveShiftBatch {
	return c.Inner.List()
}

func NewCachedAdaptiveShiftBatchStore(inner AdaptiveShiftBatchStore, ttl int, clockValue clock.Clock) AdaptiveShiftBatchStore {
	return &CachedAdaptiveShiftBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveShiftBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveShiftBatchQuery selects adaptive shift batches. Empty fields match all.
type AdaptiveShiftBatchQuery struct {
	Category  string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (a *AdaptiveShiftBatchQuery) Matches(item *AdaptiveShiftBatch) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Weight < a.MinWeight {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveShiftBatchQuery) Apply(items []*AdaptiveShiftBatch) []*AdaptiveShiftBatch {
	matched := collections.Filter(items, func(candidate *AdaptiveShiftBatch) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveShiftBatches(store AdaptiveShiftBatchStore, query *AdaptiveShiftBatchQuery) []*AdaptiveShiftBatch {
	return query.Apply(store.List())
}

// AdaptiveShiftBatchFactor is one step of the adaptive shift batch calculation.
type AdaptiveShiftBatchFactor interface {
	Describe() string
	Adjust(item *AdaptiveShiftBatch, value float64) float64
}

type AdaptiveShiftBatchBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveShiftBatchFactor = (*AdaptiveShiftBatchBatchSizeOffsetAdjuster)(nil)

func (a *AdaptiveShiftBatchBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", a.Weight)
}

func (a *AdaptiveShiftBatchBatchSizeOffsetAdjuster) Adjust(item *AdaptiveShiftBatch, value float64) float64 {
	return value + float64(item.BatchSize)*a.Weight
}

type FlaggedAdaptiveShiftBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveShiftBatchFactor = (*FlaggedAdaptiveShiftBatchAdjuster)(nil)

func (f *FlaggedAdaptiveShiftBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveShiftBatchAdjuster) Adjust(item *AdaptiveShiftBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumAdaptiveShiftBatchAdjuster struct {
	Minimum float64
}

var _ AdaptiveShiftBatchFactor = (*MinimumAdaptiveShiftBatchAdjuster)(nil)

func (m *MinimumAdaptiveShiftBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveShiftBatchAdjuster) Adjust(item *AdaptiveShiftBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingAdaptiveShiftBatchAdjuster struct {
	Step float64
}

var _ AdaptiveShiftBatchFactor = (*RoundingAdaptiveShiftBatchAdjuster)(nil)

func (r *RoundingAdaptiveShiftBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveShiftBatchAdjuster) Adjust(item *AdaptiveShiftBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentAdaptiveShiftBatchAdjuster struct {
	Percent float64
}

var _ AdaptiveShiftBatchFactor = (*PercentAdaptiveShiftBatchAdjuster)(nil)

func (p *PercentAdaptiveShiftBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveShiftBatchAdjuster) Adjust(item *AdaptiveShiftBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptiveShiftBatchEngine runs the adaptive shift batch steps in order and keeps a trace of each.
type AdaptiveShiftBatchEngine struct {
	Steps   []AdaptiveShiftBatchFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveShiftBatchEngine) Price(item *AdaptiveShiftBatch) float64 {
	current := item.AdjustedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveShiftBatchEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveShiftBatchEngine) EvaluateAll(items []*AdaptiveShiftBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAdaptiveShiftBatchEngine(flagsValue *flags.Registry) *AdaptiveShiftBatchEngine {
	return &AdaptiveShiftBatchEngine{
		Steps: []AdaptiveShiftBatchFactor{
			&AdaptiveShiftBatchBatchSizeOffsetAdjuster{Weight: 1.91},
			&FlaggedAdaptiveShiftBatchAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-shift-batch-default",
				Percent: -7.1,
			},
			&MinimumAdaptiveShiftBatchAdjuster{Minimum: 31.6},
			&RoundingAdaptiveShiftBatchAdjuster{Step: 5.0},
			&PercentAdaptiveShiftBatchAdjuster{Percent: 20.2},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 37348.2,
	}
}

// AdaptiveShiftBatchView how screens and exports show a adaptive shift batch.
type AdaptiveShiftBatchView struct {
	Code          string
	NameText      string
	Summary       string
	Currency      string
	Category      string
	Weight        string
	TitleText     string
	BatchSizeText string
	ScoreText     string
	Ratio         string
	Channel       string
	StatusLabel   string
}

func ToAdaptiveShiftBatchView(item *AdaptiveShiftBatch) *AdaptiveShiftBatchView {
	return &AdaptiveShiftBatchView{
		Code:          item.Code,
		NameText:      text.Truncate(item.Name, 120),
		Summary:       text.Truncate(item.Summary, 64),
		Currency:      item.Currency,
		Category:      item.Category,
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		TitleText:     item.Title,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Channel:       item.Channel,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveShiftBatchViews(items []*AdaptiveShiftBatch) []*AdaptiveShiftBatchView {
	views := []*AdaptiveShiftBatchView{}
	for _, item := range items {
		views = append(views, ToAdaptiveShiftBatchView(item))
	}
	return views
}

func SumAdaptiveShiftBatchView(view *AdaptiveShiftBatchView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedWeight + float64(parsedBatchSize) + parsedScore, nil
}

// AdaptiveShiftBatchReport totals of adaptive shift batches by category.
type AdaptiveShiftBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveShiftBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveShiftBatchReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"category", "count", "total", "share"})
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

func BuildAdaptiveShiftBatchReport(title string, items []*AdaptiveShiftBatch, clockValue clock.Clock) *AdaptiveShiftBatchReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveShiftBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveShiftBatch) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveShiftBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveShiftBatchManager moves adaptive shift batches through their life cycle and keeps a journal of what
// it did.
type AdaptiveShiftBatchManager struct {
	Store     AdaptiveShiftBatchStore
	Validator *AdaptiveShiftBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveShiftBatchEngine
}

func (a *AdaptiveShiftBatchManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveShiftBatchManager) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive shift batch %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveShiftBatchStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AdaptiveShiftBatchManager) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive shift batch %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveShiftBatchStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AdaptiveShiftBatchManager) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive shift batch %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveShiftBatchManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveShiftBatchManager(store AdaptiveShiftBatchStore, clockValue clock.Clock, flagsValue *flags.Registry) *AdaptiveShiftBatchManager {
	return &AdaptiveShiftBatchManager{
		Store:     store,
		Validator: DefaultAdaptiveShiftBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveShiftBatchEngine(flagsValue),
	}
}

// AdaptiveShiftBatchBudgetFit counts how many amounts fit in a budget of 2452.0, in order.
func AdaptiveShiftBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2452.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeAdaptiveShiftBatch runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveShiftBatch() int {
	policy := retry.DefaultPolicy("adaptive-shift-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
