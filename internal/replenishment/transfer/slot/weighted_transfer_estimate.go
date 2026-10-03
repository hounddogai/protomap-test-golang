package slot

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedTransferEstimateStatus where a weighted transfer estimate is in its life cycle.
type WeightedTransferEstimateStatus string

const (
	WeightedTransferEstimateStatusDraft     WeightedTransferEstimateStatus = "draft"
	WeightedTransferEstimateStatusPending   WeightedTransferEstimateStatus = "pending"
	WeightedTransferEstimateStatusActive    WeightedTransferEstimateStatus = "active"
	WeightedTransferEstimateStatusSuspended WeightedTransferEstimateStatus = "suspended"
	WeightedTransferEstimateStatusClosed    WeightedTransferEstimateStatus = "closed"
)

// WeightedTransferEstimate is a weighted transfer estimate. Its code is unique within a tenant.
type WeightedTransferEstimate struct {
	Code     string
	Name     string
	Score    float64
	Margin   float64
	Limit    int
	Archived bool
	Status   WeightedTransferEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedTransferEstimate) IsTerminal() bool {
	switch w.Status {
	case WeightedTransferEstimateStatusClosed:
		return true
	}
	return false
}

func (w *WeightedTransferEstimate) CanMoveTo(next WeightedTransferEstimateStatus) bool {
	switch w.Status {
	case WeightedTransferEstimateStatusDraft:
		return next == WeightedTransferEstimateStatusActive || next == WeightedTransferEstimateStatusSuspended
	case WeightedTransferEstimateStatusPending:
		return next == WeightedTransferEstimateStatusSuspended
	case WeightedTransferEstimateStatusActive:
		switch next {
		case WeightedTransferEstimateStatusSuspended:
			return true
		}
		return false
	case WeightedTransferEstimateStatusSuspended:
		return next == WeightedTransferEstimateStatusClosed
	}
	return false
}

func (w *WeightedTransferEstimate) MoveTo(next WeightedTransferEstimateStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted transfer estimate %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedTransferEstimate) Label() string {
	return fmt.Sprintf("%v %v", "weighted transfer estimate", w.Code)
}

func (w *WeightedTransferEstimate) ProjectedLoad() float64 {
	return math.Round((w.Score+w.Margin)*100) / 100
}

func (w *WeightedTransferEstimate) Copy() *WeightedTransferEstimate {
	return &WeightedTransferEstimate{
		Code:     w.Code,
		Name:     w.Name,
		Score:    w.Score,
		Margin:   w.Margin,
		Limit:    w.Limit,
		Archived: w.Archived,
		Status:   w.Status,
	}
}

func (w *WeightedTransferEstimate) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedTransferEstimate starts a weighted transfer estimate in status draft.
func NewWeightedTransferEstimate(code string, name string) *WeightedTransferEstimate {
	return &WeightedTransferEstimate{
		Code:     code,
		Name:     name,
		Score:    0.0,
		Margin:   0.0,
		Limit:    0,
		Archived: false,
		Status:   WeightedTransferEstimateStatusDraft,
	}
}

// WeightedTransferEstimateRule is a rule a weighted transfer estimate must pass. Check returns its problems,
// or none.
type WeightedTransferEstimateRule interface {
	Check(item *WeightedTransferEstimate) []string
}

type WeightedTransferEstimateMarginRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedTransferEstimateRule = (*WeightedTransferEstimateMarginRangeRule)(nil)

