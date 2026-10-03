// Package tier holds the planogram tier records of assortment's planogram work, and the rules, stores, and
// calculations around them.
package tier

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramTierStatus where a planogram tier is in its life cycle.
type PlanogramTierStatus string

const (
	PlanogramTierStatusOpen     PlanogramTierStatus = "open"
	PlanogramTierStatusInReview PlanogramTierStatus = "in_review"
	PlanogramTierStatusResolved PlanogramTierStatus = "resolved"
	PlanogramTierStatusReopened PlanogramTierStatus = "reopened"
	PlanogramTierStatusArchived PlanogramTierStatus = "archived"
)

// PlanogramTier is the record of a planogram tier and its current status.
type PlanogramTier struct {
	Code      string
	Label     string
	Country   string
	PackSize  int
	CreatedAt int
	PromoCode string
	Status    PlanogramTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramTier) IsTerminal() bool {
	switch p.Status {
	case PlanogramTierStatusArchived:
		return true
	}
	return false
}

func (p *PlanogramTier) CanMoveTo(next PlanogramTierStatus) bool {
	switch p.Status {
	case PlanogramTierStatusOpen:
		return next == PlanogramTierStatusReopened || next == PlanogramTierStatusArchived
	case PlanogramTierStatusInReview:
		switch next {
		case PlanogramTierStatusResolved:
			return true
		}
		return false
	case PlanogramTierStatusResolved:
		return next == PlanogramTierStatusReopened || next == PlanogramTierStatusArchived
	case PlanogramTierStatusReopened:
		return next == PlanogramTierStatusArchived
	}
	return false
}

func (p *PlanogramTier) MoveTo(next PlanogramTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramTier) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PlanogramTier) WeightedLoad() float64 {
	return math.Round(float64(p.PackSize)*float64(p.CreatedAt)*100) / 100
}

func (p *PlanogramTier) Copy() *PlanogramTier {
	return &PlanogramTier{
		Code:      p.Code,
		Label:     p.Label,
		Country:   p.Country,
		PackSize:  p.PackSize,
		CreatedAt: p.CreatedAt,
		PromoCode: p.PromoCode,
		Status:    p.Status,
	}
}

func (p *PlanogramTier) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPlanogramTier starts a planogram tier in status open.
func NewPlanogramTier(code string, label string) *PlanogramTier {
	return &PlanogramTier{
		Code:      code,
		Label:     label,
		Country:   "",
		PackSize:  0,
		CreatedAt: 0,
		PromoCode: "",
		Status:    PlanogramTierStatusOpen,
	}
}

// PlanogramTierRule is a rule a planogram tier must pass. Check returns its problems, or none.
type PlanogramTierRule interface {
	Check(item *PlanogramTier) []string
}

type PlanogramTierCodePrefixRule struct {
	Prefix string
}

var _ PlanogramTierRule = (*PlanogramTierCodePrefixRule)(nil)

