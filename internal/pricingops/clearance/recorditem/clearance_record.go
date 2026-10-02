// Package recorditem holds the clearance record records of pricingops's clearance work, and the rules,
// stores, and calculations around them.
package recorditem

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceRecordStatus where a clearance record is in its life cycle.
type ClearanceRecordStatus string

const (
	ClearanceRecordStatusProposed  ClearanceRecordStatus = "proposed"
	ClearanceRecordStatusApproved  ClearanceRecordStatus = "approved"
	ClearanceRecordStatusRejected  ClearanceRecordStatus = "rejected"
	ClearanceRecordStatusWithdrawn ClearanceRecordStatus = "withdrawn"
)

// ClearanceRecord is one clearance record, with what the planners need to act on it.
type ClearanceRecord struct {
	Code      string
	Title     string
	Priority  int
	Minimum   float64
	PromoCode string
	Status    ClearanceRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceRecord) IsTerminal() bool {
	switch c.Status {
	case ClearanceRecordStatusWithdrawn:
		return true
	}
	return false
}

func (c *ClearanceRecord) CanMoveTo(next ClearanceRecordStatus) bool {
	switch c.Status {
	case ClearanceRecordStatusProposed:
		switch next {
		case ClearanceRecordStatusRejected, ClearanceRecordStatusWithdrawn:
			return true
		}
		return false
	case ClearanceRecordStatusApproved:
		switch next {
		case ClearanceRecordStatusWithdrawn:
			return true
		}
		return false
	case ClearanceRecordStatusRejected:
		return next == ClearanceRecordStatusWithdrawn
	}
	return false
}

func (c *ClearanceRecord) MoveTo(next ClearanceRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceRecord) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *ClearanceRecord) ProjectedValue() float64 {
	return math.Round((float64(c.Priority)+c.Minimum)*100) / 100
}

func (c *ClearanceRecord) Copy() *ClearanceRecord {
	return &ClearanceRecord{
		Code:      c.Code,
		Title:     c.Title,
		Priority:  c.Priority,
		Minimum:   c.Minimum,
		PromoCode: c.PromoCode,
		Status:    c.Status,
	}
}

func (c *ClearanceRecord) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClearanceRecord starts a clearance record in status proposed.
func NewClearanceRecord(code string, title string) *ClearanceRecord {
	return &ClearanceRecord{
		Code:      code,
		Title:     title,
		Priority:  0,
		Minimum:   0.0,
		PromoCode: "",
		Status:    ClearanceRecordStatusProposed,
	}
}

// ClearanceRecordRule is a rule a clearance record must pass. Check returns its problems, or none.
type ClearanceRecordRule interface {
	Check(item *ClearanceRecord) []string
}

type ClearanceRecordRequiredPromoCodeRule struct {
	Message string
}

var _ ClearanceRecordRule = (*ClearanceRecordRequiredPromoCodeRule)(nil)

func (c *ClearanceRecordRequiredPromoCodeRule) Check(item *ClearanceRecord) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceRecordPromoCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceRecordRule = (*ClearanceRecordPromoCodeLengthRule)(nil)

func (c *ClearanceRecordPromoCodeLengthRule) Check(item *ClearanceRecord) []string {
	size := len(item.PromoCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceRecordMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ClearanceRecordRule = (*ClearanceRecordMinimumRangeRule)(nil)

func (c *ClearanceRecordMinimumRangeRule) Check(item *ClearanceRecord) []string {
	value := item.Minimum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceRecordTitleLengthRule struct {
	MaxLength int
}

var _ ClearanceRecordRule = (*ClearanceRecordTitleLengthRule)(nil)

func (c *ClearanceRecordTitleLengthRule) Check(item *ClearanceRecord) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceRecordAllowedTitleRule struct {
	Allowed []string
}

var _ ClearanceRecordRule = (*ClearanceRecordAllowedTitleRule)(nil)

func (c *ClearanceRecordAllowedTitleRule) Check(item *ClearanceRecord) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is below minimum", item.Title)}
	}
	return []string{}
}

type ClearanceRecordCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceRecordRule = (*ClearanceRecordCodeLengthRule)(nil)

func (c *ClearanceRecordCodeLengthRule) Check(item *ClearanceRecord) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceRecordValidator runs every rule of a clearance record.
type ClearanceRecordValidator struct {
	Rules []ClearanceRecordRule
}

func (c *ClearanceRecordValidator) Validate(item *ClearanceRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClearanceRecordValidator) RequireValid(item *ClearanceRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceRecordValidator) ValidateAll(items []*ClearanceRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceRecordValidator() *ClearanceRecordValidator {
	return &ClearanceRecordValidator{
		Rules: []ClearanceRecordRule{
			&ClearanceRecordRequiredPromoCodeRule{Message: "clearance record needs a value"},
			&ClearanceRecordPromoCodeLengthRule{MaxLength: 3600},
			&ClearanceRecordMinimumRangeRule{Min: 1.6, Max: 3335.3},
			&ClearanceRecordTitleLengthRule{MaxLength: 32},
			&ClearanceRecordAllowedTitleRule{Allowed: []string{"lenient", "regional"}},
			&ClearanceRecordCodeLengthRule{MaxLength: 255},
		},
	}
}

// ClearanceRecordFactor is one step of the clearance record calculation.
type ClearanceRecordFactor interface {
	Describe() string
	Adjust(item *ClearanceRecord, value float64) float64
}

type TieredClearanceRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceRecordFactor = (*TieredClearanceRecordAdjuster)(nil)

func (tcra *TieredClearanceRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcra.Bounds))
}

