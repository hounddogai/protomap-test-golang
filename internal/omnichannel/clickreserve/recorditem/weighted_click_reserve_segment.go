package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedClickReserveSegmentStatus where a weighted click reserve segment is in its life cycle.
type WeightedClickReserveSegmentStatus string

const (
	WeightedClickReserveSegmentStatusRequested WeightedClickReserveSegmentStatus = "requested"
	WeightedClickReserveSegmentStatusGranted   WeightedClickReserveSegmentStatus = "granted"
	WeightedClickReserveSegmentStatusRevoked   WeightedClickReserveSegmentStatus = "revoked"
	WeightedClickReserveSegmentStatusExpired   WeightedClickReserveSegmentStatus = "expired"
)

// WeightedClickReserveSegment is a weighted click reserve segment as the click reserve team keeps it.
type WeightedClickReserveSegment struct {
	Code       string
	Title      string
	Name       string
	BasketSize int
	Currency   string
	Country    string
	ListPrice  float64
	Tags       []string
	Discount   float64
	Status     WeightedClickReserveSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedClickReserveSegment) IsTerminal() bool {
	switch w.Status {
	case WeightedClickReserveSegmentStatusExpired:
		return true
	}
	return false
}

func (w *WeightedClickReserveSegment) CanMoveTo(next WeightedClickReserveSegmentStatus) bool {
	switch w.Status {
	case WeightedClickReserveSegmentStatusRequested:
		return next == WeightedClickReserveSegmentStatusExpired
	case WeightedClickReserveSegmentStatusGranted:
		return next == WeightedClickReserveSegmentStatusExpired
	case WeightedClickReserveSegmentStatusRevoked:
		switch next {
		case WeightedClickReserveSegmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedClickReserveSegment) MoveTo(next WeightedClickReserveSegmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted click reserve segment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedClickReserveSegment) Label() string {
	return fmt.Sprintf("%v %v", "weighted click reserve segment", w.Code)
}

func (w *WeightedClickReserveSegment) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WeightedClickReserveSegment) AdjustedExposure() float64 {
	return math.Round((float64(w.BasketSize)+w.Discount)*100) / 100
}

func (w *WeightedClickReserveSegment) Copy() *WeightedClickReserveSegment {
	return &WeightedClickReserveSegment{
		Code:       w.Code,
		Title:      w.Title,
		Name:       w.Name,
		BasketSize: w.BasketSize,
		Currency:   w.Currency,
		Country:    w.Country,
		ListPrice:  w.ListPrice,
		Tags:       w.Tags,
		Discount:   w.Discount,
		Status:     w.Status,
	}
}

func (w *WeightedClickReserveSegment) GroupKey() string {
	return text.Normalize(w.Country)
}

// NewWeightedClickReserveSegment starts a weighted click reserve segment in status requested.
func NewWeightedClickReserveSegment(code string, title string) *WeightedClickReserveSegment {
	return &WeightedClickReserveSegment{
		Code:       code,
		Title:      title,
		Name:       "",
		BasketSize: 0,
		Currency:   "",
		Country:    "",
		ListPrice:  0.0,
		Tags:       []string{},
		Discount:   0.0,
		Status:     WeightedClickReserveSegmentStatusRequested,
	}
}

// WeightedClickReserveSegmentRule is a rule a weighted click reserve segment must pass. Check returns its
// problems, or none.
type WeightedClickReserveSegmentRule interface {
	Check(item *WeightedClickReserveSegment) []string
}

type WeightedClickReserveSegmentAllowedTitleRule struct {
	Allowed []string
}

var _ WeightedClickReserveSegmentRule = (*WeightedClickReserveSegmentAllowedTitleRule)(nil)

func (w *WeightedClickReserveSegmentAllowedTitleRule) Check(item *WeightedClickReserveSegment) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

type WeightedClickReserveSegmentRequiredCurrencyRule struct {
	Message string
}

var _ WeightedClickReserveSegmentRule = (*WeightedClickReserveSegmentRequiredCurrencyRule)(nil)

func (w *WeightedClickReserveSegmentRequiredCurrencyRule) Check(item *WeightedClickReserveSegment) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedClickReserveSegmentRequiredCodeRule struct {
	Message string
}

var _ WeightedClickReserveSegmentRule = (*WeightedClickReserveSegmentRequiredCodeRule)(nil)

func (w *WeightedClickReserveSegmentRequiredCodeRule) Check(item *WeightedClickReserveSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedClickReserveSegmentCurrencyLengthRule struct {
	MaxLength int
}

var _ WeightedClickReserveSegmentRule = (*WeightedClickReserveSegmentCurrencyLengthRule)(nil)

func (w *WeightedClickReserveSegmentCurrencyLengthRule) Check(item *WeightedClickReserveSegment) []string {
	size := len(item.Currency)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedClickReserveSegmentDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedClickReserveSegmentRule = (*WeightedClickReserveSegmentDiscountRangeRule)(nil)

func (w *WeightedClickReserveSegmentDiscountRangeRule) Check(item *WeightedClickReserveSegment) []string {
	value := item.Discount
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedClickReserveSegmentBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ WeightedClickReserveSegmentRule = (*WeightedClickReserveSegmentBasketSizeRangeRule)(nil)

func (w *WeightedClickReserveSegmentBasketSizeRangeRule) Check(item *WeightedClickReserveSegment) []string {
	value := item.BasketSize
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedClickReserveSegmentValidator runs every rule of a weighted click reserve segment.
type WeightedClickReserveSegmentValidator struct {
	Rules []WeightedClickReserveSegmentRule
}

func (w *WeightedClickReserveSegmentValidator) Validate(item *WeightedClickReserveSegment) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedClickReserveSegmentValidator) RequireValid(item *WeightedClickReserveSegment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedClickReserveSegmentValidator) ValidateAll(items []*WeightedClickReserveSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedClickReserveSegmentValidator() *WeightedClickReserveSegmentValidator {
	return &WeightedClickReserveSegmentValidator{
		Rules: []WeightedClickReserveSegmentRule{
			&WeightedClickReserveSegmentAllowedTitleRule{Allowed: []string{"manual"}},
			&WeightedClickReserveSegmentRequiredCurrencyRule{
				Message: "weighted click reserve segment needs a value",
			},
			&WeightedClickReserveSegmentRequiredCodeRule{
				Message: "weighted click reserve segment needs a value",
			},
			&WeightedClickReserveSegmentCurrencyLengthRule{MaxLength: 3600},
			&WeightedClickReserveSegmentDiscountRangeRule{Min: 3.6, Max: 4086.5},
			&WeightedClickReserveSegmentBasketSizeRangeRule{Min: 16, Max: 32},
		},
	}
}

// WeightedClickReserveSegmentModifier is one step of the weighted click reserve segment calculation.
type WeightedClickReserveSegmentModifier interface {
	Describe() string
	Adjust(item *WeightedClickReserveSegment, value float64) float64
}

type RoundingWeightedClickReserveSegmentAdjuster struct {
	Step float64
}

var _ WeightedClickReserveSegmentModifier = (*RoundingWeightedClickReserveSegmentAdjuster)(nil)

func (r *RoundingWeightedClickReserveSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedClickReserveSegmentAdjuster) Adjust(item *WeightedClickReserveSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type WeightedClickReserveSegmentListPriceOffsetAdjuster struct {
	Weight float64
}

var _ WeightedClickReserveSegmentModifier = (*WeightedClickReserveSegmentListPriceOffsetAdjuster)(nil)

func (w *WeightedClickReserveSegmentListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", w.Weight)
}

func (w *WeightedClickReserveSegmentListPriceOffsetAdjuster) Adjust(item *WeightedClickReserveSegment, value float64) float64 {
	return value + item.ListPrice*w.Weight
}

type MinimumWeightedClickReserveSegmentAdjuster struct {
	Minimum float64
}

var _ WeightedClickReserveSegmentModifier = (*MinimumWeightedClickReserveSegmentAdjuster)(nil)

func (m *MinimumWeightedClickReserveSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedClickReserveSegmentAdjuster) Adjust(item *WeightedClickReserveSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CountryWeightedClickReserveSegmentAdjuster struct {
	Factors map[string]float64
}

var _ WeightedClickReserveSegmentModifier = (*CountryWeightedClickReserveSegmentAdjuster)(nil)

func (c *CountryWeightedClickReserveSegmentAdjuster) Describe() string {
	return "by country"
}

func (c *CountryWeightedClickReserveSegmentAdjuster) Adjust(item *WeightedClickReserveSegment, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedClickReserveSegmentEngine runs the weighted click reserve segment steps in order and keeps a trace
// of each.
type WeightedClickReserveSegmentEngine struct {
	Steps   []WeightedClickReserveSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedClickReserveSegmentEngine) Compute(item *WeightedClickReserveSegment) float64 {
	current := item.AdjustedExposure()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedClickReserveSegmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedClickReserveSegmentEngine) EvaluateAll(items []*WeightedClickReserveSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedClickReserveSegmentEngine() *WeightedClickReserveSegmentEngine {
	return &WeightedClickReserveSegmentEngine{
		Steps: []WeightedClickReserveSegmentModifier{
			&RoundingWeightedClickReserveSegmentAdjuster{Step: 0.5},
			&WeightedClickReserveSegmentListPriceOffsetAdjuster{Weight: 0.13},
			&MinimumWeightedClickReserveSegmentAdjuster{Minimum: 8.3},
			&CountryWeightedClickReserveSegmentAdjuster{
				Factors: map[string]float64{"online": 1.37, "east": 0.97},
			},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 30641.3,
	}
}

// WeightedClickReserveSegmentView how screens and exports show a weighted click reserve segment.
type WeightedClickReserveSegmentView struct {
	Code          string
	Title         string
	Name          string
	BasketSize    string
	Currency      string
	Country       string
	ListPriceText string
	Discount      string
	StatusLabel   string
}

func ToWeightedClickReserveSegmentView(item *WeightedClickReserveSegment) *WeightedClickReserveSegmentView {
	return &WeightedClickReserveSegmentView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 80),
		Name:          item.Name,
		BasketSize:    strconv.Itoa(item.BasketSize),
		Currency:      item.Currency,
		Country:       item.Country,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedClickReserveSegmentViews(items []*WeightedClickReserveSegment) []*WeightedClickReserveSegmentView {
	views := []*WeightedClickReserveSegmentView{}
	for _, item := range items {
		views = append(views, ToWeightedClickReserveSegmentView(item))
	}
	return views
}

func SumWeightedClickReserveSegmentView(view *WeightedClickReserveSegmentView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedBasketSize) + parsedListPrice + parsedDiscount, nil
}

func WeightedClickReserveSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeWeightedClickReserveSegment runs the default retry policy against a probe that succeeds late.
func ProbeWeightedClickReserveSegment() int {
	policy := retry.DefaultPolicy("weighted-click-reserve-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
