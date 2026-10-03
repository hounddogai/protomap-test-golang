package manifest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkSnapshotStatus where a shrink snapshot is in its life cycle.
type ShrinkSnapshotStatus string

const (
	ShrinkSnapshotStatusNew     ShrinkSnapshotStatus = "new"
	ShrinkSnapshotStatusQueued  ShrinkSnapshotStatus = "queued"
	ShrinkSnapshotStatusRunning ShrinkSnapshotStatus = "running"
	ShrinkSnapshotStatusDone    ShrinkSnapshotStatus = "done"
	ShrinkSnapshotStatusFailed  ShrinkSnapshotStatus = "failed"
)

// ShrinkSnapshot is a shrink snapshot. Its code is unique within a tenant.
type ShrinkSnapshot struct {
	Code        string
	Label       string
	Currency    string
	Revision    int
	MarginRate  float64
	ExternalRef string
	Rate        float64
	Active      bool
	SKU         string
	Archived    bool
	Channel     string
	Status      ShrinkSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkSnapshot) IsTerminal() bool {
	switch s.Status {
	case ShrinkSnapshotStatusFailed:
		return true
	}
	return false
}

func (s *ShrinkSnapshot) CanMoveTo(next ShrinkSnapshotStatus) bool {
	switch s.Status {
	case ShrinkSnapshotStatusNew:
		switch next {
		case ShrinkSnapshotStatusQueued, ShrinkSnapshotStatusDone:
			return true
		}
		return false
	case ShrinkSnapshotStatusQueued:
		return next == ShrinkSnapshotStatusRunning || next == ShrinkSnapshotStatusFailed
	case ShrinkSnapshotStatusRunning:
		return next == ShrinkSnapshotStatusFailed
	case ShrinkSnapshotStatusDone:
		return next == ShrinkSnapshotStatusFailed
	}
	return false
}

func (s *ShrinkSnapshot) MoveTo(next ShrinkSnapshotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink snapshot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ShrinkSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ShrinkSnapshot) AdjustedValue() float64 {
	return math.Round(float64(s.Revision)*s.MarginRate*100) / 100
}

func (s *ShrinkSnapshot) Copy() *ShrinkSnapshot {
	return &ShrinkSnapshot{
		Code:        s.Code,
		Label:       s.Label,
		Currency:    s.Currency,
		Revision:    s.Revision,
		MarginRate:  s.MarginRate,
		ExternalRef: s.ExternalRef,
		Rate:        s.Rate,
		Active:      s.Active,
		SKU:         s.SKU,
		Archived:    s.Archived,
		Channel:     s.Channel,
		Status:      s.Status,
	}
}

func (s *ShrinkSnapshot) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewShrinkSnapshot starts a shrink snapshot in status new.
func NewShrinkSnapshot(code string, label string) *ShrinkSnapshot {
	return &ShrinkSnapshot{
		Code:        code,
		Label:       label,
		Currency:    "",
		Revision:    0,
		MarginRate:  0.0,
		ExternalRef: "",
		Rate:        0.0,
		Active:      false,
		SKU:         "",
		Archived:    false,
		Channel:     "",
		Status:      ShrinkSnapshotStatusNew,
	}
}

// ShrinkSnapshotRule is a rule a shrink snapshot must pass. Check returns its problems, or none.
type ShrinkSnapshotRule interface {
	Check(item *ShrinkSnapshot) []string
}

type ShrinkSnapshotCodePrefixRule struct {
	Prefix string
}

var _ ShrinkSnapshotRule = (*ShrinkSnapshotCodePrefixRule)(nil)

