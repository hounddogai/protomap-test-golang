package cycle

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramGroupStatus where a planogram group is in its life cycle.
type PlanogramGroupStatus string

const (
	PlanogramGroupStatusRequested PlanogramGroupStatus = "requested"
	PlanogramGroupStatusGranted   PlanogramGroupStatus = "granted"
	PlanogramGroupStatusRevoked   PlanogramGroupStatus = "revoked"
	PlanogramGroupStatusExpired   PlanogramGroupStatus = "expired"
)

// PlanogramGroup is a planogram group as the planogram team keeps it.
type PlanogramGroup struct {
	Code     string
	Title    string
	Priority int
	Brand    string
	Margin   float64
	Ratio    float64
	Status   PlanogramGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramGroup) IsTerminal() bool {
	switch p.Status {
	case PlanogramGroupStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramGroup) CanMoveTo(next PlanogramGroupStatus) bool {
	switch p.Status {
	case PlanogramGroupStatusRequested:
		return next == PlanogramGroupStatusGranted || next == PlanogramGroupStatusRevoked
	case PlanogramGroupStatusGranted:
		return next == PlanogramGroupStatusExpired
	case PlanogramGroupStatusRevoked:
		switch next {
		case PlanogramGroupStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramGroup) MoveTo(next PlanogramGroupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram group %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramGroup) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PlanogramGroup) WeightedTotal() float64 {
	return math.Round((p.Margin+p.Ratio)*100) / 100
}

func (p *PlanogramGroup) Copy() *PlanogramGroup {
	return &PlanogramGroup{
		Code:     p.Code,
		Title:    p.Title,
		Priority: p.Priority,
		Brand:    p.Brand,
		Margin:   p.Margin,
		Ratio:    p.Ratio,
		Status:   p.Status,
	}
}

func (p *PlanogramGroup) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPlanogramGroup starts a planogram group in status requested.
func NewPlanogramGroup(code string, title string) *PlanogramGroup {
	return &PlanogramGroup{
		Code:     code,
		Title:    title,
		Priority: 0,
		Brand:    "",
		Margin:   0.0,
		Ratio:    0.0,
		Status:   PlanogramGroupStatusRequested,
	}
}

// PlanogramGroupRule is a rule a planogram group must pass. Check returns its problems, or none.
type PlanogramGroupRule interface {
	Check(item *PlanogramGroup) []string
}

type PlanogramGroupRequiredBrandRule struct {
	Message string
}

var _ PlanogramGroupRule = (*PlanogramGroupRequiredBrandRule)(nil)

func (p *PlanogramGroupRequiredBrandRule) Check(item *PlanogramGroup) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramGroupCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramGroupRule = (*PlanogramGroupCodeLengthRule)(nil)

func (p *PlanogramGroupCodeLengthRule) Check(item *PlanogramGroup) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramGroupBrandLengthRule struct {
	MaxLength int
}

var _ PlanogramGroupRule = (*PlanogramGroupBrandLengthRule)(nil)

func (p *PlanogramGroupBrandLengthRule) Check(item *PlanogramGroup) []string {
	size := len(item.Brand)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramGroupRequiredTitleRule struct {
	Message string
}

var _ PlanogramGroupRule = (*PlanogramGroupRequiredTitleRule)(nil)

func (p *PlanogramGroupRequiredTitleRule) Check(item *PlanogramGroup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramGroupValidator runs every rule of a planogram group.
type PlanogramGroupValidator struct {
	Rules []PlanogramGroupRule
}

func (p *PlanogramGroupValidator) Validate(item *PlanogramGroup) []string {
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

func (p *PlanogramGroupValidator) RequireValid(item *PlanogramGroup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramGroupValidator) ValidateAll(items []*PlanogramGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramGroupValidator() *PlanogramGroupValidator {
	return &PlanogramGroupValidator{
		Rules: []PlanogramGroupRule{
			&PlanogramGroupRequiredBrandRule{Message: "planogram group needs a value"},
			&PlanogramGroupCodeLengthRule{MaxLength: 255},
			&PlanogramGroupBrandLengthRule{MaxLength: 120},
			&PlanogramGroupRequiredTitleRule{Message: "planogram group needs a value"},
		},
	}
}

// PlanogramGroupFactor is one step of the planogram group calculation.
type PlanogramGroupFactor interface {
	Describe() string
	Adjust(item *PlanogramGroup, value float64) float64
}

type RoundingPlanogramGroupAdjuster struct {
	Step float64
}

var _ PlanogramGroupFactor = (*RoundingPlanogramGroupAdjuster)(nil)

func (r *RoundingPlanogramGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramGroupAdjuster) Adjust(item *PlanogramGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPlanogramGroupAdjuster struct {
	Cap float64
}

var _ PlanogramGroupFactor = (*CapPlanogramGroupAdjuster)(nil)

func (c *CapPlanogramGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPlanogramGroupAdjuster) Adjust(item *PlanogramGroup, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPlanogramGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramGroupFactor = (*FlaggedPlanogramGroupAdjuster)(nil)

func (f *FlaggedPlanogramGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramGroupAdjuster) Adjust(item *PlanogramGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PlanogramGroupEngine runs the planogram group steps in order and keeps a trace of each.
type PlanogramGroupEngine struct {
	Steps   []PlanogramGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramGroupEngine) Run(item *PlanogramGroup) float64 {
	current := item.WeightedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramGroupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramGroupEngine) EvaluateAll(items []*PlanogramGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPlanogramGroupEngine(flagsValue *flags.Registry) *PlanogramGroupEngine {
	return &PlanogramGroupEngine{
		Steps: []PlanogramGroupFactor{
			&RoundingPlanogramGroupAdjuster{Step: 0.25},
			&CapPlanogramGroupAdjuster{Cap: 4625.0},
			&FlaggedPlanogramGroupAdjuster{Flags: flagsValue, Flag: "planogram-group-weighted", Percent: -3.5},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 27610.7,
	}
}

// PlanogramGroupView how screens and exports show a planogram group.
type PlanogramGroupView struct {
	Code        string
	TitleText   string
	Priority    string
	Brand       string
	Margin      string
	Ratio       string
	StatusLabel string
}

func ToPlanogramGroupView(item *PlanogramGroup) *PlanogramGroupView {
	return &PlanogramGroupView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 64),
		Priority:    strconv.Itoa(item.Priority),
		Brand:       item.Brand,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramGroupViews(items []*PlanogramGroup) []*PlanogramGroupView {
	views := []*PlanogramGroupView{}
	for _, item := range items {
		views = append(views, ToPlanogramGroupView(item))
	}
	return views
}

func SumPlanogramGroupView(view *PlanogramGroupView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedPriority) + parsedMargin + parsedRatio, nil
}

func PlanogramGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func PlanogramGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func PlanogramGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
