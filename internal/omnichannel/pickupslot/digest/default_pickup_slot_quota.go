package digest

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

// DefaultPickupSlotQuotaStatus where a default pickup slot quota is in its life cycle.
type DefaultPickupSlotQuotaStatus string

const (
	DefaultPickupSlotQuotaStatusCreated   DefaultPickupSlotQuotaStatus = "created"
	DefaultPickupSlotQuotaStatusValidated DefaultPickupSlotQuotaStatus = "validated"
	DefaultPickupSlotQuotaStatusPublished DefaultPickupSlotQuotaStatus = "published"
	DefaultPickupSlotQuotaStatusRetired   DefaultPickupSlotQuotaStatus = "retired"
)

// DefaultPickupSlotQuota is one default pickup slot quota, with what the planners need to act on it.
type DefaultPickupSlotQuota struct {
	Code       string
	Label      string
	Summary    string
	Rate       float64
	FloorValue float64
	TaxCode    string
	Visible    bool
	Category   string
	Priority   int
	Status     DefaultPickupSlotQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPickupSlotQuota) IsTerminal() bool {
	switch d.Status {
	case DefaultPickupSlotQuotaStatusRetired:
		return true
	}
	return false
}

func (d *DefaultPickupSlotQuota) CanMoveTo(next DefaultPickupSlotQuotaStatus) bool {
	switch d.Status {
	case DefaultPickupSlotQuotaStatusCreated:
		switch next {
		case DefaultPickupSlotQuotaStatusValidated:
			return true
		}
		return false
	case DefaultPickupSlotQuotaStatusValidated:
		return next == DefaultPickupSlotQuotaStatusPublished || next == DefaultPickupSlotQuotaStatusRetired
	case DefaultPickupSlotQuotaStatusPublished:
		return next == DefaultPickupSlotQuotaStatusRetired
	}
	return false
}

func (d *DefaultPickupSlotQuota) MoveTo(next DefaultPickupSlotQuotaStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default pickup slot quota %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultPickupSlotQuota) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default pickup slot quota", d.Code)
}

func (d *DefaultPickupSlotQuota) AdjustedLoad() float64 {
	return math.Round(d.FloorValue*float64(d.Priority)*100) / 100
}

func (d *DefaultPickupSlotQuota) Copy() *DefaultPickupSlotQuota {
	return &DefaultPickupSlotQuota{
		Code:       d.Code,
		Label:      d.Label,
		Summary:    d.Summary,
		Rate:       d.Rate,
		FloorValue: d.FloorValue,
		TaxCode:    d.TaxCode,
		Visible:    d.Visible,
		Category:   d.Category,
		Priority:   d.Priority,
		Status:     d.Status,
	}
}

func (d *DefaultPickupSlotQuota) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDefaultPickupSlotQuota starts a default pickup slot quota in status created.
func NewDefaultPickupSlotQuota(code string, label string) *DefaultPickupSlotQuota {
	return &DefaultPickupSlotQuota{
		Code:       code,
		Label:      label,
		Summary:    "",
		Rate:       0.0,
		FloorValue: 0.0,
		TaxCode:    "",
		Visible:    false,
		Category:   "",
		Priority:   0,
		Status:     DefaultPickupSlotQuotaStatusCreated,
	}
}

// DefaultPickupSlotQuotaRule is a rule a default pickup slot quota must pass. Check returns its problems, or
// none.
type DefaultPickupSlotQuotaRule interface {
	Check(item *DefaultPickupSlotQuota) []string
}

type DefaultPickupSlotQuotaRequiredCodeRule struct {
	Message string
}

var _ DefaultPickupSlotQuotaRule = (*DefaultPickupSlotQuotaRequiredCodeRule)(nil)

