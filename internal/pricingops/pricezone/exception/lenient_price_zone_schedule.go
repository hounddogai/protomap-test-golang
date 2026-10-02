package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientPriceZoneScheduleStatus where a lenient price zone schedule is in its life cycle.
type LenientPriceZoneScheduleStatus string

const (
	LenientPriceZoneScheduleStatusIdle     LenientPriceZoneScheduleStatus = "idle"
	LenientPriceZoneScheduleStatusWarming  LenientPriceZoneScheduleStatus = "warming"
	LenientPriceZoneScheduleStatusReady    LenientPriceZoneScheduleStatus = "ready"
	LenientPriceZoneScheduleStatusDraining LenientPriceZoneScheduleStatus = "draining"
	LenientPriceZoneScheduleStatusStopped  LenientPriceZoneScheduleStatus = "stopped"
)

// LenientPriceZoneSchedule is one lenient price zone schedule, with what the planners need to act on it.
type LenientPriceZoneSchedule struct {
	Code       string
	Label      string
	Revision   int
	TaxCode    string
	Weight     float64
	Unit       string
	OwnerID    string
	Visible    bool
	BasketSize int
	BatchSize  int
	Attempts   int
	Status     LenientPriceZoneScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPriceZoneSchedule) IsTerminal() bool {
	switch l.Status {
	case LenientPriceZoneScheduleStatusStopped:
		return true
	}
	return false
}

func (l *LenientPriceZoneSchedule) CanMoveTo(next LenientPriceZoneScheduleStatus) bool {
	switch l.Status {
	case LenientPriceZoneScheduleStatusIdle:
		switch next {
		case LenientPriceZoneScheduleStatusDraining, LenientPriceZoneScheduleStatusStopped:
			return true
		}
		return false
	case LenientPriceZoneScheduleStatusWarming:
		switch next {
		case LenientPriceZoneScheduleStatusReady:
			return true
		}
		return false
	case LenientPriceZoneScheduleStatusReady:
		return next == LenientPriceZoneScheduleStatusDraining
	case LenientPriceZoneScheduleStatusDraining:
		return next == LenientPriceZoneScheduleStatusStopped
	}
	return false
}

func (l *LenientPriceZoneSchedule) MoveTo(next LenientPriceZoneScheduleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient price zone schedule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LenientPriceZoneSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient price zone schedule", l.Code)
}

func (l *LenientPriceZoneSchedule) WeightedTotal() float64 {
	return math.Round((float64(l.BasketSize)+float64(l.BatchSize))*100) / 100
}

func (l *LenientPriceZoneSchedule) Copy() *LenientPriceZoneSchedule {
	return &LenientPriceZoneSchedule{
		Code:       l.Code,
		Label:      l.Label,
		Revision:   l.Revision,
		TaxCode:    l.TaxCode,
		Weight:     l.Weight,
		Unit:       l.Unit,
		OwnerID:    l.OwnerID,
		Visible:    l.Visible,
		BasketSize: l.BasketSize,
		BatchSize:  l.BatchSize,
		Attempts:   l.Attempts,
		Status:     l.Status,
	}
}

func (l *LenientPriceZoneSchedule) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLenientPriceZoneSchedule starts a lenient price zone schedule in status idle.
func NewLenientPriceZoneSchedule(code string, label string) *LenientPriceZoneSchedule {
	return &LenientPriceZoneSchedule{
		Code:       code,
		Label:      label,
		Revision:   0,
		TaxCode:    "",
		Weight:     0.0,
		Unit:       "",
		OwnerID:    "",
		Visible:    false,
		BasketSize: 0,
		BatchSize:  0,
		Attempts:   0,
		Status:     LenientPriceZoneScheduleStatusIdle,
	}
}

// LenientPriceZoneScheduleStep is one step of the lenient price zone schedule calculation.
type LenientPriceZoneScheduleStep interface {
	Describe() string
	Adjust(item *LenientPriceZoneSchedule, value float64) float64
}

type CapLenientPriceZoneScheduleAdjuster struct {
	Cap float64
}

var _ LenientPriceZoneScheduleStep = (*CapLenientPriceZoneScheduleAdjuster)(nil)

func (c *CapLenientPriceZoneScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientPriceZoneScheduleAdjuster) Adjust(item *LenientPriceZoneSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredLenientPriceZoneScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientPriceZoneScheduleStep = (*TieredLenientPriceZoneScheduleAdjuster)(nil)

func (tlpzsa *TieredLenientPriceZoneScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlpzsa.Bounds))
}

