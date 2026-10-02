package checkpoint

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftAuditStatus where a uplift audit is in its life cycle.
type UpliftAuditStatus string

const (
	UpliftAuditStatusPlanned    UpliftAuditStatus = "planned"
	UpliftAuditStatusScheduled  UpliftAuditStatus = "scheduled"
	UpliftAuditStatusInProgress UpliftAuditStatus = "in_progress"
	UpliftAuditStatusCompleted  UpliftAuditStatus = "completed"
	UpliftAuditStatusCancelled  UpliftAuditStatus = "cancelled"
)

// UpliftAudit is a uplift audit as the uplift team keeps it.
type UpliftAudit struct {
	Code     string
	Title    string
	PackSize int
	TaxCode  string
	Unit     string
	Limit    int
	Archived bool
	Label    string
	Cost     float64
	Category string
	Status   UpliftAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftAudit) IsTerminal() bool {
	switch u.Status {
	case UpliftAuditStatusCancelled:
		return true
	}
	return false
}

func (u *UpliftAudit) CanMoveTo(next UpliftAuditStatus) bool {
	switch u.Status {
	case UpliftAuditStatusPlanned:
		switch next {
		case UpliftAuditStatusCompleted, UpliftAuditStatusCancelled:
			return true
		}
		return false
	case UpliftAuditStatusScheduled:
		switch next {
		case UpliftAuditStatusCancelled:
			return true
		}
		return false
	case UpliftAuditStatusInProgress:
		switch next {
		case UpliftAuditStatusCancelled:
			return true
		}
		return false
	case UpliftAuditStatusCompleted:
		return next == UpliftAuditStatusCancelled
	}
	return false
}

func (u *UpliftAudit) MoveTo(next UpliftAuditStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift audit %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftAudit) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", u.Code, u.Title)
}

func (u *UpliftAudit) NetValue() float64 {
	return math.Round((u.Cost+float64(u.PackSize))*100) / 100
}

func (u *UpliftAudit) Copy() *UpliftAudit {
	return &UpliftAudit{
		Code:     u.Code,
		Title:    u.Title,
		PackSize: u.PackSize,
		TaxCode:  u.TaxCode,
		Unit:     u.Unit,
		Limit:    u.Limit,
		Archived: u.Archived,
		Label:    u.Label,
		Cost:     u.Cost,
		Category: u.Category,
		Status:   u.Status,
	}
}

func (u *UpliftAudit) GroupKey() string {
	return text.Normalize(u.Unit)
}

// NewUpliftAudit starts a uplift audit in status planned.
func NewUpliftAudit(code string, title string) *UpliftAudit {
	return &UpliftAudit{
		Code:     code,
		Title:    title,
		PackSize: 0,
		TaxCode:  "",
		Unit:     "",
		Limit:    0,
		Archived: false,
		Label:    "",
		Cost:     0.0,
		Category: "",
		Status:   UpliftAuditStatusPlanned,
	}
}

// UpliftAuditRule is a rule a uplift audit must pass. Check returns its problems, or none.
type UpliftAuditRule interface {
	Check(item *UpliftAudit) []string
}

type UpliftAuditCostRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftAuditRule = (*UpliftAuditCostRangeRule)(nil)

