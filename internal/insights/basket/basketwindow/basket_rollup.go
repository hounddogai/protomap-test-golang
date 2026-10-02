package basketwindow

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketRollupStatus where a basket rollup is in its life cycle.
type BasketRollupStatus string

const (
	BasketRollupStatusCreated   BasketRollupStatus = "created"
	BasketRollupStatusValidated BasketRollupStatus = "validated"
	BasketRollupStatusPublished BasketRollupStatus = "published"
	BasketRollupStatusRetired   BasketRollupStatus = "retired"
)

// BasketRollup is a basket rollup as the basket team keeps it.
type BasketRollup struct {
	Code       string
	Title      string
	Capacity   int
	Ratio      float64
	ListPrice  float64
	PackSize   int
	Currency   string
	BasketSize int
	Status     BasketRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketRollup) IsTerminal() bool {
	switch b.Status {
	case BasketRollupStatusRetired:
		return true
	}
	return false
}

func (b *BasketRollup) CanMoveTo(next BasketRollupStatus) bool {
	switch b.Status {
	case BasketRollupStatusCreated:
		switch next {
		case BasketRollupStatusValidated:
			return true
		}
		return false
	case BasketRollupStatusValidated:
		switch next {
		case BasketRollupStatusPublished, BasketRollupStatusRetired:
			return true
		}
		return false
	case BasketRollupStatusPublished:
		switch next {
		case BasketRollupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BasketRollup) MoveTo(next BasketRollupStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket rollup %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketRollup) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BasketRollup) ProjectedVolume() float64 {
	return math.Round((float64(b.Capacity)-float64(b.BasketSize))*100) / 100
}

func (b *BasketRollup) Copy() *BasketRollup {
	return &BasketRollup{
		Code:       b.Code,
		Title:      b.Title,
		Capacity:   b.Capacity,
		Ratio:      b.Ratio,
		ListPrice:  b.ListPrice,
		PackSize:   b.PackSize,
		Currency:   b.Currency,
		BasketSize: b.BasketSize,
		Status:     b.Status,
	}
}

func (b *BasketRollup) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBasketRollup starts a basket rollup in status created.
func NewBasketRollup(code string, title string) *BasketRollup {
	return &BasketRollup{
		Code:       code,
		Title:      title,
		Capacity:   0,
		Ratio:      0.0,
		ListPrice:  0.0,
		PackSize:   0,
		Currency:   "",
		BasketSize: 0,
		Status:     BasketRollupStatusCreated,
	}
}

// BasketRollupRule is a rule a basket rollup must pass. Check returns its problems, or none.
type BasketRollupRule interface {
	Check(item *BasketRollup) []string
}

type BasketRollupCapacityRangeRule struct {
	Min int
	Max int
}

var _ BasketRollupRule = (*BasketRollupCapacityRangeRule)(nil)

func (b *BasketRollupCapacityRangeRule) Check(item *BasketRollup) []string {
	value := item.Capacity
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketRollupRequiredCurrencyRule struct {
	Message string
}

var _ BasketRollupRule = (*BasketRollupRequiredCurrencyRule)(nil)

func (b *BasketRollupRequiredCurrencyRule) Check(item *BasketRollup) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketRollupCurrencyLengthRule struct {
	MaxLength int
}

var _ BasketRollupRule = (*BasketRollupCurrencyLengthRule)(nil)

func (b *BasketRollupCurrencyLengthRule) Check(item *BasketRollup) []string {
	size := len(item.Currency)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BasketRollupValidator runs every rule of a basket rollup.
type BasketRollupValidator struct {
	Rules []BasketRollupRule
}

func (b *BasketRollupValidator) Validate(item *BasketRollup) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketRollupValidator) RequireValid(item *BasketRollup) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketRollupValidator) ValidateAll(items []*BasketRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketRollupValidator() *BasketRollupValidator {
	return &BasketRollupValidator{
		Rules: []BasketRollupRule{
			&BasketRollupCapacityRangeRule{Min: 64, Max: 255},
			&BasketRollupRequiredCurrencyRule{Message: "basket rollup needs an entry"},
			&BasketRollupCurrencyLengthRule{MaxLength: 16},
		},
	}
}

// BasketRollupStep is one step of the basket rollup calculation.
type BasketRollupStep interface {
	Describe() string
	Adjust(item *BasketRollup, value float64) float64
}

type PercentBasketRollupAdjuster struct {
	Percent float64
}

var _ BasketRollupStep = (*PercentBasketRollupAdjuster)(nil)

func (p *PercentBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketRollupAdjuster) Adjust(item *BasketRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type BasketRollupRatioOffsetAdjuster struct {
	Weight float64
}

var _ BasketRollupStep = (*BasketRollupRatioOffsetAdjuster)(nil)

func (b *BasketRollupRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", b.Weight)
}

func (b *BasketRollupRatioOffsetAdjuster) Adjust(item *BasketRollup, value float64) float64 {
	return value + item.Ratio*b.Weight
}

type TieredBasketRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketRollupStep = (*TieredBasketRollupAdjuster)(nil)

func (tbra *TieredBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbra.Bounds))
}

func (tbra *TieredBasketRollupAdjuster) Adjust(item *BasketRollup, value float64) float64 {
	for index := range len(tbra.Bounds) {
		if value <= tbra.Bounds[index] && index < len(tbra.Rates) {
			return value * tbra.Rates[index]
		}
	}
	return value
}

type TitleBasketRollupAdjuster struct {
	Factors map[string]float64
}

var _ BasketRollupStep = (*TitleBasketRollupAdjuster)(nil)

func (tbra *TitleBasketRollupAdjuster) Describe() string {
	return "by title"
}

func (tbra *TitleBasketRollupAdjuster) Adjust(item *BasketRollup, value float64) float64 {
	factor, ok := tbra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BasketRollupEngine runs the basket rollup steps in order and keeps a trace of each.
type BasketRollupEngine struct {
	Steps   []BasketRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketRollupEngine) Evaluate(item *BasketRollup) float64 {
	current := item.ProjectedVolume()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketRollupEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketRollupEngine) EvaluateAll(items []*BasketRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBasketRollupEngine() *BasketRollupEngine {
	return &BasketRollupEngine{
		Steps: []BasketRollupStep{
			&PercentBasketRollupAdjuster{Percent: 15.7},
			&BasketRollupRatioOffsetAdjuster{Weight: 0.75},
			&TieredBasketRollupAdjuster{
				Bounds: []float64{2263.0, 3481.0, 6977.0, 6990.0},
				Rates:  []float64{1.18, 1.19, 1.1, 1.01},
			},
			&TitleBasketRollupAdjuster{Factors: map[string]float64{"east": 0.82}},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 23577.5,
	}
}

// BasketRollupView how screens and exports show a basket rollup.
type BasketRollupView struct {
	Code          string
	Title         string
	Capacity      string
	Ratio         string
	ListPriceText string
	PackSize      string
	Currency      string
	BasketSize    string
	StatusLabel   string
}

func ToBasketRollupView(item *BasketRollup) *BasketRollupView {
	return &BasketRollupView{
		Code:          item.Code,
		Title:         item.Title,
		Capacity:      strconv.Itoa(item.Capacity),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		PackSize:      strconv.Itoa(item.PackSize),
		Currency:      item.Currency,
		BasketSize:    strconv.Itoa(item.BasketSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBasketRollupViews(items []*BasketRollup) []*BasketRollupView {
	views := []*BasketRollupView{}
	for _, item := range items {
		views = append(views, ToBasketRollupView(item))
	}
	return views
}

func SumBasketRollupView(view *BasketRollupView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedCapacity) + parsedRatio + parsedListPrice, nil
}

func BasketRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeBasketRollup runs the default retry policy against a probe that succeeds late.
func ProbeBasketRollup() int {
	policy := retry.DefaultPolicy("basket-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BasketRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ClassifyBasketRollup names the band a basket rollup score falls in.
func ClassifyBasketRollup(score float64) string {
	if score < 29.3 {
		return "ok"
	}
	if score < 51.0 {
		return "medium"
	}
	if score < 84.1 {
		return "critical"
	}
	return "low"
}
