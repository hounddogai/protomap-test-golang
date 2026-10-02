package budget

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityGroupStatus where a listing quality group is in its life cycle.
type ListingQualityGroupStatus string

const (
	ListingQualityGroupStatusIdle     ListingQualityGroupStatus = "idle"
	ListingQualityGroupStatusWarming  ListingQualityGroupStatus = "warming"
	ListingQualityGroupStatusReady    ListingQualityGroupStatus = "ready"
	ListingQualityGroupStatusDraining ListingQualityGroupStatus = "draining"
	ListingQualityGroupStatusStopped  ListingQualityGroupStatus = "stopped"
)

// ListingQualityGroup is one listing quality group, with what the planners need to act on it.
type ListingQualityGroup struct {
	Code            string
	Label           string
	Threshold       float64
	Locale          string
	Minimum         float64
	FloorValue      float64
	Name            string
	Reviewer        string
	MarginRate      float64
	DurationMinutes int
	Description     string
	Status          ListingQualityGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityGroup) IsTerminal() bool {
	switch l.Status {
	case ListingQualityGroupStatusStopped:
		return true
	}
	return false
}

func (l *ListingQualityGroup) CanMoveTo(next ListingQualityGroupStatus) bool {
	switch l.Status {
	case ListingQualityGroupStatusIdle:
		switch next {
		case ListingQualityGroupStatusWarming, ListingQualityGroupStatusStopped:
			return true
		}
		return false
	case ListingQualityGroupStatusWarming:
		switch next {
		case ListingQualityGroupStatusReady, ListingQualityGroupStatusDraining:
			return true
		}
		return false
	case ListingQualityGroupStatusReady:
		return next == ListingQualityGroupStatusStopped
	case ListingQualityGroupStatusDraining:
		switch next {
		case ListingQualityGroupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityGroup) MoveTo(next ListingQualityGroupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality group %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality group", l.Code)
}

func (l *ListingQualityGroup) AdjustedLoad() float64 {
	return math.Round((l.MarginRate-l.FloorValue)*100) / 100
}

func (l *ListingQualityGroup) Copy() *ListingQualityGroup {
	return &ListingQualityGroup{
		Code:            l.Code,
		Label:           l.Label,
		Threshold:       l.Threshold,
		Locale:          l.Locale,
		Minimum:         l.Minimum,
		FloorValue:      l.FloorValue,
		Name:            l.Name,
		Reviewer:        l.Reviewer,
		MarginRate:      l.MarginRate,
		DurationMinutes: l.DurationMinutes,
		Description:     l.Description,
		Status:          l.Status,
	}
}

func (l *ListingQualityGroup) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewListingQualityGroup starts a listing quality group in status idle.
func NewListingQualityGroup(code string, label string) *ListingQualityGroup {
	return &ListingQualityGroup{
		Code:            code,
		Label:           label,
		Threshold:       0.0,
		Locale:          "",
		Minimum:         0.0,
		FloorValue:      0.0,
		Name:            "",
		Reviewer:        "",
		MarginRate:      0.0,
		DurationMinutes: 0,
		Description:     "",
		Status:          ListingQualityGroupStatusIdle,
	}
}

// ListingQualityGroupRule is a rule a listing quality group must pass. Check returns its problems, or none.
type ListingQualityGroupRule interface {
	Check(item *ListingQualityGroup) []string
}

type ListingQualityGroupLabelLengthRule struct {
	MaxLength int
}

var _ ListingQualityGroupRule = (*ListingQualityGroupLabelLengthRule)(nil)

func (l *ListingQualityGroupLabelLengthRule) Check(item *ListingQualityGroup) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityGroupRequiredCodeRule struct {
	Message string
}

var _ ListingQualityGroupRule = (*ListingQualityGroupRequiredCodeRule)(nil)

func (l *ListingQualityGroupRequiredCodeRule) Check(item *ListingQualityGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityGroupMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityGroupRule = (*ListingQualityGroupMinimumRangeRule)(nil)

func (l *ListingQualityGroupMinimumRangeRule) Check(item *ListingQualityGroup) []string {
	value := item.Minimum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityGroupNameLengthRule struct {
	MaxLength int
}

var _ ListingQualityGroupRule = (*ListingQualityGroupNameLengthRule)(nil)

func (l *ListingQualityGroupNameLengthRule) Check(item *ListingQualityGroup) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityGroupValidator runs every rule of a listing quality group.
type ListingQualityGroupValidator struct {
	Rules []ListingQualityGroupRule
}

func (l *ListingQualityGroupValidator) Validate(item *ListingQualityGroup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityGroupValidator) RequireValid(item *ListingQualityGroup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityGroupValidator) ValidateAll(items []*ListingQualityGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityGroupValidator() *ListingQualityGroupValidator {
	return &ListingQualityGroupValidator{
		Rules: []ListingQualityGroupRule{
			&ListingQualityGroupLabelLengthRule{MaxLength: 64},
			&ListingQualityGroupRequiredCodeRule{Message: "listing quality group needs an entry"},
			&ListingQualityGroupMinimumRangeRule{Min: 7.4, Max: 2321.5},
			&ListingQualityGroupNameLengthRule{MaxLength: 1000},
		},
	}
}

// ListingQualityGroupFactor is one step of the listing quality group calculation.
type ListingQualityGroupFactor interface {
	Describe() string
	Adjust(item *ListingQualityGroup, value float64) float64
}

type LocaleListingQualityGroupAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityGroupFactor = (*LocaleListingQualityGroupAdjuster)(nil)

func (l *LocaleListingQualityGroupAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleListingQualityGroupAdjuster) Adjust(item *ListingQualityGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingListingQualityGroupAdjuster struct {
	Step float64
}

var _ ListingQualityGroupFactor = (*RoundingListingQualityGroupAdjuster)(nil)

func (r *RoundingListingQualityGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityGroupAdjuster) Adjust(item *ListingQualityGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentListingQualityGroupAdjuster struct {
	Percent float64
}

var _ ListingQualityGroupFactor = (*PercentListingQualityGroupAdjuster)(nil)

func (p *PercentListingQualityGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityGroupAdjuster) Adjust(item *ListingQualityGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ListingQualityGroupEngine runs the listing quality group steps in order and keeps a trace of each.
type ListingQualityGroupEngine struct {
	Steps   []ListingQualityGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityGroupEngine) Price(item *ListingQualityGroup) float64 {
	current := item.AdjustedLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityGroupEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityGroupEngine) EvaluateAll(items []*ListingQualityGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingQualityGroupEngine() *ListingQualityGroupEngine {
	return &ListingQualityGroupEngine{
		Steps: []ListingQualityGroupFactor{
			&LocaleListingQualityGroupAdjuster{Factors: map[string]float64{"central": 0.94, "north": 0.75}},
			&RoundingListingQualityGroupAdjuster{Step: 0.05},
			&PercentListingQualityGroupAdjuster{Percent: 24.2},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 77404.6,
	}
}

func ListingQualityGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeListingQualityGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingQualityGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
