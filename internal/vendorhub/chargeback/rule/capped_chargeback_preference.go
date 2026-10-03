package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedChargebackPreferenceStatus where a capped chargeback preference is in its life cycle.
type CappedChargebackPreferenceStatus string

const (
	CappedChargebackPreferenceStatusOpen     CappedChargebackPreferenceStatus = "open"
	CappedChargebackPreferenceStatusInReview CappedChargebackPreferenceStatus = "in_review"
	CappedChargebackPreferenceStatusResolved CappedChargebackPreferenceStatus = "resolved"
	CappedChargebackPreferenceStatusReopened CappedChargebackPreferenceStatus = "reopened"
	CappedChargebackPreferenceStatusArchived CappedChargebackPreferenceStatus = "archived"
)

// CappedChargebackPreference is a capped chargeback preference. Its code is unique within a tenant.
type CappedChargebackPreference struct {
	Code         string
	Label        string
	Visible      bool
	Unit         string
	ReorderPoint int
	Brand        string
	Rate         float64
	Status       CappedChargebackPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedChargebackPreference) IsTerminal() bool {
	switch c.Status {
	case CappedChargebackPreferenceStatusArchived:
		return true
	}
	return false
}

func (c *CappedChargebackPreference) CanMoveTo(next CappedChargebackPreferenceStatus) bool {
	switch c.Status {
	case CappedChargebackPreferenceStatusOpen:
		switch next {
		case CappedChargebackPreferenceStatusResolved, CappedChargebackPreferenceStatusArchived:
			return true
		}
		return false
	case CappedChargebackPreferenceStatusInReview:
		return next == CappedChargebackPreferenceStatusReopened || next == CappedChargebackPreferenceStatusArchived
	case CappedChargebackPreferenceStatusResolved:
		return next == CappedChargebackPreferenceStatusArchived
	case CappedChargebackPreferenceStatusReopened:
		return next == CappedChargebackPreferenceStatusArchived
	}
	return false
}

func (c *CappedChargebackPreference) MoveTo(next CappedChargebackPreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped chargeback preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedChargebackPreference) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CappedChargebackPreference) WeightedLoad() float64 {
	return math.Round(float64(c.ReorderPoint)*c.Rate*100) / 100
}

func (c *CappedChargebackPreference) Copy() *CappedChargebackPreference {
	return &CappedChargebackPreference{
		Code:         c.Code,
		Label:        c.Label,
		Visible:      c.Visible,
		Unit:         c.Unit,
		ReorderPoint: c.ReorderPoint,
		Brand:        c.Brand,
		Rate:         c.Rate,
		Status:       c.Status,
	}
}

func (c *CappedChargebackPreference) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedChargebackPreference starts a capped chargeback preference in status open.
func NewCappedChargebackPreference(code string, label string) *CappedChargebackPreference {
	return &CappedChargebackPreference{
		Code:         code,
		Label:        label,
		Visible:      false,
		Unit:         "",
		ReorderPoint: 0,
		Brand:        "",
		Rate:         0.0,
		Status:       CappedChargebackPreferenceStatusOpen,
	}
}

// CappedChargebackPreferenceAdjuster is one step of the capped chargeback preference calculation.
type CappedChargebackPreferenceAdjuster interface {
	Describe() string
	Adjust(item *CappedChargebackPreference, value float64) float64
}

type TieredCappedChargebackPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedChargebackPreferenceAdjuster = (*TieredCappedChargebackPreferenceAdjuster)(nil)

func (tccpa *TieredCappedChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tccpa.Bounds))
}

func (tccpa *TieredCappedChargebackPreferenceAdjuster) Adjust(item *CappedChargebackPreference, value float64) float64 {
	for index := range len(tccpa.Bounds) {
		if value <= tccpa.Bounds[index] && index < len(tccpa.Rates) {
			return value * tccpa.Rates[index]
		}
	}
	return value
}

type RoundingCappedChargebackPreferenceAdjuster struct {
	Step float64
}

var _ CappedChargebackPreferenceAdjuster = (*RoundingCappedChargebackPreferenceAdjuster)(nil)

func (r *RoundingCappedChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedChargebackPreferenceAdjuster) Adjust(item *CappedChargebackPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCappedChargebackPreferenceAdjuster struct {
	Minimum float64
}

var _ CappedChargebackPreferenceAdjuster = (*MinimumCappedChargebackPreferenceAdjuster)(nil)

func (m *MinimumCappedChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedChargebackPreferenceAdjuster) Adjust(item *CappedChargebackPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedChargebackPreferenceEngine runs the capped chargeback preference steps in order and keeps a trace of
// each.
type CappedChargebackPreferenceEngine struct {
	Steps   []CappedChargebackPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedChargebackPreferenceEngine) Evaluate(item *CappedChargebackPreference) float64 {
	current := item.WeightedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedChargebackPreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedChargebackPreferenceEngine) EvaluateAll(items []*CappedChargebackPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedChargebackPreferenceEngine() *CappedChargebackPreferenceEngine {
	return &CappedChargebackPreferenceEngine{
		Steps: []CappedChargebackPreferenceAdjuster{
			&TieredCappedChargebackPreferenceAdjuster{
				Bounds: []float64{1468.0, 2476.0, 5188.0, 7688.0},
				Rates:  []float64{0.95, 1.08, 0.98, 1.07},
			},
			&RoundingCappedChargebackPreferenceAdjuster{Step: 0.1},
			&MinimumCappedChargebackPreferenceAdjuster{Minimum: 39.9},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 52434.3,
	}
}

// ProbeCappedChargebackPreference runs the default retry policy against a probe that succeeds late.
func ProbeCappedChargebackPreference() int {
	policy := retry.DefaultPolicy("capped-chargeback-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeCappedChargebackPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyCappedChargebackPreference names the band a capped chargeback preference score falls in.
func ClassifyCappedChargebackPreference(score float64) string {
	if score < 41.8 {
		return "high"
	}
	if score < 97.6 {
		return "minimal"
	}
	return "low"
}

func CappedChargebackPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
