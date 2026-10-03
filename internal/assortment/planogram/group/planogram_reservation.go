package group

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

// PlanogramReservationStatus where a planogram reservation is in its life cycle.
type PlanogramReservationStatus string

const (
	PlanogramReservationStatusDraft     PlanogramReservationStatus = "draft"
	PlanogramReservationStatusPending   PlanogramReservationStatus = "pending"
	PlanogramReservationStatusActive    PlanogramReservationStatus = "active"
	PlanogramReservationStatusSuspended PlanogramReservationStatus = "suspended"
	PlanogramReservationStatusClosed    PlanogramReservationStatus = "closed"
)

// PlanogramReservation is a planogram reservation. Its code is unique within a tenant.
type PlanogramReservation struct {
	Code       string
	Name       string
	BasketSize int
	WindowDays int
	Margin     float64
	Quantity   int
	VendorID   string
	Status     PlanogramReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramReservation) IsTerminal() bool {
	switch p.Status {
	case PlanogramReservationStatusClosed:
		return true
	}
	return false
}

func (p *PlanogramReservation) CanMoveTo(next PlanogramReservationStatus) bool {
	switch p.Status {
	case PlanogramReservationStatusDraft:
		switch next {
		case PlanogramReservationStatusSuspended:
			return true
		}
		return false
	case PlanogramReservationStatusPending:
		switch next {
		case PlanogramReservationStatusActive, PlanogramReservationStatusSuspended:
			return true
		}
		return false
	case PlanogramReservationStatusActive:
		return next == PlanogramReservationStatusSuspended || next == PlanogramReservationStatusClosed
	case PlanogramReservationStatusSuspended:
		switch next {
		case PlanogramReservationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramReservation) MoveTo(next PlanogramReservationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram reservation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramReservation) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PlanogramReservation) ProjectedLoad() float64 {
	return math.Round((float64(p.WindowDays)-p.Margin)*100) / 100
}

func (p *PlanogramReservation) Copy() *PlanogramReservation {
	return &PlanogramReservation{
		Code:       p.Code,
		Name:       p.Name,
		BasketSize: p.BasketSize,
		WindowDays: p.WindowDays,
		Margin:     p.Margin,
		Quantity:   p.Quantity,
		VendorID:   p.VendorID,
		Status:     p.Status,
	}
}

func (p *PlanogramReservation) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPlanogramReservation starts a planogram reservation in status draft.
func NewPlanogramReservation(code string, name string) *PlanogramReservation {
	return &PlanogramReservation{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		WindowDays: 0,
		Margin:     0.0,
		Quantity:   0,
		VendorID:   "",
		Status:     PlanogramReservationStatusDraft,
	}
}

// PlanogramReservationRule is a rule a planogram reservation must pass. Check returns its problems, or none.
type PlanogramReservationRule interface {
	Check(item *PlanogramReservation) []string
}

type PlanogramReservationRequiredNameRule struct {
	Message string
}

var _ PlanogramReservationRule = (*PlanogramReservationRequiredNameRule)(nil)

func (p *PlanogramReservationRequiredNameRule) Check(item *PlanogramReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramReservationWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ PlanogramReservationRule = (*PlanogramReservationWindowDaysRangeRule)(nil)

func (p *PlanogramReservationWindowDaysRangeRule) Check(item *PlanogramReservation) []string {
	value := item.WindowDays
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramReservationRequiredCodeRule struct {
	Message string
}

var _ PlanogramReservationRule = (*PlanogramReservationRequiredCodeRule)(nil)

func (p *PlanogramReservationRequiredCodeRule) Check(item *PlanogramReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramReservationRequiredVendorIDRule struct {
	Message string
}

var _ PlanogramReservationRule = (*PlanogramReservationRequiredVendorIDRule)(nil)

func (p *PlanogramReservationRequiredVendorIDRule) Check(item *PlanogramReservation) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramReservationCodePrefixRule struct {
	Prefix string
}

var _ PlanogramReservationRule = (*PlanogramReservationCodePrefixRule)(nil)

func (p *PlanogramReservationCodePrefixRule) Check(item *PlanogramReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PlanogramReservationValidator runs every rule of a planogram reservation.
type PlanogramReservationValidator struct {
	Rules []PlanogramReservationRule
}

func (p *PlanogramReservationValidator) Validate(item *PlanogramReservation) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PlanogramReservationValidator) RequireValid(item *PlanogramReservation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramReservationValidator) ValidateAll(items []*PlanogramReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramReservationValidator() *PlanogramReservationValidator {
	return &PlanogramReservationValidator{
		Rules: []PlanogramReservationRule{
			&PlanogramReservationRequiredNameRule{Message: "planogram reservation needs this field"},
			&PlanogramReservationWindowDaysRangeRule{Min: 80, Max: 120},
			&PlanogramReservationRequiredCodeRule{Message: "planogram reservation needs an entry"},
			&PlanogramReservationRequiredVendorIDRule{Message: "planogram reservation needs an entry"},
			&PlanogramReservationCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// PlanogramReservationStore keeps planogram reservations by code.
type PlanogramReservationStore interface {
	Find(code string) (*PlanogramReservation, bool)
	Save(item *PlanogramReservation)
	Remove(code string) bool
	List() []*PlanogramReservation
}

// MemoryPlanogramReservationStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramReservationStore struct {
	Items map[string]*PlanogramReservation
	Order []string
}

var _ PlanogramReservationStore = (*MemoryPlanogramReservationStore)(nil)

func (m *MemoryPlanogramReservationStore) Find(code string) (*PlanogramReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramReservationStore) Save(item *PlanogramReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramReservationStore) Remove(code string) bool {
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

func (m *MemoryPlanogramReservationStore) List() []*PlanogramReservation {
	out := []*PlanogramReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramReservationStore() PlanogramReservationStore {
	return &MemoryPlanogramReservationStore{Items: map[string]*PlanogramReservation{}, Order: []string{}}
}

// CachedPlanogramReservationStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramReservationStore struct {
	Inner  PlanogramReservationStore
	Cache  *cache.TTLCache[*PlanogramReservation]
	Hits   int
	Misses int
}

var _ PlanogramReservationStore = (*CachedPlanogramReservationStore)(nil)

func (c *CachedPlanogramReservationStore) Find(code string) (*PlanogramReservation, bool) {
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

func (c *CachedPlanogramReservationStore) Save(item *PlanogramReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramReservationStore) List() []*PlanogramReservation {
	return c.Inner.List()
}

func NewCachedPlanogramReservationStore(inner PlanogramReservationStore, ttl int, clockValue clock.Clock) PlanogramReservationStore {
	return &CachedPlanogramReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramReservationQuery selects planogram reservations. Empty fields match all.
type PlanogramReservationQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PlanogramReservationQuery) Matches(item *PlanogramReservation) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Margin < p.MinMargin {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramReservationQuery) Apply(items []*PlanogramReservation) []*PlanogramReservation {
	matched := collections.Filter(items, func(candidate *PlanogramReservation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramReservations(store PlanogramReservationStore, query *PlanogramReservationQuery) []*PlanogramReservation {
	return query.Apply(store.List())
}

// PlanogramReservationModifier is one step of the planogram reservation calculation.
type PlanogramReservationModifier interface {
	Describe() string
	Adjust(item *PlanogramReservation, value float64) float64
}

type PercentPlanogramReservationAdjuster struct {
	Percent float64
}

var _ PlanogramReservationModifier = (*PercentPlanogramReservationAdjuster)(nil)

func (p *PercentPlanogramReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramReservationAdjuster) Adjust(item *PlanogramReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPlanogramReservationAdjuster struct {
	Step float64
}

var _ PlanogramReservationModifier = (*RoundingPlanogramReservationAdjuster)(nil)

func (r *RoundingPlanogramReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramReservationAdjuster) Adjust(item *PlanogramReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NamePlanogramReservationAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramReservationModifier = (*NamePlanogramReservationAdjuster)(nil)

func (n *NamePlanogramReservationAdjuster) Describe() string {
	return "by name"
}

func (n *NamePlanogramReservationAdjuster) Adjust(item *PlanogramReservation, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPlanogramReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramReservationModifier = (*TieredPlanogramReservationAdjuster)(nil)

func (tpra *TieredPlanogramReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpra.Bounds))
}

func (tpra *TieredPlanogramReservationAdjuster) Adjust(item *PlanogramReservation, value float64) float64 {
	for index := range len(tpra.Bounds) {
		if value <= tpra.Bounds[index] && index < len(tpra.Rates) {
			return value * tpra.Rates[index]
		}
	}
	return value
}

type MinimumPlanogramReservationAdjuster struct {
	Minimum float64
}

var _ PlanogramReservationModifier = (*MinimumPlanogramReservationAdjuster)(nil)

func (m *MinimumPlanogramReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramReservationAdjuster) Adjust(item *PlanogramReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PlanogramReservationEngine runs the planogram reservation steps in order and keeps a trace of each.
type PlanogramReservationEngine struct {
	Steps   []PlanogramReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramReservationEngine) Price(item *PlanogramReservation) float64 {
	current := item.ProjectedLoad()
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

func (p *PlanogramReservationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramReservationEngine) EvaluateAll(items []*PlanogramReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPlanogramReservationEngine() *PlanogramReservationEngine {
	return &PlanogramReservationEngine{
		Steps: []PlanogramReservationModifier{
			&PercentPlanogramReservationAdjuster{Percent: -21.2},
			&RoundingPlanogramReservationAdjuster{Step: 5.0},
			&NamePlanogramReservationAdjuster{
				Factors: map[string]float64{"north": 1.37, "retail": 0.97, "east": 1.28},
			},
			&TieredPlanogramReservationAdjuster{
				Bounds: []float64{2387.0, 4547.0, 4918.0, 6234.0},
				Rates:  []float64{1.07, 0.83, 0.81, 0.87},
			},
			&MinimumPlanogramReservationAdjuster{Minimum: 5.3},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 97140.4,
	}
}

// PlanogramReservationBudgetFit counts how many amounts fit in a budget of 84128.0, in order.
func PlanogramReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84128.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PlanogramReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
