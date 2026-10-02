package claim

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

// ScorecardOverrideStatus where a scorecard override is in its life cycle.
type ScorecardOverrideStatus string

const (
	ScorecardOverrideStatusRequested ScorecardOverrideStatus = "requested"
	ScorecardOverrideStatusGranted   ScorecardOverrideStatus = "granted"
	ScorecardOverrideStatusRevoked   ScorecardOverrideStatus = "revoked"
	ScorecardOverrideStatusExpired   ScorecardOverrideStatus = "expired"
)

// ScorecardOverride is one scorecard override, with what the planners need to act on it.
type ScorecardOverride struct {
	Code        string
	Title       string
	Revision    int
	Amount      float64
	Ceiling     float64
	Region      string
	Country     string
	ExternalRef string
	Brand       string
	Description string
	Status      ScorecardOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardOverride) IsTerminal() bool {
	switch s.Status {
	case ScorecardOverrideStatusExpired:
		return true
	}
	return false
}

func (s *ScorecardOverride) CanMoveTo(next ScorecardOverrideStatus) bool {
	switch s.Status {
	case ScorecardOverrideStatusRequested:
		switch next {
		case ScorecardOverrideStatusGranted, ScorecardOverrideStatusExpired:
			return true
		}
		return false
	case ScorecardOverrideStatusGranted:
		switch next {
		case ScorecardOverrideStatusExpired:
			return true
		}
		return false
	case ScorecardOverrideStatusRevoked:
		switch next {
		case ScorecardOverrideStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardOverride) MoveTo(next ScorecardOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ScorecardOverride) Label() string {
	return fmt.Sprintf("%v %v", "scorecard override", s.Code)
}

func (s *ScorecardOverride) EffectiveExposure() float64 {
	return math.Round((s.Ceiling-float64(s.Revision))*100) / 100
}

func (s *ScorecardOverride) Copy() *ScorecardOverride {
	return &ScorecardOverride{
		Code:        s.Code,
		Title:       s.Title,
		Revision:    s.Revision,
		Amount:      s.Amount,
		Ceiling:     s.Ceiling,
		Region:      s.Region,
		Country:     s.Country,
		ExternalRef: s.ExternalRef,
		Brand:       s.Brand,
		Description: s.Description,
		Status:      s.Status,
	}
}

func (s *ScorecardOverride) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewScorecardOverride starts a scorecard override in status requested.
func NewScorecardOverride(code string, title string) *ScorecardOverride {
	return &ScorecardOverride{
		Code:        code,
		Title:       title,
		Revision:    0,
		Amount:      0.0,
		Ceiling:     0.0,
		Region:      "",
		Country:     "",
		ExternalRef: "",
		Brand:       "",
		Description: "",
		Status:      ScorecardOverrideStatusRequested,
	}
}

// ScorecardOverrideStore keeps scorecard overrides by code.
type ScorecardOverrideStore interface {
	Find(code string) (*ScorecardOverride, bool)
	Save(item *ScorecardOverride)
	Remove(code string) bool
	List() []*ScorecardOverride
}

// MemoryScorecardOverrideStore keeps records in memory, in the order they were first saved.
type MemoryScorecardOverrideStore struct {
	Items map[string]*ScorecardOverride
	Order []string
}

var _ ScorecardOverrideStore = (*MemoryScorecardOverrideStore)(nil)

func (m *MemoryScorecardOverrideStore) Find(code string) (*ScorecardOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardOverrideStore) Save(item *ScorecardOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardOverrideStore) Remove(code string) bool {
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

func (m *MemoryScorecardOverrideStore) List() []*ScorecardOverride {
	out := []*ScorecardOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardOverrideStore() ScorecardOverrideStore {
	return &MemoryScorecardOverrideStore{Items: map[string]*ScorecardOverride{}, Order: []string{}}
}

// CachedScorecardOverrideStore serves reads from a short-lived cache in front of another store.
type CachedScorecardOverrideStore struct {
	Inner  ScorecardOverrideStore
	Cache  *cache.TTLCache[*ScorecardOverride]
	Hits   int
	Misses int
}

var _ ScorecardOverrideStore = (*CachedScorecardOverrideStore)(nil)

func (c *CachedScorecardOverrideStore) Find(code string) (*ScorecardOverride, bool) {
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

func (c *CachedScorecardOverrideStore) Save(item *ScorecardOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardOverrideStore) List() []*ScorecardOverride {
	return c.Inner.List()
}

func NewCachedScorecardOverrideStore(inner ScorecardOverrideStore, ttl int, clockValue clock.Clock) ScorecardOverrideStore {
	return &CachedScorecardOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardOverride](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardOverrideQuery selects scorecard overrides. Empty fields match all.
type ScorecardOverrideQuery struct {
	Region     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *ScorecardOverrideQuery) Matches(item *ScorecardOverride) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardOverrideQuery) Apply(items []*ScorecardOverride) []*ScorecardOverride {
	matched := collections.Filter(items, func(candidate *ScorecardOverride) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardOverrides(store ScorecardOverrideStore, query *ScorecardOverrideQuery) []*ScorecardOverride {
	return query.Apply(store.List())
}

// ScorecardOverrideModifier is one step of the scorecard override calculation.
type ScorecardOverrideModifier interface {
	Describe() string
	Adjust(item *ScorecardOverride, value float64) float64
}

type ScorecardOverrideAmountOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardOverrideModifier = (*ScorecardOverrideAmountOffsetAdjuster)(nil)

func (s *ScorecardOverrideAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", s.Weight)
}

func (s *ScorecardOverrideAmountOffsetAdjuster) Adjust(item *ScorecardOverride, value float64) float64 {
	return value + item.Amount*s.Weight
}

type TieredScorecardOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardOverrideModifier = (*TieredScorecardOverrideAdjuster)(nil)

func (tsoa *TieredScorecardOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsoa.Bounds))
}

func (tsoa *TieredScorecardOverrideAdjuster) Adjust(item *ScorecardOverride, value float64) float64 {
	for index := range len(tsoa.Bounds) {
		if value <= tsoa.Bounds[index] && index < len(tsoa.Rates) {
			return value * tsoa.Rates[index]
		}
	}
	return value
}

type PercentScorecardOverrideAdjuster struct {
	Percent float64
}

var _ ScorecardOverrideModifier = (*PercentScorecardOverrideAdjuster)(nil)

func (p *PercentScorecardOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardOverrideAdjuster) Adjust(item *ScorecardOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumScorecardOverrideAdjuster struct {
	Minimum float64
}

var _ ScorecardOverrideModifier = (*MinimumScorecardOverrideAdjuster)(nil)

func (m *MinimumScorecardOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardOverrideAdjuster) Adjust(item *ScorecardOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedScorecardOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardOverrideModifier = (*FlaggedScorecardOverrideAdjuster)(nil)

func (f *FlaggedScorecardOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardOverrideAdjuster) Adjust(item *ScorecardOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingScorecardOverrideAdjuster struct {
	Step float64
}

var _ ScorecardOverrideModifier = (*RoundingScorecardOverrideAdjuster)(nil)

func (r *RoundingScorecardOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardOverrideAdjuster) Adjust(item *ScorecardOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScorecardOverrideEngine runs the scorecard override steps in order and keeps a trace of each.
type ScorecardOverrideEngine struct {
	Steps   []ScorecardOverrideModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardOverrideEngine) Price(item *ScorecardOverride) float64 {
	current := item.EffectiveExposure()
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

func (s *ScorecardOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardOverrideEngine) EvaluateAll(items []*ScorecardOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScorecardOverrideEngine(flagsValue *flags.Registry) *ScorecardOverrideEngine {
	return &ScorecardOverrideEngine{
		Steps: []ScorecardOverrideModifier{
			&ScorecardOverrideAmountOffsetAdjuster{Weight: 1.0},
			&TieredScorecardOverrideAdjuster{
				Bounds: []float64{1763.0, 2083.0, 5011.0, 6472.0},
				Rates:  []float64{0.91, 1.13, 1.08, 0.91},
			},
			&PercentScorecardOverrideAdjuster{Percent: 10.7},
			&MinimumScorecardOverrideAdjuster{Minimum: 13.4},
			&FlaggedScorecardOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-override-primary",
				Percent: 3.4,
			},
			&RoundingScorecardOverrideAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 88176.7,
	}
}

// ScorecardOverrideReport totals of scorecard overrides by region.
type ScorecardOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardOverrideReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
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

func BuildScorecardOverrideReport(title string, items []*ScorecardOverride, clockValue clock.Clock) *ScorecardOverrideReport {
	groups := collections.GroupBy(items, func(entry *ScorecardOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScorecardOverride) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ScorecardOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScorecardOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyScorecardOverride names the band a scorecard override score falls in.
func ClassifyScorecardOverride(score float64) string {
	if score < 65.3 {
		return "watch"
	}
	if score < 77.2 {
		return "high"
	}
	if score < 98.0 {
		return "minimal"
	}
	return "elevated"
}

func ScorecardOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeScorecardOverrideCode puts a scorecard override code in its canonical SO- form.
func NormalizeScorecardOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SO-") {
		return clean
	}
	return fmt.Sprintf("SO-%v", strings.ReplaceAll(clean, " ", "-"))
}
