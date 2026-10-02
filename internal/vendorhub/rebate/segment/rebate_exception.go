package segment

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

// RebateExceptionStatus where a rebate exception is in its life cycle.
type RebateExceptionStatus string

const (
	RebateExceptionStatusPlanned    RebateExceptionStatus = "planned"
	RebateExceptionStatusScheduled  RebateExceptionStatus = "scheduled"
	RebateExceptionStatusInProgress RebateExceptionStatus = "in_progress"
	RebateExceptionStatusCompleted  RebateExceptionStatus = "completed"
	RebateExceptionStatusCancelled  RebateExceptionStatus = "cancelled"
)

// RebateException is a rebate exception. Its code is unique within a tenant.
type RebateException struct {
	Code         string
	Title        string
	Maximum      float64
	LeadTimeDays int
	Revision     int
	Limit        int
	WindowDays   int
	Budget       float64
	Status       RebateExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateException) IsTerminal() bool {
	switch r.Status {
	case RebateExceptionStatusCancelled:
		return true
	}
	return false
}

func (r *RebateException) CanMoveTo(next RebateExceptionStatus) bool {
	switch r.Status {
	case RebateExceptionStatusPlanned:
		switch next {
		case RebateExceptionStatusScheduled, RebateExceptionStatusCompleted:
			return true
		}
		return false
	case RebateExceptionStatusScheduled:
		switch next {
		case RebateExceptionStatusCompleted, RebateExceptionStatusCancelled:
			return true
		}
		return false
	case RebateExceptionStatusInProgress:
		return next == RebateExceptionStatusCompleted || next == RebateExceptionStatusCancelled
	case RebateExceptionStatusCompleted:
		switch next {
		case RebateExceptionStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RebateException) MoveTo(next RebateExceptionStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate exception %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RebateException) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RebateException) ProjectedValue() float64 {
	return math.Round((r.Maximum+float64(r.WindowDays))*100) / 100
}

func (r *RebateException) Copy() *RebateException {
	return &RebateException{
		Code:         r.Code,
		Title:        r.Title,
		Maximum:      r.Maximum,
		LeadTimeDays: r.LeadTimeDays,
		Revision:     r.Revision,
		Limit:        r.Limit,
		WindowDays:   r.WindowDays,
		Budget:       r.Budget,
		Status:       r.Status,
	}
}

func (r *RebateException) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateException starts a rebate exception in status planned.
func NewRebateException(code string, title string) *RebateException {
	return &RebateException{
		Code:         code,
		Title:        title,
		Maximum:      0.0,
		LeadTimeDays: 0,
		Revision:     0,
		Limit:        0,
		WindowDays:   0,
		Budget:       0.0,
		Status:       RebateExceptionStatusPlanned,
	}
}

// RebateExceptionRule is a rule a rebate exception must pass. Check returns its problems, or none.
type RebateExceptionRule interface {
	Check(item *RebateException) []string
}

type RebateExceptionCodeLengthRule struct {
	MaxLength int
}

var _ RebateExceptionRule = (*RebateExceptionCodeLengthRule)(nil)

func (r *RebateExceptionCodeLengthRule) Check(item *RebateException) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateExceptionRevisionRangeRule struct {
	Min int
	Max int
}

var _ RebateExceptionRule = (*RebateExceptionRevisionRangeRule)(nil)

func (r *RebateExceptionRevisionRangeRule) Check(item *RebateException) []string {
	value := item.Revision
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, r.Max))
	}
	return problems
}

type RebateExceptionRequiredCodeRule struct {
	Message string
}

var _ RebateExceptionRule = (*RebateExceptionRequiredCodeRule)(nil)

func (r *RebateExceptionRequiredCodeRule) Check(item *RebateException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateExceptionLimitRangeRule struct {
	Min int
	Max int
}

var _ RebateExceptionRule = (*RebateExceptionLimitRangeRule)(nil)

func (r *RebateExceptionLimitRangeRule) Check(item *RebateException) []string {
	value := item.Limit
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, r.Max))
	}
	return problems
}

// RebateExceptionValidator runs every rule of a rebate exception.
type RebateExceptionValidator struct {
	Rules []RebateExceptionRule
}

