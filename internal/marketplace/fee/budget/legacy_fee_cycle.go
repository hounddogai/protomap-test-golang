package budget

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyFeeCycleStatus where a legacy fee cycle is in its life cycle.
type LegacyFeeCycleStatus string

const (
	LegacyFeeCycleStatusRequested LegacyFeeCycleStatus = "requested"
	LegacyFeeCycleStatusGranted   LegacyFeeCycleStatus = "granted"
	LegacyFeeCycleStatusRevoked   LegacyFeeCycleStatus = "revoked"
	LegacyFeeCycleStatusExpired   LegacyFeeCycleStatus = "expired"
)

// LegacyFeeCycle is one legacy fee cycle, with what the planners need to act on it.
type LegacyFeeCycle struct {
	Code         string
	Label        string
	LeadTimeDays int
	Threshold    float64
	Archived     bool
	StartsAt     int
	Discount     float64
	Pinned       bool
	Status       LegacyFeeCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyFeeCycle) IsTerminal() bool {
	switch l.Status {
	case LegacyFeeCycleStatusExpired:
		return true
	}
	return false
}

func (l *LegacyFeeCycle) CanMoveTo(next LegacyFeeCycleStatus) bool {
	switch l.Status {
	case LegacyFeeCycleStatusRequested:
		return next == LegacyFeeCycleStatusGranted || next == LegacyFeeCycleStatusRevoked
	case LegacyFeeCycleStatusGranted:
		switch next {
		case LegacyFeeCycleStatusRevoked, LegacyFeeCycleStatusExpired:
			return true
		}
		return false
	case LegacyFeeCycleStatusRevoked:
		switch next {
		case LegacyFeeCycleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyFeeCycle) MoveTo(next LegacyFeeCycleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy fee cycle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyFeeCycle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "legacy fee cycle", l.Code)
}

func (l *LegacyFeeCycle) AdjustedExposure() float64 {
	return math.Round(float64(l.StartsAt)*float64(l.LeadTimeDays)*100) / 100
}

func (l *LegacyFeeCycle) Copy() *LegacyFeeCycle {
	return &LegacyFeeCycle{
		Code:         l.Code,
		Label:        l.Label,
		LeadTimeDays: l.LeadTimeDays,
		Threshold:    l.Threshold,
		Archived:     l.Archived,
		StartsAt:     l.StartsAt,
		Discount:     l.Discount,
		Pinned:       l.Pinned,
		Status:       l.Status,
	}
}

func (l *LegacyFeeCycle) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLegacyFeeCycle starts a legacy fee cycle in status requested.
func NewLegacyFeeCycle(code string, label string) *LegacyFeeCycle {
	return &LegacyFeeCycle{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Threshold:    0.0,
		Archived:     false,
		StartsAt:     0,
		Discount:     0.0,
		Pinned:       false,
		Status:       LegacyFeeCycleStatusRequested,
	}
}

// LegacyFeeCycleStep is one step of the legacy fee cycle calculation.
type LegacyFeeCycleStep interface {
	Describe() string
	Adjust(item *LegacyFeeCycle, value float64) float64
}

type PercentLegacyFeeCycleAdjuster struct {
	Percent float64
}

var _ LegacyFeeCycleStep = (*PercentLegacyFeeCycleAdjuster)(nil)

func (p *PercentLegacyFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyFeeCycleAdjuster) Adjust(item *LegacyFeeCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLegacyFeeCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyFeeCycleStep = (*FlaggedLegacyFeeCycleAdjuster)(nil)

func (f *FlaggedLegacyFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyFeeCycleAdjuster) Adjust(item *LegacyFeeCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelLegacyFeeCycleAdjuster struct {
	Factors map[string]float64
}

var _ LegacyFeeCycleStep = (*LabelLegacyFeeCycleAdjuster)(nil)

func (l *LabelLegacyFeeCycleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLegacyFeeCycleAdjuster) Adjust(item *LegacyFeeCycle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingLegacyFeeCycleAdjuster struct {
	Step float64
}

var _ LegacyFeeCycleStep = (*RoundingLegacyFeeCycleAdjuster)(nil)

func (r *RoundingLegacyFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyFeeCycleAdjuster) Adjust(item *LegacyFeeCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredLegacyFeeCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyFeeCycleStep = (*TieredLegacyFeeCycleAdjuster)(nil)

func (tlfca *TieredLegacyFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlfca.Bounds))
}

func (tlfca *TieredLegacyFeeCycleAdjuster) Adjust(item *LegacyFeeCycle, value float64) float64 {
	for index := range len(tlfca.Bounds) {
		if value <= tlfca.Bounds[index] && index < len(tlfca.Rates) {
			return value * tlfca.Rates[index]
		}
	}
	return value
}

type CapLegacyFeeCycleAdjuster struct {
	Cap float64
}

var _ LegacyFeeCycleStep = (*CapLegacyFeeCycleAdjuster)(nil)

func (c *CapLegacyFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyFeeCycleAdjuster) Adjust(item *LegacyFeeCycle, value float64) float64 {
	return min(value, c.Cap)
}

// LegacyFeeCycleEngine runs the legacy fee cycle steps in order and keeps a trace of each.
type LegacyFeeCycleEngine struct {
	Steps   []LegacyFeeCycleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyFeeCycleEngine) Price(item *LegacyFeeCycle) float64 {
	current := item.AdjustedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyFeeCycleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyFeeCycleEngine) EvaluateAll(items []*LegacyFeeCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyFeeCycleEngine(flagsValue *flags.Registry) *LegacyFeeCycleEngine {
	return &LegacyFeeCycleEngine{
		Steps: []LegacyFeeCycleStep{
			&PercentLegacyFeeCycleAdjuster{Percent: 10.7},
			&FlaggedLegacyFeeCycleAdjuster{Flags: flagsValue, Flag: "legacy-fee-cycle-seasonal", Percent: 6.3},
			&LabelLegacyFeeCycleAdjuster{Factors: map[string]float64{"retail": 0.95, "online": 1.38}},
			&RoundingLegacyFeeCycleAdjuster{Step: 0.25},
			&TieredLegacyFeeCycleAdjuster{
				Bounds: []float64{1641.0, 5169.0, 7666.0, 9376.0},
				Rates:  []float64{1.06, 0.96, 0.81, 1.06},
			},
			&CapLegacyFeeCycleAdjuster{Cap: 34116.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 77377.9,
	}
}

// LegacyFeeCycleView how screens and exports show a legacy fee cycle.
type LegacyFeeCycleView struct {
	Code          string
	Label         string
	LeadTimeDays  string
	ThresholdText string
	ArchivedText  string
	StartsAt      string
	Discount      string
	Pinned        string
	StatusLabel   string
}

func ToLegacyFeeCycleView(item *LegacyFeeCycle) *LegacyFeeCycleView {
	return &LegacyFeeCycleView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 40),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ArchivedText:  fmt.Sprintf("%v", item.Archived),
		StartsAt:      strconv.Itoa(item.StartsAt),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyFeeCycleViews(items []*LegacyFeeCycle) []*LegacyFeeCycleView {
	views := []*LegacyFeeCycleView{}
	for _, item := range items {
		views = append(views, ToLegacyFeeCycleView(item))
	}
	return views
}

func SumLegacyFeeCycleView(view *LegacyFeeCycleView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedThreshold + float64(parsedStartsAt), nil
}

func MergeLegacyFeeCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// LegacyFeeCycleBudgetFit counts how many amounts fit in a budget of 9032.0, in order.
func LegacyFeeCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9032.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLegacyFeeCycle runs the default retry policy against a probe that succeeds late.
func ProbeLegacyFeeCycle() int {
	policy := retry.DefaultPolicy("legacy-fee-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
