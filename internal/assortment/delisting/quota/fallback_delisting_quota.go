// Package quota holds the fallback delisting quota records of assortment's delisting work, and the rules,
// stores, and calculations around them.
package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackDelistingQuotaStatus where a fallback delisting quota is in its life cycle.
type FallbackDelistingQuotaStatus string

const (
	FallbackDelistingQuotaStatusNew     FallbackDelistingQuotaStatus = "new"
	FallbackDelistingQuotaStatusQueued  FallbackDelistingQuotaStatus = "queued"
	FallbackDelistingQuotaStatusRunning FallbackDelistingQuotaStatus = "running"
	FallbackDelistingQuotaStatusDone    FallbackDelistingQuotaStatus = "done"
	FallbackDelistingQuotaStatusFailed  FallbackDelistingQuotaStatus = "failed"
)

// FallbackDelistingQuota is the record of a fallback delisting quota and its current status.
type FallbackDelistingQuota struct {
	Code       string
	Name       string
	MarginRate float64
	Visible    bool
	SKU        string
	Maximum    float64
	Status     FallbackDelistingQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackDelistingQuota) IsTerminal() bool {
	switch f.Status {
	case FallbackDelistingQuotaStatusFailed:
		return true
	}
	return false
}

func (f *FallbackDelistingQuota) CanMoveTo(next FallbackDelistingQuotaStatus) bool {
	switch f.Status {
	case FallbackDelistingQuotaStatusNew:
		return next == FallbackDelistingQuotaStatusQueued
	case FallbackDelistingQuotaStatusQueued:
		switch next {
		case FallbackDelistingQuotaStatusFailed:
			return true
		}
		return false
	case FallbackDelistingQuotaStatusRunning:
		switch next {
		case FallbackDelistingQuotaStatusDone, FallbackDelistingQuotaStatusFailed:
			return true
		}
		return false
	case FallbackDelistingQuotaStatusDone:
		switch next {
		case FallbackDelistingQuotaStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackDelistingQuota) MoveTo(next FallbackDelistingQuotaStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback delisting quota %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackDelistingQuota) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FallbackDelistingQuota) NetValue() float64 {
	return math.Round(f.MarginRate*f.Maximum*100) / 100
}

func (f *FallbackDelistingQuota) Copy() *FallbackDelistingQuota {
	return &FallbackDelistingQuota{
		Code:       f.Code,
		Name:       f.Name,
		MarginRate: f.MarginRate,
		Visible:    f.Visible,
		SKU:        f.SKU,
		Maximum:    f.Maximum,
		Status:     f.Status,
	}
}

func (f *FallbackDelistingQuota) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackDelistingQuota starts a fallback delisting quota in status new.
func NewFallbackDelistingQuota(code string, name string) *FallbackDelistingQuota {
	return &FallbackDelistingQuota{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		Visible:    false,
		SKU:        "",
		Maximum:    0.0,
		Status:     FallbackDelistingQuotaStatusNew,
	}
}

// FallbackDelistingQuotaRule is a rule a fallback delisting quota must pass. Check returns its problems, or
// none.
type FallbackDelistingQuotaRule interface {
	Check(item *FallbackDelistingQuota) []string
}

type FallbackDelistingQuotaRequiredCodeRule struct {
	Message string
}

var _ FallbackDelistingQuotaRule = (*FallbackDelistingQuotaRequiredCodeRule)(nil)

func (f *FallbackDelistingQuotaRequiredCodeRule) Check(item *FallbackDelistingQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackDelistingQuotaVisibleGuardRule struct {
	Limit float64
}

var _ FallbackDelistingQuotaRule = (*FallbackDelistingQuotaVisibleGuardRule)(nil)

func (f *FallbackDelistingQuotaVisibleGuardRule) Check(item *FallbackDelistingQuota) []string {
	if item.Visible && item.MarginRate > f.Limit {
		return []string{fmt.Sprintf("margin rate %v exceeds %v while visible", item.MarginRate, f.Limit)}
	}
	return []string{}
}

type FallbackDelistingQuotaSKULengthRule struct {
	MaxLength int
}

var _ FallbackDelistingQuotaRule = (*FallbackDelistingQuotaSKULengthRule)(nil)

func (f *FallbackDelistingQuotaSKULengthRule) Check(item *FallbackDelistingQuota) []string {
	size := len(item.SKU)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackDelistingQuotaCodeLengthRule struct {
	MaxLength int
}

var _ FallbackDelistingQuotaRule = (*FallbackDelistingQuotaCodeLengthRule)(nil)

func (f *FallbackDelistingQuotaCodeLengthRule) Check(item *FallbackDelistingQuota) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackDelistingQuotaAllowedCodeRule struct {
	Allowed []string
}

var _ FallbackDelistingQuotaRule = (*FallbackDelistingQuotaAllowedCodeRule)(nil)

func (f *FallbackDelistingQuotaAllowedCodeRule) Check(item *FallbackDelistingQuota) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

// FallbackDelistingQuotaValidator runs every rule of a fallback delisting quota.
type FallbackDelistingQuotaValidator struct {
	Rules []FallbackDelistingQuotaRule
}

func (f *FallbackDelistingQuotaValidator) Validate(item *FallbackDelistingQuota) []string {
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

func (f *FallbackDelistingQuotaValidator) RequireValid(item *FallbackDelistingQuota) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackDelistingQuotaValidator) ValidateAll(items []*FallbackDelistingQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackDelistingQuotaValidator() *FallbackDelistingQuotaValidator {
	return &FallbackDelistingQuotaValidator{
		Rules: []FallbackDelistingQuotaRule{
			&FallbackDelistingQuotaRequiredCodeRule{Message: "fallback delisting quota needs this field"},
			&FallbackDelistingQuotaVisibleGuardRule{Limit: 1.9},
			&FallbackDelistingQuotaSKULengthRule{MaxLength: 1000},
			&FallbackDelistingQuotaCodeLengthRule{MaxLength: 1000},
			&FallbackDelistingQuotaAllowedCodeRule{Allowed: []string{"scheduled", "capped"}},
		},
	}
}

// FallbackDelistingQuotaStore keeps fallback delisting quotas by code.
type FallbackDelistingQuotaStore interface {
	Find(code string) (*FallbackDelistingQuota, bool)
	Save(item *FallbackDelistingQuota)
	Remove(code string) bool
	List() []*FallbackDelistingQuota
}

// MemoryFallbackDelistingQuotaStore keeps records in memory, in the order they were first saved.
type MemoryFallbackDelistingQuotaStore struct {
	Items map[string]*FallbackDelistingQuota
	Order []string
}

var _ FallbackDelistingQuotaStore = (*MemoryFallbackDelistingQuotaStore)(nil)

func (m *MemoryFallbackDelistingQuotaStore) Find(code string) (*FallbackDelistingQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackDelistingQuotaStore) Save(item *FallbackDelistingQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackDelistingQuotaStore) Remove(code string) bool {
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

func (m *MemoryFallbackDelistingQuotaStore) List() []*FallbackDelistingQuota {
	out := []*FallbackDelistingQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackDelistingQuotaStore() FallbackDelistingQuotaStore {
	return &MemoryFallbackDelistingQuotaStore{Items: map[string]*FallbackDelistingQuota{}, Order: []string{}}
}

// CachedFallbackDelistingQuotaStore serves reads from a short-lived cache in front of another store.
type CachedFallbackDelistingQuotaStore struct {
	Inner  FallbackDelistingQuotaStore
	Cache  *cache.TTLCache[*FallbackDelistingQuota]
	Hits   int
	Misses int
}

var _ FallbackDelistingQuotaStore = (*CachedFallbackDelistingQuotaStore)(nil)

func (c *CachedFallbackDelistingQuotaStore) Find(code string) (*FallbackDelistingQuota, bool) {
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

func (c *CachedFallbackDelistingQuotaStore) Save(item *FallbackDelistingQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackDelistingQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackDelistingQuotaStore) List() []*FallbackDelistingQuota {
	return c.Inner.List()
}

func NewCachedFallbackDelistingQuotaStore(inner FallbackDelistingQuotaStore, ttl int, clockValue clock.Clock) FallbackDelistingQuotaStore {
	return &CachedFallbackDelistingQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackDelistingQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackDelistingQuotaQuery selects fallback delisting quotas. Empty fields match all.
type FallbackDelistingQuotaQuery struct {
	Name          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (f *FallbackDelistingQuotaQuery) Matches(item *FallbackDelistingQuota) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.MarginRate < f.MinMarginRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackDelistingQuotaQuery) Apply(items []*FallbackDelistingQuota) []*FallbackDelistingQuota {
	matched := collections.Filter(items, func(candidate *FallbackDelistingQuota) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackDelistingQuotas(store FallbackDelistingQuotaStore, query *FallbackDelistingQuotaQuery) []*FallbackDelistingQuota {
	return query.Apply(store.List())
}

// FallbackDelistingQuotaFactor is one step of the fallback delisting quota calculation.
type FallbackDelistingQuotaFactor interface {
	Describe() string
	Adjust(item *FallbackDelistingQuota, value float64) float64
}

type MinimumFallbackDelistingQuotaAdjuster struct {
	Minimum float64
}

var _ FallbackDelistingQuotaFactor = (*MinimumFallbackDelistingQuotaAdjuster)(nil)

func (m *MinimumFallbackDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackDelistingQuotaAdjuster) Adjust(item *FallbackDelistingQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFallbackDelistingQuotaAdjuster struct {
	Cap float64
}

var _ FallbackDelistingQuotaFactor = (*CapFallbackDelistingQuotaAdjuster)(nil)

func (c *CapFallbackDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackDelistingQuotaAdjuster) Adjust(item *FallbackDelistingQuota, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingFallbackDelistingQuotaAdjuster struct {
	Step float64
}

var _ FallbackDelistingQuotaFactor = (*RoundingFallbackDelistingQuotaAdjuster)(nil)

func (r *RoundingFallbackDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackDelistingQuotaAdjuster) Adjust(item *FallbackDelistingQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedFallbackDelistingQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackDelistingQuotaFactor = (*FlaggedFallbackDelistingQuotaAdjuster)(nil)

func (f *FlaggedFallbackDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackDelistingQuotaAdjuster) Adjust(item *FallbackDelistingQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentFallbackDelistingQuotaAdjuster struct {
	Percent float64
}

var _ FallbackDelistingQuotaFactor = (*PercentFallbackDelistingQuotaAdjuster)(nil)

func (p *PercentFallbackDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackDelistingQuotaAdjuster) Adjust(item *FallbackDelistingQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredFallbackDelistingQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackDelistingQuotaFactor = (*TieredFallbackDelistingQuotaAdjuster)(nil)

func (tfdqa *TieredFallbackDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfdqa.Bounds))
}

func (tfdqa *TieredFallbackDelistingQuotaAdjuster) Adjust(item *FallbackDelistingQuota, value float64) float64 {
	for index := range len(tfdqa.Bounds) {
		if value <= tfdqa.Bounds[index] && index < len(tfdqa.Rates) {
			return value * tfdqa.Rates[index]
		}
	}
	return value
}

// FallbackDelistingQuotaEngine runs the fallback delisting quota steps in order and keeps a trace of each.
type FallbackDelistingQuotaEngine struct {
	Steps   []FallbackDelistingQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackDelistingQuotaEngine) Price(item *FallbackDelistingQuota) float64 {
	current := item.NetValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackDelistingQuotaEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackDelistingQuotaEngine) EvaluateAll(items []*FallbackDelistingQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackDelistingQuotaEngine(flagsValue *flags.Registry) *FallbackDelistingQuotaEngine {
	return &FallbackDelistingQuotaEngine{
		Steps: []FallbackDelistingQuotaFactor{
			&MinimumFallbackDelistingQuotaAdjuster{Minimum: 27.3},
			&CapFallbackDelistingQuotaAdjuster{Cap: 39063.0},
			&RoundingFallbackDelistingQuotaAdjuster{Step: 1.0},
			&FlaggedFallbackDelistingQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-delisting-quota-adaptive",
				Percent: 1.7,
			},
			&PercentFallbackDelistingQuotaAdjuster{Percent: -11.8},
			&TieredFallbackDelistingQuotaAdjuster{
				Bounds: []float64{1150.0, 1710.0, 2718.0, 5051.0},
				Rates:  []float64{0.95, 0.82, 1.03, 0.93},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 85225.8,
	}
}

// FallbackDelistingQuotaCoordinator moves fallback delisting quotas through their life cycle and keeps a
// journal of what it did.
type FallbackDelistingQuotaCoordinator struct {
	Store     FallbackDelistingQuotaStore
	Validator *FallbackDelistingQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackDelistingQuotaEngine
}

func (f *FallbackDelistingQuotaCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackDelistingQuotaCoordinator) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback delisting quota %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackDelistingQuotaStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FallbackDelistingQuotaCoordinator) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback delisting quota %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackDelistingQuotaStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FallbackDelistingQuotaCoordinator) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback delisting quota %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackDelistingQuotaCoordinator) ReviewStale(cutoff int) int {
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

func NewFallbackDelistingQuotaCoordinator(store FallbackDelistingQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackDelistingQuotaCoordinator {
	return &FallbackDelistingQuotaCoordinator{
		Store:     store,
		Validator: DefaultFallbackDelistingQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackDelistingQuotaEngine(flagsValue),
	}
}

// ProbeFallbackDelistingQuota runs the default retry policy against a probe that succeeds late.
func ProbeFallbackDelistingQuota() int {
	policy := retry.DefaultPolicy("fallback-delisting-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeFallbackDelistingQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FallbackDelistingQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