func (w *WeightedTransferEstimateMarginRangeRule) Check(item *WeightedTransferEstimate) []string {
	value := item.Margin
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedTransferEstimateLimitRangeRule struct {
	Min int
	Max int
}

var _ WeightedTransferEstimateRule = (*WeightedTransferEstimateLimitRangeRule)(nil)

func (w *WeightedTransferEstimateLimitRangeRule) Check(item *WeightedTransferEstimate) []string {
	value := item.Limit
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedTransferEstimateNameLengthRule struct {
	MaxLength int
}

var _ WeightedTransferEstimateRule = (*WeightedTransferEstimateNameLengthRule)(nil)

func (w *WeightedTransferEstimateNameLengthRule) Check(item *WeightedTransferEstimate) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedTransferEstimateValidator runs every rule of a weighted transfer estimate.
type WeightedTransferEstimateValidator struct {
	Rules []WeightedTransferEstimateRule
}

func (w *WeightedTransferEstimateValidator) Validate(item *WeightedTransferEstimate) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedTransferEstimateValidator) RequireValid(item *WeightedTransferEstimate) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedTransferEstimateValidator) ValidateAll(items []*WeightedTransferEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedTransferEstimateValidator() *WeightedTransferEstimateValidator {
	return &WeightedTransferEstimateValidator{
		Rules: []WeightedTransferEstimateRule{
			&WeightedTransferEstimateMarginRangeRule{Min: 4.2, Max: 164.7},
			&WeightedTransferEstimateLimitRangeRule{Min: 64, Max: 120},
			&WeightedTransferEstimateNameLengthRule{MaxLength: 16},
		},
	}
}

// WeightedTransferEstimateStep is one step of the weighted transfer estimate calculation.
type WeightedTransferEstimateStep interface {
	Describe() string
	Adjust(item *WeightedTransferEstimate, value float64) float64
}

type NameWeightedTransferEstimateAdjuster struct {
	Factors map[string]float64
}

var _ WeightedTransferEstimateStep = (*NameWeightedTransferEstimateAdjuster)(nil)

func (n *NameWeightedTransferEstimateAdjuster) Describe() string {
	return "by name"
}

func (n *NameWeightedTransferEstimateAdjuster) Adjust(item *WeightedTransferEstimate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentWeightedTransferEstimateAdjuster struct {
	Percent float64
}

var _ WeightedTransferEstimateStep = (*PercentWeightedTransferEstimateAdjuster)(nil)

func (p *PercentWeightedTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedTransferEstimateAdjuster) Adjust(item *WeightedTransferEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredWeightedTransferEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedTransferEstimateStep = (*TieredWeightedTransferEstimateAdjuster)(nil)

func (twtea *TieredWeightedTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twtea.Bounds))
}

func (twtea *TieredWeightedTransferEstimateAdjuster) Adjust(item *WeightedTransferEstimate, value float64) float64 {
	for index := range len(twtea.Bounds) {
		if value <= twtea.Bounds[index] && index < len(twtea.Rates) {
			return value * twtea.Rates[index]
		}
	}
	return value
}

type RoundingWeightedTransferEstimateAdjuster struct {
	Step float64
}

var _ WeightedTransferEstimateStep = (*RoundingWeightedTransferEstimateAdjuster)(nil)

func (r *RoundingWeightedTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedTransferEstimateAdjuster) Adjust(item *WeightedTransferEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapWeightedTransferEstimateAdjuster struct {
	Cap float64
}

var _ WeightedTransferEstimateStep = (*CapWeightedTransferEstimateAdjuster)(nil)

func (c *CapWeightedTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedTransferEstimateAdjuster) Adjust(item *WeightedTransferEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumWeightedTransferEstimateAdjuster struct {
	Minimum float64
}

var _ WeightedTransferEstimateStep = (*MinimumWeightedTransferEstimateAdjuster)(nil)

func (m *MinimumWeightedTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedTransferEstimateAdjuster) Adjust(item *WeightedTransferEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// WeightedTransferEstimateEngine runs the weighted transfer estimate steps in order and keeps a trace of
// each.
type WeightedTransferEstimateEngine struct {
	Steps   []WeightedTransferEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedTransferEstimateEngine) Price(item *WeightedTransferEstimate) float64 {
	current := item.ProjectedLoad()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedTransferEstimateEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedTransferEstimateEngine) EvaluateAll(items []*WeightedTransferEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedTransferEstimateEngine() *WeightedTransferEstimateEngine {
	return &WeightedTransferEstimateEngine{
		Steps: []WeightedTransferEstimateStep{
			&NameWeightedTransferEstimateAdjuster{Factors: map[string]float64{"online": 0.76, "east": 1.25}},
			&PercentWeightedTransferEstimateAdjuster{Percent: -13.9},
			&TieredWeightedTransferEstimateAdjuster{
				Bounds: []float64{4997.0, 7725.0},
				Rates:  []float64{1.03, 0.94},
			},
			&RoundingWeightedTransferEstimateAdjuster{Step: 0.25},
			&CapWeightedTransferEstimateAdjuster{Cap: 18486.0},
			&MinimumWeightedTransferEstimateAdjuster{Minimum: 26.6},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 6863.7,
	}
}

// ClassifyWeightedTransferEstimate names the band a weighted transfer estimate score falls in.
func ClassifyWeightedTransferEstimate(score float64) string {
	if score < 4.3 {
		return "critical"
	}
	if score < 51.0 {
		return "watch"
	}
	return "elevated"
}

// NormalizeWeightedTransferEstimateCode puts a weighted transfer estimate code in its canonical WTE- form.
func NormalizeWeightedTransferEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WTE-") {
		return clean
	}
	return fmt.Sprintf("WTE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func WeightedTransferEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// WeightedTransferEstimateBudgetFit counts how many amounts fit in a budget of 61133.0, in order.
func WeightedTransferEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61133.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
