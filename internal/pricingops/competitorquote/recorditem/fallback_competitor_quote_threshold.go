package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackCompetitorQuoteThresholdStatus where a fallback competitor quote threshold is in its life cycle.
type FallbackCompetitorQuoteThresholdStatus string

const (
	FallbackCompetitorQuoteThresholdStatusCreated   FallbackCompetitorQuoteThresholdStatus = "created"
	FallbackCompetitorQuoteThresholdStatusValidated FallbackCompetitorQuoteThresholdStatus = "validated"
	FallbackCompetitorQuoteThresholdStatusPublished FallbackCompetitorQuoteThresholdStatus = "published"
	FallbackCompetitorQuoteThresholdStatusRetired   FallbackCompetitorQuoteThresholdStatus = "retired"
)

// FallbackCompetitorQuoteThreshold is the record of a fallback competitor quote threshold and its current
// status.
type FallbackCompetitorQuoteThreshold struct {
	Code      string
	Label     string
	GraceDays int
	Retries   int
	StartsAt  int
	Reviewer  string
	Revision  int
	Ratio     float64
	Capacity  int
	SKU       string
	Country   string
	Status    FallbackCompetitorQuoteThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackCompetitorQuoteThreshold) IsTerminal() bool {
	switch f.Status {
	case FallbackCompetitorQuoteThresholdStatusRetired:
		return true
	}
	return false
}

