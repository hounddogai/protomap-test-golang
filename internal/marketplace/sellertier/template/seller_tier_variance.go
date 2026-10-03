package template

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierVarianceStatus where a seller tier variance is in its life cycle.
type SellerTierVarianceStatus string

const (
	SellerTierVarianceStatusDraft     SellerTierVarianceStatus = "draft"
	SellerTierVarianceStatusPending   SellerTierVarianceStatus = "pending"
	SellerTierVarianceStatusActive    SellerTierVarianceStatus = "active"
	SellerTierVarianceStatusSuspended SellerTierVarianceStatus = "suspended"
	SellerTierVarianceStatusClosed    SellerTierVarianceStatus = "closed"
)

// SellerTierVariance is one seller tier variance, with what the planners need to act on it.
type SellerTierVariance struct {
	Code        string
	Title       string
	FloorValue  float64
	PackSize    int
	Pinned      bool
	ExternalRef string
	Active      bool
	Status      SellerTierVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierVariance) IsTerminal() bool {
	switch s.Status {
	case SellerTierVarianceStatusClosed:
		return true
	}
	return false
}

func (s *SellerTierVariance) CanMoveTo(next SellerTierVarianceStatus) bool {
	switch s.Status {
	case SellerTierVarianceStatusDraft:
		return next == SellerTierVarianceStatusPending || next == SellerTierVarianceStatusSuspended
	case SellerTierVarianceStatusPending:
		switch next {
		case SellerTierVarianceStatusClosed:
			return true
		}
		return false
	case SellerTierVarianceStatusActive:
		return next == SellerTierVarianceStatusSuspended || next == SellerTierVarianceStatusClosed
	case SellerTierVarianceStatusSuspended:
		switch next {
		case SellerTierVarianceStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierVariance) MoveTo(next SellerTierVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierVariance) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SellerTierVariance) AdjustedTotal() float64 {
	return math.Round(float64(s.PackSize)*s.FloorValue*100) / 100
}

func (s *SellerTierVariance) Copy() *SellerTierVariance {
	return &SellerTierVariance{
		Code:        s.Code,
		Title:       s.Title,
		FloorValue:  s.FloorValue,
		PackSize:    s.PackSize,
		Pinned:      s.Pinned,
		ExternalRef: s.ExternalRef,
		Active:      s.Active,
		Status:      s.Status,
	}
}

func (s *SellerTierVariance) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSellerTierVariance starts a seller tier variance in status draft.
func NewSellerTierVariance(code string, title string) *SellerTierVariance {
	return &SellerTierVariance{
		Code:        code,
		Title:       title,
		FloorValue:  0.0,
		PackSize:    0,
		Pinned:      false,
		ExternalRef: "",
		Active:      false,
		Status:      SellerTierVarianceStatusDraft,
	}
}

// SellerTierVarianceRule is a rule a seller tier variance must pass. Check returns its problems, or none.
type SellerTierVarianceRule interface {
	Check(item *SellerTierVariance) []string
}

type SellerTierVarianceRequiredCodeRule struct {
	Message string
}

var _ SellerTierVarianceRule = (*SellerTierVarianceRequiredCodeRule)(nil)

func (s *SellerTierVarianceRequiredCodeRule) Check(item *SellerTierVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierVarianceCodePrefixRule struct {
	Prefix string
}

var _ SellerTierVarianceRule = (*SellerTierVarianceCodePrefixRule)(nil)

func (s *SellerTierVarianceCodePrefixRule) Check(item *SellerTierVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SellerTierVariancePinnedGuardRule struct {
	Limit float64
}

var _ SellerTierVarianceRule = (*SellerTierVariancePinnedGuardRule)(nil)

func (s *SellerTierVariancePinnedGuardRule) Check(item *SellerTierVariance) []string {
	if item.Pinned && item.FloorValue > s.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while pinned", item.FloorValue, s.Limit)}
	}
	return []string{}
}

type SellerTierVarianceTitleLengthRule struct {
	MaxLength int
}

var _ SellerTierVarianceRule = (*SellerTierVarianceTitleLengthRule)(nil)

func (s *SellerTierVarianceTitleLengthRule) Check(item *SellerTierVariance) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierVarianceValidator runs every rule of a seller tier variance.
type SellerTierVarianceValidator struct {
	Rules []SellerTierVarianceRule
}

func (s *SellerTierVarianceValidator) Validate(item *SellerTierVariance) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierVarianceValidator) RequireValid(item *SellerTierVariance) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierVarianceValidator) ValidateAll(items []*SellerTierVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierVarianceValidator() *SellerTierVarianceValidator {
	return &SellerTierVarianceValidator{
		Rules: []SellerTierVarianceRule{
			&SellerTierVarianceRequiredCodeRule{Message: "seller tier variance needs an entry"},
			&SellerTierVarianceCodePrefixRule{Prefix: "OPS"},
			&SellerTierVariancePinnedGuardRule{Limit: 2.8},
			&SellerTierVarianceTitleLengthRule{MaxLength: 3600},
		},
	}
}

// SellerTierVarianceModifier is one step of the seller tier variance calculation.
type SellerTierVarianceModifier interface {
	Describe() string
	Adjust(item *SellerTierVariance, value float64) float64
}

type FlaggedSellerTierVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierVarianceModifier = (*FlaggedSellerTierVarianceAdjuster)(nil)

func (f *FlaggedSellerTierVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierVarianceAdjuster) Adjust(item *SellerTierVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredSellerTierVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierVarianceModifier = (*TieredSellerTierVarianceAdjuster)(nil)

func (tstva *TieredSellerTierVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstva.Bounds))
}

