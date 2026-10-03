package budget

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

// AdaptiveFeeMappingStatus where a adaptive fee mapping is in its life cycle.
type AdaptiveFeeMappingStatus string

const (
	AdaptiveFeeMappingStatusOpen     AdaptiveFeeMappingStatus = "open"
	AdaptiveFeeMappingStatusInReview AdaptiveFeeMappingStatus = "in_review"
	AdaptiveFeeMappingStatusResolved AdaptiveFeeMappingStatus = "resolved"
	AdaptiveFeeMappingStatusReopened AdaptiveFeeMappingStatus = "reopened"
	AdaptiveFeeMappingStatusArchived AdaptiveFeeMappingStatus = "archived"
)

// AdaptiveFeeMapping is one adaptive fee mapping, with what the planners need to act on it.
type AdaptiveFeeMapping struct {
	Code         string
	Title        string
	Brand        string
	LeadTimeDays int
	Segment      string
	Checksum     string
	Status       AdaptiveFeeMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveFeeMapping) IsTerminal() bool {
	switch a.Status {
	case AdaptiveFeeMappingStatusArchived:
		return true
	}
	return false
}

func (a *AdaptiveFeeMapping) CanMoveTo(next AdaptiveFeeMappingStatus) bool {
	switch a.Status {
	case AdaptiveFeeMappingStatusOpen:
		switch next {
		case AdaptiveFeeMappingStatusReopened, AdaptiveFeeMappingStatusArchived:
			return true
		}
		return false
	case AdaptiveFeeMappingStatusInReview:
		switch next {
		case AdaptiveFeeMappingStatusReopened, AdaptiveFeeMappingStatusArchived:
			return true
		}
		return false
	case AdaptiveFeeMappingStatusResolved:
		switch next {
		case AdaptiveFeeMappingStatusReopened:
			return true
		}
		return false
	case AdaptiveFeeMappingStatusReopened:
		switch next {
		case AdaptiveFeeMappingStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveFeeMapping) MoveTo(next AdaptiveFeeMappingStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive fee mapping %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveFeeMapping) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Title)
}

func (a *AdaptiveFeeMapping) MeasuredValue() float64 {
	return float64(a.LeadTimeDays)
}

func (a *AdaptiveFeeMapping) Copy() *AdaptiveFeeMapping {
	return &AdaptiveFeeMapping{
		Code:         a.Code,
		Title:        a.Title,
		Brand:        a.Brand,
		LeadTimeDays: a.LeadTimeDays,
		Segment:      a.Segment,
		Checksum:     a.Checksum,
		Status:       a.Status,
	}
}

func (a *AdaptiveFeeMapping) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAdaptiveFeeMapping starts a adaptive fee mapping in status open.
func NewAdaptiveFeeMapping(code string, title string) *AdaptiveFeeMapping {
	return &AdaptiveFeeMapping{
		Code:         code,
		Title:        title,
		Brand:        "",
		LeadTimeDays: 0,
		Segment:      "",
		Checksum:     "",
		Status:       AdaptiveFeeMappingStatusOpen,
	}
}

// AdaptiveFeeMappingStore keeps adaptive fee mappings by code.
type AdaptiveFeeMappingStore interface {
	Find(code string) (*AdaptiveFeeMapping, bool)
	Save(item *AdaptiveFeeMapping)
	Remove(code string) bool
	List() []*AdaptiveFeeMapping
}

// MemoryAdaptiveFeeMappingStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveFeeMappingStore struct {
	Items map[string]*AdaptiveFeeMapping
	Order []string
}

var _ AdaptiveFeeMappingStore = (*MemoryAdaptiveFeeMappingStore)(nil)

func (m *MemoryAdaptiveFeeMappingStore) Find(code string) (*AdaptiveFeeMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveFeeMappingStore) Save(item *AdaptiveFeeMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveFeeMappingStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveFeeMappingStore) List() []*AdaptiveFeeMapping {
	out := []*AdaptiveFeeMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveFeeMappingStore() AdaptiveFeeMappingStore {
	return &MemoryAdaptiveFeeMappingStore{Items: map[string]*AdaptiveFeeMapping{}, Order: []string{}}
}

// CachedAdaptiveFeeMappingStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveFeeMappingStore struct {
	Inner  AdaptiveFeeMappingStore
	Cache  *cache.TTLCache[*AdaptiveFeeMapping]
	Hits   int
	Misses int
}

var _ AdaptiveFeeMappingStore = (*CachedAdaptiveFeeMappingStore)(nil)

