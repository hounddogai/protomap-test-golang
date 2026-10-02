package claim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramAgreementStatus where a planogram agreement is in its life cycle.
type PlanogramAgreementStatus string

const (
	PlanogramAgreementStatusPlanned    PlanogramAgreementStatus = "planned"
	PlanogramAgreementStatusScheduled  PlanogramAgreementStatus = "scheduled"
	PlanogramAgreementStatusInProgress PlanogramAgreementStatus = "in_progress"
	PlanogramAgreementStatusCompleted  PlanogramAgreementStatus = "completed"
	PlanogramAgreementStatusCancelled  PlanogramAgreementStatus = "cancelled"
)

// PlanogramAgreement is a planogram agreement as the planogram team keeps it.
type PlanogramAgreement struct {
	Code         string
	Name         string
	Locale       string
	Currency     string
	Maximum      float64
	Ratio        float64
	ShelfCode    string
	FloorValue   float64
	ReorderPoint int
	Status       PlanogramAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramAgreement) IsTerminal() bool {
	switch p.Status {
	case PlanogramAgreementStatusCancelled:
		return true
	}
	return false
}

func (p *PlanogramAgreement) CanMoveTo(next PlanogramAgreementStatus) bool {
	switch p.Status {
	case PlanogramAgreementStatusPlanned:
		switch next {
		case PlanogramAgreementStatusCompleted:
			return true
		}
		return false
	case PlanogramAgreementStatusScheduled:
		return next == PlanogramAgreementStatusInProgress || next == PlanogramAgreementStatusCancelled
	case PlanogramAgreementStatusInProgress:
		switch next {
		case PlanogramAgreementStatusCompleted:
			return true
		}
		return false
	case PlanogramAgreementStatusCompleted:
		return next == PlanogramAgreementStatusCancelled
	}
	return false
}

func (p *PlanogramAgreement) MoveTo(next PlanogramAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramAgreement) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PlanogramAgreement) AdjustedLoad() float64 {
	return math.Round(p.Maximum*float64(p.ReorderPoint)*100) / 100
}

func (p *PlanogramAgreement) Copy() *PlanogramAgreement {
	return &PlanogramAgreement{
		Code:         p.Code,
		Name:         p.Name,
		Locale:       p.Locale,
		Currency:     p.Currency,
		Maximum:      p.Maximum,
		Ratio:        p.Ratio,
		ShelfCode:    p.ShelfCode,
		FloorValue:   p.FloorValue,
		ReorderPoint: p.ReorderPoint,
		Status:       p.Status,
	}
}

func (p *PlanogramAgreement) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPlanogramAgreement starts a planogram agreement in status planned.
func NewPlanogramAgreement(code string, name string) *PlanogramAgreement {
	return &PlanogramAgreement{
		Code:         code,
		Name:         name,
		Locale:       "",
		Currency:     "",
		Maximum:      0.0,
		Ratio:        0.0,
		ShelfCode:    "",
		FloorValue:   0.0,
		ReorderPoint: 0,
		Status:       PlanogramAgreementStatusPlanned,
	}
}

// PlanogramAgreementRule is a rule a planogram agreement must pass. Check returns its problems, or none.
type PlanogramAgreementRule interface {
	Check(item *PlanogramAgreement) []string
}

type PlanogramAgreementFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramAgreementRule = (*PlanogramAgreementFloorValueRangeRule)(nil)

func (p *PlanogramAgreementFloorValueRangeRule) Check(item *PlanogramAgreement) []string {
	value := item.FloorValue
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramAgreementNameLengthRule struct {
	MaxLength int
}

var _ PlanogramAgreementRule = (*PlanogramAgreementNameLengthRule)(nil)

func (p *PlanogramAgreementNameLengthRule) Check(item *PlanogramAgreement) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramAgreementCodePrefixRule struct {
	Prefix string
}

var _ PlanogramAgreementRule = (*PlanogramAgreementCodePrefixRule)(nil)

func (p *PlanogramAgreementCodePrefixRule) Check(item *PlanogramAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramAgreementLocaleLengthRule struct {
	MaxLength int
}

var _ PlanogramAgreementRule = (*PlanogramAgreementLocaleLengthRule)(nil)

func (p *PlanogramAgreementLocaleLengthRule) Check(item *PlanogramAgreement) []string {
	size := len(item.Locale)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PlanogramAgreementValidator runs every rule of a planogram agreement.
type PlanogramAgreementValidator struct {
	Rules []PlanogramAgreementRule
}

func (p *PlanogramAgreementValidator) Validate(item *PlanogramAgreement) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PlanogramAgreementValidator) RequireValid(item *PlanogramAgreement) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramAgreementValidator) ValidateAll(items []*PlanogramAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramAgreementValidator() *PlanogramAgreementValidator {
	return &PlanogramAgreementValidator{
		Rules: []PlanogramAgreementRule{
			&PlanogramAgreementFloorValueRangeRule{Min: 3.2, Max: 258.5},
			&PlanogramAgreementNameLengthRule{MaxLength: 120},
			&PlanogramAgreementCodePrefixRule{Prefix: "OPS"},
			&PlanogramAgreementLocaleLengthRule{MaxLength: 80},
		},
	}
}

// PlanogramAgreementFactor is one step of the planogram agreement calculation.
type PlanogramAgreementFactor interface {
	Describe() string
	Adjust(item *PlanogramAgreement, value float64) float64
}

type TieredPlanogramAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramAgreementFactor = (*TieredPlanogramAgreementAdjuster)(nil)

func (tpaa *TieredPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpaa.Bounds))
}

