// Package agreement holds the global accrual agreement records of ledgerops's accrual work, and the rules,
// stores, and calculations around them.
package agreement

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

// GlobalAccrualAgreementStatus where a global accrual agreement is in its life cycle.
type GlobalAccrualAgreementStatus string

const (
	GlobalAccrualAgreementStatusOpen     GlobalAccrualAgreementStatus = "open"
	GlobalAccrualAgreementStatusInReview GlobalAccrualAgreementStatus = "in_review"
	GlobalAccrualAgreementStatusResolved GlobalAccrualAgreementStatus = "resolved"
	GlobalAccrualAgreementStatusReopened GlobalAccrualAgreementStatus = "reopened"
	GlobalAccrualAgreementStatusArchived GlobalAccrualAgreementStatus = "archived"
)

// GlobalAccrualAgreement is the record of a global accrual agreement and its current status.
type GlobalAccrualAgreement struct {
	Code      string
	Title     string
	SKU       string
	Amount    float64
	Active    bool
	ListPrice float64
	Status    GlobalAccrualAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalAccrualAgreement) IsTerminal() bool {
	switch g.Status {
	case GlobalAccrualAgreementStatusArchived:
		return true
	}
	return false
}

func (g *GlobalAccrualAgreement) CanMoveTo(next GlobalAccrualAgreementStatus) bool {
	switch g.Status {
	case GlobalAccrualAgreementStatusOpen:
		return next == GlobalAccrualAgreementStatusResolved
	case GlobalAccrualAgreementStatusInReview:
		switch next {
		case GlobalAccrualAgreementStatusResolved:
			return true
		}
		return false
	case GlobalAccrualAgreementStatusResolved:
		return next == GlobalAccrualAgreementStatusReopened || next == GlobalAccrualAgreementStatusArchived
	case GlobalAccrualAgreementStatusReopened:
		switch next {
		case GlobalAccrualAgreementStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalAccrualAgreement) MoveTo(next GlobalAccrualAgreementStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global accrual agreement %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalAccrualAgreement) Label() string {
	return fmt.Sprintf("%v %v", "global accrual agreement", g.Code)
}

func (g *GlobalAccrualAgreement) ProjectedValue() float64 {
	return math.Round((g.ListPrice-g.Amount)*100) / 100
}

func (g *GlobalAccrualAgreement) Copy() *GlobalAccrualAgreement {
	return &GlobalAccrualAgreement{
		Code:      g.Code,
		Title:     g.Title,
		SKU:       g.SKU,
		Amount:    g.Amount,
		Active:    g.Active,
		ListPrice: g.ListPrice,
		Status:    g.Status,
	}
}

func (g *GlobalAccrualAgreement) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalAccrualAgreement starts a global accrual agreement in status open.
func NewGlobalAccrualAgreement(code string, title string) *GlobalAccrualAgreement {
	return &GlobalAccrualAgreement{
		Code:      code,
		Title:     title,
		SKU:       "",
		Amount:    0.0,
		Active:    false,
		ListPrice: 0.0,
		Status:    GlobalAccrualAgreementStatusOpen,
	}
}

// GlobalAccrualAgreementRule is a rule a global accrual agreement must pass. Check returns its problems, or
// none.
type GlobalAccrualAgreementRule interface {
	Check(item *GlobalAccrualAgreement) []string
}

type GlobalAccrualAgreementAllowedCodeRule struct {
	Allowed []string
}

var _ GlobalAccrualAgreementRule = (*GlobalAccrualAgreementAllowedCodeRule)(nil)

func (g *GlobalAccrualAgreementAllowedCodeRule) Check(item *GlobalAccrualAgreement) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type GlobalAccrualAgreementSKULengthRule struct {
	MaxLength int
}

var _ GlobalAccrualAgreementRule = (*GlobalAccrualAgreementSKULengthRule)(nil)

func (g *GlobalAccrualAgreementSKULengthRule) Check(item *GlobalAccrualAgreement) []string {
	size := len(item.SKU)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalAccrualAgreementActiveGuardRule struct {
	Limit float64
}

var _ GlobalAccrualAgreementRule = (*GlobalAccrualAgreementActiveGuardRule)(nil)

func (g *GlobalAccrualAgreementActiveGuardRule) Check(item *GlobalAccrualAgreement) []string {
	if item.Active && item.Amount > g.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while active", item.Amount, g.Limit)}
	}
	return []string{}
}

type GlobalAccrualAgreementCodeLengthRule struct {
	MaxLength int
}

var _ GlobalAccrualAgreementRule = (*GlobalAccrualAgreementCodeLengthRule)(nil)

func (g *GlobalAccrualAgreementCodeLengthRule) Check(item *GlobalAccrualAgreement) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalAccrualAgreementValidator runs every rule of a global accrual agreement.
type GlobalAccrualAgreementValidator struct {
	Rules []GlobalAccrualAgreementRule
}

func (g *GlobalAccrualAgreementValidator) Validate(item *GlobalAccrualAgreement) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalAccrualAgreementValidator) RequireValid(item *GlobalAccrualAgreement) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalAccrualAgreementValidator) ValidateAll(items []*GlobalAccrualAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalAccrualAgreementValidator() *GlobalAccrualAgreementValidator {
	return &GlobalAccrualAgreementValidator{
		Rules: []GlobalAccrualAgreementRule{
			&GlobalAccrualAgreementAllowedCodeRule{Allowed: []string{"rolling", "adaptive"}},
			&GlobalAccrualAgreementSKULengthRule{MaxLength: 64},
			&GlobalAccrualAgreementActiveGuardRule{Limit: 3.0},
			&GlobalAccrualAgreementCodeLengthRule{MaxLength: 120},
		},
	}
}

// GlobalAccrualAgreementStore keeps global accrual agreements by code.
type GlobalAccrualAgreementStore interface {
	Find(code string) (*GlobalAccrualAgreement, bool)
	Save(item *GlobalAccrualAgreement)
	Remove(code string) bool
	List() []*GlobalAccrualAgreement
}

// MemoryGlobalAccrualAgreementStore keeps records in memory, in the order they were first saved.
type MemoryGlobalAccrualAgreementStore struct {
	Items map[string]*GlobalAccrualAgreement
	Order []string
}

var _ GlobalAccrualAgreementStore = (*MemoryGlobalAccrualAgreementStore)(nil)

func (m *MemoryGlobalAccrualAgreementStore) Find(code string) (*GlobalAccrualAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalAccrualAgreementStore) Save(item *GlobalAccrualAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalAccrualAgreementStore) Remove(code string) bool {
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

func (m *MemoryGlobalAccrualAgreementStore) List() []*GlobalAccrualAgreement {
	out := []*GlobalAccrualAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalAccrualAgreementStore() GlobalAccrualAgreementStore {
	return &MemoryGlobalAccrualAgreementStore{Items: map[string]*GlobalAccrualAgreement{}, Order: []string{}}
}

// CachedGlobalAccrualAgreementStore serves reads from a short-lived cache in front of another store.
type CachedGlobalAccrualAgreementStore struct {
	Inner  GlobalAccrualAgreementStore
	Cache  *cache.TTLCache[*GlobalAccrualAgreement]
	Hits   int
	Misses int
}

var _ GlobalAccrualAgreementStore = (*CachedGlobalAccrualAgreementStore)(nil)

func (c *CachedGlobalAccrualAgreementStore) Find(code string) (*GlobalAccrualAgreement, bool) {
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

func (c *CachedGlobalAccrualAgreementStore) Save(item *GlobalAccrualAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalAccrualAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalAccrualAgreementStore) List() []*GlobalAccrualAgreement {
	return c.Inner.List()
}

func NewCachedGlobalAccrualAgreementStore(inner GlobalAccrualAgreementStore, ttl int, clockValue clock.Clock) GlobalAccrualAgreementStore {
	return &CachedGlobalAccrualAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalAccrualAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalAccrualAgreementQuery selects global accrual agreements. Empty fields match all.
type GlobalAccrualAgreementQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (g *GlobalAccrualAgreementQuery) Matches(item *GlobalAccrualAgreement) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.ListPrice < g.MinListPrice {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalAccrualAgreementQuery) Apply(items []*GlobalAccrualAgreement) []*GlobalAccrualAgreement {
	matched := collections.Filter(items, func(candidate *GlobalAccrualAgreement) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalAccrualAgreements(store GlobalAccrualAgreementStore, query *GlobalAccrualAgreementQuery) []*GlobalAccrualAgreement {
	return query.Apply(store.List())
}

// GlobalAccrualAgreementModifier is one step of the global accrual agreement calculation.
type GlobalAccrualAgreementModifier interface {
	Describe() string
	Adjust(item *GlobalAccrualAgreement, value float64) float64
}

type TieredGlobalAccrualAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalAccrualAgreementModifier = (*TieredGlobalAccrualAgreementAdjuster)(nil)

func (tgaaa *TieredGlobalAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgaaa.Bounds))
}

func (tgaaa *TieredGlobalAccrualAgreementAdjuster) Adjust(item *GlobalAccrualAgreement, value float64) float64 {
	for index := range len(tgaaa.Bounds) {
		if value <= tgaaa.Bounds[index] && index < len(tgaaa.Rates) {
			return value * tgaaa.Rates[index]
		}
	}
	return value
}

type GlobalAccrualAgreementAmountOffsetAdjuster struct {
	Weight float64
}

var _ GlobalAccrualAgreementModifier = (*GlobalAccrualAgreementAmountOffsetAdjuster)(nil)

func (g *GlobalAccrualAgreementAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", g.Weight)
}

func (g *GlobalAccrualAgreementAmountOffsetAdjuster) Adjust(item *GlobalAccrualAgreement, value float64) float64 {
	return value + item.Amount*g.Weight
}

type MinimumGlobalAccrualAgreementAdjuster struct {
	Minimum float64
}

var _ GlobalAccrualAgreementModifier = (*MinimumGlobalAccrualAgreementAdjuster)(nil)

func (m *MinimumGlobalAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalAccrualAgreementAdjuster) Adjust(item *GlobalAccrualAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingGlobalAccrualAgreementAdjuster struct {
	Step float64
}

var _ GlobalAccrualAgreementModifier = (*RoundingGlobalAccrualAgreementAdjuster)(nil)

func (r *RoundingGlobalAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalAccrualAgreementAdjuster) Adjust(item *GlobalAccrualAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentGlobalAccrualAgreementAdjuster struct {
	Percent float64
}

var _ GlobalAccrualAgreementModifier = (*PercentGlobalAccrualAgreementAdjuster)(nil)

func (p *PercentGlobalAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalAccrualAgreementAdjuster) Adjust(item *GlobalAccrualAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// GlobalAccrualAgreementEngine runs the global accrual agreement steps in order and keeps a trace of each.
type GlobalAccrualAgreementEngine struct {
	Steps   []GlobalAccrualAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalAccrualAgreementEngine) Price(item *GlobalAccrualAgreement) float64 {
	current := item.ProjectedValue()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalAccrualAgreementEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalAccrualAgreementEngine) EvaluateAll(items []*GlobalAccrualAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Price(item)
	}
	return results
}

func DefaultGlobalAccrualAgreementEngine() *GlobalAccrualAgreementEngine {
	return &GlobalAccrualAgreementEngine{
		Steps: []GlobalAccrualAgreementModifier{
			&TieredGlobalAccrualAgreementAdjuster{
				Bounds: []float64{592.0, 3387.0},
				Rates:  []float64{0.89, 1.13},
			},
			&GlobalAccrualAgreementAmountOffsetAdjuster{Weight: 0.9},
			&MinimumGlobalAccrualAgreementAdjuster{Minimum: 45.7},
			&RoundingGlobalAccrualAgreementAdjuster{Step: 5.0},
			&PercentGlobalAccrualAgreementAdjuster{Percent: -3.9},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 89648.6,
	}
}

// GlobalAccrualAgreementView how screens and exports show a global accrual agreement.
type GlobalAccrualAgreementView struct {
	Code          string
	TitleText     string
	SKUText       string
	Amount        string
	Active        string
	ListPriceText string
	StatusLabel   string
}

func ToGlobalAccrualAgreementView(item *GlobalAccrualAgreement) *GlobalAccrualAgreementView {
	return &GlobalAccrualAgreementView{
		Code:          item.Code,
		TitleText:     text.Truncate(item.Title, 120),
		SKUText:       item.SKU,
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Active:        fmt.Sprintf("%v", item.Active),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalAccrualAgreementViews(items []*GlobalAccrualAgreement) []*GlobalAccrualAgreementView {
	views := []*GlobalAccrualAgreementView{}
	for _, item := range items {
		views = append(views, ToGlobalAccrualAgreementView(item))
	}
	return views
}

func SumGlobalAccrualAgreementView(view *GlobalAccrualAgreementView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedAmount + parsedListPrice, nil
}

// GlobalAccrualAgreementService moves global accrual agreements through their life cycle and keeps a journal
// of what it did.
type GlobalAccrualAgreementService struct {
	Store     GlobalAccrualAgreementStore
	Validator *GlobalAccrualAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalAccrualAgreementEngine
}

func (g *GlobalAccrualAgreementService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalAccrualAgreementService) Open(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global accrual agreement %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalAccrualAgreementStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (g *GlobalAccrualAgreementService) Settle(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global accrual agreement %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalAccrualAgreementStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (g *GlobalAccrualAgreementService) Quote(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global accrual agreement %v not found", code)
	}
	result := g.Engine.Price(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalAccrualAgreementService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalAccrualAgreementService(store GlobalAccrualAgreementStore, clockValue clock.Clock) *GlobalAccrualAgreementService {
	return &GlobalAccrualAgreementService{
		Store:     store,
		Validator: DefaultGlobalAccrualAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalAccrualAgreementEngine(),
	}
}

// ClassifyGlobalAccrualAgreement names the band a global accrual agreement score falls in.
func ClassifyGlobalAccrualAgreement(score float64) string {
	if score < 7.1 {
		return "critical"
	}
	if score < 89.7 {
		return "elevated"
	}
	return "low"
}

// NormalizeGlobalAccrualAgreementCode puts a global accrual agreement code in its canonical GAA- form.
func NormalizeGlobalAccrualAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GAA-") {
		return clean
	}
	return fmt.Sprintf("GAA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeGlobalAccrualAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeGlobalAccrualAgreement runs the default retry policy against a probe that succeeds late.
func ProbeGlobalAccrualAgreement() int {
	policy := retry.DefaultPolicy("global-accrual-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
