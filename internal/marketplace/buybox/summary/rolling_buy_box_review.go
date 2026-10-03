package summary

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingBuyBoxReviewStatus where a rolling buy box review is in its life cycle.
type RollingBuyBoxReviewStatus string

const (
	RollingBuyBoxReviewStatusProposed  RollingBuyBoxReviewStatus = "proposed"
	RollingBuyBoxReviewStatusApproved  RollingBuyBoxReviewStatus = "approved"
	RollingBuyBoxReviewStatusRejected  RollingBuyBoxReviewStatus = "rejected"
	RollingBuyBoxReviewStatusWithdrawn RollingBuyBoxReviewStatus = "withdrawn"
)

// RollingBuyBoxReview is one rolling buy box review, with what the planners need to act on it.
type RollingBuyBoxReview struct {
	Code       string
	Title      string
	Currency   string
	Priority   int
	PackSize   int
	TaxCode    string
	Category   string
	Ceiling    float64
	Attributes map[string]string
	Weight     float64
	Brand      string
	Status     RollingBuyBoxReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingBuyBoxReview) IsTerminal() bool {
	switch r.Status {
	case RollingBuyBoxReviewStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingBuyBoxReview) CanMoveTo(next RollingBuyBoxReviewStatus) bool {
	switch r.Status {
	case RollingBuyBoxReviewStatusProposed:
		switch next {
		case RollingBuyBoxReviewStatusRejected, RollingBuyBoxReviewStatusWithdrawn:
			return true
		}
		return false
	case RollingBuyBoxReviewStatusApproved:
		switch next {
		case RollingBuyBoxReviewStatusRejected, RollingBuyBoxReviewStatusWithdrawn:
			return true
		}
		return false
	case RollingBuyBoxReviewStatusRejected:
		return next == RollingBuyBoxReviewStatusWithdrawn
	}
	return false
}

func (r *RollingBuyBoxReview) MoveTo(next RollingBuyBoxReviewStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling buy box review %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingBuyBoxReview) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RollingBuyBoxReview) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RollingBuyBoxReview) NetVolume() float64 {
	return math.Round((r.Weight+float64(r.Priority))*100) / 100
}

func (r *RollingBuyBoxReview) Copy() *RollingBuyBoxReview {
	return &RollingBuyBoxReview{
		Code:       r.Code,
		Title:      r.Title,
		Currency:   r.Currency,
		Priority:   r.Priority,
		PackSize:   r.PackSize,
		TaxCode:    r.TaxCode,
		Category:   r.Category,
		Ceiling:    r.Ceiling,
		Attributes: r.Attributes,
		Weight:     r.Weight,
		Brand:      r.Brand,
		Status:     r.Status,
	}
}

func (r *RollingBuyBoxReview) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRollingBuyBoxReview starts a rolling buy box review in status proposed.
func NewRollingBuyBoxReview(code string, title string) *RollingBuyBoxReview {
	return &RollingBuyBoxReview{
		Code:       code,
		Title:      title,
		Currency:   "",
		Priority:   0,
		PackSize:   0,
		TaxCode:    "",
		Category:   "",
		Ceiling:    0.0,
		Attributes: map[string]string{},
		Weight:     0.0,
		Brand:      "",
		Status:     RollingBuyBoxReviewStatusProposed,
	}
}

// RollingBuyBoxReviewRule is a rule a rolling buy box review must pass. Check returns its problems, or none.
type RollingBuyBoxReviewRule interface {
	Check(item *RollingBuyBoxReview) []string
}

type RollingBuyBoxReviewCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ RollingBuyBoxReviewRule = (*RollingBuyBoxReviewCeilingRangeRule)(nil)

func (r *RollingBuyBoxReviewCeilingRangeRule) Check(item *RollingBuyBoxReview) []string {
	value := item.Ceiling
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, r.Max))
	}
	return problems
}

type RollingBuyBoxReviewCodePrefixRule struct {
	Prefix string
}

var _ RollingBuyBoxReviewRule = (*RollingBuyBoxReviewCodePrefixRule)(nil)

func (r *RollingBuyBoxReviewCodePrefixRule) Check(item *RollingBuyBoxReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingBuyBoxReviewRequiredCurrencyRule struct {
	Message string
}

var _ RollingBuyBoxReviewRule = (*RollingBuyBoxReviewRequiredCurrencyRule)(nil)

func (r *RollingBuyBoxReviewRequiredCurrencyRule) Check(item *RollingBuyBoxReview) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingBuyBoxReviewValidator runs every rule of a rolling buy box review.
type RollingBuyBoxReviewValidator struct {
	Rules []RollingBuyBoxReviewRule
}

func (r *RollingBuyBoxReviewValidator) Validate(item *RollingBuyBoxReview) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingBuyBoxReviewValidator) RequireValid(item *RollingBuyBoxReview) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingBuyBoxReviewValidator) ValidateAll(items []*RollingBuyBoxReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingBuyBoxReviewValidator() *RollingBuyBoxReviewValidator {
	return &RollingBuyBoxReviewValidator{
		Rules: []RollingBuyBoxReviewRule{
			&RollingBuyBoxReviewCeilingRangeRule{Min: 7.1, Max: 261.1},
			&RollingBuyBoxReviewCodePrefixRule{Prefix: "Q"},
			&RollingBuyBoxReviewRequiredCurrencyRule{Message: "rolling buy box review needs this field"},
		},
	}
}

// RollingBuyBoxReviewModifier is one step of the rolling buy box review calculation.
type RollingBuyBoxReviewModifier interface {
	Describe() string
	Adjust(item *RollingBuyBoxReview, value float64) float64
}

type PercentRollingBuyBoxReviewAdjuster struct {
	Percent float64
}

var _ RollingBuyBoxReviewModifier = (*PercentRollingBuyBoxReviewAdjuster)(nil)

func (p *PercentRollingBuyBoxReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingBuyBoxReviewAdjuster) Adjust(item *RollingBuyBoxReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRollingBuyBoxReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingBuyBoxReviewModifier = (*TieredRollingBuyBoxReviewAdjuster)(nil)

func (trbbra *TieredRollingBuyBoxReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trbbra.Bounds))
}

