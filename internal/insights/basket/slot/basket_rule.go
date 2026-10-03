package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketRuleStatus where a basket rule is in its life cycle.
type BasketRuleStatus string

const (
	BasketRuleStatusProposed  BasketRuleStatus = "proposed"
	BasketRuleStatusApproved  BasketRuleStatus = "approved"
	BasketRuleStatusRejected  BasketRuleStatus = "rejected"
	BasketRuleStatusWithdrawn BasketRuleStatus = "withdrawn"
)

// BasketRule is a basket rule. Its code is unique within a tenant.
type BasketRule struct {
	Code         string
	Name         string
	FloorValue   float64
	VendorID     string
	Margin       float64
	Cost         float64
	PromoCode    string
	LeadTimeDays int
	Summary      string
	Status       BasketRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketRule) IsTerminal() bool {
	switch b.Status {
	case BasketRuleStatusWithdrawn:
		return true
	}
	return false
}

func (b *BasketRule) CanMoveTo(next BasketRuleStatus) bool {
	switch b.Status {
	case BasketRuleStatusProposed:
		return next == BasketRuleStatusApproved || next == BasketRuleStatusWithdrawn
	case BasketRuleStatusApproved:
		return next == BasketRuleStatusWithdrawn
	case BasketRuleStatusRejected:
		switch next {
		case BasketRuleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (b *BasketRule) MoveTo(next BasketRuleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket rule %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketRule) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Name)
}

func (b *BasketRule) ProjectedExposure() float64 {
	return math.Round((b.Margin+b.FloorValue)*100) / 100
}

func (b *BasketRule) Copy() *BasketRule {
	return &BasketRule{
		Code:         b.Code,
		Name:         b.Name,
		FloorValue:   b.FloorValue,
		VendorID:     b.VendorID,
		Margin:       b.Margin,
		Cost:         b.Cost,
		PromoCode:    b.PromoCode,
		LeadTimeDays: b.LeadTimeDays,
		Summary:      b.Summary,
		Status:       b.Status,
	}
}

func (b *BasketRule) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketRule starts a basket rule in status proposed.
func NewBasketRule(code string, name string) *BasketRule {
	return &BasketRule{
		Code:         code,
		Name:         name,
		FloorValue:   0.0,
		VendorID:     "",
		Margin:       0.0,
		Cost:         0.0,
		PromoCode:    "",
		LeadTimeDays: 0,
		Summary:      "",
		Status:       BasketRuleStatusProposed,
	}
}

// BasketRuleRule is a rule a basket rule must pass. Check returns its problems, or none.
type BasketRuleRule interface {
	Check(item *BasketRule) []string
}

type BasketRuleNameLengthRule struct {
	MaxLength int
}

var _ BasketRuleRule = (*BasketRuleNameLengthRule)(nil)

func (b *BasketRuleNameLengthRule) Check(item *BasketRule) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketRuleCostRangeRule struct {
	Min float64
	Max float64
}

var _ BasketRuleRule = (*BasketRuleCostRangeRule)(nil)

func (b *BasketRuleCostRangeRule) Check(item *BasketRule) []string {
	value := item.Cost
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, b.Max))
	}
	return problems
}

type BasketRulePromoCodeLengthRule struct {
	MaxLength int
}

var _ BasketRuleRule = (*BasketRulePromoCodeLengthRule)(nil)

