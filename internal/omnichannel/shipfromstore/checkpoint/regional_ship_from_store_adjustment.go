package checkpoint

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalShipFromStoreAdjustmentStatus where a regional ship from store adjustment is in its life cycle.
type RegionalShipFromStoreAdjustmentStatus string

const (
	RegionalShipFromStoreAdjustmentStatusRequested RegionalShipFromStoreAdjustmentStatus = "requested"
	RegionalShipFromStoreAdjustmentStatusGranted   RegionalShipFromStoreAdjustmentStatus = "granted"
	RegionalShipFromStoreAdjustmentStatusRevoked   RegionalShipFromStoreAdjustmentStatus = "revoked"
	RegionalShipFromStoreAdjustmentStatusExpired   RegionalShipFromStoreAdjustmentStatus = "expired"
)

// RegionalShipFromStoreAdjustment is a regional ship from store adjustment. Its code is unique within a
// tenant.
type RegionalShipFromStoreAdjustment struct {
	Code         string
	Label        string
	TaxCode      string
	Threshold    float64
	ReorderPoint int
	Status       RegionalShipFromStoreAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalShipFromStoreAdjustment) IsTerminal() bool {
	switch r.Status {
	case RegionalShipFromStoreAdjustmentStatusExpired:
		return true
	}
	return false
}