func (tstva *TieredSellerTierVarianceAdjuster) Adjust(item *SellerTierVariance, value float64) float64 {
	for index := range len(tstva.Bounds) {
		if value <= tstva.Bounds[index] && index < len(tstva.Rates) {
			return value * tstva.Rates[index]
		}
	}
	return value
}

type SellerTierVarianceFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierVarianceModifier = (*SellerTierVarianceFloorValueOffsetAdjuster)(nil)

func (s *SellerTierVarianceFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", s.Weight)
}

func (s *SellerTierVarianceFloorValueOffsetAdjuster) Adjust(item *SellerTierVariance, value float64) float64 {
	return value + item.FloorValue*s.Weight
}

type MinimumSellerTierVarianceAdjuster struct {
	Minimum float64
}

var _ SellerTierVarianceModifier = (*MinimumSellerTierVarianceAdjuster)(nil)

func (m *MinimumSellerTierVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierVarianceAdjuster) Adjust(item *SellerTierVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSellerTierVarianceAdjuster struct {
	Percent float64
}

var _ SellerTierVarianceModifier = (*PercentSellerTierVarianceAdjuster)(nil)

func (p *PercentSellerTierVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierVarianceAdjuster) Adjust(item *SellerTierVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SellerTierVarianceEngine runs the seller tier variance steps in order and keeps a trace of each.
type SellerTierVarianceEngine struct {
	Steps   []SellerTierVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierVarianceEngine) Evaluate(item *SellerTierVariance) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierVarianceEngine) EvaluateAll(items []*SellerTierVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierVarianceEngine(flagsValue *flags.Registry) *SellerTierVarianceEngine {
	return &SellerTierVarianceEngine{
		Steps: []SellerTierVarianceModifier{
			&FlaggedSellerTierVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-variance-capped",
				Percent: 4.2,
			},
			&TieredSellerTierVarianceAdjuster{Bounds: []float64{75.0, 5643.0}, Rates: []float64{1.07, 1.18}},
			&SellerTierVarianceFloorValueOffsetAdjuster{Weight: 1.35},
			&MinimumSellerTierVarianceAdjuster{Minimum: 5.2},
			&PercentSellerTierVarianceAdjuster{Percent: -22.1},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 61410.1,
	}
}

// SellerTierVarianceView how screens and exports show a seller tier variance.
type SellerTierVarianceView struct {
	CodeText    string
	Title       string
	FloorValue  string
	PackSize    string
	Pinned      string
	ExternalRef string
	ActiveText  string
	StatusLabel string
}

func ToSellerTierVarianceView(item *SellerTierVariance) *SellerTierVarianceView {
	return &SellerTierVarianceView{
		CodeText:    text.Truncate(item.Code, 64),
		Title:       text.Truncate(item.Title, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		ExternalRef: text.Truncate(item.ExternalRef, 40),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierVarianceViews(items []*SellerTierVariance) []*SellerTierVarianceView {
	views := []*SellerTierVarianceView{}
	for _, item := range items {
		views = append(views, ToSellerTierVarianceView(item))
	}
	return views
}

func SumSellerTierVarianceView(view *SellerTierVarianceView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedFloorValue + float64(parsedPackSize), nil
}

func SellerTierVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeSellerTierVarianceCode puts a seller tier variance code in its canonical STV- form.
func NormalizeSellerTierVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STV-") {
		return clean
	}
	return fmt.Sprintf("STV-%v", strings.ReplaceAll(clean, " ", "-"))
}
