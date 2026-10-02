package quota

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnGroupStatus where a churn group is in its life cycle.
type ChurnGroupStatus string

const (
	ChurnGroupStatusOpen     ChurnGroupStatus = "open"
	ChurnGroupStatusInReview ChurnGroupStatus = "in_review"
	ChurnGroupStatusResolved ChurnGroupStatus = "resolved"
	ChurnGroupStatusReopened ChurnGroupStatus = "reopened"
	ChurnGroupStatusArchived ChurnGroupStatus = "archived"
)

// ChurnGroup is a churn group. Its code is unique within a tenant.
type ChurnGroup struct {
	Code            string
	Name            string
	TaxCode         string
	Ceiling         float64
	Reviewer        string
	Currency        string
	Category        string
	Capacity        int
	DurationMinutes int
	Sequence        int
	Status          ChurnGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnGroup) IsTerminal() bool {
	switch c.Status {
	case ChurnGroupStatusArchived:
		return true
	}
	return false
}

func (c *ChurnGroup) CanMoveTo(next ChurnGroupStatus) bool {
	switch c.Status {
	case ChurnGroupStatusOpen:
		switch next {
		case ChurnGroupStatusResolved, ChurnGroupStatusReopened:
			return true
		}
		return false
	case ChurnGroupStatusInReview:
		return next == ChurnGroupStatusArchived
	case ChurnGroupStatusResolved:
		return next == ChurnGroupStatusReopened || next == ChurnGroupStatusArchived
	case ChurnGroupStatusReopened:
		return next == ChurnGroupStatusArchived
	}
	return false
}

func (c *ChurnGroup) MoveTo(next ChurnGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnGroup) Label() string {
	return fmt.Sprintf("%v %v", "churn group", c.Code)
}

func (c *ChurnGroup) ProjectedExposure() float64 {
	return math.Round(float64(c.DurationMinutes)*float64(c.Capacity)*100) / 100
}

func (c *ChurnGroup) Copy() *ChurnGroup {
	return &ChurnGroup{
		Code:            c.Code,
		Name:            c.Name,
		TaxCode:         c.TaxCode,
		Ceiling:         c.Ceiling,
		Reviewer:        c.Reviewer,
		Currency:        c.Currency,
		Category:        c.Category,
		Capacity:        c.Capacity,
		DurationMinutes: c.DurationMinutes,
		Sequence:        c.Sequence,
		Status:          c.Status,
	}
}

func (c *ChurnGroup) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewChurnGroup starts a churn group in status open.
func NewChurnGroup(code string, name string) *ChurnGroup {
	return &ChurnGroup{
		Code:            code,
		Name:            name,
		TaxCode:         "",
		Ceiling:         0.0,
		Reviewer:        "",
		Currency:        "",
		Category:        "",
		Capacity:        0,
		DurationMinutes: 0,
		Sequence:        0,
		Status:          ChurnGroupStatusOpen,
	}
}

// ChurnGroupRule is a rule a churn group must pass. Check returns its problems, or none.
type ChurnGroupRule interface {
	Check(item *ChurnGroup) []string
}

type ChurnGroupCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnGroupRule = (*ChurnGroupCeilingRangeRule)(nil)

func (c *ChurnGroupCeilingRangeRule) Check(item *ChurnGroup) []string {
	value := item.Ceiling
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, c.Max))
	}
	return problems
}

type ChurnGroupCodeLengthRule struct {
	MaxLength int
}

var _ ChurnGroupRule = (*ChurnGroupCodeLengthRule)(nil)