func (b *BasketRulePromoCodeLengthRule) Check(item *BasketRule) []string {
	size := len(item.PromoCode)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BasketRuleValidator runs every rule of a basket rule.
type BasketRuleValidator struct {
	Rules []BasketRuleRule
}

func (b *BasketRuleValidator) Validate(item *BasketRule) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketRuleValidator) RequireValid(item *BasketRule) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketRuleValidator) ValidateAll(items []*BasketRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketRuleValidator() *BasketRuleValidator {
	return &BasketRuleValidator{
		Rules: []BasketRuleRule{
			&BasketRuleNameLengthRule{MaxLength: 255},
			&BasketRuleCostRangeRule{Min: 9.5, Max: 3568.7},
			&BasketRulePromoCodeLengthRule{MaxLength: 86400},
		},
	}
}

// BasketRuleStore keeps basket rules by code.
type BasketRuleStore interface {
	Find(code string) (*BasketRule, bool)
	Save(item *BasketRule)
	Remove(code string) bool
	List() []*BasketRule
}

// MemoryBasketRuleStore keeps records in memory, in the order they were first saved.
type MemoryBasketRuleStore struct {
	Items map[string]*BasketRule
	Order []string
}

var _ BasketRuleStore = (*MemoryBasketRuleStore)(nil)

func (m *MemoryBasketRuleStore) Find(code string) (*BasketRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketRuleStore) Save(item *BasketRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketRuleStore) Remove(code string) bool {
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

func (m *MemoryBasketRuleStore) List() []*BasketRule {
	out := []*BasketRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketRuleStore() BasketRuleStore {
	return &MemoryBasketRuleStore{Items: map[string]*BasketRule{}, Order: []string{}}
}

// CachedBasketRuleStore serves reads from a short-lived cache in front of another store.
type CachedBasketRuleStore struct {
	Inner  BasketRuleStore
	Cache  *cache.TTLCache[*BasketRule]
	Hits   int
	Misses int
}

var _ BasketRuleStore = (*CachedBasketRuleStore)(nil)

func (c *CachedBasketRuleStore) Find(code string) (*BasketRule, bool) {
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

func (c *CachedBasketRuleStore) Save(item *BasketRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketRuleStore) List() []*BasketRule {
	return c.Inner.List()
}

func NewCachedBasketRuleStore(inner BasketRuleStore, ttl int, clockValue clock.Clock) BasketRuleStore {
	return &CachedBasketRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketRuleQuery selects basket rules. Empty fields match all.
type BasketRuleQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (b *BasketRuleQuery) Matches(item *BasketRule) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Margin < b.MinMargin {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketRuleQuery) Apply(items []*BasketRule) []*BasketRule {
	matched := collections.Filter(items, func(candidate *BasketRule) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketRules(store BasketRuleStore, query *BasketRuleQuery) []*BasketRule {
	return query.Apply(store.List())
}

// BasketRuleAdjuster is one step of the basket rule calculation.
type BasketRuleAdjuster interface {
	Describe() string
	Adjust(item *BasketRule, value float64) float64
}

type PercentBasketRuleAdjuster struct {
	Percent float64
}

var _ BasketRuleAdjuster = (*PercentBasketRuleAdjuster)(nil)

func (p *PercentBasketRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketRuleAdjuster) Adjust(item *BasketRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBasketRuleAdjuster struct {
	Step float64
}

var _ BasketRuleAdjuster = (*RoundingBasketRuleAdjuster)(nil)

func (r *RoundingBasketRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketRuleAdjuster) Adjust(item *BasketRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumBasketRuleAdjuster struct {
	Minimum float64
}

var _ BasketRuleAdjuster = (*MinimumBasketRuleAdjuster)(nil)

func (m *MinimumBasketRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketRuleAdjuster) Adjust(item *BasketRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BasketRuleEngine runs the basket rule steps in order and keeps a trace of each.
type BasketRuleEngine struct {
	Steps   []BasketRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketRuleEngine) Run(item *BasketRule) float64 {
	current := item.ProjectedExposure()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketRuleEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketRuleEngine) EvaluateAll(items []*BasketRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBasketRuleEngine() *BasketRuleEngine {
	return &BasketRuleEngine{
		Steps: []BasketRuleAdjuster{
			&PercentBasketRuleAdjuster{Percent: 10.9},
			&RoundingBasketRuleAdjuster{Step: 5.0},
			&MinimumBasketRuleAdjuster{Minimum: 17.4},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 79453.5,
	}
}

// BasketRuleView how screens and exports show a basket rule.
type BasketRuleView struct {
	Code             string
	Name             string
	FloorValue       string
	VendorIDText     string
	Margin           string
	CostText         string
	PromoCode        string
	LeadTimeDaysText string
	Summary          string
	StatusLabel      string
}

func ToBasketRuleView(item *BasketRule) *BasketRuleView {
	return &BasketRuleView{
		Code:             item.Code,
		Name:             text.Truncate(item.Name, 120),
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		VendorIDText:     text.Truncate(item.VendorID, 40),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		CostText:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		PromoCode:        item.PromoCode,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Summary:          text.Truncate(item.Summary, 80),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToBasketRuleViews(items []*BasketRule) []*BasketRuleView {
	views := []*BasketRuleView{}
	for _, item := range items {
		views = append(views, ToBasketRuleView(item))
	}
	return views
}

func SumBasketRuleView(view *BasketRuleView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedFloorValue + parsedMargin + parsedCost, nil
}

// BasketRuleService moves basket rules through their life cycle and keeps a journal of what it did.
type BasketRuleService struct {
	Store     BasketRuleStore
	Validator *BasketRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketRuleEngine
}

func (b *BasketRuleService) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketRuleService) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket rule %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketRuleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (b *BasketRuleService) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket rule %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketRuleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (b *BasketRuleService) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket rule %v not found", code)
	}
	result := b.Engine.Run(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketRuleService) Audit(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketRuleService(store BasketRuleStore, clockValue clock.Clock) *BasketRuleService {
	return &BasketRuleService{
		Store:     store,
		Validator: DefaultBasketRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketRuleEngine(),
	}
}

// BasketRuleBudgetFit counts how many amounts fit in a budget of 41204.0, in order.
func BasketRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41204.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBasketRule names the band a basket rule score falls in.
func ClassifyBasketRule(score float64) string {
	if score < 44.5 {
		return "critical"
	}
	if score < 64.0 {
		return "low"
	}
	if score < 72.9 {
		return "elevated"
	}
	if score < 82.6 {
		return "medium"
	}
	return "watch"
}

// ProbeBasketRule runs the default retry policy against a probe that succeeds late.
func ProbeBasketRule() int {
	policy := retry.DefaultPolicy("basket-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
