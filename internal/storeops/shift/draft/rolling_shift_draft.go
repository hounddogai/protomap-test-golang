// Package draft holds the rolling shift draft records of storeops's shift work, and the rules, stores, and
// calculations around them.
package draft

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingShiftDraftStatus where a rolling shift draft is in its life cycle.
type RollingShiftDraftStatus string

const (
	RollingShiftDraftStatusDraft     RollingShiftDraftStatus = "draft"
	RollingShiftDraftStatusPending   RollingShiftDraftStatus = "pending"
	RollingShiftDraftStatusActive    RollingShiftDraftStatus = "active"
	RollingShiftDraftStatusSuspended RollingShiftDraftStatus = "suspended"
	RollingShiftDraftStatusClosed    RollingShiftDraftStatus = "closed"
)

// RollingShiftDraft is the record of a rolling shift draft and its current status.
type RollingShiftDraft struct {
	Code         string
	Title        string
	LeadTimeDays int
	Description  string
	Version      int
	Maximum      float64
	Rate         float64
	Label        string
	Attempts     int
	Ratio        float64
	EndsAt       int
	Status       RollingShiftDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingShiftDraft) IsTerminal() bool {
	switch r.Status {
	case RollingShiftDraftStatusClosed:
		return true
	}
	return false
}

func (r *RollingShiftDraft) CanMoveTo(next RollingShiftDraftStatus) bool {
	switch r.Status {
	case RollingShiftDraftStatusDraft:
		switch next {
		case RollingShiftDraftStatusPending, RollingShiftDraftStatusActive:
			return true
		}
		return false
	case RollingShiftDraftStatusPending:
		return next == RollingShiftDraftStatusSuspended
	case RollingShiftDraftStatusActive:
		switch next {
		case RollingShiftDraftStatusSuspended, RollingShiftDraftStatusClosed:
			return true
		}
		return false
	case RollingShiftDraftStatusSuspended:
		return next == RollingShiftDraftStatusClosed
	}
	return false
}

func (r *RollingShiftDraft) MoveTo(next RollingShiftDraftStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling shift draft %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	r.Version += 1
	return nil
}

func (r *RollingShiftDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rolling shift draft", r.Code)
}

func (r *RollingShiftDraft) ProjectedValue() float64 {
	return math.Round((float64(r.EndsAt)+r.Maximum)*100) / 100
}

func (r *RollingShiftDraft) Copy() *RollingShiftDraft {
	return &RollingShiftDraft{
		Code:         r.Code,
		Title:        r.Title,
		LeadTimeDays: r.LeadTimeDays,
		Description:  r.Description,
		Version:      r.Version,
		Maximum:      r.Maximum,
		Rate:         r.Rate,
		Label:        r.Label,
		Attempts:     r.Attempts,
		Ratio:        r.Ratio,
		EndsAt:       r.EndsAt,
		Status:       r.Status,
	}
}

func (r *RollingShiftDraft) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingShiftDraft starts a rolling shift draft in status draft.
func NewRollingShiftDraft(code string, title string) *RollingShiftDraft {
	return &RollingShiftDraft{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		Description:  "",
		Version:      0,
		Maximum:      0.0,
		Rate:         0.0,
		Label:        "",
		Attempts:     0,
		Ratio:        0.0,
		EndsAt:       0,
		Status:       RollingShiftDraftStatusDraft,
	}
}

// RollingShiftDraftRule is a rule a rolling shift draft must pass. Check returns its problems, or none.
type RollingShiftDraftRule interface {
	Check(item *RollingShiftDraft) []string
}

type RollingShiftDraftRequiredDescriptionRule struct {
	Message string
}

var _ RollingShiftDraftRule = (*RollingShiftDraftRequiredDescriptionRule)(nil)

func (r *RollingShiftDraftRequiredDescriptionRule) Check(item *RollingShiftDraft) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingShiftDraftLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ RollingShiftDraftRule = (*RollingShiftDraftLeadTimeDaysRangeRule)(nil)

func (r *RollingShiftDraftLeadTimeDaysRangeRule) Check(item *RollingShiftDraft) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, r.Max))
	}
	return problems
}

type RollingShiftDraftRequiredTitleRule struct {
	Message string
}

var _ RollingShiftDraftRule = (*RollingShiftDraftRequiredTitleRule)(nil)