func (tlpzsa *TieredLenientPriceZoneScheduleAdjuster) Adjust(item *LenientPriceZoneSchedule, value float64) float64 {
	for index := range len(tlpzsa.Bounds) {
		if value <= tlpzsa.Bounds[index] && index < len(tlpzsa.Rates) {
			return value * tlpzsa.Rates[index]
		}
	}
	return value
}

type RoundingLenientPriceZoneScheduleAdjuster struct {
	Step float64
}

var _ LenientPriceZoneScheduleStep = (*RoundingLenientPriceZoneScheduleAdjuster)(nil)

func (r *RoundingLenientPriceZoneScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientPriceZoneScheduleAdjuster) Adjust(item *LenientPriceZoneSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedLenientPriceZoneScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientPriceZoneScheduleStep = (*FlaggedLenientPriceZoneScheduleAdjuster)(nil)

func (f *FlaggedLenientPriceZoneScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientPriceZoneScheduleAdjuster) Adjust(item *LenientPriceZoneSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumLenientPriceZoneScheduleAdjuster struct {
	Minimum float64
}

var _ LenientPriceZoneScheduleStep = (*MinimumLenientPriceZoneScheduleAdjuster)(nil)

func (m *MinimumLenientPriceZoneScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientPriceZoneScheduleAdjuster) Adjust(item *LenientPriceZoneSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLenientPriceZoneScheduleAdjuster struct {
	Percent float64
}

var _ LenientPriceZoneScheduleStep = (*PercentLenientPriceZoneScheduleAdjuster)(nil)

func (p *PercentLenientPriceZoneScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientPriceZoneScheduleAdjuster) Adjust(item *LenientPriceZoneSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LenientPriceZoneScheduleEngine runs the lenient price zone schedule steps in order and keeps a trace of
// each.
type LenientPriceZoneScheduleEngine struct {
	Steps   []LenientPriceZoneScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPriceZoneScheduleEngine) Compute(item *LenientPriceZoneSchedule) float64 {
	current := item.WeightedTotal()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientPriceZoneScheduleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPriceZoneScheduleEngine) EvaluateAll(items []*LenientPriceZoneSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLenientPriceZoneScheduleEngine(flagsValue *flags.Registry) *LenientPriceZoneScheduleEngine {
	return &LenientPriceZoneScheduleEngine{
		Steps: []LenientPriceZoneScheduleStep{
			&CapLenientPriceZoneScheduleAdjuster{Cap: 5589.0},
			&TieredLenientPriceZoneScheduleAdjuster{
				Bounds: []float64{3465.0, 8441.0},
				Rates:  []float64{0.87, 0.98},
			},
			&RoundingLenientPriceZoneScheduleAdjuster{Step: 1.0},
			&FlaggedLenientPriceZoneScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-price-zone-schedule-tiered",
				Percent: -3.0,
			},
			&MinimumLenientPriceZoneScheduleAdjuster{Minimum: 28.7},
			&PercentLenientPriceZoneScheduleAdjuster{Percent: 5.1},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 55729.9,
	}
}

// LenientPriceZoneScheduleView how screens and exports show a lenient price zone schedule.
type LenientPriceZoneScheduleView struct {
	Code         string
	Label        string
	RevisionText string
	TaxCode      string
	WeightText   string
	Unit         string
	OwnerIDText  string
	VisibleText  string
	BasketSize   string
	BatchSize    string
	Attempts     string
	StatusLabel  string
}

func ToLenientPriceZoneScheduleView(item *LenientPriceZoneSchedule) *LenientPriceZoneScheduleView {
	return &LenientPriceZoneScheduleView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 120),
		RevisionText: strconv.Itoa(item.Revision),
		TaxCode:      text.Truncate(item.TaxCode, 64),
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Unit:         text.Truncate(item.Unit, 64),
		OwnerIDText:  item.OwnerID,
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		BasketSize:   strconv.Itoa(item.BasketSize),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Attempts:     strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPriceZoneScheduleViews(items []*LenientPriceZoneSchedule) []*LenientPriceZoneScheduleView {
	views := []*LenientPriceZoneScheduleView{}
	for _, item := range items {
		views = append(views, ToLenientPriceZoneScheduleView(item))
	}
	return views
}

func SumLenientPriceZoneScheduleView(view *LenientPriceZoneScheduleView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedRevision) + parsedWeight + float64(parsedBasketSize), nil
}

func MergeLenientPriceZoneScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientPriceZoneScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeLenientPriceZoneSchedule runs the default retry policy against a probe that succeeds late.
func ProbeLenientPriceZoneSchedule() int {
	policy := retry.DefaultPolicy("lenient-price-zone-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
