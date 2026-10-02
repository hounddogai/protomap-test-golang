package bundle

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

// LegacyPayoutHoldThresholdStatus where a legacy payout hold threshold is in its life cycle.
type LegacyPayoutHoldThresholdStatus string

const (
	LegacyPayoutHoldThresholdStatusProposed  LegacyPayoutHoldThresholdStatus = "proposed"
	LegacyPayoutHoldThresholdStatusApproved  LegacyPayoutHoldThresholdStatus = "approved"
	LegacyPayoutHoldThresholdStatusRejected  LegacyPayoutHoldThresholdStatus = "rejected"
	LegacyPayoutHoldThresholdStatusWithdrawn LegacyPayoutHoldThresholdStatus = "withdrawn"
)

// LegacyPayoutHoldThreshold is a legacy payout hold threshold as the payout hold team keeps it.
type LegacyPayoutHoldThreshold struct {
	Code       string
	Title      string
	Capacity   int
	Approved   bool
	WindowDays int
	BasketSize int
	OwnerID    string
	Brand      string
	Status     LegacyPayoutHoldThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyPayoutHoldThreshold) IsTerminal() bool {
	switch l.Status {
	case LegacyPayoutHoldThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyPayoutHoldThreshold) CanMoveTo(next LegacyPayoutHoldThresholdStatus) bool {
	switch l.Status {
	case LegacyPayoutHoldThresholdStatusProposed:
		return next == LegacyPayoutHoldThresholdStatusRejected || next == LegacyPayoutHoldThresholdStatusWithdrawn
	case LegacyPayoutHoldThresholdStatusApproved:
		switch next {
		case LegacyPayoutHoldThresholdStatusRejected, LegacyPayoutHoldThresholdStatusWithdrawn:
			return true
		}
		return false
	case LegacyPayoutHoldThresholdStatusRejected:
		return next == LegacyPayoutHoldThresholdStatusWithdrawn
	}
	return false
}

func (l *LegacyPayoutHoldThreshold) MoveTo(next LegacyPayoutHoldThresholdStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy payout hold threshold %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyPayoutHoldThreshold) Label() string {
	return fmt.Sprintf("%v %v", "legacy payout hold threshold", l.Code)
}

func (l *LegacyPayoutHoldThreshold) EffectiveExposure() float64 {
	return math.Round(float64(l.BasketSize)*float64(l.WindowDays)*100) / 100
}

func (l *LegacyPayoutHoldThreshold) Copy() *LegacyPayoutHoldThreshold {
	return &LegacyPayoutHoldThreshold{
		Code:       l.Code,
		Title:      l.Title,
		Capacity:   l.Capacity,
		Approved:   l.Approved,
		WindowDays: l.WindowDays,
		BasketSize: l.BasketSize,
		OwnerID:    l.OwnerID,
		Brand:      l.Brand,
		Status:     l.Status,
	}
}

func (l *LegacyPayoutHoldThreshold) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyPayoutHoldThreshold starts a legacy payout hold threshold in status proposed.
func NewLegacyPayoutHoldThreshold(code string, title string) *LegacyPayoutHoldThreshold {
	return &LegacyPayoutHoldThreshold{
		Code:       code,
		Title:      title,
		Capacity:   0,
		Approved:   false,
		WindowDays: 0,
		BasketSize: 0,
		OwnerID:    "",
		Brand:      "",
		Status:     LegacyPayoutHoldThresholdStatusProposed,
	}
}

// LegacyPayoutHoldThresholdRule is a rule a legacy payout hold threshold must pass. Check returns its
// problems, or none.
type LegacyPayoutHoldThresholdRule interface {
	Check(item *LegacyPayoutHoldThreshold) []string
}

type LegacyPayoutHoldThresholdTitleLengthRule struct {
	MaxLength int
}

var _ LegacyPayoutHoldThresholdRule = (*LegacyPayoutHoldThresholdTitleLengthRule)(nil)

func (l *LegacyPayoutHoldThresholdTitleLengthRule) Check(item *LegacyPayoutHoldThreshold) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyPayoutHoldThresholdOwnerIDLengthRule struct {
	MaxLength int
}

var _ LegacyPayoutHoldThresholdRule = (*LegacyPayoutHoldThresholdOwnerIDLengthRule)(nil)

func (l *LegacyPayoutHoldThresholdOwnerIDLengthRule) Check(item *LegacyPayoutHoldThreshold) []string {
	size := len(item.OwnerID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyPayoutHoldThresholdRequiredCodeRule struct {
	Message string
}

var _ LegacyPayoutHoldThresholdRule = (*LegacyPayoutHoldThresholdRequiredCodeRule)(nil)

func (l *LegacyPayoutHoldThresholdRequiredCodeRule) Check(item *LegacyPayoutHoldThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyPayoutHoldThresholdValidator runs every rule of a legacy payout hold threshold.
type LegacyPayoutHoldThresholdValidator struct {
	Rules []LegacyPayoutHoldThresholdRule
}

func (l *LegacyPayoutHoldThresholdValidator) Validate(item *LegacyPayoutHoldThreshold) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyPayoutHoldThresholdValidator) RequireValid(item *LegacyPayoutHoldThreshold) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyPayoutHoldThresholdValidator) ValidateAll(items []*LegacyPayoutHoldThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyPayoutHoldThresholdValidator() *LegacyPayoutHoldThresholdValidator {
	return &LegacyPayoutHoldThresholdValidator{
		Rules: []LegacyPayoutHoldThresholdRule{
			&LegacyPayoutHoldThresholdTitleLengthRule{MaxLength: 3600},
			&LegacyPayoutHoldThresholdOwnerIDLengthRule{MaxLength: 1000},
			&LegacyPayoutHoldThresholdRequiredCodeRule{Message: "legacy payout hold threshold needs a value"},
		},
	}
}

// LegacyPayoutHoldThresholdFactor is one step of the legacy payout hold threshold calculation.
type LegacyPayoutHoldThresholdFactor interface {
	Describe() string
	Adjust(item *LegacyPayoutHoldThreshold, value float64) float64
}

type TieredLegacyPayoutHoldThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyPayoutHoldThresholdFactor = (*TieredLegacyPayoutHoldThresholdAdjuster)(nil)

func (tlphta *TieredLegacyPayoutHoldThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlphta.Bounds))
}

func (tlphta *TieredLegacyPayoutHoldThresholdAdjuster) Adjust(item *LegacyPayoutHoldThreshold, value float64) float64 {
	for index := range len(tlphta.Bounds) {
		if value <= tlphta.Bounds[index] && index < len(tlphta.Rates) {
			return value * tlphta.Rates[index]
		}
	}
	return value
}

type TitleLegacyPayoutHoldThresholdAdjuster struct {
	Factors map[string]float64
}

var _ LegacyPayoutHoldThresholdFactor = (*TitleLegacyPayoutHoldThresholdAdjuster)(nil)

func (tlphta *TitleLegacyPayoutHoldThresholdAdjuster) Describe() string {
	return "by title"
}

func (tlphta *TitleLegacyPayoutHoldThresholdAdjuster) Adjust(item *LegacyPayoutHoldThreshold, value float64) float64 {
	factor, ok := tlphta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLegacyPayoutHoldThresholdAdjuster struct {
	Percent float64
}

var _ LegacyPayoutHoldThresholdFactor = (*PercentLegacyPayoutHoldThresholdAdjuster)(nil)

func (p *PercentLegacyPayoutHoldThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyPayoutHoldThresholdAdjuster) Adjust(item *LegacyPayoutHoldThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LegacyPayoutHoldThresholdEngine runs the legacy payout hold threshold steps in order and keeps a trace of
// each.
type LegacyPayoutHoldThresholdEngine struct {
	Steps   []LegacyPayoutHoldThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyPayoutHoldThresholdEngine) Price(item *LegacyPayoutHoldThreshold) float64 {
	current := item.EffectiveExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyPayoutHoldThresholdEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyPayoutHoldThresholdEngine) EvaluateAll(items []*LegacyPayoutHoldThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyPayoutHoldThresholdEngine() *LegacyPayoutHoldThresholdEngine {
	return &LegacyPayoutHoldThresholdEngine{
		Steps: []LegacyPayoutHoldThresholdFactor{
			&TieredLegacyPayoutHoldThresholdAdjuster{
				Bounds: []float64{2125.0, 3469.0},
				Rates:  []float64{1.01, 1.05},
			},
			&TitleLegacyPayoutHoldThresholdAdjuster{Factors: map[string]float64{"north": 1.29}},
			&PercentLegacyPayoutHoldThresholdAdjuster{Percent: 5.2},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 94882.1,
	}
}

// LegacyPayoutHoldThresholdView how screens and exports show a legacy payout hold threshold.
type LegacyPayoutHoldThresholdView struct {
	Code         string
	TitleText    string
	Capacity     string
	ApprovedText string
	WindowDays   string
	BasketSize   string
	OwnerIDText  string
	Brand        string
	StatusLabel  string
}

func ToLegacyPayoutHoldThresholdView(item *LegacyPayoutHoldThreshold) *LegacyPayoutHoldThresholdView {
	return &LegacyPayoutHoldThresholdView{
		Code:         item.Code,
		TitleText:    item.Title,
		Capacity:     strconv.Itoa(item.Capacity),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		WindowDays:   strconv.Itoa(item.WindowDays),
		BasketSize:   strconv.Itoa(item.BasketSize),
		OwnerIDText:  item.OwnerID,
		Brand:        item.Brand,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyPayoutHoldThresholdViews(items []*LegacyPayoutHoldThreshold) []*LegacyPayoutHoldThresholdView {
	views := []*LegacyPayoutHoldThresholdView{}
	for _, item := range items {
		views = append(views, ToLegacyPayoutHoldThresholdView(item))
	}
	return views
}

func SumLegacyPayoutHoldThresholdView(view *LegacyPayoutHoldThresholdView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedWindowDays) + float64(parsedBasketSize), nil
}

func LegacyPayoutHoldThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyLegacyPayoutHoldThreshold names the band a legacy payout hold threshold score falls in.
func ClassifyLegacyPayoutHoldThreshold(score float64) string {
	if score < 3.5 {
		return "ok"
	}
	if score < 63.7 {
		return "high"
	}
	if score < 76.0 {
		return "critical"
	}
	return "low"
}

func MergeLegacyPayoutHoldThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
