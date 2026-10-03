package assignment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderWindowStatus where a price ladder window is in its life cycle.
type PriceLadderWindowStatus string

const (
	PriceLadderWindowStatusProposed  PriceLadderWindowStatus = "proposed"
	PriceLadderWindowStatusApproved  PriceLadderWindowStatus = "approved"
	PriceLadderWindowStatusRejected  PriceLadderWindowStatus = "rejected"
	PriceLadderWindowStatusWithdrawn PriceLadderWindowStatus = "withdrawn"
)

// PriceLadderWindow is a price ladder window as the price ladder team keeps it.
type PriceLadderWindow struct {
	Code            string
	Label           string
	Summary         string
	DurationMinutes int
	Budget          float64
	Channel         string
	Archived        bool
	ExternalRef     string
	Status          PriceLadderWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderWindow) IsTerminal() bool {
	switch p.Status {
	case PriceLadderWindowStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceLadderWindow) CanMoveTo(next PriceLadderWindowStatus) bool {
	switch p.Status {
	case PriceLadderWindowStatusProposed:
		return next == PriceLadderWindowStatusRejected || next == PriceLadderWindowStatusWithdrawn
	case PriceLadderWindowStatusApproved:
		switch next {
		case PriceLadderWindowStatusRejected, PriceLadderWindowStatusWithdrawn:
			return true
		}
		return false
	case PriceLadderWindowStatusRejected:
		switch next {
		case PriceLadderWindowStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderWindow) MoveTo(next PriceLadderWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderWindow) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PriceLadderWindow) EffectiveTotal() float64 {
	return math.Round((float64(p.DurationMinutes)+p.Budget)*100) / 100
}

func (p *PriceLadderWindow) Copy() *PriceLadderWindow {
	return &PriceLadderWindow{
		Code:            p.Code,
		Label:           p.Label,
		Summary:         p.Summary,
		DurationMinutes: p.DurationMinutes,
		Budget:          p.Budget,
		Channel:         p.Channel,
		Archived:        p.Archived,
		ExternalRef:     p.ExternalRef,
		Status:          p.Status,
	}
}

func (p *PriceLadderWindow) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPriceLadderWindow starts a price ladder window in status proposed.
func NewPriceLadderWindow(code string, label string) *PriceLadderWindow {
	return &PriceLadderWindow{
		Code:            code,
		Label:           label,
		Summary:         "",
		DurationMinutes: 0,
		Budget:          0.0,
		Channel:         "",
		Archived:        false,
		ExternalRef:     "",
		Status:          PriceLadderWindowStatusProposed,
	}
}

// PriceLadderWindowRule is a rule a price ladder window must pass. Check returns its problems, or none.
type PriceLadderWindowRule interface {
	Check(item *PriceLadderWindow) []string
}

type PriceLadderWindowCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderWindowRule = (*PriceLadderWindowCodePrefixRule)(nil)

func (p *PriceLadderWindowCodePrefixRule) Check(item *PriceLadderWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceLadderWindowDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderWindowRule = (*PriceLadderWindowDurationMinutesRangeRule)(nil)

func (p *PriceLadderWindowDurationMinutesRangeRule) Check(item *PriceLadderWindow) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderWindowRequiredCodeRule struct {
	Message string
}

var _ PriceLadderWindowRule = (*PriceLadderWindowRequiredCodeRule)(nil)

func (p *PriceLadderWindowRequiredCodeRule) Check(item *PriceLadderWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderWindowAllowedChannelRule struct {
	Allowed []string
}

var _ PriceLadderWindowRule = (*PriceLadderWindowAllowedChannelRule)(nil)

func (p *PriceLadderWindowAllowedChannelRule) Check(item *PriceLadderWindow) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is not allowed", item.Channel)}
	}
	return []string{}
}

// PriceLadderWindowValidator runs every rule of a price ladder window.
type PriceLadderWindowValidator struct {
	Rules []PriceLadderWindowRule
}

func (p *PriceLadderWindowValidator) Validate(item *PriceLadderWindow) []string {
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

func (p *PriceLadderWindowValidator) RequireValid(item *PriceLadderWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderWindowValidator) ValidateAll(items []*PriceLadderWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderWindowValidator() *PriceLadderWindowValidator {
	return &PriceLadderWindowValidator{
		Rules: []PriceLadderWindowRule{
			&PriceLadderWindowCodePrefixRule{Prefix: "X"},
			&PriceLadderWindowDurationMinutesRangeRule{Min: 64, Max: 255},
			&PriceLadderWindowRequiredCodeRule{Message: "price ladder window needs this field"},
			&PriceLadderWindowAllowedChannelRule{Allowed: []string{"tiered", "capped"}},
		},
	}
}

// ProbePriceLadderWindow runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderWindow() int {
	policy := retry.DefaultPolicy("price-ladder-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePriceLadderWindowCode puts a price ladder window code in its canonical PLW- form.
func NormalizePriceLadderWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLW-") {
		return clean
	}
	return fmt.Sprintf("PLW-%v", strings.ReplaceAll(clean, " ", "-"))
}