func (u *UpliftAuditCostRangeRule) Check(item *UpliftAudit) []string {
	value := item.Cost
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftAuditTaxCodeLengthRule struct {
	MaxLength int
}

var _ UpliftAuditRule = (*UpliftAuditTaxCodeLengthRule)(nil)

func (u *UpliftAuditTaxCodeLengthRule) Check(item *UpliftAudit) []string {
	size := len(item.TaxCode)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftAuditArchivedGuardRule struct {
	Limit int
}

var _ UpliftAuditRule = (*UpliftAuditArchivedGuardRule)(nil)

func (u *UpliftAuditArchivedGuardRule) Check(item *UpliftAudit) []string {
	if item.Archived && item.PackSize > u.Limit {
		return []string{fmt.Sprintf("pack size %v exceeds %v while archived", item.PackSize, u.Limit)}
	}
	return []string{}
}

// UpliftAuditValidator runs every rule of a uplift audit.
type UpliftAuditValidator struct {
	Rules []UpliftAuditRule
}

func (u *UpliftAuditValidator) Validate(item *UpliftAudit) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftAuditValidator) RequireValid(item *UpliftAudit) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftAuditValidator) ValidateAll(items []*UpliftAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftAuditValidator() *UpliftAuditValidator {
	return &UpliftAuditValidator{
		Rules: []UpliftAuditRule{
			&UpliftAuditCostRangeRule{Min: 5.0, Max: 2081.9},
			&UpliftAuditTaxCodeLengthRule{MaxLength: 64},
			&UpliftAuditArchivedGuardRule{Limit: 64},
		},
	}
}

// UpliftAuditAdjuster is one step of the uplift audit calculation.
type UpliftAuditAdjuster interface {
	Describe() string
	Adjust(item *UpliftAudit, value float64) float64
}

type RoundingUpliftAuditAdjuster struct {
	Step float64
}

var _ UpliftAuditAdjuster = (*RoundingUpliftAuditAdjuster)(nil)

func (r *RoundingUpliftAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftAuditAdjuster) Adjust(item *UpliftAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UpliftAuditPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ UpliftAuditAdjuster = (*UpliftAuditPackSizeOffsetAdjuster)(nil)

func (u *UpliftAuditPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", u.Weight)
}

func (u *UpliftAuditPackSizeOffsetAdjuster) Adjust(item *UpliftAudit, value float64) float64 {
	return value + float64(item.PackSize)*u.Weight
}

type UnitUpliftAuditAdjuster struct {
	Factors map[string]float64
}

var _ UpliftAuditAdjuster = (*UnitUpliftAuditAdjuster)(nil)

func (u *UnitUpliftAuditAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitUpliftAuditAdjuster) Adjust(item *UpliftAudit, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredUpliftAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftAuditAdjuster = (*TieredUpliftAuditAdjuster)(nil)

func (tuaa *TieredUpliftAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuaa.Bounds))
}

func (tuaa *TieredUpliftAuditAdjuster) Adjust(item *UpliftAudit, value float64) float64 {
	for index := range len(tuaa.Bounds) {
		if value <= tuaa.Bounds[index] && index < len(tuaa.Rates) {
			return value * tuaa.Rates[index]
		}
	}
	return value
}

type CapUpliftAuditAdjuster struct {
	Cap float64
}

var _ UpliftAuditAdjuster = (*CapUpliftAuditAdjuster)(nil)

func (c *CapUpliftAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftAuditAdjuster) Adjust(item *UpliftAudit, value float64) float64 {
	return min(value, c.Cap)
}

// UpliftAuditEngine runs the uplift audit steps in order and keeps a trace of each.
type UpliftAuditEngine struct {
	Steps   []UpliftAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftAuditEngine) Evaluate(item *UpliftAudit) float64 {
	current := item.NetValue()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftAuditEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftAuditEngine) EvaluateAll(items []*UpliftAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Evaluate(item)
	}
	return results
}

func DefaultUpliftAuditEngine() *UpliftAuditEngine {
	return &UpliftAuditEngine{
		Steps: []UpliftAuditAdjuster{
			&RoundingUpliftAuditAdjuster{Step: 0.5},
			&UpliftAuditPackSizeOffsetAdjuster{Weight: 1.41},
			&UnitUpliftAuditAdjuster{Factors: map[string]float64{"south": 0.86, "east": 0.74}},
			&TieredUpliftAuditAdjuster{
				Bounds: []float64{5312.0, 5374.0, 7687.0, 9823.0},
				Rates:  []float64{1.03, 0.86, 1.13, 1.01},
			},
			&CapUpliftAuditAdjuster{Cap: 7890.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 83519.9,
	}
}

// UpliftAuditView how screens and exports show a uplift audit.
type UpliftAuditView struct {
	CodeText     string
	Title        string
	PackSizeText string
	TaxCode      string
	Unit         string
	Limit        string
	ArchivedText string
	LabelText    string
	CostText     string
	CategoryText string
	StatusLabel  string
}

func ToUpliftAuditView(item *UpliftAudit) *UpliftAuditView {
	return &UpliftAuditView{
		CodeText:     item.Code,
		Title:        item.Title,
		PackSizeText: strconv.Itoa(item.PackSize),
		TaxCode:      text.Truncate(item.TaxCode, 40),
		Unit:         item.Unit,
		Limit:        strconv.Itoa(item.Limit),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		LabelText:    text.Truncate(item.Label, 80),
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		CategoryText: item.Category,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftAuditViews(items []*UpliftAudit) []*UpliftAuditView {
	views := []*UpliftAuditView{}
	for _, item := range items {
		views = append(views, ToUpliftAuditView(item))
	}
	return views
}

func SumUpliftAuditView(view *UpliftAuditView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedLimit) + parsedCost, nil
}

func UpliftAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyUpliftAudit names the band a uplift audit score falls in.
func ClassifyUpliftAudit(score float64) string {
	if score < 51.9 {
		return "ok"
	}
	if score < 64.8 {
		return "watch"
	}
	return "minimal"
}
