package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskAuditStatus where a task audit is in its life cycle.
type TaskAuditStatus string

const (
	TaskAuditStatusNew     TaskAuditStatus = "new"
	TaskAuditStatusQueued  TaskAuditStatus = "queued"
	TaskAuditStatusRunning TaskAuditStatus = "running"
	TaskAuditStatusDone    TaskAuditStatus = "done"
	TaskAuditStatusFailed  TaskAuditStatus = "failed"
)

// TaskAudit is one task audit, with what the planners need to act on it.
type TaskAudit struct {
	Code         string
	Label        string
	ReorderPoint int
	Name         string
	ListPrice    float64
	MarginRate   float64
	Phone        string
	Minimum      float64
	Budget       float64
	Status       TaskAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ta *TaskAudit) IsTerminal() bool {
	switch ta.Status {
	case TaskAuditStatusFailed:
		return true
	}
	return false
}

func (ta *TaskAudit) CanMoveTo(next TaskAuditStatus) bool {
	switch ta.Status {
	case TaskAuditStatusNew:
		switch next {
		case TaskAuditStatusDone:
			return true
		}
		return false
	case TaskAuditStatusQueued:
		switch next {
		case TaskAuditStatusDone:
			return true
		}
		return false
	case TaskAuditStatusRunning:
		return next == TaskAuditStatusDone || next == TaskAuditStatusFailed
	case TaskAuditStatusDone:
		return next == TaskAuditStatusFailed
	}
	return false
}

func (ta *TaskAudit) MoveTo(next TaskAuditStatus) error {
	if !ta.CanMoveTo(next) {
		return fmt.Errorf("task audit %v cannot move from %v to %v", ta.Code, ta.Status, next)
	}
	ta.Status = next
	return nil
}

func (ta *TaskAudit) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "task audit", ta.Code)
}

func (ta *TaskAudit) AdjustedVolume() float64 {
	return math.Round((ta.Minimum+ta.MarginRate)*100) / 100
}

func (ta *TaskAudit) Copy() *TaskAudit {
	return &TaskAudit{
		Code:         ta.Code,
		Label:        ta.Label,
		ReorderPoint: ta.ReorderPoint,
		Name:         ta.Name,
		ListPrice:    ta.ListPrice,
		MarginRate:   ta.MarginRate,
		Phone:        ta.Phone,
		Minimum:      ta.Minimum,
		Budget:       ta.Budget,
		Status:       ta.Status,
	}
}

func (ta *TaskAudit) GroupKey() string {
	return text.Normalize(ta.Label)
}

// NewTaskAudit starts a task audit in status new.
func NewTaskAudit(code string, label string) *TaskAudit {
	return &TaskAudit{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		Name:         "",
		ListPrice:    0.0,
		MarginRate:   0.0,
		Phone:        "",
		Minimum:      0.0,
		Budget:       0.0,
		Status:       TaskAuditStatusNew,
	}
}

// TaskAuditRule is a rule a task audit must pass. Check returns its problems, or none.
type TaskAuditRule interface {
	Check(item *TaskAudit) []string
}

type TaskAuditReorderPointRangeRule struct {
	Min int
	Max int
}

var _ TaskAuditRule = (*TaskAuditReorderPointRangeRule)(nil)

func (tarprr *TaskAuditReorderPointRangeRule) Check(item *TaskAudit) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < tarprr.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, tarprr.Min))
	}
	if value > tarprr.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, tarprr.Max))
	}
	return problems
}

type TaskAuditCodeLengthRule struct {
	MaxLength int
}

var _ TaskAuditRule = (*TaskAuditCodeLengthRule)(nil)

func (taclr *TaskAuditCodeLengthRule) Check(item *TaskAudit) []string {
	size := len(item.Code)
	if size > taclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, taclr.MaxLength)}
	}
	return []string{}
}

type TaskAuditLabelLengthRule struct {
	MaxLength int
}

var _ TaskAuditRule = (*TaskAuditLabelLengthRule)(nil)

func (tallr *TaskAuditLabelLengthRule) Check(item *TaskAudit) []string {
	size := len(item.Label)
	if size > tallr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tallr.MaxLength)}
	}
	return []string{}
}

