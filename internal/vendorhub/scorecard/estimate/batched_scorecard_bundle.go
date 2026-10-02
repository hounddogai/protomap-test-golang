package estimate

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedScorecardBundleStatus where a batched scorecard bundle is in its life cycle.
type BatchedScorecardBundleStatus string

const (
	BatchedScorecardBundleStatusDraft     BatchedScorecardBundleStatus = "draft"
	BatchedScorecardBundleStatusPending   BatchedScorecardBundleStatus = "pending"
	BatchedScorecardBundleStatusActive    BatchedScorecardBundleStatus = "active"
	BatchedScorecardBundleStatusSuspended BatchedScorecardBundleStatus = "suspended"
	BatchedScorecardBundleStatusClosed    BatchedScorecardBundleStatus = "closed"
)

// BatchedScorecardBundle is one batched scorecard bundle, with what the planners need to act on it.
type BatchedScorecardBundle struct {
	Code      string
	Title     string
	EndsAt    int
	Region    string
	Margin    float64
	UpdatedAt int
	Status    BatchedScorecardBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedScorecardBundle) IsTerminal() bool {
	switch b.Status {
	case BatchedScorecardBundleStatusClosed:
		return true
	}
	return false
}

func (b *BatchedScorecardBundle) CanMoveTo(next BatchedScorecardBundleStatus) bool {
	switch b.Status {
	case BatchedScorecardBundleStatusDraft:
		switch next {
		case BatchedScorecardBundleStatusActive:
			return true
		}
		return false
	case BatchedScorecardBundleStatusPending:
		switch next {
		case BatchedScorecardBundleStatusActive, BatchedScorecardBundleStatusSuspended:
			return true
		}
		return false
	case BatchedScorecardBundleStatusActive:
		switch next {
		case BatchedScorecardBundleStatusSuspended:
			return true
		}
		return false
	case BatchedScorecardBundleStatusSuspended:
		return next == BatchedScorecardBundleStatusClosed
	}
	return false
}

func (b *BatchedScorecardBundle) MoveTo(next BatchedScorecardBundleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched scorecard bundle %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedScorecardBundle) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BatchedScorecardBundle) AdjustedTotal() float64 {
	return math.Round((b.Margin+float64(b.UpdatedAt))*100) / 100
}

func (b *BatchedScorecardBundle) Copy() *BatchedScorecardBundle {
	return &BatchedScorecardBundle{
		Code:      b.Code,
		Title:     b.Title,
		EndsAt:    b.EndsAt,
		Region:    b.Region,
		Margin:    b.Margin,
		UpdatedAt: b.UpdatedAt,
		Status:    b.Status,
	}
}

func (b *BatchedScorecardBundle) GroupKey() string {
	return text.Normalize(b.Region)
}

// NewBatchedScorecardBundle starts a batched scorecard bundle in status draft.
func NewBatchedScorecardBundle(code string, title string) *BatchedScorecardBundle {
	return &BatchedScorecardBundle{
		Code:      code,
		Title:     title,
		EndsAt:    0,
		Region:    "",
		Margin:    0.0,
		UpdatedAt: 0,
		Status:    BatchedScorecardBundleStatusDraft,
	}
}

// BatchedScorecardBundleRule is a rule a batched scorecard bundle must pass. Check returns its problems, or
// none.
type BatchedScorecardBundleRule interface {
	Check(item *BatchedScorecardBundle) []string
}

type BatchedScorecardBundleRequiredRegionRule struct {
	Message string
}

var _ BatchedScorecardBundleRule = (*BatchedScorecardBundleRequiredRegionRule)(nil)

func (b *BatchedScorecardBundleRequiredRegionRule) Check(item *BatchedScorecardBundle) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedScorecardBundleTitleLengthRule struct {
	MaxLength int
}

var _ BatchedScorecardBundleRule = (*BatchedScorecardBundleTitleLengthRule)(nil)

func (b *BatchedScorecardBundleTitleLengthRule) Check(item *BatchedScorecardBundle) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedScorecardBundleCodeLengthRule struct {
	MaxLength int
}

var _ BatchedScorecardBundleRule = (*BatchedScorecardBundleCodeLengthRule)(nil)

func (b *BatchedScorecardBundleCodeLengthRule) Check(item *BatchedScorecardBundle) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedScorecardBundleRequiredCodeRule struct {
	Message string
}

var _ BatchedScorecardBundleRule = (*BatchedScorecardBundleRequiredCodeRule)(nil)

