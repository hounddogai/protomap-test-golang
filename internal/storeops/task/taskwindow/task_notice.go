package taskwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskNoticeStatus where a task notice is in its life cycle.
type TaskNoticeStatus string

const (
	TaskNoticeStatusIdle     TaskNoticeStatus = "idle"
	TaskNoticeStatusWarming  TaskNoticeStatus = "warming"
	TaskNoticeStatusReady    TaskNoticeStatus = "ready"
	TaskNoticeStatusDraining TaskNoticeStatus = "draining"
	TaskNoticeStatusStopped  TaskNoticeStatus = "stopped"
)

// TaskNotice is the record of a task notice and its current status.
type TaskNotice struct {
	Code         string
	Title        string
	CreatedAt    int
	Capacity     int
	LeadTimeDays int
	Attempts     int
	Status       TaskNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tn *TaskNotice) IsTerminal() bool {
	switch tn.Status {
	case TaskNoticeStatusStopped:
		return true
	}
	return false
}

func (tn *TaskNotice) CanMoveTo(next TaskNoticeStatus) bool {
	switch tn.Status {
	case TaskNoticeStatusIdle:
		return next == TaskNoticeStatusReady || next == TaskNoticeStatusDraining
	case TaskNoticeStatusWarming:
		return next == TaskNoticeStatusReady || next == TaskNoticeStatusStopped
	case TaskNoticeStatusReady:
		return next == TaskNoticeStatusStopped
	case TaskNoticeStatusDraining:
		return next == TaskNoticeStatusStopped
	}
	return false
}

func (tn *TaskNotice) MoveTo(next TaskNoticeStatus) error {
	if !tn.CanMoveTo(next) {
		return fmt.Errorf("task notice %v cannot move from %v to %v", tn.Code, tn.Status, next)
	}
	tn.Status = next
	tn.CreatedAt = int(time.Now().Unix())
	return nil
}

func (tn *TaskNotice) Label() string {
	return fmt.Sprintf("%v %v", "task notice", tn.Code)
}

func (tn *TaskNotice) WeightedVolume() float64 {
	return math.Round(float64(tn.CreatedAt)*float64(tn.LeadTimeDays)*100) / 100
}

func (tn *TaskNotice) Copy() *TaskNotice {
	return &TaskNotice{
		Code:         tn.Code,
		Title:        tn.Title,
		CreatedAt:    tn.CreatedAt,
		Capacity:     tn.Capacity,
		LeadTimeDays: tn.LeadTimeDays,
		Attempts:     tn.Attempts,
		Status:       tn.Status,
	}
}

func (tn *TaskNotice) GroupKey() string {
	return text.Normalize(tn.Title)
}

// NewTaskNotice starts a task notice in status idle.
func NewTaskNotice(code string, title string) *TaskNotice {
	return &TaskNotice{
		Code:         code,
		Title:        title,
		CreatedAt:    0,
		Capacity:     0,
		LeadTimeDays: 0,
		Attempts:     0,
		Status:       TaskNoticeStatusIdle,
	}
}

// TaskNoticeRule is a rule a task notice must pass. Check returns its problems, or none.
type TaskNoticeRule interface {
	Check(item *TaskNotice) []string
}

type TaskNoticeTitleLengthRule struct {
	MaxLength int
}

var _ TaskNoticeRule = (*TaskNoticeTitleLengthRule)(nil)

func (tntlr *TaskNoticeTitleLengthRule) Check(item *TaskNotice) []string {
	size := len(item.Title)
	if size > tntlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tntlr.MaxLength)}
	}
	return []string{}
}

type TaskNoticeRequiredCodeRule struct {
	Message string
}

var _ TaskNoticeRule = (*TaskNoticeRequiredCodeRule)(nil)

func (tnrcr *TaskNoticeRequiredCodeRule) Check(item *TaskNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tnrcr.Message}
	}
	return []string{}
}

type TaskNoticeCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ TaskNoticeRule = (*TaskNoticeCreatedAtRangeRule)(nil)