func (p *PlanogramTierCodePrefixRule) Check(item *PlanogramTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramTierPromoCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramTierRule = (*PlanogramTierPromoCodeLengthRule)(nil)

func (p *PlanogramTierPromoCodeLengthRule) Check(item *PlanogramTier) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramTierRequiredLabelRule struct {
	Message string
}

var _ PlanogramTierRule = (*PlanogramTierRequiredLabelRule)(nil)

func (p *PlanogramTierRequiredLabelRule) Check(item *PlanogramTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramTierRequiredCodeRule struct {
	Message string
}

var _ PlanogramTierRule = (*PlanogramTierRequiredCodeRule)(nil)

func (p *PlanogramTierRequiredCodeRule) Check(item *PlanogramTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramTierLabelLengthRule struct {
	MaxLength int
}

var _ PlanogramTierRule = (*PlanogramTierLabelLengthRule)(nil)

func (p *PlanogramTierLabelLengthRule) Check(item *PlanogramTier) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramTierRequiredPromoCodeRule struct {
	Message string
}

var _ PlanogramTierRule = (*PlanogramTierRequiredPromoCodeRule)(nil)

func (p *PlanogramTierRequiredPromoCodeRule) Check(item *PlanogramTier) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramTierValidator runs every rule of a planogram tier.
type PlanogramTierValidator struct {
	Rules []PlanogramTierRule
}

func (p *PlanogramTierValidator) Validate(item *PlanogramTier) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramTierValidator) RequireValid(item *PlanogramTier) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramTierValidator) ValidateAll(items []*PlanogramTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramTierValidator() *PlanogramTierValidator {
	return &PlanogramTierValidator{
		Rules: []PlanogramTierRule{
			&PlanogramTierCodePrefixRule{Prefix: "REF"},
			&PlanogramTierPromoCodeLengthRule{MaxLength: 3600},
			&PlanogramTierRequiredLabelRule{Message: "planogram tier needs this field"},
			&PlanogramTierRequiredCodeRule{Message: "planogram tier needs an entry"},
			&PlanogramTierLabelLengthRule{MaxLength: 3600},
			&PlanogramTierRequiredPromoCodeRule{Message: "planogram tier needs this field"},
		},
	}
}

// PlanogramTierStore keeps planogram tiers by code.
type PlanogramTierStore interface {
	Find(code string) (*PlanogramTier, bool)
	Save(item *PlanogramTier)
	Remove(code string) bool
	List() []*PlanogramTier
}

// MemoryPlanogramTierStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramTierStore struct {
	Items map[string]*PlanogramTier
	Order []string
}

var _ PlanogramTierStore = (*MemoryPlanogramTierStore)(nil)

func (m *MemoryPlanogramTierStore) Find(code string) (*PlanogramTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramTierStore) Save(item *PlanogramTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramTierStore) Remove(code string) bool {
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

func (m *MemoryPlanogramTierStore) List() []*PlanogramTier {
	out := []*PlanogramTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramTierStore() PlanogramTierStore {
	return &MemoryPlanogramTierStore{Items: map[string]*PlanogramTier{}, Order: []string{}}
}

// CachedPlanogramTierStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramTierStore struct {
	Inner  PlanogramTierStore
	Cache  *cache.TTLCache[*PlanogramTier]
	Hits   int
	Misses int
}

var _ PlanogramTierStore = (*CachedPlanogramTierStore)(nil)

func (c *CachedPlanogramTierStore) Find(code string) (*PlanogramTier, bool) {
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

func (c *CachedPlanogramTierStore) Save(item *PlanogramTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramTierStore) List() []*PlanogramTier {
	return c.Inner.List()
}

func NewCachedPlanogramTierStore(inner PlanogramTierStore, ttl int, clockValue clock.Clock) PlanogramTierStore {
	return &CachedPlanogramTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramTierQuery selects planogram tiers. Empty fields match all.
type PlanogramTierQuery struct {
	Country     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PlanogramTierQuery) Matches(item *PlanogramTier) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramTierQuery) Apply(items []*PlanogramTier) []*PlanogramTier {
	matched := collections.Filter(items, func(candidate *PlanogramTier) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramTiers(store PlanogramTierStore, query *PlanogramTierQuery) []*PlanogramTier {
	return query.Apply(store.List())
}

// PlanogramTierAdjuster is one step of the planogram tier calculation.
type PlanogramTierAdjuster interface {
	Describe() string
	Adjust(item *PlanogramTier, value float64) float64
}

type TieredPlanogramTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramTierAdjuster = (*TieredPlanogramTierAdjuster)(nil)

func (tpta *TieredPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpta.Bounds))
}

func (tpta *TieredPlanogramTierAdjuster) Adjust(item *PlanogramTier, value float64) float64 {
	for index := range len(tpta.Bounds) {
		if value <= tpta.Bounds[index] && index < len(tpta.Rates) {
			return value * tpta.Rates[index]
		}
	}
	return value
}

type MinimumPlanogramTierAdjuster struct {
	Minimum float64
}

var _ PlanogramTierAdjuster = (*MinimumPlanogramTierAdjuster)(nil)

func (m *MinimumPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramTierAdjuster) Adjust(item *PlanogramTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PlanogramTierCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramTierAdjuster = (*PlanogramTierCreatedAtOffsetAdjuster)(nil)

func (p *PlanogramTierCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", p.Weight)
}

func (p *PlanogramTierCreatedAtOffsetAdjuster) Adjust(item *PlanogramTier, value float64) float64 {
	return value + float64(item.CreatedAt)*p.Weight
}

type RoundingPlanogramTierAdjuster struct {
	Step float64
}

var _ PlanogramTierAdjuster = (*RoundingPlanogramTierAdjuster)(nil)

func (r *RoundingPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramTierAdjuster) Adjust(item *PlanogramTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPlanogramTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramTierAdjuster = (*FlaggedPlanogramTierAdjuster)(nil)

func (f *FlaggedPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramTierAdjuster) Adjust(item *PlanogramTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountryPlanogramTierAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramTierAdjuster = (*CountryPlanogramTierAdjuster)(nil)

func (c *CountryPlanogramTierAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPlanogramTierAdjuster) Adjust(item *PlanogramTier, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PlanogramTierEngine runs the planogram tier steps in order and keeps a trace of each.
type PlanogramTierEngine struct {
	Steps   []PlanogramTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramTierEngine) Evaluate(item *PlanogramTier) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramTierEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramTierEngine) EvaluateAll(items []*PlanogramTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPlanogramTierEngine(flagsValue *flags.Registry) *PlanogramTierEngine {
	return &PlanogramTierEngine{
		Steps: []PlanogramTierAdjuster{
			&TieredPlanogramTierAdjuster{Bounds: []float64{2726.0, 4199.0}, Rates: []float64{0.84, 1.17}},
			&MinimumPlanogramTierAdjuster{Minimum: 20.9},
			&PlanogramTierCreatedAtOffsetAdjuster{Weight: 1.68},
			&RoundingPlanogramTierAdjuster{Step: 0.5},
			&FlaggedPlanogramTierAdjuster{Flags: flagsValue, Flag: "planogram-tier-adaptive", Percent: -5.7},
			&CountryPlanogramTierAdjuster{Factors: map[string]float64{"west": 1.3, "retail": 0.94}},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 76363.1,
	}
}

// PlanogramTierReport totals of planogram tiers by country.
type PlanogramTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramTierReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPlanogramTierReport(title string, items []*PlanogramTier, clockValue clock.Clock) *PlanogramTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PlanogramTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PlanogramTierService moves planogram tiers through their life cycle and keeps a journal of what it did.
type PlanogramTierService struct {
	Store     PlanogramTierStore
	Validator *PlanogramTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PlanogramTierEngine
}

func (p *PlanogramTierService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramTierService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram tier %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramTierStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PlanogramTierService) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram tier %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramTierStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PlanogramTierService) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("planogram tier %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PlanogramTierService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPlanogramTierService(store PlanogramTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *PlanogramTierService {
	return &PlanogramTierService{
		Store:     store,
		Validator: DefaultPlanogramTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPlanogramTierEngine(flagsValue),
	}
}

// ProbePlanogramTier runs the default retry policy against a probe that succeeds late.
func ProbePlanogramTier() int {
	policy := retry.DefaultPolicy("planogram-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PlanogramTierBudgetFit counts how many amounts fit in a budget of 9240.0, in order.
func PlanogramTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9240.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
