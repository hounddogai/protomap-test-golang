package snapshot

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

// PriceLadderScheduleStatus where a price ladder schedule is in its life cycle.
type PriceLadderScheduleStatus string

const (
	PriceLadderScheduleStatusIdle     PriceLadderScheduleStatus = "idle"
	PriceLadderScheduleStatusWarming  PriceLadderScheduleStatus = "warming"
	PriceLadderScheduleStatusReady    PriceLadderScheduleStatus = "ready"
	PriceLadderScheduleStatusDraining PriceLadderScheduleStatus = "draining"
	PriceLadderScheduleStatusStopped  PriceLadderScheduleStatus = "stopped"
)

// PriceLadderSchedule is a price ladder schedule as the price ladder team keeps it.
type PriceLadderSchedule struct {
	Code         string
	Name         string
	SKU          string
	Category     string
	Sequence     int
	Discount     float64
	DiscountRate float64
	ContactEmail string
	ShelfCode    string
	Description  string
	VendorID     string
	Status       PriceLadderScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderSchedule) IsTerminal() bool {
	switch p.Status {
	case PriceLadderScheduleStatusStopped:
		return true
	}
	return false
}

func (p *PriceLadderSchedule) CanMoveTo(next PriceLadderScheduleStatus) bool {
	switch p.Status {
	case PriceLadderScheduleStatusIdle:
		return next == PriceLadderScheduleStatusStopped
	case PriceLadderScheduleStatusWarming:
		return next == PriceLadderScheduleStatusReady || next == PriceLadderScheduleStatusDraining
	case PriceLadderScheduleStatusReady:
		return next == PriceLadderScheduleStatusDraining || next == PriceLadderScheduleStatusStopped
	case PriceLadderScheduleStatusDraining:
		return next == PriceLadderScheduleStatusStopped
	}
	return false
}

func (p *PriceLadderSchedule) MoveTo(next PriceLadderScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderSchedule) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PriceLadderSchedule) WeightedVolume() float64 {
	return math.Round((p.DiscountRate-float64(p.Sequence))*100) / 100
}

func (p *PriceLadderSchedule) Copy() *PriceLadderSchedule {
	return &PriceLadderSchedule{
		Code:         p.Code,
		Name:         p.Name,
		SKU:          p.SKU,
		Category:     p.Category,
		Sequence:     p.Sequence,
		Discount:     p.Discount,
		DiscountRate: p.DiscountRate,
		ContactEmail: p.ContactEmail,
		ShelfCode:    p.ShelfCode,
		Description:  p.Description,
		VendorID:     p.VendorID,
		Status:       p.Status,
	}
}

func (p *PriceLadderSchedule) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPriceLadderSchedule starts a price ladder schedule in status idle.
func NewPriceLadderSchedule(code string, name string) *PriceLadderSchedule {
	return &PriceLadderSchedule{
		Code:         code,
		Name:         name,
		SKU:          "",
		Category:     "",
		Sequence:     0,
		Discount:     0.0,
		DiscountRate: 0.0,
		ContactEmail: "",
		ShelfCode:    "",
		Description:  "",
		VendorID:     "",
		Status:       PriceLadderScheduleStatusIdle,
	}
}

// PriceLadderScheduleRule is a rule a price ladder schedule must pass. Check returns its problems, or none.
type PriceLadderScheduleRule interface {
	Check(item *PriceLadderSchedule) []string
}

type PriceLadderScheduleDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderScheduleRule = (*PriceLadderScheduleDiscountRateRangeRule)(nil)

