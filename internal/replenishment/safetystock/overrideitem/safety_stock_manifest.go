package overrideitem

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

// SafetyStockManifestStatus where a safety stock manifest is in its life cycle.
type SafetyStockManifestStatus string

const (
	SafetyStockManifestStatusDraft     SafetyStockManifestStatus = "draft"
	SafetyStockManifestStatusPending   SafetyStockManifestStatus = "pending"
	SafetyStockManifestStatusActive    SafetyStockManifestStatus = "active"
	SafetyStockManifestStatusSuspended SafetyStockManifestStatus = "suspended"
	SafetyStockManifestStatusClosed    SafetyStockManifestStatus = "closed"
)

// SafetyStockManifest is a safety stock manifest as the safety stock team keeps it.
type SafetyStockManifest struct {
	Code       string
	Title      string
	Segment    string
	UpdatedAt  int
	Attributes map[string]string
	Label      string
	Discount   float64
	Attempts   int
	Sequence   int
	Status     SafetyStockManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockManifest) IsTerminal() bool {
	switch s.Status {
	case SafetyStockManifestStatusClosed:
		return true
	}
	return false
}

func (s *SafetyStockManifest) CanMoveTo(next SafetyStockManifestStatus) bool {
	switch s.Status {
	case SafetyStockManifestStatusDraft:
		switch next {
		case SafetyStockManifestStatusSuspended, SafetyStockManifestStatusClosed:
			return true
		}
		return false
	case SafetyStockManifestStatusPending:
		return next == SafetyStockManifestStatusClosed
	case SafetyStockManifestStatusActive:
		return next == SafetyStockManifestStatusClosed
	case SafetyStockManifestStatusSuspended:
		switch next {
		case SafetyStockManifestStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockManifest) MoveTo(next SafetyStockManifestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock manifest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "safety stock manifest", s.Code)
}

func (s *SafetyStockManifest) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SafetyStockManifest) NetLoad() float64 {
	return math.Round((float64(s.Sequence)-float64(s.UpdatedAt))*100) / 100
}

func (s *SafetyStockManifest) Copy() *SafetyStockManifest {
	return &SafetyStockManifest{
		Code:       s.Code,
		Title:      s.Title,
		Segment:    s.Segment,
		UpdatedAt:  s.UpdatedAt,
		Attributes: s.Attributes,
		Label:      s.Label,
		Discount:   s.Discount,
		Attempts:   s.Attempts,
		Sequence:   s.Sequence,
		Status:     s.Status,
	}
}

func (s *SafetyStockManifest) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSafetyStockManifest starts a safety stock manifest in status draft.
func NewSafetyStockManifest(code string, title string) *SafetyStockManifest {
	return &SafetyStockManifest{
		Code:       code,
		Title:      title,
		Segment:    "",
		UpdatedAt:  0,
		Attributes: map[string]string{},
		Label:      "",
		Discount:   0.0,
		Attempts:   0,
		Sequence:   0,
		Status:     SafetyStockManifestStatusDraft,
	}
}

// SafetyStockManifestStore keeps safety stock manifests by code.
type SafetyStockManifestStore interface {
	Find(code string) (*SafetyStockManifest, bool)
	Save(item *SafetyStockManifest)
	Remove(code string) bool
	List() []*SafetyStockManifest
}

// MemorySafetyStockManifestStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockManifestStore struct {
	Items map[string]*SafetyStockManifest
	Order []string
}

var _ SafetyStockManifestStore = (*MemorySafetyStockManifestStore)(nil)