func (r *RollingShiftDraftRequiredTitleRule) Check(item *RollingShiftDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingShiftDraftMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RollingShiftDraftRule = (*RollingShiftDraftMaximumRangeRule)(nil)

func (r *RollingShiftDraftMaximumRangeRule) Check(item *RollingShiftDraft) []string {
	value := item.Maximum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingShiftDraftAllowedTitleRule struct {
	Allowed []string
}

var _ RollingShiftDraftRule = (*RollingShiftDraftAllowedTitleRule)(nil)

func (r *RollingShiftDraftAllowedTitleRule) Check(item *RollingShiftDraft) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

// RollingShiftDraftValidator runs every rule of a rolling shift draft.
type RollingShiftDraftValidator struct {
	Rules []RollingShiftDraftRule
}

func (r *RollingShiftDraftValidator) Validate(item *RollingShiftDraft) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingShiftDraftValidator) RequireValid(item *RollingShiftDraft) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingShiftDraftValidator) ValidateAll(items []*RollingShiftDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingShiftDraftValidator() *RollingShiftDraftValidator {
	return &RollingShiftDraftValidator{
		Rules: []RollingShiftDraftRule{
			&RollingShiftDraftRequiredDescriptionRule{Message: "rolling shift draft needs this field"},
			&RollingShiftDraftLeadTimeDaysRangeRule{Min: 32, Max: 80},
			&RollingShiftDraftRequiredTitleRule{Message: "rolling shift draft needs a value"},
			&RollingShiftDraftMaximumRangeRule{Min: 4.4, Max: 4087.1},
			&RollingShiftDraftAllowedTitleRule{Allowed: []string{"legacy", "seasonal", "adaptive"}},
		},
	}
}

// RollingShiftDraftModifier is one step of the rolling shift draft calculation.
type RollingShiftDraftModifier interface {
	Describe() string
	Adjust(item *RollingShiftDraft, value float64) float64
}

type TitleRollingShiftDraftAdjuster struct {
	Factors map[string]float64
}

var _ RollingShiftDraftModifier = (*TitleRollingShiftDraftAdjuster)(nil)

func (trsda *TitleRollingShiftDraftAdjuster) Describe() string {
	return "by title"
}

func (trsda *TitleRollingShiftDraftAdjuster) Adjust(item *RollingShiftDraft, value float64) float64 {
	factor, ok := trsda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRollingShiftDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingShiftDraftModifier = (*FlaggedRollingShiftDraftAdjuster)(nil)

func (f *FlaggedRollingShiftDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingShiftDraftAdjuster) Adjust(item *RollingShiftDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RollingShiftDraftRatioOffsetAdjuster struct {
	Weight float64
}

var _ RollingShiftDraftModifier = (*RollingShiftDraftRatioOffsetAdjuster)(nil)

func (r *RollingShiftDraftRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", r.Weight)
}

func (r *RollingShiftDraftRatioOffsetAdjuster) Adjust(item *RollingShiftDraft, value float64) float64 {
	return value + item.Ratio*r.Weight
}

type TieredRollingShiftDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingShiftDraftModifier = (*TieredRollingShiftDraftAdjuster)(nil)

func (trsda *TieredRollingShiftDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trsda.Bounds))
}

func (trsda *TieredRollingShiftDraftAdjuster) Adjust(item *RollingShiftDraft, value float64) float64 {
	for index := range len(trsda.Bounds) {
		if value <= trsda.Bounds[index] && index < len(trsda.Rates) {
			return value * trsda.Rates[index]
		}
	}
	return value
}

// RollingShiftDraftEngine runs the rolling shift draft steps in order and keeps a trace of each.
type RollingShiftDraftEngine struct {
	Steps   []RollingShiftDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingShiftDraftEngine) Run(item *RollingShiftDraft) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingShiftDraftEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingShiftDraftEngine) EvaluateAll(items []*RollingShiftDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRollingShiftDraftEngine(flagsValue *flags.Registry) *RollingShiftDraftEngine {
	return &RollingShiftDraftEngine{
		Steps: []RollingShiftDraftModifier{
			&TitleRollingShiftDraftAdjuster{Factors: map[string]float64{"central": 1.26}},
			&FlaggedRollingShiftDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-shift-draft-regional",
				Percent: 7.9,
			},
			&RollingShiftDraftRatioOffsetAdjuster{Weight: 0.2},
			&TieredRollingShiftDraftAdjuster{
				Bounds: []float64{95.0, 5371.0, 6966.0},
				Rates:  []float64{0.85, 0.9, 0.93},
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 48462.2,
	}
}

func MergeRollingShiftDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingShiftDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
