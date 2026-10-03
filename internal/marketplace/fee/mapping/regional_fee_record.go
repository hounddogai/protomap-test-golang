package mapping

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalFeeRecordStatus where a regional fee record is in its life cycle.
type RegionalFeeRecordStatus string

const (
	RegionalFeeRecordStatusDraft     RegionalFeeRecordStatus = "draft"
	RegionalFeeRecordStatusPending   RegionalFeeRecordStatus = "pending"
	RegionalFeeRecordStatusActive    RegionalFeeRecordStatus = "active"
	RegionalFeeRecordStatusSuspended RegionalFeeRecordStatus = "suspended"
	RegionalFeeRecordStatusClosed    RegionalFeeRecordStatus = "closed"
)

// RegionalFeeRecord is a regional fee record as the fee team keeps it.
type RegionalFeeRecord struct {
	Code       string
	Title      string
	Timezone   string
	MarginRate float64
	Discount   float64
	Maximum    float64
	Amount     float64
	SKU        string
	Retries    int
	PackSize   int
	Status     RegionalFeeRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalFeeRecord) IsTerminal() bool {
	switch r.Status {
	case RegionalFeeRecordStatusClosed:
		return true
	}
	return false
}

func (r *RegionalFeeRecord) CanMoveTo(next RegionalFeeRecordStatus) bool {
	switch r.Status {
	case RegionalFeeRecordStatusDraft:
		return next == RegionalFeeRecordStatusPending || next == RegionalFeeRecordStatusActive
	case RegionalFeeRecordStatusPending:
		return next == RegionalFeeRecordStatusClosed
	case RegionalFeeRecordStatusActive:
		return next == RegionalFeeRecordStatusSuspended || next == RegionalFeeRecordStatusClosed
	case RegionalFeeRecordStatusSuspended:
		switch next {
		case RegionalFeeRecordStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalFeeRecord) MoveTo(next RegionalFeeRecordStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional fee record %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalFeeRecord) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RegionalFeeRecord) EffectiveTotal() float64 {
	return math.Round((r.MarginRate-float64(r.Retries))*100) / 100
}

func (r *RegionalFeeRecord) Copy() *RegionalFeeRecord {
	return &RegionalFeeRecord{
		Code:       r.Code,
		Title:      r.Title,
		Timezone:   r.Timezone,
		MarginRate: r.MarginRate,
		Discount:   r.Discount,
		Maximum:    r.Maximum,
		Amount:     r.Amount,
		SKU:        r.SKU,
		Retries:    r.Retries,
		PackSize:   r.PackSize,
		Status:     r.Status,
	}
}

func (r *RegionalFeeRecord) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRegionalFeeRecord starts a regional fee record in status draft.
func NewRegionalFeeRecord(code string, title string) *RegionalFeeRecord {
	return &RegionalFeeRecord{
		Code:       code,
		Title:      title,
		Timezone:   "",
		MarginRate: 0.0,
		Discount:   0.0,
		Maximum:    0.0,
		Amount:     0.0,
		SKU:        "",
		Retries:    0,
		PackSize:   0,
		Status:     RegionalFeeRecordStatusDraft,
	}
}

// RegionalFeeRecordRule is a rule a regional fee record must pass. Check returns its problems, or none.
type RegionalFeeRecordRule interface {
	Check(item *RegionalFeeRecord) []string
}

type RegionalFeeRecordMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalFeeRecordRule = (*RegionalFeeRecordMaximumRangeRule)(nil)

func (r *RegionalFeeRecordMaximumRangeRule) Check(item *RegionalFeeRecord) []string {
	value := item.Maximum
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalFeeRecordRequiredSKURule struct {
	Message string
}

var _ RegionalFeeRecordRule = (*RegionalFeeRecordRequiredSKURule)(nil)

func (r *RegionalFeeRecordRequiredSKURule) Check(item *RegionalFeeRecord) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalFeeRecordDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalFeeRecordRule = (*RegionalFeeRecordDiscountRangeRule)(nil)

func (r *RegionalFeeRecordDiscountRangeRule) Check(item *RegionalFeeRecord) []string {
	value := item.Discount
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalFeeRecordTimezoneLengthRule struct {
	MaxLength int
}

var _ RegionalFeeRecordRule = (*RegionalFeeRecordTimezoneLengthRule)(nil)

func (r *RegionalFeeRecordTimezoneLengthRule) Check(item *RegionalFeeRecord) []string {
	size := len(item.Timezone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalFeeRecordRequiredCodeRule struct {
	Message string
}

var _ RegionalFeeRecordRule = (*RegionalFeeRecordRequiredCodeRule)(nil)

func (r *RegionalFeeRecordRequiredCodeRule) Check(item *RegionalFeeRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalFeeRecordMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalFeeRecordRule = (*RegionalFeeRecordMarginRateRangeRule)(nil)

func (r *RegionalFeeRecordMarginRateRangeRule) Check(item *RegionalFeeRecord) []string {
	value := item.MarginRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalFeeRecordValidator runs every rule of a regional fee record.
type RegionalFeeRecordValidator struct {
	Rules []RegionalFeeRecordRule
}

func (r *RegionalFeeRecordValidator) Validate(item *RegionalFeeRecord) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalFeeRecordValidator) RequireValid(item *RegionalFeeRecord) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalFeeRecordValidator) ValidateAll(items []*RegionalFeeRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalFeeRecordValidator() *RegionalFeeRecordValidator {
	return &RegionalFeeRecordValidator{
		Rules: []RegionalFeeRecordRule{
			&RegionalFeeRecordMaximumRangeRule{Min: 1.8, Max: 4774.4},
			&RegionalFeeRecordRequiredSKURule{Message: "regional fee record needs an entry"},
			&RegionalFeeRecordDiscountRangeRule{Min: 9.6, Max: 4240.8},
			&RegionalFeeRecordTimezoneLengthRule{MaxLength: 3600},
			&RegionalFeeRecordRequiredCodeRule{Message: "regional fee record needs a value"},
			&RegionalFeeRecordMarginRateRangeRule{Min: 8.3, Max: 3425.2},
		},
	}
}

// RegionalFeeRecordView how screens and exports show a regional fee record.
type RegionalFeeRecordView struct {
	Code           string
	Title          string
	TimezoneText   string
	MarginRateText string
	DiscountText   string
	Maximum        string
	Amount         string
	SKU            string
	Retries        string
	PackSize       string
	StatusLabel    string
}

func ToRegionalFeeRecordView(item *RegionalFeeRecord) *RegionalFeeRecordView {
	return &RegionalFeeRecordView{
		Code:           item.Code,
		Title:          item.Title,
		TimezoneText:   item.Timezone,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		DiscountText:   strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Maximum:        strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		SKU:            item.SKU,
		Retries:        strconv.Itoa(item.Retries),
		PackSize:       strconv.Itoa(item.PackSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalFeeRecordViews(items []*RegionalFeeRecord) []*RegionalFeeRecordView {
	views := []*RegionalFeeRecordView{}
	for _, item := range items {
		views = append(views, ToRegionalFeeRecordView(item))
	}
	return views
}

func SumRegionalFeeRecordView(view *RegionalFeeRecordView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMarginRate + parsedDiscount + parsedMaximum, nil
}

// ProbeRegionalFeeRecord runs the default retry policy against a probe that succeeds late.
func ProbeRegionalFeeRecord() int {
	policy := retry.DefaultPolicy("regional-fee-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyRegionalFeeRecord names the band a regional fee record score falls in.
func ClassifyRegionalFeeRecord(score float64) string {
	if score < 19.8 {
		return "minimal"
	}
	if score < 35.8 {
		return "low"
	}
	return "watch"
}

// NormalizeRegionalFeeRecordCode puts a regional fee record code in its canonical RFR- form.
func NormalizeRegionalFeeRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RFR-") {
		return clean
	}
	return fmt.Sprintf("RFR-%v", strings.ReplaceAll(clean, " ", "-"))
}
