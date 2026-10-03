// Package assignment holds the endless aisle assignment records of omnichannel's endless aisle work, and the
// rules, stores, and calculations around them.
package assignment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleAssignmentStatus where a endless aisle assignment is in its life cycle.
type EndlessAisleAssignmentStatus string

const (
	EndlessAisleAssignmentStatusOpen     EndlessAisleAssignmentStatus = "open"
	EndlessAisleAssignmentStatusInReview EndlessAisleAssignmentStatus = "in_review"
	EndlessAisleAssignmentStatusResolved EndlessAisleAssignmentStatus = "resolved"
	EndlessAisleAssignmentStatusReopened EndlessAisleAssignmentStatus = "reopened"
	EndlessAisleAssignmentStatusArchived EndlessAisleAssignmentStatus = "archived"
)

// EndlessAisleAssignment is a endless aisle assignment. Its code is unique within a tenant.
type EndlessAisleAssignment struct {
	Code     string
	Name     string
	Timezone string
	Quantity int
	Pinned   bool
	Weight   float64
	Ceiling  float64
	Cost     float64
	Status   EndlessAisleAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleAssignment) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleAssignmentStatusArchived:
		return true
	}
	return false
}

func (e *EndlessAisleAssignment) CanMoveTo(next EndlessAisleAssignmentStatus) bool {
	switch e.Status {
	case EndlessAisleAssignmentStatusOpen:
		switch next {
		case EndlessAisleAssignmentStatusInReview:
			return true
		}
		return false
	case EndlessAisleAssignmentStatusInReview:
		return next == EndlessAisleAssignmentStatusResolved
	case EndlessAisleAssignmentStatusResolved:
		switch next {
		case EndlessAisleAssignmentStatusReopened:
			return true
		}
		return false
	case EndlessAisleAssignmentStatusReopened:
		switch next {
		case EndlessAisleAssignmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleAssignment) MoveTo(next EndlessAisleAssignmentStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle assignment %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleAssignment) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *EndlessAisleAssignment) WeightedVolume() float64 {
	return math.Round(e.Cost*e.Weight*100) / 100
}

func (e *EndlessAisleAssignment) Copy() *EndlessAisleAssignment {
	return &EndlessAisleAssignment{
		Code:     e.Code,
		Name:     e.Name,
		Timezone: e.Timezone,
		Quantity: e.Quantity,
		Pinned:   e.Pinned,
		Weight:   e.Weight,
		Ceiling:  e.Ceiling,
		Cost:     e.Cost,
		Status:   e.Status,
	}
}

func (e *EndlessAisleAssignment) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleAssignment starts a endless aisle assignment in status open.
func NewEndlessAisleAssignment(code string, name string) *EndlessAisleAssignment {
	return &EndlessAisleAssignment{
		Code:     code,
		Name:     name,
		Timezone: "",
		Quantity: 0,
		Pinned:   false,
		Weight:   0.0,
		Ceiling:  0.0,
		Cost:     0.0,
		Status:   EndlessAisleAssignmentStatusOpen,
	}
}

// EndlessAisleAssignmentRule is a rule a endless aisle assignment must pass. Check returns its problems, or
// none.
type EndlessAisleAssignmentRule interface {
	Check(item *EndlessAisleAssignment) []string
}

type EndlessAisleAssignmentRequiredNameRule struct {
	Message string
}

var _ EndlessAisleAssignmentRule = (*EndlessAisleAssignmentRequiredNameRule)(nil)

func (e *EndlessAisleAssignmentRequiredNameRule) Check(item *EndlessAisleAssignment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleAssignmentRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleAssignmentRule = (*EndlessAisleAssignmentRequiredCodeRule)(nil)

func (e *EndlessAisleAssignmentRequiredCodeRule) Check(item *EndlessAisleAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleAssignmentWeightRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleAssignmentRule = (*EndlessAisleAssignmentWeightRangeRule)(nil)

func (e *EndlessAisleAssignmentWeightRangeRule) Check(item *EndlessAisleAssignment) []string {
	value := item.Weight
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, e.Max))
	}
	return problems
}

// EndlessAisleAssignmentValidator runs every rule of a endless aisle assignment.
type EndlessAisleAssignmentValidator struct {
	Rules []EndlessAisleAssignmentRule
}

func (e *EndlessAisleAssignmentValidator) Validate(item *EndlessAisleAssignment) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleAssignmentValidator) RequireValid(item *EndlessAisleAssignment) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleAssignmentValidator) ValidateAll(items []*EndlessAisleAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleAssignmentValidator() *EndlessAisleAssignmentValidator {
	return &EndlessAisleAssignmentValidator{
		Rules: []EndlessAisleAssignmentRule{
			&EndlessAisleAssignmentRequiredNameRule{Message: "endless aisle assignment needs a value"},
			&EndlessAisleAssignmentRequiredCodeRule{Message: "endless aisle assignment needs an entry"},
			&EndlessAisleAssignmentWeightRangeRule{Min: 1.7, Max: 1377.2},
		},
	}
}

// EndlessAisleAssignmentView how screens and exports show a endless aisle assignment.
type EndlessAisleAssignmentView struct {
	Code         string
	Name         string
	TimezoneText string
	QuantityText string
	PinnedText   string
	Weight       string
	Ceiling      string
	Cost         string
	StatusLabel  string
}

func ToEndlessAisleAssignmentView(item *EndlessAisleAssignment) *EndlessAisleAssignmentView {
	return &EndlessAisleAssignmentView{
		Code:         item.Code,
		Name:         item.Name,
		TimezoneText: item.Timezone,
		QuantityText: strconv.Itoa(item.Quantity),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleAssignmentViews(items []*EndlessAisleAssignment) []*EndlessAisleAssignmentView {
	views := []*EndlessAisleAssignmentView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleAssignmentView(item))
	}
	return views
}

func SumEndlessAisleAssignmentView(view *EndlessAisleAssignmentView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedQuantity) + parsedWeight + parsedCeiling, nil
}

// EndlessAisleAssignmentReport totals of endless aisle assignments by name.
type EndlessAisleAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleAssignmentReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleAssignmentReport(title string, items []*EndlessAisleAssignment, clockValue clock.Clock) *EndlessAisleAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &EndlessAisleAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeEndlessAisleAssignment runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleAssignment() int {
	policy := retry.DefaultPolicy("endless-aisle-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func EndlessAisleAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