func (b *BatchedScorecardBundleRequiredCodeRule) Check(item *BatchedScorecardBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedScorecardBundleUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ BatchedScorecardBundleRule = (*BatchedScorecardBundleUpdatedAtRangeRule)(nil)

func (b *BatchedScorecardBundleUpdatedAtRangeRule) Check(item *BatchedScorecardBundle) []string {
	value := item.UpdatedAt
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedScorecardBundleRegionLengthRule struct {
	MaxLength int
}

var _ BatchedScorecardBundleRule = (*BatchedScorecardBundleRegionLengthRule)(nil)

func (b *BatchedScorecardBundleRegionLengthRule) Check(item *BatchedScorecardBundle) []string {
	size := len(item.Region)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedScorecardBundleValidator runs every rule of a batched scorecard bundle.
type BatchedScorecardBundleValidator struct {
	Rules []BatchedScorecardBundleRule
}

func (b *BatchedScorecardBundleValidator) Validate(item *BatchedScorecardBundle) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedScorecardBundleValidator) RequireValid(item *BatchedScorecardBundle) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedScorecardBundleValidator) ValidateAll(items []*BatchedScorecardBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedScorecardBundleValidator() *BatchedScorecardBundleValidator {
	return &BatchedScorecardBundleValidator{
		Rules: []BatchedScorecardBundleRule{
			&BatchedScorecardBundleRequiredRegionRule{Message: "batched scorecard bundle needs this field"},
			&BatchedScorecardBundleTitleLengthRule{MaxLength: 32},
			&BatchedScorecardBundleCodeLengthRule{MaxLength: 255},
			&BatchedScorecardBundleRequiredCodeRule{Message: "batched scorecard bundle needs a value"},
			&BatchedScorecardBundleUpdatedAtRangeRule{Min: 255, Max: 1000},
			&BatchedScorecardBundleRegionLengthRule{MaxLength: 64},
		},
	}
}

// BatchedScorecardBundleStore keeps batched scorecard bundles by code.
type BatchedScorecardBundleStore interface {
	Find(code string) (*BatchedScorecardBundle, bool)
	Save(item *BatchedScorecardBundle)
	Remove(code string) bool
	List() []*BatchedScorecardBundle
}

// MemoryBatchedScorecardBundleStore keeps records in memory, in the order they were first saved.
type MemoryBatchedScorecardBundleStore struct {
	Items map[string]*BatchedScorecardBundle
	Order []string
}

var _ BatchedScorecardBundleStore = (*MemoryBatchedScorecardBundleStore)(nil)

func (m *MemoryBatchedScorecardBundleStore) Find(code string) (*BatchedScorecardBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedScorecardBundleStore) Save(item *BatchedScorecardBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedScorecardBundleStore) Remove(code string) bool {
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

func (m *MemoryBatchedScorecardBundleStore) List() []*BatchedScorecardBundle {
	out := []*BatchedScorecardBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedScorecardBundleStore() BatchedScorecardBundleStore {
	return &MemoryBatchedScorecardBundleStore{Items: map[string]*BatchedScorecardBundle{}, Order: []string{}}
}

// CachedBatchedScorecardBundleStore serves reads from a short-lived cache in front of another store.
type CachedBatchedScorecardBundleStore struct {
	Inner  BatchedScorecardBundleStore
	Cache  *cache.TTLCache[*BatchedScorecardBundle]
	Hits   int
	Misses int
}

var _ BatchedScorecardBundleStore = (*CachedBatchedScorecardBundleStore)(nil)

func (c *CachedBatchedScorecardBundleStore) Find(code string) (*BatchedScorecardBundle, bool) {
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

func (c *CachedBatchedScorecardBundleStore) Save(item *BatchedScorecardBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedScorecardBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedScorecardBundleStore) List() []*BatchedScorecardBundle {
	return c.Inner.List()
}

func NewCachedBatchedScorecardBundleStore(inner BatchedScorecardBundleStore, ttl int, clockValue clock.Clock) BatchedScorecardBundleStore {
	return &CachedBatchedScorecardBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedScorecardBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedScorecardBundleQuery selects batched scorecard bundles. Empty fields match all.
type BatchedScorecardBundleQuery struct {
	Region    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (b *BatchedScorecardBundleQuery) Matches(item *BatchedScorecardBundle) bool {
	if b.Region != "" && text.Normalize(item.Region) != text.Normalize(b.Region) {
		return false
	}
	if item.Margin < b.MinMargin {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedScorecardBundleQuery) Apply(items []*BatchedScorecardBundle) []*BatchedScorecardBundle {
	matched := collections.Filter(items, func(candidate *BatchedScorecardBundle) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedScorecardBundles(store BatchedScorecardBundleStore, query *BatchedScorecardBundleQuery) []*BatchedScorecardBundle {
	return query.Apply(store.List())
}

// BatchedScorecardBundleStep is one step of the batched scorecard bundle calculation.
type BatchedScorecardBundleStep interface {
	Describe() string
	Adjust(item *BatchedScorecardBundle, value float64) float64
}

type BatchedScorecardBundleEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ BatchedScorecardBundleStep = (*BatchedScorecardBundleEndsAtOffsetAdjuster)(nil)

func (b *BatchedScorecardBundleEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", b.Weight)
}

func (b *BatchedScorecardBundleEndsAtOffsetAdjuster) Adjust(item *BatchedScorecardBundle, value float64) float64 {
	return value + float64(item.EndsAt)*b.Weight
}

type PercentBatchedScorecardBundleAdjuster struct {
	Percent float64
}

var _ BatchedScorecardBundleStep = (*PercentBatchedScorecardBundleAdjuster)(nil)

func (p *PercentBatchedScorecardBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedScorecardBundleAdjuster) Adjust(item *BatchedScorecardBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredBatchedScorecardBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedScorecardBundleStep = (*TieredBatchedScorecardBundleAdjuster)(nil)

func (tbsba *TieredBatchedScorecardBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbsba.Bounds))
}

func (tbsba *TieredBatchedScorecardBundleAdjuster) Adjust(item *BatchedScorecardBundle, value float64) float64 {
	for index := range len(tbsba.Bounds) {
		if value <= tbsba.Bounds[index] && index < len(tbsba.Rates) {
			return value * tbsba.Rates[index]
		}
	}
	return value
}

// BatchedScorecardBundleEngine runs the batched scorecard bundle steps in order and keeps a trace of each.
type BatchedScorecardBundleEngine struct {
	Steps   []BatchedScorecardBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedScorecardBundleEngine) Run(item *BatchedScorecardBundle) float64 {
	current := item.AdjustedTotal()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedScorecardBundleEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedScorecardBundleEngine) EvaluateAll(items []*BatchedScorecardBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedScorecardBundleEngine() *BatchedScorecardBundleEngine {
	return &BatchedScorecardBundleEngine{
		Steps: []BatchedScorecardBundleStep{
			&BatchedScorecardBundleEndsAtOffsetAdjuster{Weight: 0.47},
			&PercentBatchedScorecardBundleAdjuster{Percent: 2.9},
			&TieredBatchedScorecardBundleAdjuster{
				Bounds: []float64{4182.0, 6320.0},
				Rates:  []float64{1.08, 1.14},
			},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 70892.6,
	}
}

// BatchedScorecardBundleView how screens and exports show a batched scorecard bundle.
type BatchedScorecardBundleView struct {
	Code        string
	Title       string
	EndsAt      string
	Region      string
	Margin      string
	UpdatedAt   string
	StatusLabel string
}

func ToBatchedScorecardBundleView(item *BatchedScorecardBundle) *BatchedScorecardBundleView {
	return &BatchedScorecardBundleView{
		Code:        text.Truncate(item.Code, 120),
		Title:       text.Truncate(item.Title, 80),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Region:      item.Region,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedScorecardBundleViews(items []*BatchedScorecardBundle) []*BatchedScorecardBundleView {
	views := []*BatchedScorecardBundleView{}
	for _, item := range items {
		views = append(views, ToBatchedScorecardBundleView(item))
	}
	return views
}

func SumBatchedScorecardBundleView(view *BatchedScorecardBundleView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedEndsAt) + parsedMargin + float64(parsedUpdatedAt), nil
}

// BatchedScorecardBundleReport totals of batched scorecard bundles by region.
type BatchedScorecardBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedScorecardBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedScorecardBundleReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"region", "count", "total", "share"})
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

func BuildBatchedScorecardBundleReport(title string, items []*BatchedScorecardBundle, clockValue clock.Clock) *BatchedScorecardBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &BatchedScorecardBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedScorecardBundleBudgetFit counts how many amounts fit in a budget of 94073.0, in order.
func BatchedScorecardBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94073.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedScorecardBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func BatchedScorecardBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BatchedScorecardBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
