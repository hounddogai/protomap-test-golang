package quota

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskBundleStatus where a task bundle is in its life cycle.
type TaskBundleStatus string

const (
	TaskBundleStatusProposed  TaskBundleStatus = "proposed"
	TaskBundleStatusApproved  TaskBundleStatus = "approved"
	TaskBundleStatusRejected  TaskBundleStatus = "rejected"
	TaskBundleStatusWithdrawn TaskBundleStatus = "withdrawn"
)

// TaskBundle is the record of a task bundle and its current status.
type TaskBundle struct {
	Code       string
	Title      string
	Notes      string
	WindowDays int
	Discount   float64
	Maximum    float64
	Minimum    float64
	Status     TaskBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tb *TaskBundle) IsTerminal() bool {
	switch tb.Status {
	case TaskBundleStatusWithdrawn:
		return true
	}
	return false
}

func (tb *TaskBundle) CanMoveTo(next TaskBundleStatus) bool {
	switch tb.Status {
	case TaskBundleStatusProposed:
		return next == TaskBundleStatusWithdrawn
	case TaskBundleStatusApproved:
		switch next {
		case TaskBundleStatusRejected, TaskBundleStatusWithdrawn:
			return true
		}
		return false
	case TaskBundleStatusRejected:
		switch next {
		case TaskBundleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (tb *TaskBundle) MoveTo(next TaskBundleStatus) error {
	if !tb.CanMoveTo(next) {
		return fmt.Errorf("task bundle %v cannot move from %v to %v", tb.Code, tb.Status, next)
	}
	tb.Status = next
	return nil
}

func (tb *TaskBundle) Label() string {
	return fmt.Sprintf("%v: %v", tb.Code, tb.Title)
}

func (tb *TaskBundle) AdjustedExposure() float64 {
	return math.Round((tb.Minimum-float64(tb.WindowDays))*100) / 100
}

func (tb *TaskBundle) Copy() *TaskBundle {
	return &TaskBundle{
		Code:       tb.Code,
		Title:      tb.Title,
		Notes:      tb.Notes,
		WindowDays: tb.WindowDays,
		Discount:   tb.Discount,
		Maximum:    tb.Maximum,
		Minimum:    tb.Minimum,
		Status:     tb.Status,
	}
}

func (tb *TaskBundle) GroupKey() string {
	return text.Normalize(tb.Title)
}

// NewTaskBundle starts a task bundle in status proposed.
func NewTaskBundle(code string, title string) *TaskBundle {
	return &TaskBundle{
		Code:       code,
		Title:      title,
		Notes:      "",
		WindowDays: 0,
		Discount:   0.0,
		Maximum:    0.0,
		Minimum:    0.0,
		Status:     TaskBundleStatusProposed,
	}
}

// TaskBundleRule is a rule a task bundle must pass. Check returns its problems, or none.
type TaskBundleRule interface {
	Check(item *TaskBundle) []string
}

type TaskBundleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ TaskBundleRule = (*TaskBundleDiscountRangeRule)(nil)

func (tbdrr *TaskBundleDiscountRangeRule) Check(item *TaskBundle) []string {
	value := item.Discount
	problems := []string{}
	if value < tbdrr.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, tbdrr.Min))
	}
	if value > tbdrr.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, tbdrr.Max))
	}
	return problems
}

type TaskBundleRequiredTitleRule struct {
	Message string
}

var _ TaskBundleRule = (*TaskBundleRequiredTitleRule)(nil)

func (tbrtr *TaskBundleRequiredTitleRule) Check(item *TaskBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tbrtr.Message}
	}
	return []string{}
}

type TaskBundleCodeLengthRule struct {
	MaxLength int
}

var _ TaskBundleRule = (*TaskBundleCodeLengthRule)(nil)

func (tbclr *TaskBundleCodeLengthRule) Check(item *TaskBundle) []string {
	size := len(item.Code)
	if size > tbclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tbclr.MaxLength)}
	}
	return []string{}
}

type TaskBundleTitleLengthRule struct {
	MaxLength int
}

var _ TaskBundleRule = (*TaskBundleTitleLengthRule)(nil)

func (tbtlr *TaskBundleTitleLengthRule) Check(item *TaskBundle) []string {
	size := len(item.Title)
	if size > tbtlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tbtlr.MaxLength)}
	}
	return []string{}
}

// TaskBundleValidator runs every rule of a task bundle.
type TaskBundleValidator struct {
	Rules []TaskBundleRule
}

