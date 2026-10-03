package manifest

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

// ShrinkScheduleStatus where a shrink schedule is in its life cycle.
type ShrinkScheduleStatus string

const (
	ShrinkScheduleStatusNew     ShrinkScheduleStatus = "new"
	ShrinkScheduleStatusQueued  ShrinkScheduleStatus = "queued"
	ShrinkScheduleStatusRunning ShrinkScheduleStatus = "running"
	ShrinkScheduleStatusDone    ShrinkScheduleStatus = "done"
	ShrinkScheduleStatusFailed  ShrinkScheduleStatus = "failed"
)

// ShrinkSchedule is one shrink schedule, with what the planners need to act on it.
type ShrinkSchedule struct {
	Code            string
	Name            string
	UnitPrice       float64
	DurationMinutes int
	Summary         string
	BasketSize      int
	Status          ShrinkScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkSchedule) IsTerminal() bool {
	switch s.Status {
	case ShrinkScheduleStatusFailed:
		return true
	}
	return false
}

func (s *ShrinkSchedule) CanMoveTo(next ShrinkScheduleStatus) bool {
	switch s.Status {
	case ShrinkScheduleStatusNew:
		switch next {
		case ShrinkScheduleStatusRunning, ShrinkScheduleStatusFailed:
			return true
		}
		return false
	case ShrinkScheduleStatusQueued:
		return next == ShrinkScheduleStatusDone || next == ShrinkScheduleStatusFailed
	case ShrinkScheduleStatusRunning:
		switch next {
		case ShrinkScheduleStatusFailed:
			return true
		}
		return false
	case ShrinkScheduleStatusDone:
		return next == ShrinkScheduleStatusFailed
	}
	return false
}

func (s *ShrinkSchedule) MoveTo(next ShrinkScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkSchedule) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ShrinkSchedule) AdjustedValue() float64 {
	return math.Round((float64(s.BasketSize)+s.UnitPrice)*100) / 100
}

func (s *ShrinkSchedule) Copy() *ShrinkSchedule {
	return &ShrinkSchedule{
		Code:            s.Code,
		Name:            s.Name,
		UnitPrice:       s.UnitPrice,
		DurationMinutes: s.DurationMinutes,
		Summary:         s.Summary,
		BasketSize:      s.BasketSize,
		Status:          s.Status,
	}
}

func (s *ShrinkSchedule) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkSchedule starts a shrink schedule in status new.
func NewShrinkSchedule(code string, name string) *ShrinkSchedule {
	return &ShrinkSchedule{
		Code:            code,
		Name:            name,
		UnitPrice:       0.0,
		DurationMinutes: 0,
		Summary:         "",
		BasketSize:      0,
		Status:          ShrinkScheduleStatusNew,
	}
}

// ShrinkScheduleRule is a rule a shrink schedule must pass. Check returns its problems, or none.
type ShrinkScheduleRule interface {
	Check(item *ShrinkSchedule) []string
}

type ShrinkScheduleRequiredCodeRule struct {
	Message string
}

var _ ShrinkScheduleRule = (*ShrinkScheduleRequiredCodeRule)(nil)

func (s *ShrinkScheduleRequiredCodeRule) Check(item *ShrinkSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkScheduleDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ ShrinkScheduleRule = (*ShrinkScheduleDurationMinutesRangeRule)(nil)

func (s *ShrinkScheduleDurationMinutesRangeRule) Check(item *ShrinkSchedule) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkScheduleAllowedSummaryRule struct {
	Allowed []string
}

var _ ShrinkScheduleRule = (*ShrinkScheduleAllowedSummaryRule)(nil)

func (s *ShrinkScheduleAllowedSummaryRule) Check(item *ShrinkSchedule) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is duplicated", item.Summary)}
	}
	return []string{}
}

type ShrinkScheduleRequiredNameRule struct {
	Message string
}

var _ ShrinkScheduleRule = (*ShrinkScheduleRequiredNameRule)(nil)

