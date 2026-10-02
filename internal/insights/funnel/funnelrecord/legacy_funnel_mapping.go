package funnelrecord

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyFunnelMappingStatus where a legacy funnel mapping is in its life cycle.
type LegacyFunnelMappingStatus string

const (
	LegacyFunnelMappingStatusIdle     LegacyFunnelMappingStatus = "idle"
	LegacyFunnelMappingStatusWarming  LegacyFunnelMappingStatus = "warming"
	LegacyFunnelMappingStatusReady    LegacyFunnelMappingStatus = "ready"
	LegacyFunnelMappingStatusDraining LegacyFunnelMappingStatus = "draining"
	LegacyFunnelMappingStatusStopped  LegacyFunnelMappingStatus = "stopped"
)

// LegacyFunnelMapping is one legacy funnel mapping, with what the planners need to act on it.
type LegacyFunnelMapping struct {
	Code         string
	Title        string
	Active       bool
	Budget       float64
	Threshold    float64
	Label        string
	Currency     string
	UpdatedAt    int
	ContactEmail string
	PromoCode    string
	Ceiling      float64
	Status       LegacyFunnelMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyFunnelMapping) IsTerminal() bool {
	switch l.Status {
	case LegacyFunnelMappingStatusStopped:
		return true
	}
	return false
}

func (l *LegacyFunnelMapping) CanMoveTo(next LegacyFunnelMappingStatus) bool {
	switch l.Status {
	case LegacyFunnelMappingStatusIdle:
		return next == LegacyFunnelMappingStatusReady
	case LegacyFunnelMappingStatusWarming:
		return next == LegacyFunnelMappingStatusDraining || next == LegacyFunnelMappingStatusStopped
	case LegacyFunnelMappingStatusReady:
		switch next {
		case LegacyFunnelMappingStatusDraining, LegacyFunnelMappingStatusStopped:
			return true
		}
		return false
	case LegacyFunnelMappingStatusDraining:
		return next == LegacyFunnelMappingStatusStopped
	}
	return false
}

func (l *LegacyFunnelMapping) MoveTo(next LegacyFunnelMappingStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy funnel mapping %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyFunnelMapping) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LegacyFunnelMapping) NetLoad() float64 {
	return math.Round((l.Threshold+l.Ceiling)*100) / 100
}

func (l *LegacyFunnelMapping) Copy() *LegacyFunnelMapping {
	return &LegacyFunnelMapping{
		Code:         l.Code,
		Title:        l.Title,
		Active:       l.Active,
		Budget:       l.Budget,
		Threshold:    l.Threshold,
		Label:        l.Label,
		Currency:     l.Currency,
		UpdatedAt:    l.UpdatedAt,
		ContactEmail: l.ContactEmail,
		PromoCode:    l.PromoCode,
		Ceiling:      l.Ceiling,
		Status:       l.Status,
	}
}

func (l *LegacyFunnelMapping) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyFunnelMapping starts a legacy funnel mapping in status idle.
func NewLegacyFunnelMapping(code string, title string) *LegacyFunnelMapping {
	return &LegacyFunnelMapping{
		Code:         code,
		Title:        title,
		Active:       false,
		Budget:       0.0,
		Threshold:    0.0,
		Label:        "",
		Currency:     "",
		UpdatedAt:    0,
		ContactEmail: "",
		PromoCode:    "",
		Ceiling:      0.0,
		Status:       LegacyFunnelMappingStatusIdle,
	}
}

// LegacyFunnelMappingRule is a rule a legacy funnel mapping must pass. Check returns its problems, or none.
type LegacyFunnelMappingRule interface {
	Check(item *LegacyFunnelMapping) []string
}

type LegacyFunnelMappingUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ LegacyFunnelMappingRule = (*LegacyFunnelMappingUpdatedAtRangeRule)(nil)

