package allocationledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationScoreStatus where a allocation score is in its life cycle.
type AllocationScoreStatus string

const (
	AllocationScoreStatusPlanned    AllocationScoreStatus = "planned"
	AllocationScoreStatusScheduled  AllocationScoreStatus = "scheduled"
	AllocationScoreStatusInProgress AllocationScoreStatus = "in_progress"
	AllocationScoreStatusCompleted  AllocationScoreStatus = "completed"
	AllocationScoreStatusCancelled  AllocationScoreStatus = "cancelled"
)

// AllocationScore is one allocation score, with what the planners need to act on it.
type AllocationScore struct {
	Code         string
	Label        string
	Title        string
	Limit        int
	LeadTimeDays int
	Ceiling      float64
	SKU          string
	PackSize     int
	Status       AllocationScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationScore) IsTerminal() bool {
	switch a.Status {
	case AllocationScoreStatusCancelled:
		return true
	}
	return false
}

func (a *AllocationScore) CanMoveTo(next AllocationScoreStatus) bool {
	switch a.Status {
	case AllocationScoreStatusPlanned:
		return next == AllocationScoreStatusCompleted
	case AllocationScoreStatusScheduled:
		switch next {
		case AllocationScoreStatusInProgress:
			return true
		}
		return false
	case AllocationScoreStatusInProgress:
		switch next {
		case AllocationScoreStatusCancelled:
			return true
		}
		return false
	case AllocationScoreStatusCompleted:
		switch next {
		case AllocationScoreStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationScore) MoveTo(next AllocationScoreStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation score %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationScore) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Label)
}

func (a *AllocationScore) WeightedTotal() float64 {
	return math.Round((float64(a.Limit)+float64(a.LeadTimeDays))*100) / 100
}

func (a *AllocationScore) Copy() *AllocationScore {
	return &AllocationScore{
		Code:         a.Code,
		Label:        a.Label,
		Title:        a.Title,
		Limit:        a.Limit,
		LeadTimeDays: a.LeadTimeDays,
		Ceiling:      a.Ceiling,
		SKU:          a.SKU,
		PackSize:     a.PackSize,
		Status:       a.Status,
	}
}

func (a *AllocationScore) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationScore starts a allocation score in status planned.
func NewAllocationScore(code string, label string) *AllocationScore {
	return &AllocationScore{
		Code:         code,
		Label:        label,
		Title:        "",
		Limit:        0,
		LeadTimeDays: 0,
		Ceiling:      0.0,
		SKU:          "",
		PackSize:     0,
		Status:       AllocationScoreStatusPlanned,
	}
}

// AllocationScoreRule is a rule a allocation score must pass. Check returns its problems, or none.
type AllocationScoreRule interface {
	Check(item *AllocationScore) []string
}

type AllocationScoreSKULengthRule struct {
	MaxLength int
}

var _ AllocationScoreRule = (*AllocationScoreSKULengthRule)(nil)

