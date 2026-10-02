// Package budget holds the catalog feed budget records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package budget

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

// CatalogFeedBudgetStatus where a catalog feed budget is in its life cycle.
type CatalogFeedBudgetStatus string

const (
	CatalogFeedBudgetStatusCreated   CatalogFeedBudgetStatus = "created"
	CatalogFeedBudgetStatusValidated CatalogFeedBudgetStatus = "validated"
	CatalogFeedBudgetStatusPublished CatalogFeedBudgetStatus = "published"
	CatalogFeedBudgetStatusRetired   CatalogFeedBudgetStatus = "retired"
)

// CatalogFeedBudget is a catalog feed budget. Its code is unique within a tenant.
type CatalogFeedBudget struct {
	Code       string
	Label      string
	Ratio      float64
	SKU        string
	Discount   float64
	Segment    string
	Checksum   string
	Pinned     bool
	WindowDays int
	Status     CatalogFeedBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedBudget) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedBudgetStatusRetired:
		return true
	}
	return false
}

func (c *CatalogFeedBudget) CanMoveTo(next CatalogFeedBudgetStatus) bool {
	switch c.Status {
	case CatalogFeedBudgetStatusCreated:
		return next == CatalogFeedBudgetStatusValidated || next == CatalogFeedBudgetStatusRetired
	case CatalogFeedBudgetStatusValidated:
		switch next {
		case CatalogFeedBudgetStatusPublished, CatalogFeedBudgetStatusRetired:
			return true
		}
		return false
	case CatalogFeedBudgetStatusPublished:
		switch next {
		case CatalogFeedBudgetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedBudget) MoveTo(next CatalogFeedBudgetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed budget %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedBudget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "catalog feed budget", c.Code)
}

func (c *CatalogFeedBudget) EffectiveLoad() float64 {
	return math.Round(c.Discount*c.Ratio*100) / 100
}

func (c *CatalogFeedBudget) Copy() *CatalogFeedBudget {
	return &CatalogFeedBudget{
		Code:       c.Code,
		Label:      c.Label,
		Ratio:      c.Ratio,
		SKU:        c.SKU,
		Discount:   c.Discount,
		Segment:    c.Segment,
		Checksum:   c.Checksum,
		Pinned:     c.Pinned,
		WindowDays: c.WindowDays,
		Status:     c.Status,
	}
}

func (c *CatalogFeedBudget) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCatalogFeedBudget starts a catalog feed budget in status created.
func NewCatalogFeedBudget(code string, label string) *CatalogFeedBudget {
	return &CatalogFeedBudget{
		Code:       code,
		Label:      label,
		Ratio:      0.0,
		SKU:        "",
		Discount:   0.0,
		Segment:    "",
		Checksum:   "",
		Pinned:     false,
		WindowDays: 0,
		Status:     CatalogFeedBudgetStatusCreated,
	}
}

// CatalogFeedBudgetRule is a rule a catalog feed budget must pass. Check returns its problems, or none.
type CatalogFeedBudgetRule interface {
	Check(item *CatalogFeedBudget) []string
}

type CatalogFeedBudgetAllowedSegmentRule struct {
	Allowed []string
}

var _ CatalogFeedBudgetRule = (*CatalogFeedBudgetAllowedSegmentRule)(nil)

func (c *CatalogFeedBudgetAllowedSegmentRule) Check(item *CatalogFeedBudget) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is blocked", item.Segment)}
	}
	return []string{}
}

type CatalogFeedBudgetRequiredCodeRule struct {
	Message string
}

var _ CatalogFeedBudgetRule = (*CatalogFeedBudgetRequiredCodeRule)(nil)

