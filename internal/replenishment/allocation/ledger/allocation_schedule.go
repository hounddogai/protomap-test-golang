package ledger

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

// AllocationScheduleStatus where a allocation schedule is in its life cycle.
type AllocationScheduleStatus string

const (
	AllocationScheduleStatusIdle     AllocationScheduleStatus = "idle"
	AllocationScheduleStatusWarming  AllocationScheduleStatus = "warming"
	AllocationScheduleStatusReady    AllocationScheduleStatus = "ready"
	AllocationScheduleStatusDraining AllocationScheduleStatus = "draining"
	AllocationScheduleStatusStopped  AllocationScheduleStatus = "stopped"
)

// AllocationSchedule is one allocation schedule, with what the planners need to act on it.
type AllocationSchedule struct {
	Code       string
	Title      string
	Source     string
	Rate       float64
	Amount     float64
	BatchSize  int
	Score      float64
	FloorValue float64
	Attempts   int
	Status     AllocationScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationSchedule) IsTerminal() bool {
	switch a.Status {
	case AllocationScheduleStatusStopped:
		return true
	}
	return false
}

func (a *AllocationSchedule) CanMoveTo(next AllocationScheduleStatus) bool {
	switch a.Status {
	case AllocationScheduleStatusIdle:
		switch next {
		case AllocationScheduleStatusDraining:
			return true
		}
		return false
	case AllocationScheduleStatusWarming:
		switch next {
		case AllocationScheduleStatusDraining, AllocationScheduleStatusStopped:
			return true
		}
		return false
	case AllocationScheduleStatusReady:
		return next == AllocationScheduleStatusDraining || next == AllocationScheduleStatusStopped
	case AllocationScheduleStatusDraining:
		switch next {
		case AllocationScheduleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationSchedule) MoveTo(next AllocationScheduleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation schedule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationSchedule) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Title)
}

func (a *AllocationSchedule) AdjustedValue() float64 {
	return math.Round((a.Rate-float64(a.Attempts))*100) / 100
}

func (a *AllocationSchedule) Copy() *AllocationSchedule {
	return &AllocationSchedule{
		Code:       a.Code,
		Title:      a.Title,
		Source:     a.Source,
		Rate:       a.Rate,
		Amount:     a.Amount,
		BatchSize:  a.BatchSize,
		Score:      a.Score,
		FloorValue: a.FloorValue,
		Attempts:   a.Attempts,
		Status:     a.Status,
	}
}

func (a *AllocationSchedule) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAllocationSchedule starts a allocation schedule in status idle.
func NewAllocationSchedule(code string, title string) *AllocationSchedule {
	return &AllocationSchedule{
		Code:       code,
		Title:      title,
		Source:     "",
		Rate:       0.0,
		Amount:     0.0,
		BatchSize:  0,
		Score:      0.0,
		FloorValue: 0.0,
		Attempts:   0,
		Status:     AllocationScheduleStatusIdle,
	}
}

// AllocationScheduleRule is a rule a allocation schedule must pass. Check returns its problems, or none.
type AllocationScheduleRule interface {
	Check(item *AllocationSchedule) []string
}

type AllocationScheduleAllowedSourceRule struct {
	Allowed []string
}

var _ AllocationScheduleRule = (*AllocationScheduleAllowedSourceRule)(nil)

func (a *AllocationScheduleAllowedSourceRule) Check(item *AllocationSchedule) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is duplicated", item.Source)}
	}
	return []string{}
}

type AllocationScheduleTitleLengthRule struct {
	MaxLength int
}

var _ AllocationScheduleRule = (*AllocationScheduleTitleLengthRule)(nil)

func (a *AllocationScheduleTitleLengthRule) Check(item *AllocationSchedule) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationScheduleCodePrefixRule struct {
	Prefix string
}

var _ AllocationScheduleRule = (*AllocationScheduleCodePrefixRule)(nil)

