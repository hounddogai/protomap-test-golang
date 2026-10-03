// Package adjustment holds the remittance adjustment records of ledgerops's remittance work, and the rules,
// stores, and calculations around them.
package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceAdjustmentStatus where a remittance adjustment is in its life cycle.
type RemittanceAdjustmentStatus string

const (
	RemittanceAdjustmentStatusPlanned    RemittanceAdjustmentStatus = "planned"
	RemittanceAdjustmentStatusScheduled  RemittanceAdjustmentStatus = "scheduled"
	RemittanceAdjustmentStatusInProgress RemittanceAdjustmentStatus = "in_progress"
	RemittanceAdjustmentStatusCompleted  RemittanceAdjustmentStatus = "completed"
	RemittanceAdjustmentStatusCancelled  RemittanceAdjustmentStatus = "cancelled"
)

// RemittanceAdjustment is the record of a remittance adjustment and its current status.
type RemittanceAdjustment struct {
	Code      string
	Label     string
	Sequence  int
	ExpiresAt int
	Maximum   float64
	Minimum   float64
	Version   int
	Status    RemittanceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceAdjustment) IsTerminal() bool {
	switch r.Status {
	case RemittanceAdjustmentStatusCancelled:
		return true
	}
	return false
}

func (r *RemittanceAdjustment) CanMoveTo(next RemittanceAdjustmentStatus) bool {
	switch r.Status {
	case RemittanceAdjustmentStatusPlanned:
		switch next {
		case RemittanceAdjustmentStatusCancelled:
			return true
		}
		return false
	case RemittanceAdjustmentStatusScheduled:
		switch next {
		case RemittanceAdjustmentStatusInProgress, RemittanceAdjustmentStatusCompleted:
			return true
		}
		return false
	case RemittanceAdjustmentStatusInProgress:
		return next == RemittanceAdjustmentStatusCompleted
	case RemittanceAdjustmentStatusCompleted:
		return next == RemittanceAdjustmentStatusCancelled
	}
	return false
}

func (r *RemittanceAdjustment) MoveTo(next RemittanceAdjustmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance adjustment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	r.Version += 1
	return nil
}

func (r *RemittanceAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "remittance adjustment", r.Code)
}

func (r *RemittanceAdjustment) EffectiveExposure() float64 {
	return math.Round(float64(r.Sequence)*r.Maximum*100) / 100
}

func (r *RemittanceAdjustment) Copy() *RemittanceAdjustment {
	return &RemittanceAdjustment{
		Code:      r.Code,
		Label:     r.Label,
		Sequence:  r.Sequence,
		ExpiresAt: r.ExpiresAt,
		Maximum:   r.Maximum,
		Minimum:   r.Minimum,
		Version:   r.Version,
		Status:    r.Status,
	}
}

func (r *RemittanceAdjustment) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRemittanceAdjustment starts a remittance adjustment in status planned.
func NewRemittanceAdjustment(code string, label string) *RemittanceAdjustment {
	return &RemittanceAdjustment{
		Code:      code,
		Label:     label,
		Sequence:  0,
		ExpiresAt: 0,
		Maximum:   0.0,
		Minimum:   0.0,
		Version:   0,
		Status:    RemittanceAdjustmentStatusPlanned,
	}
}

// RemittanceAdjustmentRule is a rule a remittance adjustment must pass. Check returns its problems, or none.
type RemittanceAdjustmentRule interface {
	Check(item *RemittanceAdjustment) []string
}

type RemittanceAdjustmentRequiredCodeRule struct {
	Message string
}

var _ RemittanceAdjustmentRule = (*RemittanceAdjustmentRequiredCodeRule)(nil)

func (r *RemittanceAdjustmentRequiredCodeRule) Check(item *RemittanceAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceAdjustmentExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ RemittanceAdjustmentRule = (*RemittanceAdjustmentExpiresAtRangeRule)(nil)

func (r *RemittanceAdjustmentExpiresAtRangeRule) Check(item *RemittanceAdjustment) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, r.Max))
	}
	return problems
}

type RemittanceAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ RemittanceAdjustmentRule = (*RemittanceAdjustmentLabelLengthRule)(nil)

func (r *RemittanceAdjustmentLabelLengthRule) Check(item *RemittanceAdjustment) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RemittanceAdjustmentValidator runs every rule of a remittance adjustment.
type RemittanceAdjustmentValidator struct {
	Rules []RemittanceAdjustmentRule
}

