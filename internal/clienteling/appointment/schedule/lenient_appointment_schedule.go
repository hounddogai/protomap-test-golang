// Package schedule holds the lenient appointment schedule records of clienteling's appointment work, and the
// rules, stores, and calculations around them.
package schedule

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

// LenientAppointmentScheduleStatus where a lenient appointment schedule is in its life cycle.
type LenientAppointmentScheduleStatus string

const (
	LenientAppointmentScheduleStatusIdle     LenientAppointmentScheduleStatus = "idle"
	LenientAppointmentScheduleStatusWarming  LenientAppointmentScheduleStatus = "warming"
	LenientAppointmentScheduleStatusReady    LenientAppointmentScheduleStatus = "ready"
	LenientAppointmentScheduleStatusDraining LenientAppointmentScheduleStatus = "draining"
	LenientAppointmentScheduleStatusStopped  LenientAppointmentScheduleStatus = "stopped"
)

// LenientAppointmentSchedule is one lenient appointment schedule, with what the planners need to act on it.
type LenientAppointmentSchedule struct {
	Code            string
	Label           string
	Title           string
	DurationMinutes int
	ExpiresAt       int
	PackSize        int
	Status          LenientAppointmentScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientAppointmentSchedule) IsTerminal() bool {
	switch l.Status {
	case LenientAppointmentScheduleStatusStopped:
		return true
	}
	return false
}

func (l *LenientAppointmentSchedule) CanMoveTo(next LenientAppointmentScheduleStatus) bool {
	switch l.Status {
	case LenientAppointmentScheduleStatusIdle:
		switch next {
		case LenientAppointmentScheduleStatusWarming, LenientAppointmentScheduleStatusDraining:
			return true
		}
		return false
	case LenientAppointmentScheduleStatusWarming:
		switch next {
		case LenientAppointmentScheduleStatusReady, LenientAppointmentScheduleStatusDraining:
			return true
		}
		return false
	case LenientAppointmentScheduleStatusReady:
		switch next {
		case LenientAppointmentScheduleStatusDraining:
			return true
		}
		return false
	case LenientAppointmentScheduleStatusDraining:
		return next == LenientAppointmentScheduleStatusStopped
	}
	return false
}

func (l *LenientAppointmentSchedule) MoveTo(next LenientAppointmentScheduleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient appointment schedule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LenientAppointmentSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient appointment schedule", l.Code)
}

func (l *LenientAppointmentSchedule) AdjustedVolume() float64 {
	return math.Round((float64(l.ExpiresAt)-float64(l.DurationMinutes))*100) / 100
}

func (l *LenientAppointmentSchedule) Copy() *LenientAppointmentSchedule {
	return &LenientAppointmentSchedule{
		Code:            l.Code,
		Label:           l.Label,
		Title:           l.Title,
		DurationMinutes: l.DurationMinutes,
		ExpiresAt:       l.ExpiresAt,
		PackSize:        l.PackSize,
		Status:          l.Status,
	}
}

func (l *LenientAppointmentSchedule) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLenientAppointmentSchedule starts a lenient appointment schedule in status idle.
func NewLenientAppointmentSchedule(code string, label string) *LenientAppointmentSchedule {
	return &LenientAppointmentSchedule{
		Code:            code,
		Label:           label,
		Title:           "",
		DurationMinutes: 0,
		ExpiresAt:       0,
		PackSize:        0,
		Status:          LenientAppointmentScheduleStatusIdle,
	}
}

// LenientAppointmentScheduleRule is a rule a lenient appointment schedule must pass. Check returns its
// problems, or none.
type LenientAppointmentScheduleRule interface {
	Check(item *LenientAppointmentSchedule) []string
}

type LenientAppointmentScheduleTitleLengthRule struct {
	MaxLength int
}

var _ LenientAppointmentScheduleRule = (*LenientAppointmentScheduleTitleLengthRule)(nil)

func (l *LenientAppointmentScheduleTitleLengthRule) Check(item *LenientAppointmentSchedule) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientAppointmentScheduleCodeLengthRule struct {
	MaxLength int
}

