package adjustment

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredChurnPreferenceStatus where a tiered churn preference is in its life cycle.
type TieredChurnPreferenceStatus string

const (
	TieredChurnPreferenceStatusRequested TieredChurnPreferenceStatus = "requested"
	TieredChurnPreferenceStatusGranted   TieredChurnPreferenceStatus = "granted"
	TieredChurnPreferenceStatusRevoked   TieredChurnPreferenceStatus = "revoked"
	TieredChurnPreferenceStatusExpired   TieredChurnPreferenceStatus = "expired"
)

// TieredChurnPreference is a tiered churn preference as the churn team keeps it.
type TieredChurnPreference struct {
	Code         string
	Title        string
	Reviewer     string
	Region       string
	Ceiling      float64
	ReorderPoint int
	Brand        string
	Rate         float64
	Limit        int
	Active       bool
	Status       TieredChurnPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tcp *TieredChurnPreference) IsTerminal() bool {
	switch tcp.Status {
	case TieredChurnPreferenceStatusExpired:
		return true
	}
	return false
}

func (tcp *TieredChurnPreference) CanMoveTo(next TieredChurnPreferenceStatus) bool {
	switch tcp.Status {
	case TieredChurnPreferenceStatusRequested:
		switch next {
		case TieredChurnPreferenceStatusGranted, TieredChurnPreferenceStatusRevoked:
			return true
		}
		return false
	case TieredChurnPreferenceStatusGranted:
		switch next {
		case TieredChurnPreferenceStatusRevoked, TieredChurnPreferenceStatusExpired:
			return true
		}
		return false
	case TieredChurnPreferenceStatusRevoked:
		switch next {
		case TieredChurnPreferenceStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tcp *TieredChurnPreference) MoveTo(next TieredChurnPreferenceStatus) error {
	if !tcp.CanMoveTo(next) {
		return fmt.Errorf("tiered churn preference %v cannot move from %v to %v", tcp.Code, tcp.Status, next)
	}
	tcp.Status = next
	return nil
}

func (tcp *TieredChurnPreference) Label() string {
	return fmt.Sprintf("%v (%v)", tcp.Code, tcp.Title)
}

func (tcp *TieredChurnPreference) NetValue() float64 {
	return math.Round((float64(tcp.ReorderPoint)+tcp.Ceiling)*100) / 100
}

func (tcp *TieredChurnPreference) Copy() *TieredChurnPreference {
	return &TieredChurnPreference{
		Code:         tcp.Code,
		Title:        tcp.Title,
		Reviewer:     tcp.Reviewer,
		Region:       tcp.Region,
		Ceiling:      tcp.Ceiling,
		ReorderPoint: tcp.ReorderPoint,
		Brand:        tcp.Brand,
		Rate:         tcp.Rate,
		Limit:        tcp.Limit,
		Active:       tcp.Active,
		Status:       tcp.Status,
	}
}

func (tcp *TieredChurnPreference) GroupKey() string {
	return text.Normalize(tcp.Region)
}

// NewTieredChurnPreference starts a tiered churn preference in status requested.
func NewTieredChurnPreference(code string, title string) *TieredChurnPreference {
	return &TieredChurnPreference{
		Code:         code,
		Title:        title,
		Reviewer:     "",
		Region:       "",
		Ceiling:      0.0,
		ReorderPoint: 0,
		Brand:        "",
		Rate:         0.0,
		Limit:        0,
		Active:       false,
		Status:       TieredChurnPreferenceStatusRequested,
	}
}

// TieredChurnPreferenceRule is a rule a tiered churn preference must pass. Check returns its problems, or
// none.
type TieredChurnPreferenceRule interface {
	Check(item *TieredChurnPreference) []string
}

type TieredChurnPreferenceTitleLengthRule struct {
	MaxLength int
}

var _ TieredChurnPreferenceRule = (*TieredChurnPreferenceTitleLengthRule)(nil)

func (tcptlr *TieredChurnPreferenceTitleLengthRule) Check(item *TieredChurnPreference) []string {
	size := len(item.Title)
	if size > tcptlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tcptlr.MaxLength)}
	}
	return []string{}
}

type TieredChurnPreferenceCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ TieredChurnPreferenceRule = (*TieredChurnPreferenceCeilingRangeRule)(nil)

func (tcpcrr *TieredChurnPreferenceCeilingRangeRule) Check(item *TieredChurnPreference) []string {
	value := item.Ceiling
	problems := []string{}
	if value < tcpcrr.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, tcpcrr.Min))
	}
	if value > tcpcrr.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, tcpcrr.Max))
	}
	return problems
}

type TieredChurnPreferenceReviewerLengthRule struct {
	MaxLength int
}

var _ TieredChurnPreferenceRule = (*TieredChurnPreferenceReviewerLengthRule)(nil)

func (tcprlr *TieredChurnPreferenceReviewerLengthRule) Check(item *TieredChurnPreference) []string {
	size := len(item.Reviewer)
	if size > tcprlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, tcprlr.MaxLength)}
	}
	return []string{}
}

type TieredChurnPreferenceRateRangeRule struct {
	Min float64
	Max float64
}

var _ TieredChurnPreferenceRule = (*TieredChurnPreferenceRateRangeRule)(nil)

func (tcprrr *TieredChurnPreferenceRateRangeRule) Check(item *TieredChurnPreference) []string {
	value := item.Rate
	if value < tcprrr.Min || value > tcprrr.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, tcprrr.Min, tcprrr.Max)}
	}
	return []string{}
}

