package plan

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramAssignmentStatus where a planogram assignment is in its life cycle.
type PlanogramAssignmentStatus string

const (
	PlanogramAssignmentStatusRequested PlanogramAssignmentStatus = "requested"
	PlanogramAssignmentStatusGranted   PlanogramAssignmentStatus = "granted"
	PlanogramAssignmentStatusRevoked   PlanogramAssignmentStatus = "revoked"
	PlanogramAssignmentStatusExpired   PlanogramAssignmentStatus = "expired"
)

// PlanogramAssignment is a planogram assignment. Its code is unique within a tenant.
type PlanogramAssignment struct {
	Code       string
	Title      string
	StoreID    string
	Segment    string
	Sequence   int
	Summary    string
	MarginRate float64
	Status     PlanogramAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramAssignment) IsTerminal() bool {
	switch p.Status {
	case PlanogramAssignmentStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramAssignment) CanMoveTo(next PlanogramAssignmentStatus) bool {
	switch p.Status {
	case PlanogramAssignmentStatusRequested:
		return next == PlanogramAssignmentStatusGranted || next == PlanogramAssignmentStatusRevoked
	case PlanogramAssignmentStatusGranted:
		return next == PlanogramAssignmentStatusRevoked || next == PlanogramAssignmentStatusExpired
	case PlanogramAssignmentStatusRevoked:
		switch next {
		case PlanogramAssignmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramAssignment) MoveTo(next PlanogramAssignmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram assignment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramAssignment) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PlanogramAssignment) EffectiveVolume() float64 {
	return math.Round((float64(p.Sequence)+p.MarginRate)*100) / 100
}

func (p *PlanogramAssignment) Copy() *PlanogramAssignment {
	return &PlanogramAssignment{
		Code:       p.Code,
		Title:      p.Title,
		StoreID:    p.StoreID,
		Segment:    p.Segment,
		Sequence:   p.Sequence,
		Summary:    p.Summary,
		MarginRate: p.MarginRate,
		Status:     p.Status,
	}
}

func (p *PlanogramAssignment) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPlanogramAssignment starts a planogram assignment in status requested.
func NewPlanogramAssignment(code string, title string) *PlanogramAssignment {
	return &PlanogramAssignment{
		Code:       code,
		Title:      title,
		StoreID:    "",
		Segment:    "",
		Sequence:   0,
		Summary:    "",
		MarginRate: 0.0,
		Status:     PlanogramAssignmentStatusRequested,
	}
}

// PlanogramAssignmentRule is a rule a planogram assignment must pass. Check returns its problems, or none.
type PlanogramAssignmentRule interface {
	Check(item *PlanogramAssignment) []string
}

type PlanogramAssignmentRequiredTitleRule struct {
	Message string
}

var _ PlanogramAssignmentRule = (*PlanogramAssignmentRequiredTitleRule)(nil)

func (p *PlanogramAssignmentRequiredTitleRule) Check(item *PlanogramAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramAssignmentSegmentLengthRule struct {
	MaxLength int
}

var _ PlanogramAssignmentRule = (*PlanogramAssignmentSegmentLengthRule)(nil)

func (p *PlanogramAssignmentSegmentLengthRule) Check(item *PlanogramAssignment) []string {
	size := len(item.Segment)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramAssignmentRequiredStoreIDRule struct {
	Message string
}

var _ PlanogramAssignmentRule = (*PlanogramAssignmentRequiredStoreIDRule)(nil)

func (p *PlanogramAssignmentRequiredStoreIDRule) Check(item *PlanogramAssignment) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramAssignmentValidator runs every rule of a planogram assignment.
type PlanogramAssignmentValidator struct {
	Rules []PlanogramAssignmentRule
}

func (p *PlanogramAssignmentValidator) Validate(item *PlanogramAssignment) []string {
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

func (p *PlanogramAssignmentValidator) RequireValid(item *PlanogramAssignment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramAssignmentValidator) ValidateAll(items []*PlanogramAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramAssignmentValidator() *PlanogramAssignmentValidator {
	return &PlanogramAssignmentValidator{
		Rules: []PlanogramAssignmentRule{
			&PlanogramAssignmentRequiredTitleRule{Message: "planogram assignment needs this field"},
			&PlanogramAssignmentSegmentLengthRule{MaxLength: 80},
			&PlanogramAssignmentRequiredStoreIDRule{Message: "planogram assignment needs an entry"},
		},
	}
}

// PlanogramAssignmentStep is one step of the planogram assignment calculation.
type PlanogramAssignmentStep interface {
	Describe() string
	Adjust(item *PlanogramAssignment, value float64) float64
}

type MinimumPlanogramAssignmentAdjuster struct {
	Minimum float64
}

var _ PlanogramAssignmentStep = (*MinimumPlanogramAssignmentAdjuster)(nil)

func (m *MinimumPlanogramAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramAssignmentAdjuster) Adjust(item *PlanogramAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPlanogramAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramAssignmentStep = (*TieredPlanogramAssignmentAdjuster)(nil)

func (tpaa *TieredPlanogramAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpaa.Bounds))
}

func (tpaa *TieredPlanogramAssignmentAdjuster) Adjust(item *PlanogramAssignment, value float64) float64 {
	for index := range len(tpaa.Bounds) {
		if value <= tpaa.Bounds[index] && index < len(tpaa.Rates) {
			return value * tpaa.Rates[index]
		}
	}
	return value
}

type SegmentPlanogramAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramAssignmentStep = (*SegmentPlanogramAssignmentAdjuster)(nil)

func (s *SegmentPlanogramAssignmentAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentPlanogramAssignmentAdjuster) Adjust(item *PlanogramAssignment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PlanogramAssignmentSequenceOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramAssignmentStep = (*PlanogramAssignmentSequenceOffsetAdjuster)(nil)

func (p *PlanogramAssignmentSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", p.Weight)
}

func (p *PlanogramAssignmentSequenceOffsetAdjuster) Adjust(item *PlanogramAssignment, value float64) float64 {
	return value + float64(item.Sequence)*p.Weight
}

type FlaggedPlanogramAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramAssignmentStep = (*FlaggedPlanogramAssignmentAdjuster)(nil)

func (f *FlaggedPlanogramAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramAssignmentAdjuster) Adjust(item *PlanogramAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPlanogramAssignmentAdjuster struct {
	Percent float64
}

var _ PlanogramAssignmentStep = (*PercentPlanogramAssignmentAdjuster)(nil)

func (p *PercentPlanogramAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramAssignmentAdjuster) Adjust(item *PlanogramAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PlanogramAssignmentEngine runs the planogram assignment steps in order and keeps a trace of each.
type PlanogramAssignmentEngine struct {
	Steps   []PlanogramAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramAssignmentEngine) Run(item *PlanogramAssignment) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramAssignmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramAssignmentEngine) EvaluateAll(items []*PlanogramAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPlanogramAssignmentEngine(flagsValue *flags.Registry) *PlanogramAssignmentEngine {
	return &PlanogramAssignmentEngine{
		Steps: []PlanogramAssignmentStep{
			&MinimumPlanogramAssignmentAdjuster{Minimum: 8.5},
			&TieredPlanogramAssignmentAdjuster{
				Bounds: []float64{1012.0, 2414.0, 5711.0, 6327.0},
				Rates:  []float64{0.88, 0.8, 0.82, 1.01},
			},
			&SegmentPlanogramAssignmentAdjuster{Factors: map[string]float64{"north": 0.75}},
			&PlanogramAssignmentSequenceOffsetAdjuster{Weight: 1.08},
			&FlaggedPlanogramAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "planogram-assignment-tiered",
				Percent: 6.6,
			},
			&PercentPlanogramAssignmentAdjuster{Percent: 9.4},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 48873.6,
	}
}

// PlanogramAssignmentView how screens and exports show a planogram assignment.
type PlanogramAssignmentView struct {
	CodeText     string
	Title        string
	StoreID      string
	SegmentText  string
	SequenceText string
	Summary      string
	MarginRate   string
	StatusLabel  string
}

func ToPlanogramAssignmentView(item *PlanogramAssignment) *PlanogramAssignmentView {
	return &PlanogramAssignmentView{
		CodeText:     item.Code,
		Title:        item.Title,
		StoreID:      item.StoreID,
		SegmentText:  item.Segment,
		SequenceText: strconv.Itoa(item.Sequence),
		Summary:      item.Summary,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramAssignmentViews(items []*PlanogramAssignment) []*PlanogramAssignmentView {
	views := []*PlanogramAssignmentView{}
	for _, item := range items {
		views = append(views, ToPlanogramAssignmentView(item))
	}
	return views
}

func SumPlanogramAssignmentView(view *PlanogramAssignmentView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedSequence) + parsedMarginRate, nil
}

// NormalizePlanogramAssignmentCode puts a planogram assignment code in its canonical PA- form.
func NormalizePlanogramAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PA-") {
		return clean
	}
	return fmt.Sprintf("PA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PlanogramAssignmentBudgetFit counts how many amounts fit in a budget of 58636.0, in order.
func PlanogramAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 58636.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
