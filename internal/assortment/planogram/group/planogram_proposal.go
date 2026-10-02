package group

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

// PlanogramProposalStatus where a planogram proposal is in its life cycle.
type PlanogramProposalStatus string

const (
	PlanogramProposalStatusNew     PlanogramProposalStatus = "new"
	PlanogramProposalStatusQueued  PlanogramProposalStatus = "queued"
	PlanogramProposalStatusRunning PlanogramProposalStatus = "running"
	PlanogramProposalStatusDone    PlanogramProposalStatus = "done"
	PlanogramProposalStatusFailed  PlanogramProposalStatus = "failed"
)

// PlanogramProposal is a planogram proposal as the planogram team keeps it.
type PlanogramProposal struct {
	Code         string
	Name         string
	Ceiling      float64
	Unit         string
	Capacity     int
	Discount     float64
	ReorderPoint int
	Status       PlanogramProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramProposal) IsTerminal() bool {
	switch p.Status {
	case PlanogramProposalStatusFailed:
		return true
	}
	return false
}

func (p *PlanogramProposal) CanMoveTo(next PlanogramProposalStatus) bool {
	switch p.Status {
	case PlanogramProposalStatusNew:
		switch next {
		case PlanogramProposalStatusRunning:
			return true
		}
		return false
	case PlanogramProposalStatusQueued:
		switch next {
		case PlanogramProposalStatusDone:
			return true
		}
		return false
	case PlanogramProposalStatusRunning:
		switch next {
		case PlanogramProposalStatusDone, PlanogramProposalStatusFailed:
			return true
		}
		return false
	case PlanogramProposalStatusDone:
		switch next {
		case PlanogramProposalStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramProposal) MoveTo(next PlanogramProposalStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram proposal %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramProposal) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PlanogramProposal) AdjustedVolume() float64 {
	return math.Round((p.Ceiling-float64(p.ReorderPoint))*100) / 100
}

func (p *PlanogramProposal) Copy() *PlanogramProposal {
	return &PlanogramProposal{
		Code:         p.Code,
		Name:         p.Name,
		Ceiling:      p.Ceiling,
		Unit:         p.Unit,
		Capacity:     p.Capacity,
		Discount:     p.Discount,
		ReorderPoint: p.ReorderPoint,
		Status:       p.Status,
	}
}

func (p *PlanogramProposal) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPlanogramProposal starts a planogram proposal in status new.
func NewPlanogramProposal(code string, name string) *PlanogramProposal {
	return &PlanogramProposal{
		Code:         code,
		Name:         name,
		Ceiling:      0.0,
		Unit:         "",
		Capacity:     0,
		Discount:     0.0,
		ReorderPoint: 0,
		Status:       PlanogramProposalStatusNew,
	}
}

// PlanogramProposalRule is a rule a planogram proposal must pass. Check returns its problems, or none.
type PlanogramProposalRule interface {
	Check(item *PlanogramProposal) []string
}

type PlanogramProposalCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramProposalRule = (*PlanogramProposalCeilingRangeRule)(nil)

func (p *PlanogramProposalCeilingRangeRule) Check(item *PlanogramProposal) []string {
	value := item.Ceiling
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramProposalRequiredUnitRule struct {
	Message string
}

var _ PlanogramProposalRule = (*PlanogramProposalRequiredUnitRule)(nil)

func (p *PlanogramProposalRequiredUnitRule) Check(item *PlanogramProposal) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramProposalRequiredNameRule struct {
	Message string
}

var _ PlanogramProposalRule = (*PlanogramProposalRequiredNameRule)(nil)

func (p *PlanogramProposalRequiredNameRule) Check(item *PlanogramProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramProposalCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramProposalRule = (*PlanogramProposalCodeLengthRule)(nil)

func (p *PlanogramProposalCodeLengthRule) Check(item *PlanogramProposal) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PlanogramProposalValidator runs every rule of a planogram proposal.
type PlanogramProposalValidator struct {
	Rules []PlanogramProposalRule
}

func (p *PlanogramProposalValidator) Validate(item *PlanogramProposal) []string {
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

func (p *PlanogramProposalValidator) RequireValid(item *PlanogramProposal) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramProposalValidator) ValidateAll(items []*PlanogramProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramProposalValidator() *PlanogramProposalValidator {
	return &PlanogramProposalValidator{
		Rules: []PlanogramProposalRule{
			&PlanogramProposalCeilingRangeRule{Min: 9.3, Max: 3339.1},
			&PlanogramProposalRequiredUnitRule{Message: "planogram proposal needs a value"},
			&PlanogramProposalRequiredNameRule{Message: "planogram proposal needs an entry"},
			&PlanogramProposalCodeLengthRule{MaxLength: 16},
		},
	}
}

// PlanogramProposalStore keeps planogram proposals by code.
type PlanogramProposalStore interface {
	Find(code string) (*PlanogramProposal, bool)
	Save(item *PlanogramProposal)
	Remove(code string) bool
	List() []*PlanogramProposal
}

// MemoryPlanogramProposalStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramProposalStore struct {
	Items map[string]*PlanogramProposal
	Order []string
}

var _ PlanogramProposalStore = (*MemoryPlanogramProposalStore)(nil)

func (m *MemoryPlanogramProposalStore) Find(code string) (*PlanogramProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramProposalStore) Save(item *PlanogramProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramProposalStore) Remove(code string) bool {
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

func (m *MemoryPlanogramProposalStore) List() []*PlanogramProposal {
	out := []*PlanogramProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramProposalStore() PlanogramProposalStore {
	return &MemoryPlanogramProposalStore{Items: map[string]*PlanogramProposal{}, Order: []string{}}
}

// CachedPlanogramProposalStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramProposalStore struct {
	Inner  PlanogramProposalStore
	Cache  *cache.TTLCache[*PlanogramProposal]
	Hits   int
	Misses int
}

var _ PlanogramProposalStore = (*CachedPlanogramProposalStore)(nil)

func (c *CachedPlanogramProposalStore) Find(code string) (*PlanogramProposal, bool) {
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

func (c *CachedPlanogramProposalStore) Save(item *PlanogramProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramProposalStore) List() []*PlanogramProposal {
	return c.Inner.List()
}

func NewCachedPlanogramProposalStore(inner PlanogramProposalStore, ttl int, clockValue clock.Clock) PlanogramProposalStore {
	return &CachedPlanogramProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramProposalQuery selects planogram proposals. Empty fields match all.
type PlanogramProposalQuery struct {
	Unit        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (p *PlanogramProposalQuery) Matches(item *PlanogramProposal) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.Discount < p.MinDiscount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramProposalQuery) Apply(items []*PlanogramProposal) []*PlanogramProposal {
	matched := collections.Filter(items, func(candidate *PlanogramProposal) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramProposals(store PlanogramProposalStore, query *PlanogramProposalQuery) []*PlanogramProposal {
	return query.Apply(store.List())
}

// PlanogramProposalModifier is one step of the planogram proposal calculation.
type PlanogramProposalModifier interface {
	Describe() string
	Adjust(item *PlanogramProposal, value float64) float64
}

type TieredPlanogramProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramProposalModifier = (*TieredPlanogramProposalAdjuster)(nil)

func (tppa *TieredPlanogramProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppa.Bounds))
}

func (tppa *TieredPlanogramProposalAdjuster) Adjust(item *PlanogramProposal, value float64) float64 {
	for index := range len(tppa.Bounds) {
		if value <= tppa.Bounds[index] && index < len(tppa.Rates) {
			return value * tppa.Rates[index]
		}
	}
	return value
}

type UnitPlanogramProposalAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramProposalModifier = (*UnitPlanogramProposalAdjuster)(nil)

func (u *UnitPlanogramProposalAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitPlanogramProposalAdjuster) Adjust(item *PlanogramProposal, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PlanogramProposalCapacityOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramProposalModifier = (*PlanogramProposalCapacityOffsetAdjuster)(nil)

func (p *PlanogramProposalCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", p.Weight)
}

func (p *PlanogramProposalCapacityOffsetAdjuster) Adjust(item *PlanogramProposal, value float64) float64 {
	return value + float64(item.Capacity)*p.Weight
}

type RoundingPlanogramProposalAdjuster struct {
	Step float64
}

var _ PlanogramProposalModifier = (*RoundingPlanogramProposalAdjuster)(nil)

func (r *RoundingPlanogramProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramProposalAdjuster) Adjust(item *PlanogramProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPlanogramProposalAdjuster struct {
	Cap float64
}

var _ PlanogramProposalModifier = (*CapPlanogramProposalAdjuster)(nil)

func (c *CapPlanogramProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPlanogramProposalAdjuster) Adjust(item *PlanogramProposal, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPlanogramProposalAdjuster struct {
	Minimum float64
}

var _ PlanogramProposalModifier = (*MinimumPlanogramProposalAdjuster)(nil)

func (m *MinimumPlanogramProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramProposalAdjuster) Adjust(item *PlanogramProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PlanogramProposalEngine runs the planogram proposal steps in order and keeps a trace of each.
type PlanogramProposalEngine struct {
	Steps   []PlanogramProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramProposalEngine) Compute(item *PlanogramProposal) float64 {
	current := item.AdjustedVolume()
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

func (p *PlanogramProposalEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramProposalEngine) EvaluateAll(items []*PlanogramProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPlanogramProposalEngine() *PlanogramProposalEngine {
	return &PlanogramProposalEngine{
		Steps: []PlanogramProposalModifier{
			&TieredPlanogramProposalAdjuster{
				Bounds: []float64{1885.0, 6467.0, 9423.0},
				Rates:  []float64{1.1, 0.85, 0.85},
			},
			&UnitPlanogramProposalAdjuster{Factors: map[string]float64{"east": 1.18}},
			&PlanogramProposalCapacityOffsetAdjuster{Weight: 1.2},
			&RoundingPlanogramProposalAdjuster{Step: 5.0},
			&CapPlanogramProposalAdjuster{Cap: 18111.0},
			&MinimumPlanogramProposalAdjuster{Minimum: 12.2},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 73500.0,
	}
}

// PlanogramProposalView how screens and exports show a planogram proposal.
type PlanogramProposalView struct {
	Code             string
	Name             string
	Ceiling          string
	UnitText         string
	Capacity         string
	Discount         string
	ReorderPointText string
	StatusLabel      string
}

func ToPlanogramProposalView(item *PlanogramProposal) *PlanogramProposalView {
	return &PlanogramProposalView{
		Code:             text.Truncate(item.Code, 64),
		Name:             item.Name,
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		UnitText:         item.Unit,
		Capacity:         strconv.Itoa(item.Capacity),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramProposalViews(items []*PlanogramProposal) []*PlanogramProposalView {
	views := []*PlanogramProposalView{}
	for _, item := range items {
		views = append(views, ToPlanogramProposalView(item))
	}
	return views
}

func SumPlanogramProposalView(view *PlanogramProposalView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedCeiling + float64(parsedCapacity) + parsedDiscount, nil
}

func PlanogramProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPlanogramProposal names the band a planogram proposal score falls in.
func ClassifyPlanogramProposal(score float64) string {
	if score < 55.1 {
		return "high"
	}
	if score < 60.8 {
		return "critical"
	}
	if score < 81.0 {
		return "minimal"
	}
	return "medium"
}
