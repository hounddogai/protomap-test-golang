package manifest

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingProposalStatus where a onboarding proposal is in its life cycle.
type OnboardingProposalStatus string

const (
	OnboardingProposalStatusPlanned    OnboardingProposalStatus = "planned"
	OnboardingProposalStatusScheduled  OnboardingProposalStatus = "scheduled"
	OnboardingProposalStatusInProgress OnboardingProposalStatus = "in_progress"
	OnboardingProposalStatusCompleted  OnboardingProposalStatus = "completed"
	OnboardingProposalStatusCancelled  OnboardingProposalStatus = "cancelled"
)

// OnboardingProposal is a onboarding proposal as the onboarding team keeps it.
type OnboardingProposal struct {
	Code        string
	Label       string
	ExternalRef string
	Timezone    string
	Quantity    int
	Approved    bool
	Status      OnboardingProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingProposal) IsTerminal() bool {
	switch o.Status {
	case OnboardingProposalStatusCancelled:
		return true
	}
	return false
}

func (o *OnboardingProposal) CanMoveTo(next OnboardingProposalStatus) bool {
	switch o.Status {
	case OnboardingProposalStatusPlanned:
		switch next {
		case OnboardingProposalStatusCancelled:
			return true
		}
		return false
	case OnboardingProposalStatusScheduled:
		return next == OnboardingProposalStatusCancelled
	case OnboardingProposalStatusInProgress:
		switch next {
		case OnboardingProposalStatusCancelled:
			return true
		}
		return false
	case OnboardingProposalStatusCompleted:
		switch next {
		case OnboardingProposalStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingProposal) MoveTo(next OnboardingProposalStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding proposal %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingProposal) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OnboardingProposal) MeasuredValue() float64 {
	return float64(o.Quantity)
}

func (o *OnboardingProposal) Copy() *OnboardingProposal {
	return &OnboardingProposal{
		Code:        o.Code,
		Label:       o.Label,
		ExternalRef: o.ExternalRef,
		Timezone:    o.Timezone,
		Quantity:    o.Quantity,
		Approved:    o.Approved,
		Status:      o.Status,
	}
}

func (o *OnboardingProposal) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOnboardingProposal starts a onboarding proposal in status planned.
func NewOnboardingProposal(code string, label string) *OnboardingProposal {
	return &OnboardingProposal{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Timezone:    "",
		Quantity:    0,
		Approved:    false,
		Status:      OnboardingProposalStatusPlanned,
	}
}

// OnboardingProposalAdjuster is one step of the onboarding proposal calculation.
type OnboardingProposalAdjuster interface {
	Describe() string
	Adjust(item *OnboardingProposal, value float64) float64
}

type RoundingOnboardingProposalAdjuster struct {
	Step float64
}

var _ OnboardingProposalAdjuster = (*RoundingOnboardingProposalAdjuster)(nil)

func (r *RoundingOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingProposalAdjuster) Adjust(item *OnboardingProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelOnboardingProposalAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingProposalAdjuster = (*LabelOnboardingProposalAdjuster)(nil)

func (l *LabelOnboardingProposalAdjuster) Describe() string {
	return "by label"
}

func (l *LabelOnboardingProposalAdjuster) Adjust(item *OnboardingProposal, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedOnboardingProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingProposalAdjuster = (*FlaggedOnboardingProposalAdjuster)(nil)

func (f *FlaggedOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingProposalAdjuster) Adjust(item *OnboardingProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapOnboardingProposalAdjuster struct {
	Cap float64
}

var _ OnboardingProposalAdjuster = (*CapOnboardingProposalAdjuster)(nil)

func (c *CapOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingProposalAdjuster) Adjust(item *OnboardingProposal, value float64) float64 {
	return min(value, c.Cap)
}

type PercentOnboardingProposalAdjuster struct {
	Percent float64
}

var _ OnboardingProposalAdjuster = (*PercentOnboardingProposalAdjuster)(nil)

func (p *PercentOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingProposalAdjuster) Adjust(item *OnboardingProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OnboardingProposalEngine runs the onboarding proposal steps in order and keeps a trace of each.
type OnboardingProposalEngine struct {
	Steps   []OnboardingProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingProposalEngine) Evaluate(item *OnboardingProposal) float64 {
	current := item.MeasuredValue()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OnboardingProposalEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingProposalEngine) EvaluateAll(items []*OnboardingProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingProposalEngine(flagsValue *flags.Registry) *OnboardingProposalEngine {
	return &OnboardingProposalEngine{
		Steps: []OnboardingProposalAdjuster{
			&RoundingOnboardingProposalAdjuster{Step: 0.25},
			&LabelOnboardingProposalAdjuster{
				Factors: map[string]float64{"south": 0.89, "online": 1.37, "west": 1.24},
			},
			&FlaggedOnboardingProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "onboarding-proposal-seasonal",
				Percent: -6.9,
			},
			&CapOnboardingProposalAdjuster{Cap: 25246.0},
			&PercentOnboardingProposalAdjuster{Percent: 8.2},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 29824.8,
	}
}

// ProbeOnboardingProposal runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingProposal() int {
	policy := retry.DefaultPolicy("onboarding-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeOnboardingProposalCode puts a onboarding proposal code in its canonical OP- form.
func NormalizeOnboardingProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OP-") {
		return clean
	}
	return fmt.Sprintf("OP-%v", strings.ReplaceAll(clean, " ", "-"))
}
