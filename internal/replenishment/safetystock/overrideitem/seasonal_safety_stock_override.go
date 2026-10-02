// Package overrideitem holds the seasonal safety stock override records of replenishment's safety stock work,
// and the rules, stores, and calculations around them.
package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalSafetyStockOverrideStatus where a seasonal safety stock override is in its life cycle.
type SeasonalSafetyStockOverrideStatus string

const (
	SeasonalSafetyStockOverrideStatusRequested SeasonalSafetyStockOverrideStatus = "requested"
	SeasonalSafetyStockOverrideStatusGranted   SeasonalSafetyStockOverrideStatus = "granted"
	SeasonalSafetyStockOverrideStatusRevoked   SeasonalSafetyStockOverrideStatus = "revoked"
	SeasonalSafetyStockOverrideStatusExpired   SeasonalSafetyStockOverrideStatus = "expired"
)

// SeasonalSafetyStockOverride is a seasonal safety stock override as the safety stock team keeps it.
type SeasonalSafetyStockOverride struct {
	Code     string
	Name     string
	Ceiling  float64
	Priority int
	OwnerID  string
	Status   SeasonalSafetyStockOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalSafetyStockOverride) IsTerminal() bool {
	switch s.Status {
	case SeasonalSafetyStockOverrideStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalSafetyStockOverride) CanMoveTo(next SeasonalSafetyStockOverrideStatus) bool {
	switch s.Status {
	case SeasonalSafetyStockOverrideStatusRequested:
		return next == SeasonalSafetyStockOverrideStatusGranted || next == SeasonalSafetyStockOverrideStatusRevoked
	case SeasonalSafetyStockOverrideStatusGranted:
		switch next {
		case SeasonalSafetyStockOverrideStatusRevoked, SeasonalSafetyStockOverrideStatusExpired:
			return true
		}
		return false
	case SeasonalSafetyStockOverrideStatusRevoked:
		return next == SeasonalSafetyStockOverrideStatusExpired
	}
	return false
}

func (s *SeasonalSafetyStockOverride) MoveTo(next SeasonalSafetyStockOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal safety stock override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalSafetyStockOverride) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SeasonalSafetyStockOverride) EffectiveVolume() float64 {
	return math.Round((float64(s.Priority)-s.Ceiling)*100) / 100
}

func (s *SeasonalSafetyStockOverride) Copy() *SeasonalSafetyStockOverride {
	return &SeasonalSafetyStockOverride{
		Code:     s.Code,
		Name:     s.Name,
		Ceiling:  s.Ceiling,
		Priority: s.Priority,
		OwnerID:  s.OwnerID,
		Status:   s.Status,
	}
}

func (s *SeasonalSafetyStockOverride) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSeasonalSafetyStockOverride starts a seasonal safety stock override in status requested.
func NewSeasonalSafetyStockOverride(code string, name string) *SeasonalSafetyStockOverride {
	return &SeasonalSafetyStockOverride{
		Code:     code,
		Name:     name,
		Ceiling:  0.0,
		Priority: 0,
		OwnerID:  "",
		Status:   SeasonalSafetyStockOverrideStatusRequested,
	}
}

// SeasonalSafetyStockOverrideRule is a rule a seasonal safety stock override must pass. Check returns its
// problems, or none.
type SeasonalSafetyStockOverrideRule interface {
	Check(item *SeasonalSafetyStockOverride) []string
}

type SeasonalSafetyStockOverrideRequiredNameRule struct {
	Message string
}

var _ SeasonalSafetyStockOverrideRule = (*SeasonalSafetyStockOverrideRequiredNameRule)(nil)

func (s *SeasonalSafetyStockOverrideRequiredNameRule) Check(item *SeasonalSafetyStockOverride) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalSafetyStockOverrideCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalSafetyStockOverrideRule = (*SeasonalSafetyStockOverrideCeilingRangeRule)(nil)

func (s *SeasonalSafetyStockOverrideCeilingRangeRule) Check(item *SeasonalSafetyStockOverride) []string {
	value := item.Ceiling
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalSafetyStockOverrideRequiredCodeRule struct {
	Message string
}

var _ SeasonalSafetyStockOverrideRule = (*SeasonalSafetyStockOverrideRequiredCodeRule)(nil)

func (s *SeasonalSafetyStockOverrideRequiredCodeRule) Check(item *SeasonalSafetyStockOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalSafetyStockOverrideAllowedNameRule struct {
	Allowed []string
}

var _ SeasonalSafetyStockOverrideRule = (*SeasonalSafetyStockOverrideAllowedNameRule)(nil)

func (s *SeasonalSafetyStockOverrideAllowedNameRule) Check(item *SeasonalSafetyStockOverride) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is blocked", item.Name)}
	}
	return []string{}
}

// SeasonalSafetyStockOverrideValidator runs every rule of a seasonal safety stock override.
type SeasonalSafetyStockOverrideValidator struct {
	Rules []SeasonalSafetyStockOverrideRule
}

