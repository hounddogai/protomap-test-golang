package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultCashDrawerAgreementStatus where a default cash drawer agreement is in its life cycle.
type DefaultCashDrawerAgreementStatus string

const (
	DefaultCashDrawerAgreementStatusOpen     DefaultCashDrawerAgreementStatus = "open"
	DefaultCashDrawerAgreementStatusInReview DefaultCashDrawerAgreementStatus = "in_review"
	DefaultCashDrawerAgreementStatusResolved DefaultCashDrawerAgreementStatus = "resolved"
	DefaultCashDrawerAgreementStatusReopened DefaultCashDrawerAgreementStatus = "reopened"
	DefaultCashDrawerAgreementStatusArchived DefaultCashDrawerAgreementStatus = "archived"
)

// DefaultCashDrawerAgreement is a default cash drawer agreement. Its code is unique within a tenant.
type DefaultCashDrawerAgreement struct {
	Code     string
	Title    string
	Discount float64
	Country  string
	Category string
	OwnerID  string
	Currency string
	Margin   float64
	Status   DefaultCashDrawerAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCashDrawerAgreement) IsTerminal() bool {
	switch d.Status {
	case DefaultCashDrawerAgreementStatusArchived:
		return true
	}
	return false
}

func (d *DefaultCashDrawerAgreement) CanMoveTo(next DefaultCashDrawerAgreementStatus) bool {
	switch d.Status {
	case DefaultCashDrawerAgreementStatusOpen:
		switch next {
		case DefaultCashDrawerAgreementStatusResolved, DefaultCashDrawerAgreementStatusArchived:
			return true
		}
		return false
	case DefaultCashDrawerAgreementStatusInReview:
		switch next {
		case DefaultCashDrawerAgreementStatusReopened:
			return true
		}
		return false
	case DefaultCashDrawerAgreementStatusResolved:
		return next == DefaultCashDrawerAgreementStatusArchived
	case DefaultCashDrawerAgreementStatusReopened:
		switch next {
		case DefaultCashDrawerAgreementStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultCashDrawerAgreement) MoveTo(next DefaultCashDrawerAgreementStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default cash drawer agreement %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultCashDrawerAgreement) Label() string {
	return fmt.Sprintf("%v %v", "default cash drawer agreement", d.Code)
}

func (d *DefaultCashDrawerAgreement) AdjustedVolume() float64 {
	return math.Round(d.Margin*d.Discount*100) / 100
}

func (d *DefaultCashDrawerAgreement) Copy() *DefaultCashDrawerAgreement {
	return &DefaultCashDrawerAgreement{
		Code:     d.Code,
		Title:    d.Title,
		Discount: d.Discount,
		Country:  d.Country,
		Category: d.Category,
		OwnerID:  d.OwnerID,
		Currency: d.Currency,
		Margin:   d.Margin,
		Status:   d.Status,
	}
}

func (d *DefaultCashDrawerAgreement) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDefaultCashDrawerAgreement starts a default cash drawer agreement in status open.
func NewDefaultCashDrawerAgreement(code string, title string) *DefaultCashDrawerAgreement {
	return &DefaultCashDrawerAgreement{
		Code:     code,
		Title:    title,
		Discount: 0.0,
		Country:  "",
		Category: "",
		OwnerID:  "",
		Currency: "",
		Margin:   0.0,
		Status:   DefaultCashDrawerAgreementStatusOpen,
	}
}

// DefaultCashDrawerAgreementRule is a rule a default cash drawer agreement must pass. Check returns its
// problems, or none.
type DefaultCashDrawerAgreementRule interface {
	Check(item *DefaultCashDrawerAgreement) []string
}

type DefaultCashDrawerAgreementRequiredCategoryRule struct {
	Message string
}

var _ DefaultCashDrawerAgreementRule = (*DefaultCashDrawerAgreementRequiredCategoryRule)(nil)

func (d *DefaultCashDrawerAgreementRequiredCategoryRule) Check(item *DefaultCashDrawerAgreement) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCashDrawerAgreementCodePrefixRule struct {
	Prefix string
}

var _ DefaultCashDrawerAgreementRule = (*DefaultCashDrawerAgreementCodePrefixRule)(nil)

func (d *DefaultCashDrawerAgreementCodePrefixRule) Check(item *DefaultCashDrawerAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultCashDrawerAgreementMarginRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultCashDrawerAgreementRule = (*DefaultCashDrawerAgreementMarginRangeRule)(nil)

func (d *DefaultCashDrawerAgreementMarginRangeRule) Check(item *DefaultCashDrawerAgreement) []string {
	value := item.Margin
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultCashDrawerAgreementCategoryLengthRule struct {
	MaxLength int
}

var _ DefaultCashDrawerAgreementRule = (*DefaultCashDrawerAgreementCategoryLengthRule)(nil)

func (d *DefaultCashDrawerAgreementCategoryLengthRule) Check(item *DefaultCashDrawerAgreement) []string {
	size := len(item.Category)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCashDrawerAgreementRequiredCodeRule struct {
	Message string
}

var _ DefaultCashDrawerAgreementRule = (*DefaultCashDrawerAgreementRequiredCodeRule)(nil)

func (d *DefaultCashDrawerAgreementRequiredCodeRule) Check(item *DefaultCashDrawerAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultCashDrawerAgreementValidator runs every rule of a default cash drawer agreement.
type DefaultCashDrawerAgreementValidator struct {
	Rules []DefaultCashDrawerAgreementRule
}

func (d *DefaultCashDrawerAgreementValidator) Validate(item *DefaultCashDrawerAgreement) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultCashDrawerAgreementValidator) RequireValid(item *DefaultCashDrawerAgreement) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCashDrawerAgreementValidator) ValidateAll(items []*DefaultCashDrawerAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCashDrawerAgreementValidator() *DefaultCashDrawerAgreementValidator {
	return &DefaultCashDrawerAgreementValidator{
		Rules: []DefaultCashDrawerAgreementRule{
			&DefaultCashDrawerAgreementRequiredCategoryRule{
				Message: "default cash drawer agreement needs a value",
			},
			&DefaultCashDrawerAgreementCodePrefixRule{Prefix: "ACM"},
			&DefaultCashDrawerAgreementMarginRangeRule{Min: 8.1, Max: 2770.0},
			&DefaultCashDrawerAgreementCategoryLengthRule{MaxLength: 255},
			&DefaultCashDrawerAgreementRequiredCodeRule{Message: "default cash drawer agreement needs an entry"},
		},
	}
}

// DefaultCashDrawerAgreementFactor is one step of the default cash drawer agreement calculation.
type DefaultCashDrawerAgreementFactor interface {
	Describe() string
	Adjust(item *DefaultCashDrawerAgreement, value float64) float64
}

type TieredDefaultCashDrawerAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultCashDrawerAgreementFactor = (*TieredDefaultCashDrawerAgreementAdjuster)(nil)

func (tdcdaa *TieredDefaultCashDrawerAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdcdaa.Bounds))
}

func (tdcdaa *TieredDefaultCashDrawerAgreementAdjuster) Adjust(item *DefaultCashDrawerAgreement, value float64) float64 {
	for index := range len(tdcdaa.Bounds) {
		if value <= tdcdaa.Bounds[index] && index < len(tdcdaa.Rates) {
			return value * tdcdaa.Rates[index]
		}
	}
	return value
}

type DefaultCashDrawerAgreementMarginOffsetAdjuster struct {
	Weight float64
}

var _ DefaultCashDrawerAgreementFactor = (*DefaultCashDrawerAgreementMarginOffsetAdjuster)(nil)

func (d *DefaultCashDrawerAgreementMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", d.Weight)
}

func (d *DefaultCashDrawerAgreementMarginOffsetAdjuster) Adjust(item *DefaultCashDrawerAgreement, value float64) float64 {
	return value + item.Margin*d.Weight
}

type CapDefaultCashDrawerAgreementAdjuster struct {
	Cap float64
}

var _ DefaultCashDrawerAgreementFactor = (*CapDefaultCashDrawerAgreementAdjuster)(nil)

func (c *CapDefaultCashDrawerAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultCashDrawerAgreementAdjuster) Adjust(item *DefaultCashDrawerAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type CountryDefaultCashDrawerAgreementAdjuster struct {
	Factors map[string]float64
}

var _ DefaultCashDrawerAgreementFactor = (*CountryDefaultCashDrawerAgreementAdjuster)(nil)

func (c *CountryDefaultCashDrawerAgreementAdjuster) Describe() string {
	return "by country"
}

func (c *CountryDefaultCashDrawerAgreementAdjuster) Adjust(item *DefaultCashDrawerAgreement, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DefaultCashDrawerAgreementEngine runs the default cash drawer agreement steps in order and keeps a trace of
// each.
type DefaultCashDrawerAgreementEngine struct {
	Steps   []DefaultCashDrawerAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultCashDrawerAgreementEngine) Price(item *DefaultCashDrawerAgreement) float64 {
	current := item.AdjustedVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultCashDrawerAgreementEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultCashDrawerAgreementEngine) EvaluateAll(items []*DefaultCashDrawerAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultCashDrawerAgreementEngine() *DefaultCashDrawerAgreementEngine {
	return &DefaultCashDrawerAgreementEngine{
		Steps: []DefaultCashDrawerAgreementFactor{
			&TieredDefaultCashDrawerAgreementAdjuster{
				Bounds: []float64{1734.0, 6469.0},
				Rates:  []float64{1.17, 1.0},
			},
			&DefaultCashDrawerAgreementMarginOffsetAdjuster{Weight: 0.7},
			&CapDefaultCashDrawerAgreementAdjuster{Cap: 12781.0},
			&CountryDefaultCashDrawerAgreementAdjuster{
				Factors: map[string]float64{"south": 0.71, "central": 0.73},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 55324.3,
	}
}

// DefaultCashDrawerAgreementView how screens and exports show a default cash drawer agreement.
type DefaultCashDrawerAgreementView struct {
	Code         string
	Title        string
	Discount     string
	Country      string
	CategoryText string
	OwnerID      string
	Currency     string
	Margin       string
	StatusLabel  string
}

func ToDefaultCashDrawerAgreementView(item *DefaultCashDrawerAgreement) *DefaultCashDrawerAgreementView {
	return &DefaultCashDrawerAgreementView{
		Code:         text.Truncate(item.Code, 120),
		Title:        item.Title,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Country:      item.Country,
		CategoryText: item.Category,
		OwnerID:      text.Truncate(item.OwnerID, 80),
		Currency:     item.Currency,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultCashDrawerAgreementViews(items []*DefaultCashDrawerAgreement) []*DefaultCashDrawerAgreementView {
	views := []*DefaultCashDrawerAgreementView{}
	for _, item := range items {
		views = append(views, ToDefaultCashDrawerAgreementView(item))
	}
	return views
}

func SumDefaultCashDrawerAgreementView(view *DefaultCashDrawerAgreementView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedDiscount + parsedMargin, nil
}

func MergeDefaultCashDrawerAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultCashDrawerAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeDefaultCashDrawerAgreement runs the default retry policy against a probe that succeeds late.
func ProbeDefaultCashDrawerAgreement() int {
	policy := retry.DefaultPolicy("default-cash-drawer-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
