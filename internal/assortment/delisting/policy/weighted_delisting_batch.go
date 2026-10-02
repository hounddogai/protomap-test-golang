package policy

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

// WeightedDelistingBatchStatus where a weighted delisting batch is in its life cycle.
type WeightedDelistingBatchStatus string

const (
	WeightedDelistingBatchStatusOpen     WeightedDelistingBatchStatus = "open"
	WeightedDelistingBatchStatusInReview WeightedDelistingBatchStatus = "in_review"
	WeightedDelistingBatchStatusResolved WeightedDelistingBatchStatus = "resolved"
	WeightedDelistingBatchStatusReopened WeightedDelistingBatchStatus = "reopened"
	WeightedDelistingBatchStatusArchived WeightedDelistingBatchStatus = "archived"
)

// WeightedDelistingBatch is a weighted delisting batch. Its code is unique within a tenant.
type WeightedDelistingBatch struct {
	Code      string
	Title     string
	Margin    float64
	Reviewer  string
	Pinned    bool
	Amount    float64
	ShelfCode string
	Ratio     float64
	Aisle     string
	Name      string
	Status    WeightedDelistingBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedDelistingBatch) IsTerminal() bool {
	switch w.Status {
	case WeightedDelistingBatchStatusArchived:
		return true
	}
	return false
}

