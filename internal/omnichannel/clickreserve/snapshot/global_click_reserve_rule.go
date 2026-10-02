package snapshot

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalClickReserveRuleStatus where a global click reserve rule is in its life cycle.
type GlobalClickReserveRuleStatus string

const (
	GlobalClickReserveRuleStatusPlanned    GlobalClickReserveRuleStatus = "planned"
	GlobalClickReserveRuleStatusScheduled  GlobalClickReserveRuleStatus = "scheduled"
	GlobalClickReserveRuleStatusInProgress GlobalClickReserveRuleStatus = "in_progress"
	GlobalClickReserveRuleStatusCompleted  GlobalClickReserveRuleStatus = "completed"
	GlobalClickReserveRuleStatusCancelled  GlobalClickReserveRuleStatus = "cancelled"
)

// GlobalClickReserveRule is a global click reserve rule. Its code is unique within a tenant.
type GlobalClickReserveRule struct {
	Code       string
	Title      string
	WindowDays int
	PromoCode  string
	Revision   int
	Reviewer   string
	Timezone   string
	Status     GlobalClickReserveRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalClickReserveRule) IsTerminal() bool {
	switch g.Status {
	case GlobalClickReserveRuleStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalClickReserveRule) CanMoveTo(next GlobalClickReserveRuleStatus) bool {
	switch g.Status {
	case GlobalClickReserveRuleStatusPlanned:
		switch next {
		case GlobalClickReserveRuleStatusScheduled, GlobalClickReserveRuleStatusCompleted:
			return true
		}
		return false
	case GlobalClickReserveRuleStatusScheduled:
		return next == GlobalClickReserveRuleStatusInProgress || next == GlobalClickReserveRuleStatusCompleted
	case GlobalClickReserveRuleStatusInProgress:
		switch next {
		case GlobalClickReserveRuleStatusCancelled:
			return true
		}
		return false
	case GlobalClickReserveRuleStatusCompleted:
		switch next {
		case GlobalClickReserveRuleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalClickReserveRule) MoveTo(next GlobalClickReserveRuleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global click reserve rule %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.Revision += 1
	return nil
}

func (g *GlobalClickReserveRule) Label() string {
	return fmt.Sprintf("%v (%v)", g.Code, g.Title)
}

func (g *GlobalClickReserveRule) NetValue() float64 {
	return math.Round(float64(g.WindowDays)*float64(g.Revision)*100) / 100
}

func (g *GlobalClickReserveRule) Copy() *GlobalClickReserveRule {
	return &GlobalClickReserveRule{
		Code:       g.Code,
		Title:      g.Title,
		WindowDays: g.WindowDays,
		PromoCode:  g.PromoCode,
		Revision:   g.Revision,
		Reviewer:   g.Reviewer,
		Timezone:   g.Timezone,
		Status:     g.Status,
	}
}

func (g *GlobalClickReserveRule) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalClickReserveRule starts a global click reserve rule in status planned.
func NewGlobalClickReserveRule(code string, title string) *GlobalClickReserveRule {
	return &GlobalClickReserveRule{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		PromoCode:  "",
		Revision:   0,
		Reviewer:   "",
		Timezone:   "",
		Status:     GlobalClickReserveRuleStatusPlanned,
	}
}

// ProbeGlobalClickReserveRule runs the default retry policy against a probe that succeeds late.
func ProbeGlobalClickReserveRule() int {
	policy := retry.DefaultPolicy("global-click-reserve-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// GlobalClickReserveRuleBudgetFit counts how many amounts fit in a budget of 89468.0, in order.
func GlobalClickReserveRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89468.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeGlobalClickReserveRuleCode puts a global click reserve rule code in its canonical GCRR- form.
func NormalizeGlobalClickReserveRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GCRR-") {
		return clean
	}
	return fmt.Sprintf("GCRR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalClickReserveRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
