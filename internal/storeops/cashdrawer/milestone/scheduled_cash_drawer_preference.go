package milestone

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

// ScheduledCashDrawerPreferenceStatus where a scheduled cash drawer preference is in its life cycle.
type ScheduledCashDrawerPreferenceStatus string

const (
	ScheduledCashDrawerPreferenceStatusPlanned    ScheduledCashDrawerPreferenceStatus = "planned"
	ScheduledCashDrawerPreferenceStatusScheduled  ScheduledCashDrawerPreferenceStatus = "scheduled"
	ScheduledCashDrawerPreferenceStatusInProgress ScheduledCashDrawerPreferenceStatus = "in_progress"
	ScheduledCashDrawerPreferenceStatusCompleted  ScheduledCashDrawerPreferenceStatus = "completed"
	ScheduledCashDrawerPreferenceStatusCancelled  ScheduledCashDrawerPreferenceStatus = "cancelled"
)

// ScheduledCashDrawerPreference is one scheduled cash drawer preference, with what the planners need to act
// on it.
type ScheduledCashDrawerPreference struct {
	Code      string
	Title     string
	ExpiresAt int
	Locale    string
	Minimum   float64
	Channel   string
	Archived  bool
	Tags      []string
	Timezone  string
	Threshold float64
	Reviewer  string
	Status    ScheduledCashDrawerPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCashDrawerPreference) IsTerminal() bool {
	switch s.Status {
	case ScheduledCashDrawerPreferenceStatusCancelled:
		return true
	}
	return false
}

func (s *ScheduledCashDrawerPreference) CanMoveTo(next ScheduledCashDrawerPreferenceStatus) bool {
	switch s.Status {
	case ScheduledCashDrawerPreferenceStatusPlanned:
		switch next {
		case ScheduledCashDrawerPreferenceStatusScheduled, ScheduledCashDrawerPreferenceStatusInProgress:
			return true
		}
		return false
	case ScheduledCashDrawerPreferenceStatusScheduled:
		switch next {
		case ScheduledCashDrawerPreferenceStatusCancelled:
			return true
		}
		return false
	case ScheduledCashDrawerPreferenceStatusInProgress:
		switch next {
		case ScheduledCashDrawerPreferenceStatusCompleted, ScheduledCashDrawerPreferenceStatusCancelled:
			return true
		}
		return false
	case ScheduledCashDrawerPreferenceStatusCompleted:
		switch next {
		case ScheduledCashDrawerPreferenceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledCashDrawerPreference) MoveTo(next ScheduledCashDrawerPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled cash drawer preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledCashDrawerPreference) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ScheduledCashDrawerPreference) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScheduledCashDrawerPreference) ProjectedExposure() float64 {
	return math.Round((float64(s.ExpiresAt)-s.Minimum)*100) / 100
}

func (s *ScheduledCashDrawerPreference) Copy() *ScheduledCashDrawerPreference {
	return &ScheduledCashDrawerPreference{
		Code:      s.Code,
		Title:     s.Title,
		ExpiresAt: s.ExpiresAt,
		Locale:    s.Locale,
		Minimum:   s.Minimum,
		Channel:   s.Channel,
		Archived:  s.Archived,
		Tags:      s.Tags,
		Timezone:  s.Timezone,
		Threshold: s.Threshold,
		Reviewer:  s.Reviewer,
		Status:    s.Status,
	}
}

func (s *ScheduledCashDrawerPreference) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewScheduledCashDrawerPreference starts a scheduled cash drawer preference in status planned.
func NewScheduledCashDrawerPreference(code string, title string) *ScheduledCashDrawerPreference {
	return &ScheduledCashDrawerPreference{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		Locale:    "",
		Minimum:   0.0,
		Channel:   "",
		Archived:  false,
		Tags:      []string{},
		Timezone:  "",
		Threshold: 0.0,
		Reviewer:  "",
		Status:    ScheduledCashDrawerPreferenceStatusPlanned,
	}
}

// ScheduledCashDrawerPreferenceStore keeps scheduled cash drawer preferences by code.
type ScheduledCashDrawerPreferenceStore interface {
	Find(code string) (*ScheduledCashDrawerPreference, bool)
	Save(item *ScheduledCashDrawerPreference)
	Remove(code string) bool
	List() []*ScheduledCashDrawerPreference
}

// MemoryScheduledCashDrawerPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryScheduledCashDrawerPreferenceStore struct {
	Items map[string]*ScheduledCashDrawerPreference
	Order []string
}

var _ ScheduledCashDrawerPreferenceStore = (*MemoryScheduledCashDrawerPreferenceStore)(nil)

