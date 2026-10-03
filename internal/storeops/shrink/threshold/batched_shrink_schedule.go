package threshold

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedShrinkScheduleStatus where a batched shrink schedule is in its life cycle.
type BatchedShrinkScheduleStatus string

const (
	BatchedShrinkScheduleStatusNew     BatchedShrinkScheduleStatus = "new"
	BatchedShrinkScheduleStatusQueued  BatchedShrinkScheduleStatus = "queued"
	BatchedShrinkScheduleStatusRunning BatchedShrinkScheduleStatus = "running"
	BatchedShrinkScheduleStatusDone    BatchedShrinkScheduleStatus = "done"
	BatchedShrinkScheduleStatusFailed  BatchedShrinkScheduleStatus = "failed"
)

// BatchedShrinkSchedule is the record of a batched shrink schedule and its current status.
type BatchedShrinkSchedule struct {
	Code         string
	Title        string
	ReorderPoint int
	Threshold    float64
	ExternalRef  string
	Attempts     int
	TaxCode      string
	SKU          string
	Version      int
	Status       BatchedShrinkScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedShrinkSchedule) IsTerminal() bool {
	switch b.Status {
	case BatchedShrinkScheduleStatusFailed:
		return true
	}
	return false
}

func (b *BatchedShrinkSchedule) CanMoveTo(next BatchedShrinkScheduleStatus) bool {
	switch b.Status {
	case BatchedShrinkScheduleStatusNew:
		return next == BatchedShrinkScheduleStatusFailed
	case BatchedShrinkScheduleStatusQueued:
		switch next {
		case BatchedShrinkScheduleStatusRunning:
			return true
		}
		return false
	case BatchedShrinkScheduleStatusRunning:
		return next == BatchedShrinkScheduleStatusDone || next == BatchedShrinkScheduleStatusFailed
	case BatchedShrinkScheduleStatusDone:
		return next == BatchedShrinkScheduleStatusFailed
	}
	return false
}

func (b *BatchedShrinkSchedule) MoveTo(next BatchedShrinkScheduleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched shrink schedule %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.Version += 1
	return nil
}

func (b *BatchedShrinkSchedule) Label() string {
	return fmt.Sprintf("%v %v", "batched shrink schedule", b.Code)
}

func (b *BatchedShrinkSchedule) WeightedValue() float64 {
	return math.Round((float64(b.Version)+float64(b.Attempts))*100) / 100
}

func (b *BatchedShrinkSchedule) Copy() *BatchedShrinkSchedule {
	return &BatchedShrinkSchedule{
		Code:         b.Code,
		Title:        b.Title,
		ReorderPoint: b.ReorderPoint,
		Threshold:    b.Threshold,
		ExternalRef:  b.ExternalRef,
		Attempts:     b.Attempts,
		TaxCode:      b.TaxCode,
		SKU:          b.SKU,
		Version:      b.Version,
		Status:       b.Status,
	}
}

func (b *BatchedShrinkSchedule) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedShrinkSchedule starts a batched shrink schedule in status new.
func NewBatchedShrinkSchedule(code string, title string) *BatchedShrinkSchedule {
	return &BatchedShrinkSchedule{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Threshold:    0.0,
		ExternalRef:  "",
		Attempts:     0,
		TaxCode:      "",
		SKU:          "",
		Version:      0,
		Status:       BatchedShrinkScheduleStatusNew,
	}
}

// BatchedShrinkScheduleModifier is one step of the batched shrink schedule calculation.
type BatchedShrinkScheduleModifier interface {
	Describe() string
	Adjust(item *BatchedShrinkSchedule, value float64) float64
}

type TitleBatchedShrinkScheduleAdjuster struct {
	Factors map[string]float64
}

var _ BatchedShrinkScheduleModifier = (*TitleBatchedShrinkScheduleAdjuster)(nil)

func (tbssa *TitleBatchedShrinkScheduleAdjuster) Describe() string {
	return "by title"
}

