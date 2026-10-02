// Package batch holds the shift batch records of storeops's shift work, and the rules, stores, and
// calculations around them.
package batch

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftBatchStatus where a shift batch is in its life cycle.
type ShiftBatchStatus string

const (
	ShiftBatchStatusOpen     ShiftBatchStatus = "open"
	ShiftBatchStatusInReview ShiftBatchStatus = "in_review"
	ShiftBatchStatusResolved ShiftBatchStatus = "resolved"
	ShiftBatchStatusReopened ShiftBatchStatus = "reopened"
	ShiftBatchStatusArchived ShiftBatchStatus = "archived"
)

// ShiftBatch is one shift batch, with what the planners need to act on it.
type ShiftBatch struct {
	Code         string
	Label        string
	Pinned       bool
	BasketSize   int
	Segment      string
	Margin       float64
	DiscountRate float64
	Locale       string
	Status       ShiftBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftBatch) IsTerminal() bool {
	switch s.Status {
	case ShiftBatchStatusArchived:
		return true
	}
	return false
}

func (s *ShiftBatch) CanMoveTo(next ShiftBatchStatus) bool {
	switch s.Status {
	case ShiftBatchStatusOpen:
		switch next {
		case ShiftBatchStatusInReview, ShiftBatchStatusReopened:
			return true
		}
		return false
	case ShiftBatchStatusInReview:
		switch next {
		case ShiftBatchStatusArchived:
			return true
		}
		return false
	case ShiftBatchStatusResolved:
		return next == ShiftBatchStatusReopened || next == ShiftBatchStatusArchived
	case ShiftBatchStatusReopened:
		return next == ShiftBatchStatusArchived
	}
	return false
}

func (s *ShiftBatch) MoveTo(next ShiftBatchStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift batch %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftBatch) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShiftBatch) WeightedLoad() float64 {
	return math.Round((float64(s.BasketSize)-s.DiscountRate)*100) / 100
}

func (s *ShiftBatch) Copy() *ShiftBatch {
	return &ShiftBatch{
		Code:         s.Code,
		Label:        s.Label,
		Pinned:       s.Pinned,
		BasketSize:   s.BasketSize,
		Segment:      s.Segment,
		Margin:       s.Margin,
		DiscountRate: s.DiscountRate,
		Locale:       s.Locale,
		Status:       s.Status,
	}
}

func (s *ShiftBatch) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewShiftBatch starts a shift batch in status open.
func NewShiftBatch(code string, label string) *ShiftBatch {
	return &ShiftBatch{
		Code:         code,
		Label:        label,
		Pinned:       false,
		BasketSize:   0,
		Segment:      "",
		Margin:       0.0,
		DiscountRate: 0.0,
		Locale:       "",
		Status:       ShiftBatchStatusOpen,
	}
}

// ShiftBatchAdjuster is one step of the shift batch calculation.
type ShiftBatchAdjuster interface {
	Describe() string
	Adjust(item *ShiftBatch, value float64) float64
}

type FlaggedShiftBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftBatchAdjuster = (*FlaggedShiftBatchAdjuster)(nil)

func (f *FlaggedShiftBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftBatchAdjuster) Adjust(item *ShiftBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumShiftBatchAdjuster struct {
	Minimum float64
}

var _ ShiftBatchAdjuster = (*MinimumShiftBatchAdjuster)(nil)

func (m *MinimumShiftBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftBatchAdjuster) Adjust(item *ShiftBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentShiftBatchAdjuster struct {
	Percent float64
}

var _ ShiftBatchAdjuster = (*PercentShiftBatchAdjuster)(nil)

func (p *PercentShiftBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftBatchAdjuster) Adjust(item *ShiftBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ShiftBatchEngine runs the shift batch steps in order and keeps a trace of each.
type ShiftBatchEngine struct {
	Steps   []ShiftBatchAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftBatchEngine) Price(item *ShiftBatch) float64 {
	current := item.WeightedLoad()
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

func (s *ShiftBatchEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftBatchEngine) EvaluateAll(items []*ShiftBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShiftBatchEngine(flagsValue *flags.Registry) *ShiftBatchEngine {
	return &ShiftBatchEngine{
		Steps: []ShiftBatchAdjuster{
			&FlaggedShiftBatchAdjuster{Flags: flagsValue, Flag: "shift-batch-global", Percent: 4.3},
			&MinimumShiftBatchAdjuster{Minimum: 46.7},
			&PercentShiftBatchAdjuster{Percent: -22.9},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 44747.8,
	}
}

func ShiftBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ShiftBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
