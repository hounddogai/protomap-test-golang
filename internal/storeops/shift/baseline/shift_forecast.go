package baseline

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

// ShiftForecastStatus where a shift forecast is in its life cycle.
type ShiftForecastStatus string

const (
	ShiftForecastStatusProposed  ShiftForecastStatus = "proposed"
	ShiftForecastStatusApproved  ShiftForecastStatus = "approved"
	ShiftForecastStatusRejected  ShiftForecastStatus = "rejected"
	ShiftForecastStatusWithdrawn ShiftForecastStatus = "withdrawn"
)

// ShiftForecast is a shift forecast as the shift team keeps it.
type ShiftForecast struct {
	Code            string
	Name            string
	BatchSize       int
	Priority        int
	DurationMinutes int
	CreatedAt       int
	Status          ShiftForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftForecast) IsTerminal() bool {
	switch s.Status {
	case ShiftForecastStatusWithdrawn:
		return true
	}
	return false
}

func (s *ShiftForecast) CanMoveTo(next ShiftForecastStatus) bool {
	switch s.Status {
	case ShiftForecastStatusProposed:
		switch next {
		case ShiftForecastStatusApproved:
			return true
		}
		return false
	case ShiftForecastStatusApproved:
		return next == ShiftForecastStatusRejected || next == ShiftForecastStatusWithdrawn
	case ShiftForecastStatusRejected:
		return next == ShiftForecastStatusWithdrawn
	}
	return false
}

func (s *ShiftForecast) MoveTo(next ShiftForecastStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift forecast %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftForecast) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ShiftForecast) AdjustedValue() float64 {
	return math.Round((float64(s.BatchSize)-float64(s.DurationMinutes))*100) / 100
}

func (s *ShiftForecast) Copy() *ShiftForecast {
	return &ShiftForecast{
		Code:            s.Code,
		Name:            s.Name,
		BatchSize:       s.BatchSize,
		Priority:        s.Priority,
		DurationMinutes: s.DurationMinutes,
		CreatedAt:       s.CreatedAt,
		Status:          s.Status,
	}
}

func (s *ShiftForecast) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftForecast starts a shift forecast in status proposed.
func NewShiftForecast(code string, name string) *ShiftForecast {
	return &ShiftForecast{
		Code:            code,
		Name:            name,
		BatchSize:       0,
		Priority:        0,
		DurationMinutes: 0,
		CreatedAt:       0,
		Status:          ShiftForecastStatusProposed,
	}
}

// ShiftForecastRule is a rule a shift forecast must pass. Check returns its problems, or none.
type ShiftForecastRule interface {
	Check(item *ShiftForecast) []string
}

type ShiftForecastCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ShiftForecastRule = (*ShiftForecastCreatedAtRangeRule)(nil)

