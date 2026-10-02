package forecast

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

// AccrualThresholdStatus where a accrual threshold is in its life cycle.
type AccrualThresholdStatus string

const (
	AccrualThresholdStatusOpen     AccrualThresholdStatus = "open"
	AccrualThresholdStatusInReview AccrualThresholdStatus = "in_review"
	AccrualThresholdStatusResolved AccrualThresholdStatus = "resolved"
	AccrualThresholdStatusReopened AccrualThresholdStatus = "reopened"
	AccrualThresholdStatusArchived AccrualThresholdStatus = "archived"
)

// AccrualThreshold is a accrual threshold as the accrual team keeps it.
type AccrualThreshold struct {
	Code            string
	Title           string
	Attempts        int
	BasketSize      int
	Timezone        string
	Visible         bool
	DiscountRate    float64
	DurationMinutes int
	ReorderPoint    int
	MarginRate      float64
	PackSize        int
	Status          AccrualThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualThreshold) IsTerminal() bool {
	switch a.Status {
	case AccrualThresholdStatusArchived:
		return true
	}
	return false
}

func (a *AccrualThreshold) CanMoveTo(next AccrualThresholdStatus) bool {
	switch a.Status {
	case AccrualThresholdStatusOpen:
		switch next {
		case AccrualThresholdStatusInReview:
			return true
		}
		return false
	case AccrualThresholdStatusInReview:
		switch next {
		case AccrualThresholdStatusResolved, AccrualThresholdStatusArchived:
			return true
		}
		return false
	case AccrualThresholdStatusResolved:
		return next == AccrualThresholdStatusReopened || next == AccrualThresholdStatusArchived
	case AccrualThresholdStatusReopened:
		return next == AccrualThresholdStatusArchived
	}
	return false
}

func (a *AccrualThreshold) MoveTo(next AccrualThresholdStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual threshold %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualThreshold) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Title)
}

func (a *AccrualThreshold) NetLoad() float64 {
	return math.Round(a.MarginRate*float64(a.DurationMinutes)*100) / 100
}

func (a *AccrualThreshold) Copy() *AccrualThreshold {
	return &AccrualThreshold{
		Code:            a.Code,
		Title:           a.Title,
		Attempts:        a.Attempts,
		BasketSize:      a.BasketSize,
		Timezone:        a.Timezone,
		Visible:         a.Visible,
		DiscountRate:    a.DiscountRate,
		DurationMinutes: a.DurationMinutes,
		ReorderPoint:    a.ReorderPoint,
		MarginRate:      a.MarginRate,
		PackSize:        a.PackSize,
		Status:          a.Status,
	}
}

func (a *AccrualThreshold) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAccrualThreshold starts a accrual threshold in status open.
func NewAccrualThreshold(code string, title string) *AccrualThreshold {
	return &AccrualThreshold{
		Code:            code,
		Title:           title,
		Attempts:        0,
		BasketSize:      0,
		Timezone:        "",
		Visible:         false,
		DiscountRate:    0.0,
		DurationMinutes: 0,
		ReorderPoint:    0,
		MarginRate:      0.0,
		PackSize:        0,
		Status:          AccrualThresholdStatusOpen,
	}
}

// AccrualThresholdRule is a rule a accrual threshold must pass. Check returns its problems, or none.
type AccrualThresholdRule interface {
	Check(item *AccrualThreshold) []string
}

type AccrualThresholdTitleLengthRule struct {
	MaxLength int
}

var _ AccrualThresholdRule = (*AccrualThresholdTitleLengthRule)(nil)

func (a *AccrualThresholdTitleLengthRule) Check(item *AccrualThreshold) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualThresholdRequiredCodeRule struct {
	Message string
}

var _ AccrualThresholdRule = (*AccrualThresholdRequiredCodeRule)(nil)