func (trbbra *TieredRollingBuyBoxReviewAdjuster) Adjust(item *RollingBuyBoxReview, value float64) float64 {
	for index := range len(trbbra.Bounds) {
		if value <= trbbra.Bounds[index] && index < len(trbbra.Rates) {
			return value * trbbra.Rates[index]
		}
	}
	return value
}

type FlaggedRollingBuyBoxReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingBuyBoxReviewModifier = (*FlaggedRollingBuyBoxReviewAdjuster)(nil)

func (f *FlaggedRollingBuyBoxReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingBuyBoxReviewAdjuster) Adjust(item *RollingBuyBoxReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRollingBuyBoxReviewAdjuster struct {
	Cap float64
}

var _ RollingBuyBoxReviewModifier = (*CapRollingBuyBoxReviewAdjuster)(nil)

func (c *CapRollingBuyBoxReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingBuyBoxReviewAdjuster) Adjust(item *RollingBuyBoxReview, value float64) float64 {
	return min(value, c.Cap)
}

type RollingBuyBoxReviewWeightOffsetAdjuster struct {
	Weight float64
}

var _ RollingBuyBoxReviewModifier = (*RollingBuyBoxReviewWeightOffsetAdjuster)(nil)

func (r *RollingBuyBoxReviewWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", r.Weight)
}

func (r *RollingBuyBoxReviewWeightOffsetAdjuster) Adjust(item *RollingBuyBoxReview, value float64) float64 {
	return value + item.Weight*r.Weight
}

// RollingBuyBoxReviewEngine runs the rolling buy box review steps in order and keeps a trace of each.
type RollingBuyBoxReviewEngine struct {
	Steps   []RollingBuyBoxReviewModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingBuyBoxReviewEngine) Evaluate(item *RollingBuyBoxReview) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingBuyBoxReviewEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingBuyBoxReviewEngine) EvaluateAll(items []*RollingBuyBoxReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRollingBuyBoxReviewEngine(flagsValue *flags.Registry) *RollingBuyBoxReviewEngine {
	return &RollingBuyBoxReviewEngine{
		Steps: []RollingBuyBoxReviewModifier{
			&PercentRollingBuyBoxReviewAdjuster{Percent: -23.4},
			&TieredRollingBuyBoxReviewAdjuster{Bounds: []float64{7281.0, 7649.0}, Rates: []float64{1.05, 0.98}},
			&FlaggedRollingBuyBoxReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-buy-box-review-adaptive",
				Percent: 8.0,
			},
			&CapRollingBuyBoxReviewAdjuster{Cap: 28938.0},
			&RollingBuyBoxReviewWeightOffsetAdjuster{Weight: 1.15},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 46932.5,
	}
}

// RollingBuyBoxReviewView how screens and exports show a rolling buy box review.
type RollingBuyBoxReviewView struct {
	Code        string
	TitleText   string
	Currency    string
	Priority    string
	PackSize    string
	TaxCode     string
	Category    string
	Ceiling     string
	Weight      string
	Brand       string
	StatusLabel string
}

func ToRollingBuyBoxReviewView(item *RollingBuyBoxReview) *RollingBuyBoxReviewView {
	return &RollingBuyBoxReviewView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 120),
		Currency:    item.Currency,
		Priority:    strconv.Itoa(item.Priority),
		PackSize:    strconv.Itoa(item.PackSize),
		TaxCode:     item.TaxCode,
		Category:    item.Category,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Brand:       text.Truncate(item.Brand, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingBuyBoxReviewViews(items []*RollingBuyBoxReview) []*RollingBuyBoxReviewView {
	views := []*RollingBuyBoxReviewView{}
	for _, item := range items {
		views = append(views, ToRollingBuyBoxReviewView(item))
	}
	return views
}

func SumRollingBuyBoxReviewView(view *RollingBuyBoxReviewView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedPriority) + float64(parsedPackSize) + parsedCeiling, nil
}

// RollingBuyBoxReviewBudgetFit counts how many amounts fit in a budget of 59528.0, in order.
func RollingBuyBoxReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59528.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RollingBuyBoxReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
