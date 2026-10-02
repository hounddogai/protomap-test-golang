package rule

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramBundleStatus where a planogram bundle is in its life cycle.
type PlanogramBundleStatus string

const (
	PlanogramBundleStatusCreated   PlanogramBundleStatus = "created"
	PlanogramBundleStatusValidated PlanogramBundleStatus = "validated"
	PlanogramBundleStatusPublished PlanogramBundleStatus = "published"
	PlanogramBundleStatusRetired   PlanogramBundleStatus = "retired"
)

// PlanogramBundle is a planogram bundle. Its code is unique within a tenant.
type PlanogramBundle struct {
	Code      string
	Name      string
	Reviewer  string
	PackSize  int
	UpdatedAt int
	Ratio     float64
	Currency  string
	Title     string
	Maximum   float64
	Status    PlanogramBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramBundle) IsTerminal() bool {
	switch p.Status {
	case PlanogramBundleStatusRetired:
		return true
	}
	return false
}

func (p *PlanogramBundle) CanMoveTo(next PlanogramBundleStatus) bool {
	switch p.Status {
	case PlanogramBundleStatusCreated:
		return next == PlanogramBundleStatusPublished || next == PlanogramBundleStatusRetired
	case PlanogramBundleStatusValidated:
		return next == PlanogramBundleStatusPublished || next == PlanogramBundleStatusRetired
	case PlanogramBundleStatusPublished:
		return next == PlanogramBundleStatusRetired
	}
	return false
}

func (p *PlanogramBundle) MoveTo(next PlanogramBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramBundle) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PlanogramBundle) AdjustedVolume() float64 {
	return math.Round((float64(p.PackSize)+float64(p.UpdatedAt))*100) / 100
}

func (p *PlanogramBundle) Copy() *PlanogramBundle {
	return &PlanogramBundle{
		Code:      p.Code,
		Name:      p.Name,
		Reviewer:  p.Reviewer,
		PackSize:  p.PackSize,
		UpdatedAt: p.UpdatedAt,
		Ratio:     p.Ratio,
		Currency:  p.Currency,
		Title:     p.Title,
		Maximum:   p.Maximum,
		Status:    p.Status,
	}
}

func (p *PlanogramBundle) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPlanogramBundle starts a planogram bundle in status created.
func NewPlanogramBundle(code string, name string) *PlanogramBundle {
	return &PlanogramBundle{
		Code:      code,
		Name:      name,
		Reviewer:  "",
		PackSize:  0,
		UpdatedAt: 0,
		Ratio:     0.0,
		Currency:  "",
		Title:     "",
		Maximum:   0.0,
		Status:    PlanogramBundleStatusCreated,
	}
}

// PlanogramBundleRule is a rule a planogram bundle must pass. Check returns its problems, or none.
type PlanogramBundleRule interface {
	Check(item *PlanogramBundle) []string
}

type PlanogramBundleNameLengthRule struct {
	MaxLength int
}

var _ PlanogramBundleRule = (*PlanogramBundleNameLengthRule)(nil)

func (p *PlanogramBundleNameLengthRule) Check(item *PlanogramBundle) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramBundleRequiredCurrencyRule struct {
	Message string
}

var _ PlanogramBundleRule = (*PlanogramBundleRequiredCurrencyRule)(nil)

func (p *PlanogramBundleRequiredCurrencyRule) Check(item *PlanogramBundle) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramBundleMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramBundleRule = (*PlanogramBundleMaximumRangeRule)(nil)

func (p *PlanogramBundleMaximumRangeRule) Check(item *PlanogramBundle) []string {
	value := item.Maximum
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramBundlePackSizeRangeRule struct {
	Min int
	Max int
}

var _ PlanogramBundleRule = (*PlanogramBundlePackSizeRangeRule)(nil)

func (p *PlanogramBundlePackSizeRangeRule) Check(item *PlanogramBundle) []string {
	value := item.PackSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramBundleCodePrefixRule struct {
	Prefix string
}

var _ PlanogramBundleRule = (*PlanogramBundleCodePrefixRule)(nil)

func (p *PlanogramBundleCodePrefixRule) Check(item *PlanogramBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramBundleRequiredCodeRule struct {
	Message string
}

var _ PlanogramBundleRule = (*PlanogramBundleRequiredCodeRule)(nil)

func (p *PlanogramBundleRequiredCodeRule) Check(item *PlanogramBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramBundleValidator runs every rule of a planogram bundle.
type PlanogramBundleValidator struct {
	Rules []PlanogramBundleRule
}

func (p *PlanogramBundleValidator) Validate(item *PlanogramBundle) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (p *PlanogramBundleValidator) RequireValid(item *PlanogramBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramBundleValidator) ValidateAll(items []*PlanogramBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramBundleValidator() *PlanogramBundleValidator {
	return &PlanogramBundleValidator{
		Rules: []PlanogramBundleRule{
			&PlanogramBundleNameLengthRule{MaxLength: 32},
			&PlanogramBundleRequiredCurrencyRule{Message: "planogram bundle needs a value"},
			&PlanogramBundleMaximumRangeRule{Min: 9.7, Max: 3459.4},
			&PlanogramBundlePackSizeRangeRule{Min: 80, Max: 255},
			&PlanogramBundleCodePrefixRule{Prefix: "REF"},
			&PlanogramBundleRequiredCodeRule{Message: "planogram bundle needs this field"},
		},
	}
}

// PlanogramBundleView how screens and exports show a planogram bundle.
type PlanogramBundleView struct {
	Code         string
	NameText     string
	ReviewerText string
	PackSize     string
	UpdatedAt    string
	Ratio        string
	CurrencyText string
	Title        string
	MaximumText  string
	StatusLabel  string
}

func ToPlanogramBundleView(item *PlanogramBundle) *PlanogramBundleView {
	return &PlanogramBundleView{
		Code:         text.Truncate(item.Code, 80),
		NameText:     item.Name,
		ReviewerText: text.Truncate(item.Reviewer, 80),
		PackSize:     strconv.Itoa(item.PackSize),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		CurrencyText: text.Truncate(item.Currency, 80),
		Title:        text.Truncate(item.Title, 80),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramBundleViews(items []*PlanogramBundle) []*PlanogramBundleView {
	views := []*PlanogramBundleView{}
	for _, item := range items {
		views = append(views, ToPlanogramBundleView(item))
	}
	return views
}

func SumPlanogramBundleView(view *PlanogramBundleView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedUpdatedAt) + parsedRatio, nil
}

// PlanogramBundleReport totals of planogram bundles by name.
type PlanogramBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramBundleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPlanogramBundleReport(title string, items []*PlanogramBundle, clockValue clock.Clock) *PlanogramBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &PlanogramBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyPlanogramBundle names the band a planogram bundle score falls in.
func ClassifyPlanogramBundle(score float64) string {
	if score < 6.4 {
		return "medium"
	}
	if score < 31.5 {
		return "watch"
	}
	return "high"
}

func PlanogramBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
