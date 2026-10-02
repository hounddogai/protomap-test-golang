package policy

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

// ScorecardScheduleStatus where a scorecard schedule is in its life cycle.
type ScorecardScheduleStatus string

const (
	ScorecardScheduleStatusPlanned    ScorecardScheduleStatus = "planned"
	ScorecardScheduleStatusScheduled  ScorecardScheduleStatus = "scheduled"
	ScorecardScheduleStatusInProgress ScorecardScheduleStatus = "in_progress"
	ScorecardScheduleStatusCompleted  ScorecardScheduleStatus = "completed"
	ScorecardScheduleStatusCancelled  ScorecardScheduleStatus = "cancelled"
)

// ScorecardSchedule is a scorecard schedule. Its code is unique within a tenant.
type ScorecardSchedule struct {
	Code      string
	Label     string
	UpdatedAt int
	Notes     string
	Ratio     float64
	Name      string
	Status    ScorecardScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardSchedule) IsTerminal() bool {
	switch s.Status {
	case ScorecardScheduleStatusCancelled:
		return true
	}
	return false
}

func (s *ScorecardSchedule) CanMoveTo(next ScorecardScheduleStatus) bool {
	switch s.Status {
	case ScorecardScheduleStatusPlanned:
		switch next {
		case ScorecardScheduleStatusInProgress, ScorecardScheduleStatusCompleted:
			return true
		}
		return false
	case ScorecardScheduleStatusScheduled:
		return next == ScorecardScheduleStatusCompleted || next == ScorecardScheduleStatusCancelled
	case ScorecardScheduleStatusInProgress:
		switch next {
		case ScorecardScheduleStatusCompleted, ScorecardScheduleStatusCancelled:
			return true
		}
		return false
	case ScorecardScheduleStatusCompleted:
		return next == ScorecardScheduleStatusCancelled
	}
	return false
}

func (s *ScorecardSchedule) MoveTo(next ScorecardScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard schedule", s.Code)
}

func (s *ScorecardSchedule) NetTotal() float64 {
	return math.Round(s.Ratio*float64(s.UpdatedAt)*100) / 100
}

func (s *ScorecardSchedule) Copy() *ScorecardSchedule {
	return &ScorecardSchedule{
		Code:      s.Code,
		Label:     s.Label,
		UpdatedAt: s.UpdatedAt,
		Notes:     s.Notes,
		Ratio:     s.Ratio,
		Name:      s.Name,
		Status:    s.Status,
	}
}

func (s *ScorecardSchedule) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardSchedule starts a scorecard schedule in status planned.
func NewScorecardSchedule(code string, label string) *ScorecardSchedule {
	return &ScorecardSchedule{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Notes:     "",
		Ratio:     0.0,
		Name:      "",
		Status:    ScorecardScheduleStatusPlanned,
	}
}

// ScorecardScheduleStore keeps scorecard schedules by code.
type ScorecardScheduleStore interface {
	Find(code string) (*ScorecardSchedule, bool)
	Save(item *ScorecardSchedule)
	Remove(code string) bool
	List() []*ScorecardSchedule
}

// MemoryScorecardScheduleStore keeps records in memory, in the order they were first saved.
type MemoryScorecardScheduleStore struct {
	Items map[string]*ScorecardSchedule
	Order []string
}

var _ ScorecardScheduleStore = (*MemoryScorecardScheduleStore)(nil)

