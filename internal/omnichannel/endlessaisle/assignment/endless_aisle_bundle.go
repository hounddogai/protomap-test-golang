package assignment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleBundleStatus where a endless aisle bundle is in its life cycle.
type EndlessAisleBundleStatus string

const (
	EndlessAisleBundleStatusOpen     EndlessAisleBundleStatus = "open"
	EndlessAisleBundleStatusInReview EndlessAisleBundleStatus = "in_review"
	EndlessAisleBundleStatusResolved EndlessAisleBundleStatus = "resolved"
	EndlessAisleBundleStatusReopened EndlessAisleBundleStatus = "reopened"
	EndlessAisleBundleStatusArchived EndlessAisleBundleStatus = "archived"
)

// EndlessAisleBundle is the record of a endless aisle bundle and its current status.
type EndlessAisleBundle struct {
	Code      string
	Title     string
	Label     string
	BatchSize int
	Tags      []string
	Reviewer  string
	Status    EndlessAisleBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleBundle) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleBundleStatusArchived:
		return true
	}
	return false
}

func (e *EndlessAisleBundle) CanMoveTo(next EndlessAisleBundleStatus) bool {
	switch e.Status {
	case EndlessAisleBundleStatusOpen:
		return next == EndlessAisleBundleStatusArchived
	case EndlessAisleBundleStatusInReview:
		return next == EndlessAisleBundleStatusReopened
	case EndlessAisleBundleStatusResolved:
		switch next {
		case EndlessAisleBundleStatusReopened, EndlessAisleBundleStatusArchived:
			return true
		}
		return false
	case EndlessAisleBundleStatusReopened:
		switch next {
		case EndlessAisleBundleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleBundle) MoveTo(next EndlessAisleBundleStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle bundle %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "endless aisle bundle", e.Code)
}

func (e *EndlessAisleBundle) HasTag(tag string) bool {
	for _, candidate := range e.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (e *EndlessAisleBundle) MeasuredValue() float64 {
	return float64(e.BatchSize)
}

func (e *EndlessAisleBundle) Copy() *EndlessAisleBundle {
	return &EndlessAisleBundle{
		Code:      e.Code,
		Title:     e.Title,
		Label:     e.Label,
		BatchSize: e.BatchSize,
		Tags:      e.Tags,
		Reviewer:  e.Reviewer,
		Status:    e.Status,
	}
}

func (e *EndlessAisleBundle) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleBundle starts a endless aisle bundle in status open.
func NewEndlessAisleBundle(code string, title string) *EndlessAisleBundle {
	return &EndlessAisleBundle{
		Code:      code,
		Title:     title,
		Label:     "",
		BatchSize: 0,
		Tags:      []string{},
		Reviewer:  "",
		Status:    EndlessAisleBundleStatusOpen,
	}
}

// EndlessAisleBundleRule is a rule a endless aisle bundle must pass. Check returns its problems, or none.
type EndlessAisleBundleRule interface {
	Check(item *EndlessAisleBundle) []string
}

type EndlessAisleBundleRequiredTitleRule struct {
	Message string
}

var _ EndlessAisleBundleRule = (*EndlessAisleBundleRequiredTitleRule)(nil)

func (e *EndlessAisleBundleRequiredTitleRule) Check(item *EndlessAisleBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleBundleBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleBundleRule = (*EndlessAisleBundleBatchSizeRangeRule)(nil)

func (e *EndlessAisleBundleBatchSizeRangeRule) Check(item *EndlessAisleBundle) []string {
	value := item.BatchSize
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleBundleLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleBundleRule = (*EndlessAisleBundleLabelLengthRule)(nil)

func (e *EndlessAisleBundleLabelLengthRule) Check(item *EndlessAisleBundle) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleBundleCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleBundleRule = (*EndlessAisleBundleCodeLengthRule)(nil)

func (e *EndlessAisleBundleCodeLengthRule) Check(item *EndlessAisleBundle) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleBundleTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ EndlessAisleBundleRule = (*EndlessAisleBundleTagsLimitRule)(nil)

func (e *EndlessAisleBundleTagsLimitRule) Check(item *EndlessAisleBundle) []string {
	problems := []string{}
	if len(item.Tags) > e.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), e.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(e.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type EndlessAisleBundleRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleBundleRule = (*EndlessAisleBundleRequiredCodeRule)(nil)

func (e *EndlessAisleBundleRequiredCodeRule) Check(item *EndlessAisleBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// EndlessAisleBundleValidator runs every rule of a endless aisle bundle.
type EndlessAisleBundleValidator struct {
	Rules []EndlessAisleBundleRule
}

func (e *EndlessAisleBundleValidator) Validate(item *EndlessAisleBundle) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleBundleValidator) RequireValid(item *EndlessAisleBundle) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleBundleValidator) ValidateAll(items []*EndlessAisleBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleBundleValidator() *EndlessAisleBundleValidator {
	return &EndlessAisleBundleValidator{
		Rules: []EndlessAisleBundleRule{
			&EndlessAisleBundleRequiredTitleRule{Message: "endless aisle bundle needs this field"},
			&EndlessAisleBundleBatchSizeRangeRule{Min: 16, Max: 255},
			&EndlessAisleBundleLabelLengthRule{MaxLength: 120},
			&EndlessAisleBundleCodeLengthRule{MaxLength: 1000},
			&EndlessAisleBundleTagsLimitRule{MaxCount: 64, Banned: []string{"tiered"}},
			&EndlessAisleBundleRequiredCodeRule{Message: "endless aisle bundle needs this field"},
		},
	}
}

// EndlessAisleBundleStep is one step of the endless aisle bundle calculation.
type EndlessAisleBundleStep interface {
	Describe() string
	Adjust(item *EndlessAisleBundle, value float64) float64
}

type RoundingEndlessAisleBundleAdjuster struct {
	Step float64
}

var _ EndlessAisleBundleStep = (*RoundingEndlessAisleBundleAdjuster)(nil)

func (r *RoundingEndlessAisleBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleBundleAdjuster) Adjust(item *EndlessAisleBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedEndlessAisleBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleBundleStep = (*FlaggedEndlessAisleBundleAdjuster)(nil)

func (f *FlaggedEndlessAisleBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleBundleAdjuster) Adjust(item *EndlessAisleBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type EndlessAisleBundleBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleBundleStep = (*EndlessAisleBundleBatchSizeOffsetAdjuster)(nil)

func (e *EndlessAisleBundleBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", e.Weight)
}

func (e *EndlessAisleBundleBatchSizeOffsetAdjuster) Adjust(item *EndlessAisleBundle, value float64) float64 {
	return value + float64(item.BatchSize)*e.Weight
}

type PercentEndlessAisleBundleAdjuster struct {
	Percent float64
}

var _ EndlessAisleBundleStep = (*PercentEndlessAisleBundleAdjuster)(nil)

func (p *PercentEndlessAisleBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleBundleAdjuster) Adjust(item *EndlessAisleBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredEndlessAisleBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleBundleStep = (*TieredEndlessAisleBundleAdjuster)(nil)

func (teaba *TieredEndlessAisleBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teaba.Bounds))
}

func (teaba *TieredEndlessAisleBundleAdjuster) Adjust(item *EndlessAisleBundle, value float64) float64 {
	for index := range len(teaba.Bounds) {
		if value <= teaba.Bounds[index] && index < len(teaba.Rates) {
			return value * teaba.Rates[index]
		}
	}
	return value
}

type TitleEndlessAisleBundleAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleBundleStep = (*TitleEndlessAisleBundleAdjuster)(nil)

func (teaba *TitleEndlessAisleBundleAdjuster) Describe() string {
	return "by title"
}

func (teaba *TitleEndlessAisleBundleAdjuster) Adjust(item *EndlessAisleBundle, value float64) float64 {
	factor, ok := teaba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// EndlessAisleBundleEngine runs the endless aisle bundle steps in order and keeps a trace of each.
type EndlessAisleBundleEngine struct {
	Steps   []EndlessAisleBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleBundleEngine) Run(item *EndlessAisleBundle) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleBundleEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleBundleEngine) EvaluateAll(items []*EndlessAisleBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultEndlessAisleBundleEngine(flagsValue *flags.Registry) *EndlessAisleBundleEngine {
	return &EndlessAisleBundleEngine{
		Steps: []EndlessAisleBundleStep{
			&RoundingEndlessAisleBundleAdjuster{Step: 5.0},
			&FlaggedEndlessAisleBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-bundle-weighted",
				Percent: 4.4,
			},
			&EndlessAisleBundleBatchSizeOffsetAdjuster{Weight: 1.48},
			&PercentEndlessAisleBundleAdjuster{Percent: -21.2},
			&TieredEndlessAisleBundleAdjuster{
				Bounds: []float64{4423.0, 7595.0, 7732.0, 7955.0},
				Rates:  []float64{0.99, 1.11, 1.09, 0.91},
			},
			&TitleEndlessAisleBundleAdjuster{
				Factors: map[string]float64{"east": 1.12, "central": 0.82, "retail": 0.82},
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 99701.2,
	}
}

// EndlessAisleBundleView how screens and exports show a endless aisle bundle.
type EndlessAisleBundleView struct {
	CodeText    string
	Title       string
	Label       string
	BatchSize   string
	Reviewer    string
	StatusLabel string
}

func ToEndlessAisleBundleView(item *EndlessAisleBundle) *EndlessAisleBundleView {
	return &EndlessAisleBundleView{
		CodeText:    item.Code,
		Title:       item.Title,
		Label:       item.Label,
		BatchSize:   strconv.Itoa(item.BatchSize),
		Reviewer:    item.Reviewer,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleBundleViews(items []*EndlessAisleBundle) []*EndlessAisleBundleView {
	views := []*EndlessAisleBundleView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleBundleView(item))
	}
	return views
}

func SumEndlessAisleBundleView(view *EndlessAisleBundleView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedBatchSize), nil
}

func EndlessAisleBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// EndlessAisleBundleBudgetFit counts how many amounts fit in a budget of 67050.0, in order.
func EndlessAisleBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67050.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func EndlessAisleBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func EndlessAisleBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