type TieredChurnPreferenceReorderPointRangeRule struct {
	Min int
	Max int
}

var _ TieredChurnPreferenceRule = (*TieredChurnPreferenceReorderPointRangeRule)(nil)

func (tcprprr *TieredChurnPreferenceReorderPointRangeRule) Check(item *TieredChurnPreference) []string {
	value := item.ReorderPoint
	if value < tcprprr.Min || value > tcprprr.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, tcprprr.Min, tcprprr.Max)}
	}
	return []string{}
}

type TieredChurnPreferenceRegionLengthRule struct {
	MaxLength int
}

var _ TieredChurnPreferenceRule = (*TieredChurnPreferenceRegionLengthRule)(nil)

func (tcprlr *TieredChurnPreferenceRegionLengthRule) Check(item *TieredChurnPreference) []string {
	size := len(item.Region)
	if size > tcprlr.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, tcprlr.MaxLength)}
	}
	return []string{}
}

// TieredChurnPreferenceValidator runs every rule of a tiered churn preference.
type TieredChurnPreferenceValidator struct {
	Rules []TieredChurnPreferenceRule
}

func (tcpv *TieredChurnPreferenceValidator) Validate(item *TieredChurnPreference) []string {
	problems := []string{}
	for _, rule := range tcpv.Rules {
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

func (tcpv *TieredChurnPreferenceValidator) RequireValid(item *TieredChurnPreference) error {
	problems := tcpv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcpv *TieredChurnPreferenceValidator) ValidateAll(items []*TieredChurnPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcpv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredChurnPreferenceValidator() *TieredChurnPreferenceValidator {
	return &TieredChurnPreferenceValidator{
		Rules: []TieredChurnPreferenceRule{
			&TieredChurnPreferenceTitleLengthRule{MaxLength: 32},
			&TieredChurnPreferenceCeilingRangeRule{Min: 3.5, Max: 698.3},
			&TieredChurnPreferenceReviewerLengthRule{MaxLength: 3600},
			&TieredChurnPreferenceRateRangeRule{Min: 7.2, Max: 3568.2},
			&TieredChurnPreferenceReorderPointRangeRule{Min: 16, Max: 64},
			&TieredChurnPreferenceRegionLengthRule{MaxLength: 3600},
		},
	}
}

// TieredChurnPreferenceAdjuster is one step of the tiered churn preference calculation.
type TieredChurnPreferenceAdjuster interface {
	Describe() string
	Adjust(item *TieredChurnPreference, value float64) float64
}

type PercentTieredChurnPreferenceAdjuster struct {
	Percent float64
}

var _ TieredChurnPreferenceAdjuster = (*PercentTieredChurnPreferenceAdjuster)(nil)

func (p *PercentTieredChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredChurnPreferenceAdjuster) Adjust(item *TieredChurnPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapTieredChurnPreferenceAdjuster struct {
	Cap float64
}

var _ TieredChurnPreferenceAdjuster = (*CapTieredChurnPreferenceAdjuster)(nil)

func (c *CapTieredChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredChurnPreferenceAdjuster) Adjust(item *TieredChurnPreference, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingTieredChurnPreferenceAdjuster struct {
	Step float64
}

var _ TieredChurnPreferenceAdjuster = (*RoundingTieredChurnPreferenceAdjuster)(nil)

func (r *RoundingTieredChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredChurnPreferenceAdjuster) Adjust(item *TieredChurnPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredTieredChurnPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredChurnPreferenceAdjuster = (*TieredTieredChurnPreferenceAdjuster)(nil)

func (ttcpa *TieredTieredChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttcpa.Bounds))
}

func (ttcpa *TieredTieredChurnPreferenceAdjuster) Adjust(item *TieredChurnPreference, value float64) float64 {
	for index := range len(ttcpa.Bounds) {
		if value <= ttcpa.Bounds[index] && index < len(ttcpa.Rates) {
			return value * ttcpa.Rates[index]
		}
	}
	return value
}

// TieredChurnPreferenceEngine runs the tiered churn preference steps in order and keeps a trace of each.
type TieredChurnPreferenceEngine struct {
	Steps   []TieredChurnPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tcpe *TieredChurnPreferenceEngine) Run(item *TieredChurnPreference) float64 {
	current := item.NetValue()
	tcpe.Trace = []string{}
	for _, step := range tcpe.Steps {
		next := step.Adjust(item, current)
		tcpe.Trace = append(tcpe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tcpe.Floor, tcpe.Ceiling)
}

func (tcpe *TieredChurnPreferenceEngine) Explain() string {
	return strings.Join(tcpe.Trace, "\n")
}

func (tcpe *TieredChurnPreferenceEngine) EvaluateAll(items []*TieredChurnPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tcpe.Run(item)
	}
	return results
}

func DefaultTieredChurnPreferenceEngine() *TieredChurnPreferenceEngine {
	return &TieredChurnPreferenceEngine{
		Steps: []TieredChurnPreferenceAdjuster{
			&PercentTieredChurnPreferenceAdjuster{Percent: 6.2},
			&CapTieredChurnPreferenceAdjuster{Cap: 8323.0},
			&RoundingTieredChurnPreferenceAdjuster{Step: 0.25},
			&TieredTieredChurnPreferenceAdjuster{
				Bounds: []float64{7429.0, 9202.0},
				Rates:  []float64{0.89, 1.03},
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 22642.0,
	}
}

func TieredChurnPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TieredChurnPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
