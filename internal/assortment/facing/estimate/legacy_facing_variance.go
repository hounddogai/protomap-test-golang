package estimate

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

// LegacyFacingVarianceStatus where a legacy facing variance is in its life cycle.
type LegacyFacingVarianceStatus string

const (
	LegacyFacingVarianceStatusIdle     LegacyFacingVarianceStatus = "idle"
	LegacyFacingVarianceStatusWarming  LegacyFacingVarianceStatus = "warming"
	LegacyFacingVarianceStatusReady    LegacyFacingVarianceStatus = "ready"
	LegacyFacingVarianceStatusDraining LegacyFacingVarianceStatus = "draining"
	LegacyFacingVarianceStatusStopped  LegacyFacingVarianceStatus = "stopped"
)

// LegacyFacingVariance is one legacy facing variance, with what the planners need to act on it.
type LegacyFacingVariance struct {
	Code       string
	Label      string
	Version    int
	FloorValue float64
	Visible    bool
	Ratio      float64
	Status     LegacyFacingVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyFacingVariance) IsTerminal() bool {
	switch l.Status {
	case LegacyFacingVarianceStatusStopped:
		return true
	}
	return false
}

func (l *LegacyFacingVariance) CanMoveTo(next LegacyFacingVarianceStatus) bool {
	switch l.Status {
	case LegacyFacingVarianceStatusIdle:
		switch next {
		case LegacyFacingVarianceStatusDraining:
			return true
		}
		return false
	case LegacyFacingVarianceStatusWarming:
		switch next {
		case LegacyFacingVarianceStatusReady, LegacyFacingVarianceStatusDraining:
			return true
		}
		return false
	case LegacyFacingVarianceStatusReady:
		return next == LegacyFacingVarianceStatusDraining
	case LegacyFacingVarianceStatusDraining:
		return next == LegacyFacingVarianceStatusStopped
	}
	return false
}

func (l *LegacyFacingVariance) MoveTo(next LegacyFacingVarianceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy facing variance %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *LegacyFacingVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "legacy facing variance", l.Code)
}

func (l *LegacyFacingVariance) WeightedLoad() float64 {
	return math.Round((l.Ratio+l.FloorValue)*100) / 100
}

func (l *LegacyFacingVariance) Copy() *LegacyFacingVariance {
	return &LegacyFacingVariance{
		Code:       l.Code,
		Label:      l.Label,
		Version:    l.Version,
		FloorValue: l.FloorValue,
		Visible:    l.Visible,
		Ratio:      l.Ratio,
		Status:     l.Status,
	}
}

func (l *LegacyFacingVariance) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLegacyFacingVariance starts a legacy facing variance in status idle.
func NewLegacyFacingVariance(code string, label string) *LegacyFacingVariance {
	return &LegacyFacingVariance{
		Code:       code,
		Label:      label,
		Version:    0,
		FloorValue: 0.0,
		Visible:    false,
		Ratio:      0.0,
		Status:     LegacyFacingVarianceStatusIdle,
	}
}

// LegacyFacingVarianceRule is a rule a legacy facing variance must pass. Check returns its problems, or none.
type LegacyFacingVarianceRule interface {
	Check(item *LegacyFacingVariance) []string
}

type LegacyFacingVarianceFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyFacingVarianceRule = (*LegacyFacingVarianceFloorValueRangeRule)(nil)