func (tbv *TaskBundleValidator) Validate(item *TaskBundle) []string {
	problems := []string{}
	for _, rule := range tbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tbv *TaskBundleValidator) RequireValid(item *TaskBundle) error {
	problems := tbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tbv *TaskBundleValidator) ValidateAll(items []*TaskBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskBundleValidator() *TaskBundleValidator {
	return &TaskBundleValidator{
		Rules: []TaskBundleRule{
			&TaskBundleDiscountRangeRule{Min: 5.7, Max: 4586.9},
			&TaskBundleRequiredTitleRule{Message: "task bundle needs a value"},
			&TaskBundleCodeLengthRule{MaxLength: 1000},
			&TaskBundleTitleLengthRule{MaxLength: 3600},
		},
	}
}

// TaskBundleStore keeps task bundles by code.
type TaskBundleStore interface {
	Find(code string) (*TaskBundle, bool)
	Save(item *TaskBundle)
	Remove(code string) bool
	List() []*TaskBundle
}

// MemoryTaskBundleStore keeps records in memory, in the order they were first saved.
type MemoryTaskBundleStore struct {
	Items map[string]*TaskBundle
	Order []string
}

var _ TaskBundleStore = (*MemoryTaskBundleStore)(nil)

func (m *MemoryTaskBundleStore) Find(code string) (*TaskBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskBundleStore) Save(item *TaskBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskBundleStore) Remove(code string) bool {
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

func (m *MemoryTaskBundleStore) List() []*TaskBundle {
	out := []*TaskBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskBundleStore() TaskBundleStore {
	return &MemoryTaskBundleStore{Items: map[string]*TaskBundle{}, Order: []string{}}
}

// CachedTaskBundleStore serves reads from a short-lived cache in front of another store.
type CachedTaskBundleStore struct {
	Inner  TaskBundleStore
	Cache  *cache.TTLCache[*TaskBundle]
	Hits   int
	Misses int
}

var _ TaskBundleStore = (*CachedTaskBundleStore)(nil)

func (c *CachedTaskBundleStore) Find(code string) (*TaskBundle, bool) {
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

func (c *CachedTaskBundleStore) Save(item *TaskBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskBundleStore) List() []*TaskBundle {
	return c.Inner.List()
}

func NewCachedTaskBundleStore(inner TaskBundleStore, ttl int, clockValue clock.Clock) TaskBundleStore {
	return &CachedTaskBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskBundleQuery selects task bundles. Empty fields match all.
type TaskBundleQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (tbq *TaskBundleQuery) Matches(item *TaskBundle) bool {
	if tbq.Title != "" && text.Normalize(item.Title) != text.Normalize(tbq.Title) {
		return false
	}
	if item.WindowDays < tbq.MinWindowDays {
		return false
	}
	if len(tbq.Statuses) > 0 && !slices.Contains(tbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tbq *TaskBundleQuery) Apply(items []*TaskBundle) []*TaskBundle {
	matched := collections.Filter(items, func(candidate *TaskBundle) bool { return tbq.Matches(candidate) })
	if tbq.Limit > 0 && len(matched) > tbq.Limit {
		return collections.Take(matched, tbq.Limit)
	}
	return matched
}

func FindTaskBundles(store TaskBundleStore, query *TaskBundleQuery) []*TaskBundle {
	return query.Apply(store.List())
}

// TaskBundleModifier is one step of the task bundle calculation.
type TaskBundleModifier interface {
	Describe() string
	Adjust(item *TaskBundle, value float64) float64
}

type TitleTaskBundleAdjuster struct {
	Factors map[string]float64
}

var _ TaskBundleModifier = (*TitleTaskBundleAdjuster)(nil)

func (ttba *TitleTaskBundleAdjuster) Describe() string {
	return "by title"
}

func (ttba *TitleTaskBundleAdjuster) Adjust(item *TaskBundle, value float64) float64 {
	factor, ok := ttba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTaskBundleAdjuster struct {
	Percent float64
}

var _ TaskBundleModifier = (*PercentTaskBundleAdjuster)(nil)

func (p *PercentTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskBundleAdjuster) Adjust(item *TaskBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumTaskBundleAdjuster struct {
	Minimum float64
}

var _ TaskBundleModifier = (*MinimumTaskBundleAdjuster)(nil)

func (m *MinimumTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskBundleAdjuster) Adjust(item *TaskBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedTaskBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskBundleModifier = (*FlaggedTaskBundleAdjuster)(nil)

func (f *FlaggedTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskBundleAdjuster) Adjust(item *TaskBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TaskBundleMinimumOffsetAdjuster struct {
	Weight float64
}

var _ TaskBundleModifier = (*TaskBundleMinimumOffsetAdjuster)(nil)

func (tbmoa *TaskBundleMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", tbmoa.Weight)
}

func (tbmoa *TaskBundleMinimumOffsetAdjuster) Adjust(item *TaskBundle, value float64) float64 {
	return value + item.Minimum*tbmoa.Weight
}

// TaskBundleEngine runs the task bundle steps in order and keeps a trace of each.
type TaskBundleEngine struct {
	Steps   []TaskBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tbe *TaskBundleEngine) Evaluate(item *TaskBundle) float64 {
	current := item.AdjustedExposure()
	tbe.Trace = []string{}
	for index := range len(tbe.Steps) {
		step := tbe.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tbe.Trace = append(tbe.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tbe.Floor {
		return tbe.Floor
	}
	if current > tbe.Ceiling {
		return tbe.Ceiling
	}
	return current
}

func (tbe *TaskBundleEngine) Explain() string {
	return strings.Join(tbe.Trace, "\n")
}

func (tbe *TaskBundleEngine) EvaluateAll(items []*TaskBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tbe.Evaluate(item)
	}
	return results
}

func DefaultTaskBundleEngine(flagsValue *flags.Registry) *TaskBundleEngine {
	return &TaskBundleEngine{
		Steps: []TaskBundleModifier{
			&TitleTaskBundleAdjuster{Factors: map[string]float64{"central": 1.0}},
			&PercentTaskBundleAdjuster{Percent: 17.5},
			&MinimumTaskBundleAdjuster{Minimum: 18.3},
			&FlaggedTaskBundleAdjuster{Flags: flagsValue, Flag: "task-bundle-pending", Percent: 7.4},
			&TaskBundleMinimumOffsetAdjuster{Weight: 1.57},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 35963.2,
	}
}

// TaskBundleView how screens and exports show a task bundle.
type TaskBundleView struct {
	Code         string
	TitleText    string
	Notes        string
	WindowDays   string
	DiscountText string
	MaximumText  string
	Minimum      string
	StatusLabel  string
}

func ToTaskBundleView(item *TaskBundle) *TaskBundleView {
	return &TaskBundleView{
		Code:         item.Code,
		TitleText:    item.Title,
		Notes:        item.Notes,
		WindowDays:   strconv.Itoa(item.WindowDays),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTaskBundleViews(items []*TaskBundle) []*TaskBundleView {
	views := []*TaskBundleView{}
	for _, item := range items {
		views = append(views, ToTaskBundleView(item))
	}
	return views
}

func SumTaskBundleView(view *TaskBundleView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedWindowDays) + parsedDiscount + parsedMaximum, nil
}

// TaskBundleWorkflow moves task bundles through their life cycle and keeps a journal of what it did.
type TaskBundleWorkflow struct {
	Store     TaskBundleStore
	Validator *TaskBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskBundleEngine
}

func (tbw *TaskBundleWorkflow) note(message string) {
	tbw.Journal = append(tbw.Journal, fmt.Sprintf("%v %v", tbw.Clock.Now(), message))
}

func (tbw *TaskBundleWorkflow) Open(code string) error {
	item, ok := tbw.Store.Find(code)
	if !ok {
		return fmt.Errorf("task bundle %v not found", code)
	}
	if err := tbw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskBundleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tbw.Store.Save(item)
	tbw.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (tbw *TaskBundleWorkflow) Close(code string, reason string) error {
	item, ok := tbw.Store.Find(code)
	if !ok {
		return fmt.Errorf("task bundle %v not found", code)
	}
	if item.IsTerminal() {
		tbw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskBundleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tbw.Store.Save(item)
	tbw.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (tbw *TaskBundleWorkflow) Score(code string) (float64, error) {
	item, ok := tbw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task bundle %v not found", code)
	}
	result := tbw.Engine.Evaluate(item)
	tbw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tbw *TaskBundleWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range tbw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tbw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tbw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskBundleWorkflow(store TaskBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *TaskBundleWorkflow {
	return &TaskBundleWorkflow{
		Store:     store,
		Validator: DefaultTaskBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskBundleEngine(flagsValue),
	}
}

func TaskBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func TaskBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
