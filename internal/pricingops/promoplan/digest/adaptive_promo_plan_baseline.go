package digest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptivePromoPlanBaselineStatus where a adaptive promo plan baseline is in its life cycle.
type AdaptivePromoPlanBaselineStatus string

const (
	AdaptivePromoPlanBaselineStatusDraft     AdaptivePromoPlanBaselineStatus = "draft"
	AdaptivePromoPlanBaselineStatusPending   AdaptivePromoPlanBaselineStatus = "pending"
	AdaptivePromoPlanBaselineStatusActive    AdaptivePromoPlanBaselineStatus = "active"
	AdaptivePromoPlanBaselineStatusSuspended AdaptivePromoPlanBaselineStatus = "suspended"
	AdaptivePromoPlanBaselineStatusClosed    AdaptivePromoPlanBaselineStatus = "closed"
)

// AdaptivePromoPlanBaseline is one adaptive promo plan baseline, with what the planners need to act on it.
type AdaptivePromoPlanBaseline struct {
	Code       string
	Title      string
	Source     string
	Version    int
	BasketSize int
	Status     AdaptivePromoPlanBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePromoPlanBaseline) IsTerminal() bool {
	switch a.Status {
	case AdaptivePromoPlanBaselineStatusClosed:
		return true
	}
	return false
}

func (a *AdaptivePromoPlanBaseline) CanMoveTo(next AdaptivePromoPlanBaselineStatus) bool {
	switch a.Status {
	case AdaptivePromoPlanBaselineStatusDraft:
		return next == AdaptivePromoPlanBaselineStatusActive
	case AdaptivePromoPlanBaselineStatusPending:
		return next == AdaptivePromoPlanBaselineStatusSuspended || next == AdaptivePromoPlanBaselineStatusClosed
	case AdaptivePromoPlanBaselineStatusActive:
		return next == AdaptivePromoPlanBaselineStatusSuspended || next == AdaptivePromoPlanBaselineStatusClosed
	case AdaptivePromoPlanBaselineStatusSuspended:
		switch next {
		case AdaptivePromoPlanBaselineStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptivePromoPlanBaseline) MoveTo(next AdaptivePromoPlanBaselineStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive promo plan baseline %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AdaptivePromoPlanBaseline) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Title)
}

func (a *AdaptivePromoPlanBaseline) AdjustedValue() float64 {
	return math.Round((float64(a.Version)-float64(a.BasketSize))*100) / 100
}

func (a *AdaptivePromoPlanBaseline) Copy() *AdaptivePromoPlanBaseline {
	return &AdaptivePromoPlanBaseline{
		Code:       a.Code,
		Title:      a.Title,
		Source:     a.Source,
		Version:    a.Version,
		BasketSize: a.BasketSize,
		Status:     a.Status,
	}
}

func (a *AdaptivePromoPlanBaseline) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAdaptivePromoPlanBaseline starts a adaptive promo plan baseline in status draft.
func NewAdaptivePromoPlanBaseline(code string, title string) *AdaptivePromoPlanBaseline {
	return &AdaptivePromoPlanBaseline{
		Code:       code,
		Title:      title,
		Source:     "",
		Version:    0,
		BasketSize: 0,
		Status:     AdaptivePromoPlanBaselineStatusDraft,
	}
}

// AdaptivePromoPlanBaselineRule is a rule a adaptive promo plan baseline must pass. Check returns its
// problems, or none.
type AdaptivePromoPlanBaselineRule interface {
	Check(item *AdaptivePromoPlanBaseline) []string
}

type AdaptivePromoPlanBaselineTitleLengthRule struct {
	MaxLength int
}

var _ AdaptivePromoPlanBaselineRule = (*AdaptivePromoPlanBaselineTitleLengthRule)(nil)

func (a *AdaptivePromoPlanBaselineTitleLengthRule) Check(item *AdaptivePromoPlanBaseline) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePromoPlanBaselineSourceLengthRule struct {
	MaxLength int
}

var _ AdaptivePromoPlanBaselineRule = (*AdaptivePromoPlanBaselineSourceLengthRule)(nil)

