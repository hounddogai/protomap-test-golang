package rollup

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingRemittanceMappingStatus where a pending remittance mapping is in its life cycle.
type PendingRemittanceMappingStatus string

const (
	PendingRemittanceMappingStatusOpen     PendingRemittanceMappingStatus = "open"
	PendingRemittanceMappingStatusInReview PendingRemittanceMappingStatus = "in_review"
	PendingRemittanceMappingStatusResolved PendingRemittanceMappingStatus = "resolved"
	PendingRemittanceMappingStatusReopened PendingRemittanceMappingStatus = "reopened"
	PendingRemittanceMappingStatusArchived PendingRemittanceMappingStatus = "archived"
)

// PendingRemittanceMapping is a pending remittance mapping. Its code is unique within a tenant.
type PendingRemittanceMapping struct {
	Code         string
	Title        string
	Archived     bool
	Ceiling      float64
	Currency     string
	Tags         []string
	ReorderPoint int
	Status       PendingRemittanceMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingRemittanceMapping) IsTerminal() bool {
	switch p.Status {
	case PendingRemittanceMappingStatusArchived:
		return true
	}
	return false
}

func (p *PendingRemittanceMapping) CanMoveTo(next PendingRemittanceMappingStatus) bool {
	switch p.Status {
	case PendingRemittanceMappingStatusOpen:
		return next == PendingRemittanceMappingStatusReopened
	case PendingRemittanceMappingStatusInReview:
		switch next {
		case PendingRemittanceMappingStatusReopened, PendingRemittanceMappingStatusArchived:
			return true
		}
		return false
	case PendingRemittanceMappingStatusResolved:
		return next == PendingRemittanceMappingStatusArchived
	case PendingRemittanceMappingStatusReopened:
		return next == PendingRemittanceMappingStatusArchived
	}
	return false
}

func (p *PendingRemittanceMapping) MoveTo(next PendingRemittanceMappingStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending remittance mapping %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingRemittanceMapping) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PendingRemittanceMapping) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PendingRemittanceMapping) ProjectedValue() float64 {
	return math.Round((p.Ceiling-float64(p.ReorderPoint))*100) / 100
}

func (p *PendingRemittanceMapping) Copy() *PendingRemittanceMapping {
	return &PendingRemittanceMapping{
		Code:         p.Code,
		Title:        p.Title,
		Archived:     p.Archived,
		Ceiling:      p.Ceiling,
		Currency:     p.Currency,
		Tags:         p.Tags,
		ReorderPoint: p.ReorderPoint,
		Status:       p.Status,
	}
}

func (p *PendingRemittanceMapping) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingRemittanceMapping starts a pending remittance mapping in status open.
func NewPendingRemittanceMapping(code string, title string) *PendingRemittanceMapping {
	return &PendingRemittanceMapping{
		Code:         code,
		Title:        title,
		Archived:     false,
		Ceiling:      0.0,
		Currency:     "",
		Tags:         []string{},
		ReorderPoint: 0,
		Status:       PendingRemittanceMappingStatusOpen,
	}
}

// PendingRemittanceMappingRule is a rule a pending remittance mapping must pass. Check returns its problems,
// or none.
type PendingRemittanceMappingRule interface {
	Check(item *PendingRemittanceMapping) []string
}

type PendingRemittanceMappingTitleLengthRule struct {
	MaxLength int
}

var _ PendingRemittanceMappingRule = (*PendingRemittanceMappingTitleLengthRule)(nil)

func (p *PendingRemittanceMappingTitleLengthRule) Check(item *PendingRemittanceMapping) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRemittanceMappingReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PendingRemittanceMappingRule = (*PendingRemittanceMappingReorderPointRangeRule)(nil)