func (r *RegionalShipFromStoreAdjustment) CanMoveTo(next RegionalShipFromStoreAdjustmentStatus) bool {
	switch r.Status {
	case RegionalShipFromStoreAdjustmentStatusRequested:
		return next == RegionalShipFromStoreAdjustmentStatusRevoked || next == RegionalShipFromStoreAdjustmentStatusExpired
	case RegionalShipFromStoreAdjustmentStatusGranted:
		switch next {
		case RegionalShipFromStoreAdjustmentStatusRevoked:
			return true
		}
		return false
	case RegionalShipFromStoreAdjustmentStatusRevoked:
		switch next {
		case RegionalShipFromStoreAdjustmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalShipFromStoreAdjustment) MoveTo(next RegionalShipFromStoreAdjustmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional ship from store adjustment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalShipFromStoreAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RegionalShipFromStoreAdjustment) WeightedValue() float64 {
	return math.Round((r.Threshold-float64(r.ReorderPoint))*100) / 100
}

func (r *RegionalShipFromStoreAdjustment) Copy() *RegionalShipFromStoreAdjustment {
	return &RegionalShipFromStoreAdjustment{
		Code:         r.Code,
		Label:        r.Label,
		TaxCode:      r.TaxCode,
		Threshold:    r.Threshold,
		ReorderPoint: r.ReorderPoint,
		Status:       r.Status,
	}
}

func (r *RegionalShipFromStoreAdjustment) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalShipFromStoreAdjustment starts a regional ship from store adjustment in status requested.
func NewRegionalShipFromStoreAdjustment(code string, label string) *RegionalShipFromStoreAdjustment {
	return &RegionalShipFromStoreAdjustment{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		Threshold:    0.0,
		ReorderPoint: 0,
		Status:       RegionalShipFromStoreAdjustmentStatusRequested,
	}
}

// RegionalShipFromStoreAdjustmentModifier is one step of the regional ship from store adjustment calculation.
type RegionalShipFromStoreAdjustmentModifier interface {
	Describe() string
	Adjust(item *RegionalShipFromStoreAdjustment, value float64) float64
}

type CapRegionalShipFromStoreAdjustmentAdjuster struct {
	Cap float64
}

var _ RegionalShipFromStoreAdjustmentModifier = (*CapRegionalShipFromStoreAdjustmentAdjuster)(nil)

func (c *CapRegionalShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalShipFromStoreAdjustmentAdjuster) Adjust(item *RegionalShipFromStoreAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRegionalShipFromStoreAdjustmentAdjuster struct {
	Minimum float64
}

var _ RegionalShipFromStoreAdjustmentModifier = (*MinimumRegionalShipFromStoreAdjustmentAdjuster)(nil)

func (m *MinimumRegionalShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalShipFromStoreAdjustmentAdjuster) Adjust(item *RegionalShipFromStoreAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionalShipFromStoreAdjustmentReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ RegionalShipFromStoreAdjustmentModifier = (*RegionalShipFromStoreAdjustmentReorderPointOffsetAdjuster)(nil)

func (r *RegionalShipFromStoreAdjustmentReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", r.Weight)
}

func (r *RegionalShipFromStoreAdjustmentReorderPointOffsetAdjuster) Adjust(item *RegionalShipFromStoreAdjustment, value float64) float64 {
	return value + float64(item.ReorderPoint)*r.Weight
}

type FlaggedRegionalShipFromStoreAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalShipFromStoreAdjustmentModifier = (*FlaggedRegionalShipFromStoreAdjustmentAdjuster)(nil)

func (f *FlaggedRegionalShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalShipFromStoreAdjustmentAdjuster) Adjust(item *RegionalShipFromStoreAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredRegionalShipFromStoreAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalShipFromStoreAdjustmentModifier = (*TieredRegionalShipFromStoreAdjustmentAdjuster)(nil)

func (trsfsaa *TieredRegionalShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trsfsaa.Bounds))
}

func (trsfsaa *TieredRegionalShipFromStoreAdjustmentAdjuster) Adjust(item *RegionalShipFromStoreAdjustment, value float64) float64 {
	for index := range len(trsfsaa.Bounds) {
		if value <= trsfsaa.Bounds[index] && index < len(trsfsaa.Rates) {
			return value * trsfsaa.Rates[index]
		}
	}
	return value
}

type RoundingRegionalShipFromStoreAdjustmentAdjuster struct {
	Step float64
}

var _ RegionalShipFromStoreAdjustmentModifier = (*RoundingRegionalShipFromStoreAdjustmentAdjuster)(nil)

func (r *RoundingRegionalShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalShipFromStoreAdjustmentAdjuster) Adjust(item *RegionalShipFromStoreAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RegionalShipFromStoreAdjustmentEngine runs the regional ship from store adjustment steps in order and keeps
// a trace of each.
type RegionalShipFromStoreAdjustmentEngine struct {
	Steps   []RegionalShipFromStoreAdjustmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalShipFromStoreAdjustmentEngine) Compute(item *RegionalShipFromStoreAdjustment) float64 {
	current := item.WeightedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalShipFromStoreAdjustmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalShipFromStoreAdjustmentEngine) EvaluateAll(items []*RegionalShipFromStoreAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalShipFromStoreAdjustmentEngine(flagsValue *flags.Registry) *RegionalShipFromStoreAdjustmentEngine {
	return &RegionalShipFromStoreAdjustmentEngine{
		Steps: []RegionalShipFromStoreAdjustmentModifier{
			&CapRegionalShipFromStoreAdjustmentAdjuster{Cap: 20681.0},
			&MinimumRegionalShipFromStoreAdjustmentAdjuster{Minimum: 1.2},
			&RegionalShipFromStoreAdjustmentReorderPointOffsetAdjuster{Weight: 1.47},
			&FlaggedRegionalShipFromStoreAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-ship-from-store-adjustment-batched",
				Percent: -9.4,
			},
			&TieredRegionalShipFromStoreAdjustmentAdjuster{
				Bounds: []float64{2809.0, 7451.0},
				Rates:  []float64{0.97, 1.04},
			},
			&RoundingRegionalShipFromStoreAdjustmentAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 60682.6,
	}
}

// RegionalShipFromStoreAdjustmentView how screens and exports show a regional ship from store adjustment.
type RegionalShipFromStoreAdjustmentView struct {
	Code          string
	LabelText     string
	TaxCode       string
	ThresholdText string
	ReorderPoint  string
	StatusLabel   string
}

func ToRegionalShipFromStoreAdjustmentView(item *RegionalShipFromStoreAdjustment) *RegionalShipFromStoreAdjustmentView {
	return &RegionalShipFromStoreAdjustmentView{
		Code:          text.Truncate(item.Code, 40),
		LabelText:     text.Truncate(item.Label, 64),
		TaxCode:       item.TaxCode,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalShipFromStoreAdjustmentViews(items []*RegionalShipFromStoreAdjustment) []*RegionalShipFromStoreAdjustmentView {
	views := []*RegionalShipFromStoreAdjustmentView{}
	for _, item := range items {
		views = append(views, ToRegionalShipFromStoreAdjustmentView(item))
	}
	return views
}

func SumRegionalShipFromStoreAdjustmentView(view *RegionalShipFromStoreAdjustmentView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedThreshold + float64(parsedReorderPoint), nil
}

// RegionalShipFromStoreAdjustmentBudgetFit counts how many amounts fit in a budget of 20236.0, in order.
func RegionalShipFromStoreAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20236.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalShipFromStoreAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeRegionalShipFromStoreAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeRegionalShipFromStoreAdjustment() int {
	policy := retry.DefaultPolicy("regional-ship-from-store-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
