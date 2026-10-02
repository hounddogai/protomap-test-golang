package rollup

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredCurbsideAdjustmentStatus where a tiered curbside adjustment is in its life cycle.
type TieredCurbsideAdjustmentStatus string

const (
	TieredCurbsideAdjustmentStatusCreated   TieredCurbsideAdjustmentStatus = "created"
	TieredCurbsideAdjustmentStatusValidated TieredCurbsideAdjustmentStatus = "validated"
	TieredCurbsideAdjustmentStatusPublished TieredCurbsideAdjustmentStatus = "published"
	TieredCurbsideAdjustmentStatusRetired   TieredCurbsideAdjustmentStatus = "retired"
)

// TieredCurbsideAdjustment is the record of a tiered curbside adjustment and its current status.
type TieredCurbsideAdjustment struct {
	Code     string
	Title    string
	Sequence int
	Budget   float64
	Approved bool
	Source   string
	Brand    string
	Status   TieredCurbsideAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tca *TieredCurbsideAdjustment) IsTerminal() bool {
	switch tca.Status {
	case TieredCurbsideAdjustmentStatusRetired:
		return true
	}
	return false
}

func (tca *TieredCurbsideAdjustment) CanMoveTo(next TieredCurbsideAdjustmentStatus) bool {
	switch tca.Status {
	case TieredCurbsideAdjustmentStatusCreated:
		return next == TieredCurbsideAdjustmentStatusValidated || next == TieredCurbsideAdjustmentStatusRetired
	case TieredCurbsideAdjustmentStatusValidated:
		switch next {
		case TieredCurbsideAdjustmentStatusPublished:
			return true
		}
		return false
	case TieredCurbsideAdjustmentStatusPublished:
		return next == TieredCurbsideAdjustmentStatusRetired
	}
	return false
}

func (tca *TieredCurbsideAdjustment) MoveTo(next TieredCurbsideAdjustmentStatus) error {
	if !tca.CanMoveTo(next) {
		return fmt.Errorf("tiered curbside adjustment %v cannot move from %v to %v", tca.Code, tca.Status, next)
	}
	tca.Status = next
	return nil
}

func (tca *TieredCurbsideAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", tca.Code, tca.Title)
}

func (tca *TieredCurbsideAdjustment) ProjectedVolume() float64 {
	return math.Round(float64(tca.Sequence)*tca.Budget*100) / 100
}

func (tca *TieredCurbsideAdjustment) Copy() *TieredCurbsideAdjustment {
	return &TieredCurbsideAdjustment{
		Code:     tca.Code,
		Title:    tca.Title,
		Sequence: tca.Sequence,
		Budget:   tca.Budget,
		Approved: tca.Approved,
		Source:   tca.Source,
		Brand:    tca.Brand,
		Status:   tca.Status,
	}
}

func (tca *TieredCurbsideAdjustment) GroupKey() string {
	return text.Normalize(tca.Source)
}

// NewTieredCurbsideAdjustment starts a tiered curbside adjustment in status created.
func NewTieredCurbsideAdjustment(code string, title string) *TieredCurbsideAdjustment {
	return &TieredCurbsideAdjustment{
		Code:     code,
		Title:    title,
		Sequence: 0,
		Budget:   0.0,
		Approved: false,
		Source:   "",
		Brand:    "",
		Status:   TieredCurbsideAdjustmentStatusCreated,
	}
}

// TieredCurbsideAdjustmentRule is a rule a tiered curbside adjustment must pass. Check returns its problems,
// or none.
type TieredCurbsideAdjustmentRule interface {
	Check(item *TieredCurbsideAdjustment) []string
}

type TieredCurbsideAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ TieredCurbsideAdjustmentRule = (*TieredCurbsideAdjustmentTitleLengthRule)(nil)

func (tcatlr *TieredCurbsideAdjustmentTitleLengthRule) Check(item *TieredCurbsideAdjustment) []string {
	size := len(item.Title)
	if size > tcatlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tcatlr.MaxLength)}
	}
	return []string{}
}

type TieredCurbsideAdjustmentRequiredTitleRule struct {
	Message string
}

var _ TieredCurbsideAdjustmentRule = (*TieredCurbsideAdjustmentRequiredTitleRule)(nil)

func (tcartr *TieredCurbsideAdjustmentRequiredTitleRule) Check(item *TieredCurbsideAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tcartr.Message}
	}
	return []string{}
}

type TieredCurbsideAdjustmentBrandLengthRule struct {
	MaxLength int
}

var _ TieredCurbsideAdjustmentRule = (*TieredCurbsideAdjustmentBrandLengthRule)(nil)

func (tcablr *TieredCurbsideAdjustmentBrandLengthRule) Check(item *TieredCurbsideAdjustment) []string {
	size := len(item.Brand)
	if size > tcablr.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, tcablr.MaxLength)}
	}
	return []string{}
}

type TieredCurbsideAdjustmentSourceLengthRule struct {
	MaxLength int
}

var _ TieredCurbsideAdjustmentRule = (*TieredCurbsideAdjustmentSourceLengthRule)(nil)