func (c *CatalogFeedBudgetRequiredCodeRule) Check(item *CatalogFeedBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedBudgetSegmentLengthRule struct {
	MaxLength int
}

var _ CatalogFeedBudgetRule = (*CatalogFeedBudgetSegmentLengthRule)(nil)

func (c *CatalogFeedBudgetSegmentLengthRule) Check(item *CatalogFeedBudget) []string {
	size := len(item.Segment)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedBudgetValidator runs every rule of a catalog feed budget.
type CatalogFeedBudgetValidator struct {
	Rules []CatalogFeedBudgetRule
}

func (c *CatalogFeedBudgetValidator) Validate(item *CatalogFeedBudget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CatalogFeedBudgetValidator) RequireValid(item *CatalogFeedBudget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedBudgetValidator) ValidateAll(items []*CatalogFeedBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedBudgetValidator() *CatalogFeedBudgetValidator {
	return &CatalogFeedBudgetValidator{
		Rules: []CatalogFeedBudgetRule{
			&CatalogFeedBudgetAllowedSegmentRule{Allowed: []string{}},
			&CatalogFeedBudgetRequiredCodeRule{Message: "catalog feed budget needs an entry"},
			&CatalogFeedBudgetSegmentLengthRule{MaxLength: 64},
		},
	}
}

// CatalogFeedBudgetStore keeps catalog feed budgets by code.
type CatalogFeedBudgetStore interface {
	Find(code string) (*CatalogFeedBudget, bool)
	Save(item *CatalogFeedBudget)
	Remove(code string) bool
	List() []*CatalogFeedBudget
}

// MemoryCatalogFeedBudgetStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedBudgetStore struct {
	Items map[string]*CatalogFeedBudget
	Order []string
}

var _ CatalogFeedBudgetStore = (*MemoryCatalogFeedBudgetStore)(nil)

func (m *MemoryCatalogFeedBudgetStore) Find(code string) (*CatalogFeedBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedBudgetStore) Save(item *CatalogFeedBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedBudgetStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedBudgetStore) List() []*CatalogFeedBudget {
	out := []*CatalogFeedBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedBudgetStore() CatalogFeedBudgetStore {
	return &MemoryCatalogFeedBudgetStore{Items: map[string]*CatalogFeedBudget{}, Order: []string{}}
}

// CachedCatalogFeedBudgetStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedBudgetStore struct {
	Inner  CatalogFeedBudgetStore
	Cache  *cache.TTLCache[*CatalogFeedBudget]
	Hits   int
	Misses int
}

var _ CatalogFeedBudgetStore = (*CachedCatalogFeedBudgetStore)(nil)

func (c *CachedCatalogFeedBudgetStore) Find(code string) (*CatalogFeedBudget, bool) {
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

func (c *CachedCatalogFeedBudgetStore) Save(item *CatalogFeedBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedBudgetStore) List() []*CatalogFeedBudget {
	return c.Inner.List()
}

func NewCachedCatalogFeedBudgetStore(inner CatalogFeedBudgetStore, ttl int, clockValue clock.Clock) CatalogFeedBudgetStore {
	return &CachedCatalogFeedBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedBudgetQuery selects catalog feed budgets. Empty fields match all.
type CatalogFeedBudgetQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CatalogFeedBudgetQuery) Matches(item *CatalogFeedBudget) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedBudgetQuery) Apply(items []*CatalogFeedBudget) []*CatalogFeedBudget {
	matched := collections.Filter(items, func(candidate *CatalogFeedBudget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedBudgets(store CatalogFeedBudgetStore, query *CatalogFeedBudgetQuery) []*CatalogFeedBudget {
	return query.Apply(store.List())
}

// CatalogFeedBudgetFactor is one step of the catalog feed budget calculation.
type CatalogFeedBudgetFactor interface {
	Describe() string
	Adjust(item *CatalogFeedBudget, value float64) float64
}

type CapCatalogFeedBudgetAdjuster struct {
	Cap float64
}

var _ CatalogFeedBudgetFactor = (*CapCatalogFeedBudgetAdjuster)(nil)

func (c *CapCatalogFeedBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedBudgetAdjuster) Adjust(item *CatalogFeedBudget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCatalogFeedBudgetAdjuster struct {
	Percent float64
}

var _ CatalogFeedBudgetFactor = (*PercentCatalogFeedBudgetAdjuster)(nil)

func (p *PercentCatalogFeedBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedBudgetAdjuster) Adjust(item *CatalogFeedBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCatalogFeedBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedBudgetFactor = (*TieredCatalogFeedBudgetAdjuster)(nil)

func (tcfba *TieredCatalogFeedBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfba.Bounds))
}

func (tcfba *TieredCatalogFeedBudgetAdjuster) Adjust(item *CatalogFeedBudget, value float64) float64 {
	for index := range len(tcfba.Bounds) {
		if value <= tcfba.Bounds[index] && index < len(tcfba.Rates) {
			return value * tcfba.Rates[index]
		}
	}
	return value
}

type CatalogFeedBudgetWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedBudgetFactor = (*CatalogFeedBudgetWindowDaysOffsetAdjuster)(nil)

func (c *CatalogFeedBudgetWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", c.Weight)
}

func (c *CatalogFeedBudgetWindowDaysOffsetAdjuster) Adjust(item *CatalogFeedBudget, value float64) float64 {
	return value + float64(item.WindowDays)*c.Weight
}

type RoundingCatalogFeedBudgetAdjuster struct {
	Step float64
}

var _ CatalogFeedBudgetFactor = (*RoundingCatalogFeedBudgetAdjuster)(nil)

func (r *RoundingCatalogFeedBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedBudgetAdjuster) Adjust(item *CatalogFeedBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CatalogFeedBudgetEngine runs the catalog feed budget steps in order and keeps a trace of each.
type CatalogFeedBudgetEngine struct {
	Steps   []CatalogFeedBudgetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedBudgetEngine) Evaluate(item *CatalogFeedBudget) float64 {
	current := item.EffectiveLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedBudgetEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedBudgetEngine) EvaluateAll(items []*CatalogFeedBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCatalogFeedBudgetEngine() *CatalogFeedBudgetEngine {
	return &CatalogFeedBudgetEngine{
		Steps: []CatalogFeedBudgetFactor{
			&CapCatalogFeedBudgetAdjuster{Cap: 17048.0},
			&PercentCatalogFeedBudgetAdjuster{Percent: 22.1},
			&TieredCatalogFeedBudgetAdjuster{
				Bounds: []float64{4842.0, 4976.0, 8313.0},
				Rates:  []float64{0.95, 1.14, 0.9},
			},
			&CatalogFeedBudgetWindowDaysOffsetAdjuster{Weight: 0.06},
			&RoundingCatalogFeedBudgetAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 91215.6,
	}
}

// CatalogFeedBudgetService moves catalog feed budgets through their life cycle and keeps a journal of what it
// did.
type CatalogFeedBudgetService struct {
	Store     CatalogFeedBudgetStore
	Validator *CatalogFeedBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedBudgetEngine
}

func (c *CatalogFeedBudgetService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedBudgetService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed budget %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedBudgetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CatalogFeedBudgetService) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed budget %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedBudgetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CatalogFeedBudgetService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed budget %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedBudgetService) Sweep(cutoff int) int {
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

func NewCatalogFeedBudgetService(store CatalogFeedBudgetStore, clockValue clock.Clock) *CatalogFeedBudgetService {
	return &CatalogFeedBudgetService{
		Store:     store,
		Validator: DefaultCatalogFeedBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedBudgetEngine(),
	}
}

// ClassifyCatalogFeedBudget names the band a catalog feed budget score falls in.
func ClassifyCatalogFeedBudget(score float64) string {
	if score < 8.6 {
		return "low"
	}
	if score < 56.7 {
		return "medium"
	}
	if score < 96.5 {
		return "ok"
	}
	return "critical"
}

func MergeCatalogFeedBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CatalogFeedBudgetBudgetFit counts how many amounts fit in a budget of 15938.0, in order.
func CatalogFeedBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15938.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