func (w *WeightedDelistingBatch) CanMoveTo(next WeightedDelistingBatchStatus) bool {
	switch w.Status {
	case WeightedDelistingBatchStatusOpen:
		switch next {
		case WeightedDelistingBatchStatusResolved, WeightedDelistingBatchStatusArchived:
			return true
		}
		return false
	case WeightedDelistingBatchStatusInReview:
		return next == WeightedDelistingBatchStatusReopened
	case WeightedDelistingBatchStatusResolved:
		switch next {
		case WeightedDelistingBatchStatusArchived:
			return true
		}
		return false
	case WeightedDelistingBatchStatusReopened:
		switch next {
		case WeightedDelistingBatchStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedDelistingBatch) MoveTo(next WeightedDelistingBatchStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted delisting batch %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedDelistingBatch) Label() string {
	return fmt.Sprintf("%v %v", "weighted delisting batch", w.Code)
}

func (w *WeightedDelistingBatch) EffectiveExposure() float64 {
	return math.Round((w.Margin+w.Ratio)*100) / 100
}

func (w *WeightedDelistingBatch) Copy() *WeightedDelistingBatch {
	return &WeightedDelistingBatch{
		Code:      w.Code,
		Title:     w.Title,
		Margin:    w.Margin,
		Reviewer:  w.Reviewer,
		Pinned:    w.Pinned,
		Amount:    w.Amount,
		ShelfCode: w.ShelfCode,
		Ratio:     w.Ratio,
		Aisle:     w.Aisle,
		Name:      w.Name,
		Status:    w.Status,
	}
}

func (w *WeightedDelistingBatch) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedDelistingBatch starts a weighted delisting batch in status open.
func NewWeightedDelistingBatch(code string, title string) *WeightedDelistingBatch {
	return &WeightedDelistingBatch{
		Code:      code,
		Title:     title,
		Margin:    0.0,
		Reviewer:  "",
		Pinned:    false,
		Amount:    0.0,
		ShelfCode: "",
		Ratio:     0.0,
		Aisle:     "",
		Name:      "",
		Status:    WeightedDelistingBatchStatusOpen,
	}
}

// WeightedDelistingBatchRule is a rule a weighted delisting batch must pass. Check returns its problems, or
// none.
type WeightedDelistingBatchRule interface {
	Check(item *WeightedDelistingBatch) []string
}

type WeightedDelistingBatchShelfCodeLengthRule struct {
	MaxLength int
}

var _ WeightedDelistingBatchRule = (*WeightedDelistingBatchShelfCodeLengthRule)(nil)

func (w *WeightedDelistingBatchShelfCodeLengthRule) Check(item *WeightedDelistingBatch) []string {
	size := len(item.ShelfCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedDelistingBatchRatioRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedDelistingBatchRule = (*WeightedDelistingBatchRatioRangeRule)(nil)

func (w *WeightedDelistingBatchRatioRangeRule) Check(item *WeightedDelistingBatch) []string {
	value := item.Ratio
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedDelistingBatchRequiredReviewerRule struct {
	Message string
}

var _ WeightedDelistingBatchRule = (*WeightedDelistingBatchRequiredReviewerRule)(nil)

func (w *WeightedDelistingBatchRequiredReviewerRule) Check(item *WeightedDelistingBatch) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedDelistingBatchValidator runs every rule of a weighted delisting batch.
type WeightedDelistingBatchValidator struct {
	Rules []WeightedDelistingBatchRule
}

func (w *WeightedDelistingBatchValidator) Validate(item *WeightedDelistingBatch) []string {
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

func (w *WeightedDelistingBatchValidator) RequireValid(item *WeightedDelistingBatch) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedDelistingBatchValidator) ValidateAll(items []*WeightedDelistingBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedDelistingBatchValidator() *WeightedDelistingBatchValidator {
	return &WeightedDelistingBatchValidator{
		Rules: []WeightedDelistingBatchRule{
			&WeightedDelistingBatchShelfCodeLengthRule{MaxLength: 120},
			&WeightedDelistingBatchRatioRangeRule{Min: 6.8, Max: 3241.2},
			&WeightedDelistingBatchRequiredReviewerRule{Message: "weighted delisting batch needs this field"},
		},
	}
}

// WeightedDelistingBatchStore keeps weighted delisting batches by code.
type WeightedDelistingBatchStore interface {
	Find(code string) (*WeightedDelistingBatch, bool)
	Save(item *WeightedDelistingBatch)
	Remove(code string) bool
	List() []*WeightedDelistingBatch
}

// MemoryWeightedDelistingBatchStore keeps records in memory, in the order they were first saved.
type MemoryWeightedDelistingBatchStore struct {
	Items map[string]*WeightedDelistingBatch
	Order []string
}

var _ WeightedDelistingBatchStore = (*MemoryWeightedDelistingBatchStore)(nil)

func (m *MemoryWeightedDelistingBatchStore) Find(code string) (*WeightedDelistingBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedDelistingBatchStore) Save(item *WeightedDelistingBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedDelistingBatchStore) Remove(code string) bool {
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

func (m *MemoryWeightedDelistingBatchStore) List() []*WeightedDelistingBatch {
	out := []*WeightedDelistingBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedDelistingBatchStore() WeightedDelistingBatchStore {
	return &MemoryWeightedDelistingBatchStore{Items: map[string]*WeightedDelistingBatch{}, Order: []string{}}
}

// CachedWeightedDelistingBatchStore serves reads from a short-lived cache in front of another store.
type CachedWeightedDelistingBatchStore struct {
	Inner  WeightedDelistingBatchStore
	Cache  *cache.TTLCache[*WeightedDelistingBatch]
	Hits   int
	Misses int
}

var _ WeightedDelistingBatchStore = (*CachedWeightedDelistingBatchStore)(nil)

func (c *CachedWeightedDelistingBatchStore) Find(code string) (*WeightedDelistingBatch, bool) {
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

func (c *CachedWeightedDelistingBatchStore) Save(item *WeightedDelistingBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedDelistingBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedDelistingBatchStore) List() []*WeightedDelistingBatch {
	return c.Inner.List()
}

func NewCachedWeightedDelistingBatchStore(inner WeightedDelistingBatchStore, ttl int, clockValue clock.Clock) WeightedDelistingBatchStore {
	return &CachedWeightedDelistingBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedDelistingBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedDelistingBatchQuery selects weighted delisting batches. Empty fields match all.
type WeightedDelistingBatchQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (w *WeightedDelistingBatchQuery) Matches(item *WeightedDelistingBatch) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.Margin < w.MinMargin {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedDelistingBatchQuery) Apply(items []*WeightedDelistingBatch) []*WeightedDelistingBatch {
	matched := collections.Filter(items, func(candidate *WeightedDelistingBatch) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedDelistingBatches(store WeightedDelistingBatchStore, query *WeightedDelistingBatchQuery) []*WeightedDelistingBatch {
	return query.Apply(store.List())
}

// WeightedDelistingBatchModifier is one step of the weighted delisting batch calculation.
type WeightedDelistingBatchModifier interface {
	Describe() string
	Adjust(item *WeightedDelistingBatch, value float64) float64
}

type WeightedDelistingBatchMarginOffsetAdjuster struct {
	Weight float64
}

var _ WeightedDelistingBatchModifier = (*WeightedDelistingBatchMarginOffsetAdjuster)(nil)

func (w *WeightedDelistingBatchMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", w.Weight)
}

func (w *WeightedDelistingBatchMarginOffsetAdjuster) Adjust(item *WeightedDelistingBatch, value float64) float64 {
	return value + item.Margin*w.Weight
}

type PercentWeightedDelistingBatchAdjuster struct {
	Percent float64
}

var _ WeightedDelistingBatchModifier = (*PercentWeightedDelistingBatchAdjuster)(nil)

func (p *PercentWeightedDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedDelistingBatchAdjuster) Adjust(item *WeightedDelistingBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleWeightedDelistingBatchAdjuster struct {
	Factors map[string]float64
}

var _ WeightedDelistingBatchModifier = (*TitleWeightedDelistingBatchAdjuster)(nil)

func (twdba *TitleWeightedDelistingBatchAdjuster) Describe() string {
	return "by title"
}

func (twdba *TitleWeightedDelistingBatchAdjuster) Adjust(item *WeightedDelistingBatch, value float64) float64 {
	factor, ok := twdba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingWeightedDelistingBatchAdjuster struct {
	Step float64
}

var _ WeightedDelistingBatchModifier = (*RoundingWeightedDelistingBatchAdjuster)(nil)

func (r *RoundingWeightedDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedDelistingBatchAdjuster) Adjust(item *WeightedDelistingBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumWeightedDelistingBatchAdjuster struct {
	Minimum float64
}

var _ WeightedDelistingBatchModifier = (*MinimumWeightedDelistingBatchAdjuster)(nil)

func (m *MinimumWeightedDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedDelistingBatchAdjuster) Adjust(item *WeightedDelistingBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredWeightedDelistingBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedDelistingBatchModifier = (*TieredWeightedDelistingBatchAdjuster)(nil)

func (twdba *TieredWeightedDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twdba.Bounds))
}

func (twdba *TieredWeightedDelistingBatchAdjuster) Adjust(item *WeightedDelistingBatch, value float64) float64 {
	for index := range len(twdba.Bounds) {
		if value <= twdba.Bounds[index] && index < len(twdba.Rates) {
			return value * twdba.Rates[index]
		}
	}
	return value
}

// WeightedDelistingBatchEngine runs the weighted delisting batch steps in order and keeps a trace of each.
type WeightedDelistingBatchEngine struct {
	Steps   []WeightedDelistingBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedDelistingBatchEngine) Compute(item *WeightedDelistingBatch) float64 {
	current := item.EffectiveExposure()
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

func (w *WeightedDelistingBatchEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedDelistingBatchEngine) EvaluateAll(items []*WeightedDelistingBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedDelistingBatchEngine() *WeightedDelistingBatchEngine {
	return &WeightedDelistingBatchEngine{
		Steps: []WeightedDelistingBatchModifier{
			&WeightedDelistingBatchMarginOffsetAdjuster{Weight: 1.35},
			&PercentWeightedDelistingBatchAdjuster{Percent: -21.7},
			&TitleWeightedDelistingBatchAdjuster{
				Factors: map[string]float64{"central": 1.13, "west": 0.83, "online": 1.2},
			},
			&RoundingWeightedDelistingBatchAdjuster{Step: 0.5},
			&MinimumWeightedDelistingBatchAdjuster{Minimum: 15.1},
			&TieredWeightedDelistingBatchAdjuster{
				Bounds: []float64{2455.0, 9363.0, 9925.0},
				Rates:  []float64{0.81, 0.91, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 77465.7,
	}
}

// WeightedDelistingBatchView how screens and exports show a weighted delisting batch.
type WeightedDelistingBatchView struct {
	Code        string
	TitleText   string
	Margin      string
	Reviewer    string
	PinnedText  string
	AmountText  string
	ShelfCode   string
	RatioText   string
	Aisle       string
	Name        string
	StatusLabel string
}

func ToWeightedDelistingBatchView(item *WeightedDelistingBatch) *WeightedDelistingBatchView {
	return &WeightedDelistingBatchView{
		Code:        text.Truncate(item.Code, 80),
		TitleText:   item.Title,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Reviewer:    text.Truncate(item.Reviewer, 120),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ShelfCode:   item.ShelfCode,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Aisle:       item.Aisle,
		Name:        item.Name,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedDelistingBatchViews(items []*WeightedDelistingBatch) []*WeightedDelistingBatchView {
	views := []*WeightedDelistingBatchView{}
	for _, item := range items {
		views = append(views, ToWeightedDelistingBatchView(item))
	}
	return views
}

func SumWeightedDelistingBatchView(view *WeightedDelistingBatchView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedMargin + parsedAmount + parsedRatio, nil
}

// WeightedDelistingBatchReport totals of weighted delisting batches by title.
type WeightedDelistingBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedDelistingBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedDelistingBatchReport) Render() string {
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

func BuildWeightedDelistingBatchReport(title string, items []*WeightedDelistingBatch, clockValue clock.Clock) *WeightedDelistingBatchReport {
	groups := collections.GroupBy(items, func(entry *WeightedDelistingBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedDelistingBatch) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedDelistingBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedDelistingBatchManager moves weighted delisting batches through their life cycle and keeps a journal
// of what it did.
type WeightedDelistingBatchManager struct {
	Store     WeightedDelistingBatchStore
	Validator *WeightedDelistingBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedDelistingBatchEngine
}

func (w *WeightedDelistingBatchManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedDelistingBatchManager) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted delisting batch %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedDelistingBatchStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (w *WeightedDelistingBatchManager) Complete(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted delisting batch %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedDelistingBatchStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (w *WeightedDelistingBatchManager) Quote(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted delisting batch %v not found", code)
	}
	result := w.Engine.Compute(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedDelistingBatchManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedDelistingBatchManager(store WeightedDelistingBatchStore, clockValue clock.Clock) *WeightedDelistingBatchManager {
	return &WeightedDelistingBatchManager{
		Store:     store,
		Validator: DefaultWeightedDelistingBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedDelistingBatchEngine(),
	}
}

func MergeWeightedDelistingBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWeightedDelistingBatch runs the default retry policy against a probe that succeeds late.
func ProbeWeightedDelistingBatch() int {
	policyValue := retry.DefaultPolicy("weighted-delisting-batch")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedDelistingBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func WeightedDelistingBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