func (tbssa *TitleBatchedShrinkScheduleAdjuster) Adjust(item *BatchedShrinkSchedule, value float64) float64 {
	factor, ok := tbssa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingBatchedShrinkScheduleAdjuster struct {
	Step float64
}

var _ BatchedShrinkScheduleModifier = (*RoundingBatchedShrinkScheduleAdjuster)(nil)

func (r *RoundingBatchedShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedShrinkScheduleAdjuster) Adjust(item *BatchedShrinkSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumBatchedShrinkScheduleAdjuster struct {
	Minimum float64
}

var _ BatchedShrinkScheduleModifier = (*MinimumBatchedShrinkScheduleAdjuster)(nil)

func (m *MinimumBatchedShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedShrinkScheduleAdjuster) Adjust(item *BatchedShrinkSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredBatchedShrinkScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedShrinkScheduleModifier = (*TieredBatchedShrinkScheduleAdjuster)(nil)

func (tbssa *TieredBatchedShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbssa.Bounds))
}

func (tbssa *TieredBatchedShrinkScheduleAdjuster) Adjust(item *BatchedShrinkSchedule, value float64) float64 {
	for index := range len(tbssa.Bounds) {
		if value <= tbssa.Bounds[index] && index < len(tbssa.Rates) {
			return value * tbssa.Rates[index]
		}
	}
	return value
}

type BatchedShrinkScheduleAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ BatchedShrinkScheduleModifier = (*BatchedShrinkScheduleAttemptsOffsetAdjuster)(nil)

func (b *BatchedShrinkScheduleAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", b.Weight)
}

func (b *BatchedShrinkScheduleAttemptsOffsetAdjuster) Adjust(item *BatchedShrinkSchedule, value float64) float64 {
	return value + float64(item.Attempts)*b.Weight
}

type PercentBatchedShrinkScheduleAdjuster struct {
	Percent float64
}

var _ BatchedShrinkScheduleModifier = (*PercentBatchedShrinkScheduleAdjuster)(nil)

func (p *PercentBatchedShrinkScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedShrinkScheduleAdjuster) Adjust(item *BatchedShrinkSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// BatchedShrinkScheduleEngine runs the batched shrink schedule steps in order and keeps a trace of each.
type BatchedShrinkScheduleEngine struct {
	Steps   []BatchedShrinkScheduleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedShrinkScheduleEngine) Evaluate(item *BatchedShrinkSchedule) float64 {
	current := item.WeightedValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedShrinkScheduleEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedShrinkScheduleEngine) EvaluateAll(items []*BatchedShrinkSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBatchedShrinkScheduleEngine() *BatchedShrinkScheduleEngine {
	return &BatchedShrinkScheduleEngine{
		Steps: []BatchedShrinkScheduleModifier{
			&TitleBatchedShrinkScheduleAdjuster{Factors: map[string]float64{"west": 0.95, "south": 0.94}},
			&RoundingBatchedShrinkScheduleAdjuster{Step: 5.0},
			&MinimumBatchedShrinkScheduleAdjuster{Minimum: 27.8},
			&TieredBatchedShrinkScheduleAdjuster{
				Bounds: []float64{7054.0, 7126.0, 8318.0, 8539.0},
				Rates:  []float64{0.87, 0.99, 1.05, 1.0},
			},
			&BatchedShrinkScheduleAttemptsOffsetAdjuster{Weight: 0.22},
			&PercentBatchedShrinkScheduleAdjuster{Percent: -13.8},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 14730.8,
	}
}

// BatchedShrinkScheduleView how screens and exports show a batched shrink schedule.
type BatchedShrinkScheduleView struct {
	Code             string
	Title            string
	ReorderPointText string
	Threshold        string
	ExternalRef      string
	Attempts         string
	TaxCode          string
	SKU              string
	VersionText      string
	StatusLabel      string
}

func ToBatchedShrinkScheduleView(item *BatchedShrinkSchedule) *BatchedShrinkScheduleView {
	return &BatchedShrinkScheduleView{
		Code:             item.Code,
		Title:            item.Title,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ExternalRef:      item.ExternalRef,
		Attempts:         strconv.Itoa(item.Attempts),
		TaxCode:          item.TaxCode,
		SKU:              item.SKU,
		VersionText:      strconv.Itoa(item.Version),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedShrinkScheduleViews(items []*BatchedShrinkSchedule) []*BatchedShrinkScheduleView {
	views := []*BatchedShrinkScheduleView{}
	for _, item := range items {
		views = append(views, ToBatchedShrinkScheduleView(item))
	}
	return views
}

func SumBatchedShrinkScheduleView(view *BatchedShrinkScheduleView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedReorderPoint) + parsedThreshold + float64(parsedAttempts), nil
}

// ProbeBatchedShrinkSchedule runs the default retry policy against a probe that succeeds late.
func ProbeBatchedShrinkSchedule() int {
	policy := retry.DefaultPolicy("batched-shrink-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeBatchedShrinkScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// BatchedShrinkScheduleBudgetFit counts how many amounts fit in a budget of 50048.0, in order.
func BatchedShrinkScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50048.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedShrinkScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
