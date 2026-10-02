package draft

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingGroupStatus where a onboarding group is in its life cycle.
type OnboardingGroupStatus string

const (
	OnboardingGroupStatusNew     OnboardingGroupStatus = "new"
	OnboardingGroupStatusQueued  OnboardingGroupStatus = "queued"
	OnboardingGroupStatusRunning OnboardingGroupStatus = "running"
	OnboardingGroupStatusDone    OnboardingGroupStatus = "done"
	OnboardingGroupStatusFailed  OnboardingGroupStatus = "failed"
)

// OnboardingGroup is one onboarding group, with what the planners need to act on it.
type OnboardingGroup struct {
	Code        string
	Title       string
	ExternalRef string
	BasketSize  int
	Limit       int
	Rate        float64
	UpdatedAt   int
	WindowDays  int
	Ratio       float64
	Status      OnboardingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingGroup) IsTerminal() bool {
	switch o.Status {
	case OnboardingGroupStatusFailed:
		return true
	}
	return false
}

func (o *OnboardingGroup) CanMoveTo(next OnboardingGroupStatus) bool {
	switch o.Status {
	case OnboardingGroupStatusNew:
		switch next {
		case OnboardingGroupStatusRunning, OnboardingGroupStatusDone:
			return true
		}
		return false
	case OnboardingGroupStatusQueued:
		switch next {
		case OnboardingGroupStatusRunning, OnboardingGroupStatusDone:
			return true
		}
		return false
	case OnboardingGroupStatusRunning:
		switch next {
		case OnboardingGroupStatusFailed:
			return true
		}
		return false
	case OnboardingGroupStatusDone:
		return next == OnboardingGroupStatusFailed
	}
	return false
}

func (o *OnboardingGroup) MoveTo(next OnboardingGroupStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding group %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingGroup) Label() string {
	return fmt.Sprintf("%v %v", "onboarding group", o.Code)
}

func (o *OnboardingGroup) ProjectedVolume() float64 {
	return math.Round(float64(o.UpdatedAt)*float64(o.WindowDays)*100) / 100
}

func (o *OnboardingGroup) Copy() *OnboardingGroup {
	return &OnboardingGroup{
		Code:        o.Code,
		Title:       o.Title,
		ExternalRef: o.ExternalRef,
		BasketSize:  o.BasketSize,
		Limit:       o.Limit,
		Rate:        o.Rate,
		UpdatedAt:   o.UpdatedAt,
		WindowDays:  o.WindowDays,
		Ratio:       o.Ratio,
		Status:      o.Status,
	}
}

func (o *OnboardingGroup) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingGroup starts a onboarding group in status new.
func NewOnboardingGroup(code string, title string) *OnboardingGroup {
	return &OnboardingGroup{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		BasketSize:  0,
		Limit:       0,
		Rate:        0.0,
		UpdatedAt:   0,
		WindowDays:  0,
		Ratio:       0.0,
		Status:      OnboardingGroupStatusNew,
	}
}

// OnboardingGroupRule is a rule a onboarding group must pass. Check returns its problems, or none.
type OnboardingGroupRule interface {
	Check(item *OnboardingGroup) []string
}

type OnboardingGroupRequiredTitleRule struct {
	Message string
}

var _ OnboardingGroupRule = (*OnboardingGroupRequiredTitleRule)(nil)

