package bundle

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientAttributionForecastStatus where a lenient attribution forecast is in its life cycle.
type LenientAttributionForecastStatus string

const (
	LenientAttributionForecastStatusDraft     LenientAttributionForecastStatus = "draft"
	LenientAttributionForecastStatusPending   LenientAttributionForecastStatus = "pending"
	LenientAttributionForecastStatusActive    LenientAttributionForecastStatus = "active"
	LenientAttributionForecastStatusSuspended LenientAttributionForecastStatus = "suspended"
	LenientAttributionForecastStatusClosed    LenientAttributionForecastStatus = "closed"
)

// LenientAttributionForecast is a lenient attribution forecast. Its code is unique within a tenant.
type LenientAttributionForecast struct {
	Code         string
	Label        string
	DiscountRate float64
	Segment      string
	Cost         float64
	Status       LenientAttributionForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientAttributionForecast) IsTerminal() bool {
	switch l.Status {
	case LenientAttributionForecastStatusClosed:
		return true
	}
	return false
}

func (l *LenientAttributionForecast) CanMoveTo(next LenientAttributionForecastStatus) bool {
	switch l.Status {
	case LenientAttributionForecastStatusDraft:
		return next == LenientAttributionForecastStatusActive || next == LenientAttributionForecastStatusSuspended
	case LenientAttributionForecastStatusPending:
		switch next {
		case LenientAttributionForecastStatusClosed:
			return true
		}
		return false
	case LenientAttributionForecastStatusActive:
		return next == LenientAttributionForecastStatusSuspended
	case LenientAttributionForecastStatusSuspended:
		switch next {
		case LenientAttributionForecastStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LenientAttributionForecast) MoveTo(next LenientAttributionForecastStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient attribution forecast %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientAttributionForecast) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *LenientAttributionForecast) EffectiveVolume() float64 {
	return math.Round(l.Cost*l.DiscountRate*100) / 100
}

func (l *LenientAttributionForecast) Copy() *LenientAttributionForecast {
	return &LenientAttributionForecast{
		Code:         l.Code,
		Label:        l.Label,
		DiscountRate: l.DiscountRate,
		Segment:      l.Segment,
		Cost:         l.Cost,
		Status:       l.Status,
	}
}

func (l *LenientAttributionForecast) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLenientAttributionForecast starts a lenient attribution forecast in status draft.
func NewLenientAttributionForecast(code string, label string) *LenientAttributionForecast {
	return &LenientAttributionForecast{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Segment:      "",
		Cost:         0.0,
		Status:       LenientAttributionForecastStatusDraft,
	}
}

// LenientAttributionForecastRule is a rule a lenient attribution forecast must pass. Check returns its
// problems, or none.
type LenientAttributionForecastRule interface {
	Check(item *LenientAttributionForecast) []string
}

type LenientAttributionForecastRequiredSegmentRule struct {
	Message string
}

var _ LenientAttributionForecastRule = (*LenientAttributionForecastRequiredSegmentRule)(nil)

func (l *LenientAttributionForecastRequiredSegmentRule) Check(item *LenientAttributionForecast) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientAttributionForecastCostRangeRule struct {
	Min float64
	Max float64
}

var _ LenientAttributionForecastRule = (*LenientAttributionForecastCostRangeRule)(nil)

func (l *LenientAttributionForecastCostRangeRule) Check(item *LenientAttributionForecast) []string {
	value := item.Cost
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, l.Max))
	}
	return problems
}

type LenientAttributionForecastRequiredLabelRule struct {
	Message string
}

var _ LenientAttributionForecastRule = (*LenientAttributionForecastRequiredLabelRule)(nil)

