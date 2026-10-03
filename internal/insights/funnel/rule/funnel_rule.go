// Package rule holds the funnel rule records of insights's funnel work, and the rules, stores, and
// calculations around them.
package rule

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

// FunnelRuleStatus where a funnel rule is in its life cycle.
type FunnelRuleStatus string

const (
	FunnelRuleStatusIdle     FunnelRuleStatus = "idle"
	FunnelRuleStatusWarming  FunnelRuleStatus = "warming"
	FunnelRuleStatusReady    FunnelRuleStatus = "ready"
	FunnelRuleStatusDraining FunnelRuleStatus = "draining"
	FunnelRuleStatusStopped  FunnelRuleStatus = "stopped"
)

// FunnelRule is the record of a funnel rule and its current status.
type FunnelRule struct {
	Code      string
	Title     string
	BatchSize int
	Region    string
	Summary   string
	Currency  string
	Status    FunnelRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelRule) IsTerminal() bool {
	switch f.Status {
	case FunnelRuleStatusStopped:
		return true
	}
	return false
}

func (f *FunnelRule) CanMoveTo(next FunnelRuleStatus) bool {
	switch f.Status {
	case FunnelRuleStatusIdle:
		return next == FunnelRuleStatusReady
	case FunnelRuleStatusWarming:
		return next == FunnelRuleStatusDraining
	case FunnelRuleStatusReady:
		switch next {
		case FunnelRuleStatusDraining:
			return true
		}
		return false
	case FunnelRuleStatusDraining:
		return next == FunnelRuleStatusStopped
	}
	return false
}

func (f *FunnelRule) MoveTo(next FunnelRuleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel rule %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelRule) Label() string {
	return fmt.Sprintf("%v %v", "funnel rule", f.Code)
}

func (f *FunnelRule) MeasuredValue() float64 {
	return float64(f.BatchSize)
}

func (f *FunnelRule) Copy() *FunnelRule {
	return &FunnelRule{
		Code:      f.Code,
		Title:     f.Title,
		BatchSize: f.BatchSize,
		Region:    f.Region,
		Summary:   f.Summary,
		Currency:  f.Currency,
		Status:    f.Status,
	}
}

func (f *FunnelRule) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFunnelRule starts a funnel rule in status idle.
func NewFunnelRule(code string, title string) *FunnelRule {
	return &FunnelRule{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		Region:    "",
		Summary:   "",
		Currency:  "",
		Status:    FunnelRuleStatusIdle,
	}
}

// FunnelRuleRule is a rule a funnel rule must pass. Check returns its problems, or none.
type FunnelRuleRule interface {
	Check(item *FunnelRule) []string
}

type FunnelRuleRequiredRegionRule struct {
	Message string
}

var _ FunnelRuleRule = (*FunnelRuleRequiredRegionRule)(nil)

func (f *FunnelRuleRequiredRegionRule) Check(item *FunnelRule) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelRuleRegionLengthRule struct {
	MaxLength int
}

var _ FunnelRuleRule = (*FunnelRuleRegionLengthRule)(nil)

