package plan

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

// ShipFromStoreTemplateStatus where a ship from store template is in its life cycle.
type ShipFromStoreTemplateStatus string

const (
	ShipFromStoreTemplateStatusOpen     ShipFromStoreTemplateStatus = "open"
	ShipFromStoreTemplateStatusInReview ShipFromStoreTemplateStatus = "in_review"
	ShipFromStoreTemplateStatusResolved ShipFromStoreTemplateStatus = "resolved"
	ShipFromStoreTemplateStatusReopened ShipFromStoreTemplateStatus = "reopened"
	ShipFromStoreTemplateStatusArchived ShipFromStoreTemplateStatus = "archived"
)

// ShipFromStoreTemplate is one ship from store template, with what the planners need to act on it.
type ShipFromStoreTemplate struct {
	Code         string
	Name         string
	Pinned       bool
	UnitPrice    float64
	Score        float64
	DiscountRate float64
	Status       ShipFromStoreTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreTemplate) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreTemplateStatusArchived:
		return true
	}
	return false
}

func (s *ShipFromStoreTemplate) CanMoveTo(next ShipFromStoreTemplateStatus) bool {
	switch s.Status {
	case ShipFromStoreTemplateStatusOpen:
		switch next {
		case ShipFromStoreTemplateStatusInReview, ShipFromStoreTemplateStatusResolved:
			return true
		}
		return false
	case ShipFromStoreTemplateStatusInReview:
		return next == ShipFromStoreTemplateStatusResolved || next == ShipFromStoreTemplateStatusArchived
	case ShipFromStoreTemplateStatusResolved:
		switch next {
		case ShipFromStoreTemplateStatusReopened, ShipFromStoreTemplateStatusArchived:
			return true
		}
		return false
	case ShipFromStoreTemplateStatusReopened:
		return next == ShipFromStoreTemplateStatusArchived
	}
	return false
}

func (s *ShipFromStoreTemplate) MoveTo(next ShipFromStoreTemplateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store template %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreTemplate) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ShipFromStoreTemplate) EffectiveTotal() float64 {
	return math.Round((s.DiscountRate-s.Score)*100) / 100
}

func (s *ShipFromStoreTemplate) Copy() *ShipFromStoreTemplate {
	return &ShipFromStoreTemplate{
		Code:         s.Code,
		Name:         s.Name,
		Pinned:       s.Pinned,
		UnitPrice:    s.UnitPrice,
		Score:        s.Score,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreTemplate) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShipFromStoreTemplate starts a ship from store template in status open.
func NewShipFromStoreTemplate(code string, name string) *ShipFromStoreTemplate {
	return &ShipFromStoreTemplate{
		Code:         code,
		Name:         name,
		Pinned:       false,
		UnitPrice:    0.0,
		Score:        0.0,
		DiscountRate: 0.0,
		Status:       ShipFromStoreTemplateStatusOpen,
	}
}

// ShipFromStoreTemplateRule is a rule a ship from store template must pass. Check returns its problems, or
// none.
type ShipFromStoreTemplateRule interface {
	Check(item *ShipFromStoreTemplate) []string
}

type ShipFromStoreTemplatePinnedGuardRule struct {
	Limit float64
}

var _ ShipFromStoreTemplateRule = (*ShipFromStoreTemplatePinnedGuardRule)(nil)

func (s *ShipFromStoreTemplatePinnedGuardRule) Check(item *ShipFromStoreTemplate) []string {
	if item.Pinned && item.UnitPrice > s.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while pinned", item.UnitPrice, s.Limit)}
	}
	return []string{}
}

type ShipFromStoreTemplateRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreTemplateRule = (*ShipFromStoreTemplateRequiredCodeRule)(nil)

func (s *ShipFromStoreTemplateRequiredCodeRule) Check(item *ShipFromStoreTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreTemplateDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreTemplateRule = (*ShipFromStoreTemplateDiscountRateRangeRule)(nil)

func (s *ShipFromStoreTemplateDiscountRateRangeRule) Check(item *ShipFromStoreTemplate) []string {
	value := item.DiscountRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShipFromStoreTemplateAllowedNameRule struct {
	Allowed []string
}

var _ ShipFromStoreTemplateRule = (*ShipFromStoreTemplateAllowedNameRule)(nil)

func (s *ShipFromStoreTemplateAllowedNameRule) Check(item *ShipFromStoreTemplate) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is above maximum", item.Name)}
	}
	return []string{}
}

type ShipFromStoreTemplateScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreTemplateRule = (*ShipFromStoreTemplateScoreRangeRule)(nil)

func (s *ShipFromStoreTemplateScoreRangeRule) Check(item *ShipFromStoreTemplate) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShipFromStoreTemplateRequiredNameRule struct {
	Message string
}

var _ ShipFromStoreTemplateRule = (*ShipFromStoreTemplateRequiredNameRule)(nil)

func (s *ShipFromStoreTemplateRequiredNameRule) Check(item *ShipFromStoreTemplate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShipFromStoreTemplateValidator runs every rule of a ship from store template.
type ShipFromStoreTemplateValidator struct {
	Rules []ShipFromStoreTemplateRule
}

func (s *ShipFromStoreTemplateValidator) Validate(item *ShipFromStoreTemplate) []string {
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

func (s *ShipFromStoreTemplateValidator) RequireValid(item *ShipFromStoreTemplate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreTemplateValidator) ValidateAll(items []*ShipFromStoreTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreTemplateValidator() *ShipFromStoreTemplateValidator {
	return &ShipFromStoreTemplateValidator{
		Rules: []ShipFromStoreTemplateRule{
			&ShipFromStoreTemplatePinnedGuardRule{Limit: 7.9},
			&ShipFromStoreTemplateRequiredCodeRule{Message: "ship from store template needs this field"},
			&ShipFromStoreTemplateDiscountRateRangeRule{Min: 8.9, Max: 1075.1},
			&ShipFromStoreTemplateAllowedNameRule{Allowed: []string{"rolling", "batched"}},
			&ShipFromStoreTemplateScoreRangeRule{Min: 7.7, Max: 4480.6},
			&ShipFromStoreTemplateRequiredNameRule{Message: "ship from store template needs this field"},
		},
	}
}

// ShipFromStoreTemplateStore keeps ship from store templates by code.
type ShipFromStoreTemplateStore interface {
	Find(code string) (*ShipFromStoreTemplate, bool)
	Save(item *ShipFromStoreTemplate)
	Remove(code string) bool
	List() []*ShipFromStoreTemplate
}

// MemoryShipFromStoreTemplateStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreTemplateStore struct {
	Items map[string]*ShipFromStoreTemplate
	Order []string
}

var _ ShipFromStoreTemplateStore = (*MemoryShipFromStoreTemplateStore)(nil)

func (m *MemoryShipFromStoreTemplateStore) Find(code string) (*ShipFromStoreTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreTemplateStore) Save(item *ShipFromStoreTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreTemplateStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreTemplateStore) List() []*ShipFromStoreTemplate {
	out := []*ShipFromStoreTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreTemplateStore() ShipFromStoreTemplateStore {
	return &MemoryShipFromStoreTemplateStore{Items: map[string]*ShipFromStoreTemplate{}, Order: []string{}}
}

// CachedShipFromStoreTemplateStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreTemplateStore struct {
	Inner  ShipFromStoreTemplateStore
	Cache  *cache.TTLCache[*ShipFromStoreTemplate]
	Hits   int
	Misses int
}

var _ ShipFromStoreTemplateStore = (*CachedShipFromStoreTemplateStore)(nil)

func (c *CachedShipFromStoreTemplateStore) Find(code string) (*ShipFromStoreTemplate, bool) {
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

func (c *CachedShipFromStoreTemplateStore) Save(item *ShipFromStoreTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreTemplateStore) List() []*ShipFromStoreTemplate {
	return c.Inner.List()
}

func NewCachedShipFromStoreTemplateStore(inner ShipFromStoreTemplateStore, ttl int, clockValue clock.Clock) ShipFromStoreTemplateStore {
	return &CachedShipFromStoreTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreTemplate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreTemplateQuery selects ship from store templates. Empty fields match all.
type ShipFromStoreTemplateQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (s *ShipFromStoreTemplateQuery) Matches(item *ShipFromStoreTemplate) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.UnitPrice < s.MinUnitPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreTemplateQuery) Apply(items []*ShipFromStoreTemplate) []*ShipFromStoreTemplate {
	matched := collections.Filter(items, func(candidate *ShipFromStoreTemplate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreTemplates(store ShipFromStoreTemplateStore, query *ShipFromStoreTemplateQuery) []*ShipFromStoreTemplate {
	return query.Apply(store.List())
}

// ShipFromStoreTemplateModifier is one step of the ship from store template calculation.
type ShipFromStoreTemplateModifier interface {
	Describe() string
	Adjust(item *ShipFromStoreTemplate, value float64) float64
}

type MinimumShipFromStoreTemplateAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreTemplateModifier = (*MinimumShipFromStoreTemplateAdjuster)(nil)

func (m *MinimumShipFromStoreTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreTemplateAdjuster) Adjust(item *ShipFromStoreTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingShipFromStoreTemplateAdjuster struct {
	Step float64
}

var _ ShipFromStoreTemplateModifier = (*RoundingShipFromStoreTemplateAdjuster)(nil)

func (r *RoundingShipFromStoreTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreTemplateAdjuster) Adjust(item *ShipFromStoreTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredShipFromStoreTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShipFromStoreTemplateModifier = (*TieredShipFromStoreTemplateAdjuster)(nil)

func (tsfsta *TieredShipFromStoreTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfsta.Bounds))
}

func (tsfsta *TieredShipFromStoreTemplateAdjuster) Adjust(item *ShipFromStoreTemplate, value float64) float64 {
	for index := range len(tsfsta.Bounds) {
		if value <= tsfsta.Bounds[index] && index < len(tsfsta.Rates) {
			return value * tsfsta.Rates[index]
		}
	}
	return value
}

type NameShipFromStoreTemplateAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreTemplateModifier = (*NameShipFromStoreTemplateAdjuster)(nil)

func (n *NameShipFromStoreTemplateAdjuster) Describe() string {
	return "by name"
}

func (n *NameShipFromStoreTemplateAdjuster) Adjust(item *ShipFromStoreTemplate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ShipFromStoreTemplateScoreOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreTemplateModifier = (*ShipFromStoreTemplateScoreOffsetAdjuster)(nil)

func (s *ShipFromStoreTemplateScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *ShipFromStoreTemplateScoreOffsetAdjuster) Adjust(item *ShipFromStoreTemplate, value float64) float64 {
	return value + item.Score*s.Weight
}

// ShipFromStoreTemplateEngine runs the ship from store template steps in order and keeps a trace of each.
type ShipFromStoreTemplateEngine struct {
	Steps   []ShipFromStoreTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreTemplateEngine) Run(item *ShipFromStoreTemplate) float64 {
	current := item.EffectiveTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShipFromStoreTemplateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreTemplateEngine) EvaluateAll(items []*ShipFromStoreTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShipFromStoreTemplateEngine() *ShipFromStoreTemplateEngine {
	return &ShipFromStoreTemplateEngine{
		Steps: []ShipFromStoreTemplateModifier{
			&MinimumShipFromStoreTemplateAdjuster{Minimum: 20.0},
			&RoundingShipFromStoreTemplateAdjuster{Step: 0.25},
			&TieredShipFromStoreTemplateAdjuster{
				Bounds: []float64{713.0, 4005.0, 6211.0, 7661.0},
				Rates:  []float64{0.95, 1.17, 1.16, 0.88},
			},
			&NameShipFromStoreTemplateAdjuster{Factors: map[string]float64{"south": 1.39}},
			&ShipFromStoreTemplateScoreOffsetAdjuster{Weight: 0.55},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 85084.3,
	}
}

// ShipFromStoreTemplateService moves ship from store templates through their life cycle and keeps a journal
// of what it did.
type ShipFromStoreTemplateService struct {
	Store     ShipFromStoreTemplateStore
	Validator *ShipFromStoreTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStoreTemplateEngine
}

func (s *ShipFromStoreTemplateService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreTemplateService) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store template %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreTemplateStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *ShipFromStoreTemplateService) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store template %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreTemplateStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *ShipFromStoreTemplateService) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store template %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStoreTemplateService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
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

func NewShipFromStoreTemplateService(store ShipFromStoreTemplateStore, clockValue clock.Clock) *ShipFromStoreTemplateService {
	return &ShipFromStoreTemplateService{
		Store:     store,
		Validator: DefaultShipFromStoreTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStoreTemplateEngine(),
	}
}

// ClassifyShipFromStoreTemplate names the band a ship from store template score falls in.
func ClassifyShipFromStoreTemplate(score float64) string {
	if score < 19.5 {
		return "critical"
	}
	if score < 22.2 {
		return "elevated"
	}
	if score < 24.7 {
		return "low"
	}
	if score < 30.4 {
		return "ok"
	}
	return "high"
}

// ShipFromStoreTemplateBudgetFit counts how many amounts fit in a budget of 26694.0, in order.
func ShipFromStoreTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26694.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
