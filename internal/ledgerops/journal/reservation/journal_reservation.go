// Package reservation holds the journal reservation records of ledgerops's journal work, and the rules,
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

// JournalReservationStatus where a journal reservation is in its life cycle.
type JournalReservationStatus string

const (
	JournalReservationStatusIdle     JournalReservationStatus = "idle"
	JournalReservationStatusWarming  JournalReservationStatus = "warming"
	JournalReservationStatusReady    JournalReservationStatus = "ready"
	JournalReservationStatusDraining JournalReservationStatus = "draining"
	JournalReservationStatusStopped  JournalReservationStatus = "stopped"
)

// JournalReservation is a journal reservation. Its code is unique within a tenant.
type JournalReservation struct {
	Code       string
	Title      string
	Segment    string
	Category   string
	EndsAt     int
	FloorValue float64
	Status     JournalReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalReservation) IsTerminal() bool {
	switch j.Status {
	case JournalReservationStatusStopped:
		return true
	}
	return false
}

func (j *JournalReservation) CanMoveTo(next JournalReservationStatus) bool {
	switch j.Status {
	case JournalReservationStatusIdle:
		switch next {
		case JournalReservationStatusStopped:
			return true
		}
		return false
	case JournalReservationStatusWarming:
		switch next {
		case JournalReservationStatusStopped:
			return true
		}
		return false
	case JournalReservationStatusReady:
		switch next {
		case JournalReservationStatusDraining, JournalReservationStatusStopped:
			return true
		}
		return false
	case JournalReservationStatusDraining:
		switch next {
		case JournalReservationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (j *JournalReservation) MoveTo(next JournalReservationStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal reservation %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.EndsAt = int(time.Now().Unix())
	return nil
}

func (j *JournalReservation) Label() string {
	return fmt.Sprintf("%v %v", "journal reservation", j.Code)
}

func (j *JournalReservation) WeightedVolume() float64 {
	return math.Round(float64(j.EndsAt)*j.FloorValue*100) / 100
}

func (j *JournalReservation) Copy() *JournalReservation {
	return &JournalReservation{
		Code:       j.Code,
		Title:      j.Title,
		Segment:    j.Segment,
		Category:   j.Category,
		EndsAt:     j.EndsAt,
		FloorValue: j.FloorValue,
		Status:     j.Status,
	}
}

func (j *JournalReservation) GroupKey() string {
	return text.Normalize(j.Segment)
}

// NewJournalReservation starts a journal reservation in status idle.
func NewJournalReservation(code string, title string) *JournalReservation {
	return &JournalReservation{
		Code:       code,
		Title:      title,
		Segment:    "",
		Category:   "",
		EndsAt:     0,
		FloorValue: 0.0,
		Status:     JournalReservationStatusIdle,
	}
}

// JournalReservationModifier is one step of the journal reservation calculation.
type JournalReservationModifier interface {
	Describe() string
	Adjust(item *JournalReservation, value float64) float64
}

type RoundingJournalReservationAdjuster struct {
	Step float64
}

var _ JournalReservationModifier = (*RoundingJournalReservationAdjuster)(nil)

func (r *RoundingJournalReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalReservationAdjuster) Adjust(item *JournalReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedJournalReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalReservationModifier = (*FlaggedJournalReservationAdjuster)(nil)

func (f *FlaggedJournalReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalReservationAdjuster) Adjust(item *JournalReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentJournalReservationAdjuster struct {
	Factors map[string]float64
}

var _ JournalReservationModifier = (*SegmentJournalReservationAdjuster)(nil)

func (s *SegmentJournalReservationAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentJournalReservationAdjuster) Adjust(item *JournalReservation, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapJournalReservationAdjuster struct {
	Cap float64
}

var _ JournalReservationModifier = (*CapJournalReservationAdjuster)(nil)

func (c *CapJournalReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalReservationAdjuster) Adjust(item *JournalReservation, value float64) float64 {
	return min(value, c.Cap)
}

type TieredJournalReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalReservationModifier = (*TieredJournalReservationAdjuster)(nil)

func (tjra *TieredJournalReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjra.Bounds))
}

func (tjra *TieredJournalReservationAdjuster) Adjust(item *JournalReservation, value float64) float64 {
	for index := range len(tjra.Bounds) {
		if value <= tjra.Bounds[index] && index < len(tjra.Rates) {
			return value * tjra.Rates[index]
		}
	}
	return value
}

type PercentJournalReservationAdjuster struct {
	Percent float64
}

var _ JournalReservationModifier = (*PercentJournalReservationAdjuster)(nil)

func (p *PercentJournalReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalReservationAdjuster) Adjust(item *JournalReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// JournalReservationEngine runs the journal reservation steps in order and keeps a trace of each.
type JournalReservationEngine struct {
	Steps   []JournalReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalReservationEngine) Price(item *JournalReservation) float64 {
	current := item.WeightedVolume()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalReservationEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalReservationEngine) EvaluateAll(items []*JournalReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Price(item)
	}
	return results
}

func DefaultJournalReservationEngine(flagsValue *flags.Registry) *JournalReservationEngine {
	return &JournalReservationEngine{
		Steps: []JournalReservationModifier{
			&RoundingJournalReservationAdjuster{Step: 0.25},
			&FlaggedJournalReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "journal-reservation-adaptive",
				Percent: -5.6,
			},
			&SegmentJournalReservationAdjuster{Factors: map[string]float64{"south": 1.35}},
			&CapJournalReservationAdjuster{Cap: 35438.0},
			&TieredJournalReservationAdjuster{Bounds: []float64{1351.0, 1750.0}, Rates: []float64{0.81, 1.09}},
			&PercentJournalReservationAdjuster{Percent: -20.1},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 45756.5,
	}
}

// JournalReservationView how screens and exports show a journal reservation.
type JournalReservationView struct {
	Code         string
	Title        string
	SegmentText  string
	CategoryText string
	EndsAt       string
	FloorValue   string
	StatusLabel  string
}

func ToJournalReservationView(item *JournalReservation) *JournalReservationView {
	return &JournalReservationView{
		Code:         text.Truncate(item.Code, 64),
		Title:        item.Title,
		SegmentText:  text.Truncate(item.Segment, 40),
		CategoryText: item.Category,
		EndsAt:       strconv.Itoa(item.EndsAt),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToJournalReservationViews(items []*JournalReservation) []*JournalReservationView {
	views := []*JournalReservationView{}
	for _, item := range items {
		views = append(views, ToJournalReservationView(item))
	}
	return views
}

func SumJournalReservationView(view *JournalReservationView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedEndsAt) + parsedFloorValue, nil
}

// ClassifyJournalReservation names the band a journal reservation score falls in.
func ClassifyJournalReservation(score float64) string {
	if score < 16.6 {
		return "elevated"
	}
	if score < 25.8 {
		return "low"
	}
	if score < 43.6 {
		return "medium"
	}
	if score < 48.3 {
		return "minimal"
	}
	return "high"
}

func JournalReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
