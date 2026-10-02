// Package window holds the funnel window records of insights's funnel work, and the rules, stores, and
// calculations around them.
package window

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelWindowStatus where a funnel window is in its life cycle.
type FunnelWindowStatus string

const (
	FunnelWindowStatusPlanned    FunnelWindowStatus = "planned"
	FunnelWindowStatusScheduled  FunnelWindowStatus = "scheduled"
	FunnelWindowStatusInProgress FunnelWindowStatus = "in_progress"
	FunnelWindowStatusCompleted  FunnelWindowStatus = "completed"
	FunnelWindowStatusCancelled  FunnelWindowStatus = "cancelled"
)

// FunnelWindow is the record of a funnel window and its current status.
type FunnelWindow struct {
	Code       string
	Name       string
	Weight     float64
	Pinned     bool
	Attributes map[string]string
	Version    int
	Status     FunnelWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelWindow) IsTerminal() bool {
	switch f.Status {
	case FunnelWindowStatusCancelled:
		return true
	}
	return false
}

func (f *FunnelWindow) CanMoveTo(next FunnelWindowStatus) bool {
	switch f.Status {
	case FunnelWindowStatusPlanned:
		return next == FunnelWindowStatusCompleted
	case FunnelWindowStatusScheduled:
		return next == FunnelWindowStatusCancelled
	case FunnelWindowStatusInProgress:
		return next == FunnelWindowStatusCompleted
	case FunnelWindowStatusCompleted:
		return next == FunnelWindowStatusCancelled
	}
	return false
}

func (f *FunnelWindow) MoveTo(next FunnelWindowStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel window %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FunnelWindow) Label() string {
	return fmt.Sprintf("%v %v", "funnel window", f.Code)
}

func (f *FunnelWindow) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FunnelWindow) NetVolume() float64 {
	return math.Round(f.Weight*float64(f.Version)*100) / 100
}

func (f *FunnelWindow) Copy() *FunnelWindow {
	return &FunnelWindow{
		Code:       f.Code,
		Name:       f.Name,
		Weight:     f.Weight,
		Pinned:     f.Pinned,
		Attributes: f.Attributes,
		Version:    f.Version,
		Status:     f.Status,
	}
}

func (f *FunnelWindow) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFunnelWindow starts a funnel window in status planned.
func NewFunnelWindow(code string, name string) *FunnelWindow {
	return &FunnelWindow{
		Code:       code,
		Name:       name,
		Weight:     0.0,
		Pinned:     false,
		Attributes: map[string]string{},
		Version:    0,
		Status:     FunnelWindowStatusPlanned,
	}
}

// FunnelWindowRule is a rule a funnel window must pass. Check returns its problems, or none.
type FunnelWindowRule interface {
	Check(item *FunnelWindow) []string
}

type FunnelWindowCodePrefixRule struct {
	Prefix string
}

var _ FunnelWindowRule = (*FunnelWindowCodePrefixRule)(nil)

func (f *FunnelWindowCodePrefixRule) Check(item *FunnelWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelWindowCodeLengthRule struct {
	MaxLength int
}

var _ FunnelWindowRule = (*FunnelWindowCodeLengthRule)(nil)

func (f *FunnelWindowCodeLengthRule) Check(item *FunnelWindow) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelWindowAllowedNameRule struct {
	Allowed []string
}

var _ FunnelWindowRule = (*FunnelWindowAllowedNameRule)(nil)

func (f *FunnelWindowAllowedNameRule) Check(item *FunnelWindow) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type FunnelWindowWeightRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelWindowRule = (*FunnelWindowWeightRangeRule)(nil)

func (f *FunnelWindowWeightRangeRule) Check(item *FunnelWindow) []string {
	value := item.Weight
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, f.Max))
	}
	return problems
}

type FunnelWindowVersionRangeRule struct {
	Min int
	Max int
}

var _ FunnelWindowRule = (*FunnelWindowVersionRangeRule)(nil)

func (f *FunnelWindowVersionRangeRule) Check(item *FunnelWindow) []string {
	value := item.Version
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, f.Max))
	}
	return problems
}

// FunnelWindowValidator runs every rule of a funnel window.
type FunnelWindowValidator struct {
	Rules []FunnelWindowRule
}

func (f *FunnelWindowValidator) Validate(item *FunnelWindow) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelWindowValidator) RequireValid(item *FunnelWindow) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelWindowValidator) ValidateAll(items []*FunnelWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelWindowValidator() *FunnelWindowValidator {
	return &FunnelWindowValidator{
		Rules: []FunnelWindowRule{
			&FunnelWindowCodePrefixRule{Prefix: "Q"},
			&FunnelWindowCodeLengthRule{MaxLength: 32},
			&FunnelWindowAllowedNameRule{Allowed: []string{"tiered", "capped"}},
			&FunnelWindowWeightRangeRule{Min: 1.6, Max: 1666.5},
			&FunnelWindowVersionRangeRule{Min: 32, Max: 1000},
		},
	}
}

func FunnelWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeFunnelWindow runs the default retry policy against a probe that succeeds late.
func ProbeFunnelWindow() int {
	policy := retry.DefaultPolicy("funnel-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FunnelWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.04
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FunnelWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