func (a *AllocationScheduleCodePrefixRule) Check(item *AllocationSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationScheduleCodeLengthRule struct {
	MaxLength int
}

var _ AllocationScheduleRule = (*AllocationScheduleCodeLengthRule)(nil)

func (a *AllocationScheduleCodeLengthRule) Check(item *AllocationSchedule) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationScheduleValidator runs every rule of a allocation schedule.
type AllocationScheduleValidator struct {
	Rules []AllocationScheduleRule
}

func (a *AllocationScheduleValidator) Validate(item *AllocationSchedule) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationScheduleValidator) RequireValid(item *AllocationSchedule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationScheduleValidator) ValidateAll(items []*AllocationSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationScheduleValidator() *AllocationScheduleValidator {
	return &AllocationScheduleValidator{
		Rules: []AllocationScheduleRule{
			&AllocationScheduleAllowedSourceRule{Allowed: []string{"manual", "tiered"}},
			&AllocationScheduleTitleLengthRule{MaxLength: 3600},
			&AllocationScheduleCodePrefixRule{Prefix: "ACM"},
			&AllocationScheduleCodeLengthRule{MaxLength: 64},
		},
	}
}

// AllocationScheduleStore keeps allocation schedules by code.
type AllocationScheduleStore interface {
	Find(code string) (*AllocationSchedule, bool)
	Save(item *AllocationSchedule)
	Remove(code string) bool
	List() []*AllocationSchedule
}

// MemoryAllocationScheduleStore keeps records in memory, in the order they were first saved.
type MemoryAllocationScheduleStore struct {
	Items map[string]*AllocationSchedule
	Order []string
}

var _ AllocationScheduleStore = (*MemoryAllocationScheduleStore)(nil)

func (m *MemoryAllocationScheduleStore) Find(code string) (*AllocationSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationScheduleStore) Save(item *AllocationSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationScheduleStore) Remove(code string) bool {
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

func (m *MemoryAllocationScheduleStore) List() []*AllocationSchedule {
	out := []*AllocationSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationScheduleStore() AllocationScheduleStore {
	return &MemoryAllocationScheduleStore{Items: map[string]*AllocationSchedule{}, Order: []string{}}
}

// CachedAllocationScheduleStore serves reads from a short-lived cache in front of another store.
type CachedAllocationScheduleStore struct {
	Inner  AllocationScheduleStore
	Cache  *cache.TTLCache[*AllocationSchedule]
	Hits   int
	Misses int
}

var _ AllocationScheduleStore = (*CachedAllocationScheduleStore)(nil)

func (c *CachedAllocationScheduleStore) Find(code string) (*AllocationSchedule, bool) {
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

func (c *CachedAllocationScheduleStore) Save(item *AllocationSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationScheduleStore) List() []*AllocationSchedule {
	return c.Inner.List()
}

func NewCachedAllocationScheduleStore(inner AllocationScheduleStore, ttl int, clockValue clock.Clock) AllocationScheduleStore {
	return &CachedAllocationScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationScheduleQuery selects allocation schedules. Empty fields match all.
type AllocationScheduleQuery struct {
	Source       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (a *AllocationScheduleQuery) Matches(item *AllocationSchedule) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.BatchSize < a.MinBatchSize {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationScheduleQuery) Apply(items []*AllocationSchedule) []*AllocationSchedule {
	matched := collections.Filter(items, func(candidate *AllocationSchedule) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationSchedules(store AllocationScheduleStore, query *AllocationScheduleQuery) []*AllocationSchedule {
	return query.Apply(store.List())
}

// AllocationScheduleAdjuster is one step of the allocation schedule calculation.
type AllocationScheduleAdjuster interface {
	Describe() string
	Adjust(item *AllocationSchedule, value float64) float64
}

type AllocationScheduleFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ AllocationScheduleAdjuster = (*AllocationScheduleFloorValueOffsetAdjuster)(nil)

func (a *AllocationScheduleFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", a.Weight)
}

func (a *AllocationScheduleFloorValueOffsetAdjuster) Adjust(item *AllocationSchedule, value float64) float64 {
	return value + item.FloorValue*a.Weight
}

type FlaggedAllocationScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationScheduleAdjuster = (*FlaggedAllocationScheduleAdjuster)(nil)

func (f *FlaggedAllocationScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationScheduleAdjuster) Adjust(item *AllocationSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAllocationScheduleAdjuster struct {
	Step float64
}

var _ AllocationScheduleAdjuster = (*RoundingAllocationScheduleAdjuster)(nil)

func (r *RoundingAllocationScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationScheduleAdjuster) Adjust(item *AllocationSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SourceAllocationScheduleAdjuster struct {
	Factors map[string]float64
}

var _ AllocationScheduleAdjuster = (*SourceAllocationScheduleAdjuster)(nil)

func (s *SourceAllocationScheduleAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAllocationScheduleAdjuster) Adjust(item *AllocationSchedule, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAllocationScheduleAdjuster struct {
	Percent float64
}

var _ AllocationScheduleAdjuster = (*PercentAllocationScheduleAdjuster)(nil)

func (p *PercentAllocationScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationScheduleAdjuster) Adjust(item *AllocationSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AllocationScheduleEngine runs the allocation schedule steps in order and keeps a trace of each.
type AllocationScheduleEngine struct {
	Steps   []AllocationScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationScheduleEngine) Compute(item *AllocationSchedule) float64 {
	current := item.AdjustedValue()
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

func (a *AllocationScheduleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationScheduleEngine) EvaluateAll(items []*AllocationSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAllocationScheduleEngine(flagsValue *flags.Registry) *AllocationScheduleEngine {
	return &AllocationScheduleEngine{
		Steps: []AllocationScheduleAdjuster{
			&AllocationScheduleFloorValueOffsetAdjuster{Weight: 0.92},
			&FlaggedAllocationScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-schedule-legacy",
				Percent: 5.6,
			},
			&RoundingAllocationScheduleAdjuster{Step: 0.25},
			&SourceAllocationScheduleAdjuster{Factors: map[string]float64{"online": 1.24, "east": 1.01}},
			&PercentAllocationScheduleAdjuster{Percent: 15.5},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 39530.7,
	}
}

// AllocationScheduleView how screens and exports show a allocation schedule.
type AllocationScheduleView struct {
	Code           string
	Title          string
	Source         string
	Rate           string
	Amount         string
	BatchSize      string
	Score          string
	FloorValueText string
	Attempts       string
	StatusLabel    string
}

func ToAllocationScheduleView(item *AllocationSchedule) *AllocationScheduleView {
	return &AllocationScheduleView{
		Code:           item.Code,
		Title:          text.Truncate(item.Title, 120),
		Source:         item.Source,
		Rate:           strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		BatchSize:      strconv.Itoa(item.BatchSize),
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Attempts:       strconv.Itoa(item.Attempts),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationScheduleViews(items []*AllocationSchedule) []*AllocationScheduleView {
	views := []*AllocationScheduleView{}
	for _, item := range items {
		views = append(views, ToAllocationScheduleView(item))
	}
	return views
}

func SumAllocationScheduleView(view *AllocationScheduleView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedRate + parsedAmount + float64(parsedBatchSize), nil
}

// AllocationScheduleReport totals of allocation schedules by source.
type AllocationScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationScheduleReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"source", "count", "total", "share"})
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

func BuildAllocationScheduleReport(title string, items []*AllocationSchedule, clockValue clock.Clock) *AllocationScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &AllocationScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeAllocationScheduleCode puts a allocation schedule code in its canonical AS- form.
func NormalizeAllocationScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AS-") {
		return clean
	}
	return fmt.Sprintf("AS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAllocationSchedule runs the default retry policy against a probe that succeeds late.
func ProbeAllocationSchedule() int {
	policy := retry.DefaultPolicy("allocation-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