func (o *OnboardingGroupRequiredTitleRule) Check(item *OnboardingGroup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingGroupExternalRefLengthRule struct {
	MaxLength int
}

var _ OnboardingGroupRule = (*OnboardingGroupExternalRefLengthRule)(nil)

func (o *OnboardingGroupExternalRefLengthRule) Check(item *OnboardingGroup) []string {
	size := len(item.ExternalRef)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingGroupRequiredCodeRule struct {
	Message string
}

var _ OnboardingGroupRule = (*OnboardingGroupRequiredCodeRule)(nil)

func (o *OnboardingGroupRequiredCodeRule) Check(item *OnboardingGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingGroupCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingGroupRule = (*OnboardingGroupCodeLengthRule)(nil)

func (o *OnboardingGroupCodeLengthRule) Check(item *OnboardingGroup) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingGroupAllowedExternalRefRule struct {
	Allowed []string
}

var _ OnboardingGroupRule = (*OnboardingGroupAllowedExternalRefRule)(nil)

func (o *OnboardingGroupAllowedExternalRefRule) Check(item *OnboardingGroup) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is duplicated", item.ExternalRef)}
	}
	return []string{}
}

// OnboardingGroupValidator runs every rule of a onboarding group.
type OnboardingGroupValidator struct {
	Rules []OnboardingGroupRule
}

func (o *OnboardingGroupValidator) Validate(item *OnboardingGroup) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingGroupValidator) RequireValid(item *OnboardingGroup) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingGroupValidator) ValidateAll(items []*OnboardingGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingGroupValidator() *OnboardingGroupValidator {
	return &OnboardingGroupValidator{
		Rules: []OnboardingGroupRule{
			&OnboardingGroupRequiredTitleRule{Message: "onboarding group needs a value"},
			&OnboardingGroupExternalRefLengthRule{MaxLength: 80},
			&OnboardingGroupRequiredCodeRule{Message: "onboarding group needs a value"},
			&OnboardingGroupCodeLengthRule{MaxLength: 1000},
			&OnboardingGroupAllowedExternalRefRule{Allowed: []string{"scheduled", "default"}},
		},
	}
}

// OnboardingGroupFactor is one step of the onboarding group calculation.
type OnboardingGroupFactor interface {
	Describe() string
	Adjust(item *OnboardingGroup, value float64) float64
}

type RoundingOnboardingGroupAdjuster struct {
	Step float64
}

var _ OnboardingGroupFactor = (*RoundingOnboardingGroupAdjuster)(nil)

func (r *RoundingOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingGroupAdjuster) Adjust(item *OnboardingGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleOnboardingGroupAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingGroupFactor = (*TitleOnboardingGroupAdjuster)(nil)

func (toga *TitleOnboardingGroupAdjuster) Describe() string {
	return "by title"
}

func (toga *TitleOnboardingGroupAdjuster) Adjust(item *OnboardingGroup, value float64) float64 {
	factor, ok := toga.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumOnboardingGroupAdjuster struct {
	Minimum float64
}

var _ OnboardingGroupFactor = (*MinimumOnboardingGroupAdjuster)(nil)

func (m *MinimumOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingGroupAdjuster) Adjust(item *OnboardingGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentOnboardingGroupAdjuster struct {
	Percent float64
}

var _ OnboardingGroupFactor = (*PercentOnboardingGroupAdjuster)(nil)

func (p *PercentOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingGroupAdjuster) Adjust(item *OnboardingGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedOnboardingGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingGroupFactor = (*FlaggedOnboardingGroupAdjuster)(nil)

func (f *FlaggedOnboardingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingGroupAdjuster) Adjust(item *OnboardingGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OnboardingGroupEngine runs the onboarding group steps in order and keeps a trace of each.
type OnboardingGroupEngine struct {
	Steps   []OnboardingGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingGroupEngine) Evaluate(item *OnboardingGroup) float64 {
	current := item.ProjectedVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingGroupEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingGroupEngine) EvaluateAll(items []*OnboardingGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingGroupEngine(flagsValue *flags.Registry) *OnboardingGroupEngine {
	return &OnboardingGroupEngine{
		Steps: []OnboardingGroupFactor{
			&RoundingOnboardingGroupAdjuster{Step: 0.05},
			&TitleOnboardingGroupAdjuster{Factors: map[string]float64{"west": 1.03, "central": 1.1}},
			&MinimumOnboardingGroupAdjuster{Minimum: 39.9},
			&PercentOnboardingGroupAdjuster{Percent: -22.8},
			&FlaggedOnboardingGroupAdjuster{Flags: flagsValue, Flag: "onboarding-group-batched", Percent: -5.7},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 78928.8,
	}
}

func OnboardingGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func OnboardingGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
