package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardMappingStatus where a scorecard mapping is in its life cycle.
type ScorecardMappingStatus string

const (
	ScorecardMappingStatusIdle     ScorecardMappingStatus = "idle"
	ScorecardMappingStatusWarming  ScorecardMappingStatus = "warming"
	ScorecardMappingStatusReady    ScorecardMappingStatus = "ready"
	ScorecardMappingStatusDraining ScorecardMappingStatus = "draining"
	ScorecardMappingStatusStopped  ScorecardMappingStatus = "stopped"
)

// ScorecardMapping is a scorecard mapping as the scorecard team keeps it.
type ScorecardMapping struct {
	Code       string
	Label      string
	Notes      string
	OwnerID    string
	Budget     float64
	WindowDays int
	Archived   bool
	Status     ScorecardMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardMapping) IsTerminal() bool {
	switch s.Status {
	case ScorecardMappingStatusStopped:
		return true
	}
	return false
}

func (s *ScorecardMapping) CanMoveTo(next ScorecardMappingStatus) bool {
	switch s.Status {
	case ScorecardMappingStatusIdle:
		switch next {
		case ScorecardMappingStatusStopped:
			return true
		}
		return false
	case ScorecardMappingStatusWarming:
		return next == ScorecardMappingStatusDraining || next == ScorecardMappingStatusStopped
	case ScorecardMappingStatusReady:
		return next == ScorecardMappingStatusDraining || next == ScorecardMappingStatusStopped
	case ScorecardMappingStatusDraining:
		switch next {
		case ScorecardMappingStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardMapping) MoveTo(next ScorecardMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardMapping) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard mapping", s.Code)
}

func (s *ScorecardMapping) ProjectedVolume() float64 {
	return math.Round((s.Budget+float64(s.WindowDays))*100) / 100
}

func (s *ScorecardMapping) Copy() *ScorecardMapping {
	return &ScorecardMapping{
		Code:       s.Code,
		Label:      s.Label,
		Notes:      s.Notes,
		OwnerID:    s.OwnerID,
		Budget:     s.Budget,
		WindowDays: s.WindowDays,
		Archived:   s.Archived,
		Status:     s.Status,
	}
}

func (s *ScorecardMapping) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardMapping starts a scorecard mapping in status idle.
func NewScorecardMapping(code string, label string) *ScorecardMapping {
	return &ScorecardMapping{
		Code:       code,
		Label:      label,
		Notes:      "",
		OwnerID:    "",
		Budget:     0.0,
		WindowDays: 0,
		Archived:   false,
		Status:     ScorecardMappingStatusIdle,
	}
}

// ScorecardMappingStore keeps scorecard mappings by code.
type ScorecardMappingStore interface {
	Find(code string) (*ScorecardMapping, bool)
	Save(item *ScorecardMapping)
	Remove(code string) bool
	List() []*ScorecardMapping
}

// MemoryScorecardMappingStore keeps records in memory, in the order they were first saved.
type MemoryScorecardMappingStore struct {
	Items map[string]*ScorecardMapping
	Order []string
}

var _ ScorecardMappingStore = (*MemoryScorecardMappingStore)(nil)

func (m *MemoryScorecardMappingStore) Find(code string) (*ScorecardMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardMappingStore) Save(item *ScorecardMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardMappingStore) Remove(code string) bool {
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

func (m *MemoryScorecardMappingStore) List() []*ScorecardMapping {
	out := []*ScorecardMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardMappingStore() ScorecardMappingStore {
	return &MemoryScorecardMappingStore{Items: map[string]*ScorecardMapping{}, Order: []string{}}
}

// CachedScorecardMappingStore serves reads from a short-lived cache in front of another store.
type CachedScorecardMappingStore struct {
	Inner  ScorecardMappingStore
	Cache  *cache.TTLCache[*ScorecardMapping]
	Hits   int
	Misses int
}

var _ ScorecardMappingStore = (*CachedScorecardMappingStore)(nil)

func (c *CachedScorecardMappingStore) Find(code string) (*ScorecardMapping, bool) {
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

func (c *CachedScorecardMappingStore) Save(item *ScorecardMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardMappingStore) List() []*ScorecardMapping {
	return c.Inner.List()
}

func NewCachedScorecardMappingStore(inner ScorecardMappingStore, ttl int, clockValue clock.Clock) ScorecardMappingStore {
	return &CachedScorecardMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardMappingQuery selects scorecard mappings. Empty fields match all.
type ScorecardMappingQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *ScorecardMappingQuery) Matches(item *ScorecardMapping) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardMappingQuery) Apply(items []*ScorecardMapping) []*ScorecardMapping {
	matched := collections.Filter(items, func(candidate *ScorecardMapping) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardMappings(store ScorecardMappingStore, query *ScorecardMappingQuery) []*ScorecardMapping {
	return query.Apply(store.List())
}

// ScorecardMappingStep is one step of the scorecard mapping calculation.
type ScorecardMappingStep interface {
	Describe() string
	Adjust(item *ScorecardMapping, value float64) float64
}

type LabelScorecardMappingAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardMappingStep = (*LabelScorecardMappingAdjuster)(nil)

func (l *LabelScorecardMappingAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScorecardMappingAdjuster) Adjust(item *ScorecardMapping, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingScorecardMappingAdjuster struct {
	Step float64
}

var _ ScorecardMappingStep = (*RoundingScorecardMappingAdjuster)(nil)

func (r *RoundingScorecardMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardMappingAdjuster) Adjust(item *ScorecardMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedScorecardMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardMappingStep = (*FlaggedScorecardMappingAdjuster)(nil)

func (f *FlaggedScorecardMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardMappingAdjuster) Adjust(item *ScorecardMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapScorecardMappingAdjuster struct {
	Cap float64
}

var _ ScorecardMappingStep = (*CapScorecardMappingAdjuster)(nil)

func (c *CapScorecardMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardMappingAdjuster) Adjust(item *ScorecardMapping, value float64) float64 {
	return min(value, c.Cap)
}

// ScorecardMappingEngine runs the scorecard mapping steps in order and keeps a trace of each.
type ScorecardMappingEngine struct {
	Steps   []ScorecardMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardMappingEngine) Price(item *ScorecardMapping) float64 {
	current := item.ProjectedVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardMappingEngine) EvaluateAll(items []*ScorecardMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScorecardMappingEngine(flagsValue *flags.Registry) *ScorecardMappingEngine {
	return &ScorecardMappingEngine{
		Steps: []ScorecardMappingStep{
			&LabelScorecardMappingAdjuster{Factors: map[string]float64{"online": 1.37}},
			&RoundingScorecardMappingAdjuster{Step: 1.0},
			&FlaggedScorecardMappingAdjuster{Flags: flagsValue, Flag: "scorecard-mapping-batched", Percent: 1.2},
			&CapScorecardMappingAdjuster{Cap: 29137.0},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 22344.7,
	}
}

// ScorecardMappingView how screens and exports show a scorecard mapping.
type ScorecardMappingView struct {
	Code        string
	Label       string
	Notes       string
	OwnerID     string
	Budget      string
	WindowDays  string
	Archived    string
	StatusLabel string
}

func ToScorecardMappingView(item *ScorecardMapping) *ScorecardMappingView {
	return &ScorecardMappingView{
		Code:        item.Code,
		Label:       item.Label,
		Notes:       text.Truncate(item.Notes, 64),
		OwnerID:     text.Truncate(item.OwnerID, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		Archived:    fmt.Sprintf("%v", item.Archived),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardMappingViews(items []*ScorecardMapping) []*ScorecardMappingView {
	views := []*ScorecardMappingView{}
	for _, item := range items {
		views = append(views, ToScorecardMappingView(item))
	}
	return views
}

func SumScorecardMappingView(view *ScorecardMappingView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedBudget + float64(parsedWindowDays), nil
}

func ScorecardMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeScorecardMappingCode puts a scorecard mapping code in its canonical SM- form.
func NormalizeScorecardMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SM-") {
		return clean
	}
	return fmt.Sprintf("SM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ScorecardMappingBudgetFit counts how many amounts fit in a budget of 91521.0, in order.
func ScorecardMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91521.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyScorecardMapping names the band a scorecard mapping score falls in.
func ClassifyScorecardMapping(score float64) string {
	if score < 2.0 {
		return "medium"
	}
	if score < 28.7 {
		return "critical"
	}
	if score < 42.3 {
		return "ok"
	}
	return "high"
}
