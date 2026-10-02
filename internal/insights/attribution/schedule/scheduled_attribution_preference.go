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

// ScheduledAttributionPreferenceStatus where a scheduled attribution preference is in its life cycle.
type ScheduledAttributionPreferenceStatus string

const (
	ScheduledAttributionPreferenceStatusDraft     ScheduledAttributionPreferenceStatus = "draft"
	ScheduledAttributionPreferenceStatusPending   ScheduledAttributionPreferenceStatus = "pending"
	ScheduledAttributionPreferenceStatusActive    ScheduledAttributionPreferenceStatus = "active"
	ScheduledAttributionPreferenceStatusSuspended ScheduledAttributionPreferenceStatus = "suspended"
	ScheduledAttributionPreferenceStatusClosed    ScheduledAttributionPreferenceStatus = "closed"
)

// ScheduledAttributionPreference is one scheduled attribution preference, with what the planners need to act
// on it.
type ScheduledAttributionPreference struct {
	Code        string
	Name        string
	Maximum     float64
	UpdatedAt   int
	Source      string
	Threshold   float64
	StartsAt    int
	Phone       string
	Score       float64
	CreatedAt   int
	Description string
	Status      ScheduledAttributionPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledAttributionPreference) IsTerminal() bool {
	switch s.Status {
	case ScheduledAttributionPreferenceStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledAttributionPreference) CanMoveTo(next ScheduledAttributionPreferenceStatus) bool {
	switch s.Status {
	case ScheduledAttributionPreferenceStatusDraft:
		return next == ScheduledAttributionPreferenceStatusActive || next == ScheduledAttributionPreferenceStatusClosed
	case ScheduledAttributionPreferenceStatusPending:
		return next == ScheduledAttributionPreferenceStatusSuspended || next == ScheduledAttributionPreferenceStatusClosed
	case ScheduledAttributionPreferenceStatusActive:
		return next == ScheduledAttributionPreferenceStatusSuspended || next == ScheduledAttributionPreferenceStatusClosed
	case ScheduledAttributionPreferenceStatusSuspended:
		return next == ScheduledAttributionPreferenceStatusClosed
	}
	return false
}

func (s *ScheduledAttributionPreference) MoveTo(next ScheduledAttributionPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled attribution preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledAttributionPreference) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ScheduledAttributionPreference) ProjectedVolume() float64 {
	return math.Round((s.Maximum+s.Threshold)*100) / 100
}

func (s *ScheduledAttributionPreference) Copy() *ScheduledAttributionPreference {
	return &ScheduledAttributionPreference{
		Code:        s.Code,
		Name:        s.Name,
		Maximum:     s.Maximum,
		UpdatedAt:   s.UpdatedAt,
		Source:      s.Source,
		Threshold:   s.Threshold,
		StartsAt:    s.StartsAt,
		Phone:       s.Phone,
		Score:       s.Score,
		CreatedAt:   s.CreatedAt,
		Description: s.Description,
		Status:      s.Status,
	}
}

func (s *ScheduledAttributionPreference) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledAttributionPreference starts a scheduled attribution preference in status draft.
func NewScheduledAttributionPreference(code string, name string) *ScheduledAttributionPreference {
	return &ScheduledAttributionPreference{
		Code:        code,
		Name:        name,
		Maximum:     0.0,
		UpdatedAt:   0,
		Source:      "",
		Threshold:   0.0,
		StartsAt:    0,
		Phone:       "",
		Score:       0.0,
		CreatedAt:   0,
		Description: "",
		Status:      ScheduledAttributionPreferenceStatusDraft,
	}
}

// ScheduledAttributionPreferenceStore keeps scheduled attribution preferences by code.
type ScheduledAttributionPreferenceStore interface {
	Find(code string) (*ScheduledAttributionPreference, bool)
	Save(item *ScheduledAttributionPreference)
	Remove(code string) bool
	List() []*ScheduledAttributionPreference
}

// MemoryScheduledAttributionPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryScheduledAttributionPreferenceStore struct {
	Items map[string]*ScheduledAttributionPreference
	Order []string
}

var _ ScheduledAttributionPreferenceStore = (*MemoryScheduledAttributionPreferenceStore)(nil)