func (tcra *TieredClearanceRecordAdjuster) Adjust(item *ClearanceRecord, value float64) float64 {
	for index := range len(tcra.Bounds) {
		if value <= tcra.Bounds[index] && index < len(tcra.Rates) {
			return value * tcra.Rates[index]
		}
	}
	return value
}

type ClearanceRecordPriorityOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceRecordFactor = (*ClearanceRecordPriorityOffsetAdjuster)(nil)

func (c *ClearanceRecordPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", c.Weight)
}

func (c *ClearanceRecordPriorityOffsetAdjuster) Adjust(item *ClearanceRecord, value float64) float64 {
	return value + float64(item.Priority)*c.Weight
}

type RoundingClearanceRecordAdjuster struct {
	Step float64
}

var _ ClearanceRecordFactor = (*RoundingClearanceRecordAdjuster)(nil)

func (r *RoundingClearanceRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceRecordAdjuster) Adjust(item *ClearanceRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentClearanceRecordAdjuster struct {
	Percent float64
}

var _ ClearanceRecordFactor = (*PercentClearanceRecordAdjuster)(nil)

func (p *PercentClearanceRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceRecordAdjuster) Adjust(item *ClearanceRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ClearanceRecordEngine runs the clearance record steps in order and keeps a trace of each.
type ClearanceRecordEngine struct {
	Steps   []ClearanceRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceRecordEngine) Evaluate(item *ClearanceRecord) float64 {
	current := item.ProjectedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceRecordEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceRecordEngine) EvaluateAll(items []*ClearanceRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultClearanceRecordEngine() *ClearanceRecordEngine {
	return &ClearanceRecordEngine{
		Steps: []ClearanceRecordFactor{
			&TieredClearanceRecordAdjuster{
				Bounds: []float64{1723.0, 5566.0, 8939.0, 9684.0},
				Rates:  []float64{0.84, 0.82, 1.14, 1.14},
			},
			&ClearanceRecordPriorityOffsetAdjuster{Weight: 0.55},
			&RoundingClearanceRecordAdjuster{Step: 0.5},
			&PercentClearanceRecordAdjuster{Percent: 4.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 43923.8,
	}
}

// ClearanceRecordView how screens and exports show a clearance record.
type ClearanceRecordView struct {
	CodeText     string
	Title        string
	PriorityText string
	Minimum      string
	PromoCode    string
	StatusLabel  string
}

func ToClearanceRecordView(item *ClearanceRecord) *ClearanceRecordView {
	return &ClearanceRecordView{
		CodeText:     text.Truncate(item.Code, 64),
		Title:        item.Title,
		PriorityText: strconv.Itoa(item.Priority),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		PromoCode:    item.PromoCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceRecordViews(items []*ClearanceRecord) []*ClearanceRecordView {
	views := []*ClearanceRecordView{}
	for _, item := range items {
		views = append(views, ToClearanceRecordView(item))
	}
	return views
}

func SumClearanceRecordView(view *ClearanceRecordView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedPriority) + parsedMinimum, nil
}

// ClearanceRecordReport totals of clearance records by title.
type ClearanceRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceRecordReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClearanceRecordReport(title string, items []*ClearanceRecord, clockValue clock.Clock) *ClearanceRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &ClearanceRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeClearanceRecord runs the default retry policy against a probe that succeeds late.
func ProbeClearanceRecord() int {
	policy := retry.DefaultPolicy("clearance-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ClearanceRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeClearanceRecordCode puts a clearance record code in its canonical CR- form.
func NormalizeClearanceRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}