func (c *CachedAdaptiveFeeMappingStore) Find(code string) (*AdaptiveFeeMapping, bool) {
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

func (c *CachedAdaptiveFeeMappingStore) Save(item *AdaptiveFeeMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveFeeMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveFeeMappingStore) List() []*AdaptiveFeeMapping {
	return c.Inner.List()
}

func NewCachedAdaptiveFeeMappingStore(inner AdaptiveFeeMappingStore, ttl int, clockValue clock.Clock) AdaptiveFeeMappingStore {
	return &CachedAdaptiveFeeMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveFeeMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveFeeMappingQuery selects adaptive fee mappings. Empty fields match all.
type AdaptiveFeeMappingQuery struct {
	Segment         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (a *AdaptiveFeeMappingQuery) Matches(item *AdaptiveFeeMapping) bool {
	if a.Segment != "" && text.Normalize(item.Segment) != text.Normalize(a.Segment) {
		return false
	}
	if item.LeadTimeDays < a.MinLeadTimeDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveFeeMappingQuery) Apply(items []*AdaptiveFeeMapping) []*AdaptiveFeeMapping {
	matched := collections.Filter(items, func(candidate *AdaptiveFeeMapping) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveFeeMappings(store AdaptiveFeeMappingStore, query *AdaptiveFeeMappingQuery) []*AdaptiveFeeMapping {
	return query.Apply(store.List())
}

// AdaptiveFeeMappingModifier is one step of the adaptive fee mapping calculation.
type AdaptiveFeeMappingModifier interface {
	Describe() string
	Adjust(item *AdaptiveFeeMapping, value float64) float64
}

type FlaggedAdaptiveFeeMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveFeeMappingModifier = (*FlaggedAdaptiveFeeMappingAdjuster)(nil)

func (f *FlaggedAdaptiveFeeMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveFeeMappingAdjuster) Adjust(item *AdaptiveFeeMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentAdaptiveFeeMappingAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveFeeMappingModifier = (*SegmentAdaptiveFeeMappingAdjuster)(nil)

func (s *SegmentAdaptiveFeeMappingAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentAdaptiveFeeMappingAdjuster) Adjust(item *AdaptiveFeeMapping, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AdaptiveFeeMappingLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveFeeMappingModifier = (*AdaptiveFeeMappingLeadTimeDaysOffsetAdjuster)(nil)

func (a *AdaptiveFeeMappingLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", a.Weight)
}

func (a *AdaptiveFeeMappingLeadTimeDaysOffsetAdjuster) Adjust(item *AdaptiveFeeMapping, value float64) float64 {
	return value + float64(item.LeadTimeDays)*a.Weight
}

// AdaptiveFeeMappingEngine runs the adaptive fee mapping steps in order and keeps a trace of each.
type AdaptiveFeeMappingEngine struct {
	Steps   []AdaptiveFeeMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveFeeMappingEngine) Evaluate(item *AdaptiveFeeMapping) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveFeeMappingEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveFeeMappingEngine) EvaluateAll(items []*AdaptiveFeeMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptiveFeeMappingEngine(flagsValue *flags.Registry) *AdaptiveFeeMappingEngine {
	return &AdaptiveFeeMappingEngine{
		Steps: []AdaptiveFeeMappingModifier{
			&FlaggedAdaptiveFeeMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-fee-mapping-strict",
				Percent: -9.8,
			},
			&SegmentAdaptiveFeeMappingAdjuster{
				Factors: map[string]float64{"retail": 0.81, "central": 0.76, "online": 1.31},
			},
			&AdaptiveFeeMappingLeadTimeDaysOffsetAdjuster{Weight: 0.37},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 3537.1,
	}
}

// AdaptiveFeeMappingReport totals of adaptive fee mappings by segment.
type AdaptiveFeeMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveFeeMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveFeeMappingReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"segment", "count", "total", "share"})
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

func BuildAdaptiveFeeMappingReport(title string, items []*AdaptiveFeeMapping, clockValue clock.Clock) *AdaptiveFeeMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AdaptiveFeeMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AdaptiveFeeMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// NormalizeAdaptiveFeeMappingCode puts a adaptive fee mapping code in its canonical AFM- form.
func NormalizeAdaptiveFeeMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AFM-") {
		return clean
	}
	return fmt.Sprintf("AFM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyAdaptiveFeeMapping names the band a adaptive fee mapping score falls in.
func ClassifyAdaptiveFeeMapping(score float64) string {
	if score < 21.0 {
		return "ok"
	}
	if score < 43.4 {
		return "critical"
	}
	if score < 82.8 {
		return "high"
	}
	return "elevated"
}

func MergeAdaptiveFeeMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
