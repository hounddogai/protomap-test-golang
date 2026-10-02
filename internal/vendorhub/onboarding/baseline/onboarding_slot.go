package baseline

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingSlotStatus where a onboarding slot is in its life cycle.
type OnboardingSlotStatus string

const (
	OnboardingSlotStatusDraft     OnboardingSlotStatus = "draft"
	OnboardingSlotStatusPending   OnboardingSlotStatus = "pending"
	OnboardingSlotStatusActive    OnboardingSlotStatus = "active"
	OnboardingSlotStatusSuspended OnboardingSlotStatus = "suspended"
	OnboardingSlotStatusClosed    OnboardingSlotStatus = "closed"
)

// OnboardingSlot is one onboarding slot, with what the planners need to act on it.
type OnboardingSlot struct {
	Code            string
	Title           string
	DurationMinutes int
	ExternalRef     string
	FloorValue      float64
	CreatedAt       int
	Checksum        string
	Notes           string
	EndsAt          int
	OwnerID         string
	Status          OnboardingSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingSlot) IsTerminal() bool {
	switch o.Status {
	case OnboardingSlotStatusClosed:
		return true
	}
	return false
}

func (o *OnboardingSlot) CanMoveTo(next OnboardingSlotStatus) bool {
	switch o.Status {
	case OnboardingSlotStatusDraft:
		return next == OnboardingSlotStatusClosed
	case OnboardingSlotStatusPending:
		return next == OnboardingSlotStatusActive
	case OnboardingSlotStatusActive:
		switch next {
		case OnboardingSlotStatusSuspended:
			return true
		}
		return false
	case OnboardingSlotStatusSuspended:
		return next == OnboardingSlotStatusClosed
	}
	return false
}

func (o *OnboardingSlot) MoveTo(next OnboardingSlotStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding slot %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingSlot) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Title)
}

func (o *OnboardingSlot) EffectiveLoad() float64 {
	return math.Round(o.FloorValue*float64(o.DurationMinutes)*100) / 100
}

func (o *OnboardingSlot) Copy() *OnboardingSlot {
	return &OnboardingSlot{
		Code:            o.Code,
		Title:           o.Title,
		DurationMinutes: o.DurationMinutes,
		ExternalRef:     o.ExternalRef,
		FloorValue:      o.FloorValue,
		CreatedAt:       o.CreatedAt,
		Checksum:        o.Checksum,
		Notes:           o.Notes,
		EndsAt:          o.EndsAt,
		OwnerID:         o.OwnerID,
		Status:          o.Status,
	}
}

func (o *OnboardingSlot) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingSlot starts a onboarding slot in status draft.
func NewOnboardingSlot(code string, title string) *OnboardingSlot {
	return &OnboardingSlot{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		ExternalRef:     "",
		FloorValue:      0.0,
		CreatedAt:       0,
		Checksum:        "",
		Notes:           "",
		EndsAt:          0,
		OwnerID:         "",
		Status:          OnboardingSlotStatusDraft,
	}
}

// OnboardingSlotStep is one step of the onboarding slot calculation.
type OnboardingSlotStep interface {
	Describe() string
	Adjust(item *OnboardingSlot, value float64) float64
}

type FlaggedOnboardingSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingSlotStep = (*FlaggedOnboardingSlotAdjuster)(nil)

func (f *FlaggedOnboardingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingSlotAdjuster) Adjust(item *OnboardingSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentOnboardingSlotAdjuster struct {
	Percent float64
}

var _ OnboardingSlotStep = (*PercentOnboardingSlotAdjuster)(nil)

func (p *PercentOnboardingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingSlotAdjuster) Adjust(item *OnboardingSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type OnboardingSlotFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingSlotStep = (*OnboardingSlotFloorValueOffsetAdjuster)(nil)

func (o *OnboardingSlotFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", o.Weight)
}

func (o *OnboardingSlotFloorValueOffsetAdjuster) Adjust(item *OnboardingSlot, value float64) float64 {
	return value + item.FloorValue*o.Weight
}

type MinimumOnboardingSlotAdjuster struct {
	Minimum float64
}

var _ OnboardingSlotStep = (*MinimumOnboardingSlotAdjuster)(nil)

func (m *MinimumOnboardingSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingSlotAdjuster) Adjust(item *OnboardingSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// OnboardingSlotEngine runs the onboarding slot steps in order and keeps a trace of each.
type OnboardingSlotEngine struct {
	Steps   []OnboardingSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingSlotEngine) Run(item *OnboardingSlot) float64 {
	current := item.EffectiveLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingSlotEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingSlotEngine) EvaluateAll(items []*OnboardingSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOnboardingSlotEngine(flagsValue *flags.Registry) *OnboardingSlotEngine {
	return &OnboardingSlotEngine{
		Steps: []OnboardingSlotStep{
			&FlaggedOnboardingSlotAdjuster{Flags: flagsValue, Flag: "onboarding-slot-regional", Percent: 5.4},
			&PercentOnboardingSlotAdjuster{Percent: -12.0},
			&OnboardingSlotFloorValueOffsetAdjuster{Weight: 1.98},
			&MinimumOnboardingSlotAdjuster{Minimum: 33.1},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 11234.9,
	}
}

// OnboardingSlotView how screens and exports show a onboarding slot.
type OnboardingSlotView struct {
	Code            string
	TitleText       string
	DurationMinutes string
	ExternalRef     string
	FloorValueText  string
	CreatedAt       string
	Checksum        string
	Notes           string
	EndsAtText      string
	OwnerIDText     string
	StatusLabel     string
}

func ToOnboardingSlotView(item *OnboardingSlot) *OnboardingSlotView {
	return &OnboardingSlotView{
		Code:            item.Code,
		TitleText:       item.Title,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		ExternalRef:     item.ExternalRef,
		FloorValueText:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		CreatedAt:       strconv.Itoa(item.CreatedAt),
		Checksum:        item.Checksum,
		Notes:           item.Notes,
		EndsAtText:      strconv.Itoa(item.EndsAt),
		OwnerIDText:     item.OwnerID,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingSlotViews(items []*OnboardingSlot) []*OnboardingSlotView {
	views := []*OnboardingSlotView{}
	for _, item := range items {
		views = append(views, ToOnboardingSlotView(item))
	}
	return views
}

func SumOnboardingSlotView(view *OnboardingSlotView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedFloorValue + float64(parsedCreatedAt), nil
}

// OnboardingSlotBudgetFit counts how many amounts fit in a budget of 34827.0, in order.
func OnboardingSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34827.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyOnboardingSlot names the band a onboarding slot score falls in.
func ClassifyOnboardingSlot(score float64) string {
	if score < 16.7 {
		return "high"
	}
	if score < 33.4 {
		return "medium"
	}
	if score < 76.9 {
		return "watch"
	}
	if score < 83.7 {
		return "ok"
	}
	return "elevated"
}

func OnboardingSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ProbeOnboardingSlot runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingSlot() int {
	policy := retry.DefaultPolicy("onboarding-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