func (c *ChurnGroupCodeLengthRule) Check(item *ChurnGroup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnGroupRequiredReviewerRule struct {
	Message string
}

var _ ChurnGroupRule = (*ChurnGroupRequiredReviewerRule)(nil)

func (c *ChurnGroupRequiredReviewerRule) Check(item *ChurnGroup) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnGroupValidator runs every rule of a churn group.
type ChurnGroupValidator struct {
	Rules []ChurnGroupRule
}

func (c *ChurnGroupValidator) Validate(item *ChurnGroup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChurnGroupValidator) RequireValid(item *ChurnGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnGroupValidator) ValidateAll(items []*ChurnGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnGroupValidator() *ChurnGroupValidator {
	return &ChurnGroupValidator{
		Rules: []ChurnGroupRule{
			&ChurnGroupCeilingRangeRule{Min: 5.2, Max: 2391.0},
			&ChurnGroupCodeLengthRule{MaxLength: 16},
			&ChurnGroupRequiredReviewerRule{Message: "churn group needs an entry"},
		},
	}
}

// ChurnGroupStep is one step of the churn group calculation.
type ChurnGroupStep interface {
	Describe() string
	Adjust(item *ChurnGroup, value float64) float64
}

type MinimumChurnGroupAdjuster struct {
	Minimum float64
}

var _ ChurnGroupStep = (*MinimumChurnGroupAdjuster)(nil)

func (m *MinimumChurnGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnGroupAdjuster) Adjust(item *ChurnGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChurnGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnGroupStep = (*FlaggedChurnGroupAdjuster)(nil)

func (f *FlaggedChurnGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnGroupAdjuster) Adjust(item *ChurnGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingChurnGroupAdjuster struct {
	Step float64
}

var _ ChurnGroupStep = (*RoundingChurnGroupAdjuster)(nil)

func (r *RoundingChurnGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnGroupAdjuster) Adjust(item *ChurnGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapChurnGroupAdjuster struct {
	Cap float64
}

var _ ChurnGroupStep = (*CapChurnGroupAdjuster)(nil)

func (c *CapChurnGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnGroupAdjuster) Adjust(item *ChurnGroup, value float64) float64 {
	return min(value, c.Cap)
}

type PercentChurnGroupAdjuster struct {
	Percent float64
}

var _ ChurnGroupStep = (*PercentChurnGroupAdjuster)(nil)

func (p *PercentChurnGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnGroupAdjuster) Adjust(item *ChurnGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ChurnGroupEngine runs the churn group steps in order and keeps a trace of each.
type ChurnGroupEngine struct {
	Steps   []ChurnGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnGroupEngine) Run(item *ChurnGroup) float64 {
	current := item.ProjectedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnGroupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnGroupEngine) EvaluateAll(items []*ChurnGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChurnGroupEngine(flagsValue *flags.Registry) *ChurnGroupEngine {
	return &ChurnGroupEngine{
		Steps: []ChurnGroupStep{
			&MinimumChurnGroupAdjuster{Minimum: 43.4},
			&FlaggedChurnGroupAdjuster{Flags: flagsValue, Flag: "churn-group-tiered", Percent: 5.8},
			&RoundingChurnGroupAdjuster{Step: 0.1},
			&CapChurnGroupAdjuster{Cap: 28899.0},
			&PercentChurnGroupAdjuster{Percent: 21.1},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 19502.3,
	}
}

// ChurnGroupView how screens and exports show a churn group.
type ChurnGroupView struct {
	CodeText            string
	Name                string
	TaxCodeText         string
	Ceiling             string
	Reviewer            string
	Currency            string
	Category            string
	CapacityText        string
	DurationMinutesText string
	SequenceText        string
	StatusLabel         string
}

func ToChurnGroupView(item *ChurnGroup) *ChurnGroupView {
	return &ChurnGroupView{
		CodeText:            item.Code,
		Name:                item.Name,
		TaxCodeText:         text.Truncate(item.TaxCode, 80),
		Ceiling:             strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Reviewer:            item.Reviewer,
		Currency:            text.Truncate(item.Currency, 120),
		Category:            item.Category,
		CapacityText:        strconv.Itoa(item.Capacity),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		SequenceText:        strconv.Itoa(item.Sequence),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToChurnGroupViews(items []*ChurnGroup) []*ChurnGroupView {
	views := []*ChurnGroupView{}
	for _, item := range items {
		views = append(views, ToChurnGroupView(item))
	}
	return views
}

func SumChurnGroupView(view *ChurnGroupView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedCeiling + float64(parsedCapacity) + float64(parsedDurationMinutes), nil
}

func MergeChurnGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeChurnGroup runs the default retry policy against a probe that succeeds late.
func ProbeChurnGroup() int {
	policy := retry.DefaultPolicy("churn-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyChurnGroup names the band a churn group score falls in.
func ClassifyChurnGroup(score float64) string {
	if score < 30.6 {
		return "minimal"
	}
	if score < 44.7 {
		return "low"
	}
	return "ok"
}

func ChurnGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