func (l *LenientAttributionForecastRequiredLabelRule) Check(item *LenientAttributionForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientAttributionForecastValidator runs every rule of a lenient attribution forecast.
type LenientAttributionForecastValidator struct {
	Rules []LenientAttributionForecastRule
}

func (l *LenientAttributionForecastValidator) Validate(item *LenientAttributionForecast) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientAttributionForecastValidator) RequireValid(item *LenientAttributionForecast) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientAttributionForecastValidator) ValidateAll(items []*LenientAttributionForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientAttributionForecastValidator() *LenientAttributionForecastValidator {
	return &LenientAttributionForecastValidator{
		Rules: []LenientAttributionForecastRule{
			&LenientAttributionForecastRequiredSegmentRule{
				Message: "lenient attribution forecast needs a value",
			},
			&LenientAttributionForecastCostRangeRule{Min: 3.9, Max: 3213.4},
			&LenientAttributionForecastRequiredLabelRule{
				Message: "lenient attribution forecast needs this field",
			},
		},
	}
}

// LenientAttributionForecastStore keeps lenient attribution forecasts by code.
type LenientAttributionForecastStore interface {
	Find(code string) (*LenientAttributionForecast, bool)
	Save(item *LenientAttributionForecast)
	Remove(code string) bool
	List() []*LenientAttributionForecast
}

// MemoryLenientAttributionForecastStore keeps records in memory, in the order they were first saved.
type MemoryLenientAttributionForecastStore struct {
	Items map[string]*LenientAttributionForecast
	Order []string
}

var _ LenientAttributionForecastStore = (*MemoryLenientAttributionForecastStore)(nil)

func (m *MemoryLenientAttributionForecastStore) Find(code string) (*LenientAttributionForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientAttributionForecastStore) Save(item *LenientAttributionForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientAttributionForecastStore) Remove(code string) bool {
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

func (m *MemoryLenientAttributionForecastStore) List() []*LenientAttributionForecast {
	out := []*LenientAttributionForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientAttributionForecastStore() LenientAttributionForecastStore {
	return &MemoryLenientAttributionForecastStore{
		Items: map[string]*LenientAttributionForecast{},
		Order: []string{},
	}
}

// CachedLenientAttributionForecastStore serves reads from a short-lived cache in front of another store.
type CachedLenientAttributionForecastStore struct {
	Inner  LenientAttributionForecastStore
	Cache  *cache.TTLCache[*LenientAttributionForecast]
	Hits   int
	Misses int
}

var _ LenientAttributionForecastStore = (*CachedLenientAttributionForecastStore)(nil)

func (c *CachedLenientAttributionForecastStore) Find(code string) (*LenientAttributionForecast, bool) {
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

func (c *CachedLenientAttributionForecastStore) Save(item *LenientAttributionForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientAttributionForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientAttributionForecastStore) List() []*LenientAttributionForecast {
	return c.Inner.List()
}

func NewCachedLenientAttributionForecastStore(inner LenientAttributionForecastStore, ttl int, clockValue clock.Clock) LenientAttributionForecastStore {
	return &CachedLenientAttributionForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientAttributionForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientAttributionForecastQuery selects lenient attribution forecasts. Empty fields match all.
type LenientAttributionForecastQuery struct {
	Segment  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (l *LenientAttributionForecastQuery) Matches(item *LenientAttributionForecast) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Cost < l.MinCost {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientAttributionForecastQuery) Apply(items []*LenientAttributionForecast) []*LenientAttributionForecast {
	matched := collections.Filter(items, func(candidate *LenientAttributionForecast) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientAttributionForecasts(store LenientAttributionForecastStore, query *LenientAttributionForecastQuery) []*LenientAttributionForecast {
	return query.Apply(store.List())
}

// LenientAttributionForecastModifier is one step of the lenient attribution forecast calculation.
type LenientAttributionForecastModifier interface {
	Describe() string
	Adjust(item *LenientAttributionForecast, value float64) float64
}

type RoundingLenientAttributionForecastAdjuster struct {
	Step float64
}

var _ LenientAttributionForecastModifier = (*RoundingLenientAttributionForecastAdjuster)(nil)

func (r *RoundingLenientAttributionForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientAttributionForecastAdjuster) Adjust(item *LenientAttributionForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentLenientAttributionForecastAdjuster struct {
	Factors map[string]float64
}

var _ LenientAttributionForecastModifier = (*SegmentLenientAttributionForecastAdjuster)(nil)

func (s *SegmentLenientAttributionForecastAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentLenientAttributionForecastAdjuster) Adjust(item *LenientAttributionForecast, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLenientAttributionForecastAdjuster struct {
	Minimum float64
}

var _ LenientAttributionForecastModifier = (*MinimumLenientAttributionForecastAdjuster)(nil)

func (m *MinimumLenientAttributionForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientAttributionForecastAdjuster) Adjust(item *LenientAttributionForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LenientAttributionForecastEngine runs the lenient attribution forecast steps in order and keeps a trace of
// each.
type LenientAttributionForecastEngine struct {
	Steps   []LenientAttributionForecastModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientAttributionForecastEngine) Price(item *LenientAttributionForecast) float64 {
	current := item.EffectiveVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientAttributionForecastEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientAttributionForecastEngine) EvaluateAll(items []*LenientAttributionForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientAttributionForecastEngine() *LenientAttributionForecastEngine {
	return &LenientAttributionForecastEngine{
		Steps: []LenientAttributionForecastModifier{
			&RoundingLenientAttributionForecastAdjuster{Step: 1.0},
			&SegmentLenientAttributionForecastAdjuster{
				Factors: map[string]float64{"south": 0.75, "north": 0.83},
			},
			&MinimumLenientAttributionForecastAdjuster{Minimum: 18.4},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 84887.4,
	}
}

// LenientAttributionForecastService moves lenient attribution forecasts through their life cycle and keeps a
// journal of what it did.
type LenientAttributionForecastService struct {
	Store     LenientAttributionForecastStore
	Validator *LenientAttributionForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientAttributionForecastEngine
}

func (l *LenientAttributionForecastService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientAttributionForecastService) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient attribution forecast %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientAttributionForecastStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LenientAttributionForecastService) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient attribution forecast %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientAttributionForecastStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LenientAttributionForecastService) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient attribution forecast %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientAttributionForecastService) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientAttributionForecastService(store LenientAttributionForecastStore, clockValue clock.Clock) *LenientAttributionForecastService {
	return &LenientAttributionForecastService{
		Store:     store,
		Validator: DefaultLenientAttributionForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientAttributionForecastEngine(),
	}
}

func LenientAttributionForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeLenientAttributionForecastCode puts a lenient attribution forecast code in its canonical LAF-
// form.
func NormalizeLenientAttributionForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LAF-") {
		return clean
	}
	return fmt.Sprintf("LAF-%v", strings.ReplaceAll(clean, " ", "-"))
}