func (s *ShrinkScheduleRequiredNameRule) Check(item *ShrinkSchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShrinkScheduleValidator runs every rule of a shrink schedule.
type ShrinkScheduleValidator struct {
	Rules []ShrinkScheduleRule
}

func (s *ShrinkScheduleValidator) Validate(item *ShrinkSchedule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkScheduleValidator) RequireValid(item *ShrinkSchedule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkScheduleValidator) ValidateAll(items []*ShrinkSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkScheduleValidator() *ShrinkScheduleValidator {
	return &ShrinkScheduleValidator{
		Rules: []ShrinkScheduleRule{
			&ShrinkScheduleRequiredCodeRule{Message: "shrink schedule needs a value"},
			&ShrinkScheduleDurationMinutesRangeRule{Min: 120, Max: 86400},
			&ShrinkScheduleAllowedSummaryRule{Allowed: []string{"scheduled"}},
			&ShrinkScheduleRequiredNameRule{Message: "shrink schedule needs this field"},
		},
	}
}

// ShrinkScheduleStore keeps shrink schedules by code.
type ShrinkScheduleStore interface {
	Find(code string) (*ShrinkSchedule, bool)
	Save(item *ShrinkSchedule)
	Remove(code string) bool
	List() []*ShrinkSchedule
}

// MemoryShrinkScheduleStore keeps records in memory, in the order they were first saved.
type MemoryShrinkScheduleStore struct {
	Items map[string]*ShrinkSchedule
	Order []string
}

var _ ShrinkScheduleStore = (*MemoryShrinkScheduleStore)(nil)

func (m *MemoryShrinkScheduleStore) Find(code string) (*ShrinkSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkScheduleStore) Save(item *ShrinkSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkScheduleStore) Remove(code string) bool {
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

func (m *MemoryShrinkScheduleStore) List() []*ShrinkSchedule {
	out := []*ShrinkSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkScheduleStore() ShrinkScheduleStore {
	return &MemoryShrinkScheduleStore{Items: map[string]*ShrinkSchedule{}, Order: []string{}}
}

// CachedShrinkScheduleStore serves reads from a short-lived cache in front of another store.
type CachedShrinkScheduleStore struct {
	Inner  ShrinkScheduleStore
	Cache  *cache.TTLCache[*ShrinkSchedule]
	Hits   int
	Misses int
}

var _ ShrinkScheduleStore = (*CachedShrinkScheduleStore)(nil)

func (c *CachedShrinkScheduleStore) Find(code string) (*ShrinkSchedule, bool) {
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

func (c *CachedShrinkScheduleStore) Save(item *ShrinkSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkScheduleStore) List() []*ShrinkSchedule {
	return c.Inner.List()
}

func NewCachedShrinkScheduleStore(inner ShrinkScheduleStore, ttl int, clockValue clock.Clock) ShrinkScheduleStore {
	return &CachedShrinkScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkScheduleQuery selects shrink schedules. Empty fields match all.
type ShrinkScheduleQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *ShrinkScheduleQuery) Matches(item *ShrinkSchedule) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkScheduleQuery) Apply(items []*ShrinkSchedule) []*ShrinkSchedule {
	matched := collections.Filter(items, func(candidate *ShrinkSchedule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkSchedules(store ShrinkScheduleStore, query *ShrinkScheduleQuery) []*ShrinkSchedule {
	return query.Apply(store.List())
}

// ShrinkScheduleFactor is one step of the shrink schedule calculation.
type ShrinkScheduleFactor interface {
	Describe() string
	Adjust(item *ShrinkSchedule, value float64) float64
}

type ShrinkScheduleBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ ShrinkScheduleFactor = (*ShrinkScheduleBasketSizeOffsetAdjuster)(nil)

func (s *ShrinkScheduleBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", s.Weight)
}

func (s *ShrinkScheduleBasketSizeOffsetAdjuster) Adjust(item *ShrinkSchedule, value float64) float64 {
	return value + float64(item.BasketSize)*s.Weight
}

type CapShrinkScheduleAdjuster struct {
	Cap float64
}

var _ ShrinkScheduleFactor = (*CapShrinkScheduleAdjuster)(nil)

func (c *CapShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkScheduleAdjuster) Adjust(item *ShrinkSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredShrinkScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkScheduleFactor = (*TieredShrinkScheduleAdjuster)(nil)

func (tssa *TieredShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredShrinkScheduleAdjuster) Adjust(item *ShrinkSchedule, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type MinimumShrinkScheduleAdjuster struct {
	Minimum float64
}

var _ ShrinkScheduleFactor = (*MinimumShrinkScheduleAdjuster)(nil)

func (m *MinimumShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShrinkScheduleAdjuster) Adjust(item *ShrinkSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingShrinkScheduleAdjuster struct {
	Step float64
}

var _ ShrinkScheduleFactor = (*RoundingShrinkScheduleAdjuster)(nil)

func (r *RoundingShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkScheduleAdjuster) Adjust(item *ShrinkSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentShrinkScheduleAdjuster struct {
	Percent float64
}

var _ ShrinkScheduleFactor = (*PercentShrinkScheduleAdjuster)(nil)

func (p *PercentShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkScheduleAdjuster) Adjust(item *ShrinkSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ShrinkScheduleEngine runs the shrink schedule steps in order and keeps a trace of each.
type ShrinkScheduleEngine struct {
	Steps   []ShrinkScheduleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkScheduleEngine) Run(item *ShrinkSchedule) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShrinkScheduleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkScheduleEngine) EvaluateAll(items []*ShrinkSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShrinkScheduleEngine() *ShrinkScheduleEngine {
	return &ShrinkScheduleEngine{
		Steps: []ShrinkScheduleFactor{
			&ShrinkScheduleBasketSizeOffsetAdjuster{Weight: 1.46},
			&CapShrinkScheduleAdjuster{Cap: 14191.0},
			&TieredShrinkScheduleAdjuster{
				Bounds: []float64{174.0, 669.0, 4520.0},
				Rates:  []float64{0.93, 0.86, 0.89},
			},
			&MinimumShrinkScheduleAdjuster{Minimum: 6.4},
			&RoundingShrinkScheduleAdjuster{Step: 5.0},
			&PercentShrinkScheduleAdjuster{Percent: -16.5},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 18252.5,
	}
}

// ShrinkScheduleView how screens and exports show a shrink schedule.
type ShrinkScheduleView struct {
	Code                string
	Name                string
	UnitPrice           string
	DurationMinutesText string
	SummaryText         string
	BasketSizeText      string
	StatusLabel         string
}

func ToShrinkScheduleView(item *ShrinkSchedule) *ShrinkScheduleView {
	return &ShrinkScheduleView{
		Code:                item.Code,
		Name:                text.Truncate(item.Name, 120),
		UnitPrice:           strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		SummaryText:         item.Summary,
		BasketSizeText:      strconv.Itoa(item.BasketSize),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkScheduleViews(items []*ShrinkSchedule) []*ShrinkScheduleView {
	views := []*ShrinkScheduleView{}
	for _, item := range items {
		views = append(views, ToShrinkScheduleView(item))
	}
	return views
}

func SumShrinkScheduleView(view *ShrinkScheduleView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedUnitPrice + float64(parsedDurationMinutes) + float64(parsedBasketSize), nil
}

// ShrinkScheduleReport totals of shrink schedules by name.
type ShrinkScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkScheduleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildShrinkScheduleReport(title string, items []*ShrinkSchedule, clockValue clock.Clock) *ShrinkScheduleReport {
	groups := collections.GroupBy(items, func(entry *ShrinkSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkSchedule) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkScheduleManager moves shrink schedules through their life cycle and keeps a journal of what it did.
type ShrinkScheduleManager struct {
	Store     ShrinkScheduleStore
	Validator *ShrinkScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkScheduleEngine
}

func (s *ShrinkScheduleManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkScheduleManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink schedule %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkScheduleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ShrinkScheduleManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink schedule %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkScheduleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ShrinkScheduleManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink schedule %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkScheduleManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewShrinkScheduleManager(store ShrinkScheduleStore, clockValue clock.Clock) *ShrinkScheduleManager {
	return &ShrinkScheduleManager{
		Store:     store,
		Validator: DefaultShrinkScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkScheduleEngine(),
	}
}

func MergeShrinkScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyShrinkSchedule names the band a shrink schedule score falls in.
func ClassifyShrinkSchedule(score float64) string {
	if score < 11.9 {
		return "medium"
	}
	if score < 18.6 {
		return "critical"
	}
	return "minimal"
}

// ProbeShrinkSchedule runs the default retry policy against a probe that succeeds late.
func ProbeShrinkSchedule() int {
	policy := retry.DefaultPolicy("shrink-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ShrinkScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
