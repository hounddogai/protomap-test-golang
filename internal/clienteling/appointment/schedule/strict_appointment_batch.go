package schedule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictAppointmentBatchStatus where a strict appointment batch is in its life cycle.
type StrictAppointmentBatchStatus string

const (
	StrictAppointmentBatchStatusNew     StrictAppointmentBatchStatus = "new"
	StrictAppointmentBatchStatusQueued  StrictAppointmentBatchStatus = "queued"
	StrictAppointmentBatchStatusRunning StrictAppointmentBatchStatus = "running"
	StrictAppointmentBatchStatusDone    StrictAppointmentBatchStatus = "done"
	StrictAppointmentBatchStatusFailed  StrictAppointmentBatchStatus = "failed"
)

// StrictAppointmentBatch is one strict appointment batch, with what the planners need to act on it.
type StrictAppointmentBatch struct {
	Code         string
	Label        string
	Score        float64
	Region       string
	OwnerID      string
	Ratio        float64
	FloorValue   float64
	Notes        string
	Pinned       bool
	Category     string
	ContactEmail string
	Status       StrictAppointmentBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictAppointmentBatch) IsTerminal() bool {
	switch s.Status {
	case StrictAppointmentBatchStatusFailed:
		return true
	}
	return false
}

func (s *StrictAppointmentBatch) CanMoveTo(next StrictAppointmentBatchStatus) bool {
	switch s.Status {
	case StrictAppointmentBatchStatusNew:
		switch next {
		case StrictAppointmentBatchStatusFailed:
			return true
		}
		return false
	case StrictAppointmentBatchStatusQueued:
		switch next {
		case StrictAppointmentBatchStatusFailed:
			return true
		}
		return false
	case StrictAppointmentBatchStatusRunning:
		return next == StrictAppointmentBatchStatusDone || next == StrictAppointmentBatchStatusFailed
	case StrictAppointmentBatchStatusDone:
		switch next {
		case StrictAppointmentBatchStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *StrictAppointmentBatch) MoveTo(next StrictAppointmentBatchStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict appointment batch %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictAppointmentBatch) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *StrictAppointmentBatch) ProjectedValue() float64 {
	return math.Round(s.Ratio*s.FloorValue*100) / 100
}

func (s *StrictAppointmentBatch) Copy() *StrictAppointmentBatch {
	return &StrictAppointmentBatch{
		Code:         s.Code,
		Label:        s.Label,
		Score:        s.Score,
		Region:       s.Region,
		OwnerID:      s.OwnerID,
		Ratio:        s.Ratio,
		FloorValue:   s.FloorValue,
		Notes:        s.Notes,
		Pinned:       s.Pinned,
		Category:     s.Category,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *StrictAppointmentBatch) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewStrictAppointmentBatch starts a strict appointment batch in status new.
func NewStrictAppointmentBatch(code string, label string) *StrictAppointmentBatch {
	return &StrictAppointmentBatch{
		Code:         code,
		Label:        label,
		Score:        0.0,
		Region:       "",
		OwnerID:      "",
		Ratio:        0.0,
		FloorValue:   0.0,
		Notes:        "",
		Pinned:       false,
		Category:     "",
		ContactEmail: "",
		Status:       StrictAppointmentBatchStatusNew,
	}
}

// StrictAppointmentBatchRule is a rule a strict appointment batch must pass. Check returns its problems, or
// none.
type StrictAppointmentBatchRule interface {
	Check(item *StrictAppointmentBatch) []string
}

type StrictAppointmentBatchPinnedGuardRule struct {
	Limit float64
}

var _ StrictAppointmentBatchRule = (*StrictAppointmentBatchPinnedGuardRule)(nil)

func (s *StrictAppointmentBatchPinnedGuardRule) Check(item *StrictAppointmentBatch) []string {
	if item.Pinned && item.Score > s.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while pinned", item.Score, s.Limit)}
	}
	return []string{}
}

type StrictAppointmentBatchRequiredCodeRule struct {
	Message string
}

var _ StrictAppointmentBatchRule = (*StrictAppointmentBatchRequiredCodeRule)(nil)

func (s *StrictAppointmentBatchRequiredCodeRule) Check(item *StrictAppointmentBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictAppointmentBatchRequiredOwnerIDRule struct {
	Message string
}

var _ StrictAppointmentBatchRule = (*StrictAppointmentBatchRequiredOwnerIDRule)(nil)

func (s *StrictAppointmentBatchRequiredOwnerIDRule) Check(item *StrictAppointmentBatch) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictAppointmentBatchFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ StrictAppointmentBatchRule = (*StrictAppointmentBatchFloorValueRangeRule)(nil)

func (s *StrictAppointmentBatchFloorValueRangeRule) Check(item *StrictAppointmentBatch) []string {
	value := item.FloorValue
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// StrictAppointmentBatchValidator runs every rule of a strict appointment batch.
type StrictAppointmentBatchValidator struct {
	Rules []StrictAppointmentBatchRule
}

func (s *StrictAppointmentBatchValidator) Validate(item *StrictAppointmentBatch) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StrictAppointmentBatchValidator) RequireValid(item *StrictAppointmentBatch) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictAppointmentBatchValidator) ValidateAll(items []*StrictAppointmentBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictAppointmentBatchValidator() *StrictAppointmentBatchValidator {
	return &StrictAppointmentBatchValidator{
		Rules: []StrictAppointmentBatchRule{
			&StrictAppointmentBatchPinnedGuardRule{Limit: 3.6},
			&StrictAppointmentBatchRequiredCodeRule{Message: "strict appointment batch needs this field"},
			&StrictAppointmentBatchRequiredOwnerIDRule{Message: "strict appointment batch needs this field"},
			&StrictAppointmentBatchFloorValueRangeRule{Min: 7.6, Max: 1172.3},
		},
	}
}

// StrictAppointmentBatchModifier is one step of the strict appointment batch calculation.
type StrictAppointmentBatchModifier interface {
	Describe() string
	Adjust(item *StrictAppointmentBatch, value float64) float64
}

type RegionStrictAppointmentBatchAdjuster struct {
	Factors map[string]float64
}

var _ StrictAppointmentBatchModifier = (*RegionStrictAppointmentBatchAdjuster)(nil)

func (r *RegionStrictAppointmentBatchAdjuster) Describe() string {
	return "by region"
}

func (r *RegionStrictAppointmentBatchAdjuster) Adjust(item *StrictAppointmentBatch, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumStrictAppointmentBatchAdjuster struct {
	Minimum float64
}

var _ StrictAppointmentBatchModifier = (*MinimumStrictAppointmentBatchAdjuster)(nil)

func (m *MinimumStrictAppointmentBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictAppointmentBatchAdjuster) Adjust(item *StrictAppointmentBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type StrictAppointmentBatchScoreOffsetAdjuster struct {
	Weight float64
}

var _ StrictAppointmentBatchModifier = (*StrictAppointmentBatchScoreOffsetAdjuster)(nil)

func (s *StrictAppointmentBatchScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *StrictAppointmentBatchScoreOffsetAdjuster) Adjust(item *StrictAppointmentBatch, value float64) float64 {
	return value + item.Score*s.Weight
}

type PercentStrictAppointmentBatchAdjuster struct {
	Percent float64
}

var _ StrictAppointmentBatchModifier = (*PercentStrictAppointmentBatchAdjuster)(nil)

func (p *PercentStrictAppointmentBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictAppointmentBatchAdjuster) Adjust(item *StrictAppointmentBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredStrictAppointmentBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictAppointmentBatchModifier = (*TieredStrictAppointmentBatchAdjuster)(nil)

func (tsaba *TieredStrictAppointmentBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaba.Bounds))
}

func (tsaba *TieredStrictAppointmentBatchAdjuster) Adjust(item *StrictAppointmentBatch, value float64) float64 {
	for index := range len(tsaba.Bounds) {
		if value <= tsaba.Bounds[index] && index < len(tsaba.Rates) {
			return value * tsaba.Rates[index]
		}
	}
	return value
}

// StrictAppointmentBatchEngine runs the strict appointment batch steps in order and keeps a trace of each.
type StrictAppointmentBatchEngine struct {
	Steps   []StrictAppointmentBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictAppointmentBatchEngine) Compute(item *StrictAppointmentBatch) float64 {
	current := item.ProjectedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StrictAppointmentBatchEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictAppointmentBatchEngine) EvaluateAll(items []*StrictAppointmentBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictAppointmentBatchEngine() *StrictAppointmentBatchEngine {
	return &StrictAppointmentBatchEngine{
		Steps: []StrictAppointmentBatchModifier{
			&RegionStrictAppointmentBatchAdjuster{Factors: map[string]float64{"online": 0.88}},
			&MinimumStrictAppointmentBatchAdjuster{Minimum: 34.9},
			&StrictAppointmentBatchScoreOffsetAdjuster{Weight: 1.49},
			&PercentStrictAppointmentBatchAdjuster{Percent: -1.8},
			&TieredStrictAppointmentBatchAdjuster{
				Bounds: []float64{1679.0, 5448.0, 8864.0, 9457.0},
				Rates:  []float64{0.82, 0.83, 1.13, 0.94},
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 70265.7,
	}
}

// ClassifyStrictAppointmentBatch names the band a strict appointment batch score falls in.
func ClassifyStrictAppointmentBatch(score float64) string {
	if score < 3.6 {
		return "minimal"
	}
	if score < 19.8 {
		return "elevated"
	}
	if score < 38.6 {
		return "ok"
	}
	return "high"
}

func MergeStrictAppointmentBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// StrictAppointmentBatchBudgetFit counts how many amounts fit in a budget of 68055.0, in order.
func StrictAppointmentBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68055.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
