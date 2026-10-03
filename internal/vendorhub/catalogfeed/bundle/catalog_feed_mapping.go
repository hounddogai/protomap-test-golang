package bundle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedMappingStatus where a catalog feed mapping is in its life cycle.
type CatalogFeedMappingStatus string

const (
	CatalogFeedMappingStatusProposed  CatalogFeedMappingStatus = "proposed"
	CatalogFeedMappingStatusApproved  CatalogFeedMappingStatus = "approved"
	CatalogFeedMappingStatusRejected  CatalogFeedMappingStatus = "rejected"
	CatalogFeedMappingStatusWithdrawn CatalogFeedMappingStatus = "withdrawn"
)

// CatalogFeedMapping is a catalog feed mapping as the catalog feed team keeps it.
type CatalogFeedMapping struct {
	Code         string
	Label        string
	DiscountRate float64
	Segment      string
	Timezone     string
	UpdatedAt    int
	ExternalRef  string
	Country      string
	Phone        string
	Sequence     int
	Status       CatalogFeedMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedMapping) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedMappingStatusWithdrawn:
		return true
	}
	return false
}

func (c *CatalogFeedMapping) CanMoveTo(next CatalogFeedMappingStatus) bool {
	switch c.Status {
	case CatalogFeedMappingStatusProposed:
		return next == CatalogFeedMappingStatusApproved || next == CatalogFeedMappingStatusWithdrawn
	case CatalogFeedMappingStatusApproved:
		return next == CatalogFeedMappingStatusWithdrawn
	case CatalogFeedMappingStatusRejected:
		switch next {
		case CatalogFeedMappingStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedMapping) MoveTo(next CatalogFeedMappingStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed mapping %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedMapping) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CatalogFeedMapping) EffectiveLoad() float64 {
	return math.Round((float64(c.UpdatedAt)-float64(c.Sequence))*100) / 100
}

func (c *CatalogFeedMapping) Copy() *CatalogFeedMapping {
	return &CatalogFeedMapping{
		Code:         c.Code,
		Label:        c.Label,
		DiscountRate: c.DiscountRate,
		Segment:      c.Segment,
		Timezone:     c.Timezone,
		UpdatedAt:    c.UpdatedAt,
		ExternalRef:  c.ExternalRef,
		Country:      c.Country,
		Phone:        c.Phone,
		Sequence:     c.Sequence,
		Status:       c.Status,
	}
}

func (c *CatalogFeedMapping) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCatalogFeedMapping starts a catalog feed mapping in status proposed.
func NewCatalogFeedMapping(code string, label string) *CatalogFeedMapping {
	return &CatalogFeedMapping{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Segment:      "",
		Timezone:     "",
		UpdatedAt:    0,
		ExternalRef:  "",
		Country:      "",
		Phone:        "",
		Sequence:     0,
		Status:       CatalogFeedMappingStatusProposed,
	}
}

// CatalogFeedMappingRule is a rule a catalog feed mapping must pass. Check returns its problems, or none.
type CatalogFeedMappingRule interface {
	Check(item *CatalogFeedMapping) []string
}

type CatalogFeedMappingRequiredCodeRule struct {
	Message string
}

var _ CatalogFeedMappingRule = (*CatalogFeedMappingRequiredCodeRule)(nil)

func (c *CatalogFeedMappingRequiredCodeRule) Check(item *CatalogFeedMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedMappingSegmentLengthRule struct {
	MaxLength int
}

var _ CatalogFeedMappingRule = (*CatalogFeedMappingSegmentLengthRule)(nil)

func (c *CatalogFeedMappingSegmentLengthRule) Check(item *CatalogFeedMapping) []string {
	size := len(item.Segment)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedMappingUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedMappingRule = (*CatalogFeedMappingUpdatedAtRangeRule)(nil)

func (c *CatalogFeedMappingUpdatedAtRangeRule) Check(item *CatalogFeedMapping) []string {
	value := item.UpdatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CatalogFeedMappingValidator runs every rule of a catalog feed mapping.
type CatalogFeedMappingValidator struct {
	Rules []CatalogFeedMappingRule
}

func (c *CatalogFeedMappingValidator) Validate(item *CatalogFeedMapping) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedMappingValidator) RequireValid(item *CatalogFeedMapping) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedMappingValidator) ValidateAll(items []*CatalogFeedMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedMappingValidator() *CatalogFeedMappingValidator {
	return &CatalogFeedMappingValidator{
		Rules: []CatalogFeedMappingRule{
			&CatalogFeedMappingRequiredCodeRule{Message: "catalog feed mapping needs this field"},
			&CatalogFeedMappingSegmentLengthRule{MaxLength: 255},
			&CatalogFeedMappingUpdatedAtRangeRule{Min: 64, Max: 3600},
		},
	}
}

// CatalogFeedMappingStore keeps catalog feed mappings by code.
type CatalogFeedMappingStore interface {
	Find(code string) (*CatalogFeedMapping, bool)
	Save(item *CatalogFeedMapping)
	Remove(code string) bool
	List() []*CatalogFeedMapping
}

// MemoryCatalogFeedMappingStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedMappingStore struct {
	Items map[string]*CatalogFeedMapping
	Order []string
}

var _ CatalogFeedMappingStore = (*MemoryCatalogFeedMappingStore)(nil)

func (m *MemoryCatalogFeedMappingStore) Find(code string) (*CatalogFeedMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedMappingStore) Save(item *CatalogFeedMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedMappingStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedMappingStore) List() []*CatalogFeedMapping {
	out := []*CatalogFeedMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedMappingStore() CatalogFeedMappingStore {
	return &MemoryCatalogFeedMappingStore{Items: map[string]*CatalogFeedMapping{}, Order: []string{}}
}

// CachedCatalogFeedMappingStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedMappingStore struct {
	Inner  CatalogFeedMappingStore
	Cache  *cache.TTLCache[*CatalogFeedMapping]
	Hits   int
	Misses int
}

var _ CatalogFeedMappingStore = (*CachedCatalogFeedMappingStore)(nil)

func (c *CachedCatalogFeedMappingStore) Find(code string) (*CatalogFeedMapping, bool) {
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

func (c *CachedCatalogFeedMappingStore) Save(item *CatalogFeedMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedMappingStore) List() []*CatalogFeedMapping {
	return c.Inner.List()
}

func NewCachedCatalogFeedMappingStore(inner CatalogFeedMappingStore, ttl int, clockValue clock.Clock) CatalogFeedMappingStore {
	return &CachedCatalogFeedMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedMappingQuery selects catalog feed mappings. Empty fields match all.
type CatalogFeedMappingQuery struct {
	Segment         string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (c *CatalogFeedMappingQuery) Matches(item *CatalogFeedMapping) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.DiscountRate < c.MinDiscountRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedMappingQuery) Apply(items []*CatalogFeedMapping) []*CatalogFeedMapping {
	matched := collections.Filter(items, func(candidate *CatalogFeedMapping) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedMappings(store CatalogFeedMappingStore, query *CatalogFeedMappingQuery) []*CatalogFeedMapping {
	return query.Apply(store.List())
}

// CatalogFeedMappingAdjuster is one step of the catalog feed mapping calculation.
type CatalogFeedMappingAdjuster interface {
	Describe() string
	Adjust(item *CatalogFeedMapping, value float64) float64
}

type MinimumCatalogFeedMappingAdjuster struct {
	Minimum float64
}

var _ CatalogFeedMappingAdjuster = (*MinimumCatalogFeedMappingAdjuster)(nil)

func (m *MinimumCatalogFeedMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedMappingAdjuster) Adjust(item *CatalogFeedMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredCatalogFeedMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedMappingAdjuster = (*TieredCatalogFeedMappingAdjuster)(nil)

func (tcfma *TieredCatalogFeedMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfma.Bounds))
}

func (tcfma *TieredCatalogFeedMappingAdjuster) Adjust(item *CatalogFeedMapping, value float64) float64 {
	for index := range len(tcfma.Bounds) {
		if value <= tcfma.Bounds[index] && index < len(tcfma.Rates) {
			return value * tcfma.Rates[index]
		}
	}
	return value
}

type FlaggedCatalogFeedMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedMappingAdjuster = (*FlaggedCatalogFeedMappingAdjuster)(nil)

func (f *FlaggedCatalogFeedMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedMappingAdjuster) Adjust(item *CatalogFeedMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentCatalogFeedMappingAdjuster struct {
	Percent float64
}

var _ CatalogFeedMappingAdjuster = (*PercentCatalogFeedMappingAdjuster)(nil)

func (p *PercentCatalogFeedMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedMappingAdjuster) Adjust(item *CatalogFeedMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CatalogFeedMappingEngine runs the catalog feed mapping steps in order and keeps a trace of each.
type CatalogFeedMappingEngine struct {
	Steps   []CatalogFeedMappingAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedMappingEngine) Price(item *CatalogFeedMapping) float64 {
	current := item.EffectiveLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedMappingEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedMappingEngine) EvaluateAll(items []*CatalogFeedMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCatalogFeedMappingEngine(flagsValue *flags.Registry) *CatalogFeedMappingEngine {
	return &CatalogFeedMappingEngine{
		Steps: []CatalogFeedMappingAdjuster{
			&MinimumCatalogFeedMappingAdjuster{Minimum: 12.8},
			&TieredCatalogFeedMappingAdjuster{
				Bounds: []float64{5941.0, 8881.0, 9333.0},
				Rates:  []float64{0.83, 1.01, 0.8},
			},
			&FlaggedCatalogFeedMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-mapping-global",
				Percent: 7.4,
			},
			&PercentCatalogFeedMappingAdjuster{Percent: -22.9},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 87365.0,
	}
}

// CatalogFeedMappingManager moves catalog feed mappings through their life cycle and keeps a journal of what
// it did.
type CatalogFeedMappingManager struct {
	Store     CatalogFeedMappingStore
	Validator *CatalogFeedMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedMappingEngine
}

func (c *CatalogFeedMappingManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedMappingManager) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed mapping %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedMappingStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CatalogFeedMappingManager) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed mapping %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedMappingStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CatalogFeedMappingManager) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed mapping %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedMappingManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCatalogFeedMappingManager(store CatalogFeedMappingStore, clockValue clock.Clock, flagsValue *flags.Registry) *CatalogFeedMappingManager {
	return &CatalogFeedMappingManager{
		Store:     store,
		Validator: DefaultCatalogFeedMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedMappingEngine(flagsValue),
	}
}

func CatalogFeedMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeCatalogFeedMapping runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedMapping() int {
	policy := retry.DefaultPolicy("catalog-feed-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