func (f *FallbackCompetitorQuoteThreshold) CanMoveTo(next FallbackCompetitorQuoteThresholdStatus) bool {
	switch f.Status {
	case FallbackCompetitorQuoteThresholdStatusCreated:
		switch next {
		case FallbackCompetitorQuoteThresholdStatusValidated, FallbackCompetitorQuoteThresholdStatusPublished:
			return true
		}
		return false
	case FallbackCompetitorQuoteThresholdStatusValidated:
		switch next {
		case FallbackCompetitorQuoteThresholdStatusRetired:
			return true
		}
		return false
	case FallbackCompetitorQuoteThresholdStatusPublished:
		switch next {
		case FallbackCompetitorQuoteThresholdStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackCompetitorQuoteThreshold) MoveTo(next FallbackCompetitorQuoteThresholdStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback competitor quote threshold %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *FallbackCompetitorQuoteThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FallbackCompetitorQuoteThreshold) EffectiveValue() float64 {
	return math.Round((float64(f.StartsAt)-float64(f.GraceDays))*100) / 100
}

func (f *FallbackCompetitorQuoteThreshold) Copy() *FallbackCompetitorQuoteThreshold {
	return &FallbackCompetitorQuoteThreshold{
		Code:      f.Code,
		Label:     f.Label,
		GraceDays: f.GraceDays,
		Retries:   f.Retries,
		StartsAt:  f.StartsAt,
		Reviewer:  f.Reviewer,
		Revision:  f.Revision,
		Ratio:     f.Ratio,
		Capacity:  f.Capacity,
		SKU:       f.SKU,
		Country:   f.Country,
		Status:    f.Status,
	}
}

func (f *FallbackCompetitorQuoteThreshold) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFallbackCompetitorQuoteThreshold starts a fallback competitor quote threshold in status created.
func NewFallbackCompetitorQuoteThreshold(code string, label string) *FallbackCompetitorQuoteThreshold {
	return &FallbackCompetitorQuoteThreshold{
		Code:      code,
		Label:     label,
		GraceDays: 0,
		Retries:   0,
		StartsAt:  0,
		Reviewer:  "",
		Revision:  0,
		Ratio:     0.0,
		Capacity:  0,
		SKU:       "",
		Country:   "",
		Status:    FallbackCompetitorQuoteThresholdStatusCreated,
	}
}

// FallbackCompetitorQuoteThresholdRule is a rule a fallback competitor quote threshold must pass. Check
// returns its problems, or none.
type FallbackCompetitorQuoteThresholdRule interface {
	Check(item *FallbackCompetitorQuoteThreshold) []string
}

type FallbackCompetitorQuoteThresholdCodePrefixRule struct {
	Prefix string
}

var _ FallbackCompetitorQuoteThresholdRule = (*FallbackCompetitorQuoteThresholdCodePrefixRule)(nil)

func (f *FallbackCompetitorQuoteThresholdCodePrefixRule) Check(item *FallbackCompetitorQuoteThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackCompetitorQuoteThresholdRevisionRangeRule struct {
	Min int
	Max int
}

var _ FallbackCompetitorQuoteThresholdRule = (*FallbackCompetitorQuoteThresholdRevisionRangeRule)(nil)

func (f *FallbackCompetitorQuoteThresholdRevisionRangeRule) Check(item *FallbackCompetitorQuoteThreshold) []string {
	value := item.Revision
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackCompetitorQuoteThresholdGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ FallbackCompetitorQuoteThresholdRule = (*FallbackCompetitorQuoteThresholdGraceDaysRangeRule)(nil)

func (f *FallbackCompetitorQuoteThresholdGraceDaysRangeRule) Check(item *FallbackCompetitorQuoteThreshold) []string {
	value := item.GraceDays
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackCompetitorQuoteThresholdRequiredCodeRule struct {
	Message string
}

var _ FallbackCompetitorQuoteThresholdRule = (*FallbackCompetitorQuoteThresholdRequiredCodeRule)(nil)

func (f *FallbackCompetitorQuoteThresholdRequiredCodeRule) Check(item *FallbackCompetitorQuoteThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FallbackCompetitorQuoteThresholdValidator runs every rule of a fallback competitor quote threshold.
type FallbackCompetitorQuoteThresholdValidator struct {
	Rules []FallbackCompetitorQuoteThresholdRule
}

func (f *FallbackCompetitorQuoteThresholdValidator) Validate(item *FallbackCompetitorQuoteThreshold) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackCompetitorQuoteThresholdValidator) RequireValid(item *FallbackCompetitorQuoteThreshold) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackCompetitorQuoteThresholdValidator) ValidateAll(items []*FallbackCompetitorQuoteThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackCompetitorQuoteThresholdValidator() *FallbackCompetitorQuoteThresholdValidator {
	return &FallbackCompetitorQuoteThresholdValidator{
		Rules: []FallbackCompetitorQuoteThresholdRule{
			&FallbackCompetitorQuoteThresholdCodePrefixRule{Prefix: "X"},
			&FallbackCompetitorQuoteThresholdRevisionRangeRule{Min: 32, Max: 3600},
			&FallbackCompetitorQuoteThresholdGraceDaysRangeRule{Min: 120, Max: 1000},
			&FallbackCompetitorQuoteThresholdRequiredCodeRule{
				Message: "fallback competitor quote threshold needs this field",
			},
		},
	}
}

// FallbackCompetitorQuoteThresholdStore keeps fallback competitor quote thresholds by code.
type FallbackCompetitorQuoteThresholdStore interface {
	Find(code string) (*FallbackCompetitorQuoteThreshold, bool)
	Save(item *FallbackCompetitorQuoteThreshold)
	Remove(code string) bool
	List() []*FallbackCompetitorQuoteThreshold
}

// MemoryFallbackCompetitorQuoteThresholdStore keeps records in memory, in the order they were first saved.
type MemoryFallbackCompetitorQuoteThresholdStore struct {
	Items map[string]*FallbackCompetitorQuoteThreshold
	Order []string
}

var _ FallbackCompetitorQuoteThresholdStore = (*MemoryFallbackCompetitorQuoteThresholdStore)(nil)

func (m *MemoryFallbackCompetitorQuoteThresholdStore) Find(code string) (*FallbackCompetitorQuoteThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackCompetitorQuoteThresholdStore) Save(item *FallbackCompetitorQuoteThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackCompetitorQuoteThresholdStore) Remove(code string) bool {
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

func (m *MemoryFallbackCompetitorQuoteThresholdStore) List() []*FallbackCompetitorQuoteThreshold {
	out := []*FallbackCompetitorQuoteThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackCompetitorQuoteThresholdStore() FallbackCompetitorQuoteThresholdStore {
	return &MemoryFallbackCompetitorQuoteThresholdStore{
		Items: map[string]*FallbackCompetitorQuoteThreshold{},
		Order: []string{},
	}
}

// CachedFallbackCompetitorQuoteThresholdStore serves reads from a short-lived cache in front of another
// store.
type CachedFallbackCompetitorQuoteThresholdStore struct {
	Inner  FallbackCompetitorQuoteThresholdStore
	Cache  *cache.TTLCache[*FallbackCompetitorQuoteThreshold]
	Hits   int
	Misses int
}

var _ FallbackCompetitorQuoteThresholdStore = (*CachedFallbackCompetitorQuoteThresholdStore)(nil)

func (c *CachedFallbackCompetitorQuoteThresholdStore) Find(code string) (*FallbackCompetitorQuoteThreshold, bool) {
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

func (c *CachedFallbackCompetitorQuoteThresholdStore) Save(item *FallbackCompetitorQuoteThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackCompetitorQuoteThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackCompetitorQuoteThresholdStore) List() []*FallbackCompetitorQuoteThreshold {
	return c.Inner.List()
}

func NewCachedFallbackCompetitorQuoteThresholdStore(inner FallbackCompetitorQuoteThresholdStore, ttl int, clockValue clock.Clock) FallbackCompetitorQuoteThresholdStore {
	return &CachedFallbackCompetitorQuoteThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackCompetitorQuoteThreshold](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackCompetitorQuoteThresholdQuery selects fallback competitor quote thresholds. Empty fields match all.
type FallbackCompetitorQuoteThresholdQuery struct {
	Country    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (f *FallbackCompetitorQuoteThresholdQuery) Matches(item *FallbackCompetitorQuoteThreshold) bool {
	if f.Country != "" && text.Normalize(item.Country) != text.Normalize(f.Country) {
		return false
	}
	if item.Retries < f.MinRetries {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackCompetitorQuoteThresholdQuery) Apply(items []*FallbackCompetitorQuoteThreshold) []*FallbackCompetitorQuoteThreshold {
	matched := collections.Filter(items, func(candidate *FallbackCompetitorQuoteThreshold) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackCompetitorQuoteThresholds(store FallbackCompetitorQuoteThresholdStore, query *FallbackCompetitorQuoteThresholdQuery) []*FallbackCompetitorQuoteThreshold {
	return query.Apply(store.List())
}

// FallbackCompetitorQuoteThresholdStep is one step of the fallback competitor quote threshold calculation.
type FallbackCompetitorQuoteThresholdStep interface {
	Describe() string
	Adjust(item *FallbackCompetitorQuoteThreshold, value float64) float64
}

type FallbackCompetitorQuoteThresholdStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ FallbackCompetitorQuoteThresholdStep = (*FallbackCompetitorQuoteThresholdStartsAtOffsetAdjuster)(nil)

func (f *FallbackCompetitorQuoteThresholdStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", f.Weight)
}

func (f *FallbackCompetitorQuoteThresholdStartsAtOffsetAdjuster) Adjust(item *FallbackCompetitorQuoteThreshold, value float64) float64 {
	return value + float64(item.StartsAt)*f.Weight
}

type PercentFallbackCompetitorQuoteThresholdAdjuster struct {
	Percent float64
}

var _ FallbackCompetitorQuoteThresholdStep = (*PercentFallbackCompetitorQuoteThresholdAdjuster)(nil)

func (p *PercentFallbackCompetitorQuoteThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackCompetitorQuoteThresholdAdjuster) Adjust(item *FallbackCompetitorQuoteThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingFallbackCompetitorQuoteThresholdAdjuster struct {
	Step float64
}

var _ FallbackCompetitorQuoteThresholdStep = (*RoundingFallbackCompetitorQuoteThresholdAdjuster)(nil)

func (r *RoundingFallbackCompetitorQuoteThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackCompetitorQuoteThresholdAdjuster) Adjust(item *FallbackCompetitorQuoteThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FallbackCompetitorQuoteThresholdEngine runs the fallback competitor quote threshold steps in order and
// keeps a trace of each.
type FallbackCompetitorQuoteThresholdEngine struct {
	Steps   []FallbackCompetitorQuoteThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackCompetitorQuoteThresholdEngine) Price(item *FallbackCompetitorQuoteThreshold) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackCompetitorQuoteThresholdEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackCompetitorQuoteThresholdEngine) EvaluateAll(items []*FallbackCompetitorQuoteThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackCompetitorQuoteThresholdEngine() *FallbackCompetitorQuoteThresholdEngine {
	return &FallbackCompetitorQuoteThresholdEngine{
		Steps: []FallbackCompetitorQuoteThresholdStep{
			&FallbackCompetitorQuoteThresholdStartsAtOffsetAdjuster{Weight: 0.97},
			&PercentFallbackCompetitorQuoteThresholdAdjuster{Percent: 21.6},
			&RoundingFallbackCompetitorQuoteThresholdAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 50530.4,
	}
}

// FallbackCompetitorQuoteThresholdWorkflow moves fallback competitor quote thresholds through their life
// cycle and keeps a journal of what it did.
type FallbackCompetitorQuoteThresholdWorkflow struct {
	Store     FallbackCompetitorQuoteThresholdStore
	Validator *FallbackCompetitorQuoteThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackCompetitorQuoteThresholdEngine
}

func (f *FallbackCompetitorQuoteThresholdWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackCompetitorQuoteThresholdWorkflow) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback competitor quote threshold %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackCompetitorQuoteThresholdStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (f *FallbackCompetitorQuoteThresholdWorkflow) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback competitor quote threshold %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackCompetitorQuoteThresholdStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (f *FallbackCompetitorQuoteThresholdWorkflow) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback competitor quote threshold %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackCompetitorQuoteThresholdWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackCompetitorQuoteThresholdWorkflow(store FallbackCompetitorQuoteThresholdStore, clockValue clock.Clock) *FallbackCompetitorQuoteThresholdWorkflow {
	return &FallbackCompetitorQuoteThresholdWorkflow{
		Store:     store,
		Validator: DefaultFallbackCompetitorQuoteThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackCompetitorQuoteThresholdEngine(),
	}
}

// FallbackCompetitorQuoteThresholdBudgetFit counts how many amounts fit in a budget of 39904.0, in order.
func FallbackCompetitorQuoteThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39904.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FallbackCompetitorQuoteThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FallbackCompetitorQuoteThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeFallbackCompetitorQuoteThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