func (m *MemoryScheduledCashDrawerPreferenceStore) Find(code string) (*ScheduledCashDrawerPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledCashDrawerPreferenceStore) Save(item *ScheduledCashDrawerPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledCashDrawerPreferenceStore) Remove(code string) bool {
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

func (m *MemoryScheduledCashDrawerPreferenceStore) List() []*ScheduledCashDrawerPreference {
	out := []*ScheduledCashDrawerPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledCashDrawerPreferenceStore() ScheduledCashDrawerPreferenceStore {
	return &MemoryScheduledCashDrawerPreferenceStore{
		Items: map[string]*ScheduledCashDrawerPreference{},
		Order: []string{},
	}
}

// CachedScheduledCashDrawerPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedScheduledCashDrawerPreferenceStore struct {
	Inner  ScheduledCashDrawerPreferenceStore
	Cache  *cache.TTLCache[*ScheduledCashDrawerPreference]
	Hits   int
	Misses int
}

var _ ScheduledCashDrawerPreferenceStore = (*CachedScheduledCashDrawerPreferenceStore)(nil)

func (c *CachedScheduledCashDrawerPreferenceStore) Find(code string) (*ScheduledCashDrawerPreference, bool) {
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

func (c *CachedScheduledCashDrawerPreferenceStore) Save(item *ScheduledCashDrawerPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledCashDrawerPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledCashDrawerPreferenceStore) List() []*ScheduledCashDrawerPreference {
	return c.Inner.List()
}

func NewCachedScheduledCashDrawerPreferenceStore(inner ScheduledCashDrawerPreferenceStore, ttl int, clockValue clock.Clock) ScheduledCashDrawerPreferenceStore {
	return &CachedScheduledCashDrawerPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledCashDrawerPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledCashDrawerPreferenceQuery selects scheduled cash drawer preferences. Empty fields match all.
type ScheduledCashDrawerPreferenceQuery struct {
	Locale       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (s *ScheduledCashDrawerPreferenceQuery) Matches(item *ScheduledCashDrawerPreference) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.ExpiresAt < s.MinExpiresAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledCashDrawerPreferenceQuery) Apply(items []*ScheduledCashDrawerPreference) []*ScheduledCashDrawerPreference {
	matched := collections.Filter(items, func(candidate *ScheduledCashDrawerPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledCashDrawerPreferences(store ScheduledCashDrawerPreferenceStore, query *ScheduledCashDrawerPreferenceQuery) []*ScheduledCashDrawerPreference {
	return query.Apply(store.List())
}

// ScheduledCashDrawerPreferenceFactor is one step of the scheduled cash drawer preference calculation.
type ScheduledCashDrawerPreferenceFactor interface {
	Describe() string
	Adjust(item *ScheduledCashDrawerPreference, value float64) float64
}

type FlaggedScheduledCashDrawerPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledCashDrawerPreferenceFactor = (*FlaggedScheduledCashDrawerPreferenceAdjuster)(nil)

func (f *FlaggedScheduledCashDrawerPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledCashDrawerPreferenceAdjuster) Adjust(item *ScheduledCashDrawerPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentScheduledCashDrawerPreferenceAdjuster struct {
	Percent float64
}

var _ ScheduledCashDrawerPreferenceFactor = (*PercentScheduledCashDrawerPreferenceAdjuster)(nil)

func (p *PercentScheduledCashDrawerPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledCashDrawerPreferenceAdjuster) Adjust(item *ScheduledCashDrawerPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ScheduledCashDrawerPreferenceThresholdOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledCashDrawerPreferenceFactor = (*ScheduledCashDrawerPreferenceThresholdOffsetAdjuster)(nil)

func (s *ScheduledCashDrawerPreferenceThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", s.Weight)
}

func (s *ScheduledCashDrawerPreferenceThresholdOffsetAdjuster) Adjust(item *ScheduledCashDrawerPreference, value float64) float64 {
	return value + item.Threshold*s.Weight
}

type LocaleScheduledCashDrawerPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledCashDrawerPreferenceFactor = (*LocaleScheduledCashDrawerPreferenceAdjuster)(nil)

func (l *LocaleScheduledCashDrawerPreferenceAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleScheduledCashDrawerPreferenceAdjuster) Adjust(item *ScheduledCashDrawerPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ScheduledCashDrawerPreferenceEngine runs the scheduled cash drawer preference steps in order and keeps a
// trace of each.
type ScheduledCashDrawerPreferenceEngine struct {
	Steps   []ScheduledCashDrawerPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledCashDrawerPreferenceEngine) Compute(item *ScheduledCashDrawerPreference) float64 {
	current := item.ProjectedExposure()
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

func (s *ScheduledCashDrawerPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledCashDrawerPreferenceEngine) EvaluateAll(items []*ScheduledCashDrawerPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledCashDrawerPreferenceEngine(flagsValue *flags.Registry) *ScheduledCashDrawerPreferenceEngine {
	return &ScheduledCashDrawerPreferenceEngine{
		Steps: []ScheduledCashDrawerPreferenceFactor{
			&FlaggedScheduledCashDrawerPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-cash-drawer-preference-fallback",
				Percent: -4.1,
			},
			&PercentScheduledCashDrawerPreferenceAdjuster{Percent: 5.0},
			&ScheduledCashDrawerPreferenceThresholdOffsetAdjuster{Weight: 0.15},
			&LocaleScheduledCashDrawerPreferenceAdjuster{
				Factors: map[string]float64{"central": 0.87, "online": 0.97},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 30112.9,
	}
}

// ScheduledCashDrawerPreferenceReport totals of scheduled cash drawer preferences by locale.
type ScheduledCashDrawerPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledCashDrawerPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledCashDrawerPreferenceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildScheduledCashDrawerPreferenceReport(title string, items []*ScheduledCashDrawerPreference, clockValue clock.Clock) *ScheduledCashDrawerPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &ScheduledCashDrawerPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScheduledCashDrawerPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ScheduledCashDrawerPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func ScheduledCashDrawerPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeScheduledCashDrawerPreferenceCode puts a scheduled cash drawer preference code in its canonical
// SCDP- form.
func NormalizeScheduledCashDrawerPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCDP-") {
		return clean
	}
	return fmt.Sprintf("SCDP-%v", strings.ReplaceAll(clean, " ", "-"))
}
