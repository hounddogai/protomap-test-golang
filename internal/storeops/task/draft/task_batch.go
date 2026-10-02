package draft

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

// TaskBatchStatus where a task batch is in its life cycle.
type TaskBatchStatus string

const (
	TaskBatchStatusCreated   TaskBatchStatus = "created"
	TaskBatchStatusValidated TaskBatchStatus = "validated"
	TaskBatchStatusPublished TaskBatchStatus = "published"
	TaskBatchStatusRetired   TaskBatchStatus = "retired"
)

// TaskBatch is a task batch as the task team keeps it.
type TaskBatch struct {
	Code            string
	Title           string
	DurationMinutes int
	MarginRate      float64
	Attempts        int
	Region          string
	Rate            float64
	Retries         int
	Status          TaskBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tb *TaskBatch) IsTerminal() bool {
	switch tb.Status {
	case TaskBatchStatusRetired:
		return true
	}
	return false
}

func (tb *TaskBatch) CanMoveTo(next TaskBatchStatus) bool {
	switch tb.Status {
	case TaskBatchStatusCreated:
		return next == TaskBatchStatusValidated || next == TaskBatchStatusRetired
	case TaskBatchStatusValidated:
		return next == TaskBatchStatusPublished
	case TaskBatchStatusPublished:
		return next == TaskBatchStatusRetired
	}
	return false
}

func (tb *TaskBatch) MoveTo(next TaskBatchStatus) error {
	if !tb.CanMoveTo(next) {
		return fmt.Errorf("task batch %v cannot move from %v to %v", tb.Code, tb.Status, next)
	}
	tb.Status = next
	return nil
}

func (tb *TaskBatch) Label() string {
	return fmt.Sprintf("%v / %v", tb.Code, tb.Title)
}

func (tb *TaskBatch) AdjustedLoad() float64 {
	return math.Round((float64(tb.DurationMinutes)+float64(tb.Attempts))*100) / 100
}

func (tb *TaskBatch) Copy() *TaskBatch {
	return &TaskBatch{
		Code:            tb.Code,
		Title:           tb.Title,
		DurationMinutes: tb.DurationMinutes,
		MarginRate:      tb.MarginRate,
		Attempts:        tb.Attempts,
		Region:          tb.Region,
		Rate:            tb.Rate,
		Retries:         tb.Retries,
		Status:          tb.Status,
	}
}

func (tb *TaskBatch) GroupKey() string {
	return text.Normalize(tb.Region)
}

// NewTaskBatch starts a task batch in status created.
func NewTaskBatch(code string, title string) *TaskBatch {
	return &TaskBatch{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		MarginRate:      0.0,
		Attempts:        0,
		Region:          "",
		Rate:            0.0,
		Retries:         0,
		Status:          TaskBatchStatusCreated,
	}
}

// TaskBatchRule is a rule a task batch must pass. Check returns its problems, or none.
type TaskBatchRule interface {
	Check(item *TaskBatch) []string
}

type TaskBatchRequiredTitleRule struct {
	Message string
}

var _ TaskBatchRule = (*TaskBatchRequiredTitleRule)(nil)

func (tbrtr *TaskBatchRequiredTitleRule) Check(item *TaskBatch) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tbrtr.Message}
	}
	return []string{}
}

type TaskBatchAllowedCodeRule struct {
	Allowed []string
}

var _ TaskBatchRule = (*TaskBatchAllowedCodeRule)(nil)

func (tbacr *TaskBatchAllowedCodeRule) Check(item *TaskBatch) []string {
	if len(tbacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tbacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type TaskBatchRequiredCodeRule struct {
	Message string
}

var _ TaskBatchRule = (*TaskBatchRequiredCodeRule)(nil)

func (tbrcr *TaskBatchRequiredCodeRule) Check(item *TaskBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tbrcr.Message}
	}
	return []string{}
}

type TaskBatchRateRangeRule struct {
	Min float64
	Max float64
}

var _ TaskBatchRule = (*TaskBatchRateRangeRule)(nil)

func (tbrrr *TaskBatchRateRangeRule) Check(item *TaskBatch) []string {
	value := item.Rate
	if value < tbrrr.Min || value > tbrrr.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, tbrrr.Min, tbrrr.Max)}
	}
	return []string{}
}

type TaskBatchRegionLengthRule struct {
	MaxLength int
}

var _ TaskBatchRule = (*TaskBatchRegionLengthRule)(nil)