var _ LenientAppointmentScheduleRule = (*LenientAppointmentScheduleCodeLengthRule)(nil)

func (l *LenientAppointmentScheduleCodeLengthRule) Check(item *LenientAppointmentSchedule) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientAppointmentScheduleRequiredLabelRule struct {
	Message string
}

var _ LenientAppointmentScheduleRule = (*LenientAppointmentScheduleRequiredLabelRule)(nil)

func (l *LenientAppointmentScheduleRequiredLabelRule) Check(item *LenientAppointmentSchedule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientAppointmentScheduleExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ LenientAppointmentScheduleRule = (*LenientAppointmentScheduleExpiresAtRangeRule)(nil)

func (l *LenientAppointmentScheduleExpiresAtRangeRule) Check(item *LenientAppointmentSchedule) []string {
	value := item.ExpiresAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientAppointmentScheduleValidator runs every rule of a lenient appointment schedule.
type LenientAppointmentScheduleValidator struct {
	Rules []LenientAppointmentScheduleRule
}

func (l *LenientAppointmentScheduleValidator) Validate(item *LenientAppointmentSchedule) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientAppointmentScheduleValidator) RequireValid(item *LenientAppointmentSchedule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientAppointmentScheduleValidator) ValidateAll(items []*LenientAppointmentSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientAppointmentScheduleValidator() *LenientAppointmentScheduleValidator {
	return &LenientAppointmentScheduleValidator{
		Rules: []LenientAppointmentScheduleRule{
			&LenientAppointmentScheduleTitleLengthRule{MaxLength: 120},
			&LenientAppointmentScheduleCodeLengthRule{MaxLength: 1000},
			&LenientAppointmentScheduleRequiredLabelRule{
				Message: "lenient appointment schedule needs this field",
			},
			&LenientAppointmentScheduleExpiresAtRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// LenientAppointmentScheduleStore keeps lenient appointment schedules by code.
type LenientAppointmentScheduleStore interface {
	Find(code string) (*LenientAppointmentSchedule, bool)
	Save(item *LenientAppointmentSchedule)
	Remove(code string) bool
	List() []*LenientAppointmentSchedule
}

// MemoryLenientAppointmentScheduleStore keeps records in memory, in the order they were first saved.
type MemoryLenientAppointmentScheduleStore struct {
	Items map[string]*LenientAppointmentSchedule
	Order []string
}

var _ LenientAppointmentScheduleStore = (*MemoryLenientAppointmentScheduleStore)(nil)

func (m *MemoryLenientAppointmentScheduleStore) Find(code string) (*LenientAppointmentSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientAppointmentScheduleStore) Save(item *LenientAppointmentSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientAppointmentScheduleStore) Remove(code string) bool {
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

func (m *MemoryLenientAppointmentScheduleStore) List() []*LenientAppointmentSchedule {
	out := []*LenientAppointmentSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientAppointmentScheduleStore() LenientAppointmentScheduleStore {
	return &MemoryLenientAppointmentScheduleStore{
		Items: map[string]*LenientAppointmentSchedule{},
		Order: []string{},
	}
}

// CachedLenientAppointmentScheduleStore serves reads from a short-lived cache in front of another store.
type CachedLenientAppointmentScheduleStore struct {
	Inner  LenientAppointmentScheduleStore
	Cache  *cache.TTLCache[*LenientAppointmentSchedule]
	Hits   int
	Misses int
}

var _ LenientAppointmentScheduleStore = (*CachedLenientAppointmentScheduleStore)(nil)

func (c *CachedLenientAppointmentScheduleStore) Find(code string) (*LenientAppointmentSchedule, bool) {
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

func (c *CachedLenientAppointmentScheduleStore) Save(item *LenientAppointmentSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientAppointmentScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientAppointmentScheduleStore) List() []*LenientAppointmentSchedule {
	return c.Inner.List()
}

func NewCachedLenientAppointmentScheduleStore(inner LenientAppointmentScheduleStore, ttl int, clockValue clock.Clock) LenientAppointmentScheduleStore {
	return &CachedLenientAppointmentScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientAppointmentSchedule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientAppointmentScheduleQuery selects lenient appointment schedules. Empty fields match all.
type LenientAppointmentScheduleQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (l *LenientAppointmentScheduleQuery) Matches(item *LenientAppointmentSchedule) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.ExpiresAt < l.MinExpiresAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientAppointmentScheduleQuery) Apply(items []*LenientAppointmentSchedule) []*LenientAppointmentSchedule {
	matched := collections.Filter(items, func(candidate *LenientAppointmentSchedule) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientAppointmentSchedules(store LenientAppointmentScheduleStore, query *LenientAppointmentScheduleQuery) []*LenientAppointmentSchedule {
	return query.Apply(store.List())
}

// LenientAppointmentScheduleStep is one step of the lenient appointment schedule calculation.
type LenientAppointmentScheduleStep interface {
	Describe() string
	Adjust(item *LenientAppointmentSchedule, value float64) float64
}

type MinimumLenientAppointmentScheduleAdjuster struct {
	Minimum float64
}

var _ LenientAppointmentScheduleStep = (*MinimumLenientAppointmentScheduleAdjuster)(nil)

func (m *MinimumLenientAppointmentScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientAppointmentScheduleAdjuster) Adjust(item *LenientAppointmentSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedLenientAppointmentScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientAppointmentScheduleStep = (*FlaggedLenientAppointmentScheduleAdjuster)(nil)

func (f *FlaggedLenientAppointmentScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientAppointmentScheduleAdjuster) Adjust(item *LenientAppointmentSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredLenientAppointmentScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientAppointmentScheduleStep = (*TieredLenientAppointmentScheduleAdjuster)(nil)

func (tlasa *TieredLenientAppointmentScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlasa.Bounds))
}

func (tlasa *TieredLenientAppointmentScheduleAdjuster) Adjust(item *LenientAppointmentSchedule, value float64) float64 {
	for index := range len(tlasa.Bounds) {
		if value <= tlasa.Bounds[index] && index < len(tlasa.Rates) {
			return value * tlasa.Rates[index]
		}
	}
	return value
}

// LenientAppointmentScheduleEngine runs the lenient appointment schedule steps in order and keeps a trace of
// each.
type LenientAppointmentScheduleEngine struct {
	Steps   []LenientAppointmentScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientAppointmentScheduleEngine) Compute(item *LenientAppointmentSchedule) float64 {
	current := item.AdjustedVolume()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientAppointmentScheduleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientAppointmentScheduleEngine) EvaluateAll(items []*LenientAppointmentSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLenientAppointmentScheduleEngine(flagsValue *flags.Registry) *LenientAppointmentScheduleEngine {
	return &LenientAppointmentScheduleEngine{
		Steps: []LenientAppointmentScheduleStep{
			&MinimumLenientAppointmentScheduleAdjuster{Minimum: 41.6},
			&FlaggedLenientAppointmentScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-appointment-schedule-regional",
				Percent: -4.6,
			},
			&TieredLenientAppointmentScheduleAdjuster{
				Bounds: []float64{1662.0, 3584.0, 6288.0, 8316.0},
				Rates:  []float64{0.82, 0.81, 1.07, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 5828.2,
	}
}

// LenientAppointmentScheduleReport totals of lenient appointment schedules by label.
type LenientAppointmentScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientAppointmentScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientAppointmentScheduleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientAppointmentScheduleReport(title string, items []*LenientAppointmentSchedule, clockValue clock.Clock) *LenientAppointmentScheduleReport {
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
	return &LenientAppointmentScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyLenientAppointmentSchedule names the band a lenient appointment schedule score falls in.
func ClassifyLenientAppointmentSchedule(score float64) string {
	if score < 8.8 {
		return "medium"
	}
	if score < 29.6 {
		return "watch"
	}
	if score < 48.1 {
		return "ok"
	}
	if score < 61.9 {
		return "high"
	}
	return "elevated"
}

// LenientAppointmentScheduleBudgetFit counts how many amounts fit in a budget of 40618.0, in order.
func LenientAppointmentScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40618.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LenientAppointmentScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