func (s *ShrinkSnapshotCodePrefixRule) Check(item *ShrinkSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkSnapshotRevisionRangeRule struct {
	Min int
	Max int
}

var _ ShrinkSnapshotRule = (*ShrinkSnapshotRevisionRangeRule)(nil)

func (s *ShrinkSnapshotRevisionRangeRule) Check(item *ShrinkSnapshot) []string {
	value := item.Revision
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkSnapshotRequiredLabelRule struct {
	Message string
}

var _ ShrinkSnapshotRule = (*ShrinkSnapshotRequiredLabelRule)(nil)

func (s *ShrinkSnapshotRequiredLabelRule) Check(item *ShrinkSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShrinkSnapshotValidator runs every rule of a shrink snapshot.
type ShrinkSnapshotValidator struct {
	Rules []ShrinkSnapshotRule
}

func (s *ShrinkSnapshotValidator) Validate(item *ShrinkSnapshot) []string {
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

func (s *ShrinkSnapshotValidator) RequireValid(item *ShrinkSnapshot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkSnapshotValidator) ValidateAll(items []*ShrinkSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkSnapshotValidator() *ShrinkSnapshotValidator {
	return &ShrinkSnapshotValidator{
		Rules: []ShrinkSnapshotRule{
			&ShrinkSnapshotCodePrefixRule{Prefix: "Q"},
			&ShrinkSnapshotRevisionRangeRule{Min: 32, Max: 64},
			&ShrinkSnapshotRequiredLabelRule{Message: "shrink snapshot needs a value"},
		},
	}
}

// ShrinkSnapshotStore keeps shrink snapshots by code.
type ShrinkSnapshotStore interface {
	Find(code string) (*ShrinkSnapshot, bool)
	Save(item *ShrinkSnapshot)
	Remove(code string) bool
	List() []*ShrinkSnapshot
}

// MemoryShrinkSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryShrinkSnapshotStore struct {
	Items map[string]*ShrinkSnapshot
	Order []string
}

var _ ShrinkSnapshotStore = (*MemoryShrinkSnapshotStore)(nil)

func (m *MemoryShrinkSnapshotStore) Find(code string) (*ShrinkSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkSnapshotStore) Save(item *ShrinkSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkSnapshotStore) Remove(code string) bool {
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

func (m *MemoryShrinkSnapshotStore) List() []*ShrinkSnapshot {
	out := []*ShrinkSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkSnapshotStore() ShrinkSnapshotStore {
	return &MemoryShrinkSnapshotStore{Items: map[string]*ShrinkSnapshot{}, Order: []string{}}
}

// CachedShrinkSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedShrinkSnapshotStore struct {
	Inner  ShrinkSnapshotStore
	Cache  *cache.TTLCache[*ShrinkSnapshot]
	Hits   int
	Misses int
}

var _ ShrinkSnapshotStore = (*CachedShrinkSnapshotStore)(nil)

func (c *CachedShrinkSnapshotStore) Find(code string) (*ShrinkSnapshot, bool) {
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

func (c *CachedShrinkSnapshotStore) Save(item *ShrinkSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkSnapshotStore) List() []*ShrinkSnapshot {
	return c.Inner.List()
}

func NewCachedShrinkSnapshotStore(inner ShrinkSnapshotStore, ttl int, clockValue clock.Clock) ShrinkSnapshotStore {
	return &CachedShrinkSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkSnapshot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkSnapshotQuery selects shrink snapshots. Empty fields match all.
type ShrinkSnapshotQuery struct {
	Channel  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (s *ShrinkSnapshotQuery) Matches(item *ShrinkSnapshot) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.Rate < s.MinRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkSnapshotQuery) Apply(items []*ShrinkSnapshot) []*ShrinkSnapshot {
	matched := collections.Filter(items, func(candidate *ShrinkSnapshot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkSnapshots(store ShrinkSnapshotStore, query *ShrinkSnapshotQuery) []*ShrinkSnapshot {
	return query.Apply(store.List())
}

// ShrinkSnapshotAdjuster is one step of the shrink snapshot calculation.
type ShrinkSnapshotAdjuster interface {
	Describe() string
	Adjust(item *ShrinkSnapshot, value float64) float64
}

type TieredShrinkSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkSnapshotAdjuster = (*TieredShrinkSnapshotAdjuster)(nil)

func (tssa *TieredShrinkSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredShrinkSnapshotAdjuster) Adjust(item *ShrinkSnapshot, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type RoundingShrinkSnapshotAdjuster struct {
	Step float64
}

var _ ShrinkSnapshotAdjuster = (*RoundingShrinkSnapshotAdjuster)(nil)

func (r *RoundingShrinkSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkSnapshotAdjuster) Adjust(item *ShrinkSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedShrinkSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkSnapshotAdjuster = (*FlaggedShrinkSnapshotAdjuster)(nil)

func (f *FlaggedShrinkSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkSnapshotAdjuster) Adjust(item *ShrinkSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentShrinkSnapshotAdjuster struct {
	Percent float64
}

var _ ShrinkSnapshotAdjuster = (*PercentShrinkSnapshotAdjuster)(nil)

func (p *PercentShrinkSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkSnapshotAdjuster) Adjust(item *ShrinkSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelShrinkSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkSnapshotAdjuster = (*ChannelShrinkSnapshotAdjuster)(nil)

func (c *ChannelShrinkSnapshotAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelShrinkSnapshotAdjuster) Adjust(item *ShrinkSnapshot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShrinkSnapshotEngine runs the shrink snapshot steps in order and keeps a trace of each.
type ShrinkSnapshotEngine struct {
	Steps   []ShrinkSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkSnapshotEngine) Evaluate(item *ShrinkSnapshot) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkSnapshotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkSnapshotEngine) EvaluateAll(items []*ShrinkSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShrinkSnapshotEngine(flagsValue *flags.Registry) *ShrinkSnapshotEngine {
	return &ShrinkSnapshotEngine{
		Steps: []ShrinkSnapshotAdjuster{
			&TieredShrinkSnapshotAdjuster{
				Bounds: []float64{774.0, 815.0, 3838.0, 8837.0},
				Rates:  []float64{1.02, 1.15, 1.16, 1.13},
			},
			&RoundingShrinkSnapshotAdjuster{Step: 5.0},
			&FlaggedShrinkSnapshotAdjuster{Flags: flagsValue, Flag: "shrink-snapshot-pending", Percent: -4.7},
			&PercentShrinkSnapshotAdjuster{Percent: 1.1},
			&ChannelShrinkSnapshotAdjuster{Factors: map[string]float64{"east": 1.31}},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 52285.9,
	}
}

// NormalizeShrinkSnapshotCode puts a shrink snapshot code in its canonical SS- form.
func NormalizeShrinkSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SS-") {
		return clean
	}
	return fmt.Sprintf("SS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeShrinkSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShrinkSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyShrinkSnapshot names the band a shrink snapshot score falls in.
func ClassifyShrinkSnapshot(score float64) string {
	if score < 4.6 {
		return "elevated"
	}
	if score < 9.7 {
		return "watch"
	}
	if score < 25.7 {
		return "high"
	}
	if score < 71.4 {
		return "ok"
	}
	return "medium"
}
