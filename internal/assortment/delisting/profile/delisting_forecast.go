package profile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingForecastStatus where a delisting forecast is in its life cycle.
type DelistingForecastStatus string

const (
	DelistingForecastStatusNew     DelistingForecastStatus = "new"
	DelistingForecastStatusQueued  DelistingForecastStatus = "queued"
	DelistingForecastStatusRunning DelistingForecastStatus = "running"
	DelistingForecastStatusDone    DelistingForecastStatus = "done"
	DelistingForecastStatusFailed  DelistingForecastStatus = "failed"
)

// DelistingForecast is a delisting forecast as the delisting team keeps it.
type DelistingForecast struct {
	Code        string
	Label       string
	MarginRate  float64
	Timezone    string
	Locale      string
	Description string
	Status      DelistingForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingForecast) IsTerminal() bool {
	switch d.Status {
	case DelistingForecastStatusFailed:
		return true
	}
	return false
}

func (d *DelistingForecast) CanMoveTo(next DelistingForecastStatus) bool {
	switch d.Status {
	case DelistingForecastStatusNew:
		switch next {
		case DelistingForecastStatusQueued, DelistingForecastStatusRunning:
			return true
		}
		return false
	case DelistingForecastStatusQueued:
		return next == DelistingForecastStatusDone || next == DelistingForecastStatusFailed
	case DelistingForecastStatusRunning:
		switch next {
		case DelistingForecastStatusFailed:
			return true
		}
		return false
	case DelistingForecastStatusDone:
		switch next {
		case DelistingForecastStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingForecast) MoveTo(next DelistingForecastStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting forecast %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingForecast) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DelistingForecast) MeasuredValue() float64 {
	return d.MarginRate
}

func (d *DelistingForecast) Copy() *DelistingForecast {
	return &DelistingForecast{
		Code:        d.Code,
		Label:       d.Label,
		MarginRate:  d.MarginRate,
		Timezone:    d.Timezone,
		Locale:      d.Locale,
		Description: d.Description,
		Status:      d.Status,
	}
}

func (d *DelistingForecast) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDelistingForecast starts a delisting forecast in status new.
func NewDelistingForecast(code string, label string) *DelistingForecast {
	return &DelistingForecast{
		Code:        code,
		Label:       label,
		MarginRate:  0.0,
		Timezone:    "",
		Locale:      "",
		Description: "",
		Status:      DelistingForecastStatusNew,
	}
}

// DelistingForecastFactor is one step of the delisting forecast calculation.
type DelistingForecastFactor interface {
	Describe() string
	Adjust(item *DelistingForecast, value float64) float64
}

type RoundingDelistingForecastAdjuster struct {
	Step float64
}

var _ DelistingForecastFactor = (*RoundingDelistingForecastAdjuster)(nil)

func (r *RoundingDelistingForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingForecastAdjuster) Adjust(item *DelistingForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LocaleDelistingForecastAdjuster struct {
	Factors map[string]float64
}

var _ DelistingForecastFactor = (*LocaleDelistingForecastAdjuster)(nil)

func (l *LocaleDelistingForecastAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleDelistingForecastAdjuster) Adjust(item *DelistingForecast, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DelistingForecastMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ DelistingForecastFactor = (*DelistingForecastMarginRateOffsetAdjuster)(nil)

func (d *DelistingForecastMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", d.Weight)
}

func (d *DelistingForecastMarginRateOffsetAdjuster) Adjust(item *DelistingForecast, value float64) float64 {
	return value + item.MarginRate*d.Weight
}

type FlaggedDelistingForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingForecastFactor = (*FlaggedDelistingForecastAdjuster)(nil)

func (f *FlaggedDelistingForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingForecastAdjuster) Adjust(item *DelistingForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DelistingForecastEngine runs the delisting forecast steps in order and keeps a trace of each.
type DelistingForecastEngine struct {
	Steps   []DelistingForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingForecastEngine) Evaluate(item *DelistingForecast) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingForecastEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingForecastEngine) EvaluateAll(items []*DelistingForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingForecastEngine(flagsValue *flags.Registry) *DelistingForecastEngine {
	return &DelistingForecastEngine{
		Steps: []DelistingForecastFactor{
			&RoundingDelistingForecastAdjuster{Step: 0.05},
			&LocaleDelistingForecastAdjuster{Factors: map[string]float64{"retail": 0.93}},
			&DelistingForecastMarginRateOffsetAdjuster{Weight: 1.16},
			&FlaggedDelistingForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-forecast-capped",
				Percent: -7.3,
			},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 96875.5,
	}
}

// NormalizeDelistingForecastCode puts a delisting forecast code in its canonical DF- form.
func NormalizeDelistingForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DF-") {
		return clean
	}
	return fmt.Sprintf("DF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDelistingForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// DelistingForecastBudgetFit counts how many amounts fit in a budget of 25752.0, in order.
func DelistingForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25752.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