func (l *LegacyFacingVarianceFloorValueRangeRule) Check(item *LegacyFacingVariance) []string {
	value := item.FloorValue
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyFacingVarianceCodeLengthRule struct {
	MaxLength int
}

var _ LegacyFacingVarianceRule = (*LegacyFacingVarianceCodeLengthRule)(nil)

func (l *LegacyFacingVarianceCodeLengthRule) Check(item *LegacyFacingVariance) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyFacingVarianceRequiredCodeRule struct {
	Message string
}

var _ LegacyFacingVarianceRule = (*LegacyFacingVarianceRequiredCodeRule)(nil)

func (l *LegacyFacingVarianceRequiredCodeRule) Check(item *LegacyFacingVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyFacingVarianceValidator runs every rule of a legacy facing variance.
type LegacyFacingVarianceValidator struct {
	Rules []LegacyFacingVarianceRule
}

func (l *LegacyFacingVarianceValidator) Validate(item *LegacyFacingVariance) []string {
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

func (l *LegacyFacingVarianceValidator) RequireValid(item *LegacyFacingVariance) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyFacingVarianceValidator) ValidateAll(items []*LegacyFacingVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyFacingVarianceValidator() *LegacyFacingVarianceValidator {
	return &LegacyFacingVarianceValidator{
		Rules: []LegacyFacingVarianceRule{
			&LegacyFacingVarianceFloorValueRangeRule{Min: 0.3, Max: 2800.1},
			&LegacyFacingVarianceCodeLengthRule{MaxLength: 80},
			&LegacyFacingVarianceRequiredCodeRule{Message: "legacy facing variance needs a value"},
		},
	}
}

// LegacyFacingVarianceStore keeps legacy facing variances by code.
type LegacyFacingVarianceStore interface {
	Find(code string) (*LegacyFacingVariance, bool)
	Save(item *LegacyFacingVariance)
	Remove(code string) bool
	List() []*LegacyFacingVariance
}

// MemoryLegacyFacingVarianceStore keeps records in memory, in the order they were first saved.
type MemoryLegacyFacingVarianceStore struct {
	Items map[string]*LegacyFacingVariance
	Order []string
}

var _ LegacyFacingVarianceStore = (*MemoryLegacyFacingVarianceStore)(nil)

func (m *MemoryLegacyFacingVarianceStore) Find(code string) (*LegacyFacingVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyFacingVarianceStore) Save(item *LegacyFacingVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyFacingVarianceStore) Remove(code string) bool {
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

func (m *MemoryLegacyFacingVarianceStore) List() []*LegacyFacingVariance {
	out := []*LegacyFacingVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyFacingVarianceStore() LegacyFacingVarianceStore {
	return &MemoryLegacyFacingVarianceStore{Items: map[string]*LegacyFacingVariance{}, Order: []string{}}
}

// CachedLegacyFacingVarianceStore serves reads from a short-lived cache in front of another store.
type CachedLegacyFacingVarianceStore struct {
	Inner  LegacyFacingVarianceStore
	Cache  *cache.TTLCache[*LegacyFacingVariance]
	Hits   int
	Misses int
}

var _ LegacyFacingVarianceStore = (*CachedLegacyFacingVarianceStore)(nil)

func (c *CachedLegacyFacingVarianceStore) Find(code string) (*LegacyFacingVariance, bool) {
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

func (c *CachedLegacyFacingVarianceStore) Save(item *LegacyFacingVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyFacingVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyFacingVarianceStore) List() []*LegacyFacingVariance {
	return c.Inner.List()
}

func NewCachedLegacyFacingVarianceStore(inner LegacyFacingVarianceStore, ttl int, clockValue clock.Clock) LegacyFacingVarianceStore {
	return &CachedLegacyFacingVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyFacingVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyFacingVarianceQuery selects legacy facing variances. Empty fields match all.
type LegacyFacingVarianceQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (l *LegacyFacingVarianceQuery) Matches(item *LegacyFacingVariance) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Ratio < l.MinRatio {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyFacingVarianceQuery) Apply(items []*LegacyFacingVariance) []*LegacyFacingVariance {
	matched := collections.Filter(items, func(candidate *LegacyFacingVariance) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyFacingVariances(store LegacyFacingVarianceStore, query *LegacyFacingVarianceQuery) []*LegacyFacingVariance {
	return query.Apply(store.List())
}

// LegacyFacingVarianceFactor is one step of the legacy facing variance calculation.
type LegacyFacingVarianceFactor interface {
	Describe() string
	Adjust(item *LegacyFacingVariance, value float64) float64
}

type TieredLegacyFacingVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyFacingVarianceFactor = (*TieredLegacyFacingVarianceAdjuster)(nil)

func (tlfva *TieredLegacyFacingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlfva.Bounds))
}

func (tlfva *TieredLegacyFacingVarianceAdjuster) Adjust(item *LegacyFacingVariance, value float64) float64 {
	for index := range len(tlfva.Bounds) {
		if value <= tlfva.Bounds[index] && index < len(tlfva.Rates) {
			return value * tlfva.Rates[index]
		}
	}
	return value
}

type RoundingLegacyFacingVarianceAdjuster struct {
	Step float64
}

var _ LegacyFacingVarianceFactor = (*RoundingLegacyFacingVarianceAdjuster)(nil)

func (r *RoundingLegacyFacingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyFacingVarianceAdjuster) Adjust(item *LegacyFacingVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLegacyFacingVarianceAdjuster struct {
	Percent float64
}

var _ LegacyFacingVarianceFactor = (*PercentLegacyFacingVarianceAdjuster)(nil)

func (p *PercentLegacyFacingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyFacingVarianceAdjuster) Adjust(item *LegacyFacingVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelLegacyFacingVarianceAdjuster struct {
	Factors map[string]float64
}

var _ LegacyFacingVarianceFactor = (*LabelLegacyFacingVarianceAdjuster)(nil)

func (l *LabelLegacyFacingVarianceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLegacyFacingVarianceAdjuster) Adjust(item *LegacyFacingVariance, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type LegacyFacingVarianceVersionOffsetAdjuster struct {
	Weight float64
}

var _ LegacyFacingVarianceFactor = (*LegacyFacingVarianceVersionOffsetAdjuster)(nil)

func (l *LegacyFacingVarianceVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", l.Weight)
}

func (l *LegacyFacingVarianceVersionOffsetAdjuster) Adjust(item *LegacyFacingVariance, value float64) float64 {
	return value + float64(item.Version)*l.Weight
}

// LegacyFacingVarianceEngine runs the legacy facing variance steps in order and keeps a trace of each.
type LegacyFacingVarianceEngine struct {
	Steps   []LegacyFacingVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyFacingVarianceEngine) Evaluate(item *LegacyFacingVariance) float64 {
	current := item.WeightedLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacyFacingVarianceEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyFacingVarianceEngine) EvaluateAll(items []*LegacyFacingVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLegacyFacingVarianceEngine() *LegacyFacingVarianceEngine {
	return &LegacyFacingVarianceEngine{
		Steps: []LegacyFacingVarianceFactor{
			&TieredLegacyFacingVarianceAdjuster{Bounds: []float64{4090.0, 4141.0}, Rates: []float64{1.04, 1.07}},
			&RoundingLegacyFacingVarianceAdjuster{Step: 0.05},
			&PercentLegacyFacingVarianceAdjuster{Percent: -24.9},
			&LabelLegacyFacingVarianceAdjuster{Factors: map[string]float64{"central": 1.28, "north": 0.72}},
			&LegacyFacingVarianceVersionOffsetAdjuster{Weight: 1.43},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 3069.5,
	}
}

// LegacyFacingVarianceView how screens and exports show a legacy facing variance.
type LegacyFacingVarianceView struct {
	Code        string
	LabelText   string
	Version     string
	FloorValue  string
	Visible     string
	RatioText   string
	StatusLabel string
}

func ToLegacyFacingVarianceView(item *LegacyFacingVariance) *LegacyFacingVarianceView {
	return &LegacyFacingVarianceView{
		Code:        item.Code,
		LabelText:   item.Label,
		Version:     strconv.Itoa(item.Version),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Visible:     fmt.Sprintf("%v", item.Visible),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyFacingVarianceViews(items []*LegacyFacingVariance) []*LegacyFacingVarianceView {
	views := []*LegacyFacingVarianceView{}
	for _, item := range items {
		views = append(views, ToLegacyFacingVarianceView(item))
	}
	return views
}

func SumLegacyFacingVarianceView(view *LegacyFacingVarianceView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedVersion) + parsedFloorValue + parsedRatio, nil
}

// LegacyFacingVarianceCoordinator moves legacy facing variances through their life cycle and keeps a journal
// of what it did.
type LegacyFacingVarianceCoordinator struct {
	Store     LegacyFacingVarianceStore
	Validator *LegacyFacingVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyFacingVarianceEngine
}

func (l *LegacyFacingVarianceCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyFacingVarianceCoordinator) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy facing variance %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyFacingVarianceStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LegacyFacingVarianceCoordinator) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy facing variance %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyFacingVarianceStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LegacyFacingVarianceCoordinator) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy facing variance %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyFacingVarianceCoordinator) Sweep(cutoff int) int {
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

func NewLegacyFacingVarianceCoordinator(store LegacyFacingVarianceStore, clockValue clock.Clock) *LegacyFacingVarianceCoordinator {
	return &LegacyFacingVarianceCoordinator{
		Store:     store,
		Validator: DefaultLegacyFacingVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyFacingVarianceEngine(),
	}
}

// NormalizeLegacyFacingVarianceCode puts a legacy facing variance code in its canonical LFV- form.
func NormalizeLegacyFacingVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LFV-") {
		return clean
	}
	return fmt.Sprintf("LFV-%v", strings.ReplaceAll(clean, " ", "-"))
}

// LegacyFacingVarianceBudgetFit counts how many amounts fit in a budget of 7094.0, in order.
func LegacyFacingVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7094.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
