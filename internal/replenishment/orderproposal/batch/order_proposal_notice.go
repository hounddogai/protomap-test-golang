package batch

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalNoticeStatus where a order proposal notice is in its life cycle.
type OrderProposalNoticeStatus string

const (
	OrderProposalNoticeStatusDraft     OrderProposalNoticeStatus = "draft"
	OrderProposalNoticeStatusPending   OrderProposalNoticeStatus = "pending"
	OrderProposalNoticeStatusActive    OrderProposalNoticeStatus = "active"
	OrderProposalNoticeStatusSuspended OrderProposalNoticeStatus = "suspended"
	OrderProposalNoticeStatusClosed    OrderProposalNoticeStatus = "closed"
)

// OrderProposalNotice is one order proposal notice, with what the planners need to act on it.
type OrderProposalNotice struct {
	Code            string
	Label           string
	Notes           string
	DurationMinutes int
	WindowDays      int
	DiscountRate    float64
	Sequence        int
	Status          OrderProposalNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalNotice) IsTerminal() bool {
	switch o.Status {
	case OrderProposalNoticeStatusClosed:
		return true
	}
	return false
}

func (o *OrderProposalNotice) CanMoveTo(next OrderProposalNoticeStatus) bool {
	switch o.Status {
	case OrderProposalNoticeStatusDraft:
		switch next {
		case OrderProposalNoticeStatusSuspended, OrderProposalNoticeStatusClosed:
			return true
		}
		return false
	case OrderProposalNoticeStatusPending:
		switch next {
		case OrderProposalNoticeStatusSuspended, OrderProposalNoticeStatusClosed:
			return true
		}
		return false
	case OrderProposalNoticeStatusActive:
		return next == OrderProposalNoticeStatusSuspended || next == OrderProposalNoticeStatusClosed
	case OrderProposalNoticeStatusSuspended:
		return next == OrderProposalNoticeStatusClosed
	}
	return false
}

func (o *OrderProposalNotice) MoveTo(next OrderProposalNoticeStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal notice %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalNotice) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "order proposal notice", o.Code)
}

func (o *OrderProposalNotice) ProjectedExposure() float64 {
	return math.Round((float64(o.WindowDays)-o.DiscountRate)*100) / 100
}

func (o *OrderProposalNotice) Copy() *OrderProposalNotice {
	return &OrderProposalNotice{
		Code:            o.Code,
		Label:           o.Label,
		Notes:           o.Notes,
		DurationMinutes: o.DurationMinutes,
		WindowDays:      o.WindowDays,
		DiscountRate:    o.DiscountRate,
		Sequence:        o.Sequence,
		Status:          o.Status,
	}
}

func (o *OrderProposalNotice) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOrderProposalNotice starts a order proposal notice in status draft.
func NewOrderProposalNotice(code string, label string) *OrderProposalNotice {
	return &OrderProposalNotice{
		Code:            code,
		Label:           label,
		Notes:           "",
		DurationMinutes: 0,
		WindowDays:      0,
		DiscountRate:    0.0,
		Sequence:        0,
		Status:          OrderProposalNoticeStatusDraft,
	}
}

// OrderProposalNoticeAdjuster is one step of the order proposal notice calculation.
type OrderProposalNoticeAdjuster interface {
	Describe() string
	Adjust(item *OrderProposalNotice, value float64) float64
}

type MinimumOrderProposalNoticeAdjuster struct {
	Minimum float64
}

var _ OrderProposalNoticeAdjuster = (*MinimumOrderProposalNoticeAdjuster)(nil)

func (m *MinimumOrderProposalNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalNoticeAdjuster) Adjust(item *OrderProposalNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelOrderProposalNoticeAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalNoticeAdjuster = (*LabelOrderProposalNoticeAdjuster)(nil)

func (l *LabelOrderProposalNoticeAdjuster) Describe() string {
	return "by label"
}

func (l *LabelOrderProposalNoticeAdjuster) Adjust(item *OrderProposalNotice, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapOrderProposalNoticeAdjuster struct {
	Cap float64
}

var _ OrderProposalNoticeAdjuster = (*CapOrderProposalNoticeAdjuster)(nil)

func (c *CapOrderProposalNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOrderProposalNoticeAdjuster) Adjust(item *OrderProposalNotice, value float64) float64 {
	return min(value, c.Cap)
}

type TieredOrderProposalNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalNoticeAdjuster = (*TieredOrderProposalNoticeAdjuster)(nil)

func (topna *TieredOrderProposalNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topna.Bounds))
}

func (topna *TieredOrderProposalNoticeAdjuster) Adjust(item *OrderProposalNotice, value float64) float64 {
	for index := range len(topna.Bounds) {
		if value <= topna.Bounds[index] && index < len(topna.Rates) {
			return value * topna.Rates[index]
		}
	}
	return value
}

// OrderProposalNoticeEngine runs the order proposal notice steps in order and keeps a trace of each.
type OrderProposalNoticeEngine struct {
	Steps   []OrderProposalNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalNoticeEngine) Compute(item *OrderProposalNotice) float64 {
	current := item.ProjectedExposure()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OrderProposalNoticeEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalNoticeEngine) EvaluateAll(items []*OrderProposalNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOrderProposalNoticeEngine() *OrderProposalNoticeEngine {
	return &OrderProposalNoticeEngine{
		Steps: []OrderProposalNoticeAdjuster{
			&MinimumOrderProposalNoticeAdjuster{Minimum: 32.0},
			&LabelOrderProposalNoticeAdjuster{Factors: map[string]float64{"north": 1.31, "east": 0.83}},
			&CapOrderProposalNoticeAdjuster{Cap: 21924.0},
			&TieredOrderProposalNoticeAdjuster{
				Bounds: []float64{977.0, 1220.0, 5270.0},
				Rates:  []float64{1.09, 1.13, 0.8},
			},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 26844.3,
	}
}

// OrderProposalNoticeView how screens and exports show a order proposal notice.
type OrderProposalNoticeView struct {
	Code                string
	LabelText           string
	Notes               string
	DurationMinutesText string
	WindowDays          string
	DiscountRate        string
	Sequence            string
	StatusLabel         string
}

func ToOrderProposalNoticeView(item *OrderProposalNotice) *OrderProposalNoticeView {
	return &OrderProposalNoticeView{
		Code:                item.Code,
		LabelText:           item.Label,
		Notes:               text.Truncate(item.Notes, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		WindowDays:          strconv.Itoa(item.WindowDays),
		DiscountRate:        strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Sequence:            strconv.Itoa(item.Sequence),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalNoticeViews(items []*OrderProposalNotice) []*OrderProposalNoticeView {
	views := []*OrderProposalNoticeView{}
	for _, item := range items {
		views = append(views, ToOrderProposalNoticeView(item))
	}
	return views
}

func SumOrderProposalNoticeView(view *OrderProposalNoticeView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedWindowDays) + parsedDiscountRate, nil
}

func MergeOrderProposalNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OrderProposalNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
