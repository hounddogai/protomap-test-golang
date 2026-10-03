package threshold

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftMetricStatus where a shift metric is in its life cycle.
type ShiftMetricStatus string

const (
	ShiftMetricStatusDraft     ShiftMetricStatus = "draft"
	ShiftMetricStatusPending   ShiftMetricStatus = "pending"
	ShiftMetricStatusActive    ShiftMetricStatus = "active"
	ShiftMetricStatusSuspended ShiftMetricStatus = "suspended"
	ShiftMetricStatusClosed    ShiftMetricStatus = "closed"
)

// ShiftMetric is one shift metric, with what the planners need to act on it.
type ShiftMetric struct {
	Code      string
	Name      string
	Threshold float64
	PromoCode string
	Version   int
	Locale    string
	Amount    float64
	Pinned    bool
	Status    ShiftMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftMetric) IsTerminal() bool {
	switch s.Status {
	case ShiftMetricStatusClosed:
		return true
	}
	return false
}

func (s *ShiftMetric) CanMoveTo(next ShiftMetricStatus) bool {
	switch s.Status {
	case ShiftMetricStatusDraft:
		switch next {
		case ShiftMetricStatusClosed:
			return true
		}
		return false
	case ShiftMetricStatusPending:
		return next == ShiftMetricStatusActive || next == ShiftMetricStatusSuspended
	case ShiftMetricStatusActive:
		return next == ShiftMetricStatusClosed
	case ShiftMetricStatusSuspended:
		switch next {
		case ShiftMetricStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftMetric) MoveTo(next ShiftMetricStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift metric %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *ShiftMetric) Label() string {
	return fmt.Sprintf("%v %v", "shift metric", s.Code)
}

func (s *ShiftMetric) EffectiveTotal() float64 {
	return math.Round((s.Threshold-s.Amount)*100) / 100
}

func (s *ShiftMetric) Copy() *ShiftMetric {
	return &ShiftMetric{
		Code:      s.Code,
		Name:      s.Name,
		Threshold: s.Threshold,
		PromoCode: s.PromoCode,
		Version:   s.Version,
		Locale:    s.Locale,
		Amount:    s.Amount,
		Pinned:    s.Pinned,
		Status:    s.Status,
	}
}

func (s *ShiftMetric) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewShiftMetric starts a shift metric in status draft.
func NewShiftMetric(code string, name string) *ShiftMetric {
	return &ShiftMetric{
		Code:      code,
		Name:      name,
		Threshold: 0.0,
		PromoCode: "",
		Version:   0,
		Locale:    "",
		Amount:    0.0,
		Pinned:    false,
		Status:    ShiftMetricStatusDraft,
	}
}

// ShiftMetricRule is a rule a shift metric must pass. Check returns its problems, or none.
type ShiftMetricRule interface {
	Check(item *ShiftMetric) []string
}

type ShiftMetricRequiredLocaleRule struct {
	Message string
}

var _ ShiftMetricRule = (*ShiftMetricRequiredLocaleRule)(nil)

func (s *ShiftMetricRequiredLocaleRule) Check(item *ShiftMetric) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftMetricCodePrefixRule struct {
	Prefix string
}

var _ ShiftMetricRule = (*ShiftMetricCodePrefixRule)(nil)

func (s *ShiftMetricCodePrefixRule) Check(item *ShiftMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftMetricPinnedGuardRule struct {
	Limit float64
}

var _ ShiftMetricRule = (*ShiftMetricPinnedGuardRule)(nil)

func (s *ShiftMetricPinnedGuardRule) Check(item *ShiftMetric) []string {
	if item.Pinned && item.Threshold > s.Limit {
		return []string{fmt.Sprintf("threshold %v exceeds %v while pinned", item.Threshold, s.Limit)}
	}
	return []string{}
}

type ShiftMetricRequiredNameRule struct {
	Message string
}

var _ ShiftMetricRule = (*ShiftMetricRequiredNameRule)(nil)

func (s *ShiftMetricRequiredNameRule) Check(item *ShiftMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftMetricValidator runs every rule of a shift metric.
type ShiftMetricValidator struct {
	Rules []ShiftMetricRule
}

func (s *ShiftMetricValidator) Validate(item *ShiftMetric) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftMetricValidator) RequireValid(item *ShiftMetric) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftMetricValidator) ValidateAll(items []*ShiftMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftMetricValidator() *ShiftMetricValidator {
	return &ShiftMetricValidator{
		Rules: []ShiftMetricRule{
			&ShiftMetricRequiredLocaleRule{Message: "shift metric needs this field"},
			&ShiftMetricCodePrefixRule{Prefix: "Q"},
			&ShiftMetricPinnedGuardRule{Limit: 1.2},
			&ShiftMetricRequiredNameRule{Message: "shift metric needs this field"},
		},
	}
}

// ShiftMetricStep is one step of the shift metric calculation.
type ShiftMetricStep interface {
	Describe() string
	Adjust(item *ShiftMetric, value float64) float64
}

type PercentShiftMetricAdjuster struct {
	Percent float64
}

var _ ShiftMetricStep = (*PercentShiftMetricAdjuster)(nil)

func (p *PercentShiftMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftMetricAdjuster) Adjust(item *ShiftMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedShiftMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftMetricStep = (*FlaggedShiftMetricAdjuster)(nil)

func (f *FlaggedShiftMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftMetricAdjuster) Adjust(item *ShiftMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingShiftMetricAdjuster struct {
	Step float64
}

var _ ShiftMetricStep = (*RoundingShiftMetricAdjuster)(nil)

func (r *RoundingShiftMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftMetricAdjuster) Adjust(item *ShiftMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ShiftMetricVersionOffsetAdjuster struct {
	Weight float64
}

var _ ShiftMetricStep = (*ShiftMetricVersionOffsetAdjuster)(nil)

func (s *ShiftMetricVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", s.Weight)
}

func (s *ShiftMetricVersionOffsetAdjuster) Adjust(item *ShiftMetric, value float64) float64 {
	return value + float64(item.Version)*s.Weight
}

type LocaleShiftMetricAdjuster struct {
	Factors map[string]float64
}

var _ ShiftMetricStep = (*LocaleShiftMetricAdjuster)(nil)

func (l *LocaleShiftMetricAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleShiftMetricAdjuster) Adjust(item *ShiftMetric, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapShiftMetricAdjuster struct {
	Cap float64
}

var _ ShiftMetricStep = (*CapShiftMetricAdjuster)(nil)

func (c *CapShiftMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftMetricAdjuster) Adjust(item *ShiftMetric, value float64) float64 {
	return min(value, c.Cap)
}

// ShiftMetricEngine runs the shift metric steps in order and keeps a trace of each.
type ShiftMetricEngine struct {
	Steps   []ShiftMetricStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftMetricEngine) Compute(item *ShiftMetric) float64 {
	current := item.EffectiveTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShiftMetricEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftMetricEngine) EvaluateAll(items []*ShiftMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShiftMetricEngine(flagsValue *flags.Registry) *ShiftMetricEngine {
	return &ShiftMetricEngine{
		Steps: []ShiftMetricStep{
			&PercentShiftMetricAdjuster{Percent: -11.8},
			&FlaggedShiftMetricAdjuster{Flags: flagsValue, Flag: "shift-metric-regional", Percent: -9.1},
			&RoundingShiftMetricAdjuster{Step: 0.5},
			&ShiftMetricVersionOffsetAdjuster{Weight: 0.03},
			&LocaleShiftMetricAdjuster{Factors: map[string]float64{"central": 1.04, "online": 1.22}},
			&CapShiftMetricAdjuster{Cap: 20442.0},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 59658.2,
	}
}

// ShiftMetricView how screens and exports show a shift metric.
type ShiftMetricView struct {
	Code        string
	Name        string
	Threshold   string
	PromoCode   string
	Version     string
	LocaleText  string
	Amount      string
	Pinned      string
	StatusLabel string
}

func ToShiftMetricView(item *ShiftMetric) *ShiftMetricView {
	return &ShiftMetricView{
		Code:        item.Code,
		Name:        item.Name,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		PromoCode:   item.PromoCode,
		Version:     strconv.Itoa(item.Version),
		LocaleText:  item.Locale,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShiftMetricViews(items []*ShiftMetric) []*ShiftMetricView {
	views := []*ShiftMetricView{}
	for _, item := range items {
		views = append(views, ToShiftMetricView(item))
	}
	return views
}

func SumShiftMetricView(view *ShiftMetricView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedThreshold + float64(parsedVersion) + parsedAmount, nil
}

func ShiftMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ShiftMetricBudgetFit counts how many amounts fit in a budget of 71984.0, in order.
func ShiftMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71984.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeShiftMetricCode puts a shift metric code in its canonical SM- form.
func NormalizeShiftMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SM-") {
		return clean
	}
	return fmt.Sprintf("SM-%v", strings.ReplaceAll(clean, " ", "-"))
}
