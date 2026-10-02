// Package exception holds the weighted handoff exception records of omnichannel's handoff work, and the
// rules, stores, and calculations around them.
package exception

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedHandoffExceptionStatus where a weighted handoff exception is in its life cycle.
type WeightedHandoffExceptionStatus string

const (
	WeightedHandoffExceptionStatusIdle     WeightedHandoffExceptionStatus = "idle"
	WeightedHandoffExceptionStatusWarming  WeightedHandoffExceptionStatus = "warming"
	WeightedHandoffExceptionStatusReady    WeightedHandoffExceptionStatus = "ready"
	WeightedHandoffExceptionStatusDraining WeightedHandoffExceptionStatus = "draining"
	WeightedHandoffExceptionStatusStopped  WeightedHandoffExceptionStatus = "stopped"
)

// WeightedHandoffException is one weighted handoff exception, with what the planners need to act on it.
type WeightedHandoffException struct {
	Code      string
	Name      string
	Priority  int
	Sequence  int
	Phone     string
	PromoCode string
	Notes     string
	Status    WeightedHandoffExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedHandoffException) IsTerminal() bool {
	switch w.Status {
	case WeightedHandoffExceptionStatusStopped:
		return true
	}
	return false
}

func (w *WeightedHandoffException) CanMoveTo(next WeightedHandoffExceptionStatus) bool {
	switch w.Status {
	case WeightedHandoffExceptionStatusIdle:
		switch next {
		case WeightedHandoffExceptionStatusWarming:
			return true
		}
		return false
	case WeightedHandoffExceptionStatusWarming:
		switch next {
		case WeightedHandoffExceptionStatusReady, WeightedHandoffExceptionStatusStopped:
			return true
		}
		return false
	case WeightedHandoffExceptionStatusReady:
		return next == WeightedHandoffExceptionStatusDraining || next == WeightedHandoffExceptionStatusStopped
	case WeightedHandoffExceptionStatusDraining:
		switch next {
		case WeightedHandoffExceptionStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedHandoffException) MoveTo(next WeightedHandoffExceptionStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted handoff exception %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedHandoffException) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Name)
}

func (w *WeightedHandoffException) WeightedExposure() float64 {
	return math.Round((float64(w.Priority)-float64(w.Sequence))*100) / 100
}

func (w *WeightedHandoffException) Copy() *WeightedHandoffException {
	return &WeightedHandoffException{
		Code:      w.Code,
		Name:      w.Name,
		Priority:  w.Priority,
		Sequence:  w.Sequence,
		Phone:     w.Phone,
		PromoCode: w.PromoCode,
		Notes:     w.Notes,
		Status:    w.Status,
	}
}

func (w *WeightedHandoffException) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedHandoffException starts a weighted handoff exception in status idle.
func NewWeightedHandoffException(code string, name string) *WeightedHandoffException {
	return &WeightedHandoffException{
		Code:      code,
		Name:      name,
		Priority:  0,
		Sequence:  0,
		Phone:     "",
		PromoCode: "",
		Notes:     "",
		Status:    WeightedHandoffExceptionStatusIdle,
	}
}

// WeightedHandoffExceptionAdjuster is one step of the weighted handoff exception calculation.
type WeightedHandoffExceptionAdjuster interface {
	Describe() string
	Adjust(item *WeightedHandoffException, value float64) float64
}

type MinimumWeightedHandoffExceptionAdjuster struct {
	Minimum float64
}

var _ WeightedHandoffExceptionAdjuster = (*MinimumWeightedHandoffExceptionAdjuster)(nil)

func (m *MinimumWeightedHandoffExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedHandoffExceptionAdjuster) Adjust(item *WeightedHandoffException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type WeightedHandoffExceptionSequenceOffsetAdjuster struct {
	Weight float64
}

var _ WeightedHandoffExceptionAdjuster = (*WeightedHandoffExceptionSequenceOffsetAdjuster)(nil)

func (w *WeightedHandoffExceptionSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", w.Weight)
}

func (w *WeightedHandoffExceptionSequenceOffsetAdjuster) Adjust(item *WeightedHandoffException, value float64) float64 {
	return value + float64(item.Sequence)*w.Weight
}

type FlaggedWeightedHandoffExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedHandoffExceptionAdjuster = (*FlaggedWeightedHandoffExceptionAdjuster)(nil)

func (f *FlaggedWeightedHandoffExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedHandoffExceptionAdjuster) Adjust(item *WeightedHandoffException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentWeightedHandoffExceptionAdjuster struct {
	Percent float64
}

var _ WeightedHandoffExceptionAdjuster = (*PercentWeightedHandoffExceptionAdjuster)(nil)

func (p *PercentWeightedHandoffExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedHandoffExceptionAdjuster) Adjust(item *WeightedHandoffException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// WeightedHandoffExceptionEngine runs the weighted handoff exception steps in order and keeps a trace of
// each.
type WeightedHandoffExceptionEngine struct {
	Steps   []WeightedHandoffExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedHandoffExceptionEngine) Compute(item *WeightedHandoffException) float64 {
	current := item.WeightedExposure()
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

func (w *WeightedHandoffExceptionEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedHandoffExceptionEngine) EvaluateAll(items []*WeightedHandoffException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedHandoffExceptionEngine(flagsValue *flags.Registry) *WeightedHandoffExceptionEngine {
	return &WeightedHandoffExceptionEngine{
		Steps: []WeightedHandoffExceptionAdjuster{
			&MinimumWeightedHandoffExceptionAdjuster{Minimum: 1.7},
			&WeightedHandoffExceptionSequenceOffsetAdjuster{Weight: 1.87},
			&FlaggedWeightedHandoffExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-handoff-exception-lenient",
				Percent: -4.7,
			},
			&PercentWeightedHandoffExceptionAdjuster{Percent: 22.3},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 98100.5,
	}
}

// WeightedHandoffExceptionView how screens and exports show a weighted handoff exception.
type WeightedHandoffExceptionView struct {
	Code        string
	NameText    string
	Priority    string
	Sequence    string
	Phone       string
	PromoCode   string
	Notes       string
	StatusLabel string
}

func ToWeightedHandoffExceptionView(item *WeightedHandoffException) *WeightedHandoffExceptionView {
	return &WeightedHandoffExceptionView{
		Code:        item.Code,
		NameText:    item.Name,
		Priority:    strconv.Itoa(item.Priority),
		Sequence:    strconv.Itoa(item.Sequence),
		Phone:       item.Phone,
		PromoCode:   item.PromoCode,
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedHandoffExceptionViews(items []*WeightedHandoffException) []*WeightedHandoffExceptionView {
	views := []*WeightedHandoffExceptionView{}
	for _, item := range items {
		views = append(views, ToWeightedHandoffExceptionView(item))
	}
	return views
}

func SumWeightedHandoffExceptionView(view *WeightedHandoffExceptionView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedPriority) + float64(parsedSequence), nil
}

func WeightedHandoffExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func WeightedHandoffExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
