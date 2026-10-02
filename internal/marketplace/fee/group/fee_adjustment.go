package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeAdjustmentStatus where a fee adjustment is in its life cycle.
type FeeAdjustmentStatus string

const (
	FeeAdjustmentStatusIdle     FeeAdjustmentStatus = "idle"
	FeeAdjustmentStatusWarming  FeeAdjustmentStatus = "warming"
	FeeAdjustmentStatusReady    FeeAdjustmentStatus = "ready"
	FeeAdjustmentStatusDraining FeeAdjustmentStatus = "draining"
	FeeAdjustmentStatusStopped  FeeAdjustmentStatus = "stopped"
)

// FeeAdjustment is the record of a fee adjustment and its current status.
type FeeAdjustment struct {
	Code      string
	Name      string
	Currency  string
	Category  string
	UnitPrice float64
	ShelfCode string
	Status    FeeAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeAdjustment) IsTerminal() bool {
	switch f.Status {
	case FeeAdjustmentStatusStopped:
		return true
	}
	return false
}

func (f *FeeAdjustment) CanMoveTo(next FeeAdjustmentStatus) bool {
	switch f.Status {
	case FeeAdjustmentStatusIdle:
		return next == FeeAdjustmentStatusReady || next == FeeAdjustmentStatusStopped
	case FeeAdjustmentStatusWarming:
		switch next {
		case FeeAdjustmentStatusDraining:
			return true
		}
		return false
	case FeeAdjustmentStatusReady:
		return next == FeeAdjustmentStatusDraining || next == FeeAdjustmentStatusStopped
	case FeeAdjustmentStatusDraining:
		switch next {
		case FeeAdjustmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FeeAdjustment) MoveTo(next FeeAdjustmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee adjustment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeAdjustment) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FeeAdjustment) MeasuredValue() float64 {
	return f.UnitPrice
}

func (f *FeeAdjustment) Copy() *FeeAdjustment {
	return &FeeAdjustment{
		Code:      f.Code,
		Name:      f.Name,
		Currency:  f.Currency,
		Category:  f.Category,
		UnitPrice: f.UnitPrice,
		ShelfCode: f.ShelfCode,
		Status:    f.Status,
	}
}

func (f *FeeAdjustment) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewFeeAdjustment starts a fee adjustment in status idle.
func NewFeeAdjustment(code string, name string) *FeeAdjustment {
	return &FeeAdjustment{
		Code:      code,
		Name:      name,
		Currency:  "",
		Category:  "",
		UnitPrice: 0.0,
		ShelfCode: "",
		Status:    FeeAdjustmentStatusIdle,
	}
}

// FeeAdjustmentRule is a rule a fee adjustment must pass. Check returns its problems, or none.
type FeeAdjustmentRule interface {
	Check(item *FeeAdjustment) []string
}

type FeeAdjustmentUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FeeAdjustmentRule = (*FeeAdjustmentUnitPriceRangeRule)(nil)

func (f *FeeAdjustmentUnitPriceRangeRule) Check(item *FeeAdjustment) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, f.Max))
	}
	return problems
}

type FeeAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ FeeAdjustmentRule = (*FeeAdjustmentCodeLengthRule)(nil)

func (f *FeeAdjustmentCodeLengthRule) Check(item *FeeAdjustment) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeAdjustmentRequiredNameRule struct {
	Message string
}

var _ FeeAdjustmentRule = (*FeeAdjustmentRequiredNameRule)(nil)

