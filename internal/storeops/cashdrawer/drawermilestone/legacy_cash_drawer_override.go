package drawermilestone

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

// LegacyCashDrawerOverrideStatus where a legacy cash drawer override is in its life cycle.
type LegacyCashDrawerOverrideStatus string

const (
	LegacyCashDrawerOverrideStatusDraft     LegacyCashDrawerOverrideStatus = "draft"
	LegacyCashDrawerOverrideStatusPending   LegacyCashDrawerOverrideStatus = "pending"
	LegacyCashDrawerOverrideStatusActive    LegacyCashDrawerOverrideStatus = "active"
	LegacyCashDrawerOverrideStatusSuspended LegacyCashDrawerOverrideStatus = "suspended"
	LegacyCashDrawerOverrideStatusClosed    LegacyCashDrawerOverrideStatus = "closed"
)

// LegacyCashDrawerOverride is the record of a legacy cash drawer override and its current status.
type LegacyCashDrawerOverride struct {
	Code        string
	Label       string
	Discount    float64
	Margin      float64
	ExpiresAt   int
	ExternalRef string
	OwnerID     string
	Maximum     float64
	Rate        float64
	Budget      float64
	Status      LegacyCashDrawerOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyCashDrawerOverride) IsTerminal() bool {
	switch l.Status {
	case LegacyCashDrawerOverrideStatusClosed:
		return true
	}
	return false
}