func (a *AdaptivePromoPlanBaselineSourceLengthRule) Check(item *AdaptivePromoPlanBaseline) []string {
	size := len(item.Source)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePromoPlanBaselineRequiredSourceRule struct {
	Message string
}

var _ AdaptivePromoPlanBaselineRule = (*AdaptivePromoPlanBaselineRequiredSourceRule)(nil)

func (a *AdaptivePromoPlanBaselineRequiredSourceRule) Check(item *AdaptivePromoPlanBaseline) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePromoPlanBaselineAllowedCodeRule struct {
	Allowed []string
}

var _ AdaptivePromoPlanBaselineRule = (*AdaptivePromoPlanBaselineAllowedCodeRule)(nil)

func (a *AdaptivePromoPlanBaselineAllowedCodeRule) Check(item *AdaptivePromoPlanBaseline) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type AdaptivePromoPlanBaselineCodePrefixRule struct {
	Prefix string
}

var _ AdaptivePromoPlanBaselineRule = (*AdaptivePromoPlanBaselineCodePrefixRule)(nil)

func (a *AdaptivePromoPlanBaselineCodePrefixRule) Check(item *AdaptivePromoPlanBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AdaptivePromoPlanBaselineValidator runs every rule of a adaptive promo plan baseline.
type AdaptivePromoPlanBaselineValidator struct {
	Rules []AdaptivePromoPlanBaselineRule
}

func (a *AdaptivePromoPlanBaselineValidator) Validate(item *AdaptivePromoPlanBaseline) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptivePromoPlanBaselineValidator) RequireValid(item *AdaptivePromoPlanBaseline) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptivePromoPlanBaselineValidator) ValidateAll(items []*AdaptivePromoPlanBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptivePromoPlanBaselineValidator() *AdaptivePromoPlanBaselineValidator {
	return &AdaptivePromoPlanBaselineValidator{
		Rules: []AdaptivePromoPlanBaselineRule{
			&AdaptivePromoPlanBaselineTitleLengthRule{MaxLength: 1000},
			&AdaptivePromoPlanBaselineSourceLengthRule{MaxLength: 64},
			&AdaptivePromoPlanBaselineRequiredSourceRule{Message: "adaptive promo plan baseline needs a value"},
			&AdaptivePromoPlanBaselineAllowedCodeRule{Allowed: []string{}},
			&AdaptivePromoPlanBaselineCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// AdaptivePromoPlanBaselineModifier is one step of the adaptive promo plan baseline calculation.
type AdaptivePromoPlanBaselineModifier interface {
	Describe() string
	Adjust(item *AdaptivePromoPlanBaseline, value float64) float64
}

type FlaggedAdaptivePromoPlanBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptivePromoPlanBaselineModifier = (*FlaggedAdaptivePromoPlanBaselineAdjuster)(nil)

func (f *FlaggedAdaptivePromoPlanBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptivePromoPlanBaselineAdjuster) Adjust(item *AdaptivePromoPlanBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAdaptivePromoPlanBaselineAdjuster struct {
	Step float64
}

var _ AdaptivePromoPlanBaselineModifier = (*RoundingAdaptivePromoPlanBaselineAdjuster)(nil)

func (r *RoundingAdaptivePromoPlanBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptivePromoPlanBaselineAdjuster) Adjust(item *AdaptivePromoPlanBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAdaptivePromoPlanBaselineAdjuster struct {
	Minimum float64
}

var _ AdaptivePromoPlanBaselineModifier = (*MinimumAdaptivePromoPlanBaselineAdjuster)(nil)

func (m *MinimumAdaptivePromoPlanBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptivePromoPlanBaselineAdjuster) Adjust(item *AdaptivePromoPlanBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAdaptivePromoPlanBaselineAdjuster struct {
	Cap float64
}

var _ AdaptivePromoPlanBaselineModifier = (*CapAdaptivePromoPlanBaselineAdjuster)(nil)

func (c *CapAdaptivePromoPlanBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptivePromoPlanBaselineAdjuster) Adjust(item *AdaptivePromoPlanBaseline, value float64) float64 {
	return min(value, c.Cap)
}

// AdaptivePromoPlanBaselineEngine runs the adaptive promo plan baseline steps in order and keeps a trace of
// each.
type AdaptivePromoPlanBaselineEngine struct {
	Steps   []AdaptivePromoPlanBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptivePromoPlanBaselineEngine) Compute(item *AdaptivePromoPlanBaseline) float64 {
	current := item.AdjustedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptivePromoPlanBaselineEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptivePromoPlanBaselineEngine) EvaluateAll(items []*AdaptivePromoPlanBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAdaptivePromoPlanBaselineEngine(flagsValue *flags.Registry) *AdaptivePromoPlanBaselineEngine {
	return &AdaptivePromoPlanBaselineEngine{
		Steps: []AdaptivePromoPlanBaselineModifier{
			&FlaggedAdaptivePromoPlanBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-promo-plan-baseline-scheduled",
				Percent: -0.9,
			},
			&RoundingAdaptivePromoPlanBaselineAdjuster{Step: 0.1},
			&MinimumAdaptivePromoPlanBaselineAdjuster{Minimum: 36.2},
			&CapAdaptivePromoPlanBaselineAdjuster{Cap: 12778.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 19025.4,
	}
}

// AdaptivePromoPlanBaselineView how screens and exports show a adaptive promo plan baseline.
type AdaptivePromoPlanBaselineView struct {
	Code        string
	Title       string
	Source      string
	VersionText string
	BasketSize  string
	StatusLabel string
}

func ToAdaptivePromoPlanBaselineView(item *AdaptivePromoPlanBaseline) *AdaptivePromoPlanBaselineView {
	return &AdaptivePromoPlanBaselineView{
		Code:        text.Truncate(item.Code, 64),
		Title:       item.Title,
		Source:      text.Truncate(item.Source, 64),
		VersionText: strconv.Itoa(item.Version),
		BasketSize:  strconv.Itoa(item.BasketSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptivePromoPlanBaselineViews(items []*AdaptivePromoPlanBaseline) []*AdaptivePromoPlanBaselineView {
	views := []*AdaptivePromoPlanBaselineView{}
	for _, item := range items {
		views = append(views, ToAdaptivePromoPlanBaselineView(item))
	}
	return views
}

func SumAdaptivePromoPlanBaselineView(view *AdaptivePromoPlanBaselineView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedVersion) + float64(parsedBasketSize), nil
}

func AdaptivePromoPlanBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeAdaptivePromoPlanBaseline runs the default retry policy against a probe that succeeds late.
func ProbeAdaptivePromoPlanBaseline() int {
	policy := retry.DefaultPolicy("adaptive-promo-plan-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
