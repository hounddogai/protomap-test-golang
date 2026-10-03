// Package variance holds the catalog feed variance records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package variance

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedVarianceStatus where a catalog feed variance is in its life cycle.
type CatalogFeedVarianceStatus string

const (
	CatalogFeedVarianceStatusOpen     CatalogFeedVarianceStatus = "open"
	CatalogFeedVarianceStatusInReview CatalogFeedVarianceStatus = "in_review"
	CatalogFeedVarianceStatusResolved CatalogFeedVarianceStatus = "resolved"
	CatalogFeedVarianceStatusReopened CatalogFeedVarianceStatus = "reopened"
	CatalogFeedVarianceStatusArchived CatalogFeedVarianceStatus = "archived"
)

// CatalogFeedVariance is a catalog feed variance. Its code is unique within a tenant.
type CatalogFeedVariance struct {
	Code         string
	Title        string
	LeadTimeDays int
	MarginRate   float64
	Currency     string
	SKU          string
	PackSize     int
	Threshold    float64
	Source       string
	Retries      int
	ShelfCode    string
	Status       CatalogFeedVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedVariance) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedVarianceStatusArchived:
		return true
	}
	return false
}

func (c *CatalogFeedVariance) CanMoveTo(next CatalogFeedVarianceStatus) bool {
	switch c.Status {
	case CatalogFeedVarianceStatusOpen:
		return next == CatalogFeedVarianceStatusReopened || next == CatalogFeedVarianceStatusArchived
	case CatalogFeedVarianceStatusInReview:
		switch next {
		case CatalogFeedVarianceStatusResolved, CatalogFeedVarianceStatusReopened:
			return true
		}
		return false
	case CatalogFeedVarianceStatusResolved:
		switch next {
		case CatalogFeedVarianceStatusArchived:
			return true
		}
		return false
	case CatalogFeedVarianceStatusReopened:
		return next == CatalogFeedVarianceStatusArchived
	}
	return false
}

func (c *CatalogFeedVariance) MoveTo(next CatalogFeedVarianceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed variance %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedVariance) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CatalogFeedVariance) EffectiveExposure() float64 {
	return math.Round((float64(c.PackSize)+c.MarginRate)*100) / 100
}

func (c *CatalogFeedVariance) Copy() *CatalogFeedVariance {
	return &CatalogFeedVariance{
		Code:         c.Code,
		Title:        c.Title,
		LeadTimeDays: c.LeadTimeDays,
		MarginRate:   c.MarginRate,
		Currency:     c.Currency,
		SKU:          c.SKU,
		PackSize:     c.PackSize,
		Threshold:    c.Threshold,
		Source:       c.Source,
		Retries:      c.Retries,
		ShelfCode:    c.ShelfCode,
		Status:       c.Status,
	}
}

func (c *CatalogFeedVariance) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCatalogFeedVariance starts a catalog feed variance in status open.
func NewCatalogFeedVariance(code string, title string) *CatalogFeedVariance {
	return &CatalogFeedVariance{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		MarginRate:   0.0,
		Currency:     "",
		SKU:          "",
		PackSize:     0,
		Threshold:    0.0,
		Source:       "",
		Retries:      0,
		ShelfCode:    "",
		Status:       CatalogFeedVarianceStatusOpen,
	}
}

// CatalogFeedVarianceRule is a rule a catalog feed variance must pass. Check returns its problems, or none.
type CatalogFeedVarianceRule interface {
	Check(item *CatalogFeedVariance) []string
}

type CatalogFeedVarianceRequiredSKURule struct {
	Message string
}

var _ CatalogFeedVarianceRule = (*CatalogFeedVarianceRequiredSKURule)(nil)

func (c *CatalogFeedVarianceRequiredSKURule) Check(item *CatalogFeedVariance) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedVarianceTitleLengthRule struct {
	MaxLength int
}

var _ CatalogFeedVarianceRule = (*CatalogFeedVarianceTitleLengthRule)(nil)