func (tbrlr *TaskBatchRegionLengthRule) Check(item *TaskBatch) []string {
	size := len(item.Region)
	if size > tbrlr.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, tbrlr.MaxLength)}
	}
	return []string{}
}

type TaskBatchCodePrefixRule struct {
	Prefix string
}

var _ TaskBatchRule = (*TaskBatchCodePrefixRule)(nil)

func (tbcpr *TaskBatchCodePrefixRule) Check(item *TaskBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tbcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tbcpr.Prefix)}
	}
	return []string{}
}

// TaskBatchValidator runs every rule of a task batch.
type TaskBatchValidator struct {
	Rules []TaskBatchRule
}

func (tbv *TaskBatchValidator) Validate(item *TaskBatch) []string {
	problems := []string{}
	for _, rule := range tbv.Rules {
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

func (tbv *TaskBatchValidator) RequireValid(item *TaskBatch) error {
	problems := tbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tbv *TaskBatchValidator) ValidateAll(items []*TaskBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskBatchValidator() *TaskBatchValidator {
	return &TaskBatchValidator{
		Rules: []TaskBatchRule{
			&TaskBatchRequiredTitleRule{Message: "task batch needs a value"},
			&TaskBatchAllowedCodeRule{Allowed: []string{"fallback", "regional", "rolling"}},
			&TaskBatchRequiredCodeRule{Message: "task batch needs an entry"},
			&TaskBatchRateRangeRule{Min: 3.8, Max: 3625.5},
			&TaskBatchRegionLengthRule{MaxLength: 120},
			&TaskBatchCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// TaskBatchStore keeps task batches by code.
type TaskBatchStore interface {
	Find(code string) (*TaskBatch, bool)
	Save(item *TaskBatch)
	Remove(code string) bool
	List() []*TaskBatch
}

// MemoryTaskBatchStore keeps records in memory, in the order they were first saved.
type MemoryTaskBatchStore struct {
	Items map[string]*TaskBatch
	Order []string
}

var _ TaskBatchStore = (*MemoryTaskBatchStore)(nil)

func (m *MemoryTaskBatchStore) Find(code string) (*TaskBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskBatchStore) Save(item *TaskBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskBatchStore) Remove(code string) bool {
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

func (m *MemoryTaskBatchStore) List() []*TaskBatch {
	out := []*TaskBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskBatchStore() TaskBatchStore {
	return &MemoryTaskBatchStore{Items: map[string]*TaskBatch{}, Order: []string{}}
}

// CachedTaskBatchStore serves reads from a short-lived cache in front of another store.
type CachedTaskBatchStore struct {
	Inner  TaskBatchStore
	Cache  *cache.TTLCache[*TaskBatch]
	Hits   int
	Misses int
}

var _ TaskBatchStore = (*CachedTaskBatchStore)(nil)

func (c *CachedTaskBatchStore) Find(code string) (*TaskBatch, bool) {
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

func (c *CachedTaskBatchStore) Save(item *TaskBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskBatchStore) List() []*TaskBatch {
	return c.Inner.List()
}

func NewCachedTaskBatchStore(inner TaskBatchStore, ttl int, clockValue clock.Clock) TaskBatchStore {
	return &CachedTaskBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskBatchQuery selects task batches. Empty fields match all.
type TaskBatchQuery struct {
	Region        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (tbq *TaskBatchQuery) Matches(item *TaskBatch) bool {
	if tbq.Region != "" && text.Normalize(item.Region) != text.Normalize(tbq.Region) {
		return false
	}
	if item.MarginRate < tbq.MinMarginRate {
		return false
	}
	if len(tbq.Statuses) > 0 && !slices.Contains(tbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tbq *TaskBatchQuery) Apply(items []*TaskBatch) []*TaskBatch {
	matched := collections.Filter(items, func(candidate *TaskBatch) bool { return tbq.Matches(candidate) })
	if tbq.Limit > 0 && len(matched) > tbq.Limit {
		return collections.Take(matched, tbq.Limit)
	}
	return matched
}

func FindTaskBatches(store TaskBatchStore, query *TaskBatchQuery) []*TaskBatch {
	return query.Apply(store.List())
}

// TaskBatchStep is one step of the task batch calculation.
type TaskBatchStep interface {
	Describe() string
	Adjust(item *TaskBatch, value float64) float64
}

type TaskBatchRateOffsetAdjuster struct {
	Weight float64
}

var _ TaskBatchStep = (*TaskBatchRateOffsetAdjuster)(nil)

func (tbroa *TaskBatchRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", tbroa.Weight)
}

func (tbroa *TaskBatchRateOffsetAdjuster) Adjust(item *TaskBatch, value float64) float64 {
	return value + item.Rate*tbroa.Weight
}

type MinimumTaskBatchAdjuster struct {
	Minimum float64
}

var _ TaskBatchStep = (*MinimumTaskBatchAdjuster)(nil)

func (m *MinimumTaskBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskBatchAdjuster) Adjust(item *TaskBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTaskBatchAdjuster struct {
	Step float64
}

var _ TaskBatchStep = (*RoundingTaskBatchAdjuster)(nil)

func (r *RoundingTaskBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskBatchAdjuster) Adjust(item *TaskBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedTaskBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskBatchStep = (*FlaggedTaskBatchAdjuster)(nil)

func (f *FlaggedTaskBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskBatchAdjuster) Adjust(item *TaskBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionTaskBatchAdjuster struct {
	Factors map[string]float64
}

var _ TaskBatchStep = (*RegionTaskBatchAdjuster)(nil)

func (r *RegionTaskBatchAdjuster) Describe() string {
	return "by region"
}

func (r *RegionTaskBatchAdjuster) Adjust(item *TaskBatch, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TaskBatchEngine runs the task batch steps in order and keeps a trace of each.
type TaskBatchEngine struct {
	Steps   []TaskBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tbe *TaskBatchEngine) Compute(item *TaskBatch) float64 {
	current := item.AdjustedLoad()
	tbe.Trace = []string{}
	for _, step := range tbe.Steps {
		next := step.Adjust(item, current)
		tbe.Trace = append(tbe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tbe.Floor, tbe.Ceiling)
}

func (tbe *TaskBatchEngine) Explain() string {
	return strings.Join(tbe.Trace, "\n")
}

func (tbe *TaskBatchEngine) EvaluateAll(items []*TaskBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tbe.Compute(item)
	}
	return results
}

func DefaultTaskBatchEngine(flagsValue *flags.Registry) *TaskBatchEngine {
	return &TaskBatchEngine{
		Steps: []TaskBatchStep{
			&TaskBatchRateOffsetAdjuster{Weight: 1.82},
			&MinimumTaskBatchAdjuster{Minimum: 47.9},
			&RoundingTaskBatchAdjuster{Step: 0.1},
			&FlaggedTaskBatchAdjuster{Flags: flagsValue, Flag: "task-batch-adaptive", Percent: -2.4},
			&RegionTaskBatchAdjuster{Factors: map[string]float64{"north": 1.38, "retail": 0.91, "west": 1.16}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 77891.0,
	}
}

// TaskBatchView how screens and exports show a task batch.
type TaskBatchView struct {
	Code                string
	Title               string
	DurationMinutesText string
	MarginRate          string
	Attempts            string
	RegionText          string
	Rate                string
	RetriesText         string
	StatusLabel         string
}

func ToTaskBatchView(item *TaskBatch) *TaskBatchView {
	return &TaskBatchView{
		Code:                item.Code,
		Title:               item.Title,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		MarginRate:          strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Attempts:            strconv.Itoa(item.Attempts),
		RegionText:          item.Region,
		Rate:                strconv.FormatFloat(item.Rate, 'f', 2, 64),
		RetriesText:         strconv.Itoa(item.Retries),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToTaskBatchViews(items []*TaskBatch) []*TaskBatchView {
	views := []*TaskBatchView{}
	for _, item := range items {
		views = append(views, ToTaskBatchView(item))
	}
	return views
}

func SumTaskBatchView(view *TaskBatchView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedMarginRate + float64(parsedAttempts), nil
}

// TaskBatchReport totals of task batches by region.
type TaskBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tbr *TaskBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tbr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tbr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tbr *TaskBatchReport) Render() string {
	tableValue := table.NewTable(tbr.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tbr.Totals)) {
		total := tbr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tbr.Totals)) {
		total := tbr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tbr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskBatchReport(title string, items []*TaskBatch, clockValue clock.Clock) *TaskBatchReport {
	groups := collections.GroupBy(items, func(entry *TaskBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskBatch) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func TaskBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func TaskBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeTaskBatch runs the default retry policy against a probe that succeeds late.
func ProbeTaskBatch() int {
	policy := retry.DefaultPolicy("task-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyTaskBatch names the band a task batch score falls in.
func ClassifyTaskBatch(score float64) string {
	if score < 1.3 {
		return "low"
	}
	if score < 97.2 {
		return "critical"
	}
	return "watch"
}