func (p *PendingRemittanceMappingReorderPointRangeRule) Check(item *PendingRemittanceMapping) []string {
	value := item.ReorderPoint
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingRemittanceMappingTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PendingRemittanceMappingRule = (*PendingRemittanceMappingTagsLimitRule)(nil)

func (p *PendingRemittanceMappingTagsLimitRule) Check(item *PendingRemittanceMapping) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PendingRemittanceMappingAllowedTitleRule struct {
	Allowed []string
}

var _ PendingRemittanceMappingRule = (*PendingRemittanceMappingAllowedTitleRule)(nil)

func (p *PendingRemittanceMappingAllowedTitleRule) Check(item *PendingRemittanceMapping) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

// PendingRemittanceMappingValidator runs every rule of a pending remittance mapping.
type PendingRemittanceMappingValidator struct {
	Rules []PendingRemittanceMappingRule
}

func (p *PendingRemittanceMappingValidator) Validate(item *PendingRemittanceMapping) []string {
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

func (p *PendingRemittanceMappingValidator) RequireValid(item *PendingRemittanceMapping) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingRemittanceMappingValidator) ValidateAll(items []*PendingRemittanceMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingRemittanceMappingValidator() *PendingRemittanceMappingValidator {
	return &PendingRemittanceMappingValidator{
		Rules: []PendingRemittanceMappingRule{
			&PendingRemittanceMappingTitleLengthRule{MaxLength: 80},
			&PendingRemittanceMappingReorderPointRangeRule{Min: 80, Max: 255},
			&PendingRemittanceMappingTagsLimitRule{MaxCount: 64, Banned: []string{}},
			&PendingRemittanceMappingAllowedTitleRule{Allowed: []string{"primary"}},
		},
	}
}

// PendingRemittanceMappingFactor is one step of the pending remittance mapping calculation.
type PendingRemittanceMappingFactor interface {
	Describe() string
	Adjust(item *PendingRemittanceMapping, value float64) float64
}

type TieredPendingRemittanceMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingRemittanceMappingFactor = (*TieredPendingRemittanceMappingAdjuster)(nil)

func (tprma *TieredPendingRemittanceMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tprma.Bounds))
}

func (tprma *TieredPendingRemittanceMappingAdjuster) Adjust(item *PendingRemittanceMapping, value float64) float64 {
	for index := range len(tprma.Bounds) {
		if value <= tprma.Bounds[index] && index < len(tprma.Rates) {
			return value * tprma.Rates[index]
		}
	}
	return value
}

type TitlePendingRemittanceMappingAdjuster struct {
	Factors map[string]float64
}

var _ PendingRemittanceMappingFactor = (*TitlePendingRemittanceMappingAdjuster)(nil)

func (tprma *TitlePendingRemittanceMappingAdjuster) Describe() string {
	return "by title"
}

func (tprma *TitlePendingRemittanceMappingAdjuster) Adjust(item *PendingRemittanceMapping, value float64) float64 {
	factor, ok := tprma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPendingRemittanceMappingAdjuster struct {
	Step float64
}

var _ PendingRemittanceMappingFactor = (*RoundingPendingRemittanceMappingAdjuster)(nil)

func (r *RoundingPendingRemittanceMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingRemittanceMappingAdjuster) Adjust(item *PendingRemittanceMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PendingRemittanceMappingEngine runs the pending remittance mapping steps in order and keeps a trace of
// each.
type PendingRemittanceMappingEngine struct {
	Steps   []PendingRemittanceMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingRemittanceMappingEngine) Compute(item *PendingRemittanceMapping) float64 {
	current := item.ProjectedValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingRemittanceMappingEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingRemittanceMappingEngine) EvaluateAll(items []*PendingRemittanceMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingRemittanceMappingEngine() *PendingRemittanceMappingEngine {
	return &PendingRemittanceMappingEngine{
		Steps: []PendingRemittanceMappingFactor{
			&TieredPendingRemittanceMappingAdjuster{
				Bounds: []float64{4655.0, 5046.0},
				Rates:  []float64{1.01, 1.05},
			},
			&TitlePendingRemittanceMappingAdjuster{Factors: map[string]float64{"retail": 0.72}},
			&RoundingPendingRemittanceMappingAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 83314.0,
	}
}

// PendingRemittanceMappingView how screens and exports show a pending remittance mapping.
type PendingRemittanceMappingView struct {
	Code         string
	Title        string
	Archived     string
	CeilingText  string
	Currency     string
	ReorderPoint string
	StatusLabel  string
}

func ToPendingRemittanceMappingView(item *PendingRemittanceMapping) *PendingRemittanceMappingView {
	return &PendingRemittanceMappingView{
		Code:         text.Truncate(item.Code, 40),
		Title:        item.Title,
		Archived:     fmt.Sprintf("%v", item.Archived),
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Currency:     item.Currency,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingRemittanceMappingViews(items []*PendingRemittanceMapping) []*PendingRemittanceMappingView {
	views := []*PendingRemittanceMappingView{}
	for _, item := range items {
		views = append(views, ToPendingRemittanceMappingView(item))
	}
	return views
}

func SumPendingRemittanceMappingView(view *PendingRemittanceMappingView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedCeiling + float64(parsedReorderPoint), nil
}

// NormalizePendingRemittanceMappingCode puts a pending remittance mapping code in its canonical PRM- form.
func NormalizePendingRemittanceMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PRM-") {
		return clean
	}
	return fmt.Sprintf("PRM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PendingRemittanceMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ProbePendingRemittanceMapping runs the default retry policy against a probe that succeeds late.
func ProbePendingRemittanceMapping() int {
	policy := retry.DefaultPolicy("pending-remittance-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
