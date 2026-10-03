package schedule

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacySettlementManifestStatus where a legacy settlement manifest is in its life cycle.
type LegacySettlementManifestStatus string

const (
	LegacySettlementManifestStatusRequested LegacySettlementManifestStatus = "requested"
	LegacySettlementManifestStatusGranted   LegacySettlementManifestStatus = "granted"
	LegacySettlementManifestStatusRevoked   LegacySettlementManifestStatus = "revoked"
	LegacySettlementManifestStatusExpired   LegacySettlementManifestStatus = "expired"
)

// LegacySettlementManifest is the record of a legacy settlement manifest and its current status.
type LegacySettlementManifest struct {
	Code        string
	Label       string
	StoreID     string
	Ratio       float64
	UnitPrice   float64
	Currency    string
	ExternalRef string
	ExpiresAt   int
	Segment     string
	Status      LegacySettlementManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacySettlementManifest) IsTerminal() bool {
	switch l.Status {
	case LegacySettlementManifestStatusExpired:
		return true
	}
	return false
}

func (l *LegacySettlementManifest) CanMoveTo(next LegacySettlementManifestStatus) bool {
	switch l.Status {
	case LegacySettlementManifestStatusRequested:
		return next == LegacySettlementManifestStatusExpired
	case LegacySettlementManifestStatusGranted:
		return next == LegacySettlementManifestStatusRevoked || next == LegacySettlementManifestStatusExpired
	case LegacySettlementManifestStatusRevoked:
		return next == LegacySettlementManifestStatusExpired
	}
	return false
}

func (l *LegacySettlementManifest) MoveTo(next LegacySettlementManifestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy settlement manifest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LegacySettlementManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "legacy settlement manifest", l.Code)
}

func (l *LegacySettlementManifest) AdjustedValue() float64 {
	return math.Round(float64(l.ExpiresAt)*l.Ratio*100) / 100
}

func (l *LegacySettlementManifest) Copy() *LegacySettlementManifest {
	return &LegacySettlementManifest{
		Code:        l.Code,
		Label:       l.Label,
		StoreID:     l.StoreID,
		Ratio:       l.Ratio,
		UnitPrice:   l.UnitPrice,
		Currency:    l.Currency,
		ExternalRef: l.ExternalRef,
		ExpiresAt:   l.ExpiresAt,
		Segment:     l.Segment,
		Status:      l.Status,
	}
}

func (l *LegacySettlementManifest) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLegacySettlementManifest starts a legacy settlement manifest in status requested.
func NewLegacySettlementManifest(code string, label string) *LegacySettlementManifest {
	return &LegacySettlementManifest{
		Code:        code,
		Label:       label,
		StoreID:     "",
		Ratio:       0.0,
		UnitPrice:   0.0,
		Currency:    "",
		ExternalRef: "",
		ExpiresAt:   0,
		Segment:     "",
		Status:      LegacySettlementManifestStatusRequested,
	}
}

// LegacySettlementManifestRule is a rule a legacy settlement manifest must pass. Check returns its problems,
// or none.
type LegacySettlementManifestRule interface {
	Check(item *LegacySettlementManifest) []string
}

type LegacySettlementManifestRequiredStoreIDRule struct {
	Message string
}

var _ LegacySettlementManifestRule = (*LegacySettlementManifestRequiredStoreIDRule)(nil)

func (l *LegacySettlementManifestRequiredStoreIDRule) Check(item *LegacySettlementManifest) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacySettlementManifestRequiredCodeRule struct {
	Message string
}

var _ LegacySettlementManifestRule = (*LegacySettlementManifestRequiredCodeRule)(nil)