func (a *AllocationScoreSKULengthRule) Check(item *AllocationScore) []string {
	size := len(item.SKU)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationScoreTitleLengthRule struct {
	MaxLength int
}

var _ AllocationScoreRule = (*AllocationScoreTitleLengthRule)(nil)

func (a *AllocationScoreTitleLengthRule) Check(item *AllocationScore) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationScoreCodeLengthRule struct {
	MaxLength int
}

var _ AllocationScoreRule = (*AllocationScoreCodeLengthRule)(nil)

func (a *AllocationScoreCodeLengthRule) Check(item *AllocationScore) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationScorePackSizeRangeRule struct {
	Min int
	Max int
}

var _ AllocationScoreRule = (*AllocationScorePackSizeRangeRule)(nil)

func (a *AllocationScorePackSizeRangeRule) Check(item *AllocationScore) []string {
	value := item.PackSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AllocationScoreValidator runs every rule of a allocation score.
type AllocationScoreValidator struct {
	Rules []AllocationScoreRule
}

func (a *AllocationScoreValidator) Validate(item *AllocationScore) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationScoreValidator) RequireValid(item *AllocationScore) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationScoreValidator) ValidateAll(items []*AllocationScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationScoreValidator() *AllocationScoreValidator {
	return &AllocationScoreValidator{
		Rules: []AllocationScoreRule{
			&AllocationScoreSKULengthRule{MaxLength: 86400},
			&AllocationScoreTitleLengthRule{MaxLength: 64},
			&AllocationScoreCodeLengthRule{MaxLength: 16},
			&AllocationScorePackSizeRangeRule{Min: 16, Max: 255},
		},
	}
}

// AllocationScoreStep is one step of the allocation score calculation.
type AllocationScoreStep interface {
	Describe() string
	Adjust(item *AllocationScore, value float64) float64
}

type FlaggedAllocationScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationScoreStep = (*FlaggedAllocationScoreAdjuster)(nil)

func (f *FlaggedAllocationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationScoreAdjuster) Adjust(item *AllocationScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumAllocationScoreAdjuster struct {
	Minimum float64
}

var _ AllocationScoreStep = (*MinimumAllocationScoreAdjuster)(nil)

func (m *MinimumAllocationScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationScoreAdjuster) Adjust(item *AllocationScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingAllocationScoreAdjuster struct {
	Step float64
}

var _ AllocationScoreStep = (*RoundingAllocationScoreAdjuster)(nil)

func (r *RoundingAllocationScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationScoreAdjuster) Adjust(item *AllocationScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredAllocationScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationScoreStep = (*TieredAllocationScoreAdjuster)(nil)

func (tasa *TieredAllocationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAllocationScoreAdjuster) Adjust(item *AllocationScore, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

type AllocationScoreLimitOffsetAdjuster struct {
	Weight float64
}

var _ AllocationScoreStep = (*AllocationScoreLimitOffsetAdjuster)(nil)

func (a *AllocationScoreLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", a.Weight)
}

func (a *AllocationScoreLimitOffsetAdjuster) Adjust(item *AllocationScore, value float64) float64 {
	return value + float64(item.Limit)*a.Weight
}

type LabelAllocationScoreAdjuster struct {
	Factors map[string]float64
}

var _ AllocationScoreStep = (*LabelAllocationScoreAdjuster)(nil)

func (l *LabelAllocationScoreAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAllocationScoreAdjuster) Adjust(item *AllocationScore, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AllocationScoreEngine runs the allocation score steps in order and keeps a trace of each.
type AllocationScoreEngine struct {
	Steps   []AllocationScoreStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationScoreEngine) Price(item *AllocationScore) float64 {
	current := item.WeightedTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationScoreEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationScoreEngine) EvaluateAll(items []*AllocationScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationScoreEngine(flagsValue *flags.Registry) *AllocationScoreEngine {
	return &AllocationScoreEngine{
		Steps: []AllocationScoreStep{
			&FlaggedAllocationScoreAdjuster{Flags: flagsValue, Flag: "allocation-score-capped", Percent: -6.4},
			&MinimumAllocationScoreAdjuster{Minimum: 30.8},
			&RoundingAllocationScoreAdjuster{Step: 0.1},
			&TieredAllocationScoreAdjuster{
				Bounds: []float64{1057.0, 1971.0, 4569.0, 7181.0},
				Rates:  []float64{0.85, 0.94, 0.99, 1.02},
			},
			&AllocationScoreLimitOffsetAdjuster{Weight: 0.71},
			&LabelAllocationScoreAdjuster{Factors: map[string]float64{"central": 1.35}},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 97880.8,
	}
}

// AllocationScoreView how screens and exports show a allocation score.
type AllocationScoreView struct {
	CodeText     string
	LabelText    string
	Title        string
	Limit        string
	LeadTimeDays string
	Ceiling      string
	SKU          string
	PackSize     string
	StatusLabel  string
}

func ToAllocationScoreView(item *AllocationScore) *AllocationScoreView {
	return &AllocationScoreView{
		CodeText:     item.Code,
		LabelText:    text.Truncate(item.Label, 64),
		Title:        text.Truncate(item.Title, 120),
		Limit:        strconv.Itoa(item.Limit),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		SKU:          item.SKU,
		PackSize:     strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationScoreViews(items []*AllocationScore) []*AllocationScoreView {
	views := []*AllocationScoreView{}
	for _, item := range items {
		views = append(views, ToAllocationScoreView(item))
	}
	return views
}

func SumAllocationScoreView(view *AllocationScoreView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedLimit) + float64(parsedLeadTimeDays) + parsedCeiling, nil
}

func AllocationScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergeAllocationScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AllocationScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
