// Package preference holds the shrink preference records of storeops's shrink work, and the rules, stores,
// and calculations around them.
package preference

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

// ShrinkPreferenceStatus where a shrink preference is in its life cycle.
type ShrinkPreferenceStatus string

const (
	ShrinkPreferenceStatusRequested ShrinkPreferenceStatus = "requested"
	ShrinkPreferenceStatusGranted   ShrinkPreferenceStatus = "granted"
	ShrinkPreferenceStatusRevoked   ShrinkPreferenceStatus = "revoked"
	ShrinkPreferenceStatusExpired   ShrinkPreferenceStatus = "expired"
)

// ShrinkPreference is the record of a shrink preference and its current status.
type ShrinkPreference struct {
	Code         string
	Name         string
	Archived     bool
	ReorderPoint int
	OwnerID      string
	Status       ShrinkPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkPreference) IsTerminal() bool {
	switch s.Status {
	case ShrinkPreferenceStatusExpired:
		return true
	}
	return false
}

func (s *ShrinkPreference) CanMoveTo(next ShrinkPreferenceStatus) bool {
	switch s.Status {
	case ShrinkPreferenceStatusRequested:
		return next == ShrinkPreferenceStatusGranted || next == ShrinkPreferenceStatusRevoked
	case ShrinkPreferenceStatusGranted:
		return next == ShrinkPreferenceStatusRevoked || next == ShrinkPreferenceStatusExpired
	case ShrinkPreferenceStatusRevoked:
		return next == ShrinkPreferenceStatusExpired
	}
	return false
}

func (s *ShrinkPreference) MoveTo(next ShrinkPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkPreference) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ShrinkPreference) MeasuredValue() float64 {
	return float64(s.ReorderPoint)
}

func (s *ShrinkPreference) Copy() *ShrinkPreference {
	return &ShrinkPreference{
		Code:         s.Code,
		Name:         s.Name,
		Archived:     s.Archived,
		ReorderPoint: s.ReorderPoint,
		OwnerID:      s.OwnerID,
		Status:       s.Status,
	}
}

func (s *ShrinkPreference) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkPreference starts a shrink preference in status requested.
func NewShrinkPreference(code string, name string) *ShrinkPreference {
	return &ShrinkPreference{
		Code:         code,
		Name:         name,
		Archived:     false,
		ReorderPoint: 0,
		OwnerID:      "",
		Status:       ShrinkPreferenceStatusRequested,
	}
}

// ShrinkPreferenceRule is a rule a shrink preference must pass. Check returns its problems, or none.
type ShrinkPreferenceRule interface {
	Check(item *ShrinkPreference) []string
}

type ShrinkPreferenceArchivedGuardRule struct {
	Limit int
}

var _ ShrinkPreferenceRule = (*ShrinkPreferenceArchivedGuardRule)(nil)

func (s *ShrinkPreferenceArchivedGuardRule) Check(item *ShrinkPreference) []string {
	if item.Archived && item.ReorderPoint > s.Limit {
		return []string{fmt.Sprintf("reorder point %v exceeds %v while archived", item.ReorderPoint, s.Limit)}
	}
	return []string{}
}

type ShrinkPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkPreferenceRule = (*ShrinkPreferenceCodeLengthRule)(nil)

func (s *ShrinkPreferenceCodeLengthRule) Check(item *ShrinkPreference) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkPreferenceRequiredNameRule struct {
	Message string
}

var _ ShrinkPreferenceRule = (*ShrinkPreferenceRequiredNameRule)(nil)

func (s *ShrinkPreferenceRequiredNameRule) Check(item *ShrinkPreference) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkPreferenceRequiredOwnerIDRule struct {
	Message string
}

var _ ShrinkPreferenceRule = (*ShrinkPreferenceRequiredOwnerIDRule)(nil)

func (s *ShrinkPreferenceRequiredOwnerIDRule) Check(item *ShrinkPreference) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkPreferenceAllowedCodeRule struct {
	Allowed []string
}

var _ ShrinkPreferenceRule = (*ShrinkPreferenceAllowedCodeRule)(nil)

func (s *ShrinkPreferenceAllowedCodeRule) Check(item *ShrinkPreference) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

// ShrinkPreferenceValidator runs every rule of a shrink preference.
type ShrinkPreferenceValidator struct {
	Rules []ShrinkPreferenceRule
}

func (s *ShrinkPreferenceValidator) Validate(item *ShrinkPreference) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShrinkPreferenceValidator) RequireValid(item *ShrinkPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkPreferenceValidator) ValidateAll(items []*ShrinkPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkPreferenceValidator() *ShrinkPreferenceValidator {
	return &ShrinkPreferenceValidator{
		Rules: []ShrinkPreferenceRule{
			&ShrinkPreferenceArchivedGuardRule{Limit: 16},
			&ShrinkPreferenceCodeLengthRule{MaxLength: 80},
			&ShrinkPreferenceRequiredNameRule{Message: "shrink preference needs this field"},
			&ShrinkPreferenceRequiredOwnerIDRule{Message: "shrink preference needs a value"},
			&ShrinkPreferenceAllowedCodeRule{Allowed: []string{"batched", "weighted"}},
		},
	}
}

// ShrinkPreferenceStore keeps shrink preferences by code.
type ShrinkPreferenceStore interface {
	Find(code string) (*ShrinkPreference, bool)
	Save(item *ShrinkPreference)
	Remove(code string) bool
	List() []*ShrinkPreference
}

// MemoryShrinkPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryShrinkPreferenceStore struct {
	Items map[string]*ShrinkPreference
	Order []string
}

