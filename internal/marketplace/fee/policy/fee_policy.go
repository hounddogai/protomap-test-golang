package policy

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
)

// FeePolicyStep is one step of the fee policy calculation.
type FeePolicyStep interface {
	Describe() string
	Adjust(item *FeePolicy, value float64) float64
}

type MinimumFeePolicyAdjuster struct {
	Minimum float64
}

var _ FeePolicyStep = (*MinimumFeePolicyAdjuster)(nil)

func (m *MinimumFeePolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeePolicyAdjuster) Adjust(item *FeePolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingFeePolicyAdjuster struct {
	Step float64
}

var _ FeePolicyStep = (*RoundingFeePolicyAdjuster)(nil)

func (r *RoundingFeePolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeePolicyAdjuster) Adjust(item *FeePolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapFeePolicyAdjuster struct {
	Cap float64
}

var _ FeePolicyStep = (*CapFeePolicyAdjuster)(nil)

func (c *CapFeePolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeePolicyAdjuster) Adjust(item *FeePolicy, value float64) float64 {
	return min(value, c.Cap)
}

type FeePolicyListPriceOffsetAdjuster struct {
	Weight float64
}

var _ FeePolicyStep = (*FeePolicyListPriceOffsetAdjuster)(nil)

func (f *FeePolicyListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", f.Weight)
}

func (f *FeePolicyListPriceOffsetAdjuster) Adjust(item *FeePolicy, value float64) float64 {
	return value + item.ListPrice*f.Weight
}

// FeePolicyEngine runs the fee policy steps in order and keeps a trace of each.
type FeePolicyEngine struct {
	Steps   []FeePolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeePolicyEngine) Price(item *FeePolicy) float64 {
	current := item.NetValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FeePolicyEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeePolicyEngine) EvaluateAll(items []*FeePolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFeePolicyEngine() *FeePolicyEngine {
	return &FeePolicyEngine{
		Steps: []FeePolicyStep{
			&MinimumFeePolicyAdjuster{Minimum: 43.3},
			&RoundingFeePolicyAdjuster{Step: 0.5},
			&CapFeePolicyAdjuster{Cap: 42504.0},
			&FeePolicyListPriceOffsetAdjuster{Weight: 0.89},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 45549.9,
	}
}

// NormalizeFeePolicyCode puts a fee policy code in its canonical FP- form.
func NormalizeFeePolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FP-") {
		return clean
	}
	return fmt.Sprintf("FP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FeePolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func FeePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