func (tncarr *TaskNoticeCreatedAtRangeRule) Check(item *TaskNotice) []string {
	value := item.CreatedAt
	if value < tncarr.Min || value > tncarr.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, tncarr.Min, tncarr.Max)}
	}
	return []string{}
}

type TaskNoticeCodePrefixRule struct {
	Prefix string
}

var _ TaskNoticeRule = (*TaskNoticeCodePrefixRule)(nil)

func (tncpr *TaskNoticeCodePrefixRule) Check(item *TaskNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tncpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tncpr.Prefix)}
	}
	return []string{}
}

type TaskNoticeCodeLengthRule struct {
	MaxLength int
}

var _ TaskNoticeRule = (*TaskNoticeCodeLengthRule)(nil)

func (tnclr *TaskNoticeCodeLengthRule) Check(item *TaskNotice) []string {
	size := len(item.Code)
	if size > tnclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tnclr.MaxLength)}
	}
	return []string{}
}

type TaskNoticeRequiredTitleRule struct {
	Message string
}

var _ TaskNoticeRule = (*TaskNoticeRequiredTitleRule)(nil)

func (tnrtr *TaskNoticeRequiredTitleRule) Check(item *TaskNotice) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tnrtr.Message}
	}
	return []string{}
}

// TaskNoticeValidator runs every rule of a task notice.
type TaskNoticeValidator struct {
	Rules []TaskNoticeRule
}