func (m *MemorySafetyStockManifestStore) Find(code string) (*SafetyStockManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockManifestStore) Save(item *SafetyStockManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockManifestStore) Remove(code string) bool {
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

func (m *MemorySafetyStockManifestStore) List() []*SafetyStockManifest {
	out := []*SafetyStockManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockManifestStore() SafetyStockManifestStore {
	return &MemorySafetyStockManifestStore{Items: map[string]*SafetyStockManifest{}, Order: []string{}}
}

// CachedSafetyStockManifestStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockManifestStore struct {
	Inner  SafetyStockManifestStore
	Cache  *cache.TTLCache[*SafetyStockManifest]
	Hits   int
	Misses int
}

var _ SafetyStockManifestStore = (*CachedSafetyStockManifestStore)(nil)

func (c *CachedSafetyStockManifestStore) Find(code string) (*SafetyStockManifest, bool) {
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

func (c *CachedSafetyStockManifestStore) Save(item *SafetyStockManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockManifestStore) List() []*SafetyStockManifest {
	return c.Inner.List()
}

func NewCachedSafetyStockManifestStore(inner SafetyStockManifestStore, ttl int, clockValue clock.Clock) SafetyStockManifestStore {
	return &CachedSafetyStockManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockManifestQuery selects safety stock manifests. Empty fields match all.
type SafetyStockManifestQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *SafetyStockManifestQuery) Matches(item *SafetyStockManifest) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockManifestQuery) Apply(items []*SafetyStockManifest) []*SafetyStockManifest {
	matched := collections.Filter(items, func(candidate *SafetyStockManifest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockManifests(store SafetyStockManifestStore, query *SafetyStockManifestQuery) []*SafetyStockManifest {
	return query.Apply(store.List())
}

// SafetyStockManifestStep is one step of the safety stock manifest calculation.
type SafetyStockManifestStep interface {
	Describe() string
	Adjust(item *SafetyStockManifest, value float64) float64
}

type FlaggedSafetyStockManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockManifestStep = (*FlaggedSafetyStockManifestAdjuster)(nil)

func (f *FlaggedSafetyStockManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockManifestAdjuster) Adjust(item *SafetyStockManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSafetyStockManifestAdjuster struct {
	Minimum float64
}

var _ SafetyStockManifestStep = (*MinimumSafetyStockManifestAdjuster)(nil)

func (m *MinimumSafetyStockManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockManifestAdjuster) Adjust(item *SafetyStockManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSafetyStockManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockManifestStep = (*TieredSafetyStockManifestAdjuster)(nil)

func (tssma *TieredSafetyStockManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssma.Bounds))
}

func (tssma *TieredSafetyStockManifestAdjuster) Adjust(item *SafetyStockManifest, value float64) float64 {
	for index := range len(tssma.Bounds) {
		if value <= tssma.Bounds[index] && index < len(tssma.Rates) {
			return value * tssma.Rates[index]
		}
	}
	return value
}

// SafetyStockManifestEngine runs the safety stock manifest steps in order and keeps a trace of each.
type SafetyStockManifestEngine struct {
	Steps   []SafetyStockManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockManifestEngine) Evaluate(item *SafetyStockManifest) float64 {
	current := item.NetLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockManifestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockManifestEngine) EvaluateAll(items []*SafetyStockManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSafetyStockManifestEngine(flagsValue *flags.Registry) *SafetyStockManifestEngine {
	return &SafetyStockManifestEngine{
		Steps: []SafetyStockManifestStep{
			&FlaggedSafetyStockManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-manifest-adaptive",
				Percent: -7.5,
			},
			&MinimumSafetyStockManifestAdjuster{Minimum: 36.5},
			&TieredSafetyStockManifestAdjuster{
				Bounds: []float64{4849.0, 7024.0, 9485.0},
				Rates:  []float64{0.83, 1.03, 1.07},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 78011.5,
	}
}

// SafetyStockManifestReport totals of safety stock manifests by segment.
type SafetyStockManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockManifestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"segment", "count", "total", "share"})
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

func BuildSafetyStockManifestReport(title string, items []*SafetyStockManifest, clockValue clock.Clock) *SafetyStockManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &SafetyStockManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSafetyStockManifest runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockManifest() int {
	policy := retry.DefaultPolicy("safety-stock-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SafetyStockManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