func (f *FunnelRuleRegionLengthRule) Check(item *FunnelRule) []string {
	size := len(item.Region)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelRuleTitleLengthRule struct {
	MaxLength int
}

var _ FunnelRuleRule = (*FunnelRuleTitleLengthRule)(nil)

func (f *FunnelRuleTitleLengthRule) Check(item *FunnelRule) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelRuleRequiredSummaryRule struct {
	Message string
}

var _ FunnelRuleRule = (*FunnelRuleRequiredSummaryRule)(nil)

func (f *FunnelRuleRequiredSummaryRule) Check(item *FunnelRule) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FunnelRuleValidator runs every rule of a funnel rule.
type FunnelRuleValidator struct {
	Rules []FunnelRuleRule
}

func (f *FunnelRuleValidator) Validate(item *FunnelRule) []string {
	problems := []string{}
	for _, ruleValue := range f.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (f *FunnelRuleValidator) RequireValid(item *FunnelRule) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelRuleValidator) ValidateAll(items []*FunnelRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelRuleValidator() *FunnelRuleValidator {
	return &FunnelRuleValidator{
		Rules: []FunnelRuleRule{
			&FunnelRuleRequiredRegionRule{Message: "funnel rule needs this field"},
			&FunnelRuleRegionLengthRule{MaxLength: 1000},
			&FunnelRuleTitleLengthRule{MaxLength: 1000},
			&FunnelRuleRequiredSummaryRule{Message: "funnel rule needs an entry"},
		},
	}
}

// FunnelRuleStore keeps funnel rules by code.
type FunnelRuleStore interface {
	Find(code string) (*FunnelRule, bool)
	Save(item *FunnelRule)
	Remove(code string) bool
	List() []*FunnelRule
}

// MemoryFunnelRuleStore keeps records in memory, in the order they were first saved.
type MemoryFunnelRuleStore struct {
	Items map[string]*FunnelRule
	Order []string
}

var _ FunnelRuleStore = (*MemoryFunnelRuleStore)(nil)

func (m *MemoryFunnelRuleStore) Find(code string) (*FunnelRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelRuleStore) Save(item *FunnelRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelRuleStore) Remove(code string) bool {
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

func (m *MemoryFunnelRuleStore) List() []*FunnelRule {
	out := []*FunnelRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelRuleStore() FunnelRuleStore {
	return &MemoryFunnelRuleStore{Items: map[string]*FunnelRule{}, Order: []string{}}
}

// CachedFunnelRuleStore serves reads from a short-lived cache in front of another store.
type CachedFunnelRuleStore struct {
	Inner  FunnelRuleStore
	Cache  *cache.TTLCache[*FunnelRule]
	Hits   int
	Misses int
}

var _ FunnelRuleStore = (*CachedFunnelRuleStore)(nil)

func (c *CachedFunnelRuleStore) Find(code string) (*FunnelRule, bool) {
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

func (c *CachedFunnelRuleStore) Save(item *FunnelRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelRuleStore) List() []*FunnelRule {
	return c.Inner.List()
}

func NewCachedFunnelRuleStore(inner FunnelRuleStore, ttl int, clockValue clock.Clock) FunnelRuleStore {
	return &CachedFunnelRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelRule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelRuleQuery selects funnel rules. Empty fields match all.
type FunnelRuleQuery struct {
	Region       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (f *FunnelRuleQuery) Matches(item *FunnelRule) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.BatchSize < f.MinBatchSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelRuleQuery) Apply(items []*FunnelRule) []*FunnelRule {
	matched := collections.Filter(items, func(candidate *FunnelRule) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelRules(store FunnelRuleStore, query *FunnelRuleQuery) []*FunnelRule {
	return query.Apply(store.List())
}

// FunnelRuleFactor is one step of the funnel rule calculation.
type FunnelRuleFactor interface {
	Describe() string
	Adjust(item *FunnelRule, value float64) float64
}

type FunnelRuleBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ FunnelRuleFactor = (*FunnelRuleBatchSizeOffsetAdjuster)(nil)

func (f *FunnelRuleBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", f.Weight)
}

func (f *FunnelRuleBatchSizeOffsetAdjuster) Adjust(item *FunnelRule, value float64) float64 {
	return value + float64(item.BatchSize)*f.Weight
}

type RoundingFunnelRuleAdjuster struct {
	Step float64
}

var _ FunnelRuleFactor = (*RoundingFunnelRuleAdjuster)(nil)

func (r *RoundingFunnelRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFunnelRuleAdjuster) Adjust(item *FunnelRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFunnelRuleAdjuster struct {
	Minimum float64
}

var _ FunnelRuleFactor = (*MinimumFunnelRuleAdjuster)(nil)

func (m *MinimumFunnelRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFunnelRuleAdjuster) Adjust(item *FunnelRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedFunnelRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FunnelRuleFactor = (*FlaggedFunnelRuleAdjuster)(nil)

func (f *FlaggedFunnelRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFunnelRuleAdjuster) Adjust(item *FunnelRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionFunnelRuleAdjuster struct {
	Factors map[string]float64
}

var _ FunnelRuleFactor = (*RegionFunnelRuleAdjuster)(nil)

func (r *RegionFunnelRuleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionFunnelRuleAdjuster) Adjust(item *FunnelRule, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapFunnelRuleAdjuster struct {
	Cap float64
}

var _ FunnelRuleFactor = (*CapFunnelRuleAdjuster)(nil)

func (c *CapFunnelRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFunnelRuleAdjuster) Adjust(item *FunnelRule, value float64) float64 {
	return min(value, c.Cap)
}

// FunnelRuleEngine runs the funnel rule steps in order and keeps a trace of each.
type FunnelRuleEngine struct {
	Steps   []FunnelRuleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelRuleEngine) Evaluate(item *FunnelRule) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelRuleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelRuleEngine) EvaluateAll(items []*FunnelRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFunnelRuleEngine(flagsValue *flags.Registry) *FunnelRuleEngine {
	return &FunnelRuleEngine{
		Steps: []FunnelRuleFactor{
			&FunnelRuleBatchSizeOffsetAdjuster{Weight: 1.92},
			&RoundingFunnelRuleAdjuster{Step: 0.05},
			&MinimumFunnelRuleAdjuster{Minimum: 34.3},
			&FlaggedFunnelRuleAdjuster{Flags: flagsValue, Flag: "funnel-rule-rolling", Percent: 5.5},
			&RegionFunnelRuleAdjuster{Factors: map[string]float64{"east": 1.14, "north": 1.22, "central": 0.85}},
			&CapFunnelRuleAdjuster{Cap: 24366.0},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 73294.9,
	}
}

// FunnelRuleDesk moves funnel rules through their life cycle and keeps a journal of what it did.
type FunnelRuleDesk struct {
	Store     FunnelRuleStore
	Validator *FunnelRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelRuleEngine
}

func (f *FunnelRuleDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelRuleDesk) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel rule %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelRuleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *FunnelRuleDesk) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel rule %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelRuleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *FunnelRuleDesk) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel rule %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelRuleDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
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

func NewFunnelRuleDesk(store FunnelRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *FunnelRuleDesk {
	return &FunnelRuleDesk{
		Store:     store,
		Validator: DefaultFunnelRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelRuleEngine(flagsValue),
	}
}

// NormalizeFunnelRuleCode puts a funnel rule code in its canonical FR- form.
func NormalizeFunnelRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FR-") {
		return clean
	}
	return fmt.Sprintf("FR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFunnelRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FunnelRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyFunnelRule names the band a funnel rule score falls in.
func ClassifyFunnelRule(score float64) string {
	if score < 10.3 {
		return "minimal"
	}
	if score < 32.3 {
		return "watch"
	}
	if score < 32.7 {
		return "high"
	}
	if score < 39.0 {
		return "critical"
	}
	return "elevated"
}