func (tnv *TaskNoticeValidator) Validate(item *TaskNotice) []string {
	problems := []string{}
	for _, rule := range tnv.Rules {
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

func (tnv *TaskNoticeValidator) RequireValid(item *TaskNotice) error {
	problems := tnv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tnv *TaskNoticeValidator) ValidateAll(items []*TaskNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tnv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskNoticeValidator() *TaskNoticeValidator {
	return &TaskNoticeValidator{
		Rules: []TaskNoticeRule{
			&TaskNoticeTitleLengthRule{MaxLength: 3600},
			&TaskNoticeRequiredCodeRule{Message: "task notice needs this field"},
			&TaskNoticeCreatedAtRangeRule{Min: 16, Max: 255},
			&TaskNoticeCodePrefixRule{Prefix: "ACM"},
			&TaskNoticeCodeLengthRule{MaxLength: 120},
			&TaskNoticeRequiredTitleRule{Message: "task notice needs an entry"},
		},
	}
}

// TaskNoticeStore keeps task notices by code.
type TaskNoticeStore interface {
	Find(code string) (*TaskNotice, bool)
	Save(item *TaskNotice)
	Remove(code string) bool
	List() []*TaskNotice
}

// MemoryTaskNoticeStore keeps records in memory, in the order they were first saved.
type MemoryTaskNoticeStore struct {
	Items map[string]*TaskNotice
	Order []string
}

var _ TaskNoticeStore = (*MemoryTaskNoticeStore)(nil)

func (m *MemoryTaskNoticeStore) Find(code string) (*TaskNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskNoticeStore) Save(item *TaskNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskNoticeStore) Remove(code string) bool {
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

func (m *MemoryTaskNoticeStore) List() []*TaskNotice {
	out := []*TaskNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskNoticeStore() TaskNoticeStore {
	return &MemoryTaskNoticeStore{Items: map[string]*TaskNotice{}, Order: []string{}}
}

// CachedTaskNoticeStore serves reads from a short-lived cache in front of another store.
type CachedTaskNoticeStore struct {
	Inner  TaskNoticeStore
	Cache  *cache.TTLCache[*TaskNotice]
	Hits   int
	Misses int
}

var _ TaskNoticeStore = (*CachedTaskNoticeStore)(nil)

func (c *CachedTaskNoticeStore) Find(code string) (*TaskNotice, bool) {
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

func (c *CachedTaskNoticeStore) Save(item *TaskNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskNoticeStore) List() []*TaskNotice {
	return c.Inner.List()
}

func NewCachedTaskNoticeStore(inner TaskNoticeStore, ttl int, clockValue clock.Clock) TaskNoticeStore {
	return &CachedTaskNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskNoticeQuery selects task notices. Empty fields match all.
type TaskNoticeQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (tnq *TaskNoticeQuery) Matches(item *TaskNotice) bool {
	if tnq.Title != "" && text.Normalize(item.Title) != text.Normalize(tnq.Title) {
		return false
	}
	if item.LeadTimeDays < tnq.MinLeadTimeDays {
		return false
	}
	if len(tnq.Statuses) > 0 && !slices.Contains(tnq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tnq *TaskNoticeQuery) Apply(items []*TaskNotice) []*TaskNotice {
	matched := collections.Filter(items, func(candidate *TaskNotice) bool { return tnq.Matches(candidate) })
	if tnq.Limit > 0 && len(matched) > tnq.Limit {
		return collections.Take(matched, tnq.Limit)
	}
	return matched
}

func FindTaskNotices(store TaskNoticeStore, query *TaskNoticeQuery) []*TaskNotice {
	return query.Apply(store.List())
}

// TaskNoticeAdjuster is one step of the task notice calculation.
type TaskNoticeAdjuster interface {
	Describe() string
	Adjust(item *TaskNotice, value float64) float64
}

type CapTaskNoticeAdjuster struct {
	Cap float64
}

var _ TaskNoticeAdjuster = (*CapTaskNoticeAdjuster)(nil)

func (c *CapTaskNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskNoticeAdjuster) Adjust(item *TaskNotice, value float64) float64 {
	return min(value, c.Cap)
}

type TieredTaskNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskNoticeAdjuster = (*TieredTaskNoticeAdjuster)(nil)

func (ttna *TieredTaskNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttna.Bounds))
}

func (ttna *TieredTaskNoticeAdjuster) Adjust(item *TaskNotice, value float64) float64 {
	for index := range len(ttna.Bounds) {
		if value <= ttna.Bounds[index] && index < len(ttna.Rates) {
			return value * ttna.Rates[index]
		}
	}
	return value
}

type FlaggedTaskNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskNoticeAdjuster = (*FlaggedTaskNoticeAdjuster)(nil)

func (f *FlaggedTaskNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskNoticeAdjuster) Adjust(item *TaskNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleTaskNoticeAdjuster struct {
	Factors map[string]float64
}

var _ TaskNoticeAdjuster = (*TitleTaskNoticeAdjuster)(nil)

func (ttna *TitleTaskNoticeAdjuster) Describe() string {
	return "by title"
}

func (ttna *TitleTaskNoticeAdjuster) Adjust(item *TaskNotice, value float64) float64 {
	factor, ok := ttna.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TaskNoticeCapacityOffsetAdjuster struct {
	Weight float64
}

var _ TaskNoticeAdjuster = (*TaskNoticeCapacityOffsetAdjuster)(nil)

func (tncoa *TaskNoticeCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", tncoa.Weight)
}

func (tncoa *TaskNoticeCapacityOffsetAdjuster) Adjust(item *TaskNotice, value float64) float64 {
	return value + float64(item.Capacity)*tncoa.Weight
}

// TaskNoticeEngine runs the task notice steps in order and keeps a trace of each.
type TaskNoticeEngine struct {
	Steps   []TaskNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tne *TaskNoticeEngine) Evaluate(item *TaskNotice) float64 {
	current := item.WeightedVolume()
	tne.Trace = []string{}
	for _, step := range tne.Steps {
		next := step.Adjust(item, current)
		tne.Trace = append(tne.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tne.Floor, tne.Ceiling)
}

func (tne *TaskNoticeEngine) Explain() string {
	return strings.Join(tne.Trace, "\n")
}

func (tne *TaskNoticeEngine) EvaluateAll(items []*TaskNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tne.Evaluate(item)
	}
	return results
}

func DefaultTaskNoticeEngine(flagsValue *flags.Registry) *TaskNoticeEngine {
	return &TaskNoticeEngine{
		Steps: []TaskNoticeAdjuster{
			&CapTaskNoticeAdjuster{Cap: 23472.0},
			&TieredTaskNoticeAdjuster{Bounds: []float64{9133.0, 9979.0}, Rates: []float64{0.97, 1.01}},
			&FlaggedTaskNoticeAdjuster{Flags: flagsValue, Flag: "task-notice-manual", Percent: 3.5},
			&TitleTaskNoticeAdjuster{
				Factors: map[string]float64{"south": 0.71, "central": 0.92, "retail": 1.04},
			},
			&TaskNoticeCapacityOffsetAdjuster{Weight: 1.8},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 10062.4,
	}
}

// TaskNoticeView how screens and exports show a task notice.
type TaskNoticeView struct {
	Code             string
	Title            string
	CreatedAt        string
	Capacity         string
	LeadTimeDaysText string
	Attempts         string
	StatusLabel      string
}

func ToTaskNoticeView(item *TaskNotice) *TaskNoticeView {
	return &TaskNoticeView{
		Code:             text.Truncate(item.Code, 64),
		Title:            item.Title,
		CreatedAt:        strconv.Itoa(item.CreatedAt),
		Capacity:         strconv.Itoa(item.Capacity),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Attempts:         strconv.Itoa(item.Attempts),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToTaskNoticeViews(items []*TaskNotice) []*TaskNoticeView {
	views := []*TaskNoticeView{}
	for _, item := range items {
		views = append(views, ToTaskNoticeView(item))
	}
	return views
}

func SumTaskNoticeView(view *TaskNoticeView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedCapacity) + float64(parsedLeadTimeDays), nil
}

// TaskNoticeReport totals of task notices by title.
type TaskNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tnr *TaskNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tnr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tnr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tnr *TaskNoticeReport) Render() string {
	tableValue := table.NewTable(tnr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tnr.Totals)) {
		total := tnr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tnr.Totals)) {
		total := tnr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tnr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskNoticeReport(title string, items []*TaskNotice, clockValue clock.Clock) *TaskNoticeReport {
	groups := collections.GroupBy(items, func(entry *TaskNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskNotice) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskNoticeCoordinator moves task notices through their life cycle and keeps a journal of what it did.
type TaskNoticeCoordinator struct {
	Store     TaskNoticeStore
	Validator *TaskNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskNoticeEngine
}

func (tnc *TaskNoticeCoordinator) note(message string) {
	tnc.Journal = append(tnc.Journal, fmt.Sprintf("%v %v", tnc.Clock.Now(), message))
}

func (tnc *TaskNoticeCoordinator) Submit(code string) error {
	item, ok := tnc.Store.Find(code)
	if !ok {
		return fmt.Errorf("task notice %v not found", code)
	}
	if err := tnc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskNoticeStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tnc.Store.Save(item)
	tnc.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tnc *TaskNoticeCoordinator) Close(code string, reason string) error {
	item, ok := tnc.Store.Find(code)
	if !ok {
		return fmt.Errorf("task notice %v not found", code)
	}
	if item.IsTerminal() {
		tnc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskNoticeStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tnc.Store.Save(item)
	tnc.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tnc *TaskNoticeCoordinator) Score(code string) (float64, error) {
	item, ok := tnc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task notice %v not found", code)
	}
	result := tnc.Engine.Evaluate(item)
	tnc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tnc *TaskNoticeCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tnc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := tnc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tnc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskNoticeCoordinator(store TaskNoticeStore, clockValue clock.Clock, flagsValue *flags.Registry) *TaskNoticeCoordinator {
	return &TaskNoticeCoordinator{
		Store:     store,
		Validator: DefaultTaskNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskNoticeEngine(flagsValue),
	}
}

// ClassifyTaskNotice names the band a task notice score falls in.
func ClassifyTaskNotice(score float64) string {
	if score < 13.1 {
		return "high"
	}
	if score < 14.8 {
		return "minimal"
	}
	if score < 23.4 {
		return "medium"
	}
	if score < 62.5 {
		return "low"
	}
	return "watch"
}

func TaskNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