func (c *CatalogFeedVarianceTitleLengthRule) Check(item *CatalogFeedVariance) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedVarianceSKULengthRule struct {
	MaxLength int
}

var _ CatalogFeedVarianceRule = (*CatalogFeedVarianceSKULengthRule)(nil)

func (c *CatalogFeedVarianceSKULengthRule) Check(item *CatalogFeedVariance) []string {
	size := len(item.SKU)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedVarianceRequiredTitleRule struct {
	Message string
}

var _ CatalogFeedVarianceRule = (*CatalogFeedVarianceRequiredTitleRule)(nil)

func (c *CatalogFeedVarianceRequiredTitleRule) Check(item *CatalogFeedVariance) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CatalogFeedVarianceValidator runs every rule of a catalog feed variance.
type CatalogFeedVarianceValidator struct {
	Rules []CatalogFeedVarianceRule
}

func (c *CatalogFeedVarianceValidator) Validate(item *CatalogFeedVariance) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedVarianceValidator) RequireValid(item *CatalogFeedVariance) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedVarianceValidator) ValidateAll(items []*CatalogFeedVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedVarianceValidator() *CatalogFeedVarianceValidator {
	return &CatalogFeedVarianceValidator{
		Rules: []CatalogFeedVarianceRule{
			&CatalogFeedVarianceRequiredSKURule{Message: "catalog feed variance needs an entry"},
			&CatalogFeedVarianceTitleLengthRule{MaxLength: 86400},
			&CatalogFeedVarianceSKULengthRule{MaxLength: 255},
			&CatalogFeedVarianceRequiredTitleRule{Message: "catalog feed variance needs this field"},
		},
	}
}

// CatalogFeedVarianceStore keeps catalog feed variances by code.
type CatalogFeedVarianceStore interface {
	Find(code string) (*CatalogFeedVariance, bool)
	Save(item *CatalogFeedVariance)
	Remove(code string) bool
	List() []*CatalogFeedVariance
}

// MemoryCatalogFeedVarianceStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedVarianceStore struct {
	Items map[string]*CatalogFeedVariance
	Order []string
}

var _ CatalogFeedVarianceStore = (*MemoryCatalogFeedVarianceStore)(nil)

func (m *MemoryCatalogFeedVarianceStore) Find(code string) (*CatalogFeedVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedVarianceStore) Save(item *CatalogFeedVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedVarianceStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedVarianceStore) List() []*CatalogFeedVariance {
	out := []*CatalogFeedVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedVarianceStore() CatalogFeedVarianceStore {
	return &MemoryCatalogFeedVarianceStore{Items: map[string]*CatalogFeedVariance{}, Order: []string{}}
}

// CachedCatalogFeedVarianceStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedVarianceStore struct {
	Inner  CatalogFeedVarianceStore
	Cache  *cache.TTLCache[*CatalogFeedVariance]
	Hits   int
	Misses int
}

var _ CatalogFeedVarianceStore = (*CachedCatalogFeedVarianceStore)(nil)

