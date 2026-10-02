// Package template holds the buy box template records of marketplace's buy box work, and the rules, stores,
// and calculations around them.
package template

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxTemplateStatus where a buy box template is in its life cycle.
type BuyBoxTemplateStatus string

const (
	BuyBoxTemplateStatusRequested BuyBoxTemplateStatus = "requested"
	BuyBoxTemplateStatusGranted   BuyBoxTemplateStatus = "granted"
	BuyBoxTemplateStatusRevoked   BuyBoxTemplateStatus = "revoked"
	BuyBoxTemplateStatusExpired   BuyBoxTemplateStatus = "expired"
)

// BuyBoxTemplate is the record of a buy box template and its current status.
type BuyBoxTemplate struct {
	Code     string
	Label    string
	Quantity int
	Currency string
	Aisle    string
	Status   BuyBoxTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxTemplate) IsTerminal() bool {
	switch b.Status {
	case BuyBoxTemplateStatusExpired:
		return true
	}
	return false
}

func (b *BuyBoxTemplate) CanMoveTo(next BuyBoxTemplateStatus) bool {
	switch b.Status {
	case BuyBoxTemplateStatusRequested:
		switch next {
		case BuyBoxTemplateStatusGranted:
			return true
		}
		return false
	case BuyBoxTemplateStatusGranted:
		return next == BuyBoxTemplateStatusExpired
	case BuyBoxTemplateStatusRevoked:
		return next == BuyBoxTemplateStatusExpired
	}
	return false
}

func (b *BuyBoxTemplate) MoveTo(next BuyBoxTemplateStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box template %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Label)
}

func (b *BuyBoxTemplate) MeasuredValue() float64 {
	return float64(b.Quantity)
}

func (b *BuyBoxTemplate) Copy() *BuyBoxTemplate {
	return &BuyBoxTemplate{
		Code:     b.Code,
		Label:    b.Label,
		Quantity: b.Quantity,
		Currency: b.Currency,
		Aisle:    b.Aisle,
		Status:   b.Status,
	}
}

func (b *BuyBoxTemplate) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBuyBoxTemplate starts a buy box template in status requested.
func NewBuyBoxTemplate(code string, label string) *BuyBoxTemplate {
	return &BuyBoxTemplate{
		Code:     code,
		Label:    label,
		Quantity: 0,
		Currency: "",
		Aisle:    "",
		Status:   BuyBoxTemplateStatusRequested,
	}
}

// BuyBoxTemplateRule is a rule a buy box template must pass. Check returns its problems, or none.
type BuyBoxTemplateRule interface {
	Check(item *BuyBoxTemplate) []string
}

type BuyBoxTemplateAisleLengthRule struct {
	MaxLength int
}

var _ BuyBoxTemplateRule = (*BuyBoxTemplateAisleLengthRule)(nil)

func (b *BuyBoxTemplateAisleLengthRule) Check(item *BuyBoxTemplate) []string {
	size := len(item.Aisle)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxTemplateLabelLengthRule struct {
	MaxLength int
}

var _ BuyBoxTemplateRule = (*BuyBoxTemplateLabelLengthRule)(nil)

func (b *BuyBoxTemplateLabelLengthRule) Check(item *BuyBoxTemplate) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxTemplateRequiredAisleRule struct {
	Message string
}

var _ BuyBoxTemplateRule = (*BuyBoxTemplateRequiredAisleRule)(nil)

func (b *BuyBoxTemplateRequiredAisleRule) Check(item *BuyBoxTemplate) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BuyBoxTemplateValidator runs every rule of a buy box template.
type BuyBoxTemplateValidator struct {
	Rules []BuyBoxTemplateRule
}

func (b *BuyBoxTemplateValidator) Validate(item *BuyBoxTemplate) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxTemplateValidator) RequireValid(item *BuyBoxTemplate) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxTemplateValidator) ValidateAll(items []*BuyBoxTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxTemplateValidator() *BuyBoxTemplateValidator {
	return &BuyBoxTemplateValidator{
		Rules: []BuyBoxTemplateRule{
			&BuyBoxTemplateAisleLengthRule{MaxLength: 16},
			&BuyBoxTemplateLabelLengthRule{MaxLength: 1000},
			&BuyBoxTemplateRequiredAisleRule{Message: "buy box template needs an entry"},
		},
	}
}

// BuyBoxTemplateFactor is one step of the buy box template calculation.
type BuyBoxTemplateFactor interface {
	Describe() string
	Adjust(item *BuyBoxTemplate, value float64) float64
}

type RoundingBuyBoxTemplateAdjuster struct {
	Step float64
}

var _ BuyBoxTemplateFactor = (*RoundingBuyBoxTemplateAdjuster)(nil)

func (r *RoundingBuyBoxTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBuyBoxTemplateAdjuster) Adjust(item *BuyBoxTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumBuyBoxTemplateAdjuster struct {
	Minimum float64
}

var _ BuyBoxTemplateFactor = (*MinimumBuyBoxTemplateAdjuster)(nil)

func (m *MinimumBuyBoxTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxTemplateAdjuster) Adjust(item *BuyBoxTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredBuyBoxTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxTemplateFactor = (*TieredBuyBoxTemplateAdjuster)(nil)

func (tbbta *TieredBuyBoxTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbta.Bounds))
}

func (tbbta *TieredBuyBoxTemplateAdjuster) Adjust(item *BuyBoxTemplate, value float64) float64 {
	for index := range len(tbbta.Bounds) {
		if value <= tbbta.Bounds[index] && index < len(tbbta.Rates) {
			return value * tbbta.Rates[index]
		}
	}
	return value
}

// BuyBoxTemplateEngine runs the buy box template steps in order and keeps a trace of each.
type BuyBoxTemplateEngine struct {
	Steps   []BuyBoxTemplateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxTemplateEngine) Run(item *BuyBoxTemplate) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BuyBoxTemplateEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxTemplateEngine) EvaluateAll(items []*BuyBoxTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBuyBoxTemplateEngine() *BuyBoxTemplateEngine {
	return &BuyBoxTemplateEngine{
		Steps: []BuyBoxTemplateFactor{
			&RoundingBuyBoxTemplateAdjuster{Step: 0.1},
			&MinimumBuyBoxTemplateAdjuster{Minimum: 23.7},
			&TieredBuyBoxTemplateAdjuster{Bounds: []float64{3300.0, 7358.0}, Rates: []float64{1.13, 1.17}},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 28247.3,
	}
}

// ClassifyBuyBoxTemplate names the band a buy box template score falls in.
func ClassifyBuyBoxTemplate(score float64) string {
	if score < 1.5 {
		return "medium"
	}
	if score < 6.1 {
		return "high"
	}
	if score < 90.0 {
		return "elevated"
	}
	return "low"
}

func BuyBoxTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