// TaskAuditValidator runs every rule of a task audit.
type TaskAuditValidator struct {
	Rules []TaskAuditRule
}

func (tav *TaskAuditValidator) Validate(item *TaskAudit) []string {
	problems := []string{}
	for _, rule := range tav.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tav *TaskAuditValidator) RequireValid(item *TaskAudit) error {
	problems := tav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tav *TaskAuditValidator) ValidateAll(items []*TaskAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskAuditValidator() *TaskAuditValidator {
	return &TaskAuditValidator{
		Rules: []TaskAuditRule{
			&TaskAuditReorderPointRangeRule{Min: 16, Max: 120},
			&TaskAuditCodeLengthRule{MaxLength: 80},
			&TaskAuditLabelLengthRule{MaxLength: 64},
		},
	}
}

// TaskAuditStore keeps task audits by code.
type TaskAuditStore interface {
	Find(code string) (*TaskAudit, bool)
	Save(item *TaskAudit)
	Remove(code string) bool
	List() []*TaskAudit
}

// MemoryTaskAuditStore keeps records in memory, in the order they were first saved.
type MemoryTaskAuditStore struct {
	Items map[string]*TaskAudit
	Order []string
}

var _ TaskAuditStore = (*MemoryTaskAuditStore)(nil)

func (m *MemoryTaskAuditStore) Find(code string) (*TaskAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskAuditStore) Save(item *TaskAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskAuditStore) Remove(code string) bool {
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

func (m *MemoryTaskAuditStore) List() []*TaskAudit {
	out := []*TaskAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskAuditStore() TaskAuditStore {
	return &MemoryTaskAuditStore{Items: map[string]*TaskAudit{}, Order: []string{}}
}

// CachedTaskAuditStore serves reads from a short-lived cache in front of another store.
type CachedTaskAuditStore struct {
	Inner  TaskAuditStore
	Cache  *cache.TTLCache[*TaskAudit]
	Hits   int
	Misses int
}

var _ TaskAuditStore = (*CachedTaskAuditStore)(nil)

func (c *CachedTaskAuditStore) Find(code string) (*TaskAudit, bool) {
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

func (c *CachedTaskAuditStore) Save(item *TaskAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskAuditStore) List() []*TaskAudit {
	return c.Inner.List()
}

func NewCachedTaskAuditStore(inner TaskAuditStore, ttl int, clockValue clock.Clock) TaskAuditStore {
	return &CachedTaskAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskAudit](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskAuditQuery selects task audits. Empty fields match all.
type TaskAuditQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (taq *TaskAuditQuery) Matches(item *TaskAudit) bool {
	if taq.Label != "" && text.Normalize(item.Label) != text.Normalize(taq.Label) {
		return false
	}
	if item.MarginRate < taq.MinMarginRate {
		return false
	}
	if len(taq.Statuses) > 0 && !slices.Contains(taq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (taq *TaskAuditQuery) Apply(items []*TaskAudit) []*TaskAudit {
	matched := collections.Filter(items, func(candidate *TaskAudit) bool { return taq.Matches(candidate) })
	if taq.Limit > 0 && len(matched) > taq.Limit {
		return collections.Take(matched, taq.Limit)
	}
	return matched
}

func FindTaskAudits(store TaskAuditStore, query *TaskAuditQuery) []*TaskAudit {
	return query.Apply(store.List())
}

// TaskAuditStep is one step of the task audit calculation.
type TaskAuditStep interface {
	Describe() string
	Adjust(item *TaskAudit, value float64) float64
}

type MinimumTaskAuditAdjuster struct {
	Minimum float64
}

var _ TaskAuditStep = (*MinimumTaskAuditAdjuster)(nil)

func (m *MinimumTaskAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskAuditAdjuster) Adjust(item *TaskAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTaskAuditAdjuster struct {
	Step float64
}

var _ TaskAuditStep = (*RoundingTaskAuditAdjuster)(nil)

func (r *RoundingTaskAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskAuditAdjuster) Adjust(item *TaskAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelTaskAuditAdjuster struct {
	Factors map[string]float64
}

var _ TaskAuditStep = (*LabelTaskAuditAdjuster)(nil)

func (l *LabelTaskAuditAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTaskAuditAdjuster) Adjust(item *TaskAudit, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTaskAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskAuditStep = (*FlaggedTaskAuditAdjuster)(nil)

func (f *FlaggedTaskAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskAuditAdjuster) Adjust(item *TaskAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TaskAuditListPriceOffsetAdjuster struct {
	Weight float64
}

var _ TaskAuditStep = (*TaskAuditListPriceOffsetAdjuster)(nil)

func (talpoa *TaskAuditListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", talpoa.Weight)
}

func (talpoa *TaskAuditListPriceOffsetAdjuster) Adjust(item *TaskAudit, value float64) float64 {
	return value + item.ListPrice*talpoa.Weight
}

// TaskAuditEngine runs the task audit steps in order and keeps a trace of each.
type TaskAuditEngine struct {
	Steps   []TaskAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tae *TaskAuditEngine) Evaluate(item *TaskAudit) float64 {
	current := item.AdjustedVolume()
	tae.Trace = []string{}
	for index := range len(tae.Steps) {
		step := tae.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tae.Trace = append(tae.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tae.Floor {
		return tae.Floor
	}
	if current > tae.Ceiling {
		return tae.Ceiling
	}
	return current
}

func (tae *TaskAuditEngine) Explain() string {
	return strings.Join(tae.Trace, "\n")
}

func (tae *TaskAuditEngine) EvaluateAll(items []*TaskAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tae.Evaluate(item)
	}
	return results
}

func DefaultTaskAuditEngine(flagsValue *flags.Registry) *TaskAuditEngine {
	return &TaskAuditEngine{
		Steps: []TaskAuditStep{
			&MinimumTaskAuditAdjuster{Minimum: 49.6},
			&RoundingTaskAuditAdjuster{Step: 5.0},
			&LabelTaskAuditAdjuster{Factors: map[string]float64{"west": 0.95}},
			&FlaggedTaskAuditAdjuster{Flags: flagsValue, Flag: "task-audit-legacy", Percent: -5.4},
			&TaskAuditListPriceOffsetAdjuster{Weight: 0.16},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 23093.7,
	}
}

// TaskAuditView how screens and exports show a task audit.
type TaskAuditView struct {
	Code             string
	Label            string
	ReorderPointText string
	NameText         string
	ListPrice        string
	MarginRate       string
	Phone            string
	MinimumText      string
	BudgetText       string
	StatusLabel      string
}

func ToTaskAuditView(item *TaskAudit) *TaskAuditView {
	return &TaskAuditView{
		Code:             text.Truncate(item.Code, 64),
		Label:            item.Label,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		NameText:         text.Truncate(item.Name, 64),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Phone:            item.Phone,
		MinimumText:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		BudgetText:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToTaskAuditViews(items []*TaskAudit) []*TaskAuditView {
	views := []*TaskAuditView{}
	for _, item := range items {
		views = append(views, ToTaskAuditView(item))
	}
	return views
}

func SumTaskAuditView(view *TaskAuditView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedReorderPoint) + parsedListPrice + parsedMarginRate, nil
}

// TaskAuditReport totals of task audits by label.
type TaskAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tar *TaskAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tar.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tar.Totals[key] })
	return collections.Take(ranked, count)
}

func (tar *TaskAuditReport) Render() string {
	tableValue := table.NewTable(tar.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tar.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskAuditReport(title string, items []*TaskAudit, clockValue clock.Clock) *TaskAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &TaskAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeTaskAuditCode puts a task audit code in its canonical TA- form.
func NormalizeTaskAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TA-") {
		return clean
	}
	return fmt.Sprintf("TA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TaskAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func TaskAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ClassifyTaskAudit names the band a task audit score falls in.
func ClassifyTaskAudit(score float64) string {
	if score < 11.7 {
		return "ok"
	}
	if score < 18.2 {
		return "low"
	}
	if score < 63.5 {
		return "critical"
	}
	if score < 74.8 {
		return "elevated"
	}
	return "watch"
}