func (s *SeasonalSafetyStockOverrideValidator) Validate(item *SeasonalSafetyStockOverride) []string {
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

func (s *SeasonalSafetyStockOverrideValidator) RequireValid(item *SeasonalSafetyStockOverride) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalSafetyStockOverrideValidator) ValidateAll(items []*SeasonalSafetyStockOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalSafetyStockOverrideValidator() *SeasonalSafetyStockOverrideValidator {
	return &SeasonalSafetyStockOverrideValidator{
		Rules: []SeasonalSafetyStockOverrideRule{
			&SeasonalSafetyStockOverrideRequiredNameRule{
				Message: "seasonal safety stock override needs this field",
			},
			&SeasonalSafetyStockOverrideCeilingRangeRule{Min: 2.0, Max: 2240.9},
			&SeasonalSafetyStockOverrideRequiredCodeRule{
				Message: "seasonal safety stock override needs this field",
			},
			&SeasonalSafetyStockOverrideAllowedNameRule{Allowed: []string{"legacy"}},
		},
	}
}

// SeasonalSafetyStockOverrideStore keeps seasonal safety stock overrides by code.
type SeasonalSafetyStockOverrideStore interface {
	Find(code string) (*SeasonalSafetyStockOverride, bool)
	Save(item *SeasonalSafetyStockOverride)
	Remove(code string) bool
	List() []*SeasonalSafetyStockOverride
}

// MemorySeasonalSafetyStockOverrideStore keeps records in memory, in the order they were first saved.
type MemorySeasonalSafetyStockOverrideStore struct {
	Items map[string]*SeasonalSafetyStockOverride
	Order []string
}

var _ SeasonalSafetyStockOverrideStore = (*MemorySeasonalSafetyStockOverrideStore)(nil)

func (m *MemorySeasonalSafetyStockOverrideStore) Find(code string) (*SeasonalSafetyStockOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalSafetyStockOverrideStore) Save(item *SeasonalSafetyStockOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalSafetyStockOverrideStore) Remove(code string) bool {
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

func (m *MemorySeasonalSafetyStockOverrideStore) List() []*SeasonalSafetyStockOverride {
	out := []*SeasonalSafetyStockOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalSafetyStockOverrideStore() SeasonalSafetyStockOverrideStore {
	return &MemorySeasonalSafetyStockOverrideStore{
		Items: map[string]*SeasonalSafetyStockOverride{},
		Order: []string{},
	}
}

// CachedSeasonalSafetyStockOverrideStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalSafetyStockOverrideStore struct {
	Inner  SeasonalSafetyStockOverrideStore
	Cache  *cache.TTLCache[*SeasonalSafetyStockOverride]
	Hits   int
	Misses int
}

var _ SeasonalSafetyStockOverrideStore = (*CachedSeasonalSafetyStockOverrideStore)(nil)

func (c *CachedSeasonalSafetyStockOverrideStore) Find(code string) (*SeasonalSafetyStockOverride, bool) {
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

func (c *CachedSeasonalSafetyStockOverrideStore) Save(item *SeasonalSafetyStockOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalSafetyStockOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalSafetyStockOverrideStore) List() []*SeasonalSafetyStockOverride {
	return c.Inner.List()
}

func NewCachedSeasonalSafetyStockOverrideStore(inner SeasonalSafetyStockOverrideStore, ttl int, clockValue clock.Clock) SeasonalSafetyStockOverrideStore {
	return &CachedSeasonalSafetyStockOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalSafetyStockOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalSafetyStockOverrideQuery selects seasonal safety stock overrides. Empty fields match all.
type SeasonalSafetyStockOverrideQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *SeasonalSafetyStockOverrideQuery) Matches(item *SeasonalSafetyStockOverride) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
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

func (s *SeasonalSafetyStockOverrideQuery) Apply(items []*SeasonalSafetyStockOverride) []*SeasonalSafetyStockOverride {
	matched := collections.Filter(items, func(candidate *SeasonalSafetyStockOverride) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalSafetyStockOverrides(store SeasonalSafetyStockOverrideStore, query *SeasonalSafetyStockOverrideQuery) []*SeasonalSafetyStockOverride {
	return query.Apply(store.List())
}

// SeasonalSafetyStockOverrideFactor is one step of the seasonal safety stock override calculation.
type SeasonalSafetyStockOverrideFactor interface {
	Describe() string
	Adjust(item *SeasonalSafetyStockOverride, value float64) float64
}

type PercentSeasonalSafetyStockOverrideAdjuster struct {
	Percent float64
}

var _ SeasonalSafetyStockOverrideFactor = (*PercentSeasonalSafetyStockOverrideAdjuster)(nil)

func (p *PercentSeasonalSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalSafetyStockOverrideAdjuster) Adjust(item *SeasonalSafetyStockOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SeasonalSafetyStockOverrideCeilingOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalSafetyStockOverrideFactor = (*SeasonalSafetyStockOverrideCeilingOffsetAdjuster)(nil)

func (s *SeasonalSafetyStockOverrideCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", s.Weight)
}

func (s *SeasonalSafetyStockOverrideCeilingOffsetAdjuster) Adjust(item *SeasonalSafetyStockOverride, value float64) float64 {
	return value + item.Ceiling*s.Weight
}

type FlaggedSeasonalSafetyStockOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalSafetyStockOverrideFactor = (*FlaggedSeasonalSafetyStockOverrideAdjuster)(nil)

func (f *FlaggedSeasonalSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalSafetyStockOverrideAdjuster) Adjust(item *SeasonalSafetyStockOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingSeasonalSafetyStockOverrideAdjuster struct {
	Step float64
}

var _ SeasonalSafetyStockOverrideFactor = (*RoundingSeasonalSafetyStockOverrideAdjuster)(nil)

func (r *RoundingSeasonalSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalSafetyStockOverrideAdjuster) Adjust(item *SeasonalSafetyStockOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumSeasonalSafetyStockOverrideAdjuster struct {
	Minimum float64
}

var _ SeasonalSafetyStockOverrideFactor = (*MinimumSeasonalSafetyStockOverrideAdjuster)(nil)

func (m *MinimumSeasonalSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalSafetyStockOverrideAdjuster) Adjust(item *SeasonalSafetyStockOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSeasonalSafetyStockOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalSafetyStockOverrideFactor = (*TieredSeasonalSafetyStockOverrideAdjuster)(nil)

func (tsssoa *TieredSeasonalSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsssoa.Bounds))
}

func (tsssoa *TieredSeasonalSafetyStockOverrideAdjuster) Adjust(item *SeasonalSafetyStockOverride, value float64) float64 {
	for index := range len(tsssoa.Bounds) {
		if value <= tsssoa.Bounds[index] && index < len(tsssoa.Rates) {
			return value * tsssoa.Rates[index]
		}
	}
	return value
}

// SeasonalSafetyStockOverrideEngine runs the seasonal safety stock override steps in order and keeps a trace
// of each.
type SeasonalSafetyStockOverrideEngine struct {
	Steps   []SeasonalSafetyStockOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalSafetyStockOverrideEngine) Compute(item *SeasonalSafetyStockOverride) float64 {
	current := item.EffectiveVolume()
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

func (s *SeasonalSafetyStockOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalSafetyStockOverrideEngine) EvaluateAll(items []*SeasonalSafetyStockOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSeasonalSafetyStockOverrideEngine(flagsValue *flags.Registry) *SeasonalSafetyStockOverrideEngine {
	return &SeasonalSafetyStockOverrideEngine{
		Steps: []SeasonalSafetyStockOverrideFactor{
			&PercentSeasonalSafetyStockOverrideAdjuster{Percent: -14.9},
			&SeasonalSafetyStockOverrideCeilingOffsetAdjuster{Weight: 1.58},
			&FlaggedSeasonalSafetyStockOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-safety-stock-override-regional",
				Percent: 6.7,
			},
			&RoundingSeasonalSafetyStockOverrideAdjuster{Step: 0.05},
			&MinimumSeasonalSafetyStockOverrideAdjuster{Minimum: 12.8},
			&TieredSeasonalSafetyStockOverrideAdjuster{
				Bounds: []float64{2717.0, 3682.0},
				Rates:  []float64{1.03, 0.91},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 15665.8,
	}
}

// SeasonalSafetyStockOverrideReport totals of seasonal safety stock overrides by name.
type SeasonalSafetyStockOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalSafetyStockOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalSafetyStockOverrideReport) Render() string {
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

func BuildSeasonalSafetyStockOverrideReport(title string, items []*SeasonalSafetyStockOverride, clockValue clock.Clock) *SeasonalSafetyStockOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &SeasonalSafetyStockOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalSafetyStockOverrideDesk moves seasonal safety stock overrides through their life cycle and keeps a
// journal of what it did.
type SeasonalSafetyStockOverrideDesk struct {
	Store     SeasonalSafetyStockOverrideStore
	Validator *SeasonalSafetyStockOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalSafetyStockOverrideEngine
}

func (s *SeasonalSafetyStockOverrideDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalSafetyStockOverrideDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal safety stock override %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalSafetyStockOverrideStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalSafetyStockOverrideDesk) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal safety stock override %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalSafetyStockOverrideStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalSafetyStockOverrideDesk) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal safety stock override %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalSafetyStockOverrideDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSeasonalSafetyStockOverrideDesk(store SeasonalSafetyStockOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalSafetyStockOverrideDesk {
	return &SeasonalSafetyStockOverrideDesk{
		Store:     store,
		Validator: DefaultSeasonalSafetyStockOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalSafetyStockOverrideEngine(flagsValue),
	}
}

func SeasonalSafetyStockOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// SeasonalSafetyStockOverrideBudgetFit counts how many amounts fit in a budget of 13971.0, in order.
func SeasonalSafetyStockOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13971.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeSeasonalSafetyStockOverride runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalSafetyStockOverride() int {
	policy := retry.DefaultPolicy("seasonal-safety-stock-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySeasonalSafetyStockOverride names the band a seasonal safety stock override score falls in.
func ClassifySeasonalSafetyStockOverride(score float64) string {
	if score < 32.7 {
		return "minimal"
	}
	if score < 72.8 {
		return "watch"
	}
	return "medium"
}
