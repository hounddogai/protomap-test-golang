// Package target holds the shrink target records of storeops's shrink work, and the rules, stores, and
// calculations around them.
package target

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

// ShrinkTargetStatus where a shrink target is in its life cycle.
type ShrinkTargetStatus string

const (
	ShrinkTargetStatusPlanned    ShrinkTargetStatus = "planned"
	ShrinkTargetStatusScheduled  ShrinkTargetStatus = "scheduled"
	ShrinkTargetStatusInProgress ShrinkTargetStatus = "in_progress"
	ShrinkTargetStatusCompleted  ShrinkTargetStatus = "completed"
	ShrinkTargetStatusCancelled  ShrinkTargetStatus = "cancelled"
)

// ShrinkTarget is one shrink target, with what the planners need to act on it.
type ShrinkTarget struct {
	Code            string
	Name            string
	Maximum         float64
	Active          bool
	Currency        string
	DurationMinutes int
	WindowDays      int
	Category        string
	LeadTimeDays    int
	Title           string
	Status          ShrinkTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkTarget) IsTerminal() bool {
	switch s.Status {
	case ShrinkTargetStatusCancelled:
		return true
	}
	return false
}

func (s *ShrinkTarget) CanMoveTo(next ShrinkTargetStatus) bool {
	switch s.Status {
	case ShrinkTargetStatusPlanned:
		return next == ShrinkTargetStatusScheduled || next == ShrinkTargetStatusInProgress
	case ShrinkTargetStatusScheduled:
		return next == ShrinkTargetStatusInProgress || next == ShrinkTargetStatusCancelled
	case ShrinkTargetStatusInProgress:
		switch next {
		case ShrinkTargetStatusCompleted:
			return true
		}
		return false
	case ShrinkTargetStatusCompleted:
		switch next {
		case ShrinkTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkTarget) MoveTo(next ShrinkTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkTarget) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ShrinkTarget) NetValue() float64 {
	return math.Round((float64(s.DurationMinutes)-float64(s.WindowDays))*100) / 100
}

func (s *ShrinkTarget) Copy() *ShrinkTarget {
	return &ShrinkTarget{
		Code:            s.Code,
		Name:            s.Name,
		Maximum:         s.Maximum,
		Active:          s.Active,
		Currency:        s.Currency,
		DurationMinutes: s.DurationMinutes,
		WindowDays:      s.WindowDays,
		Category:        s.Category,
		LeadTimeDays:    s.LeadTimeDays,
		Title:           s.Title,
		Status:          s.Status,
	}
}

func (s *ShrinkTarget) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewShrinkTarget starts a shrink target in status planned.
func NewShrinkTarget(code string, name string) *ShrinkTarget {
	return &ShrinkTarget{
		Code:            code,
		Name:            name,
		Maximum:         0.0,
		Active:          false,
		Currency:        "",
		DurationMinutes: 0,
		WindowDays:      0,
		Category:        "",
		LeadTimeDays:    0,
		Title:           "",
		Status:          ShrinkTargetStatusPlanned,
	}
}

// ShrinkTargetRule is a rule a shrink target must pass. Check returns its problems, or none.
type ShrinkTargetRule interface {
	Check(item *ShrinkTarget) []string
}

type ShrinkTargetActiveGuardRule struct {
	Limit float64
}

var _ ShrinkTargetRule = (*ShrinkTargetActiveGuardRule)(nil)

func (s *ShrinkTargetActiveGuardRule) Check(item *ShrinkTarget) []string {
	if item.Active && item.Maximum > s.Limit {
		return []string{fmt.Sprintf("maximum %v exceeds %v while active", item.Maximum, s.Limit)}
	}
	return []string{}
}

type ShrinkTargetRequiredCurrencyRule struct {
	Message string
}

var _ ShrinkTargetRule = (*ShrinkTargetRequiredCurrencyRule)(nil)

func (s *ShrinkTargetRequiredCurrencyRule) Check(item *ShrinkTarget) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkTargetRequiredCodeRule struct {
	Message string
}

var _ ShrinkTargetRule = (*ShrinkTargetRequiredCodeRule)(nil)

func (s *ShrinkTargetRequiredCodeRule) Check(item *ShrinkTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkTargetCategoryLengthRule struct {
	MaxLength int
}

var _ ShrinkTargetRule = (*ShrinkTargetCategoryLengthRule)(nil)

func (s *ShrinkTargetCategoryLengthRule) Check(item *ShrinkTarget) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkTargetWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ShrinkTargetRule = (*ShrinkTargetWindowDaysRangeRule)(nil)

func (s *ShrinkTargetWindowDaysRangeRule) Check(item *ShrinkTarget) []string {
	value := item.WindowDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShrinkTargetValidator runs every rule of a shrink target.
type ShrinkTargetValidator struct {
	Rules []ShrinkTargetRule
}

func (s *ShrinkTargetValidator) Validate(item *ShrinkTarget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkTargetValidator) RequireValid(item *ShrinkTarget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkTargetValidator) ValidateAll(items []*ShrinkTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkTargetValidator() *ShrinkTargetValidator {
	return &ShrinkTargetValidator{
		Rules: []ShrinkTargetRule{
			&ShrinkTargetActiveGuardRule{Limit: 6.4},
			&ShrinkTargetRequiredCurrencyRule{Message: "shrink target needs this field"},
			&ShrinkTargetRequiredCodeRule{Message: "shrink target needs this field"},
			&ShrinkTargetCategoryLengthRule{MaxLength: 255},
			&ShrinkTargetWindowDaysRangeRule{Min: 86400, Max: 86400},
		},
	}
}

// ShrinkTargetStore keeps shrink targets by code.
type ShrinkTargetStore interface {
	Find(code string) (*ShrinkTarget, bool)
	Save(item *ShrinkTarget)
	Remove(code string) bool
	List() []*ShrinkTarget
}

// MemoryShrinkTargetStore keeps records in memory, in the order they were first saved.
type MemoryShrinkTargetStore struct {
	Items map[string]*ShrinkTarget
	Order []string
}

var _ ShrinkTargetStore = (*MemoryShrinkTargetStore)(nil)

func (m *MemoryShrinkTargetStore) Find(code string) (*ShrinkTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkTargetStore) Save(item *ShrinkTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkTargetStore) Remove(code string) bool {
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

func (m *MemoryShrinkTargetStore) List() []*ShrinkTarget {
	out := []*ShrinkTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkTargetStore() ShrinkTargetStore {
	return &MemoryShrinkTargetStore{Items: map[string]*ShrinkTarget{}, Order: []string{}}
}

// CachedShrinkTargetStore serves reads from a short-lived cache in front of another store.
type CachedShrinkTargetStore struct {
	Inner  ShrinkTargetStore
	Cache  *cache.TTLCache[*ShrinkTarget]
	Hits   int
	Misses int
}

var _ ShrinkTargetStore = (*CachedShrinkTargetStore)(nil)

func (c *CachedShrinkTargetStore) Find(code string) (*ShrinkTarget, bool) {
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

func (c *CachedShrinkTargetStore) Save(item *ShrinkTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkTargetStore) List() []*ShrinkTarget {
	return c.Inner.List()
}

func NewCachedShrinkTargetStore(inner ShrinkTargetStore, ttl int, clockValue clock.Clock) ShrinkTargetStore {
	return &CachedShrinkTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkTarget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkTargetQuery selects shrink targets. Empty fields match all.
type ShrinkTargetQuery struct {
	Category   string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (s *ShrinkTargetQuery) Matches(item *ShrinkTarget) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Maximum < s.MinMaximum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkTargetQuery) Apply(items []*ShrinkTarget) []*ShrinkTarget {
	matched := collections.Filter(items, func(candidate *ShrinkTarget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkTargets(store ShrinkTargetStore, query *ShrinkTargetQuery) []*ShrinkTarget {
	return query.Apply(store.List())
}

// ShrinkTargetAdjuster is one step of the shrink target calculation.
type ShrinkTargetAdjuster interface {
	Describe() string
	Adjust(item *ShrinkTarget, value float64) float64
}

type RoundingShrinkTargetAdjuster struct {
	Step float64
}

var _ ShrinkTargetAdjuster = (*RoundingShrinkTargetAdjuster)(nil)

func (r *RoundingShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkTargetAdjuster) Adjust(item *ShrinkTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredShrinkTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkTargetAdjuster = (*TieredShrinkTargetAdjuster)(nil)

func (tsta *TieredShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsta.Bounds))
}

func (tsta *TieredShrinkTargetAdjuster) Adjust(item *ShrinkTarget, value float64) float64 {
	for index := range len(tsta.Bounds) {
		if value <= tsta.Bounds[index] && index < len(tsta.Rates) {
			return value * tsta.Rates[index]
		}
	}
	return value
}

type PercentShrinkTargetAdjuster struct {
	Percent float64
}

var _ ShrinkTargetAdjuster = (*PercentShrinkTargetAdjuster)(nil)

func (p *PercentShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkTargetAdjuster) Adjust(item *ShrinkTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedShrinkTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkTargetAdjuster = (*FlaggedShrinkTargetAdjuster)(nil)

func (f *FlaggedShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkTargetAdjuster) Adjust(item *ShrinkTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CategoryShrinkTargetAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkTargetAdjuster = (*CategoryShrinkTargetAdjuster)(nil)

func (c *CategoryShrinkTargetAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryShrinkTargetAdjuster) Adjust(item *ShrinkTarget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShrinkTargetEngine runs the shrink target steps in order and keeps a trace of each.
type ShrinkTargetEngine struct {
	Steps   []ShrinkTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkTargetEngine) Compute(item *ShrinkTarget) float64 {
	current := item.NetValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkTargetEngine) EvaluateAll(items []*ShrinkTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShrinkTargetEngine(flagsValue *flags.Registry) *ShrinkTargetEngine {
	return &ShrinkTargetEngine{
		Steps: []ShrinkTargetAdjuster{
			&RoundingShrinkTargetAdjuster{Step: 1.0},
			&TieredShrinkTargetAdjuster{Bounds: []float64{476.0, 2006.0}, Rates: []float64{1.02, 0.9}},
			&PercentShrinkTargetAdjuster{Percent: 10.7},
			&FlaggedShrinkTargetAdjuster{Flags: flagsValue, Flag: "shrink-target-primary", Percent: 5.9},
			&CategoryShrinkTargetAdjuster{Factors: map[string]float64{"central": 1.23, "online": 0.88}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 43101.0,
	}
}

// ShrinkTargetView how screens and exports show a shrink target.
type ShrinkTargetView struct {
	Code                string
	Name                string
	MaximumText         string
	Active              string
	CurrencyText        string
	DurationMinutesText string
	WindowDays          string
	Category            string
	LeadTimeDays        string
	Title               string
	StatusLabel         string
}

func ToShrinkTargetView(item *ShrinkTarget) *ShrinkTargetView {
	return &ShrinkTargetView{
		Code:                text.Truncate(item.Code, 80),
		Name:                item.Name,
		MaximumText:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Active:              fmt.Sprintf("%v", item.Active),
		CurrencyText:        text.Truncate(item.Currency, 40),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		WindowDays:          strconv.Itoa(item.WindowDays),
		Category:            text.Truncate(item.Category, 80),
		LeadTimeDays:        strconv.Itoa(item.LeadTimeDays),
		Title:               text.Truncate(item.Title, 80),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkTargetViews(items []*ShrinkTarget) []*ShrinkTargetView {
	views := []*ShrinkTargetView{}
	for _, item := range items {
		views = append(views, ToShrinkTargetView(item))
	}
	return views
}

func SumShrinkTargetView(view *ShrinkTargetView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedMaximum + float64(parsedDurationMinutes) + float64(parsedWindowDays), nil
}

// ShrinkTargetReport totals of shrink targets by category.
type ShrinkTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkTargetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShrinkTargetReport(title string, items []*ShrinkTarget, clockValue clock.Clock) *ShrinkTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &ShrinkTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyShrinkTarget names the band a shrink target score falls in.
func ClassifyShrinkTarget(score float64) string {
	if score < 35.3 {
		return "high"
	}
	if score < 38.9 {
		return "critical"
	}
	if score < 43.6 {
		return "elevated"
	}
	if score < 88.9 {
		return "watch"
	}
	return "low"
}

func ShrinkTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
