package score

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledPickupSlotEstimateStatus where a scheduled pickup slot estimate is in its life cycle.
type ScheduledPickupSlotEstimateStatus string

const (
	ScheduledPickupSlotEstimateStatusRequested ScheduledPickupSlotEstimateStatus = "requested"
	ScheduledPickupSlotEstimateStatusGranted   ScheduledPickupSlotEstimateStatus = "granted"
	ScheduledPickupSlotEstimateStatusRevoked   ScheduledPickupSlotEstimateStatus = "revoked"
	ScheduledPickupSlotEstimateStatusExpired   ScheduledPickupSlotEstimateStatus = "expired"
)

// ScheduledPickupSlotEstimate is the record of a scheduled pickup slot estimate and its current status.
type ScheduledPickupSlotEstimate struct {
	Code       string
	Label      string
	ShelfCode  string
	BasketSize int
	Currency   string
	StartsAt   int
	Budget     float64
	Checksum   string
	Capacity   int
	Status     ScheduledPickupSlotEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledPickupSlotEstimate) IsTerminal() bool {
	switch s.Status {
	case ScheduledPickupSlotEstimateStatusExpired:
		return true
	}
	return false
}

func (s *ScheduledPickupSlotEstimate) CanMoveTo(next ScheduledPickupSlotEstimateStatus) bool {
	switch s.Status {
	case ScheduledPickupSlotEstimateStatusRequested:
		switch next {
		case ScheduledPickupSlotEstimateStatusRevoked, ScheduledPickupSlotEstimateStatusExpired:
			return true
		}
		return false
	case ScheduledPickupSlotEstimateStatusGranted:
		switch next {
		case ScheduledPickupSlotEstimateStatusExpired:
			return true
		}
		return false
	case ScheduledPickupSlotEstimateStatusRevoked:
		switch next {
		case ScheduledPickupSlotEstimateStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledPickupSlotEstimate) MoveTo(next ScheduledPickupSlotEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled pickup slot estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledPickupSlotEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ScheduledPickupSlotEstimate) EffectiveVolume() float64 {
	return math.Round((float64(s.Capacity)+float64(s.StartsAt))*100) / 100
}

func (s *ScheduledPickupSlotEstimate) Copy() *ScheduledPickupSlotEstimate {
	return &ScheduledPickupSlotEstimate{
		Code:       s.Code,
		Label:      s.Label,
		ShelfCode:  s.ShelfCode,
		BasketSize: s.BasketSize,
		Currency:   s.Currency,
		StartsAt:   s.StartsAt,
		Budget:     s.Budget,
		Checksum:   s.Checksum,
		Capacity:   s.Capacity,
		Status:     s.Status,
	}
}

func (s *ScheduledPickupSlotEstimate) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledPickupSlotEstimate starts a scheduled pickup slot estimate in status requested.
func NewScheduledPickupSlotEstimate(code string, label string) *ScheduledPickupSlotEstimate {
	return &ScheduledPickupSlotEstimate{
		Code:       code,
		Label:      label,
		ShelfCode:  "",
		BasketSize: 0,
		Currency:   "",
		StartsAt:   0,
		Budget:     0.0,
		Checksum:   "",
		Capacity:   0,
		Status:     ScheduledPickupSlotEstimateStatusRequested,
	}
}

// ScheduledPickupSlotEstimateRule is a rule a scheduled pickup slot estimate must pass. Check returns its
// problems, or none.
type ScheduledPickupSlotEstimateRule interface {
	Check(item *ScheduledPickupSlotEstimate) []string
}

type ScheduledPickupSlotEstimateLabelLengthRule struct {
	MaxLength int
}

var _ ScheduledPickupSlotEstimateRule = (*ScheduledPickupSlotEstimateLabelLengthRule)(nil)

func (s *ScheduledPickupSlotEstimateLabelLengthRule) Check(item *ScheduledPickupSlotEstimate) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledPickupSlotEstimateCapacityRangeRule struct {
	Min int
	Max int
}

var _ ScheduledPickupSlotEstimateRule = (*ScheduledPickupSlotEstimateCapacityRangeRule)(nil)

func (s *ScheduledPickupSlotEstimateCapacityRangeRule) Check(item *ScheduledPickupSlotEstimate) []string {
	value := item.Capacity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledPickupSlotEstimateRequiredLabelRule struct {
	Message string
}

var _ ScheduledPickupSlotEstimateRule = (*ScheduledPickupSlotEstimateRequiredLabelRule)(nil)

func (s *ScheduledPickupSlotEstimateRequiredLabelRule) Check(item *ScheduledPickupSlotEstimate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPickupSlotEstimateBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledPickupSlotEstimateRule = (*ScheduledPickupSlotEstimateBudgetRangeRule)(nil)

func (s *ScheduledPickupSlotEstimateBudgetRangeRule) Check(item *ScheduledPickupSlotEstimate) []string {
	value := item.Budget
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, s.Max))
	}
	return problems
}

// ScheduledPickupSlotEstimateValidator runs every rule of a scheduled pickup slot estimate.
type ScheduledPickupSlotEstimateValidator struct {
	Rules []ScheduledPickupSlotEstimateRule
}

func (s *ScheduledPickupSlotEstimateValidator) Validate(item *ScheduledPickupSlotEstimate) []string {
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

func (s *ScheduledPickupSlotEstimateValidator) RequireValid(item *ScheduledPickupSlotEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledPickupSlotEstimateValidator) ValidateAll(items []*ScheduledPickupSlotEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledPickupSlotEstimateValidator() *ScheduledPickupSlotEstimateValidator {
	return &ScheduledPickupSlotEstimateValidator{
		Rules: []ScheduledPickupSlotEstimateRule{
			&ScheduledPickupSlotEstimateLabelLengthRule{MaxLength: 32},
			&ScheduledPickupSlotEstimateCapacityRangeRule{Min: 16, Max: 32},
			&ScheduledPickupSlotEstimateRequiredLabelRule{
				Message: "scheduled pickup slot estimate needs a value",
			},
			&ScheduledPickupSlotEstimateBudgetRangeRule{Min: 1.3, Max: 2116.4},
		},
	}
}

// ScheduledPickupSlotEstimateStore keeps scheduled pickup slot estimates by code.
type ScheduledPickupSlotEstimateStore interface {
	Find(code string) (*ScheduledPickupSlotEstimate, bool)
	Save(item *ScheduledPickupSlotEstimate)
	Remove(code string) bool
	List() []*ScheduledPickupSlotEstimate
}

// MemoryScheduledPickupSlotEstimateStore keeps records in memory, in the order they were first saved.
type MemoryScheduledPickupSlotEstimateStore struct {
	Items map[string]*ScheduledPickupSlotEstimate
	Order []string
}

var _ ScheduledPickupSlotEstimateStore = (*MemoryScheduledPickupSlotEstimateStore)(nil)

func (m *MemoryScheduledPickupSlotEstimateStore) Find(code string) (*ScheduledPickupSlotEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledPickupSlotEstimateStore) Save(item *ScheduledPickupSlotEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledPickupSlotEstimateStore) Remove(code string) bool {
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

func (m *MemoryScheduledPickupSlotEstimateStore) List() []*ScheduledPickupSlotEstimate {
	out := []*ScheduledPickupSlotEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledPickupSlotEstimateStore() ScheduledPickupSlotEstimateStore {
	return &MemoryScheduledPickupSlotEstimateStore{
		Items: map[string]*ScheduledPickupSlotEstimate{},
		Order: []string{},
	}
}

// CachedScheduledPickupSlotEstimateStore serves reads from a short-lived cache in front of another store.
type CachedScheduledPickupSlotEstimateStore struct {
	Inner  ScheduledPickupSlotEstimateStore
	Cache  *cache.TTLCache[*ScheduledPickupSlotEstimate]
	Hits   int
	Misses int
}

var _ ScheduledPickupSlotEstimateStore = (*CachedScheduledPickupSlotEstimateStore)(nil)

func (c *CachedScheduledPickupSlotEstimateStore) Find(code string) (*ScheduledPickupSlotEstimate, bool) {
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

func (c *CachedScheduledPickupSlotEstimateStore) Save(item *ScheduledPickupSlotEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledPickupSlotEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledPickupSlotEstimateStore) List() []*ScheduledPickupSlotEstimate {
	return c.Inner.List()
}

func NewCachedScheduledPickupSlotEstimateStore(inner ScheduledPickupSlotEstimateStore, ttl int, clockValue clock.Clock) ScheduledPickupSlotEstimateStore {
	return &CachedScheduledPickupSlotEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledPickupSlotEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledPickupSlotEstimateQuery selects scheduled pickup slot estimates. Empty fields match all.
type ScheduledPickupSlotEstimateQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledPickupSlotEstimateQuery) Matches(item *ScheduledPickupSlotEstimate) bool {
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

func (s *ScheduledPickupSlotEstimateQuery) Apply(items []*ScheduledPickupSlotEstimate) []*ScheduledPickupSlotEstimate {
	matched := collections.Filter(items, func(candidate *ScheduledPickupSlotEstimate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledPickupSlotEstimates(store ScheduledPickupSlotEstimateStore, query *ScheduledPickupSlotEstimateQuery) []*ScheduledPickupSlotEstimate {
	return query.Apply(store.List())
}

// ScheduledPickupSlotEstimateStep is one step of the scheduled pickup slot estimate calculation.
type ScheduledPickupSlotEstimateStep interface {
	Describe() string
	Adjust(item *ScheduledPickupSlotEstimate, value float64) float64
}

type PercentScheduledPickupSlotEstimateAdjuster struct {
	Percent float64
}

var _ ScheduledPickupSlotEstimateStep = (*PercentScheduledPickupSlotEstimateAdjuster)(nil)

func (p *PercentScheduledPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledPickupSlotEstimateAdjuster) Adjust(item *ScheduledPickupSlotEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingScheduledPickupSlotEstimateAdjuster struct {
	Step float64
}

var _ ScheduledPickupSlotEstimateStep = (*RoundingScheduledPickupSlotEstimateAdjuster)(nil)

func (r *RoundingScheduledPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledPickupSlotEstimateAdjuster) Adjust(item *ScheduledPickupSlotEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumScheduledPickupSlotEstimateAdjuster struct {
	Minimum float64
}

var _ ScheduledPickupSlotEstimateStep = (*MinimumScheduledPickupSlotEstimateAdjuster)(nil)

func (m *MinimumScheduledPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledPickupSlotEstimateAdjuster) Adjust(item *ScheduledPickupSlotEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredScheduledPickupSlotEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledPickupSlotEstimateStep = (*TieredScheduledPickupSlotEstimateAdjuster)(nil)

func (tspsea *TieredScheduledPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspsea.Bounds))
}

func (tspsea *TieredScheduledPickupSlotEstimateAdjuster) Adjust(item *ScheduledPickupSlotEstimate, value float64) float64 {
	for index := range len(tspsea.Bounds) {
		if value <= tspsea.Bounds[index] && index < len(tspsea.Rates) {
			return value * tspsea.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledPickupSlotEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledPickupSlotEstimateStep = (*FlaggedScheduledPickupSlotEstimateAdjuster)(nil)

func (f *FlaggedScheduledPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledPickupSlotEstimateAdjuster) Adjust(item *ScheduledPickupSlotEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelScheduledPickupSlotEstimateAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledPickupSlotEstimateStep = (*LabelScheduledPickupSlotEstimateAdjuster)(nil)

func (l *LabelScheduledPickupSlotEstimateAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScheduledPickupSlotEstimateAdjuster) Adjust(item *ScheduledPickupSlotEstimate, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ScheduledPickupSlotEstimateEngine runs the scheduled pickup slot estimate steps in order and keeps a trace
// of each.
type ScheduledPickupSlotEstimateEngine struct {
	Steps   []ScheduledPickupSlotEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledPickupSlotEstimateEngine) Price(item *ScheduledPickupSlotEstimate) float64 {
	current := item.EffectiveVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledPickupSlotEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledPickupSlotEstimateEngine) EvaluateAll(items []*ScheduledPickupSlotEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledPickupSlotEstimateEngine(flagsValue *flags.Registry) *ScheduledPickupSlotEstimateEngine {
	return &ScheduledPickupSlotEstimateEngine{
		Steps: []ScheduledPickupSlotEstimateStep{
			&PercentScheduledPickupSlotEstimateAdjuster{Percent: -3.4},
			&RoundingScheduledPickupSlotEstimateAdjuster{Step: 1.0},
			&MinimumScheduledPickupSlotEstimateAdjuster{Minimum: 8.1},
			&TieredScheduledPickupSlotEstimateAdjuster{
				Bounds: []float64{2811.0, 6019.0},
				Rates:  []float64{0.96, 0.85},
			},
			&FlaggedScheduledPickupSlotEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-pickup-slot-estimate-fallback",
				Percent: 1.6,
			},
			&LabelScheduledPickupSlotEstimateAdjuster{Factors: map[string]float64{"east": 0.77}},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 78103.3,
	}
}

// ScheduledPickupSlotEstimateDesk moves scheduled pickup slot estimates through their life cycle and keeps a
// journal of what it did.
type ScheduledPickupSlotEstimateDesk struct {
	Store     ScheduledPickupSlotEstimateStore
	Validator *ScheduledPickupSlotEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledPickupSlotEstimateEngine
}

func (s *ScheduledPickupSlotEstimateDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledPickupSlotEstimateDesk) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled pickup slot estimate %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledPickupSlotEstimateStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *ScheduledPickupSlotEstimateDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled pickup slot estimate %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledPickupSlotEstimateStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *ScheduledPickupSlotEstimateDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled pickup slot estimate %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledPickupSlotEstimateDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewScheduledPickupSlotEstimateDesk(store ScheduledPickupSlotEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledPickupSlotEstimateDesk {
	return &ScheduledPickupSlotEstimateDesk{
		Store:     store,
		Validator: DefaultScheduledPickupSlotEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledPickupSlotEstimateEngine(flagsValue),
	}
}

func ScheduledPickupSlotEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyScheduledPickupSlotEstimate names the band a scheduled pickup slot estimate score falls in.
func ClassifyScheduledPickupSlotEstimate(scoreValue float64) string {
	if scoreValue < 52.9 {
		return "critical"
	}
	if scoreValue < 85.2 {
		return "high"
	}
	return "low"
}