func (p *PriceLadderScheduleDiscountRateRangeRule) Check(item *PriceLadderSchedule) []string {
	value := item.DiscountRate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceLadderScheduleRequiredSKURule struct {
	Message string
}

var _ PriceLadderScheduleRule = (*PriceLadderScheduleRequiredSKURule)(nil)

func (p *PriceLadderScheduleRequiredSKURule) Check(item *PriceLadderSchedule) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderScheduleSKULengthRule struct {
	MaxLength int
}

var _ PriceLadderScheduleRule = (*PriceLadderScheduleSKULengthRule)(nil)

func (p *PriceLadderScheduleSKULengthRule) Check(item *PriceLadderSchedule) []string {
	size := len(item.SKU)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderScheduleCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderScheduleRule = (*PriceLadderScheduleCodeLengthRule)(nil)

func (p *PriceLadderScheduleCodeLengthRule) Check(item *PriceLadderSchedule) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderScheduleRequiredNameRule struct {
	Message string
}

var _ PriceLadderScheduleRule = (*PriceLadderScheduleRequiredNameRule)(nil)

func (p *PriceLadderScheduleRequiredNameRule) Check(item *PriceLadderSchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceLadderScheduleValidator runs every rule of a price ladder schedule.
type PriceLadderScheduleValidator struct {
	Rules []PriceLadderScheduleRule
}

func (p *PriceLadderScheduleValidator) Validate(item *PriceLadderSchedule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderScheduleValidator) RequireValid(item *PriceLadderSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderScheduleValidator) ValidateAll(items []*PriceLadderSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderScheduleValidator() *PriceLadderScheduleValidator {
	return &PriceLadderScheduleValidator{
		Rules: []PriceLadderScheduleRule{
			&PriceLadderScheduleDiscountRateRangeRule{Min: 6.8, Max: 3587.7},
			&PriceLadderScheduleRequiredSKURule{Message: "price ladder schedule needs this field"},
			&PriceLadderScheduleSKULengthRule{MaxLength: 255},
			&PriceLadderScheduleCodeLengthRule{MaxLength: 255},
			&PriceLadderScheduleRequiredNameRule{Message: "price ladder schedule needs an entry"},
		},
	}
}

// PriceLadderScheduleStore keeps price ladder schedules by code.
type PriceLadderScheduleStore interface {
	Find(code string) (*PriceLadderSchedule, bool)
	Save(item *PriceLadderSchedule)
	Remove(code string) bool
	List() []*PriceLadderSchedule
}

// MemoryPriceLadderScheduleStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderScheduleStore struct {
	Items map[string]*PriceLadderSchedule
	Order []string
}

var _ PriceLadderScheduleStore = (*MemoryPriceLadderScheduleStore)(nil)

func (m *MemoryPriceLadderScheduleStore) Find(code string) (*PriceLadderSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderScheduleStore) Save(item *PriceLadderSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderScheduleStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderScheduleStore) List() []*PriceLadderSchedule {
	out := []*PriceLadderSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderScheduleStore() PriceLadderScheduleStore {
	return &MemoryPriceLadderScheduleStore{Items: map[string]*PriceLadderSchedule{}, Order: []string{}}
}

// CachedPriceLadderScheduleStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderScheduleStore struct {
	Inner  PriceLadderScheduleStore
	Cache  *cache.TTLCache[*PriceLadderSchedule]
	Hits   int
	Misses int
}

var _ PriceLadderScheduleStore = (*CachedPriceLadderScheduleStore)(nil)

func (c *CachedPriceLadderScheduleStore) Find(code string) (*PriceLadderSchedule, bool) {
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

func (c *CachedPriceLadderScheduleStore) Save(item *PriceLadderSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderScheduleStore) List() []*PriceLadderSchedule {
	return c.Inner.List()
}

func NewCachedPriceLadderScheduleStore(inner PriceLadderScheduleStore, ttl int, clockValue clock.Clock) PriceLadderScheduleStore {
	return &CachedPriceLadderScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderScheduleQuery selects price ladder schedules. Empty fields match all.
type PriceLadderScheduleQuery struct {
	Category        string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (p *PriceLadderScheduleQuery) Matches(item *PriceLadderSchedule) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.DiscountRate < p.MinDiscountRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderScheduleQuery) Apply(items []*PriceLadderSchedule) []*PriceLadderSchedule {
	matched := collections.Filter(items, func(candidate *PriceLadderSchedule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderSchedules(store PriceLadderScheduleStore, query *PriceLadderScheduleQuery) []*PriceLadderSchedule {
	return query.Apply(store.List())
}

// PriceLadderScheduleStep is one step of the price ladder schedule calculation.
type PriceLadderScheduleStep interface {
	Describe() string
	Adjust(item *PriceLadderSchedule, value float64) float64
}

type RoundingPriceLadderScheduleAdjuster struct {
	Step float64
}

var _ PriceLadderScheduleStep = (*RoundingPriceLadderScheduleAdjuster)(nil)

func (r *RoundingPriceLadderScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderScheduleAdjuster) Adjust(item *PriceLadderSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PriceLadderScheduleSequenceOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderScheduleStep = (*PriceLadderScheduleSequenceOffsetAdjuster)(nil)

func (p *PriceLadderScheduleSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", p.Weight)
}

func (p *PriceLadderScheduleSequenceOffsetAdjuster) Adjust(item *PriceLadderSchedule, value float64) float64 {
	return value + float64(item.Sequence)*p.Weight
}

type PercentPriceLadderScheduleAdjuster struct {
	Percent float64
}

var _ PriceLadderScheduleStep = (*PercentPriceLadderScheduleAdjuster)(nil)

func (p *PercentPriceLadderScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderScheduleAdjuster) Adjust(item *PriceLadderSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPriceLadderScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderScheduleStep = (*TieredPriceLadderScheduleAdjuster)(nil)

func (tplsa *TieredPriceLadderScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplsa.Bounds))
}

func (tplsa *TieredPriceLadderScheduleAdjuster) Adjust(item *PriceLadderSchedule, value float64) float64 {
	for index := range len(tplsa.Bounds) {
		if value <= tplsa.Bounds[index] && index < len(tplsa.Rates) {
			return value * tplsa.Rates[index]
		}
	}
	return value
}

type FlaggedPriceLadderScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderScheduleStep = (*FlaggedPriceLadderScheduleAdjuster)(nil)

func (f *FlaggedPriceLadderScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderScheduleAdjuster) Adjust(item *PriceLadderSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPriceLadderScheduleAdjuster struct {
	Minimum float64
}

var _ PriceLadderScheduleStep = (*MinimumPriceLadderScheduleAdjuster)(nil)

func (m *MinimumPriceLadderScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderScheduleAdjuster) Adjust(item *PriceLadderSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PriceLadderScheduleEngine runs the price ladder schedule steps in order and keeps a trace of each.
type PriceLadderScheduleEngine struct {
	Steps   []PriceLadderScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderScheduleEngine) Run(item *PriceLadderSchedule) float64 {
	current := item.WeightedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceLadderScheduleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderScheduleEngine) EvaluateAll(items []*PriceLadderSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceLadderScheduleEngine(flagsValue *flags.Registry) *PriceLadderScheduleEngine {
	return &PriceLadderScheduleEngine{
		Steps: []PriceLadderScheduleStep{
			&RoundingPriceLadderScheduleAdjuster{Step: 0.1},
			&PriceLadderScheduleSequenceOffsetAdjuster{Weight: 0.36},
			&PercentPriceLadderScheduleAdjuster{Percent: -19.2},
			&TieredPriceLadderScheduleAdjuster{Bounds: []float64{652.0, 3784.0}, Rates: []float64{1.11, 1.2}},
			&FlaggedPriceLadderScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-schedule-manual",
				Percent: -4.8,
			},
			&MinimumPriceLadderScheduleAdjuster{Minimum: 23.5},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 35566.9,
	}
}

// PriceLadderScheduleManager moves price ladder schedules through their life cycle and keeps a journal of
// what it did.
type PriceLadderScheduleManager struct {
	Store     PriceLadderScheduleStore
	Validator *PriceLadderScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceLadderScheduleEngine
}

func (p *PriceLadderScheduleManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderScheduleManager) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder schedule %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderScheduleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PriceLadderScheduleManager) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder schedule %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderScheduleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PriceLadderScheduleManager) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price ladder schedule %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceLadderScheduleManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPriceLadderScheduleManager(store PriceLadderScheduleStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceLadderScheduleManager {
	return &PriceLadderScheduleManager{
		Store:     store,
		Validator: DefaultPriceLadderScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceLadderScheduleEngine(flagsValue),
	}
}

// PriceLadderScheduleBudgetFit counts how many amounts fit in a budget of 73612.0, in order.
func PriceLadderScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 73612.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPriceLadderSchedule names the band a price ladder schedule score falls in.
func ClassifyPriceLadderSchedule(score float64) string {
	if score < 47.5 {
		return "ok"
	}
	if score < 49.2 {
		return "elevated"
	}
	if score < 87.8 {
		return "medium"
	}
	if score < 99.5 {
		return "critical"
	}
	return "low"
}