func (c *CachedCatalogFeedVarianceStore) Find(code string) (*CatalogFeedVariance, bool) {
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

func (c *CachedCatalogFeedVarianceStore) Save(item *CatalogFeedVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedVarianceStore) List() []*CatalogFeedVariance {
	return c.Inner.List()
}

func NewCachedCatalogFeedVarianceStore(inner CatalogFeedVarianceStore, ttl int, clockValue clock.Clock) CatalogFeedVarianceStore {
	return &CachedCatalogFeedVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedVarianceQuery selects catalog feed variances. Empty fields match all.
type CatalogFeedVarianceQuery struct {
	Source          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *CatalogFeedVarianceQuery) Matches(item *CatalogFeedVariance) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedVarianceQuery) Apply(items []*CatalogFeedVariance) []*CatalogFeedVariance {
	matched := collections.Filter(items, func(candidate *CatalogFeedVariance) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedVariances(store CatalogFeedVarianceStore, query *CatalogFeedVarianceQuery) []*CatalogFeedVariance {
	return query.Apply(store.List())
}

// CatalogFeedVarianceAdjuster is one step of the catalog feed variance calculation.
type CatalogFeedVarianceAdjuster interface {
	Describe() string
	Adjust(item *CatalogFeedVariance, value float64) float64
}

type CapCatalogFeedVarianceAdjuster struct {
	Cap float64
}

var _ CatalogFeedVarianceAdjuster = (*CapCatalogFeedVarianceAdjuster)(nil)

func (c *CapCatalogFeedVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedVarianceAdjuster) Adjust(item *CatalogFeedVariance, value float64) float64 {
	return min(value, c.Cap)
}

type CatalogFeedVariancePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedVarianceAdjuster = (*CatalogFeedVariancePackSizeOffsetAdjuster)(nil)

func (c *CatalogFeedVariancePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", c.Weight)
}

func (c *CatalogFeedVariancePackSizeOffsetAdjuster) Adjust(item *CatalogFeedVariance, value float64) float64 {
	return value + float64(item.PackSize)*c.Weight
}

type TieredCatalogFeedVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedVarianceAdjuster = (*TieredCatalogFeedVarianceAdjuster)(nil)

func (tcfva *TieredCatalogFeedVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfva.Bounds))
}

func (tcfva *TieredCatalogFeedVarianceAdjuster) Adjust(item *CatalogFeedVariance, value float64) float64 {
	for index := range len(tcfva.Bounds) {
		if value <= tcfva.Bounds[index] && index < len(tcfva.Rates) {
			return value * tcfva.Rates[index]
		}
	}
	return value
}

type SourceCatalogFeedVarianceAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedVarianceAdjuster = (*SourceCatalogFeedVarianceAdjuster)(nil)

func (s *SourceCatalogFeedVarianceAdjuster) Describe() string {
	return "by source"
}

func (s *SourceCatalogFeedVarianceAdjuster) Adjust(item *CatalogFeedVariance, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CatalogFeedVarianceEngine runs the catalog feed variance steps in order and keeps a trace of each.
type CatalogFeedVarianceEngine struct {
	Steps   []CatalogFeedVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedVarianceEngine) Price(item *CatalogFeedVariance) float64 {
	current := item.EffectiveExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedVarianceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedVarianceEngine) EvaluateAll(items []*CatalogFeedVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCatalogFeedVarianceEngine() *CatalogFeedVarianceEngine {
	return &CatalogFeedVarianceEngine{
		Steps: []CatalogFeedVarianceAdjuster{
			&CapCatalogFeedVarianceAdjuster{Cap: 10225.0},
			&CatalogFeedVariancePackSizeOffsetAdjuster{Weight: 1.05},
			&TieredCatalogFeedVarianceAdjuster{
				Bounds: []float64{130.0, 2382.0, 4503.0, 9904.0},
				Rates:  []float64{0.83, 1.04, 0.99, 1.02},
			},
			&SourceCatalogFeedVarianceAdjuster{Factors: map[string]float64{"retail": 1.32}},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 87076.0,
	}
}

// CatalogFeedVarianceDesk moves catalog feed variances through their life cycle and keeps a journal of what
// it did.
type CatalogFeedVarianceDesk struct {
	Store     CatalogFeedVarianceStore
	Validator *CatalogFeedVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedVarianceEngine
}

func (c *CatalogFeedVarianceDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedVarianceDesk) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed variance %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedVarianceStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CatalogFeedVarianceDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed variance %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedVarianceStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CatalogFeedVarianceDesk) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed variance %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedVarianceDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCatalogFeedVarianceDesk(store CatalogFeedVarianceStore, clockValue clock.Clock) *CatalogFeedVarianceDesk {
	return &CatalogFeedVarianceDesk{
		Store:     store,
		Validator: DefaultCatalogFeedVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedVarianceEngine(),
	}
}

func CatalogFeedVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CatalogFeedVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeCatalogFeedVariance runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedVariance() int {
	policy := retry.DefaultPolicy("catalog-feed-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