func (l *LegacyCashDrawerOverride) CanMoveTo(next LegacyCashDrawerOverrideStatus) bool {
	switch l.Status {
	case LegacyCashDrawerOverrideStatusDraft:
		switch next {
		case LegacyCashDrawerOverrideStatusActive, LegacyCashDrawerOverrideStatusSuspended:
			return true
		}
		return false
	case LegacyCashDrawerOverrideStatusPending:
		return next == LegacyCashDrawerOverrideStatusActive || next == LegacyCashDrawerOverrideStatusClosed
	case LegacyCashDrawerOverrideStatusActive:
		switch next {
		case LegacyCashDrawerOverrideStatusClosed:
			return true
		}
		return false
	case LegacyCashDrawerOverrideStatusSuspended:
		switch next {
		case LegacyCashDrawerOverrideStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyCashDrawerOverride) MoveTo(next LegacyCashDrawerOverrideStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy cash drawer override %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyCashDrawerOverride) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *LegacyCashDrawerOverride) AdjustedValue() float64 {
	return math.Round((l.Budget-l.Discount)*100) / 100
}

func (l *LegacyCashDrawerOverride) Copy() *LegacyCashDrawerOverride {
	return &LegacyCashDrawerOverride{
		Code:        l.Code,
		Label:       l.Label,
		Discount:    l.Discount,
		Margin:      l.Margin,
		ExpiresAt:   l.ExpiresAt,
		ExternalRef: l.ExternalRef,
		OwnerID:     l.OwnerID,
		Maximum:     l.Maximum,
		Rate:        l.Rate,
		Budget:      l.Budget,
		Status:      l.Status,
	}
}

func (l *LegacyCashDrawerOverride) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLegacyCashDrawerOverride starts a legacy cash drawer override in status draft.
func NewLegacyCashDrawerOverride(code string, label string) *LegacyCashDrawerOverride {
	return &LegacyCashDrawerOverride{
		Code:        code,
		Label:       label,
		Discount:    0.0,
		Margin:      0.0,
		ExpiresAt:   0,
		ExternalRef: "",
		OwnerID:     "",
		Maximum:     0.0,
		Rate:        0.0,
		Budget:      0.0,
		Status:      LegacyCashDrawerOverrideStatusDraft,
	}
}

// LegacyCashDrawerOverrideRule is a rule a legacy cash drawer override must pass. Check returns its problems,
// or none.
type LegacyCashDrawerOverrideRule interface {
	Check(item *LegacyCashDrawerOverride) []string
}

type LegacyCashDrawerOverrideOwnerIDLengthRule struct {
	MaxLength int
}

var _ LegacyCashDrawerOverrideRule = (*LegacyCashDrawerOverrideOwnerIDLengthRule)(nil)

func (l *LegacyCashDrawerOverrideOwnerIDLengthRule) Check(item *LegacyCashDrawerOverride) []string {
	size := len(item.OwnerID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyCashDrawerOverrideMarginRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyCashDrawerOverrideRule = (*LegacyCashDrawerOverrideMarginRangeRule)(nil)

func (l *LegacyCashDrawerOverrideMarginRangeRule) Check(item *LegacyCashDrawerOverride) []string {
	value := item.Margin
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyCashDrawerOverrideRequiredLabelRule struct {
	Message string
}

var _ LegacyCashDrawerOverrideRule = (*LegacyCashDrawerOverrideRequiredLabelRule)(nil)

func (l *LegacyCashDrawerOverrideRequiredLabelRule) Check(item *LegacyCashDrawerOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCashDrawerOverrideDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyCashDrawerOverrideRule = (*LegacyCashDrawerOverrideDiscountRangeRule)(nil)

func (l *LegacyCashDrawerOverrideDiscountRangeRule) Check(item *LegacyCashDrawerOverride) []string {
	value := item.Discount
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyCashDrawerOverrideAllowedCodeRule struct {
	Allowed []string
}

var _ LegacyCashDrawerOverrideRule = (*LegacyCashDrawerOverrideAllowedCodeRule)(nil)

func (l *LegacyCashDrawerOverrideAllowedCodeRule) Check(item *LegacyCashDrawerOverride) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type LegacyCashDrawerOverrideExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ LegacyCashDrawerOverrideRule = (*LegacyCashDrawerOverrideExpiresAtRangeRule)(nil)

func (l *LegacyCashDrawerOverrideExpiresAtRangeRule) Check(item *LegacyCashDrawerOverride) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, l.Max))
	}
	return problems
}

// LegacyCashDrawerOverrideValidator runs every rule of a legacy cash drawer override.
type LegacyCashDrawerOverrideValidator struct {
	Rules []LegacyCashDrawerOverrideRule
}

func (l *LegacyCashDrawerOverrideValidator) Validate(item *LegacyCashDrawerOverride) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LegacyCashDrawerOverrideValidator) RequireValid(item *LegacyCashDrawerOverride) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyCashDrawerOverrideValidator) ValidateAll(items []*LegacyCashDrawerOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyCashDrawerOverrideValidator() *LegacyCashDrawerOverrideValidator {
	return &LegacyCashDrawerOverrideValidator{
		Rules: []LegacyCashDrawerOverrideRule{
			&LegacyCashDrawerOverrideOwnerIDLengthRule{MaxLength: 86400},
			&LegacyCashDrawerOverrideMarginRangeRule{Min: 9.3, Max: 3035.9},
			&LegacyCashDrawerOverrideRequiredLabelRule{Message: "legacy cash drawer override needs an entry"},
			&LegacyCashDrawerOverrideDiscountRangeRule{Min: 5.4, Max: 269.7},
			&LegacyCashDrawerOverrideAllowedCodeRule{Allowed: []string{}},
			&LegacyCashDrawerOverrideExpiresAtRangeRule{Min: 16, Max: 86400},
		},
	}
}

// LegacyCashDrawerOverrideStore keeps legacy cash drawer overrides by code.
type LegacyCashDrawerOverrideStore interface {
	Find(code string) (*LegacyCashDrawerOverride, bool)
	Save(item *LegacyCashDrawerOverride)
	Remove(code string) bool
	List() []*LegacyCashDrawerOverride
}

// MemoryLegacyCashDrawerOverrideStore keeps records in memory, in the order they were first saved.
type MemoryLegacyCashDrawerOverrideStore struct {
	Items map[string]*LegacyCashDrawerOverride
	Order []string
}

var _ LegacyCashDrawerOverrideStore = (*MemoryLegacyCashDrawerOverrideStore)(nil)

func (m *MemoryLegacyCashDrawerOverrideStore) Find(code string) (*LegacyCashDrawerOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyCashDrawerOverrideStore) Save(item *LegacyCashDrawerOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyCashDrawerOverrideStore) Remove(code string) bool {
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

func (m *MemoryLegacyCashDrawerOverrideStore) List() []*LegacyCashDrawerOverride {
	out := []*LegacyCashDrawerOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyCashDrawerOverrideStore() LegacyCashDrawerOverrideStore {
	return &MemoryLegacyCashDrawerOverrideStore{
		Items: map[string]*LegacyCashDrawerOverride{},
		Order: []string{},
	}
}

// CachedLegacyCashDrawerOverrideStore serves reads from a short-lived cache in front of another store.
type CachedLegacyCashDrawerOverrideStore struct {
	Inner  LegacyCashDrawerOverrideStore
	Cache  *cache.TTLCache[*LegacyCashDrawerOverride]
	Hits   int
	Misses int
}

var _ LegacyCashDrawerOverrideStore = (*CachedLegacyCashDrawerOverrideStore)(nil)

func (c *CachedLegacyCashDrawerOverrideStore) Find(code string) (*LegacyCashDrawerOverride, bool) {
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

func (c *CachedLegacyCashDrawerOverrideStore) Save(item *LegacyCashDrawerOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyCashDrawerOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyCashDrawerOverrideStore) List() []*LegacyCashDrawerOverride {
	return c.Inner.List()
}

func NewCachedLegacyCashDrawerOverrideStore(inner LegacyCashDrawerOverrideStore, ttl int, clockValue clock.Clock) LegacyCashDrawerOverrideStore {
	return &CachedLegacyCashDrawerOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyCashDrawerOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyCashDrawerOverrideQuery selects legacy cash drawer overrides. Empty fields match all.
type LegacyCashDrawerOverrideQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (l *LegacyCashDrawerOverrideQuery) Matches(item *LegacyCashDrawerOverride) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Margin < l.MinMargin {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyCashDrawerOverrideQuery) Apply(items []*LegacyCashDrawerOverride) []*LegacyCashDrawerOverride {
	matched := collections.Filter(items, func(candidate *LegacyCashDrawerOverride) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyCashDrawerOverrides(store LegacyCashDrawerOverrideStore, query *LegacyCashDrawerOverrideQuery) []*LegacyCashDrawerOverride {
	return query.Apply(store.List())
}

// LegacyCashDrawerOverrideStep is one step of the legacy cash drawer override calculation.
type LegacyCashDrawerOverrideStep interface {
	Describe() string
	Adjust(item *LegacyCashDrawerOverride, value float64) float64
}

type FlaggedLegacyCashDrawerOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyCashDrawerOverrideStep = (*FlaggedLegacyCashDrawerOverrideAdjuster)(nil)

func (f *FlaggedLegacyCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyCashDrawerOverrideAdjuster) Adjust(item *LegacyCashDrawerOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumLegacyCashDrawerOverrideAdjuster struct {
	Minimum float64
}

var _ LegacyCashDrawerOverrideStep = (*MinimumLegacyCashDrawerOverrideAdjuster)(nil)

func (m *MinimumLegacyCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyCashDrawerOverrideAdjuster) Adjust(item *LegacyCashDrawerOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LegacyCashDrawerOverrideDiscountOffsetAdjuster struct {
	Weight float64
}

var _ LegacyCashDrawerOverrideStep = (*LegacyCashDrawerOverrideDiscountOffsetAdjuster)(nil)

func (l *LegacyCashDrawerOverrideDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", l.Weight)
}

func (l *LegacyCashDrawerOverrideDiscountOffsetAdjuster) Adjust(item *LegacyCashDrawerOverride, value float64) float64 {
	return value + item.Discount*l.Weight
}

type PercentLegacyCashDrawerOverrideAdjuster struct {
	Percent float64
}

var _ LegacyCashDrawerOverrideStep = (*PercentLegacyCashDrawerOverrideAdjuster)(nil)

func (p *PercentLegacyCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyCashDrawerOverrideAdjuster) Adjust(item *LegacyCashDrawerOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelLegacyCashDrawerOverrideAdjuster struct {
	Factors map[string]float64
}

var _ LegacyCashDrawerOverrideStep = (*LabelLegacyCashDrawerOverrideAdjuster)(nil)

func (l *LabelLegacyCashDrawerOverrideAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLegacyCashDrawerOverrideAdjuster) Adjust(item *LegacyCashDrawerOverride, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLegacyCashDrawerOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyCashDrawerOverrideStep = (*TieredLegacyCashDrawerOverrideAdjuster)(nil)

func (tlcdoa *TieredLegacyCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcdoa.Bounds))
}

func (tlcdoa *TieredLegacyCashDrawerOverrideAdjuster) Adjust(item *LegacyCashDrawerOverride, value float64) float64 {
	for index := range len(tlcdoa.Bounds) {
		if value <= tlcdoa.Bounds[index] && index < len(tlcdoa.Rates) {
			return value * tlcdoa.Rates[index]
		}
	}
	return value
}

// LegacyCashDrawerOverrideEngine runs the legacy cash drawer override steps in order and keeps a trace of
// each.
type LegacyCashDrawerOverrideEngine struct {
	Steps   []LegacyCashDrawerOverrideStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyCashDrawerOverrideEngine) Run(item *LegacyCashDrawerOverride) float64 {
	current := item.AdjustedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyCashDrawerOverrideEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyCashDrawerOverrideEngine) EvaluateAll(items []*LegacyCashDrawerOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyCashDrawerOverrideEngine(flagsValue *flags.Registry) *LegacyCashDrawerOverrideEngine {
	return &LegacyCashDrawerOverrideEngine{
		Steps: []LegacyCashDrawerOverrideStep{
			&FlaggedLegacyCashDrawerOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-cash-drawer-override-weighted",
				Percent: -8.9,
			},
			&MinimumLegacyCashDrawerOverrideAdjuster{Minimum: 49.2},
			&LegacyCashDrawerOverrideDiscountOffsetAdjuster{Weight: 1.77},
			&PercentLegacyCashDrawerOverrideAdjuster{Percent: -8.5},
			&LabelLegacyCashDrawerOverrideAdjuster{Factors: map[string]float64{"central": 0.83, "east": 0.92}},
			&TieredLegacyCashDrawerOverrideAdjuster{
				Bounds: []float64{7544.0, 9780.0},
				Rates:  []float64{0.82, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 78666.3,
	}
}

// LegacyCashDrawerOverrideCoordinator moves legacy cash drawer overrides through their life cycle and keeps a
// journal of what it did.
type LegacyCashDrawerOverrideCoordinator struct {
	Store     LegacyCashDrawerOverrideStore
	Validator *LegacyCashDrawerOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyCashDrawerOverrideEngine
}

func (l *LegacyCashDrawerOverrideCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyCashDrawerOverrideCoordinator) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy cash drawer override %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyCashDrawerOverrideStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LegacyCashDrawerOverrideCoordinator) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy cash drawer override %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyCashDrawerOverrideStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LegacyCashDrawerOverrideCoordinator) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy cash drawer override %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyCashDrawerOverrideCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewLegacyCashDrawerOverrideCoordinator(store LegacyCashDrawerOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyCashDrawerOverrideCoordinator {
	return &LegacyCashDrawerOverrideCoordinator{
		Store:     store,
		Validator: DefaultLegacyCashDrawerOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyCashDrawerOverrideEngine(flagsValue),
	}
}

// ClassifyLegacyCashDrawerOverride names the band a legacy cash drawer override score falls in.
func ClassifyLegacyCashDrawerOverride(score float64) string {
	if score < 26.6 {
		return "low"
	}
	if score < 31.0 {
		return "medium"
	}
	if score < 35.5 {
		return "high"
	}
	if score < 90.1 {
		return "watch"
	}
	return "elevated"
}

func MergeLegacyCashDrawerOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLegacyCashDrawerOverrideCode puts a legacy cash drawer override code in its canonical LCDO- form.
func NormalizeLegacyCashDrawerOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LCDO-") {
		return clean
	}
	return fmt.Sprintf("LCDO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LegacyCashDrawerOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
