// Package batch holds the outreach batch records of clienteling's outreach work, and the rules, stores, and
// calculations around them.
package batch

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachBatchStatus where a outreach batch is in its life cycle.
type OutreachBatchStatus string

const (
	OutreachBatchStatusCreated   OutreachBatchStatus = "created"
	OutreachBatchStatusValidated OutreachBatchStatus = "validated"
	OutreachBatchStatusPublished OutreachBatchStatus = "published"
	OutreachBatchStatusRetired   OutreachBatchStatus = "retired"
)

// OutreachBatch is one outreach batch, with what the planners need to act on it.
type OutreachBatch struct {
	Code         string
	Name         string
	LeadTimeDays int
	Title        string
	ExpiresAt    int
	Maximum      float64
	Budget       float64
	Status       OutreachBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachBatch) IsTerminal() bool {
	switch o.Status {
	case OutreachBatchStatusRetired:
		return true
	}
	return false
}

func (o *OutreachBatch) CanMoveTo(next OutreachBatchStatus) bool {
	switch o.Status {
	case OutreachBatchStatusCreated:
		switch next {
		case OutreachBatchStatusValidated, OutreachBatchStatusPublished:
			return true
		}
		return false
	case OutreachBatchStatusValidated:
		return next == OutreachBatchStatusRetired
	case OutreachBatchStatusPublished:
		return next == OutreachBatchStatusRetired
	}
	return false
}

func (o *OutreachBatch) MoveTo(next OutreachBatchStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach batch %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachBatch) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OutreachBatch) ProjectedExposure() float64 {
	return math.Round((o.Budget-float64(o.LeadTimeDays))*100) / 100
}

func (o *OutreachBatch) Copy() *OutreachBatch {
	return &OutreachBatch{
		Code:         o.Code,
		Name:         o.Name,
		LeadTimeDays: o.LeadTimeDays,
		Title:        o.Title,
		ExpiresAt:    o.ExpiresAt,
		Maximum:      o.Maximum,
		Budget:       o.Budget,
		Status:       o.Status,
	}
}

func (o *OutreachBatch) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOutreachBatch starts a outreach batch in status created.
func NewOutreachBatch(code string, name string) *OutreachBatch {
	return &OutreachBatch{
		Code:         code,
		Name:         name,
		LeadTimeDays: 0,
		Title:        "",
		ExpiresAt:    0,
		Maximum:      0.0,
		Budget:       0.0,
		Status:       OutreachBatchStatusCreated,
	}
}

// OutreachBatchRule is a rule a outreach batch must pass. Check returns its problems, or none.
type OutreachBatchRule interface {
	Check(item *OutreachBatch) []string
}

type OutreachBatchRequiredTitleRule struct {
	Message string
}

var _ OutreachBatchRule = (*OutreachBatchRequiredTitleRule)(nil)

func (o *OutreachBatchRequiredTitleRule) Check(item *OutreachBatch) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachBatchRequiredNameRule struct {
	Message string
}

var _ OutreachBatchRule = (*OutreachBatchRequiredNameRule)(nil)

func (o *OutreachBatchRequiredNameRule) Check(item *OutreachBatch) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachBatchNameLengthRule struct {
	MaxLength int
}

var _ OutreachBatchRule = (*OutreachBatchNameLengthRule)(nil)

func (o *OutreachBatchNameLengthRule) Check(item *OutreachBatch) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OutreachBatchValidator runs every rule of a outreach batch.
type OutreachBatchValidator struct {
	Rules []OutreachBatchRule
}

