package group

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandVarianceStatus where a demand variance is in its life cycle.
type DemandVarianceStatus string

const (
	DemandVarianceStatusCreated   DemandVarianceStatus = "created"
	DemandVarianceStatusValidated DemandVarianceStatus = "validated"
	DemandVarianceStatusPublished DemandVarianceStatus = "published"
	DemandVarianceStatusRetired   DemandVarianceStatus = "retired"
)

// DemandVariance is the record of a demand variance and its current status.
type DemandVariance struct {
	Code         string
	Name         string
	CreatedAt    int
	Channel      string
	Timezone     string
	Aisle        string
	LeadTimeDays int
	Score        float64
	Quantity     int
	Country      string
	VendorID     string
	Status       DemandVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandVariance) IsTerminal() bool {
	switch d.Status {
	case DemandVarianceStatusRetired:
		return true
	}
	return false
}

func (d *DemandVariance) CanMoveTo(next DemandVarianceStatus) bool {
	switch d.Status {
	case DemandVarianceStatusCreated:
		return next == DemandVarianceStatusValidated
	case DemandVarianceStatusValidated:
		switch next {
		case DemandVarianceStatusPublished:
			return true
		}
		return false
	case DemandVarianceStatusPublished:
		switch next {
		case DemandVarianceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DemandVariance) MoveTo(next DemandVarianceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand variance %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DemandVariance) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DemandVariance) EffectiveValue() float64 {
	return math.Round((float64(d.LeadTimeDays)-float64(d.CreatedAt))*100) / 100
}

func (d *DemandVariance) Copy() *DemandVariance {
	return &DemandVariance{
		Code:         d.Code,
		Name:         d.Name,
		CreatedAt:    d.CreatedAt,
		Channel:      d.Channel,
		Timezone:     d.Timezone,
		Aisle:        d.Aisle,
		LeadTimeDays: d.LeadTimeDays,
		Score:        d.Score,
		Quantity:     d.Quantity,
		Country:      d.Country,
		VendorID:     d.VendorID,
		Status:       d.Status,
	}
}

func (d *DemandVariance) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDemandVariance starts a demand variance in status created.
func NewDemandVariance(code string, name string) *DemandVariance {
	return &DemandVariance{
		Code:         code,
		Name:         name,
		CreatedAt:    0,
		Channel:      "",
		Timezone:     "",
		Aisle:        "",
		LeadTimeDays: 0,
		Score:        0.0,
		Quantity:     0,
		Country:      "",
		VendorID:     "",
		Status:       DemandVarianceStatusCreated,
	}
}

// DemandVarianceRule is a rule a demand variance must pass. Check returns its problems, or none.
type DemandVarianceRule interface {
	Check(item *DemandVariance) []string
}

type DemandVarianceNameLengthRule struct {
	MaxLength int
}

var _ DemandVarianceRule = (*DemandVarianceNameLengthRule)(nil)

func (d *DemandVarianceNameLengthRule) Check(item *DemandVariance) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandVarianceRequiredCodeRule struct {
	Message string
}

var _ DemandVarianceRule = (*DemandVarianceRequiredCodeRule)(nil)

func (d *DemandVarianceRequiredCodeRule) Check(item *DemandVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandVarianceCodeLengthRule struct {
	MaxLength int
}

var _ DemandVarianceRule = (*DemandVarianceCodeLengthRule)(nil)

func (d *DemandVarianceCodeLengthRule) Check(item *DemandVariance) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DemandVarianceValidator runs every rule of a demand variance.
type DemandVarianceValidator struct {
	Rules []DemandVarianceRule
}

func (d *DemandVarianceValidator) Validate(item *DemandVariance) []string {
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

func (d *DemandVarianceValidator) RequireValid(item *DemandVariance) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandVarianceValidator) ValidateAll(items []*DemandVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandVarianceValidator() *DemandVarianceValidator {
	return &DemandVarianceValidator{
		Rules: []DemandVarianceRule{
			&DemandVarianceNameLengthRule{MaxLength: 64},
			&DemandVarianceRequiredCodeRule{Message: "demand variance needs an entry"},
			&DemandVarianceCodeLengthRule{MaxLength: 255},
		},
	}
}

// DemandVarianceFactor is one step of the demand variance calculation.
type DemandVarianceFactor interface {
	Describe() string
	Adjust(item *DemandVariance, value float64) float64
}

type PercentDemandVarianceAdjuster struct {
	Percent float64
}

var _ DemandVarianceFactor = (*PercentDemandVarianceAdjuster)(nil)

func (p *PercentDemandVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandVarianceAdjuster) Adjust(item *DemandVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDemandVarianceAdjuster struct {
	Cap float64
}

var _ DemandVarianceFactor = (*CapDemandVarianceAdjuster)(nil)

func (c *CapDemandVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandVarianceAdjuster) Adjust(item *DemandVariance, value float64) float64 {
	return min(value, c.Cap)
}

type DemandVarianceCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ DemandVarianceFactor = (*DemandVarianceCreatedAtOffsetAdjuster)(nil)

func (d *DemandVarianceCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", d.Weight)
}

func (d *DemandVarianceCreatedAtOffsetAdjuster) Adjust(item *DemandVariance, value float64) float64 {
	return value + float64(item.CreatedAt)*d.Weight
}

type MinimumDemandVarianceAdjuster struct {
	Minimum float64
}

var _ DemandVarianceFactor = (*MinimumDemandVarianceAdjuster)(nil)

func (m *MinimumDemandVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandVarianceAdjuster) Adjust(item *DemandVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DemandVarianceEngine runs the demand variance steps in order and keeps a trace of each.
type DemandVarianceEngine struct {
	Steps   []DemandVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandVarianceEngine) Price(item *DemandVariance) float64 {
	current := item.EffectiveValue()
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

func (d *DemandVarianceEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandVarianceEngine) EvaluateAll(items []*DemandVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandVarianceEngine() *DemandVarianceEngine {
	return &DemandVarianceEngine{
		Steps: []DemandVarianceFactor{
			&PercentDemandVarianceAdjuster{Percent: 22.0},
			&CapDemandVarianceAdjuster{Cap: 15957.0},
			&DemandVarianceCreatedAtOffsetAdjuster{Weight: 1.37},
			&MinimumDemandVarianceAdjuster{Minimum: 11.7},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 93688.2,
	}
}

// DemandVarianceView how screens and exports show a demand variance.
type DemandVarianceView struct {
	CodeText      string
	NameText      string
	CreatedAtText string
	ChannelText   string
	TimezoneText  string
	Aisle         string
	LeadTimeDays  string
	Score         string
	Quantity      string
	Country       string
	VendorIDText  string
	StatusLabel   string
}

func ToDemandVarianceView(item *DemandVariance) *DemandVarianceView {
	return &DemandVarianceView{
		CodeText:      item.Code,
		NameText:      item.Name,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		ChannelText:   item.Channel,
		TimezoneText:  text.Truncate(item.Timezone, 120),
		Aisle:         item.Aisle,
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		Quantity:      strconv.Itoa(item.Quantity),
		Country:       item.Country,
		VendorIDText:  item.VendorID,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDemandVarianceViews(items []*DemandVariance) []*DemandVarianceView {
	views := []*DemandVarianceView{}
	for _, item := range items {
		views = append(views, ToDemandVarianceView(item))
	}
	return views
}

func SumDemandVarianceView(view *DemandVarianceView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedLeadTimeDays) + parsedScore, nil
}

// ClassifyDemandVariance names the band a demand variance score falls in.
func ClassifyDemandVariance(score float64) string {
	if score < 20.1 {
		return "medium"
	}
	if score < 28.9 {
		return "minimal"
	}
	if score < 65.2 {
		return "critical"
	}
	if score < 98.3 {
		return "ok"
	}
	return "low"
}

func DemandVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeDemandVarianceCode puts a demand variance code in its canonical DV- form.
func NormalizeDemandVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DV-") {
		return clean
	}
	return fmt.Sprintf("DV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DemandVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
