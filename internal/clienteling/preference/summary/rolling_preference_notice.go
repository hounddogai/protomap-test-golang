package summary

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingPreferenceNoticeStatus where a rolling preference notice is in its life cycle.
type RollingPreferenceNoticeStatus string

const (
	RollingPreferenceNoticeStatusIdle     RollingPreferenceNoticeStatus = "idle"
	RollingPreferenceNoticeStatusWarming  RollingPreferenceNoticeStatus = "warming"
	RollingPreferenceNoticeStatusReady    RollingPreferenceNoticeStatus = "ready"
	RollingPreferenceNoticeStatusDraining RollingPreferenceNoticeStatus = "draining"
	RollingPreferenceNoticeStatusStopped  RollingPreferenceNoticeStatus = "stopped"
)

// RollingPreferenceNotice is one rolling preference notice, with what the planners need to act on it.
type RollingPreferenceNotice struct {
	Code     string
	Title    string
	TaxCode  string
	Priority int
	Timezone string
	Status   RollingPreferenceNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingPreferenceNotice) IsTerminal() bool {
	switch r.Status {
	case RollingPreferenceNoticeStatusStopped:
		return true
	}
	return false
}

func (r *RollingPreferenceNotice) CanMoveTo(next RollingPreferenceNoticeStatus) bool {
	switch r.Status {
	case RollingPreferenceNoticeStatusIdle:
		switch next {
		case RollingPreferenceNoticeStatusReady, RollingPreferenceNoticeStatusStopped:
			return true
		}
		return false
	case RollingPreferenceNoticeStatusWarming:
		return next == RollingPreferenceNoticeStatusReady || next == RollingPreferenceNoticeStatusDraining
	case RollingPreferenceNoticeStatusReady:
		return next == RollingPreferenceNoticeStatusDraining
	case RollingPreferenceNoticeStatusDraining:
		switch next {
		case RollingPreferenceNoticeStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RollingPreferenceNotice) MoveTo(next RollingPreferenceNoticeStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling preference notice %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingPreferenceNotice) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RollingPreferenceNotice) MeasuredValue() float64 {
	return float64(r.Priority)
}

func (r *RollingPreferenceNotice) Copy() *RollingPreferenceNotice {
	return &RollingPreferenceNotice{
		Code:     r.Code,
		Title:    r.Title,
		TaxCode:  r.TaxCode,
		Priority: r.Priority,
		Timezone: r.Timezone,
		Status:   r.Status,
	}
}

func (r *RollingPreferenceNotice) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingPreferenceNotice starts a rolling preference notice in status idle.
func NewRollingPreferenceNotice(code string, title string) *RollingPreferenceNotice {
	return &RollingPreferenceNotice{
		Code:     code,
		Title:    title,
		TaxCode:  "",
		Priority: 0,
		Timezone: "",
		Status:   RollingPreferenceNoticeStatusIdle,
	}
}

// RollingPreferenceNoticeRule is a rule a rolling preference notice must pass. Check returns its problems, or
// none.
type RollingPreferenceNoticeRule interface {
	Check(item *RollingPreferenceNotice) []string
}

type RollingPreferenceNoticeTaxCodeLengthRule struct {
	MaxLength int
}

var _ RollingPreferenceNoticeRule = (*RollingPreferenceNoticeTaxCodeLengthRule)(nil)

func (r *RollingPreferenceNoticeTaxCodeLengthRule) Check(item *RollingPreferenceNotice) []string {
	size := len(item.TaxCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingPreferenceNoticeTimezoneLengthRule struct {
	MaxLength int
}

var _ RollingPreferenceNoticeRule = (*RollingPreferenceNoticeTimezoneLengthRule)(nil)

func (r *RollingPreferenceNoticeTimezoneLengthRule) Check(item *RollingPreferenceNotice) []string {
	size := len(item.Timezone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingPreferenceNoticeRequiredTitleRule struct {
	Message string
}

var _ RollingPreferenceNoticeRule = (*RollingPreferenceNoticeRequiredTitleRule)(nil)

func (r *RollingPreferenceNoticeRequiredTitleRule) Check(item *RollingPreferenceNotice) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPreferenceNoticeCodeLengthRule struct {
	MaxLength int
}

var _ RollingPreferenceNoticeRule = (*RollingPreferenceNoticeCodeLengthRule)(nil)

func (r *RollingPreferenceNoticeCodeLengthRule) Check(item *RollingPreferenceNotice) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingPreferenceNoticeValidator runs every rule of a rolling preference notice.
type RollingPreferenceNoticeValidator struct {
	Rules []RollingPreferenceNoticeRule
}

func (r *RollingPreferenceNoticeValidator) Validate(item *RollingPreferenceNotice) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingPreferenceNoticeValidator) RequireValid(item *RollingPreferenceNotice) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingPreferenceNoticeValidator) ValidateAll(items []*RollingPreferenceNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingPreferenceNoticeValidator() *RollingPreferenceNoticeValidator {
	return &RollingPreferenceNoticeValidator{
		Rules: []RollingPreferenceNoticeRule{
			&RollingPreferenceNoticeTaxCodeLengthRule{MaxLength: 16},
			&RollingPreferenceNoticeTimezoneLengthRule{MaxLength: 80},
			&RollingPreferenceNoticeRequiredTitleRule{Message: "rolling preference notice needs this field"},
			&RollingPreferenceNoticeCodeLengthRule{MaxLength: 86400},
		},
	}
}

// RollingPreferenceNoticeAdjuster is one step of the rolling preference notice calculation.
type RollingPreferenceNoticeAdjuster interface {
	Describe() string
	Adjust(item *RollingPreferenceNotice, value float64) float64
}

type CapRollingPreferenceNoticeAdjuster struct {
	Cap float64
}

var _ RollingPreferenceNoticeAdjuster = (*CapRollingPreferenceNoticeAdjuster)(nil)

func (c *CapRollingPreferenceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingPreferenceNoticeAdjuster) Adjust(item *RollingPreferenceNotice, value float64) float64 {
	return min(value, c.Cap)
}

type RollingPreferenceNoticePriorityOffsetAdjuster struct {
	Weight float64
}

var _ RollingPreferenceNoticeAdjuster = (*RollingPreferenceNoticePriorityOffsetAdjuster)(nil)

func (r *RollingPreferenceNoticePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", r.Weight)
}

func (r *RollingPreferenceNoticePriorityOffsetAdjuster) Adjust(item *RollingPreferenceNotice, value float64) float64 {
	return value + float64(item.Priority)*r.Weight
}

type FlaggedRollingPreferenceNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingPreferenceNoticeAdjuster = (*FlaggedRollingPreferenceNoticeAdjuster)(nil)

func (f *FlaggedRollingPreferenceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingPreferenceNoticeAdjuster) Adjust(item *RollingPreferenceNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RollingPreferenceNoticeEngine runs the rolling preference notice steps in order and keeps a trace of each.
type RollingPreferenceNoticeEngine struct {
	Steps   []RollingPreferenceNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingPreferenceNoticeEngine) Run(item *RollingPreferenceNotice) float64 {
	current := item.MeasuredValue()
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

func (r *RollingPreferenceNoticeEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingPreferenceNoticeEngine) EvaluateAll(items []*RollingPreferenceNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRollingPreferenceNoticeEngine(flagsValue *flags.Registry) *RollingPreferenceNoticeEngine {
	return &RollingPreferenceNoticeEngine{
		Steps: []RollingPreferenceNoticeAdjuster{
			&CapRollingPreferenceNoticeAdjuster{Cap: 16720.0},
			&RollingPreferenceNoticePriorityOffsetAdjuster{Weight: 0.21},
			&FlaggedRollingPreferenceNoticeAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-preference-notice-rolling",
				Percent: 8.0,
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 12525.7,
	}
}

// RollingPreferenceNoticeView how screens and exports show a rolling preference notice.
type RollingPreferenceNoticeView struct {
	Code         string
	Title        string
	TaxCodeText  string
	PriorityText string
	TimezoneText string
	StatusLabel  string
}

func ToRollingPreferenceNoticeView(item *RollingPreferenceNotice) *RollingPreferenceNoticeView {
	return &RollingPreferenceNoticeView{
		Code:         item.Code,
		Title:        item.Title,
		TaxCodeText:  text.Truncate(item.TaxCode, 40),
		PriorityText: strconv.Itoa(item.Priority),
		TimezoneText: item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingPreferenceNoticeViews(items []*RollingPreferenceNotice) []*RollingPreferenceNoticeView {
	views := []*RollingPreferenceNoticeView{}
	for _, item := range items {
		views = append(views, ToRollingPreferenceNoticeView(item))
	}
	return views
}

func SumRollingPreferenceNoticeView(view *RollingPreferenceNoticeView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedPriority), nil
}

// ClassifyRollingPreferenceNotice names the band a rolling preference notice score falls in.
func ClassifyRollingPreferenceNotice(score float64) string {
	if score < 7.1 {
		return "high"
	}
	if score < 37.8 {
		return "minimal"
	}
	return "medium"
}

func MergeRollingPreferenceNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingPreferenceNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