var _ ShrinkPreferenceStore = (*MemoryShrinkPreferenceStore)(nil)

func (m *MemoryShrinkPreferenceStore) Find(code string) (*ShrinkPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkPreferenceStore) Save(item *ShrinkPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkPreferenceStore) Remove(code string) bool {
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

func (m *MemoryShrinkPreferenceStore) List() []*ShrinkPreference {
	out := []*ShrinkPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkPreferenceStore() ShrinkPreferenceStore {
	return &MemoryShrinkPreferenceStore{Items: map[string]*ShrinkPreference{}, Order: []string{}}
}

// CachedShrinkPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedShrinkPreferenceStore struct {
	Inner  ShrinkPreferenceStore
	Cache  *cache.TTLCache[*ShrinkPreference]
	Hits   int
	Misses int
}

var _ ShrinkPreferenceStore = (*CachedShrinkPreferenceStore)(nil)

func (c *CachedShrinkPreferenceStore) Find(code string) (*ShrinkPreference, bool) {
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

func (c *CachedShrinkPreferenceStore) Save(item *ShrinkPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkPreferenceStore) List() []*ShrinkPreference {
	return c.Inner.List()
}

func NewCachedShrinkPreferenceStore(inner ShrinkPreferenceStore, ttl int, clockValue clock.Clock) ShrinkPreferenceStore {
	return &CachedShrinkPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkPreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkPreferenceQuery selects shrink preferences. Empty fields match all.
type ShrinkPreferenceQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *ShrinkPreferenceQuery) Matches(item *ShrinkPreference) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkPreferenceQuery) Apply(items []*ShrinkPreference) []*ShrinkPreference {
	matched := collections.Filter(items, func(candidate *ShrinkPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkPreferences(store ShrinkPreferenceStore, query *ShrinkPreferenceQuery) []*ShrinkPreference {
	return query.Apply(store.List())
}

// ShrinkPreferenceAdjuster is one step of the shrink preference calculation.
type ShrinkPreferenceAdjuster interface {
	Describe() string
	Adjust(item *ShrinkPreference, value float64) float64
}

type FlaggedShrinkPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkPreferenceAdjuster = (*FlaggedShrinkPreferenceAdjuster)(nil)

func (f *FlaggedShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkPreferenceAdjuster) Adjust(item *ShrinkPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredShrinkPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkPreferenceAdjuster = (*TieredShrinkPreferenceAdjuster)(nil)

func (tspa *TieredShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredShrinkPreferenceAdjuster) Adjust(item *ShrinkPreference, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

type CapShrinkPreferenceAdjuster struct {
	Cap float64
}

var _ ShrinkPreferenceAdjuster = (*CapShrinkPreferenceAdjuster)(nil)

func (c *CapShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkPreferenceAdjuster) Adjust(item *ShrinkPreference, value float64) float64 {
	return min(value, c.Cap)
}

type PercentShrinkPreferenceAdjuster struct {
	Percent float64
}

var _ ShrinkPreferenceAdjuster = (*PercentShrinkPreferenceAdjuster)(nil)

func (p *PercentShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkPreferenceAdjuster) Adjust(item *ShrinkPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ShrinkPreferenceEngine runs the shrink preference steps in order and keeps a trace of each.
type ShrinkPreferenceEngine struct {
	Steps   []ShrinkPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkPreferenceEngine) Price(item *ShrinkPreference) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkPreferenceEngine) EvaluateAll(items []*ShrinkPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShrinkPreferenceEngine(flagsValue *flags.Registry) *ShrinkPreferenceEngine {
	return &ShrinkPreferenceEngine{
		Steps: []ShrinkPreferenceAdjuster{
			&FlaggedShrinkPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "shrink-preference-rolling",
				Percent: -9.3,
			},
			&TieredShrinkPreferenceAdjuster{Bounds: []float64{107.0, 232.0}, Rates: []float64{0.97, 0.85}},
			&CapShrinkPreferenceAdjuster{Cap: 2760.0},
			&PercentShrinkPreferenceAdjuster{Percent: 4.0},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 78409.7,
	}
}

// ShrinkPreferenceReport totals of shrink preferences by name.
type ShrinkPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkPreferenceReport) Render() string {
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

func BuildShrinkPreferenceReport(title string, items []*ShrinkPreference, clockValue clock.Clock) *ShrinkPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ShrinkPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyShrinkPreference names the band a shrink preference score falls in.
func ClassifyShrinkPreference(score float64) string {
	if score < 20.8 {
		return "high"
	}
	if score < 25.2 {
		return "watch"
	}
	if score < 50.7 {
		return "minimal"
	}
	if score < 91.4 {
		return "critical"
	}
	return "elevated"
}

func MergeShrinkPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShrinkPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
