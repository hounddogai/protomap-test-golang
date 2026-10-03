package bundle

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreEstimateStatus where a ship from store estimate is in its life cycle.
type ShipFromStoreEstimateStatus string

const (
	ShipFromStoreEstimateStatusRequested ShipFromStoreEstimateStatus = "requested"
	ShipFromStoreEstimateStatusGranted   ShipFromStoreEstimateStatus = "granted"
	ShipFromStoreEstimateStatusRevoked   ShipFromStoreEstimateStatus = "revoked"
	ShipFromStoreEstimateStatusExpired   ShipFromStoreEstimateStatus = "expired"
)

// ShipFromStoreEstimate is the record of a ship from store estimate and its current status.
type ShipFromStoreEstimate struct {
	Code     string
	Title    string
	Revision int
	Segment  string
	Minimum  float64
	Status   ShipFromStoreEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreEstimate) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreEstimateStatusExpired:
		return true
	}
	return false
}

func (s *ShipFromStoreEstimate) CanMoveTo(next ShipFromStoreEstimateStatus) bool {
	switch s.Status {
	case ShipFromStoreEstimateStatusRequested:
		return next == ShipFromStoreEstimateStatusGranted
	case ShipFromStoreEstimateStatusGranted:
		return next == ShipFromStoreEstimateStatusRevoked || next == ShipFromStoreEstimateStatusExpired
	case ShipFromStoreEstimateStatusRevoked:
		return next == ShipFromStoreEstimateStatusExpired
	}
	return false
}

func (s *ShipFromStoreEstimate) MoveTo(next ShipFromStoreEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ShipFromStoreEstimate) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ShipFromStoreEstimate) ProjectedTotal() float64 {
	return math.Round((float64(s.Revision)+s.Minimum)*100) / 100
}

func (s *ShipFromStoreEstimate) Copy() *ShipFromStoreEstimate {
	return &ShipFromStoreEstimate{
		Code:     s.Code,
		Title:    s.Title,
		Revision: s.Revision,
		Segment:  s.Segment,
		Minimum:  s.Minimum,
		Status:   s.Status,
	}
}

func (s *ShipFromStoreEstimate) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewShipFromStoreEstimate starts a ship from store estimate in status requested.
func NewShipFromStoreEstimate(code string, title string) *ShipFromStoreEstimate {
	return &ShipFromStoreEstimate{
		Code:     code,
		Title:    title,
		Revision: 0,
		Segment:  "",
		Minimum:  0.0,
		Status:   ShipFromStoreEstimateStatusRequested,
	}
}

// ShipFromStoreEstimateRule is a rule a ship from store estimate must pass. Check returns its problems, or
// none.
type ShipFromStoreEstimateRule interface {
	Check(item *ShipFromStoreEstimate) []string
}

type ShipFromStoreEstimateAllowedTitleRule struct {
	Allowed []string
}

var _ ShipFromStoreEstimateRule = (*ShipFromStoreEstimateAllowedTitleRule)(nil)

func (s *ShipFromStoreEstimateAllowedTitleRule) Check(item *ShipFromStoreEstimate) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is too long", item.Title)}
	}
	return []string{}
}

type ShipFromStoreEstimateCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreEstimateRule = (*ShipFromStoreEstimateCodeLengthRule)(nil)

func (s *ShipFromStoreEstimateCodeLengthRule) Check(item *ShipFromStoreEstimate) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreEstimateTitleLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreEstimateRule = (*ShipFromStoreEstimateTitleLengthRule)(nil)

func (s *ShipFromStoreEstimateTitleLengthRule) Check(item *ShipFromStoreEstimate) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShipFromStoreEstimateValidator runs every rule of a ship from store estimate.
type ShipFromStoreEstimateValidator struct {
	Rules []ShipFromStoreEstimateRule
}

