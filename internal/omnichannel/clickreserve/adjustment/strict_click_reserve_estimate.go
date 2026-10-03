package adjustment

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictClickReserveEstimateStatus where a strict click reserve estimate is in its life cycle.
type StrictClickReserveEstimateStatus string

const (
	StrictClickReserveEstimateStatusOpen     StrictClickReserveEstimateStatus = "open"
	StrictClickReserveEstimateStatusInReview StrictClickReserveEstimateStatus = "in_review"
	StrictClickReserveEstimateStatusResolved StrictClickReserveEstimateStatus = "resolved"
	StrictClickReserveEstimateStatusReopened StrictClickReserveEstimateStatus = "reopened"
	StrictClickReserveEstimateStatusArchived StrictClickReserveEstimateStatus = "archived"
)

// StrictClickReserveEstimate is the record of a strict click reserve estimate and its current status.
type StrictClickReserveEstimate struct {
	Code      string
	Name      string
	PromoCode string
	TaxCode   string
	Minimum   float64
	Summary   string
	Timezone  string
	Retries   int
	Status    StrictClickReserveEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictClickReserveEstimate) IsTerminal() bool {
	switch s.Status {
	case StrictClickReserveEstimateStatusArchived:
		return true
	}
	return false
}

func (s *StrictClickReserveEstimate) CanMoveTo(next StrictClickReserveEstimateStatus) bool {
	switch s.Status {
	case StrictClickReserveEstimateStatusOpen:
		return next == StrictClickReserveEstimateStatusArchived
	case StrictClickReserveEstimateStatusInReview:
		switch next {
		case StrictClickReserveEstimateStatusResolved, StrictClickReserveEstimateStatusArchived:
			return true
		}
		return false
	case StrictClickReserveEstimateStatusResolved:
		switch next {
		case StrictClickReserveEstimateStatusReopened, StrictClickReserveEstimateStatusArchived:
			return true
		}
		return false
	case StrictClickReserveEstimateStatusReopened:
		return next == StrictClickReserveEstimateStatusArchived
	}
	return false
}

func (s *StrictClickReserveEstimate) MoveTo(next StrictClickReserveEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict click reserve estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictClickReserveEstimate) Label() string {
	return fmt.Sprintf("%v %v", "strict click reserve estimate", s.Code)
}

func (s *StrictClickReserveEstimate) WeightedValue() float64 {
	return math.Round(float64(s.Retries)*s.Minimum*100) / 100
}

func (s *StrictClickReserveEstimate) Copy() *StrictClickReserveEstimate {
	return &StrictClickReserveEstimate{
		Code:      s.Code,
		Name:      s.Name,
		PromoCode: s.PromoCode,
		TaxCode:   s.TaxCode,
		Minimum:   s.Minimum,
		Summary:   s.Summary,
		Timezone:  s.Timezone,
		Retries:   s.Retries,
		Status:    s.Status,
	}
}

func (s *StrictClickReserveEstimate) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictClickReserveEstimate starts a strict click reserve estimate in status open.
func NewStrictClickReserveEstimate(code string, name string) *StrictClickReserveEstimate {
	return &StrictClickReserveEstimate{
		Code:      code,
		Name:      name,
		PromoCode: "",
		TaxCode:   "",
		Minimum:   0.0,
		Summary:   "",
		Timezone:  "",
		Retries:   0,
		Status:    StrictClickReserveEstimateStatusOpen,
	}
}

// StrictClickReserveEstimateModifier is one step of the strict click reserve estimate calculation.
type StrictClickReserveEstimateModifier interface {
	Describe() string
	Adjust(item *StrictClickReserveEstimate, value float64) float64
}

type StrictClickReserveEstimateMinimumOffsetAdjuster struct {
	Weight float64
}

var _ StrictClickReserveEstimateModifier = (*StrictClickReserveEstimateMinimumOffsetAdjuster)(nil)

func (s *StrictClickReserveEstimateMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", s.Weight)
}

func (s *StrictClickReserveEstimateMinimumOffsetAdjuster) Adjust(item *StrictClickReserveEstimate, value float64) float64 {
	return value + item.Minimum*s.Weight
}

type FlaggedStrictClickReserveEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictClickReserveEstimateModifier = (*FlaggedStrictClickReserveEstimateAdjuster)(nil)

func (f *FlaggedStrictClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictClickReserveEstimateAdjuster) Adjust(item *StrictClickReserveEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameStrictClickReserveEstimateAdjuster struct {
	Factors map[string]float64
}

var _ StrictClickReserveEstimateModifier = (*NameStrictClickReserveEstimateAdjuster)(nil)

func (n *NameStrictClickReserveEstimateAdjuster) Describe() string {
	return "by name"
}

func (n *NameStrictClickReserveEstimateAdjuster) Adjust(item *StrictClickReserveEstimate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapStrictClickReserveEstimateAdjuster struct {
	Cap float64
}

var _ StrictClickReserveEstimateModifier = (*CapStrictClickReserveEstimateAdjuster)(nil)

func (c *CapStrictClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictClickReserveEstimateAdjuster) Adjust(item *StrictClickReserveEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type TieredStrictClickReserveEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictClickReserveEstimateModifier = (*TieredStrictClickReserveEstimateAdjuster)(nil)

func (tscrea *TieredStrictClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tscrea.Bounds))
}

func (tscrea *TieredStrictClickReserveEstimateAdjuster) Adjust(item *StrictClickReserveEstimate, value float64) float64 {
	for index := range len(tscrea.Bounds) {
		if value <= tscrea.Bounds[index] && index < len(tscrea.Rates) {
			return value * tscrea.Rates[index]
		}
	}
	return value
}

// StrictClickReserveEstimateEngine runs the strict click reserve estimate steps in order and keeps a trace of
// each.
type StrictClickReserveEstimateEngine struct {
	Steps   []StrictClickReserveEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictClickReserveEstimateEngine) Run(item *StrictClickReserveEstimate) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictClickReserveEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictClickReserveEstimateEngine) EvaluateAll(items []*StrictClickReserveEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStrictClickReserveEstimateEngine(flagsValue *flags.Registry) *StrictClickReserveEstimateEngine {
	return &StrictClickReserveEstimateEngine{
		Steps: []StrictClickReserveEstimateModifier{
			&StrictClickReserveEstimateMinimumOffsetAdjuster{Weight: 0.12},
			&FlaggedStrictClickReserveEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-click-reserve-estimate-tiered",
				Percent: 4.1,
			},
			&NameStrictClickReserveEstimateAdjuster{Factors: map[string]float64{"west": 0.99, "north": 1.01}},
			&CapStrictClickReserveEstimateAdjuster{Cap: 46032.0},
			&TieredStrictClickReserveEstimateAdjuster{
				Bounds: []float64{1152.0, 2336.0, 3140.0, 9438.0},
				Rates:  []float64{1.09, 0.88, 1.16, 1.07},
			},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 30404.4,
	}
}

// ClassifyStrictClickReserveEstimate names the band a strict click reserve estimate score falls in.
func ClassifyStrictClickReserveEstimate(score float64) string {
	if score < 3.6 {
		return "critical"
	}
	if score < 6.6 {
		return "medium"
	}
	if score < 22.7 {
		return "ok"
	}
	if score < 76.3 {
		return "elevated"
	}
	return "minimal"
}

// StrictClickReserveEstimateBudgetFit counts how many amounts fit in a budget of 64223.0, in order.
func StrictClickReserveEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64223.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