func (l *LegacyFunnelMappingUpdatedAtRangeRule) Check(item *LegacyFunnelMapping) []string {
	value := item.UpdatedAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyFunnelMappingBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyFunnelMappingRule = (*LegacyFunnelMappingBudgetRangeRule)(nil)

func (l *LegacyFunnelMappingBudgetRangeRule) Check(item *LegacyFunnelMapping) []string {
	value := item.Budget
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyFunnelMappingCurrencyLengthRule struct {
	MaxLength int
}

var _ LegacyFunnelMappingRule = (*LegacyFunnelMappingCurrencyLengthRule)(nil)

func (l *LegacyFunnelMappingCurrencyLengthRule) Check(item *LegacyFunnelMapping) []string {
	size := len(item.Currency)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyFunnelMappingRequiredCurrencyRule struct {
	Message string
}

var _ LegacyFunnelMappingRule = (*LegacyFunnelMappingRequiredCurrencyRule)(nil)

func (l *LegacyFunnelMappingRequiredCurrencyRule) Check(item *LegacyFunnelMapping) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyFunnelMappingRequiredTitleRule struct {
	Message string
}

var _ LegacyFunnelMappingRule = (*LegacyFunnelMappingRequiredTitleRule)(nil)

func (l *LegacyFunnelMappingRequiredTitleRule) Check(item *LegacyFunnelMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyFunnelMappingValidator runs every rule of a legacy funnel mapping.
type LegacyFunnelMappingValidator struct {
	Rules []LegacyFunnelMappingRule
}

func (l *LegacyFunnelMappingValidator) Validate(item *LegacyFunnelMapping) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyFunnelMappingValidator) RequireValid(item *LegacyFunnelMapping) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyFunnelMappingValidator) ValidateAll(items []*LegacyFunnelMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyFunnelMappingValidator() *LegacyFunnelMappingValidator {
	return &LegacyFunnelMappingValidator{
		Rules: []LegacyFunnelMappingRule{
			&LegacyFunnelMappingUpdatedAtRangeRule{Min: 32, Max: 86400},
			&LegacyFunnelMappingBudgetRangeRule{Min: 4.9, Max: 3683.0},
			&LegacyFunnelMappingCurrencyLengthRule{MaxLength: 32},
			&LegacyFunnelMappingRequiredCurrencyRule{Message: "legacy funnel mapping needs a value"},
			&LegacyFunnelMappingRequiredTitleRule{Message: "legacy funnel mapping needs a value"},
		},
	}
}

// LegacyFunnelMappingStore keeps legacy funnel mappings by code.
type LegacyFunnelMappingStore interface {
	Find(code string) (*LegacyFunnelMapping, bool)
	Save(item *LegacyFunnelMapping)
	Remove(code string) bool
	List() []*LegacyFunnelMapping
}

// MemoryLegacyFunnelMappingStore keeps records in memory, in the order they were first saved.
type MemoryLegacyFunnelMappingStore struct {
	Items map[string]*LegacyFunnelMapping
	Order []string
}

var _ LegacyFunnelMappingStore = (*MemoryLegacyFunnelMappingStore)(nil)

func (m *MemoryLegacyFunnelMappingStore) Find(code string) (*LegacyFunnelMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyFunnelMappingStore) Save(item *LegacyFunnelMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyFunnelMappingStore) Remove(code string) bool {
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

func (m *MemoryLegacyFunnelMappingStore) List() []*LegacyFunnelMapping {
	out := []*LegacyFunnelMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyFunnelMappingStore() LegacyFunnelMappingStore {
	return &MemoryLegacyFunnelMappingStore{Items: map[string]*LegacyFunnelMapping{}, Order: []string{}}
}

// CachedLegacyFunnelMappingStore serves reads from a short-lived cache in front of another store.
type CachedLegacyFunnelMappingStore struct {
	Inner  LegacyFunnelMappingStore
	Cache  *cache.TTLCache[*LegacyFunnelMapping]
	Hits   int
	Misses int
}

var _ LegacyFunnelMappingStore = (*CachedLegacyFunnelMappingStore)(nil)

func (c *CachedLegacyFunnelMappingStore) Find(code string) (*LegacyFunnelMapping, bool) {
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

func (c *CachedLegacyFunnelMappingStore) Save(item *LegacyFunnelMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyFunnelMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyFunnelMappingStore) List() []*LegacyFunnelMapping {
	return c.Inner.List()
}

func NewCachedLegacyFunnelMappingStore(inner LegacyFunnelMappingStore, ttl int, clockValue clock.Clock) LegacyFunnelMappingStore {
	return &CachedLegacyFunnelMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyFunnelMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyFunnelMappingQuery selects legacy funnel mappings. Empty fields match all.
type LegacyFunnelMappingQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (l *LegacyFunnelMappingQuery) Matches(item *LegacyFunnelMapping) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Ceiling < l.MinCeiling {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyFunnelMappingQuery) Apply(items []*LegacyFunnelMapping) []*LegacyFunnelMapping {
	matched := collections.Filter(items, func(candidate *LegacyFunnelMapping) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyFunnelMappings(store LegacyFunnelMappingStore, query *LegacyFunnelMappingQuery) []*LegacyFunnelMapping {
	return query.Apply(store.List())
}

// LegacyFunnelMappingModifier is one step of the legacy funnel mapping calculation.
type LegacyFunnelMappingModifier interface {
	Describe() string
	Adjust(item *LegacyFunnelMapping, value float64) float64
}

type TieredLegacyFunnelMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyFunnelMappingModifier = (*TieredLegacyFunnelMappingAdjuster)(nil)

func (tlfma *TieredLegacyFunnelMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlfma.Bounds))
}

func (tlfma *TieredLegacyFunnelMappingAdjuster) Adjust(item *LegacyFunnelMapping, value float64) float64 {
	for index := range len(tlfma.Bounds) {
		if value <= tlfma.Bounds[index] && index < len(tlfma.Rates) {
			return value * tlfma.Rates[index]
		}
	}
	return value
}

type CapLegacyFunnelMappingAdjuster struct {
	Cap float64
}

var _ LegacyFunnelMappingModifier = (*CapLegacyFunnelMappingAdjuster)(nil)

func (c *CapLegacyFunnelMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyFunnelMappingAdjuster) Adjust(item *LegacyFunnelMapping, value float64) float64 {
	return min(value, c.Cap)
}

type PercentLegacyFunnelMappingAdjuster struct {
	Percent float64
}

var _ LegacyFunnelMappingModifier = (*PercentLegacyFunnelMappingAdjuster)(nil)

func (p *PercentLegacyFunnelMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyFunnelMappingAdjuster) Adjust(item *LegacyFunnelMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LegacyFunnelMappingThresholdOffsetAdjuster struct {
	Weight float64
}

var _ LegacyFunnelMappingModifier = (*LegacyFunnelMappingThresholdOffsetAdjuster)(nil)

func (l *LegacyFunnelMappingThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", l.Weight)
}

func (l *LegacyFunnelMappingThresholdOffsetAdjuster) Adjust(item *LegacyFunnelMapping, value float64) float64 {
	return value + item.Threshold*l.Weight
}

// LegacyFunnelMappingEngine runs the legacy funnel mapping steps in order and keeps a trace of each.
type LegacyFunnelMappingEngine struct {
	Steps   []LegacyFunnelMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyFunnelMappingEngine) Compute(item *LegacyFunnelMapping) float64 {
	current := item.NetLoad()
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

func (l *LegacyFunnelMappingEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyFunnelMappingEngine) EvaluateAll(items []*LegacyFunnelMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyFunnelMappingEngine() *LegacyFunnelMappingEngine {
	return &LegacyFunnelMappingEngine{
		Steps: []LegacyFunnelMappingModifier{
			&TieredLegacyFunnelMappingAdjuster{Bounds: []float64{968.0, 4393.0}, Rates: []float64{1.0, 1.14}},
			&CapLegacyFunnelMappingAdjuster{Cap: 32468.0},
			&PercentLegacyFunnelMappingAdjuster{Percent: -2.6},
			&LegacyFunnelMappingThresholdOffsetAdjuster{Weight: 0.01},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 68256.8,
	}
}

// LegacyFunnelMappingService moves legacy funnel mappings through their life cycle and keeps a journal of
// what it did.
type LegacyFunnelMappingService struct {
	Store     LegacyFunnelMappingStore
	Validator *LegacyFunnelMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyFunnelMappingEngine
}

func (l *LegacyFunnelMappingService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyFunnelMappingService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy funnel mapping %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyFunnelMappingStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LegacyFunnelMappingService) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy funnel mapping %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyFunnelMappingStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LegacyFunnelMappingService) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy funnel mapping %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyFunnelMappingService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewLegacyFunnelMappingService(store LegacyFunnelMappingStore, clockValue clock.Clock) *LegacyFunnelMappingService {
	return &LegacyFunnelMappingService{
		Store:     store,
		Validator: DefaultLegacyFunnelMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyFunnelMappingEngine(),
	}
}

// ClassifyLegacyFunnelMapping names the band a legacy funnel mapping score falls in.
func ClassifyLegacyFunnelMapping(score float64) string {
	if score < 88.1 {
		return "critical"
	}
	if score < 94.4 {
		return "medium"
	}
	return "watch"
}

// LegacyFunnelMappingBudgetFit counts how many amounts fit in a budget of 85061.0, in order.
func LegacyFunnelMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85061.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