func (l *LegacySettlementManifestRequiredCodeRule) Check(item *LegacySettlementManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacySettlementManifestExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ LegacySettlementManifestRule = (*LegacySettlementManifestExpiresAtRangeRule)(nil)

func (l *LegacySettlementManifestExpiresAtRangeRule) Check(item *LegacySettlementManifest) []string {
	value := item.ExpiresAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LegacySettlementManifestValidator runs every rule of a legacy settlement manifest.
type LegacySettlementManifestValidator struct {
	Rules []LegacySettlementManifestRule
}

func (l *LegacySettlementManifestValidator) Validate(item *LegacySettlementManifest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (l *LegacySettlementManifestValidator) RequireValid(item *LegacySettlementManifest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacySettlementManifestValidator) ValidateAll(items []*LegacySettlementManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacySettlementManifestValidator() *LegacySettlementManifestValidator {
	return &LegacySettlementManifestValidator{
		Rules: []LegacySettlementManifestRule{
			&LegacySettlementManifestRequiredStoreIDRule{Message: "legacy settlement manifest needs this field"},
			&LegacySettlementManifestRequiredCodeRule{Message: "legacy settlement manifest needs an entry"},
			&LegacySettlementManifestExpiresAtRangeRule{Min: 16, Max: 64},
		},
	}
}

// LegacySettlementManifestStep is one step of the legacy settlement manifest calculation.
type LegacySettlementManifestStep interface {
	Describe() string
	Adjust(item *LegacySettlementManifest, value float64) float64
}

type SegmentLegacySettlementManifestAdjuster struct {
	Factors map[string]float64
}

var _ LegacySettlementManifestStep = (*SegmentLegacySettlementManifestAdjuster)(nil)

func (s *SegmentLegacySettlementManifestAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentLegacySettlementManifestAdjuster) Adjust(item *LegacySettlementManifest, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type LegacySettlementManifestUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ LegacySettlementManifestStep = (*LegacySettlementManifestUnitPriceOffsetAdjuster)(nil)

func (l *LegacySettlementManifestUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", l.Weight)
}

func (l *LegacySettlementManifestUnitPriceOffsetAdjuster) Adjust(item *LegacySettlementManifest, value float64) float64 {
	return value + item.UnitPrice*l.Weight
}

type MinimumLegacySettlementManifestAdjuster struct {
	Minimum float64
}

var _ LegacySettlementManifestStep = (*MinimumLegacySettlementManifestAdjuster)(nil)

func (m *MinimumLegacySettlementManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacySettlementManifestAdjuster) Adjust(item *LegacySettlementManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLegacySettlementManifestAdjuster struct {
	Percent float64
}

var _ LegacySettlementManifestStep = (*PercentLegacySettlementManifestAdjuster)(nil)

func (p *PercentLegacySettlementManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacySettlementManifestAdjuster) Adjust(item *LegacySettlementManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LegacySettlementManifestEngine runs the legacy settlement manifest steps in order and keeps a trace of
// each.
type LegacySettlementManifestEngine struct {
	Steps   []LegacySettlementManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacySettlementManifestEngine) Compute(item *LegacySettlementManifest) float64 {
	current := item.AdjustedValue()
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

func (l *LegacySettlementManifestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacySettlementManifestEngine) EvaluateAll(items []*LegacySettlementManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacySettlementManifestEngine() *LegacySettlementManifestEngine {
	return &LegacySettlementManifestEngine{
		Steps: []LegacySettlementManifestStep{
			&SegmentLegacySettlementManifestAdjuster{
				Factors: map[string]float64{"south": 0.77, "east": 1.3, "north": 1.39},
			},
			&LegacySettlementManifestUnitPriceOffsetAdjuster{Weight: 1.9},
			&MinimumLegacySettlementManifestAdjuster{Minimum: 29.7},
			&PercentLegacySettlementManifestAdjuster{Percent: -15.9},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 95125.5,
	}
}

// LegacySettlementManifestView how screens and exports show a legacy settlement manifest.
type LegacySettlementManifestView struct {
	Code         string
	LabelText    string
	StoreID      string
	Ratio        string
	UnitPrice    string
	CurrencyText string
	ExternalRef  string
	ExpiresAt    string
	SegmentText  string
	StatusLabel  string
}

func ToLegacySettlementManifestView(item *LegacySettlementManifest) *LegacySettlementManifestView {
	return &LegacySettlementManifestView{
		Code:         item.Code,
		LabelText:    item.Label,
		StoreID:      item.StoreID,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		CurrencyText: item.Currency,
		ExternalRef:  text.Truncate(item.ExternalRef, 40),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		SegmentText:  item.Segment,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLegacySettlementManifestViews(items []*LegacySettlementManifest) []*LegacySettlementManifestView {
	views := []*LegacySettlementManifestView{}
	for _, item := range items {
		views = append(views, ToLegacySettlementManifestView(item))
	}
	return views
}

func SumLegacySettlementManifestView(view *LegacySettlementManifestView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedRatio + parsedUnitPrice + float64(parsedExpiresAt), nil
}

func LegacySettlementManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func LegacySettlementManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LegacySettlementManifestBudgetFit counts how many amounts fit in a budget of 42702.0, in order.
func LegacySettlementManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42702.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
