package baseline

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunSegmentStatus where a forecast run segment is in its life cycle.
type ForecastRunSegmentStatus string

const (
	ForecastRunSegmentStatusIdle     ForecastRunSegmentStatus = "idle"
	ForecastRunSegmentStatusWarming  ForecastRunSegmentStatus = "warming"
	ForecastRunSegmentStatusReady    ForecastRunSegmentStatus = "ready"
	ForecastRunSegmentStatusDraining ForecastRunSegmentStatus = "draining"
	ForecastRunSegmentStatusStopped  ForecastRunSegmentStatus = "stopped"
)

// ForecastRunSegment is the record of a forecast run segment and its current status.
type ForecastRunSegment struct {
	Code     string
	Label    string
	Pinned   bool
	Attempts int
	Summary  string
	Status   ForecastRunSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunSegment) IsTerminal() bool {
	switch f.Status {
	case ForecastRunSegmentStatusStopped:
		return true
	}
	return false
}

func (f *ForecastRunSegment) CanMoveTo(next ForecastRunSegmentStatus) bool {
	switch f.Status {
	case ForecastRunSegmentStatusIdle:
		switch next {
		case ForecastRunSegmentStatusReady:
			return true
		}
		return false
	case ForecastRunSegmentStatusWarming:
		switch next {
		case ForecastRunSegmentStatusDraining:
			return true
		}
		return false
	case ForecastRunSegmentStatusReady:
		switch next {
		case ForecastRunSegmentStatusDraining, ForecastRunSegmentStatusStopped:
			return true
		}
		return false
	case ForecastRunSegmentStatusDraining:
		return next == ForecastRunSegmentStatusStopped
	}
	return false
}

func (f *ForecastRunSegment) MoveTo(next ForecastRunSegmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run segment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunSegment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *ForecastRunSegment) MeasuredValue() float64 {
	return float64(f.Attempts)
}

func (f *ForecastRunSegment) Copy() *ForecastRunSegment {
	return &ForecastRunSegment{
		Code:     f.Code,
		Label:    f.Label,
		Pinned:   f.Pinned,
		Attempts: f.Attempts,
		Summary:  f.Summary,
		Status:   f.Status,
	}
}

func (f *ForecastRunSegment) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewForecastRunSegment starts a forecast run segment in status idle.
func NewForecastRunSegment(code string, label string) *ForecastRunSegment {
	return &ForecastRunSegment{
		Code:     code,
		Label:    label,
		Pinned:   false,
		Attempts: 0,
		Summary:  "",
		Status:   ForecastRunSegmentStatusIdle,
	}
}

// ForecastRunSegmentRule is a rule a forecast run segment must pass. Check returns its problems, or none.
type ForecastRunSegmentRule interface {
	Check(item *ForecastRunSegment) []string
}

type ForecastRunSegmentCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunSegmentRule = (*ForecastRunSegmentCodePrefixRule)(nil)

func (f *ForecastRunSegmentCodePrefixRule) Check(item *ForecastRunSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunSegmentPinnedGuardRule struct {
	Limit int
}

var _ ForecastRunSegmentRule = (*ForecastRunSegmentPinnedGuardRule)(nil)

func (f *ForecastRunSegmentPinnedGuardRule) Check(item *ForecastRunSegment) []string {
	if item.Pinned && item.Attempts > f.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while pinned", item.Attempts, f.Limit)}
	}
	return []string{}
}

type ForecastRunSegmentLabelLengthRule struct {
	MaxLength int
}

var _ ForecastRunSegmentRule = (*ForecastRunSegmentLabelLengthRule)(nil)

func (f *ForecastRunSegmentLabelLengthRule) Check(item *ForecastRunSegment) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunSegmentCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunSegmentRule = (*ForecastRunSegmentCodeLengthRule)(nil)

func (f *ForecastRunSegmentCodeLengthRule) Check(item *ForecastRunSegment) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunSegmentAllowedLabelRule struct {
	Allowed []string
}

var _ ForecastRunSegmentRule = (*ForecastRunSegmentAllowedLabelRule)(nil)

func (f *ForecastRunSegmentAllowedLabelRule) Check(item *ForecastRunSegment) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is unknown", item.Label)}
	}
	return []string{}
}

// ForecastRunSegmentValidator runs every rule of a forecast run segment.
type ForecastRunSegmentValidator struct {
	Rules []ForecastRunSegmentRule
}

func (f *ForecastRunSegmentValidator) Validate(item *ForecastRunSegment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunSegmentValidator) RequireValid(item *ForecastRunSegment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunSegmentValidator) ValidateAll(items []*ForecastRunSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunSegmentValidator() *ForecastRunSegmentValidator {
	return &ForecastRunSegmentValidator{
		Rules: []ForecastRunSegmentRule{
			&ForecastRunSegmentCodePrefixRule{Prefix: "OPS"},
			&ForecastRunSegmentPinnedGuardRule{Limit: 32},
			&ForecastRunSegmentLabelLengthRule{MaxLength: 255},
			&ForecastRunSegmentCodeLengthRule{MaxLength: 120},
			&ForecastRunSegmentAllowedLabelRule{Allowed: []string{"regional"}},
		},
	}
}

// ForecastRunSegmentView how screens and exports show a forecast run segment.
type ForecastRunSegmentView struct {
	Code        string
	Label       string
	PinnedText  string
	Attempts    string
	SummaryText string
	StatusLabel string
}

func ToForecastRunSegmentView(item *ForecastRunSegment) *ForecastRunSegmentView {
	return &ForecastRunSegmentView{
		Code:        item.Code,
		Label:       item.Label,
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		Attempts:    strconv.Itoa(item.Attempts),
		SummaryText: text.Truncate(item.Summary, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunSegmentViews(items []*ForecastRunSegment) []*ForecastRunSegmentView {
	views := []*ForecastRunSegmentView{}
	for _, item := range items {
		views = append(views, ToForecastRunSegmentView(item))
	}
	return views
}

func SumForecastRunSegmentView(view *ForecastRunSegmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedAttempts), nil
}

// ForecastRunSegmentBudgetFit counts how many amounts fit in a budget of 18142.0, in order.
func ForecastRunSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18142.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeForecastRunSegment runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunSegment() int {
	policy := retry.DefaultPolicy("forecast-run-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ForecastRunSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
