package slot

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardBatchStatus where a scorecard batch is in its life cycle.
type ScorecardBatchStatus string

const (
	ScorecardBatchStatusOpen     ScorecardBatchStatus = "open"
	ScorecardBatchStatusInReview ScorecardBatchStatus = "in_review"
	ScorecardBatchStatusResolved ScorecardBatchStatus = "resolved"
	ScorecardBatchStatusReopened ScorecardBatchStatus = "reopened"
	ScorecardBatchStatusArchived ScorecardBatchStatus = "archived"
)

// ScorecardBatch is a scorecard batch. Its code is unique within a tenant.
type ScorecardBatch struct {
	Code       string
	Label      string
	Channel    string
	Version    int
	StartsAt   int
	VendorID   string
	Attributes map[string]string
	Unit       string
	Quantity   int
	Status     ScorecardBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardBatch) IsTerminal() bool {
	switch s.Status {
	case ScorecardBatchStatusArchived:
		return true
	}
	return false
}

func (s *ScorecardBatch) CanMoveTo(next ScorecardBatchStatus) bool {
	switch s.Status {
	case ScorecardBatchStatusOpen:
		return next == ScorecardBatchStatusResolved
	case ScorecardBatchStatusInReview:
		return next == ScorecardBatchStatusReopened || next == ScorecardBatchStatusArchived
	case ScorecardBatchStatusResolved:
		switch next {
		case ScorecardBatchStatusReopened:
			return true
		}
		return false
	case ScorecardBatchStatusReopened:
		switch next {
		case ScorecardBatchStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardBatch) MoveTo(next ScorecardBatchStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard batch %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *ScorecardBatch) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard batch", s.Code)
}

func (s *ScorecardBatch) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *ScorecardBatch) AdjustedExposure() float64 {
	return math.Round((float64(s.Quantity)-float64(s.StartsAt))*100) / 100
}

func (s *ScorecardBatch) Copy() *ScorecardBatch {
	return &ScorecardBatch{
		Code:       s.Code,
		Label:      s.Label,
		Channel:    s.Channel,
		Version:    s.Version,
		StartsAt:   s.StartsAt,
		VendorID:   s.VendorID,
		Attributes: s.Attributes,
		Unit:       s.Unit,
		Quantity:   s.Quantity,
		Status:     s.Status,
	}
}

func (s *ScorecardBatch) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewScorecardBatch starts a scorecard batch in status open.
func NewScorecardBatch(code string, label string) *ScorecardBatch {
	return &ScorecardBatch{
		Code:       code,
		Label:      label,
		Channel:    "",
		Version:    0,
		StartsAt:   0,
		VendorID:   "",
		Attributes: map[string]string{},
		Unit:       "",
		Quantity:   0,
		Status:     ScorecardBatchStatusOpen,
	}
}

// ScorecardBatchAdjuster is one step of the scorecard batch calculation.
type ScorecardBatchAdjuster interface {
	Describe() string
	Adjust(item *ScorecardBatch, value float64) float64
}

type CapScorecardBatchAdjuster struct {
	Cap float64
}

var _ ScorecardBatchAdjuster = (*CapScorecardBatchAdjuster)(nil)

func (c *CapScorecardBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardBatchAdjuster) Adjust(item *ScorecardBatch, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingScorecardBatchAdjuster struct {
	Step float64
}

var _ ScorecardBatchAdjuster = (*RoundingScorecardBatchAdjuster)(nil)

func (r *RoundingScorecardBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardBatchAdjuster) Adjust(item *ScorecardBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ChannelScorecardBatchAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardBatchAdjuster = (*ChannelScorecardBatchAdjuster)(nil)

func (c *ChannelScorecardBatchAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelScorecardBatchAdjuster) Adjust(item *ScorecardBatch, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ScorecardBatchStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardBatchAdjuster = (*ScorecardBatchStartsAtOffsetAdjuster)(nil)

func (s *ScorecardBatchStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", s.Weight)
}

func (s *ScorecardBatchStartsAtOffsetAdjuster) Adjust(item *ScorecardBatch, value float64) float64 {
	return value + float64(item.StartsAt)*s.Weight
}

type PercentScorecardBatchAdjuster struct {
	Percent float64
}

var _ ScorecardBatchAdjuster = (*PercentScorecardBatchAdjuster)(nil)

func (p *PercentScorecardBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardBatchAdjuster) Adjust(item *ScorecardBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumScorecardBatchAdjuster struct {
	Minimum float64
}

var _ ScorecardBatchAdjuster = (*MinimumScorecardBatchAdjuster)(nil)

func (m *MinimumScorecardBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardBatchAdjuster) Adjust(item *ScorecardBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScorecardBatchEngine runs the scorecard batch steps in order and keeps a trace of each.
type ScorecardBatchEngine struct {
	Steps   []ScorecardBatchAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardBatchEngine) Compute(item *ScorecardBatch) float64 {
	current := item.AdjustedExposure()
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

func (s *ScorecardBatchEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardBatchEngine) EvaluateAll(items []*ScorecardBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScorecardBatchEngine() *ScorecardBatchEngine {
	return &ScorecardBatchEngine{
		Steps: []ScorecardBatchAdjuster{
			&CapScorecardBatchAdjuster{Cap: 38836.0},
			&RoundingScorecardBatchAdjuster{Step: 1.0},
			&ChannelScorecardBatchAdjuster{Factors: map[string]float64{"online": 0.88}},
			&ScorecardBatchStartsAtOffsetAdjuster{Weight: 0.46},
			&PercentScorecardBatchAdjuster{Percent: 8.0},
			&MinimumScorecardBatchAdjuster{Minimum: 39.6},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 72544.1,
	}
}

// ProbeScorecardBatch runs the default retry policy against a probe that succeeds late.
func ProbeScorecardBatch() int {
	policy := retry.DefaultPolicy("scorecard-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ScorecardBatchBudgetFit counts how many amounts fit in a budget of 47443.0, in order.
func ScorecardBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47443.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
