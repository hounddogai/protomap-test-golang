// Package window holds the elasticity window records of pricingops's elasticity work, and the rules, stores,
// and calculations around them.
package window

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityWindowStatus where a elasticity window is in its life cycle.
type ElasticityWindowStatus string

const (
	ElasticityWindowStatusDraft     ElasticityWindowStatus = "draft"
	ElasticityWindowStatusPending   ElasticityWindowStatus = "pending"
	ElasticityWindowStatusActive    ElasticityWindowStatus = "active"
	ElasticityWindowStatusSuspended ElasticityWindowStatus = "suspended"
	ElasticityWindowStatusClosed    ElasticityWindowStatus = "closed"
)

// ElasticityWindow is a elasticity window. Its code is unique within a tenant.
type ElasticityWindow struct {
	Code     string
	Name     string
	Amount   float64
	Source   string
	Country  string
	Ceiling  float64
	Approved bool
	Currency string
	TaxCode  string
	Sequence int
	Status   ElasticityWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityWindow) IsTerminal() bool {
	switch e.Status {
	case ElasticityWindowStatusClosed:
		return true
	}
	return false
}

func (e *ElasticityWindow) CanMoveTo(next ElasticityWindowStatus) bool {
	switch e.Status {
	case ElasticityWindowStatusDraft:
		return next == ElasticityWindowStatusActive || next == ElasticityWindowStatusClosed
	case ElasticityWindowStatusPending:
		return next == ElasticityWindowStatusSuspended || next == ElasticityWindowStatusClosed
	case ElasticityWindowStatusActive:
		return next == ElasticityWindowStatusSuspended || next == ElasticityWindowStatusClosed
	case ElasticityWindowStatusSuspended:
		return next == ElasticityWindowStatusClosed
	}
	return false
}

func (e *ElasticityWindow) MoveTo(next ElasticityWindowStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity window %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityWindow) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *ElasticityWindow) WeightedLoad() float64 {
	return math.Round((e.Amount+e.Ceiling)*100) / 100
}

func (e *ElasticityWindow) Copy() *ElasticityWindow {
	return &ElasticityWindow{
		Code:     e.Code,
		Name:     e.Name,
		Amount:   e.Amount,
		Source:   e.Source,
		Country:  e.Country,
		Ceiling:  e.Ceiling,
		Approved: e.Approved,
		Currency: e.Currency,
		TaxCode:  e.TaxCode,
		Sequence: e.Sequence,
		Status:   e.Status,
	}
}

func (e *ElasticityWindow) GroupKey() string {
	return text.Normalize(e.Source)
}

// NewElasticityWindow starts a elasticity window in status draft.
func NewElasticityWindow(code string, name string) *ElasticityWindow {
	return &ElasticityWindow{
		Code:     code,
		Name:     name,
		Amount:   0.0,
		Source:   "",
		Country:  "",
		Ceiling:  0.0,
		Approved: false,
		Currency: "",
		TaxCode:  "",
		Sequence: 0,
		Status:   ElasticityWindowStatusDraft,
	}
}

// ElasticityWindowFactor is one step of the elasticity window calculation.
type ElasticityWindowFactor interface {
	Describe() string
	Adjust(item *ElasticityWindow, value float64) float64
}

type CapElasticityWindowAdjuster struct {
	Cap float64
}

var _ ElasticityWindowFactor = (*CapElasticityWindowAdjuster)(nil)

func (c *CapElasticityWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityWindowAdjuster) Adjust(item *ElasticityWindow, value float64) float64 {
	return min(value, c.Cap)
}

type SourceElasticityWindowAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityWindowFactor = (*SourceElasticityWindowAdjuster)(nil)

func (s *SourceElasticityWindowAdjuster) Describe() string {
	return "by source"
}

func (s *SourceElasticityWindowAdjuster) Adjust(item *ElasticityWindow, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredElasticityWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityWindowFactor = (*TieredElasticityWindowAdjuster)(nil)

func (tewa *TieredElasticityWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tewa.Bounds))
}

func (tewa *TieredElasticityWindowAdjuster) Adjust(item *ElasticityWindow, value float64) float64 {
	for index := range len(tewa.Bounds) {
		if value <= tewa.Bounds[index] && index < len(tewa.Rates) {
			return value * tewa.Rates[index]
		}
	}
	return value
}

type RoundingElasticityWindowAdjuster struct {
	Step float64
}

var _ ElasticityWindowFactor = (*RoundingElasticityWindowAdjuster)(nil)

func (r *RoundingElasticityWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityWindowAdjuster) Adjust(item *ElasticityWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ElasticityWindowAmountOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityWindowFactor = (*ElasticityWindowAmountOffsetAdjuster)(nil)

func (e *ElasticityWindowAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", e.Weight)
}

func (e *ElasticityWindowAmountOffsetAdjuster) Adjust(item *ElasticityWindow, value float64) float64 {
	return value + item.Amount*e.Weight
}

// ElasticityWindowEngine runs the elasticity window steps in order and keeps a trace of each.
type ElasticityWindowEngine struct {
	Steps   []ElasticityWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityWindowEngine) Price(item *ElasticityWindow) float64 {
	current := item.WeightedLoad()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityWindowEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityWindowEngine) EvaluateAll(items []*ElasticityWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultElasticityWindowEngine() *ElasticityWindowEngine {
	return &ElasticityWindowEngine{
		Steps: []ElasticityWindowFactor{
			&CapElasticityWindowAdjuster{Cap: 48291.0},
			&SourceElasticityWindowAdjuster{
				Factors: map[string]float64{"south": 1.13, "east": 0.74, "west": 0.92},
			},
			&TieredElasticityWindowAdjuster{Bounds: []float64{6106.0, 7228.0}, Rates: []float64{1.1, 0.84}},
			&RoundingElasticityWindowAdjuster{Step: 0.1},
			&ElasticityWindowAmountOffsetAdjuster{Weight: 1.8},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 30673.3,
	}
}

// ElasticityWindowBudgetFit counts how many amounts fit in a budget of 52471.0, in order.
func ElasticityWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52471.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ElasticityWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyElasticityWindow names the band a elasticity window score falls in.
func ClassifyElasticityWindow(score float64) string {
	if score < 11.6 {
		return "low"
	}
	if score < 46.6 {
		return "critical"
	}
	if score < 58.6 {
		return "high"
	}
	if score < 96.2 {
		return "ok"
	}
	return "watch"
}

func ElasticityWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
