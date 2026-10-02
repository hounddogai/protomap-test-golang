// Package entry holds the seller tier entry records of marketplace's seller tier work, and the rules, stores,
// and calculations around them.
package entry

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierEntryStatus where a seller tier entry is in its life cycle.
type SellerTierEntryStatus string

const (
	SellerTierEntryStatusOpen     SellerTierEntryStatus = "open"
	SellerTierEntryStatusInReview SellerTierEntryStatus = "in_review"
	SellerTierEntryStatusResolved SellerTierEntryStatus = "resolved"
	SellerTierEntryStatusReopened SellerTierEntryStatus = "reopened"
	SellerTierEntryStatusArchived SellerTierEntryStatus = "archived"
)

// SellerTierEntry is one seller tier entry, with what the planners need to act on it.
type SellerTierEntry struct {
	Code       string
	Name       string
	Quantity   int
	EndsAt     int
	MarginRate float64
	UpdatedAt  int
	Segment    string
	Visible    bool
	ShelfCode  string
	Limit      int
	Status     SellerTierEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierEntry) IsTerminal() bool {
	switch s.Status {
	case SellerTierEntryStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierEntry) CanMoveTo(next SellerTierEntryStatus) bool {
	switch s.Status {
	case SellerTierEntryStatusOpen:
		return next == SellerTierEntryStatusReopened
	case SellerTierEntryStatusInReview:
		return next == SellerTierEntryStatusResolved
	case SellerTierEntryStatusResolved:
		return next == SellerTierEntryStatusArchived
	case SellerTierEntryStatusReopened:
		return next == SellerTierEntryStatusArchived
	}
	return false
}

func (s *SellerTierEntry) MoveTo(next SellerTierEntryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier entry %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierEntry) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *SellerTierEntry) ProjectedExposure() float64 {
	return math.Round((float64(s.UpdatedAt)+float64(s.Quantity))*100) / 100
}

func (s *SellerTierEntry) Copy() *SellerTierEntry {
	return &SellerTierEntry{
		Code:       s.Code,
		Name:       s.Name,
		Quantity:   s.Quantity,
		EndsAt:     s.EndsAt,
		MarginRate: s.MarginRate,
		UpdatedAt:  s.UpdatedAt,
		Segment:    s.Segment,
		Visible:    s.Visible,
		ShelfCode:  s.ShelfCode,
		Limit:      s.Limit,
		Status:     s.Status,
	}
}

func (s *SellerTierEntry) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSellerTierEntry starts a seller tier entry in status open.
func NewSellerTierEntry(code string, name string) *SellerTierEntry {
	return &SellerTierEntry{
		Code:       code,
		Name:       name,
		Quantity:   0,
		EndsAt:     0,
		MarginRate: 0.0,
		UpdatedAt:  0,
		Segment:    "",
		Visible:    false,
		ShelfCode:  "",
		Limit:      0,
		Status:     SellerTierEntryStatusOpen,
	}
}

// SellerTierEntryFactor is one step of the seller tier entry calculation.
type SellerTierEntryFactor interface {
	Describe() string
	Adjust(item *SellerTierEntry, value float64) float64
}

type SegmentSellerTierEntryAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierEntryFactor = (*SegmentSellerTierEntryAdjuster)(nil)

func (s *SegmentSellerTierEntryAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentSellerTierEntryAdjuster) Adjust(item *SellerTierEntry, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingSellerTierEntryAdjuster struct {
	Step float64
}

var _ SellerTierEntryFactor = (*RoundingSellerTierEntryAdjuster)(nil)

func (r *RoundingSellerTierEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierEntryAdjuster) Adjust(item *SellerTierEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentSellerTierEntryAdjuster struct {
	Percent float64
}

var _ SellerTierEntryFactor = (*PercentSellerTierEntryAdjuster)(nil)

func (p *PercentSellerTierEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierEntryAdjuster) Adjust(item *SellerTierEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SellerTierEntryUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierEntryFactor = (*SellerTierEntryUpdatedAtOffsetAdjuster)(nil)

func (s *SellerTierEntryUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", s.Weight)
}

func (s *SellerTierEntryUpdatedAtOffsetAdjuster) Adjust(item *SellerTierEntry, value float64) float64 {
	return value + float64(item.UpdatedAt)*s.Weight
}

// SellerTierEntryEngine runs the seller tier entry steps in order and keeps a trace of each.
type SellerTierEntryEngine struct {
	Steps   []SellerTierEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierEntryEngine) Compute(item *SellerTierEntry) float64 {
	current := item.ProjectedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierEntryEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierEntryEngine) EvaluateAll(items []*SellerTierEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierEntryEngine() *SellerTierEntryEngine {
	return &SellerTierEntryEngine{
		Steps: []SellerTierEntryFactor{
			&SegmentSellerTierEntryAdjuster{
				Factors: map[string]float64{"online": 1.36, "south": 1.31, "west": 1.26},
			},
			&RoundingSellerTierEntryAdjuster{Step: 0.25},
			&PercentSellerTierEntryAdjuster{Percent: 22.6},
			&SellerTierEntryUpdatedAtOffsetAdjuster{Weight: 1.17},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 53390.3,
	}
}

func SellerTierEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeSellerTierEntryCode puts a seller tier entry code in its canonical STE- form.
func NormalizeSellerTierEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STE-") {
		return clean
	}
	return fmt.Sprintf("STE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// SellerTierEntryBudgetFit counts how many amounts fit in a budget of 70023.0, in order.
func SellerTierEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70023.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