func (tcaslr *TieredCurbsideAdjustmentSourceLengthRule) Check(item *TieredCurbsideAdjustment) []string {
	size := len(item.Source)
	if size > tcaslr.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, tcaslr.MaxLength)}
	}
	return []string{}
}

// TieredCurbsideAdjustmentValidator runs every rule of a tiered curbside adjustment.
type TieredCurbsideAdjustmentValidator struct {
	Rules []TieredCurbsideAdjustmentRule
}

func (tcav *TieredCurbsideAdjustmentValidator) Validate(item *TieredCurbsideAdjustment) []string {
	problems := []string{}
	for _, rule := range tcav.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcav *TieredCurbsideAdjustmentValidator) RequireValid(item *TieredCurbsideAdjustment) error {
	problems := tcav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcav *TieredCurbsideAdjustmentValidator) ValidateAll(items []*TieredCurbsideAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredCurbsideAdjustmentValidator() *TieredCurbsideAdjustmentValidator {
	return &TieredCurbsideAdjustmentValidator{
		Rules: []TieredCurbsideAdjustmentRule{
			&TieredCurbsideAdjustmentTitleLengthRule{MaxLength: 3600},
			&TieredCurbsideAdjustmentRequiredTitleRule{Message: "tiered curbside adjustment needs a value"},
			&TieredCurbsideAdjustmentBrandLengthRule{MaxLength: 1000},
			&TieredCurbsideAdjustmentSourceLengthRule{MaxLength: 1000},
		},
	}
}

// TieredCurbsideAdjustmentStep is one step of the tiered curbside adjustment calculation.
type TieredCurbsideAdjustmentStep interface {
	Describe() string
	Adjust(item *TieredCurbsideAdjustment, value float64) float64
}

type TieredCurbsideAdjustmentSequenceOffsetAdjuster struct {
	Weight float64
}

var _ TieredCurbsideAdjustmentStep = (*TieredCurbsideAdjustmentSequenceOffsetAdjuster)(nil)

func (tcasoa *TieredCurbsideAdjustmentSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", tcasoa.Weight)
}

func (tcasoa *TieredCurbsideAdjustmentSequenceOffsetAdjuster) Adjust(item *TieredCurbsideAdjustment, value float64) float64 {
	return value + float64(item.Sequence)*tcasoa.Weight
}

type RoundingTieredCurbsideAdjustmentAdjuster struct {
	Step float64
}

var _ TieredCurbsideAdjustmentStep = (*RoundingTieredCurbsideAdjustmentAdjuster)(nil)

func (r *RoundingTieredCurbsideAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredCurbsideAdjustmentAdjuster) Adjust(item *TieredCurbsideAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredTieredCurbsideAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredCurbsideAdjustmentStep = (*TieredTieredCurbsideAdjustmentAdjuster)(nil)

func (ttcaa *TieredTieredCurbsideAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttcaa.Bounds))
}

func (ttcaa *TieredTieredCurbsideAdjustmentAdjuster) Adjust(item *TieredCurbsideAdjustment, value float64) float64 {
	for index := range len(ttcaa.Bounds) {
		if value <= ttcaa.Bounds[index] && index < len(ttcaa.Rates) {
			return value * ttcaa.Rates[index]
		}
	}
	return value
}

// TieredCurbsideAdjustmentEngine runs the tiered curbside adjustment steps in order and keeps a trace of
// each.
type TieredCurbsideAdjustmentEngine struct {
	Steps   []TieredCurbsideAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tcae *TieredCurbsideAdjustmentEngine) Compute(item *TieredCurbsideAdjustment) float64 {
	current := item.ProjectedVolume()
	tcae.Trace = []string{}
	for index := range len(tcae.Steps) {
		step := tcae.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tcae.Trace = append(tcae.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tcae.Floor {
		return tcae.Floor
	}
	if current > tcae.Ceiling {
		return tcae.Ceiling
	}
	return current
}

func (tcae *TieredCurbsideAdjustmentEngine) Explain() string {
	return strings.Join(tcae.Trace, "\n")
}

func (tcae *TieredCurbsideAdjustmentEngine) EvaluateAll(items []*TieredCurbsideAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tcae.Compute(item)
	}
	return results
}

func DefaultTieredCurbsideAdjustmentEngine() *TieredCurbsideAdjustmentEngine {
	return &TieredCurbsideAdjustmentEngine{
		Steps: []TieredCurbsideAdjustmentStep{
			&TieredCurbsideAdjustmentSequenceOffsetAdjuster{Weight: 1.08},
			&RoundingTieredCurbsideAdjustmentAdjuster{Step: 0.25},
			&TieredTieredCurbsideAdjustmentAdjuster{
				Bounds: []float64{3603.0, 4365.0, 6803.0},
				Rates:  []float64{0.81, 1.06, 1.0},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 13067.9,
	}
}

// ProbeTieredCurbsideAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeTieredCurbsideAdjustment() int {
	policy := retry.DefaultPolicy("tiered-curbside-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// TieredCurbsideAdjustmentBudgetFit counts how many amounts fit in a budget of 402.0, in order.
func TieredCurbsideAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 402.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TieredCurbsideAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
