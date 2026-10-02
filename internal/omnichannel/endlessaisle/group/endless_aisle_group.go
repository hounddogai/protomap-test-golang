// Package group holds the endless aisle group records of omnichannel's endless aisle work, and the rules,
// stores, and calculations around them.
package group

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

// EndlessAisleGroupStatus where a endless aisle group is in its life cycle.
type EndlessAisleGroupStatus string

const (
	EndlessAisleGroupStatusProposed  EndlessAisleGroupStatus = "proposed"
	EndlessAisleGroupStatusApproved  EndlessAisleGroupStatus = "approved"
	EndlessAisleGroupStatusRejected  EndlessAisleGroupStatus = "rejected"
	EndlessAisleGroupStatusWithdrawn EndlessAisleGroupStatus = "withdrawn"
)

// EndlessAisleGroup is the record of a endless aisle group and its current status.
type EndlessAisleGroup struct {
	Code      string
	Title     string
	PromoCode string
	Label     string
	Unit      string
	Discount  float64
	Summary   string
	OwnerID   string
	CreatedAt int
	Cost      float64
	Status    EndlessAisleGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleGroup) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleGroupStatusWithdrawn:
		return true
	}
	return false
}

func (e *EndlessAisleGroup) CanMoveTo(next EndlessAisleGroupStatus) bool {
	switch e.Status {
	case EndlessAisleGroupStatusProposed:
		switch next {
		case EndlessAisleGroupStatusApproved:
			return true
		}
		return false
	case EndlessAisleGroupStatusApproved:
		return next == EndlessAisleGroupStatusRejected || next == EndlessAisleGroupStatusWithdrawn
	case EndlessAisleGroupStatusRejected:
		switch next {
		case EndlessAisleGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleGroup) MoveTo(next EndlessAisleGroupStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle group %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.CreatedAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "endless aisle group", e.Code)
}

func (e *EndlessAisleGroup) EffectiveTotal() float64 {
	return math.Round((e.Cost-e.Discount)*100) / 100
}

func (e *EndlessAisleGroup) Copy() *EndlessAisleGroup {
	return &EndlessAisleGroup{
		Code:      e.Code,
		Title:     e.Title,
		PromoCode: e.PromoCode,
		Label:     e.Label,
		Unit:      e.Unit,
		Discount:  e.Discount,
		Summary:   e.Summary,
		OwnerID:   e.OwnerID,
		CreatedAt: e.CreatedAt,
		Cost:      e.Cost,
		Status:    e.Status,
	}
}

func (e *EndlessAisleGroup) GroupKey() string {
	return text.Normalize(e.Unit)
}

// NewEndlessAisleGroup starts a endless aisle group in status proposed.
func NewEndlessAisleGroup(code string, title string) *EndlessAisleGroup {
	return &EndlessAisleGroup{
		Code:      code,
		Title:     title,
		PromoCode: "",
		Label:     "",
		Unit:      "",
		Discount:  0.0,
		Summary:   "",
		OwnerID:   "",
		CreatedAt: 0,
		Cost:      0.0,
		Status:    EndlessAisleGroupStatusProposed,
	}
}

// EndlessAisleGroupRule is a rule a endless aisle group must pass. Check returns its problems, or none.
type EndlessAisleGroupRule interface {
	Check(item *EndlessAisleGroup) []string
}

type EndlessAisleGroupRequiredPromoCodeRule struct {
	Message string
}

var _ EndlessAisleGroupRule = (*EndlessAisleGroupRequiredPromoCodeRule)(nil)

func (e *EndlessAisleGroupRequiredPromoCodeRule) Check(item *EndlessAisleGroup) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleGroupCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleGroupRule = (*EndlessAisleGroupCreatedAtRangeRule)(nil)

func (e *EndlessAisleGroupCreatedAtRangeRule) Check(item *EndlessAisleGroup) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleGroupCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleGroupRule = (*EndlessAisleGroupCodePrefixRule)(nil)

func (e *EndlessAisleGroupCodePrefixRule) Check(item *EndlessAisleGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleGroupCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleGroupRule = (*EndlessAisleGroupCodeLengthRule)(nil)

func (e *EndlessAisleGroupCodeLengthRule) Check(item *EndlessAisleGroup) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleGroupTitleLengthRule struct {
	MaxLength int
}

var _ EndlessAisleGroupRule = (*EndlessAisleGroupTitleLengthRule)(nil)

func (e *EndlessAisleGroupTitleLengthRule) Check(item *EndlessAisleGroup) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleGroupRequiredLabelRule struct {
	Message string
}

var _ EndlessAisleGroupRule = (*EndlessAisleGroupRequiredLabelRule)(nil)

func (e *EndlessAisleGroupRequiredLabelRule) Check(item *EndlessAisleGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// EndlessAisleGroupValidator runs every rule of a endless aisle group.
type EndlessAisleGroupValidator struct {
	Rules []EndlessAisleGroupRule
}

func (e *EndlessAisleGroupValidator) Validate(item *EndlessAisleGroup) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleGroupValidator) RequireValid(item *EndlessAisleGroup) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleGroupValidator) ValidateAll(items []*EndlessAisleGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleGroupValidator() *EndlessAisleGroupValidator {
	return &EndlessAisleGroupValidator{
		Rules: []EndlessAisleGroupRule{
			&EndlessAisleGroupRequiredPromoCodeRule{Message: "endless aisle group needs this field"},
			&EndlessAisleGroupCreatedAtRangeRule{Min: 80, Max: 3600},
			&EndlessAisleGroupCodePrefixRule{Prefix: "OPS"},
			&EndlessAisleGroupCodeLengthRule{MaxLength: 86400},
			&EndlessAisleGroupTitleLengthRule{MaxLength: 3600},
			&EndlessAisleGroupRequiredLabelRule{Message: "endless aisle group needs an entry"},
		},
	}
}

// EndlessAisleGroupStep is one step of the endless aisle group calculation.
type EndlessAisleGroupStep interface {
	Describe() string
	Adjust(item *EndlessAisleGroup, value float64) float64
}

type RoundingEndlessAisleGroupAdjuster struct {
	Step float64
}

var _ EndlessAisleGroupStep = (*RoundingEndlessAisleGroupAdjuster)(nil)

func (r *RoundingEndlessAisleGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleGroupAdjuster) Adjust(item *EndlessAisleGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitEndlessAisleGroupAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleGroupStep = (*UnitEndlessAisleGroupAdjuster)(nil)

func (u *UnitEndlessAisleGroupAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitEndlessAisleGroupAdjuster) Adjust(item *EndlessAisleGroup, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapEndlessAisleGroupAdjuster struct {
	Cap float64
}

var _ EndlessAisleGroupStep = (*CapEndlessAisleGroupAdjuster)(nil)

func (c *CapEndlessAisleGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleGroupAdjuster) Adjust(item *EndlessAisleGroup, value float64) float64 {
	return min(value, c.Cap)
}

// EndlessAisleGroupEngine runs the endless aisle group steps in order and keeps a trace of each.
type EndlessAisleGroupEngine struct {
	Steps   []EndlessAisleGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleGroupEngine) Price(item *EndlessAisleGroup) float64 {
	current := item.EffectiveTotal()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleGroupEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleGroupEngine) EvaluateAll(items []*EndlessAisleGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultEndlessAisleGroupEngine() *EndlessAisleGroupEngine {
	return &EndlessAisleGroupEngine{
		Steps: []EndlessAisleGroupStep{
			&RoundingEndlessAisleGroupAdjuster{Step: 0.1},
			&UnitEndlessAisleGroupAdjuster{
				Factors: map[string]float64{"north": 1.33, "east": 1.28, "online": 1.03},
			},
			&CapEndlessAisleGroupAdjuster{Cap: 13313.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 79954.0,
	}
}

// EndlessAisleGroupReport totals of endless aisle groups by unit.
type EndlessAisleGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleGroupReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"unit", "count", "total", "share"})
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

func BuildEndlessAisleGroupReport(title string, items []*EndlessAisleGroup, clockValue clock.Clock) *EndlessAisleGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &EndlessAisleGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeEndlessAisleGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func EndlessAisleGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