func (tpaa *TieredPlanogramAgreementAdjuster) Adjust(item *PlanogramAgreement, value float64) float64 {
	for index := range len(tpaa.Bounds) {
		if value <= tpaa.Bounds[index] && index < len(tpaa.Rates) {
			return value * tpaa.Rates[index]
		}
	}
	return value
}

type PercentPlanogramAgreementAdjuster struct {
	Percent float64
}

var _ PlanogramAgreementFactor = (*PercentPlanogramAgreementAdjuster)(nil)

func (p *PercentPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramAgreementAdjuster) Adjust(item *PlanogramAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPlanogramAgreementAdjuster struct {
	Cap float64
}

var _ PlanogramAgreementFactor = (*CapPlanogramAgreementAdjuster)(nil)

func (c *CapPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPlanogramAgreementAdjuster) Adjust(item *PlanogramAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type PlanogramAgreementRatioOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramAgreementFactor = (*PlanogramAgreementRatioOffsetAdjuster)(nil)

func (p *PlanogramAgreementRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", p.Weight)
}

func (p *PlanogramAgreementRatioOffsetAdjuster) Adjust(item *PlanogramAgreement, value float64) float64 {
	return value + item.Ratio*p.Weight
}

type FlaggedPlanogramAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramAgreementFactor = (*FlaggedPlanogramAgreementAdjuster)(nil)

func (f *FlaggedPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramAgreementAdjuster) Adjust(item *PlanogramAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PlanogramAgreementEngine runs the planogram agreement steps in order and keeps a trace of each.
type PlanogramAgreementEngine struct {
	Steps   []PlanogramAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramAgreementEngine) Price(item *PlanogramAgreement) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramAgreementEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramAgreementEngine) EvaluateAll(items []*PlanogramAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPlanogramAgreementEngine(flagsValue *flags.Registry) *PlanogramAgreementEngine {
	return &PlanogramAgreementEngine{
		Steps: []PlanogramAgreementFactor{
			&TieredPlanogramAgreementAdjuster{
				Bounds: []float64{3708.0, 7302.0, 8054.0},
				Rates:  []float64{0.86, 1.15, 1.01},
			},
			&PercentPlanogramAgreementAdjuster{Percent: 11.8},
			&CapPlanogramAgreementAdjuster{Cap: 28941.0},
			&PlanogramAgreementRatioOffsetAdjuster{Weight: 0.62},
			&FlaggedPlanogramAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "planogram-agreement-pending",
				Percent: -3.2,
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 13613.1,
	}
}

// PlanogramAgreementView how screens and exports show a planogram agreement.
type PlanogramAgreementView struct {
	Code             string
	Name             string
	Locale           string
	Currency         string
	Maximum          string
	Ratio            string
	ShelfCode        string
	FloorValue       string
	ReorderPointText string
	StatusLabel      string
}

func ToPlanogramAgreementView(item *PlanogramAgreement) *PlanogramAgreementView {
	return &PlanogramAgreementView{
		Code:             text.Truncate(item.Code, 120),
		Name:             item.Name,
		Locale:           item.Locale,
		Currency:         item.Currency,
		Maximum:          strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ShelfCode:        item.ShelfCode,
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramAgreementViews(items []*PlanogramAgreement) []*PlanogramAgreementView {
	views := []*PlanogramAgreementView{}
	for _, item := range items {
		views = append(views, ToPlanogramAgreementView(item))
	}
	return views
}

func SumPlanogramAgreementView(view *PlanogramAgreementView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedMaximum + parsedRatio + parsedFloorValue, nil
}

// PlanogramAgreementReport totals of planogram agreements by locale.
type PlanogramAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramAgreementReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPlanogramAgreementReport(title string, items []*PlanogramAgreement, clockValue clock.Clock) *PlanogramAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &PlanogramAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizePlanogramAgreementCode puts a planogram agreement code in its canonical PA- form.
func NormalizePlanogramAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PA-") {
		return clean
	}
	return fmt.Sprintf("PA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPlanogramAgreement names the band a planogram agreement score falls in.
func ClassifyPlanogramAgreement(score float64) string {
	if score < 24.8 {
		return "elevated"
	}
	if score < 93.2 {
		return "minimal"
	}
	return "high"
}