func (s *ShiftForecastCreatedAtRangeRule) Check(item *ShiftForecast) []string {
	value := item.CreatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftForecastRequiredCodeRule struct {
	Message string
}

var _ ShiftForecastRule = (*ShiftForecastRequiredCodeRule)(nil)

func (s *ShiftForecastRequiredCodeRule) Check(item *ShiftForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftForecastPriorityRangeRule struct {
	Min int
	Max int
}

var _ ShiftForecastRule = (*ShiftForecastPriorityRangeRule)(nil)

func (s *ShiftForecastPriorityRangeRule) Check(item *ShiftForecast) []string {
	value := item.Priority
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftForecastCodeLengthRule struct {
	MaxLength int
}

var _ ShiftForecastRule = (*ShiftForecastCodeLengthRule)(nil)

func (s *ShiftForecastCodeLengthRule) Check(item *ShiftForecast) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftForecastValidator runs every rule of a shift forecast.
type ShiftForecastValidator struct {
	Rules []ShiftForecastRule
}

func (s *ShiftForecastValidator) Validate(item *ShiftForecast) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftForecastValidator) RequireValid(item *ShiftForecast) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftForecastValidator) ValidateAll(items []*ShiftForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftForecastValidator() *ShiftForecastValidator {
	return &ShiftForecastValidator{
		Rules: []ShiftForecastRule{
			&ShiftForecastCreatedAtRangeRule{Min: 120, Max: 255},
			&ShiftForecastRequiredCodeRule{Message: "shift forecast needs a value"},
			&ShiftForecastPriorityRangeRule{Min: 80, Max: 86400},
			&ShiftForecastCodeLengthRule{MaxLength: 32},
		},
	}
}

// ShiftForecastStore keeps shift forecasts by code.
type ShiftForecastStore interface {
	Find(code string) (*ShiftForecast, bool)
	Save(item *ShiftForecast)
	Remove(code string) bool
	List() []*ShiftForecast
}

// MemoryShiftForecastStore keeps records in memory, in the order they were first saved.
type MemoryShiftForecastStore struct {
	Items map[string]*ShiftForecast
	Order []string
}

var _ ShiftForecastStore = (*MemoryShiftForecastStore)(nil)

func (m *MemoryShiftForecastStore) Find(code string) (*ShiftForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftForecastStore) Save(item *ShiftForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftForecastStore) Remove(code string) bool {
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

func (m *MemoryShiftForecastStore) List() []*ShiftForecast {
	out := []*ShiftForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftForecastStore() ShiftForecastStore {
	return &MemoryShiftForecastStore{Items: map[string]*ShiftForecast{}, Order: []string{}}
}

// CachedShiftForecastStore serves reads from a short-lived cache in front of another store.
type CachedShiftForecastStore struct {
	Inner  ShiftForecastStore
	Cache  *cache.TTLCache[*ShiftForecast]
	Hits   int
	Misses int
}

var _ ShiftForecastStore = (*CachedShiftForecastStore)(nil)

func (c *CachedShiftForecastStore) Find(code string) (*ShiftForecast, bool) {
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

func (c *CachedShiftForecastStore) Save(item *ShiftForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftForecastStore) List() []*ShiftForecast {
	return c.Inner.List()
}

func NewCachedShiftForecastStore(inner ShiftForecastStore, ttl int, clockValue clock.Clock) ShiftForecastStore {
	return &CachedShiftForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftForecast](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftForecastQuery selects shift forecasts. Empty fields match all.
type ShiftForecastQuery struct {
	Name        string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *ShiftForecastQuery) Matches(item *ShiftForecast) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftForecastQuery) Apply(items []*ShiftForecast) []*ShiftForecast {
	matched := collections.Filter(items, func(candidate *ShiftForecast) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftForecasts(store ShiftForecastStore, query *ShiftForecastQuery) []*ShiftForecast {
	return query.Apply(store.List())
}

// ShiftForecastStep is one step of the shift forecast calculation.
type ShiftForecastStep interface {
	Describe() string
	Adjust(item *ShiftForecast, value float64) float64
}

type CapShiftForecastAdjuster struct {
	Cap float64
}

var _ ShiftForecastStep = (*CapShiftForecastAdjuster)(nil)

func (c *CapShiftForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftForecastAdjuster) Adjust(item *ShiftForecast, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumShiftForecastAdjuster struct {
	Minimum float64
}

var _ ShiftForecastStep = (*MinimumShiftForecastAdjuster)(nil)

func (m *MinimumShiftForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftForecastAdjuster) Adjust(item *ShiftForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ShiftForecastDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ ShiftForecastStep = (*ShiftForecastDurationMinutesOffsetAdjuster)(nil)

func (s *ShiftForecastDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", s.Weight)
}

func (s *ShiftForecastDurationMinutesOffsetAdjuster) Adjust(item *ShiftForecast, value float64) float64 {
	return value + float64(item.DurationMinutes)*s.Weight
}

type FlaggedShiftForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftForecastStep = (*FlaggedShiftForecastAdjuster)(nil)

func (f *FlaggedShiftForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftForecastAdjuster) Adjust(item *ShiftForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ShiftForecastEngine runs the shift forecast steps in order and keeps a trace of each.
type ShiftForecastEngine struct {
	Steps   []ShiftForecastStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftForecastEngine) Evaluate(item *ShiftForecast) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftForecastEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftForecastEngine) EvaluateAll(items []*ShiftForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShiftForecastEngine(flagsValue *flags.Registry) *ShiftForecastEngine {
	return &ShiftForecastEngine{
		Steps: []ShiftForecastStep{
			&CapShiftForecastAdjuster{Cap: 25525.0},
			&MinimumShiftForecastAdjuster{Minimum: 2.6},
			&ShiftForecastDurationMinutesOffsetAdjuster{Weight: 0.01},
			&FlaggedShiftForecastAdjuster{Flags: flagsValue, Flag: "shift-forecast-global", Percent: -2.1},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 44622.3,
	}
}

// ShiftForecastView how screens and exports show a shift forecast.
type ShiftForecastView struct {
	CodeText        string
	Name            string
	BatchSizeText   string
	PriorityText    string
	DurationMinutes string
	CreatedAt       string
	StatusLabel     string
}

func ToShiftForecastView(item *ShiftForecast) *ShiftForecastView {
	return &ShiftForecastView{
		CodeText:        item.Code,
		Name:            item.Name,
		BatchSizeText:   strconv.Itoa(item.BatchSize),
		PriorityText:    strconv.Itoa(item.Priority),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		CreatedAt:       strconv.Itoa(item.CreatedAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToShiftForecastViews(items []*ShiftForecast) []*ShiftForecastView {
	views := []*ShiftForecastView{}
	for _, item := range items {
		views = append(views, ToShiftForecastView(item))
	}
	return views
}

func SumShiftForecastView(view *ShiftForecastView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedPriority) + float64(parsedDurationMinutes), nil
}

// ShiftForecastReport totals of shift forecasts by name.
type ShiftForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftForecastReport) Render() string {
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

func BuildShiftForecastReport(title string, items []*ShiftForecast, clockValue clock.Clock) *ShiftForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ShiftForecastReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftForecastService moves shift forecasts through their life cycle and keeps a journal of what it did.
type ShiftForecastService struct {
	Store     ShiftForecastStore
	Validator *ShiftForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftForecastEngine
}

func (s *ShiftForecastService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftForecastService) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift forecast %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftForecastStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *ShiftForecastService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift forecast %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftForecastStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *ShiftForecastService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift forecast %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftForecastService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewShiftForecastService(store ShiftForecastStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShiftForecastService {
	return &ShiftForecastService{
		Store:     store,
		Validator: DefaultShiftForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftForecastEngine(flagsValue),
	}
}

func ShiftForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyShiftForecast names the band a shift forecast score falls in.
func ClassifyShiftForecast(score float64) string {
	if score < 73.0 {
		return "medium"
	}
	if score < 92.9 {
		return "low"
	}
	return "ok"
}

func MergeShiftForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShiftForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
