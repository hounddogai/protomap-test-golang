package assignment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualClearanceScheduleStatus where a manual clearance schedule is in its life cycle.
type ManualClearanceScheduleStatus string

const (
	ManualClearanceScheduleStatusCreated   ManualClearanceScheduleStatus = "created"
	ManualClearanceScheduleStatusValidated ManualClearanceScheduleStatus = "validated"
	ManualClearanceScheduleStatusPublished ManualClearanceScheduleStatus = "published"
	ManualClearanceScheduleStatusRetired   ManualClearanceScheduleStatus = "retired"
)

// ManualClearanceSchedule is one manual clearance schedule, with what the planners need to act on it.
type ManualClearanceSchedule struct {
	Code      string
	Name      string
	Amount    float64
	EndsAt    int
	GraceDays int
	Locale    string
	Discount  float64
	Status    ManualClearanceScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualClearanceSchedule) IsTerminal() bool {
	switch m.Status {
	case ManualClearanceScheduleStatusRetired:
		return true
	}
	return false
}

func (m *ManualClearanceSchedule) CanMoveTo(next ManualClearanceScheduleStatus) bool {
	switch m.Status {
	case ManualClearanceScheduleStatusCreated:
		return next == ManualClearanceScheduleStatusPublished
	case ManualClearanceScheduleStatusValidated:
		switch next {
		case ManualClearanceScheduleStatusRetired:
			return true
		}
		return false
	case ManualClearanceScheduleStatusPublished:
		switch next {
		case ManualClearanceScheduleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (m *ManualClearanceSchedule) MoveTo(next ManualClearanceScheduleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual clearance schedule %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.EndsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualClearanceSchedule) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Name)
}

func (m *ManualClearanceSchedule) NetValue() float64 {
	return math.Round((float64(m.EndsAt)+m.Discount)*100) / 100
}

func (m *ManualClearanceSchedule) Copy() *ManualClearanceSchedule {
	return &ManualClearanceSchedule{
		Code:      m.Code,
		Name:      m.Name,
		Amount:    m.Amount,
		EndsAt:    m.EndsAt,
		GraceDays: m.GraceDays,
		Locale:    m.Locale,
		Discount:  m.Discount,
		Status:    m.Status,
	}
}

func (m *ManualClearanceSchedule) GroupKey() string {
	return text.Normalize(m.Locale)
}

// NewManualClearanceSchedule starts a manual clearance schedule in status created.
func NewManualClearanceSchedule(code string, name string) *ManualClearanceSchedule {
	return &ManualClearanceSchedule{
		Code:      code,
		Name:      name,
		Amount:    0.0,
		EndsAt:    0,
		GraceDays: 0,
		Locale:    "",
		Discount:  0.0,
		Status:    ManualClearanceScheduleStatusCreated,
	}
}

// ManualClearanceScheduleRule is a rule a manual clearance schedule must pass. Check returns its problems, or
// none.
type ManualClearanceScheduleRule interface {
	Check(item *ManualClearanceSchedule) []string
}

type ManualClearanceScheduleNameLengthRule struct {
	MaxLength int
}

var _ ManualClearanceScheduleRule = (*ManualClearanceScheduleNameLengthRule)(nil)

func (m *ManualClearanceScheduleNameLengthRule) Check(item *ManualClearanceSchedule) []string {
	size := len(item.Name)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualClearanceScheduleEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ManualClearanceScheduleRule = (*ManualClearanceScheduleEndsAtRangeRule)(nil)

func (m *ManualClearanceScheduleEndsAtRangeRule) Check(item *ManualClearanceSchedule) []string {
	value := item.EndsAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualClearanceScheduleCodePrefixRule struct {
	Prefix string
}

var _ ManualClearanceScheduleRule = (*ManualClearanceScheduleCodePrefixRule)(nil)

func (m *ManualClearanceScheduleCodePrefixRule) Check(item *ManualClearanceSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

// ManualClearanceScheduleValidator runs every rule of a manual clearance schedule.
type ManualClearanceScheduleValidator struct {
	Rules []ManualClearanceScheduleRule
}

func (m *ManualClearanceScheduleValidator) Validate(item *ManualClearanceSchedule) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualClearanceScheduleValidator) RequireValid(item *ManualClearanceSchedule) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualClearanceScheduleValidator) ValidateAll(items []*ManualClearanceSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualClearanceScheduleValidator() *ManualClearanceScheduleValidator {
	return &ManualClearanceScheduleValidator{
		Rules: []ManualClearanceScheduleRule{
			&ManualClearanceScheduleNameLengthRule{MaxLength: 80},
			&ManualClearanceScheduleEndsAtRangeRule{Min: 32, Max: 80},
			&ManualClearanceScheduleCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ManualClearanceScheduleStore keeps manual clearance schedules by code.
type ManualClearanceScheduleStore interface {
	Find(code string) (*ManualClearanceSchedule, bool)
	Save(item *ManualClearanceSchedule)
	Remove(code string) bool
	List() []*ManualClearanceSchedule
}

// MemoryManualClearanceScheduleStore keeps records in memory, in the order they were first saved.
type MemoryManualClearanceScheduleStore struct {
	Items map[string]*ManualClearanceSchedule
	Order []string
}

var _ ManualClearanceScheduleStore = (*MemoryManualClearanceScheduleStore)(nil)

func (m *MemoryManualClearanceScheduleStore) Find(code string) (*ManualClearanceSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualClearanceScheduleStore) Save(item *ManualClearanceSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualClearanceScheduleStore) Remove(code string) bool {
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

func (m *MemoryManualClearanceScheduleStore) List() []*ManualClearanceSchedule {
	out := []*ManualClearanceSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualClearanceScheduleStore() ManualClearanceScheduleStore {
	return &MemoryManualClearanceScheduleStore{Items: map[string]*ManualClearanceSchedule{}, Order: []string{}}
}

// CachedManualClearanceScheduleStore serves reads from a short-lived cache in front of another store.
type CachedManualClearanceScheduleStore struct {
	Inner  ManualClearanceScheduleStore
	Cache  *cache.TTLCache[*ManualClearanceSchedule]
	Hits   int
	Misses int
}

var _ ManualClearanceScheduleStore = (*CachedManualClearanceScheduleStore)(nil)

func (c *CachedManualClearanceScheduleStore) Find(code string) (*ManualClearanceSchedule, bool) {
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

func (c *CachedManualClearanceScheduleStore) Save(item *ManualClearanceSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualClearanceScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualClearanceScheduleStore) List() []*ManualClearanceSchedule {
	return c.Inner.List()
}

func NewCachedManualClearanceScheduleStore(inner ManualClearanceScheduleStore, ttl int, clockValue clock.Clock) ManualClearanceScheduleStore {
	return &CachedManualClearanceScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualClearanceSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualClearanceScheduleQuery selects manual clearance schedules. Empty fields match all.
type ManualClearanceScheduleQuery struct {
	Locale    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (m *ManualClearanceScheduleQuery) Matches(item *ManualClearanceSchedule) bool {
	if m.Locale != "" && text.Normalize(item.Locale) != text.Normalize(m.Locale) {
		return false
	}
	if item.EndsAt < m.MinEndsAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualClearanceScheduleQuery) Apply(items []*ManualClearanceSchedule) []*ManualClearanceSchedule {
	matched := collections.Filter(items, func(candidate *ManualClearanceSchedule) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualClearanceSchedules(store ManualClearanceScheduleStore, query *ManualClearanceScheduleQuery) []*ManualClearanceSchedule {
	return query.Apply(store.List())
}

// ManualClearanceScheduleStep is one step of the manual clearance schedule calculation.
type ManualClearanceScheduleStep interface {
	Describe() string
	Adjust(item *ManualClearanceSchedule, value float64) float64
}

type RoundingManualClearanceScheduleAdjuster struct {
	Step float64
}

var _ ManualClearanceScheduleStep = (*RoundingManualClearanceScheduleAdjuster)(nil)

func (r *RoundingManualClearanceScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualClearanceScheduleAdjuster) Adjust(item *ManualClearanceSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LocaleManualClearanceScheduleAdjuster struct {
	Factors map[string]float64
}

var _ ManualClearanceScheduleStep = (*LocaleManualClearanceScheduleAdjuster)(nil)

func (l *LocaleManualClearanceScheduleAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleManualClearanceScheduleAdjuster) Adjust(item *ManualClearanceSchedule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredManualClearanceScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualClearanceScheduleStep = (*TieredManualClearanceScheduleAdjuster)(nil)

func (tmcsa *TieredManualClearanceScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmcsa.Bounds))
}

func (tmcsa *TieredManualClearanceScheduleAdjuster) Adjust(item *ManualClearanceSchedule, value float64) float64 {
	for index := range len(tmcsa.Bounds) {
		if value <= tmcsa.Bounds[index] && index < len(tmcsa.Rates) {
			return value * tmcsa.Rates[index]
		}
	}
	return value
}

type FlaggedManualClearanceScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualClearanceScheduleStep = (*FlaggedManualClearanceScheduleAdjuster)(nil)

func (f *FlaggedManualClearanceScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualClearanceScheduleAdjuster) Adjust(item *ManualClearanceSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ManualClearanceScheduleEngine runs the manual clearance schedule steps in order and keeps a trace of each.
type ManualClearanceScheduleEngine struct {
	Steps   []ManualClearanceScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualClearanceScheduleEngine) Run(item *ManualClearanceSchedule) float64 {
	current := item.NetValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualClearanceScheduleEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualClearanceScheduleEngine) EvaluateAll(items []*ManualClearanceSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualClearanceScheduleEngine(flagsValue *flags.Registry) *ManualClearanceScheduleEngine {
	return &ManualClearanceScheduleEngine{
		Steps: []ManualClearanceScheduleStep{
			&RoundingManualClearanceScheduleAdjuster{Step: 0.5},
			&LocaleManualClearanceScheduleAdjuster{Factors: map[string]float64{"south": 0.9, "central": 0.92}},
			&TieredManualClearanceScheduleAdjuster{
				Bounds: []float64{8149.0, 8870.0, 9429.0},
				Rates:  []float64{1.2, 0.94, 0.87},
			},
			&FlaggedManualClearanceScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-clearance-schedule-scheduled",
				Percent: 1.2,
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 23592.1,
	}
}

// ManualClearanceScheduleReport totals of manual clearance schedules by locale.
type ManualClearanceScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualClearanceScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualClearanceScheduleReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualClearanceScheduleReport(title string, items []*ManualClearanceSchedule, clockValue clock.Clock) *ManualClearanceScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &ManualClearanceScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualClearanceScheduleWorkflow moves manual clearance schedules through their life cycle and keeps a
// journal of what it did.
type ManualClearanceScheduleWorkflow struct {
	Store     ManualClearanceScheduleStore
	Validator *ManualClearanceScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualClearanceScheduleEngine
}

func (m *ManualClearanceScheduleWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualClearanceScheduleWorkflow) Open(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual clearance schedule %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualClearanceScheduleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (m *ManualClearanceScheduleWorkflow) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual clearance schedule %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualClearanceScheduleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (m *ManualClearanceScheduleWorkflow) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual clearance schedule %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualClearanceScheduleWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualClearanceScheduleWorkflow(store ManualClearanceScheduleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualClearanceScheduleWorkflow {
	return &ManualClearanceScheduleWorkflow{
		Store:     store,
		Validator: DefaultManualClearanceScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualClearanceScheduleEngine(flagsValue),
	}
}

// ProbeManualClearanceSchedule runs the default retry policy against a probe that succeeds late.
func ProbeManualClearanceSchedule() int {
	policy := retry.DefaultPolicy("manual-clearance-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualClearanceScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ManualClearanceScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.09
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyManualClearanceSchedule names the band a manual clearance schedule score falls in.
func ClassifyManualClearanceSchedule(score float64) string {
	if score < 42.5 {
		return "watch"
	}
	if score < 56.2 {
		return "high"
	}
	if score < 82.0 {
		return "medium"
	}
	return "minimal"
}