func (r *RebateExceptionValidator) Validate(item *RebateException) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateExceptionValidator) RequireValid(item *RebateException) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateExceptionValidator) ValidateAll(items []*RebateException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateExceptionValidator() *RebateExceptionValidator {
	return &RebateExceptionValidator{
		Rules: []RebateExceptionRule{
			&RebateExceptionCodeLengthRule{MaxLength: 1000},
			&RebateExceptionRevisionRangeRule{Min: 16, Max: 32},
			&RebateExceptionRequiredCodeRule{Message: "rebate exception needs this field"},
			&RebateExceptionLimitRangeRule{Min: 32, Max: 64},
		},
	}
}

// RebateExceptionStore keeps rebate exceptions by code.
type RebateExceptionStore interface {
	Find(code string) (*RebateException, bool)
	Save(item *RebateException)
	Remove(code string) bool
	List() []*RebateException
}

// MemoryRebateExceptionStore keeps records in memory, in the order they were first saved.
type MemoryRebateExceptionStore struct {
	Items map[string]*RebateException
	Order []string
}

var _ RebateExceptionStore = (*MemoryRebateExceptionStore)(nil)

func (m *MemoryRebateExceptionStore) Find(code string) (*RebateException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateExceptionStore) Save(item *RebateException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateExceptionStore) Remove(code string) bool {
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

func (m *MemoryRebateExceptionStore) List() []*RebateException {
	out := []*RebateException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateExceptionStore() RebateExceptionStore {
	return &MemoryRebateExceptionStore{Items: map[string]*RebateException{}, Order: []string{}}
}

// CachedRebateExceptionStore serves reads from a short-lived cache in front of another store.
type CachedRebateExceptionStore struct {
	Inner  RebateExceptionStore
	Cache  *cache.TTLCache[*RebateException]
	Hits   int
	Misses int
}

var _ RebateExceptionStore = (*CachedRebateExceptionStore)(nil)

func (c *CachedRebateExceptionStore) Find(code string) (*RebateException, bool) {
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

func (c *CachedRebateExceptionStore) Save(item *RebateException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateExceptionStore) List() []*RebateException {
	return c.Inner.List()
}

func NewCachedRebateExceptionStore(inner RebateExceptionStore, ttl int, clockValue clock.Clock) RebateExceptionStore {
	return &CachedRebateExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateExceptionQuery selects rebate exceptions. Empty fields match all.
type RebateExceptionQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (r *RebateExceptionQuery) Matches(item *RebateException) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Budget < r.MinBudget {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateExceptionQuery) Apply(items []*RebateException) []*RebateException {
	matched := collections.Filter(items, func(candidate *RebateException) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateExceptions(store RebateExceptionStore, query *RebateExceptionQuery) []*RebateException {
	return query.Apply(store.List())
}

// RebateExceptionFactor is one step of the rebate exception calculation.
type RebateExceptionFactor interface {
	Describe() string
	Adjust(item *RebateException, value float64) float64
}

type FlaggedRebateExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateExceptionFactor = (*FlaggedRebateExceptionAdjuster)(nil)

func (f *FlaggedRebateExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateExceptionAdjuster) Adjust(item *RebateException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRebateExceptionAdjuster struct {
	Cap float64
}

var _ RebateExceptionFactor = (*CapRebateExceptionAdjuster)(nil)

func (c *CapRebateExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateExceptionAdjuster) Adjust(item *RebateException, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRebateExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateExceptionFactor = (*TieredRebateExceptionAdjuster)(nil)

func (trea *TieredRebateExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trea.Bounds))
}

func (trea *TieredRebateExceptionAdjuster) Adjust(item *RebateException, value float64) float64 {
	for index := range len(trea.Bounds) {
		if value <= trea.Bounds[index] && index < len(trea.Rates) {
			return value * trea.Rates[index]
		}
	}
	return value
}

type TitleRebateExceptionAdjuster struct {
	Factors map[string]float64
}

var _ RebateExceptionFactor = (*TitleRebateExceptionAdjuster)(nil)

func (trea *TitleRebateExceptionAdjuster) Describe() string {
	return "by title"
}

func (trea *TitleRebateExceptionAdjuster) Adjust(item *RebateException, value float64) float64 {
	factor, ok := trea.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RebateExceptionEngine runs the rebate exception steps in order and keeps a trace of each.
type RebateExceptionEngine struct {
	Steps   []RebateExceptionFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateExceptionEngine) Run(item *RebateException) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateExceptionEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateExceptionEngine) EvaluateAll(items []*RebateException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateExceptionEngine(flagsValue *flags.Registry) *RebateExceptionEngine {
	return &RebateExceptionEngine{
		Steps: []RebateExceptionFactor{
			&FlaggedRebateExceptionAdjuster{Flags: flagsValue, Flag: "rebate-exception-weighted", Percent: 4.0},
			&CapRebateExceptionAdjuster{Cap: 44950.0},
			&TieredRebateExceptionAdjuster{Bounds: []float64{5274.0, 8152.0}, Rates: []float64{1.18, 0.9}},
			&TitleRebateExceptionAdjuster{Factors: map[string]float64{"south": 1.11}},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 22259.6,
	}
}

// RebateExceptionView how screens and exports show a rebate exception.
type RebateExceptionView struct {
	CodeText         string
	TitleText        string
	MaximumText      string
	LeadTimeDaysText string
	Revision         string
	LimitText        string
	WindowDays       string
	Budget           string
	StatusLabel      string
}

func ToRebateExceptionView(item *RebateException) *RebateExceptionView {
	return &RebateExceptionView{
		CodeText:         item.Code,
		TitleText:        text.Truncate(item.Title, 64),
		MaximumText:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Revision:         strconv.Itoa(item.Revision),
		LimitText:        strconv.Itoa(item.Limit),
		WindowDays:       strconv.Itoa(item.WindowDays),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRebateExceptionViews(items []*RebateException) []*RebateExceptionView {
	views := []*RebateExceptionView{}
	for _, item := range items {
		views = append(views, ToRebateExceptionView(item))
	}
	return views
}

func SumRebateExceptionView(view *RebateExceptionView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedMaximum + float64(parsedLeadTimeDays) + float64(parsedRevision), nil
}

// RebateExceptionReport totals of rebate exceptions by title.
type RebateExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateExceptionReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateExceptionReport(title string, items []*RebateException, clockValue clock.Clock) *RebateExceptionReport {
	groups := collections.GroupBy(items, func(entry *RebateException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateException) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateExceptionWorkflow moves rebate exceptions through their life cycle and keeps a journal of what it
// did.
type RebateExceptionWorkflow struct {
	Store     RebateExceptionStore
	Validator *RebateExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateExceptionEngine
}

func (r *RebateExceptionWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateExceptionWorkflow) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate exception %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateExceptionStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RebateExceptionWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate exception %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateExceptionStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RebateExceptionWorkflow) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate exception %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateExceptionWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRebateExceptionWorkflow(store RebateExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateExceptionWorkflow {
	return &RebateExceptionWorkflow{
		Store:     store,
		Validator: DefaultRebateExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateExceptionEngine(flagsValue),
	}
}

// NormalizeRebateExceptionCode puts a rebate exception code in its canonical RE- form.
func NormalizeRebateExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RE-") {
		return clean
	}
	return fmt.Sprintf("RE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