func (m *MemoryScheduledAttributionPreferenceStore) Find(code string) (*ScheduledAttributionPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledAttributionPreferenceStore) Save(item *ScheduledAttributionPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledAttributionPreferenceStore) Remove(code string) bool {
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

func (m *MemoryScheduledAttributionPreferenceStore) List() []*ScheduledAttributionPreference {
	out := []*ScheduledAttributionPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledAttributionPreferenceStore() ScheduledAttributionPreferenceStore {
	return &MemoryScheduledAttributionPreferenceStore{
		Items: map[string]*ScheduledAttributionPreference{},
		Order: []string{},
	}
}

// CachedScheduledAttributionPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedScheduledAttributionPreferenceStore struct {
	Inner  ScheduledAttributionPreferenceStore
	Cache  *cache.TTLCache[*ScheduledAttributionPreference]
	Hits   int
	Misses int
}

var _ ScheduledAttributionPreferenceStore = (*CachedScheduledAttributionPreferenceStore)(nil)

func (c *CachedScheduledAttributionPreferenceStore) Find(code string) (*ScheduledAttributionPreference, bool) {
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

func (c *CachedScheduledAttributionPreferenceStore) Save(item *ScheduledAttributionPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledAttributionPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledAttributionPreferenceStore) List() []*ScheduledAttributionPreference {
	return c.Inner.List()
}

func NewCachedScheduledAttributionPreferenceStore(inner ScheduledAttributionPreferenceStore, ttl int, clockValue clock.Clock) ScheduledAttributionPreferenceStore {
	return &CachedScheduledAttributionPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledAttributionPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledAttributionPreferenceQuery selects scheduled attribution preferences. Empty fields match all.
type ScheduledAttributionPreferenceQuery struct {
	Source       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (s *ScheduledAttributionPreferenceQuery) Matches(item *ScheduledAttributionPreference) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.CreatedAt < s.MinCreatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledAttributionPreferenceQuery) Apply(items []*ScheduledAttributionPreference) []*ScheduledAttributionPreference {
	matched := collections.Filter(items, func(candidate *ScheduledAttributionPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledAttributionPreferences(store ScheduledAttributionPreferenceStore, query *ScheduledAttributionPreferenceQuery) []*ScheduledAttributionPreference {
	return query.Apply(store.List())
}

// ScheduledAttributionPreferenceFactor is one step of the scheduled attribution preference calculation.
type ScheduledAttributionPreferenceFactor interface {
	Describe() string
	Adjust(item *ScheduledAttributionPreference, value float64) float64
}

type CapScheduledAttributionPreferenceAdjuster struct {
	Cap float64
}

var _ ScheduledAttributionPreferenceFactor = (*CapScheduledAttributionPreferenceAdjuster)(nil)

func (c *CapScheduledAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledAttributionPreferenceAdjuster) Adjust(item *ScheduledAttributionPreference, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScheduledAttributionPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledAttributionPreferenceFactor = (*FlaggedScheduledAttributionPreferenceAdjuster)(nil)

func (f *FlaggedScheduledAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledAttributionPreferenceAdjuster) Adjust(item *ScheduledAttributionPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceScheduledAttributionPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledAttributionPreferenceFactor = (*SourceScheduledAttributionPreferenceAdjuster)(nil)

func (s *SourceScheduledAttributionPreferenceAdjuster) Describe() string {
	return "by source"
}

func (s *SourceScheduledAttributionPreferenceAdjuster) Adjust(item *ScheduledAttributionPreference, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ScheduledAttributionPreferenceEngine runs the scheduled attribution preference steps in order and keeps a
// trace of each.
type ScheduledAttributionPreferenceEngine struct {
	Steps   []ScheduledAttributionPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledAttributionPreferenceEngine) Price(item *ScheduledAttributionPreference) float64 {
	current := item.ProjectedVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledAttributionPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledAttributionPreferenceEngine) EvaluateAll(items []*ScheduledAttributionPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledAttributionPreferenceEngine(flagsValue *flags.Registry) *ScheduledAttributionPreferenceEngine {
	return &ScheduledAttributionPreferenceEngine{
		Steps: []ScheduledAttributionPreferenceFactor{
			&CapScheduledAttributionPreferenceAdjuster{Cap: 23061.0},
			&FlaggedScheduledAttributionPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-attribution-preference-adaptive",
				Percent: -9.0,
			},
			&SourceScheduledAttributionPreferenceAdjuster{
				Factors: map[string]float64{"south": 1.05, "west": 0.74, "central": 1.11},
			},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 92770.9,
	}
}

// ScheduledAttributionPreferenceReport totals of scheduled attribution preferences by source.
type ScheduledAttributionPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledAttributionPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledAttributionPreferenceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"source", "count", "total", "share"})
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

func BuildScheduledAttributionPreferenceReport(title string, items []*ScheduledAttributionPreference, clockValue clock.Clock) *ScheduledAttributionPreferenceReport {
	groups := collections.GroupBy(items, func(entry *ScheduledAttributionPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledAttributionPreference) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledAttributionPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScheduledAttributionPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeScheduledAttributionPreferenceCode puts a scheduled attribution preference code in its canonical
// SAP- form.
func NormalizeScheduledAttributionPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SAP-") {
		return clean
	}
	return fmt.Sprintf("SAP-%v", strings.ReplaceAll(clean, " ", "-"))
}