func (s *ShipFromStoreEstimateValidator) Validate(item *ShipFromStoreEstimate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreEstimateValidator) RequireValid(item *ShipFromStoreEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreEstimateValidator) ValidateAll(items []*ShipFromStoreEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreEstimateValidator() *ShipFromStoreEstimateValidator {
	return &ShipFromStoreEstimateValidator{
		Rules: []ShipFromStoreEstimateRule{
			&ShipFromStoreEstimateAllowedTitleRule{Allowed: []string{"lenient"}},
			&ShipFromStoreEstimateCodeLengthRule{MaxLength: 16},
			&ShipFromStoreEstimateTitleLengthRule{MaxLength: 255},
		},
	}
}

// ShipFromStoreEstimateStep is one step of the ship from store estimate calculation.
type ShipFromStoreEstimateStep interface {
	Describe() string
	Adjust(item *ShipFromStoreEstimate, value float64) float64
}

type RoundingShipFromStoreEstimateAdjuster struct {
	Step float64
}

var _ ShipFromStoreEstimateStep = (*RoundingShipFromStoreEstimateAdjuster)(nil)

func (r *RoundingShipFromStoreEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreEstimateAdjuster) Adjust(item *ShipFromStoreEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumShipFromStoreEstimateAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreEstimateStep = (*MinimumShipFromStoreEstimateAdjuster)(nil)

func (m *MinimumShipFromStoreEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreEstimateAdjuster) Adjust(item *ShipFromStoreEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentShipFromStoreEstimateAdjuster struct {
	Percent float64
}

var _ ShipFromStoreEstimateStep = (*PercentShipFromStoreEstimateAdjuster)(nil)

func (p *PercentShipFromStoreEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreEstimateAdjuster) Adjust(item *ShipFromStoreEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredShipFromStoreEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShipFromStoreEstimateStep = (*TieredShipFromStoreEstimateAdjuster)(nil)

func (tsfsea *TieredShipFromStoreEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfsea.Bounds))
}

func (tsfsea *TieredShipFromStoreEstimateAdjuster) Adjust(item *ShipFromStoreEstimate, value float64) float64 {
	for index := range len(tsfsea.Bounds) {
		if value <= tsfsea.Bounds[index] && index < len(tsfsea.Rates) {
			return value * tsfsea.Rates[index]
		}
	}
	return value
}

type SegmentShipFromStoreEstimateAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreEstimateStep = (*SegmentShipFromStoreEstimateAdjuster)(nil)

func (s *SegmentShipFromStoreEstimateAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentShipFromStoreEstimateAdjuster) Adjust(item *ShipFromStoreEstimate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShipFromStoreEstimateEngine runs the ship from store estimate steps in order and keeps a trace of each.
type ShipFromStoreEstimateEngine struct {
	Steps   []ShipFromStoreEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreEstimateEngine) Price(item *ShipFromStoreEstimate) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShipFromStoreEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreEstimateEngine) EvaluateAll(items []*ShipFromStoreEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShipFromStoreEstimateEngine() *ShipFromStoreEstimateEngine {
	return &ShipFromStoreEstimateEngine{
		Steps: []ShipFromStoreEstimateStep{
			&RoundingShipFromStoreEstimateAdjuster{Step: 1.0},
			&MinimumShipFromStoreEstimateAdjuster{Minimum: 4.4},
			&PercentShipFromStoreEstimateAdjuster{Percent: 2.0},
			&TieredShipFromStoreEstimateAdjuster{
				Bounds: []float64{1123.0, 8395.0, 8810.0, 9752.0},
				Rates:  []float64{1.02, 1.04, 1.06, 1.19},
			},
			&SegmentShipFromStoreEstimateAdjuster{Factors: map[string]float64{"online": 1.01}},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 72248.2,
	}
}

func ShipFromStoreEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ShipFromStoreEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeShipFromStoreEstimate runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreEstimate() int {
	policy := retry.DefaultPolicy("ship-from-store-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ShipFromStoreEstimateBudgetFit counts how many amounts fit in a budget of 461.0, in order.
func ShipFromStoreEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 461.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