func (d *DefaultPickupSlotQuotaRequiredCodeRule) Check(item *DefaultPickupSlotQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPickupSlotQuotaRequiredSummaryRule struct {
	Message string
}

var _ DefaultPickupSlotQuotaRule = (*DefaultPickupSlotQuotaRequiredSummaryRule)(nil)

func (d *DefaultPickupSlotQuotaRequiredSummaryRule) Check(item *DefaultPickupSlotQuota) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPickupSlotQuotaPriorityRangeRule struct {
	Min int
	Max int
}

var _ DefaultPickupSlotQuotaRule = (*DefaultPickupSlotQuotaPriorityRangeRule)(nil)

func (d *DefaultPickupSlotQuotaPriorityRangeRule) Check(item *DefaultPickupSlotQuota) []string {
	value := item.Priority
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultPickupSlotQuotaTaxCodeLengthRule struct {
	MaxLength int
}

var _ DefaultPickupSlotQuotaRule = (*DefaultPickupSlotQuotaTaxCodeLengthRule)(nil)

func (d *DefaultPickupSlotQuotaTaxCodeLengthRule) Check(item *DefaultPickupSlotQuota) []string {
	size := len(item.TaxCode)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultPickupSlotQuotaValidator runs every rule of a default pickup slot quota.
type DefaultPickupSlotQuotaValidator struct {
	Rules []DefaultPickupSlotQuotaRule
}

func (d *DefaultPickupSlotQuotaValidator) Validate(item *DefaultPickupSlotQuota) []string {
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

func (d *DefaultPickupSlotQuotaValidator) RequireValid(item *DefaultPickupSlotQuota) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPickupSlotQuotaValidator) ValidateAll(items []*DefaultPickupSlotQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPickupSlotQuotaValidator() *DefaultPickupSlotQuotaValidator {
	return &DefaultPickupSlotQuotaValidator{
		Rules: []DefaultPickupSlotQuotaRule{
			&DefaultPickupSlotQuotaRequiredCodeRule{Message: "default pickup slot quota needs an entry"},
			&DefaultPickupSlotQuotaRequiredSummaryRule{Message: "default pickup slot quota needs a value"},
			&DefaultPickupSlotQuotaPriorityRangeRule{Min: 16, Max: 3600},
			&DefaultPickupSlotQuotaTaxCodeLengthRule{MaxLength: 64},
		},
	}
}

// DefaultPickupSlotQuotaModifier is one step of the default pickup slot quota calculation.
type DefaultPickupSlotQuotaModifier interface {
	Describe() string
	Adjust(item *DefaultPickupSlotQuota, value float64) float64
}

type CategoryDefaultPickupSlotQuotaAdjuster struct {
	Factors map[string]float64
}

var _ DefaultPickupSlotQuotaModifier = (*CategoryDefaultPickupSlotQuotaAdjuster)(nil)

func (c *CategoryDefaultPickupSlotQuotaAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryDefaultPickupSlotQuotaAdjuster) Adjust(item *DefaultPickupSlotQuota, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentDefaultPickupSlotQuotaAdjuster struct {
	Percent float64
}

var _ DefaultPickupSlotQuotaModifier = (*PercentDefaultPickupSlotQuotaAdjuster)(nil)

func (p *PercentDefaultPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultPickupSlotQuotaAdjuster) Adjust(item *DefaultPickupSlotQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDefaultPickupSlotQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultPickupSlotQuotaModifier = (*TieredDefaultPickupSlotQuotaAdjuster)(nil)

func (tdpsqa *TieredDefaultPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdpsqa.Bounds))
}

func (tdpsqa *TieredDefaultPickupSlotQuotaAdjuster) Adjust(item *DefaultPickupSlotQuota, value float64) float64 {
	for index := range len(tdpsqa.Bounds) {
		if value <= tdpsqa.Bounds[index] && index < len(tdpsqa.Rates) {
			return value * tdpsqa.Rates[index]
		}
	}
	return value
}

type CapDefaultPickupSlotQuotaAdjuster struct {
	Cap float64
}

var _ DefaultPickupSlotQuotaModifier = (*CapDefaultPickupSlotQuotaAdjuster)(nil)

func (c *CapDefaultPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultPickupSlotQuotaAdjuster) Adjust(item *DefaultPickupSlotQuota, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDefaultPickupSlotQuotaAdjuster struct {
	Step float64
}

var _ DefaultPickupSlotQuotaModifier = (*RoundingDefaultPickupSlotQuotaAdjuster)(nil)

func (r *RoundingDefaultPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultPickupSlotQuotaAdjuster) Adjust(item *DefaultPickupSlotQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DefaultPickupSlotQuotaEngine runs the default pickup slot quota steps in order and keeps a trace of each.
type DefaultPickupSlotQuotaEngine struct {
	Steps   []DefaultPickupSlotQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPickupSlotQuotaEngine) Evaluate(item *DefaultPickupSlotQuota) float64 {
	current := item.AdjustedLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultPickupSlotQuotaEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPickupSlotQuotaEngine) EvaluateAll(items []*DefaultPickupSlotQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultPickupSlotQuotaEngine() *DefaultPickupSlotQuotaEngine {
	return &DefaultPickupSlotQuotaEngine{
		Steps: []DefaultPickupSlotQuotaModifier{
			&CategoryDefaultPickupSlotQuotaAdjuster{
				Factors: map[string]float64{"retail": 0.7, "online": 1.35, "north": 1.17},
			},
			&PercentDefaultPickupSlotQuotaAdjuster{Percent: 10.0},
			&TieredDefaultPickupSlotQuotaAdjuster{
				Bounds: []float64{6194.0, 6327.0, 7597.0, 8977.0},
				Rates:  []float64{1.15, 0.94, 1.14, 0.89},
			},
			&CapDefaultPickupSlotQuotaAdjuster{Cap: 21752.0},
			&RoundingDefaultPickupSlotQuotaAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 9630.6,
	}
}

// DefaultPickupSlotQuotaView how screens and exports show a default pickup slot quota.
type DefaultPickupSlotQuotaView struct {
	CodeText       string
	LabelText      string
	SummaryText    string
	RateText       string
	FloorValueText string
	TaxCodeText    string
	Visible        string
	Category       string
	Priority       string
	StatusLabel    string
}

func ToDefaultPickupSlotQuotaView(item *DefaultPickupSlotQuota) *DefaultPickupSlotQuotaView {
	return &DefaultPickupSlotQuotaView{
		CodeText:       item.Code,
		LabelText:      text.Truncate(item.Label, 120),
		SummaryText:    item.Summary,
		RateText:       strconv.FormatFloat(item.Rate, 'f', 2, 64),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		TaxCodeText:    item.TaxCode,
		Visible:        fmt.Sprintf("%v", item.Visible),
		Category:       item.Category,
		Priority:       strconv.Itoa(item.Priority),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultPickupSlotQuotaViews(items []*DefaultPickupSlotQuota) []*DefaultPickupSlotQuotaView {
	views := []*DefaultPickupSlotQuotaView{}
	for _, item := range items {
		views = append(views, ToDefaultPickupSlotQuotaView(item))
	}
	return views
}

func SumDefaultPickupSlotQuotaView(view *DefaultPickupSlotQuotaView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedRate + parsedFloorValue + float64(parsedPriority), nil
}

// DefaultPickupSlotQuotaReport totals of default pickup slot quotas by category.
type DefaultPickupSlotQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultPickupSlotQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultPickupSlotQuotaReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultPickupSlotQuotaReport(title string, items []*DefaultPickupSlotQuota, clockValue clock.Clock) *DefaultPickupSlotQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &DefaultPickupSlotQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeDefaultPickupSlotQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeDefaultPickupSlotQuota runs the default retry policy against a probe that succeeds late.
func ProbeDefaultPickupSlotQuota() int {
	policy := retry.DefaultPolicy("default-pickup-slot-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyDefaultPickupSlotQuota names the band a default pickup slot quota score falls in.
func ClassifyDefaultPickupSlotQuota(score float64) string {
	if score < 7.0 {
		return "elevated"
	}
	if score < 13.0 {
		return "critical"
	}
	if score < 14.1 {
		return "low"
	}
	if score < 88.8 {
		return "medium"
	}
	return "minimal"
}