func (r *RemittanceAdjustmentValidator) Validate(item *RemittanceAdjustment) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RemittanceAdjustmentValidator) RequireValid(item *RemittanceAdjustment) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceAdjustmentValidator) ValidateAll(items []*RemittanceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceAdjustmentValidator() *RemittanceAdjustmentValidator {
	return &RemittanceAdjustmentValidator{
		Rules: []RemittanceAdjustmentRule{
			&RemittanceAdjustmentRequiredCodeRule{Message: "remittance adjustment needs a value"},
			&RemittanceAdjustmentExpiresAtRangeRule{Min: 80, Max: 86400},
			&RemittanceAdjustmentLabelLengthRule{MaxLength: 3600},
		},
	}
}

// RemittanceAdjustmentModifier is one step of the remittance adjustment calculation.
type RemittanceAdjustmentModifier interface {
	Describe() string
	Adjust(item *RemittanceAdjustment, value float64) float64
}

type PercentRemittanceAdjustmentAdjuster struct {
	Percent float64
}

var _ RemittanceAdjustmentModifier = (*PercentRemittanceAdjustmentAdjuster)(nil)

func (p *PercentRemittanceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceAdjustmentAdjuster) Adjust(item *RemittanceAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RemittanceAdjustmentSequenceOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceAdjustmentModifier = (*RemittanceAdjustmentSequenceOffsetAdjuster)(nil)

func (r *RemittanceAdjustmentSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", r.Weight)
}

func (r *RemittanceAdjustmentSequenceOffsetAdjuster) Adjust(item *RemittanceAdjustment, value float64) float64 {
	return value + float64(item.Sequence)*r.Weight
}

type CapRemittanceAdjustmentAdjuster struct {
	Cap float64
}

var _ RemittanceAdjustmentModifier = (*CapRemittanceAdjustmentAdjuster)(nil)

func (c *CapRemittanceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceAdjustmentAdjuster) Adjust(item *RemittanceAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type LabelRemittanceAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceAdjustmentModifier = (*LabelRemittanceAdjustmentAdjuster)(nil)

func (l *LabelRemittanceAdjustmentAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRemittanceAdjustmentAdjuster) Adjust(item *RemittanceAdjustment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRemittanceAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceAdjustmentModifier = (*TieredRemittanceAdjustmentAdjuster)(nil)

func (traa *TieredRemittanceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(traa.Bounds))
}

func (traa *TieredRemittanceAdjustmentAdjuster) Adjust(item *RemittanceAdjustment, value float64) float64 {
	for index := range len(traa.Bounds) {
		if value <= traa.Bounds[index] && index < len(traa.Rates) {
			return value * traa.Rates[index]
		}
	}
	return value
}

// RemittanceAdjustmentEngine runs the remittance adjustment steps in order and keeps a trace of each.
type RemittanceAdjustmentEngine struct {
	Steps   []RemittanceAdjustmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceAdjustmentEngine) Compute(item *RemittanceAdjustment) float64 {
	current := item.EffectiveExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceAdjustmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceAdjustmentEngine) EvaluateAll(items []*RemittanceAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRemittanceAdjustmentEngine() *RemittanceAdjustmentEngine {
	return &RemittanceAdjustmentEngine{
		Steps: []RemittanceAdjustmentModifier{
			&PercentRemittanceAdjustmentAdjuster{Percent: -22.8},
			&RemittanceAdjustmentSequenceOffsetAdjuster{Weight: 1.49},
			&CapRemittanceAdjustmentAdjuster{Cap: 24324.0},
			&LabelRemittanceAdjustmentAdjuster{Factors: map[string]float64{"online": 0.72, "central": 0.98}},
			&TieredRemittanceAdjustmentAdjuster{
				Bounds: []float64{4836.0, 5876.0, 6176.0, 9312.0},
				Rates:  []float64{1.12, 0.87, 0.93, 1.03},
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 60144.3,
	}
}

// RemittanceAdjustmentView how screens and exports show a remittance adjustment.
type RemittanceAdjustmentView struct {
	Code          string
	LabelText     string
	Sequence      string
	ExpiresAtText string
	Maximum       string
	Minimum       string
	VersionText   string
	StatusLabel   string
}

func ToRemittanceAdjustmentView(item *RemittanceAdjustment) *RemittanceAdjustmentView {
	return &RemittanceAdjustmentView{
		Code:          item.Code,
		LabelText:     text.Truncate(item.Label, 40),
		Sequence:      strconv.Itoa(item.Sequence),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		VersionText:   strconv.Itoa(item.Version),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceAdjustmentViews(items []*RemittanceAdjustment) []*RemittanceAdjustmentView {
	views := []*RemittanceAdjustmentView{}
	for _, item := range items {
		views = append(views, ToRemittanceAdjustmentView(item))
	}
	return views
}

func SumRemittanceAdjustmentView(view *RemittanceAdjustmentView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedSequence) + float64(parsedExpiresAt) + parsedMaximum, nil
}

// NormalizeRemittanceAdjustmentCode puts a remittance adjustment code in its canonical RA- form.
func NormalizeRemittanceAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RA-") {
		return clean
	}
	return fmt.Sprintf("RA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRemittanceAdjustment names the band a remittance adjustment score falls in.
func ClassifyRemittanceAdjustment(score float64) string {
	if score < 13.9 {
		return "low"
	}
	if score < 13.9 {
		return "minimal"
	}
	return "ok"
}

func MergeRemittanceAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