func (a *AccrualThresholdRequiredCodeRule) Check(item *AccrualThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualThresholdAttemptsRangeRule struct {
	Min int
	Max int
}

var _ AccrualThresholdRule = (*AccrualThresholdAttemptsRangeRule)(nil)

func (a *AccrualThresholdAttemptsRangeRule) Check(item *AccrualThreshold) []string {
	value := item.Attempts
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualThresholdRequiredTimezoneRule struct {
	Message string
}

var _ AccrualThresholdRule = (*AccrualThresholdRequiredTimezoneRule)(nil)

func (a *AccrualThresholdRequiredTimezoneRule) Check(item *AccrualThreshold) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualThresholdDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ AccrualThresholdRule = (*AccrualThresholdDurationMinutesRangeRule)(nil)

func (a *AccrualThresholdDurationMinutesRangeRule) Check(item *AccrualThreshold) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualThresholdVisibleGuardRule struct {
	Limit int
}

var _ AccrualThresholdRule = (*AccrualThresholdVisibleGuardRule)(nil)

func (a *AccrualThresholdVisibleGuardRule) Check(item *AccrualThreshold) []string {
	if item.Visible && item.Attempts > a.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while visible", item.Attempts, a.Limit)}
	}
	return []string{}
}

// AccrualThresholdValidator runs every rule of a accrual threshold.
type AccrualThresholdValidator struct {
	Rules []AccrualThresholdRule
}

func (a *AccrualThresholdValidator) Validate(item *AccrualThreshold) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualThresholdValidator) RequireValid(item *AccrualThreshold) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualThresholdValidator) ValidateAll(items []*AccrualThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualThresholdValidator() *AccrualThresholdValidator {
	return &AccrualThresholdValidator{
		Rules: []AccrualThresholdRule{
			&AccrualThresholdTitleLengthRule{MaxLength: 80},
			&AccrualThresholdRequiredCodeRule{Message: "accrual threshold needs this field"},
			&AccrualThresholdAttemptsRangeRule{Min: 64, Max: 3600},
			&AccrualThresholdRequiredTimezoneRule{Message: "accrual threshold needs this field"},
			&AccrualThresholdDurationMinutesRangeRule{Min: 120, Max: 255},
			&AccrualThresholdVisibleGuardRule{Limit: 255},
		},
	}
}

// AccrualThresholdStore keeps accrual thresholds by code.
type AccrualThresholdStore interface {
	Find(code string) (*AccrualThreshold, bool)
	Save(item *AccrualThreshold)
	Remove(code string) bool
	List() []*AccrualThreshold
}

// MemoryAccrualThresholdStore keeps records in memory, in the order they were first saved.
type MemoryAccrualThresholdStore struct {
	Items map[string]*AccrualThreshold
	Order []string
}

var _ AccrualThresholdStore = (*MemoryAccrualThresholdStore)(nil)

func (m *MemoryAccrualThresholdStore) Find(code string) (*AccrualThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualThresholdStore) Save(item *AccrualThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualThresholdStore) Remove(code string) bool {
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

func (m *MemoryAccrualThresholdStore) List() []*AccrualThreshold {
	out := []*AccrualThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualThresholdStore() AccrualThresholdStore {
	return &MemoryAccrualThresholdStore{Items: map[string]*AccrualThreshold{}, Order: []string{}}
}

// CachedAccrualThresholdStore serves reads from a short-lived cache in front of another store.
type CachedAccrualThresholdStore struct {
	Inner  AccrualThresholdStore
	Cache  *cache.TTLCache[*AccrualThreshold]
	Hits   int
	Misses int
}

var _ AccrualThresholdStore = (*CachedAccrualThresholdStore)(nil)

func (c *CachedAccrualThresholdStore) Find(code string) (*AccrualThreshold, bool) {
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

func (c *CachedAccrualThresholdStore) Save(item *AccrualThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualThresholdStore) List() []*AccrualThreshold {
	return c.Inner.List()
}

func NewCachedAccrualThresholdStore(inner AccrualThresholdStore, ttl int, clockValue clock.Clock) AccrualThresholdStore {
	return &CachedAccrualThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualThreshold](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualThresholdQuery selects accrual thresholds. Empty fields match all.
type AccrualThresholdQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (a *AccrualThresholdQuery) Matches(item *AccrualThreshold) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Attempts < a.MinAttempts {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualThresholdQuery) Apply(items []*AccrualThreshold) []*AccrualThreshold {
	matched := collections.Filter(items, func(candidate *AccrualThreshold) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualThresholds(store AccrualThresholdStore, query *AccrualThresholdQuery) []*AccrualThreshold {
	return query.Apply(store.List())
}

// AccrualThresholdAdjuster is one step of the accrual threshold calculation.
type AccrualThresholdAdjuster interface {
	Describe() string
	Adjust(item *AccrualThreshold, value float64) float64
}

type MinimumAccrualThresholdAdjuster struct {
	Minimum float64
}

var _ AccrualThresholdAdjuster = (*MinimumAccrualThresholdAdjuster)(nil)

func (m *MinimumAccrualThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAccrualThresholdAdjuster) Adjust(item *AccrualThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAccrualThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualThresholdAdjuster = (*FlaggedAccrualThresholdAdjuster)(nil)

func (f *FlaggedAccrualThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualThresholdAdjuster) Adjust(item *AccrualThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapAccrualThresholdAdjuster struct {
	Cap float64
}

var _ AccrualThresholdAdjuster = (*CapAccrualThresholdAdjuster)(nil)

func (c *CapAccrualThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualThresholdAdjuster) Adjust(item *AccrualThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TitleAccrualThresholdAdjuster struct {
	Factors map[string]float64
}

var _ AccrualThresholdAdjuster = (*TitleAccrualThresholdAdjuster)(nil)

func (tata *TitleAccrualThresholdAdjuster) Describe() string {
	return "by title"
}

func (tata *TitleAccrualThresholdAdjuster) Adjust(item *AccrualThreshold, value float64) float64 {
	factor, ok := tata.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AccrualThresholdEngine runs the accrual threshold steps in order and keeps a trace of each.
type AccrualThresholdEngine struct {
	Steps   []AccrualThresholdAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualThresholdEngine) Evaluate(item *AccrualThreshold) float64 {
	current := item.NetLoad()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualThresholdEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualThresholdEngine) EvaluateAll(items []*AccrualThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualThresholdEngine(flagsValue *flags.Registry) *AccrualThresholdEngine {
	return &AccrualThresholdEngine{
		Steps: []AccrualThresholdAdjuster{
			&MinimumAccrualThresholdAdjuster{Minimum: 24.0},
			&FlaggedAccrualThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "accrual-threshold-fallback",
				Percent: -5.2,
			},
			&CapAccrualThresholdAdjuster{Cap: 42030.0},
			&TitleAccrualThresholdAdjuster{Factors: map[string]float64{"west": 1.24}},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 50167.7,
	}
}

// AccrualThresholdReport totals of accrual thresholds by title.
type AccrualThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualThresholdReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAccrualThresholdReport(title string, items []*AccrualThreshold, clockValue clock.Clock) *AccrualThresholdReport {
	groups := collections.GroupBy(items, func(entry *AccrualThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualThreshold) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualThresholdReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualThresholdService moves accrual thresholds through their life cycle and keeps a journal of what it
// did.
type AccrualThresholdService struct {
	Store     AccrualThresholdStore
	Validator *AccrualThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualThresholdEngine
}

func (a *AccrualThresholdService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualThresholdService) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual threshold %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualThresholdStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AccrualThresholdService) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual threshold %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualThresholdStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AccrualThresholdService) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual threshold %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualThresholdService) ReviewStale(cutoff int) int {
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

func NewAccrualThresholdService(store AccrualThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *AccrualThresholdService {
	return &AccrualThresholdService{
		Store:     store,
		Validator: DefaultAccrualThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualThresholdEngine(flagsValue),
	}
}

func MergeAccrualThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAccrualThresholdCode puts a accrual threshold code in its canonical AT- form.
func NormalizeAccrualThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AT-") {
		return clean
	}
	return fmt.Sprintf("AT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AccrualThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
