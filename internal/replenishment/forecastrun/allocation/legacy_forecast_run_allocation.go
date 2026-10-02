// Package allocation holds the legacy forecast run allocation records of replenishment's forecast run work,
// and the rules, stores, and calculations around them.
package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyForecastRunAllocationStatus where a legacy forecast run allocation is in its life cycle.
type LegacyForecastRunAllocationStatus string

const (
	LegacyForecastRunAllocationStatusProposed  LegacyForecastRunAllocationStatus = "proposed"
	LegacyForecastRunAllocationStatusApproved  LegacyForecastRunAllocationStatus = "approved"
	LegacyForecastRunAllocationStatusRejected  LegacyForecastRunAllocationStatus = "rejected"
	LegacyForecastRunAllocationStatusWithdrawn LegacyForecastRunAllocationStatus = "withdrawn"
)

// LegacyForecastRunAllocation is one legacy forecast run allocation, with what the planners need to act on
// it.
type LegacyForecastRunAllocation struct {
	Code         string
	Title        string
	Minimum      float64
	Quantity     int
	UnitPrice    float64
	BatchSize    int
	LeadTimeDays int
	Budget       float64
	Locale       string
	Visible      bool
	PackSize     int
	Status       LegacyForecastRunAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyForecastRunAllocation) IsTerminal() bool {
	switch l.Status {
	case LegacyForecastRunAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyForecastRunAllocation) CanMoveTo(next LegacyForecastRunAllocationStatus) bool {
	switch l.Status {
	case LegacyForecastRunAllocationStatusProposed:
		return next == LegacyForecastRunAllocationStatusApproved || next == LegacyForecastRunAllocationStatusWithdrawn
	case LegacyForecastRunAllocationStatusApproved:
		return next == LegacyForecastRunAllocationStatusWithdrawn
	case LegacyForecastRunAllocationStatusRejected:
		switch next {
		case LegacyForecastRunAllocationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyForecastRunAllocation) MoveTo(next LegacyForecastRunAllocationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy forecast run allocation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyForecastRunAllocation) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LegacyForecastRunAllocation) EffectiveLoad() float64 {
	return math.Round((float64(l.PackSize)-l.UnitPrice)*100) / 100
}

func (l *LegacyForecastRunAllocation) Copy() *LegacyForecastRunAllocation {
	return &LegacyForecastRunAllocation{
		Code:         l.Code,
		Title:        l.Title,
		Minimum:      l.Minimum,
		Quantity:     l.Quantity,
		UnitPrice:    l.UnitPrice,
		BatchSize:    l.BatchSize,
		LeadTimeDays: l.LeadTimeDays,
		Budget:       l.Budget,
		Locale:       l.Locale,
		Visible:      l.Visible,
		PackSize:     l.PackSize,
		Status:       l.Status,
	}
}

func (l *LegacyForecastRunAllocation) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewLegacyForecastRunAllocation starts a legacy forecast run allocation in status proposed.
func NewLegacyForecastRunAllocation(code string, title string) *LegacyForecastRunAllocation {
	return &LegacyForecastRunAllocation{
		Code:         code,
		Title:        title,
		Minimum:      0.0,
		Quantity:     0,
		UnitPrice:    0.0,
		BatchSize:    0,
		LeadTimeDays: 0,
		Budget:       0.0,
		Locale:       "",
		Visible:      false,
		PackSize:     0,
		Status:       LegacyForecastRunAllocationStatusProposed,
	}
}

// LegacyForecastRunAllocationRule is a rule a legacy forecast run allocation must pass. Check returns its
// problems, or none.
type LegacyForecastRunAllocationRule interface {
	Check(item *LegacyForecastRunAllocation) []string
}

type LegacyForecastRunAllocationVisibleGuardRule struct {
	Limit float64
}

var _ LegacyForecastRunAllocationRule = (*LegacyForecastRunAllocationVisibleGuardRule)(nil)

func (l *LegacyForecastRunAllocationVisibleGuardRule) Check(item *LegacyForecastRunAllocation) []string {
	if item.Visible && item.Minimum > l.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while visible", item.Minimum, l.Limit)}
	}
	return []string{}
}

type LegacyForecastRunAllocationRequiredLocaleRule struct {
	Message string
}

var _ LegacyForecastRunAllocationRule = (*LegacyForecastRunAllocationRequiredLocaleRule)(nil)

func (l *LegacyForecastRunAllocationRequiredLocaleRule) Check(item *LegacyForecastRunAllocation) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyForecastRunAllocationAllowedLocaleRule struct {
	Allowed []string
}

var _ LegacyForecastRunAllocationRule = (*LegacyForecastRunAllocationAllowedLocaleRule)(nil)

func (l *LegacyForecastRunAllocationAllowedLocaleRule) Check(item *LegacyForecastRunAllocation) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is too long", item.Locale)}
	}
	return []string{}
}

type LegacyForecastRunAllocationUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyForecastRunAllocationRule = (*LegacyForecastRunAllocationUnitPriceRangeRule)(nil)

func (l *LegacyForecastRunAllocationUnitPriceRangeRule) Check(item *LegacyForecastRunAllocation) []string {
	value := item.UnitPrice
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LegacyForecastRunAllocationValidator runs every rule of a legacy forecast run allocation.
type LegacyForecastRunAllocationValidator struct {
	Rules []LegacyForecastRunAllocationRule
}

func (l *LegacyForecastRunAllocationValidator) Validate(item *LegacyForecastRunAllocation) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyForecastRunAllocationValidator) RequireValid(item *LegacyForecastRunAllocation) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyForecastRunAllocationValidator) ValidateAll(items []*LegacyForecastRunAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyForecastRunAllocationValidator() *LegacyForecastRunAllocationValidator {
	return &LegacyForecastRunAllocationValidator{
		Rules: []LegacyForecastRunAllocationRule{
			&LegacyForecastRunAllocationVisibleGuardRule{Limit: 5.5},
			&LegacyForecastRunAllocationRequiredLocaleRule{
				Message: "legacy forecast run allocation needs this field",
			},
			&LegacyForecastRunAllocationAllowedLocaleRule{Allowed: []string{"rolling", "default", "tiered"}},
			&LegacyForecastRunAllocationUnitPriceRangeRule{Min: 0.3, Max: 3488.2},
		},
	}
}

// LegacyForecastRunAllocationStore keeps legacy forecast run allocations by code.
type LegacyForecastRunAllocationStore interface {
	Find(code string) (*LegacyForecastRunAllocation, bool)
	Save(item *LegacyForecastRunAllocation)
	Remove(code string) bool
	List() []*LegacyForecastRunAllocation
}

// MemoryLegacyForecastRunAllocationStore keeps records in memory, in the order they were first saved.
type MemoryLegacyForecastRunAllocationStore struct {
	Items map[string]*LegacyForecastRunAllocation
	Order []string
}

var _ LegacyForecastRunAllocationStore = (*MemoryLegacyForecastRunAllocationStore)(nil)

func (m *MemoryLegacyForecastRunAllocationStore) Find(code string) (*LegacyForecastRunAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyForecastRunAllocationStore) Save(item *LegacyForecastRunAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyForecastRunAllocationStore) Remove(code string) bool {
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

func (m *MemoryLegacyForecastRunAllocationStore) List() []*LegacyForecastRunAllocation {
	out := []*LegacyForecastRunAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyForecastRunAllocationStore() LegacyForecastRunAllocationStore {
	return &MemoryLegacyForecastRunAllocationStore{
		Items: map[string]*LegacyForecastRunAllocation{},
		Order: []string{},
	}
}

// CachedLegacyForecastRunAllocationStore serves reads from a short-lived cache in front of another store.
type CachedLegacyForecastRunAllocationStore struct {
	Inner  LegacyForecastRunAllocationStore
	Cache  *cache.TTLCache[*LegacyForecastRunAllocation]
	Hits   int
	Misses int
}

var _ LegacyForecastRunAllocationStore = (*CachedLegacyForecastRunAllocationStore)(nil)

func (c *CachedLegacyForecastRunAllocationStore) Find(code string) (*LegacyForecastRunAllocation, bool) {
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

func (c *CachedLegacyForecastRunAllocationStore) Save(item *LegacyForecastRunAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyForecastRunAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyForecastRunAllocationStore) List() []*LegacyForecastRunAllocation {
	return c.Inner.List()
}

func NewCachedLegacyForecastRunAllocationStore(inner LegacyForecastRunAllocationStore, ttl int, clockValue clock.Clock) LegacyForecastRunAllocationStore {
	return &CachedLegacyForecastRunAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyForecastRunAllocation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyForecastRunAllocationQuery selects legacy forecast run allocations. Empty fields match all.
type LegacyForecastRunAllocationQuery struct {
	Locale     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (l *LegacyForecastRunAllocationQuery) Matches(item *LegacyForecastRunAllocation) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
		return false
	}
	if item.Minimum < l.MinMinimum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyForecastRunAllocationQuery) Apply(items []*LegacyForecastRunAllocation) []*LegacyForecastRunAllocation {
	matched := collections.Filter(items, func(candidate *LegacyForecastRunAllocation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyForecastRunAllocations(store LegacyForecastRunAllocationStore, query *LegacyForecastRunAllocationQuery) []*LegacyForecastRunAllocation {
	return query.Apply(store.List())
}

// LegacyForecastRunAllocationModifier is one step of the legacy forecast run allocation calculation.
type LegacyForecastRunAllocationModifier interface {
	Describe() string
	Adjust(item *LegacyForecastRunAllocation, value float64) float64
}

type LocaleLegacyForecastRunAllocationAdjuster struct {
	Factors map[string]float64
}

var _ LegacyForecastRunAllocationModifier = (*LocaleLegacyForecastRunAllocationAdjuster)(nil)

func (l *LocaleLegacyForecastRunAllocationAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleLegacyForecastRunAllocationAdjuster) Adjust(item *LegacyForecastRunAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLegacyForecastRunAllocationAdjuster struct {
	Percent float64
}

var _ LegacyForecastRunAllocationModifier = (*PercentLegacyForecastRunAllocationAdjuster)(nil)

func (p *PercentLegacyForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyForecastRunAllocationAdjuster) Adjust(item *LegacyForecastRunAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLegacyForecastRunAllocationAdjuster struct {
	Minimum float64
}

var _ LegacyForecastRunAllocationModifier = (*MinimumLegacyForecastRunAllocationAdjuster)(nil)

func (m *MinimumLegacyForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyForecastRunAllocationAdjuster) Adjust(item *LegacyForecastRunAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredLegacyForecastRunAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyForecastRunAllocationModifier = (*TieredLegacyForecastRunAllocationAdjuster)(nil)

func (tlfraa *TieredLegacyForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlfraa.Bounds))
}

func (tlfraa *TieredLegacyForecastRunAllocationAdjuster) Adjust(item *LegacyForecastRunAllocation, value float64) float64 {
	for index := range len(tlfraa.Bounds) {
		if value <= tlfraa.Bounds[index] && index < len(tlfraa.Rates) {
			return value * tlfraa.Rates[index]
		}
	}
	return value
}

type CapLegacyForecastRunAllocationAdjuster struct {
	Cap float64
}

var _ LegacyForecastRunAllocationModifier = (*CapLegacyForecastRunAllocationAdjuster)(nil)

func (c *CapLegacyForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyForecastRunAllocationAdjuster) Adjust(item *LegacyForecastRunAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type LegacyForecastRunAllocationLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ LegacyForecastRunAllocationModifier = (*LegacyForecastRunAllocationLeadTimeDaysOffsetAdjuster)(nil)

func (l *LegacyForecastRunAllocationLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", l.Weight)
}

func (l *LegacyForecastRunAllocationLeadTimeDaysOffsetAdjuster) Adjust(item *LegacyForecastRunAllocation, value float64) float64 {
	return value + float64(item.LeadTimeDays)*l.Weight
}

// LegacyForecastRunAllocationEngine runs the legacy forecast run allocation steps in order and keeps a trace
// of each.
type LegacyForecastRunAllocationEngine struct {
	Steps   []LegacyForecastRunAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyForecastRunAllocationEngine) Compute(item *LegacyForecastRunAllocation) float64 {
	current := item.EffectiveLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyForecastRunAllocationEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyForecastRunAllocationEngine) EvaluateAll(items []*LegacyForecastRunAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyForecastRunAllocationEngine() *LegacyForecastRunAllocationEngine {
	return &LegacyForecastRunAllocationEngine{
		Steps: []LegacyForecastRunAllocationModifier{
			&LocaleLegacyForecastRunAllocationAdjuster{
				Factors: map[string]float64{"north": 0.95, "east": 1.12, "south": 1.01},
			},
			&PercentLegacyForecastRunAllocationAdjuster{Percent: -17.6},
			&MinimumLegacyForecastRunAllocationAdjuster{Minimum: 18.1},
			&TieredLegacyForecastRunAllocationAdjuster{
				Bounds: []float64{7212.0, 7813.0},
				Rates:  []float64{0.98, 0.82},
			},
			&CapLegacyForecastRunAllocationAdjuster{Cap: 20600.0},
			&LegacyForecastRunAllocationLeadTimeDaysOffsetAdjuster{Weight: 0.66},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 17897.9,
	}
}

// LegacyForecastRunAllocationView how screens and exports show a legacy forecast run allocation.
type LegacyForecastRunAllocationView struct {
	Code          string
	Title         string
	MinimumText   string
	QuantityText  string
	UnitPriceText string
	BatchSize     string
	LeadTimeDays  string
	Budget        string
	Locale        string
	VisibleText   string
	PackSize      string
	StatusLabel   string
}

func ToLegacyForecastRunAllocationView(item *LegacyForecastRunAllocation) *LegacyForecastRunAllocationView {
	return &LegacyForecastRunAllocationView{
		Code:          item.Code,
		Title:         item.Title,
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		QuantityText:  strconv.Itoa(item.Quantity),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		BatchSize:     strconv.Itoa(item.BatchSize),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Locale:        item.Locale,
		VisibleText:   fmt.Sprintf("%v", item.Visible),
		PackSize:      strconv.Itoa(item.PackSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyForecastRunAllocationViews(items []*LegacyForecastRunAllocation) []*LegacyForecastRunAllocationView {
	views := []*LegacyForecastRunAllocationView{}
	for _, item := range items {
		views = append(views, ToLegacyForecastRunAllocationView(item))
	}
	return views
}

func SumLegacyForecastRunAllocationView(view *LegacyForecastRunAllocationView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedMinimum + float64(parsedQuantity) + parsedUnitPrice, nil
}

// LegacyForecastRunAllocationManager moves legacy forecast run allocations through their life cycle and keeps
// a journal of what it did.
type LegacyForecastRunAllocationManager struct {
	Store     LegacyForecastRunAllocationStore
	Validator *LegacyForecastRunAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyForecastRunAllocationEngine
}

func (l *LegacyForecastRunAllocationManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyForecastRunAllocationManager) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy forecast run allocation %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyForecastRunAllocationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LegacyForecastRunAllocationManager) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy forecast run allocation %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyForecastRunAllocationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LegacyForecastRunAllocationManager) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy forecast run allocation %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyForecastRunAllocationManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLegacyForecastRunAllocationManager(store LegacyForecastRunAllocationStore, clockValue clock.Clock) *LegacyForecastRunAllocationManager {
	return &LegacyForecastRunAllocationManager{
		Store:     store,
		Validator: DefaultLegacyForecastRunAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyForecastRunAllocationEngine(),
	}
}

func LegacyForecastRunAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyLegacyForecastRunAllocation names the band a legacy forecast run allocation score falls in.
func ClassifyLegacyForecastRunAllocation(score float64) string {
	if score < 13.5 {
		return "high"
	}
	if score < 33.8 {
		return "watch"
	}
	return "ok"
}

func LegacyForecastRunAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