func (f *FeeAdjustmentRequiredNameRule) Check(item *FeeAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeAdjustmentValidator runs every rule of a fee adjustment.
type FeeAdjustmentValidator struct {
	Rules []FeeAdjustmentRule
}

func (f *FeeAdjustmentValidator) Validate(item *FeeAdjustment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeAdjustmentValidator) RequireValid(item *FeeAdjustment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeAdjustmentValidator) ValidateAll(items []*FeeAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeAdjustmentValidator() *FeeAdjustmentValidator {
	return &FeeAdjustmentValidator{
		Rules: []FeeAdjustmentRule{
			&FeeAdjustmentUnitPriceRangeRule{Min: 6.3, Max: 677.9},
			&FeeAdjustmentCodeLengthRule{MaxLength: 255},
			&FeeAdjustmentRequiredNameRule{Message: "fee adjustment needs this field"},
		},
	}
}

// FeeAdjustmentStore keeps fee adjustments by code.
type FeeAdjustmentStore interface {
	Find(code string) (*FeeAdjustment, bool)
	Save(item *FeeAdjustment)
	Remove(code string) bool
	List() []*FeeAdjustment
}

// MemoryFeeAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryFeeAdjustmentStore struct {
	Items map[string]*FeeAdjustment
	Order []string
}

var _ FeeAdjustmentStore = (*MemoryFeeAdjustmentStore)(nil)

func (m *MemoryFeeAdjustmentStore) Find(code string) (*FeeAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeAdjustmentStore) Save(item *FeeAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryFeeAdjustmentStore) List() []*FeeAdjustment {
	out := []*FeeAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeAdjustmentStore() FeeAdjustmentStore {
	return &MemoryFeeAdjustmentStore{Items: map[string]*FeeAdjustment{}, Order: []string{}}
}

// CachedFeeAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedFeeAdjustmentStore struct {
	Inner  FeeAdjustmentStore
	Cache  *cache.TTLCache[*FeeAdjustment]
	Hits   int
	Misses int
}

var _ FeeAdjustmentStore = (*CachedFeeAdjustmentStore)(nil)

func (c *CachedFeeAdjustmentStore) Find(code string) (*FeeAdjustment, bool) {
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

func (c *CachedFeeAdjustmentStore) Save(item *FeeAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeAdjustmentStore) List() []*FeeAdjustment {
	return c.Inner.List()
}

func NewCachedFeeAdjustmentStore(inner FeeAdjustmentStore, ttl int, clockValue clock.Clock) FeeAdjustmentStore {
	return &CachedFeeAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeAdjustmentQuery selects fee adjustments. Empty fields match all.
type FeeAdjustmentQuery struct {
	Category     string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (f *FeeAdjustmentQuery) Matches(item *FeeAdjustment) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.UnitPrice < f.MinUnitPrice {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeAdjustmentQuery) Apply(items []*FeeAdjustment) []*FeeAdjustment {
	matched := collections.Filter(items, func(candidate *FeeAdjustment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeAdjustments(store FeeAdjustmentStore, query *FeeAdjustmentQuery) []*FeeAdjustment {
	return query.Apply(store.List())
}

// FeeAdjustmentAdjuster is one step of the fee adjustment calculation.
type FeeAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *FeeAdjustment, value float64) float64
}

type FeeAdjustmentUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ FeeAdjustmentAdjuster = (*FeeAdjustmentUnitPriceOffsetAdjuster)(nil)

func (f *FeeAdjustmentUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", f.Weight)
}

func (f *FeeAdjustmentUnitPriceOffsetAdjuster) Adjust(item *FeeAdjustment, value float64) float64 {
	return value + item.UnitPrice*f.Weight
}

type FlaggedFeeAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeAdjustmentAdjuster = (*FlaggedFeeAdjustmentAdjuster)(nil)

func (f *FlaggedFeeAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeAdjustmentAdjuster) Adjust(item *FeeAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredFeeAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeAdjustmentAdjuster = (*TieredFeeAdjustmentAdjuster)(nil)

func (tfaa *TieredFeeAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfaa.Bounds))
}

func (tfaa *TieredFeeAdjustmentAdjuster) Adjust(item *FeeAdjustment, value float64) float64 {
	for index := range len(tfaa.Bounds) {
		if value <= tfaa.Bounds[index] && index < len(tfaa.Rates) {
			return value * tfaa.Rates[index]
		}
	}
	return value
}

type CapFeeAdjustmentAdjuster struct {
	Cap float64
}

var _ FeeAdjustmentAdjuster = (*CapFeeAdjustmentAdjuster)(nil)

func (c *CapFeeAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeAdjustmentAdjuster) Adjust(item *FeeAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFeeAdjustmentAdjuster struct {
	Percent float64
}

var _ FeeAdjustmentAdjuster = (*PercentFeeAdjustmentAdjuster)(nil)

func (p *PercentFeeAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeAdjustmentAdjuster) Adjust(item *FeeAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FeeAdjustmentEngine runs the fee adjustment steps in order and keeps a trace of each.
type FeeAdjustmentEngine struct {
	Steps   []FeeAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeAdjustmentEngine) Price(item *FeeAdjustment) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeAdjustmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeAdjustmentEngine) EvaluateAll(items []*FeeAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFeeAdjustmentEngine(flagsValue *flags.Registry) *FeeAdjustmentEngine {
	return &FeeAdjustmentEngine{
		Steps: []FeeAdjustmentAdjuster{
			&FeeAdjustmentUnitPriceOffsetAdjuster{Weight: 0.79},
			&FlaggedFeeAdjustmentAdjuster{Flags: flagsValue, Flag: "fee-adjustment-fallback", Percent: 9.0},
			&TieredFeeAdjustmentAdjuster{
				Bounds: []float64{1940.0, 4801.0, 7692.0},
				Rates:  []float64{0.81, 0.91, 0.95},
			},
			&CapFeeAdjustmentAdjuster{Cap: 21269.0},
			&PercentFeeAdjustmentAdjuster{Percent: 9.1},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 87420.1,
	}
}

// FeeAdjustmentCoordinator moves fee adjustments through their life cycle and keeps a journal of what it did.
type FeeAdjustmentCoordinator struct {
	Store     FeeAdjustmentStore
	Validator *FeeAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeAdjustmentEngine
}

func (f *FeeAdjustmentCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeAdjustmentCoordinator) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee adjustment %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeAdjustmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *FeeAdjustmentCoordinator) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee adjustment %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeAdjustmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *FeeAdjustmentCoordinator) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee adjustment %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeAdjustmentCoordinator) Audit(cutoff int) int {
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

func NewFeeAdjustmentCoordinator(store FeeAdjustmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *FeeAdjustmentCoordinator {
	return &FeeAdjustmentCoordinator{
		Store:     store,
		Validator: DefaultFeeAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeAdjustmentEngine(flagsValue),
	}
}

func MergeFeeAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FeeAdjustmentBudgetFit counts how many amounts fit in a budget of 68731.0, in order.
func FeeAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68731.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FeeAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
