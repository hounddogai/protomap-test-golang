// Package reservation holds the stylist reservation records of clienteling's stylist work, and the rules,
// stores, and calculations around them.
package reservation

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistReservationStatus where a stylist reservation is in its life cycle.
type StylistReservationStatus string

const (
	StylistReservationStatusIdle     StylistReservationStatus = "idle"
	StylistReservationStatusWarming  StylistReservationStatus = "warming"
	StylistReservationStatusReady    StylistReservationStatus = "ready"
	StylistReservationStatusDraining StylistReservationStatus = "draining"
	StylistReservationStatusStopped  StylistReservationStatus = "stopped"
)

// StylistReservation is a stylist reservation as the stylist team keeps it.
type StylistReservation struct {
	Code         string
	Label        string
	Active       bool
	LeadTimeDays int
	EndsAt       int
	Brand        string
	ListPrice    float64
	Status       StylistReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistReservation) IsTerminal() bool {
	switch s.Status {
	case StylistReservationStatusStopped:
		return true
	}
	return false
}

func (s *StylistReservation) CanMoveTo(next StylistReservationStatus) bool {
	switch s.Status {
	case StylistReservationStatusIdle:
		return next == StylistReservationStatusReady
	case StylistReservationStatusWarming:
		return next == StylistReservationStatusStopped
	case StylistReservationStatusReady:
		return next == StylistReservationStatusDraining || next == StylistReservationStatusStopped
	case StylistReservationStatusDraining:
		switch next {
		case StylistReservationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StylistReservation) MoveTo(next StylistReservationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist reservation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *StylistReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "stylist reservation", s.Code)
}

func (s *StylistReservation) ProjectedExposure() float64 {
	return math.Round(s.ListPrice*float64(s.EndsAt)*100) / 100
}

func (s *StylistReservation) Copy() *StylistReservation {
	return &StylistReservation{
		Code:         s.Code,
		Label:        s.Label,
		Active:       s.Active,
		LeadTimeDays: s.LeadTimeDays,
		EndsAt:       s.EndsAt,
		Brand:        s.Brand,
		ListPrice:    s.ListPrice,
		Status:       s.Status,
	}
}

func (s *StylistReservation) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStylistReservation starts a stylist reservation in status idle.
func NewStylistReservation(code string, label string) *StylistReservation {
	return &StylistReservation{
		Code:         code,
		Label:        label,
		Active:       false,
		LeadTimeDays: 0,
		EndsAt:       0,
		Brand:        "",
		ListPrice:    0.0,
		Status:       StylistReservationStatusIdle,
	}
}

// StylistReservationStep is one step of the stylist reservation calculation.
type StylistReservationStep interface {
	Describe() string
	Adjust(item *StylistReservation, value float64) float64
}

type MinimumStylistReservationAdjuster struct {
	Minimum float64
}

var _ StylistReservationStep = (*MinimumStylistReservationAdjuster)(nil)

func (m *MinimumStylistReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistReservationAdjuster) Adjust(item *StylistReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentStylistReservationAdjuster struct {
	Percent float64
}

var _ StylistReservationStep = (*PercentStylistReservationAdjuster)(nil)

func (p *PercentStylistReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistReservationAdjuster) Adjust(item *StylistReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedStylistReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistReservationStep = (*FlaggedStylistReservationAdjuster)(nil)

func (f *FlaggedStylistReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistReservationAdjuster) Adjust(item *StylistReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingStylistReservationAdjuster struct {
	Step float64
}

var _ StylistReservationStep = (*RoundingStylistReservationAdjuster)(nil)

func (r *RoundingStylistReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistReservationAdjuster) Adjust(item *StylistReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type StylistReservationLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ StylistReservationStep = (*StylistReservationLeadTimeDaysOffsetAdjuster)(nil)

func (s *StylistReservationLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", s.Weight)
}

func (s *StylistReservationLeadTimeDaysOffsetAdjuster) Adjust(item *StylistReservation, value float64) float64 {
	return value + float64(item.LeadTimeDays)*s.Weight
}

type CapStylistReservationAdjuster struct {
	Cap float64
}

var _ StylistReservationStep = (*CapStylistReservationAdjuster)(nil)

func (c *CapStylistReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistReservationAdjuster) Adjust(item *StylistReservation, value float64) float64 {
	return min(value, c.Cap)
}

// StylistReservationEngine runs the stylist reservation steps in order and keeps a trace of each.
type StylistReservationEngine struct {
	Steps   []StylistReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistReservationEngine) Compute(item *StylistReservation) float64 {
	current := item.ProjectedExposure()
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

func (s *StylistReservationEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistReservationEngine) EvaluateAll(items []*StylistReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistReservationEngine(flagsValue *flags.Registry) *StylistReservationEngine {
	return &StylistReservationEngine{
		Steps: []StylistReservationStep{
			&MinimumStylistReservationAdjuster{Minimum: 29.4},
			&PercentStylistReservationAdjuster{Percent: 20.7},
			&FlaggedStylistReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "stylist-reservation-rolling",
				Percent: -5.7,
			},
			&RoundingStylistReservationAdjuster{Step: 0.25},
			&StylistReservationLeadTimeDaysOffsetAdjuster{Weight: 1.26},
			&CapStylistReservationAdjuster{Cap: 3616.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 77514.3,
	}
}

// StylistReservationView how screens and exports show a stylist reservation.
type StylistReservationView struct {
	Code             string
	LabelText        string
	Active           string
	LeadTimeDaysText string
	EndsAt           string
	Brand            string
	ListPrice        string
	StatusLabel      string
}

func ToStylistReservationView(item *StylistReservation) *StylistReservationView {
	return &StylistReservationView{
		Code:             item.Code,
		LabelText:        text.Truncate(item.Label, 40),
		Active:           fmt.Sprintf("%v", item.Active),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		EndsAt:           strconv.Itoa(item.EndsAt),
		Brand:            item.Brand,
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToStylistReservationViews(items []*StylistReservation) []*StylistReservationView {
	views := []*StylistReservationView{}
	for _, item := range items {
		views = append(views, ToStylistReservationView(item))
	}
	return views
}

func SumStylistReservationView(view *StylistReservationView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedEndsAt) + parsedListPrice, nil
}

// StylistReservationBudgetFit counts how many amounts fit in a budget of 86733.0, in order.
func StylistReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86733.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StylistReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