func (o *OutreachBatchValidator) Validate(item *OutreachBatch) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachBatchValidator) RequireValid(item *OutreachBatch) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachBatchValidator) ValidateAll(items []*OutreachBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachBatchValidator() *OutreachBatchValidator {
	return &OutreachBatchValidator{
		Rules: []OutreachBatchRule{
			&OutreachBatchRequiredTitleRule{Message: "outreach batch needs a value"},
			&OutreachBatchRequiredNameRule{Message: "outreach batch needs an entry"},
			&OutreachBatchNameLengthRule{MaxLength: 86400},
		},
	}
}

// OutreachBatchStep is one step of the outreach batch calculation.
type OutreachBatchStep interface {
	Describe() string
	Adjust(item *OutreachBatch, value float64) float64
}

type RoundingOutreachBatchAdjuster struct {
	Step float64
}

var _ OutreachBatchStep = (*RoundingOutreachBatchAdjuster)(nil)

func (r *RoundingOutreachBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachBatchAdjuster) Adjust(item *OutreachBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOutreachBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachBatchStep = (*FlaggedOutreachBatchAdjuster)(nil)

func (f *FlaggedOutreachBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachBatchAdjuster) Adjust(item *OutreachBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredOutreachBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachBatchStep = (*TieredOutreachBatchAdjuster)(nil)

func (toba *TieredOutreachBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toba.Bounds))
}

func (toba *TieredOutreachBatchAdjuster) Adjust(item *OutreachBatch, value float64) float64 {
	for index := range len(toba.Bounds) {
		if value <= toba.Bounds[index] && index < len(toba.Rates) {
			return value * toba.Rates[index]
		}
	}
	return value
}

type OutreachBatchBudgetOffsetAdjuster struct {
	Weight float64
}

var _ OutreachBatchStep = (*OutreachBatchBudgetOffsetAdjuster)(nil)

func (o *OutreachBatchBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", o.Weight)
}

func (o *OutreachBatchBudgetOffsetAdjuster) Adjust(item *OutreachBatch, value float64) float64 {
	return value + item.Budget*o.Weight
}

type PercentOutreachBatchAdjuster struct {
	Percent float64
}

var _ OutreachBatchStep = (*PercentOutreachBatchAdjuster)(nil)

func (p *PercentOutreachBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachBatchAdjuster) Adjust(item *OutreachBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OutreachBatchEngine runs the outreach batch steps in order and keeps a trace of each.
type OutreachBatchEngine struct {
	Steps   []OutreachBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachBatchEngine) Evaluate(item *OutreachBatch) float64 {
	current := item.ProjectedExposure()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OutreachBatchEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachBatchEngine) EvaluateAll(items []*OutreachBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOutreachBatchEngine(flagsValue *flags.Registry) *OutreachBatchEngine {
	return &OutreachBatchEngine{
		Steps: []OutreachBatchStep{
			&RoundingOutreachBatchAdjuster{Step: 0.25},
			&FlaggedOutreachBatchAdjuster{Flags: flagsValue, Flag: "outreach-batch-capped", Percent: 0.1},
			&TieredOutreachBatchAdjuster{Bounds: []float64{8772.0, 9042.0}, Rates: []float64{1.2, 1.1}},
			&OutreachBatchBudgetOffsetAdjuster{Weight: 0.05},
			&PercentOutreachBatchAdjuster{Percent: 2.4},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 99806.5,
	}
}

// OutreachBatchView how screens and exports show a outreach batch.
type OutreachBatchView struct {
	CodeText         string
	NameText         string
	LeadTimeDaysText string
	Title            string
	ExpiresAt        string
	MaximumText      string
	Budget           string
	StatusLabel      string
}

func ToOutreachBatchView(item *OutreachBatch) *OutreachBatchView {
	return &OutreachBatchView{
		CodeText:         item.Code,
		NameText:         text.Truncate(item.Name, 40),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Title:            item.Title,
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		MaximumText:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachBatchViews(items []*OutreachBatch) []*OutreachBatchView {
	views := []*OutreachBatchView{}
	for _, item := range items {
		views = append(views, ToOutreachBatchView(item))
	}
	return views
}

func SumOutreachBatchView(view *OutreachBatchView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedExpiresAt) + parsedMaximum, nil
}

// OutreachBatchBudgetFit counts how many amounts fit in a budget of 63554.0, in order.
func OutreachBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63554.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOutreachBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