func (m *MemoryScorecardScheduleStore) Find(code string) (*ScorecardSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardScheduleStore) Save(item *ScorecardSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardScheduleStore) Remove(code string) bool {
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

func (m *MemoryScorecardScheduleStore) List() []*ScorecardSchedule {
	out := []*ScorecardSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardScheduleStore() ScorecardScheduleStore {
	return &MemoryScorecardScheduleStore{Items: map[string]*ScorecardSchedule{}, Order: []string{}}
}

// CachedScorecardScheduleStore serves reads from a short-lived cache in front of another store.
type CachedScorecardScheduleStore struct {
	Inner  ScorecardScheduleStore
	Cache  *cache.TTLCache[*ScorecardSchedule]
	Hits   int
	Misses int
}

var _ ScorecardScheduleStore = (*CachedScorecardScheduleStore)(nil)

func (c *CachedScorecardScheduleStore) Find(code string) (*ScorecardSchedule, bool) {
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

func (c *CachedScorecardScheduleStore) Save(item *ScorecardSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardScheduleStore) List() []*ScorecardSchedule {
	return c.Inner.List()
}

func NewCachedScorecardScheduleStore(inner ScorecardScheduleStore, ttl int, clockValue clock.Clock) ScorecardScheduleStore {
	return &CachedScorecardScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardScheduleQuery selects scorecard schedules. Empty fields match all.
type ScorecardScheduleQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *ScorecardScheduleQuery) Matches(item *ScorecardSchedule) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardScheduleQuery) Apply(items []*ScorecardSchedule) []*ScorecardSchedule {
	matched := collections.Filter(items, func(candidate *ScorecardSchedule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardSchedules(store ScorecardScheduleStore, query *ScorecardScheduleQuery) []*ScorecardSchedule {
	return query.Apply(store.List())
}

// ScorecardScheduleAdjuster is one step of the scorecard schedule calculation.
type ScorecardScheduleAdjuster interface {
	Describe() string
	Adjust(item *ScorecardSchedule, value float64) float64
}

type RoundingScorecardScheduleAdjuster struct {
	Step float64
}

var _ ScorecardScheduleAdjuster = (*RoundingScorecardScheduleAdjuster)(nil)

func (r *RoundingScorecardScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardScheduleAdjuster) Adjust(item *ScorecardSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedScorecardScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardScheduleAdjuster = (*FlaggedScorecardScheduleAdjuster)(nil)

func (f *FlaggedScorecardScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardScheduleAdjuster) Adjust(item *ScorecardSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentScorecardScheduleAdjuster struct {
	Percent float64
}

var _ ScorecardScheduleAdjuster = (*PercentScorecardScheduleAdjuster)(nil)

func (p *PercentScorecardScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardScheduleAdjuster) Adjust(item *ScorecardSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelScorecardScheduleAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardScheduleAdjuster = (*LabelScorecardScheduleAdjuster)(nil)

func (l *LabelScorecardScheduleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScorecardScheduleAdjuster) Adjust(item *ScorecardSchedule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumScorecardScheduleAdjuster struct {
	Minimum float64
}

var _ ScorecardScheduleAdjuster = (*MinimumScorecardScheduleAdjuster)(nil)

func (m *MinimumScorecardScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardScheduleAdjuster) Adjust(item *ScorecardSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ScorecardScheduleRatioOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardScheduleAdjuster = (*ScorecardScheduleRatioOffsetAdjuster)(nil)

func (s *ScorecardScheduleRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", s.Weight)
}

func (s *ScorecardScheduleRatioOffsetAdjuster) Adjust(item *ScorecardSchedule, value float64) float64 {
	return value + item.Ratio*s.Weight
}

// ScorecardScheduleEngine runs the scorecard schedule steps in order and keeps a trace of each.
type ScorecardScheduleEngine struct {
	Steps   []ScorecardScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardScheduleEngine) Run(item *ScorecardSchedule) float64 {
	current := item.NetTotal()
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

func (s *ScorecardScheduleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardScheduleEngine) EvaluateAll(items []*ScorecardSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScorecardScheduleEngine(flagsValue *flags.Registry) *ScorecardScheduleEngine {
	return &ScorecardScheduleEngine{
		Steps: []ScorecardScheduleAdjuster{
			&RoundingScorecardScheduleAdjuster{Step: 0.5},
			&FlaggedScorecardScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-schedule-batched",
				Percent: 5.6,
			},
			&PercentScorecardScheduleAdjuster{Percent: 20.3},
			&LabelScorecardScheduleAdjuster{Factors: map[string]float64{"north": 0.76}},
			&MinimumScorecardScheduleAdjuster{Minimum: 35.0},
			&ScorecardScheduleRatioOffsetAdjuster{Weight: 1.35},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 69989.2,
	}
}

// ScorecardScheduleReport totals of scorecard schedules by label.
type ScorecardScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardScheduleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildScorecardScheduleReport(title string, items []*ScorecardSchedule, clockValue clock.Clock) *ScorecardScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ScorecardScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeScorecardSchedule runs the default retry policy against a probe that succeeds late.
func ProbeScorecardSchedule() int {
	policyValue := retry.DefaultPolicy("scorecard-schedule")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScorecardScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
