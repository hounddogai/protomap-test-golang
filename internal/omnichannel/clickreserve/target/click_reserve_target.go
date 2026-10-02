// Package target holds the click reserve target records of omnichannel's click reserve work, and the rules,
// stores, and calculations around them.
package target

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveTargetStatus where a click reserve target is in its life cycle.
type ClickReserveTargetStatus string

const (
	ClickReserveTargetStatusCreated   ClickReserveTargetStatus = "created"
	ClickReserveTargetStatusValidated ClickReserveTargetStatus = "validated"
	ClickReserveTargetStatusPublished ClickReserveTargetStatus = "published"
	ClickReserveTargetStatusRetired   ClickReserveTargetStatus = "retired"
)

// ClickReserveTarget is a click reserve target. Its code is unique within a tenant.
type ClickReserveTarget struct {
	Code            string
	Name            string
	Cost            float64
	DurationMinutes int
	EndsAt          int
	Ceiling         float64
	Status          ClickReserveTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveTarget) IsTerminal() bool {
	switch c.Status {
	case ClickReserveTargetStatusRetired:
		return true
	}
	return false
}

func (c *ClickReserveTarget) CanMoveTo(next ClickReserveTargetStatus) bool {
	switch c.Status {
	case ClickReserveTargetStatusCreated:
		return next == ClickReserveTargetStatusValidated || next == ClickReserveTargetStatusPublished
	case ClickReserveTargetStatusValidated:
		switch next {
		case ClickReserveTargetStatusPublished, ClickReserveTargetStatusRetired:
			return true
		}
		return false
	case ClickReserveTargetStatusPublished:
		switch next {
		case ClickReserveTargetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveTarget) MoveTo(next ClickReserveTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveTarget) Label() string {
	return fmt.Sprintf("%v %v", "click reserve target", c.Code)
}

func (c *ClickReserveTarget) AdjustedTotal() float64 {
	return math.Round(float64(c.DurationMinutes)*c.Cost*100) / 100
}

func (c *ClickReserveTarget) Copy() *ClickReserveTarget {
	return &ClickReserveTarget{
		Code:            c.Code,
		Name:            c.Name,
		Cost:            c.Cost,
		DurationMinutes: c.DurationMinutes,
		EndsAt:          c.EndsAt,
		Ceiling:         c.Ceiling,
		Status:          c.Status,
	}
}

func (c *ClickReserveTarget) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClickReserveTarget starts a click reserve target in status created.
func NewClickReserveTarget(code string, name string) *ClickReserveTarget {
	return &ClickReserveTarget{
		Code:            code,
		Name:            name,
		Cost:            0.0,
		DurationMinutes: 0,
		EndsAt:          0,
		Ceiling:         0.0,
		Status:          ClickReserveTargetStatusCreated,
	}
}

// ClickReserveTargetRule is a rule a click reserve target must pass. Check returns its problems, or none.
type ClickReserveTargetRule interface {
	Check(item *ClickReserveTarget) []string
}

type ClickReserveTargetCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveTargetRule = (*ClickReserveTargetCodePrefixRule)(nil)

func (c *ClickReserveTargetCodePrefixRule) Check(item *ClickReserveTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveTargetCostRangeRule struct {
	Min float64
	Max float64
}

var _ ClickReserveTargetRule = (*ClickReserveTargetCostRangeRule)(nil)

func (c *ClickReserveTargetCostRangeRule) Check(item *ClickReserveTarget) []string {
	value := item.Cost
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReserveTargetEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveTargetRule = (*ClickReserveTargetEndsAtRangeRule)(nil)

func (c *ClickReserveTargetEndsAtRangeRule) Check(item *ClickReserveTarget) []string {
	value := item.EndsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveTargetRequiredCodeRule struct {
	Message string
}

var _ ClickReserveTargetRule = (*ClickReserveTargetRequiredCodeRule)(nil)

func (c *ClickReserveTargetRequiredCodeRule) Check(item *ClickReserveTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClickReserveTargetValidator runs every rule of a click reserve target.
type ClickReserveTargetValidator struct {
	Rules []ClickReserveTargetRule
}

func (c *ClickReserveTargetValidator) Validate(item *ClickReserveTarget) []string {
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

func (c *ClickReserveTargetValidator) RequireValid(item *ClickReserveTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveTargetValidator) ValidateAll(items []*ClickReserveTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveTargetValidator() *ClickReserveTargetValidator {
	return &ClickReserveTargetValidator{
		Rules: []ClickReserveTargetRule{
			&ClickReserveTargetCodePrefixRule{Prefix: "ACM"},
			&ClickReserveTargetCostRangeRule{Min: 8.7, Max: 360.5},
			&ClickReserveTargetEndsAtRangeRule{Min: 64, Max: 80},
			&ClickReserveTargetRequiredCodeRule{Message: "click reserve target needs this field"},
		},
	}
}

// ClickReserveTargetFactor is one step of the click reserve target calculation.
type ClickReserveTargetFactor interface {
	Describe() string
	Adjust(item *ClickReserveTarget, value float64) float64
}

type ClickReserveTargetCostOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveTargetFactor = (*ClickReserveTargetCostOffsetAdjuster)(nil)

func (c *ClickReserveTargetCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", c.Weight)
}

func (c *ClickReserveTargetCostOffsetAdjuster) Adjust(item *ClickReserveTarget, value float64) float64 {
	return value + item.Cost*c.Weight
}

type NameClickReserveTargetAdjuster struct {
	Factors map[string]float64
}

var _ ClickReserveTargetFactor = (*NameClickReserveTargetAdjuster)(nil)

func (n *NameClickReserveTargetAdjuster) Describe() string {
	return "by name"
}

func (n *NameClickReserveTargetAdjuster) Adjust(item *ClickReserveTarget, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapClickReserveTargetAdjuster struct {
	Cap float64
}

var _ ClickReserveTargetFactor = (*CapClickReserveTargetAdjuster)(nil)

func (c *CapClickReserveTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveTargetAdjuster) Adjust(item *ClickReserveTarget, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingClickReserveTargetAdjuster struct {
	Step float64
}

var _ ClickReserveTargetFactor = (*RoundingClickReserveTargetAdjuster)(nil)

func (r *RoundingClickReserveTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveTargetAdjuster) Adjust(item *ClickReserveTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentClickReserveTargetAdjuster struct {
	Percent float64
}

var _ ClickReserveTargetFactor = (*PercentClickReserveTargetAdjuster)(nil)

func (p *PercentClickReserveTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveTargetAdjuster) Adjust(item *ClickReserveTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ClickReserveTargetEngine runs the click reserve target steps in order and keeps a trace of each.
type ClickReserveTargetEngine struct {
	Steps   []ClickReserveTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveTargetEngine) Evaluate(item *ClickReserveTarget) float64 {
	current := item.AdjustedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClickReserveTargetEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveTargetEngine) EvaluateAll(items []*ClickReserveTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultClickReserveTargetEngine() *ClickReserveTargetEngine {
	return &ClickReserveTargetEngine{
		Steps: []ClickReserveTargetFactor{
			&ClickReserveTargetCostOffsetAdjuster{Weight: 1.73},
			&NameClickReserveTargetAdjuster{
				Factors: map[string]float64{"online": 1.08, "north": 0.87, "central": 1.19},
			},
			&CapClickReserveTargetAdjuster{Cap: 22652.0},
			&RoundingClickReserveTargetAdjuster{Step: 5.0},
			&PercentClickReserveTargetAdjuster{Percent: 15.2},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 37899.1,
	}
}

// ClickReserveTargetView how screens and exports show a click reserve target.
type ClickReserveTargetView struct {
	Code                string
	Name                string
	Cost                string
	DurationMinutesText string
	EndsAt              string
	CeilingText         string
	StatusLabel         string
}

func ToClickReserveTargetView(item *ClickReserveTarget) *ClickReserveTargetView {
	return &ClickReserveTargetView{
		Code:                item.Code,
		Name:                item.Name,
		Cost:                strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		EndsAt:              strconv.Itoa(item.EndsAt),
		CeilingText:         strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveTargetViews(items []*ClickReserveTarget) []*ClickReserveTargetView {
	views := []*ClickReserveTargetView{}
	for _, item := range items {
		views = append(views, ToClickReserveTargetView(item))
	}
	return views
}

func SumClickReserveTargetView(view *ClickReserveTargetView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedCost + float64(parsedDurationMinutes) + float64(parsedEndsAt), nil
}

// ClickReserveTargetReport totals of click reserve targets by name.
type ClickReserveTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveTargetReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClickReserveTargetReport(title string, items []*ClickReserveTarget, clockValue clock.Clock) *ClickReserveTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &ClickReserveTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeClickReserveTargetCode puts a click reserve target code in its canonical CRT- form.
func NormalizeClickReserveTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRT-") {
		return clean
	}
	return fmt.Sprintf("CRT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyClickReserveTarget names the band a click reserve target score falls in.
func ClassifyClickReserveTarget(score float64) string {
	if score < 14.2 {
		return "minimal"
	}
	if score < 69.5 {
		return "elevated"
	}
	return "watch"
}

// ClickReserveTargetBudgetFit counts how many amounts fit in a budget of 25095.0, in order.
func ClickReserveTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25095.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeClickReserveTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
