package remittanceforecast

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingRemittanceBundleStatus where a pending remittance bundle is in its life cycle.
type PendingRemittanceBundleStatus string

const (
	PendingRemittanceBundleStatusPlanned    PendingRemittanceBundleStatus = "planned"
	PendingRemittanceBundleStatusScheduled  PendingRemittanceBundleStatus = "scheduled"
	PendingRemittanceBundleStatusInProgress PendingRemittanceBundleStatus = "in_progress"
	PendingRemittanceBundleStatusCompleted  PendingRemittanceBundleStatus = "completed"
	PendingRemittanceBundleStatusCancelled  PendingRemittanceBundleStatus = "cancelled"
)

// PendingRemittanceBundle is a pending remittance bundle as the remittance team keeps it.
type PendingRemittanceBundle struct {
	Code      string
	Label     string
	UpdatedAt int
	Aisle     string
	Revision  int
	GraceDays int
	Approved  bool
	Ceiling   float64
	Status    PendingRemittanceBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingRemittanceBundle) IsTerminal() bool {
	switch p.Status {
	case PendingRemittanceBundleStatusCancelled:
		return true
	}
	return false
}

func (p *PendingRemittanceBundle) CanMoveTo(next PendingRemittanceBundleStatus) bool {
	switch p.Status {
	case PendingRemittanceBundleStatusPlanned:
		switch next {
		case PendingRemittanceBundleStatusScheduled, PendingRemittanceBundleStatusCancelled:
			return true
		}
		return false
	case PendingRemittanceBundleStatusScheduled:
		switch next {
		case PendingRemittanceBundleStatusInProgress, PendingRemittanceBundleStatusCompleted:
			return true
		}
		return false
	case PendingRemittanceBundleStatusInProgress:
		return next == PendingRemittanceBundleStatusCompleted
	case PendingRemittanceBundleStatusCompleted:
		switch next {
		case PendingRemittanceBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PendingRemittanceBundle) MoveTo(next PendingRemittanceBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending remittance bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PendingRemittanceBundle) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PendingRemittanceBundle) EffectiveValue() float64 {
	return math.Round(p.Ceiling*float64(p.GraceDays)*100) / 100
}

func (p *PendingRemittanceBundle) Copy() *PendingRemittanceBundle {
	return &PendingRemittanceBundle{
		Code:      p.Code,
		Label:     p.Label,
		UpdatedAt: p.UpdatedAt,
		Aisle:     p.Aisle,
		Revision:  p.Revision,
		GraceDays: p.GraceDays,
		Approved:  p.Approved,
		Ceiling:   p.Ceiling,
		Status:    p.Status,
	}
}

func (p *PendingRemittanceBundle) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingRemittanceBundle starts a pending remittance bundle in status planned.
func NewPendingRemittanceBundle(code string, label string) *PendingRemittanceBundle {
	return &PendingRemittanceBundle{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Aisle:     "",
		Revision:  0,
		GraceDays: 0,
		Approved:  false,
		Ceiling:   0.0,
		Status:    PendingRemittanceBundleStatusPlanned,
	}
}

// PendingRemittanceBundleRule is a rule a pending remittance bundle must pass. Check returns its problems, or
// none.
type PendingRemittanceBundleRule interface {
	Check(item *PendingRemittanceBundle) []string
}

type PendingRemittanceBundleCodeLengthRule struct {
	MaxLength int
}

var _ PendingRemittanceBundleRule = (*PendingRemittanceBundleCodeLengthRule)(nil)

func (p *PendingRemittanceBundleCodeLengthRule) Check(item *PendingRemittanceBundle) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRemittanceBundleRevisionRangeRule struct {
	Min int
	Max int
}

var _ PendingRemittanceBundleRule = (*PendingRemittanceBundleRevisionRangeRule)(nil)

func (p *PendingRemittanceBundleRevisionRangeRule) Check(item *PendingRemittanceBundle) []string {
	value := item.Revision
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingRemittanceBundleLabelLengthRule struct {
	MaxLength int
}

var _ PendingRemittanceBundleRule = (*PendingRemittanceBundleLabelLengthRule)(nil)

func (p *PendingRemittanceBundleLabelLengthRule) Check(item *PendingRemittanceBundle) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingRemittanceBundleValidator runs every rule of a pending remittance bundle.
type PendingRemittanceBundleValidator struct {
	Rules []PendingRemittanceBundleRule
}

func (p *PendingRemittanceBundleValidator) Validate(item *PendingRemittanceBundle) []string {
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

func (p *PendingRemittanceBundleValidator) RequireValid(item *PendingRemittanceBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingRemittanceBundleValidator) ValidateAll(items []*PendingRemittanceBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingRemittanceBundleValidator() *PendingRemittanceBundleValidator {
	return &PendingRemittanceBundleValidator{
		Rules: []PendingRemittanceBundleRule{
			&PendingRemittanceBundleCodeLengthRule{MaxLength: 255},
			&PendingRemittanceBundleRevisionRangeRule{Min: 1000, Max: 3600},
			&PendingRemittanceBundleLabelLengthRule{MaxLength: 80},
		},
	}
}

// PendingRemittanceBundleFactor is one step of the pending remittance bundle calculation.
type PendingRemittanceBundleFactor interface {
	Describe() string
	Adjust(item *PendingRemittanceBundle, value float64) float64
}

type FlaggedPendingRemittanceBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingRemittanceBundleFactor = (*FlaggedPendingRemittanceBundleAdjuster)(nil)

func (f *FlaggedPendingRemittanceBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingRemittanceBundleAdjuster) Adjust(item *PendingRemittanceBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPendingRemittanceBundleAdjuster struct {
	Minimum float64
}

var _ PendingRemittanceBundleFactor = (*MinimumPendingRemittanceBundleAdjuster)(nil)

func (m *MinimumPendingRemittanceBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingRemittanceBundleAdjuster) Adjust(item *PendingRemittanceBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPendingRemittanceBundleAdjuster struct {
	Step float64
}

var _ PendingRemittanceBundleFactor = (*RoundingPendingRemittanceBundleAdjuster)(nil)

func (r *RoundingPendingRemittanceBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingRemittanceBundleAdjuster) Adjust(item *PendingRemittanceBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPendingRemittanceBundleAdjuster struct {
	Cap float64
}

var _ PendingRemittanceBundleFactor = (*CapPendingRemittanceBundleAdjuster)(nil)

func (c *CapPendingRemittanceBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingRemittanceBundleAdjuster) Adjust(item *PendingRemittanceBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPendingRemittanceBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingRemittanceBundleFactor = (*TieredPendingRemittanceBundleAdjuster)(nil)

func (tprba *TieredPendingRemittanceBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tprba.Bounds))
}

func (tprba *TieredPendingRemittanceBundleAdjuster) Adjust(item *PendingRemittanceBundle, value float64) float64 {
	for index := range len(tprba.Bounds) {
		if value <= tprba.Bounds[index] && index < len(tprba.Rates) {
			return value * tprba.Rates[index]
		}
	}
	return value
}

type LabelPendingRemittanceBundleAdjuster struct {
	Factors map[string]float64
}

var _ PendingRemittanceBundleFactor = (*LabelPendingRemittanceBundleAdjuster)(nil)

func (l *LabelPendingRemittanceBundleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPendingRemittanceBundleAdjuster) Adjust(item *PendingRemittanceBundle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PendingRemittanceBundleEngine runs the pending remittance bundle steps in order and keeps a trace of each.
type PendingRemittanceBundleEngine struct {
	Steps   []PendingRemittanceBundleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingRemittanceBundleEngine) Price(item *PendingRemittanceBundle) float64 {
	current := item.EffectiveValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingRemittanceBundleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingRemittanceBundleEngine) EvaluateAll(items []*PendingRemittanceBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPendingRemittanceBundleEngine(flagsValue *flags.Registry) *PendingRemittanceBundleEngine {
	return &PendingRemittanceBundleEngine{
		Steps: []PendingRemittanceBundleFactor{
			&FlaggedPendingRemittanceBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-remittance-bundle-fallback",
				Percent: 7.3,
			},
			&MinimumPendingRemittanceBundleAdjuster{Minimum: 22.4},
			&RoundingPendingRemittanceBundleAdjuster{Step: 0.05},
			&CapPendingRemittanceBundleAdjuster{Cap: 47951.0},
			&TieredPendingRemittanceBundleAdjuster{
				Bounds: []float64{2208.0, 5592.0, 9910.0},
				Rates:  []float64{1.03, 1.11, 0.83},
			},
			&LabelPendingRemittanceBundleAdjuster{
				Factors: map[string]float64{"north": 1.14, "west": 0.86, "south": 0.98},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 83025.3,
	}
}

// PendingRemittanceBundleView how screens and exports show a pending remittance bundle.
type PendingRemittanceBundleView struct {
	Code          string
	LabelText     string
	UpdatedAtText string
	Aisle         string
	Revision      string
	GraceDaysText string
	Approved      string
	CeilingText   string
	StatusLabel   string
}

func ToPendingRemittanceBundleView(item *PendingRemittanceBundle) *PendingRemittanceBundleView {
	return &PendingRemittanceBundleView{
		Code:          item.Code,
		LabelText:     text.Truncate(item.Label, 64),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Aisle:         item.Aisle,
		Revision:      strconv.Itoa(item.Revision),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Approved:      fmt.Sprintf("%v", item.Approved),
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPendingRemittanceBundleViews(items []*PendingRemittanceBundle) []*PendingRemittanceBundleView {
	views := []*PendingRemittanceBundleView{}
	for _, item := range items {
		views = append(views, ToPendingRemittanceBundleView(item))
	}
	return views
}

func SumPendingRemittanceBundleView(view *PendingRemittanceBundleView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedRevision) + float64(parsedGraceDays), nil
}

// NormalizePendingRemittanceBundleCode puts a pending remittance bundle code in its canonical PRB- form.
func NormalizePendingRemittanceBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PRB-") {
		return clean
	}
	return fmt.Sprintf("PRB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPendingRemittanceBundle names the band a pending remittance bundle score falls in.
func ClassifyPendingRemittanceBundle(score float64) string {
	if score < 51.6 {
		return "low"
	}
	if score < 86.2 {
		return "elevated"
	}
	return "critical"
}
