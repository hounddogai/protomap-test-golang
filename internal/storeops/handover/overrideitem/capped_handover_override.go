// Package overrideitem holds the capped handover override records of storeops's handover work, and the rules,
// stores, and calculations around them.
package overrideitem

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedHandoverOverrideStatus where a capped handover override is in its life cycle.
type CappedHandoverOverrideStatus string

const (
	CappedHandoverOverrideStatusPlanned    CappedHandoverOverrideStatus = "planned"
	CappedHandoverOverrideStatusScheduled  CappedHandoverOverrideStatus = "scheduled"
	CappedHandoverOverrideStatusInProgress CappedHandoverOverrideStatus = "in_progress"
	CappedHandoverOverrideStatusCompleted  CappedHandoverOverrideStatus = "completed"
	CappedHandoverOverrideStatusCancelled  CappedHandoverOverrideStatus = "cancelled"
)

// CappedHandoverOverride is one capped handover override, with what the planners need to act on it.
type CappedHandoverOverride struct {
	Code        string
	Name        string
	Description string
	Pinned      bool
	EndsAt      int
	Channel     string
	Status      CappedHandoverOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedHandoverOverride) IsTerminal() bool {
	switch c.Status {
	case CappedHandoverOverrideStatusCancelled:
		return true
	}
	return false
}

func (c *CappedHandoverOverride) CanMoveTo(next CappedHandoverOverrideStatus) bool {
	switch c.Status {
	case CappedHandoverOverrideStatusPlanned:
		switch next {
		case CappedHandoverOverrideStatusInProgress:
			return true
		}
		return false
	case CappedHandoverOverrideStatusScheduled:
		switch next {
		case CappedHandoverOverrideStatusInProgress:
			return true
		}
		return false
	case CappedHandoverOverrideStatusInProgress:
		switch next {
		case CappedHandoverOverrideStatusCompleted, CappedHandoverOverrideStatusCancelled:
			return true
		}
		return false
	case CappedHandoverOverrideStatusCompleted:
		return next == CappedHandoverOverrideStatusCancelled
	}
	return false
}

func (c *CappedHandoverOverride) MoveTo(next CappedHandoverOverrideStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped handover override %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedHandoverOverride) Label() string {
	return fmt.Sprintf("%v %v", "capped handover override", c.Code)
}

func (c *CappedHandoverOverride) MeasuredValue() float64 {
	return float64(c.EndsAt)
}

func (c *CappedHandoverOverride) Copy() *CappedHandoverOverride {
	return &CappedHandoverOverride{
		Code:        c.Code,
		Name:        c.Name,
		Description: c.Description,
		Pinned:      c.Pinned,
		EndsAt:      c.EndsAt,
		Channel:     c.Channel,
		Status:      c.Status,
	}
}

func (c *CappedHandoverOverride) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCappedHandoverOverride starts a capped handover override in status planned.
func NewCappedHandoverOverride(code string, name string) *CappedHandoverOverride {
	return &CappedHandoverOverride{
		Code:        code,
		Name:        name,
		Description: "",
		Pinned:      false,
		EndsAt:      0,
		Channel:     "",
		Status:      CappedHandoverOverrideStatusPlanned,
	}
}

// CappedHandoverOverrideRule is a rule a capped handover override must pass. Check returns its problems, or
// none.
type CappedHandoverOverrideRule interface {
	Check(item *CappedHandoverOverride) []string
}

type CappedHandoverOverrideAllowedChannelRule struct {
	Allowed []string
}

var _ CappedHandoverOverrideRule = (*CappedHandoverOverrideAllowedChannelRule)(nil)

func (c *CappedHandoverOverrideAllowedChannelRule) Check(item *CappedHandoverOverride) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is inconsistent", item.Channel)}
	}
	return []string{}
}

type CappedHandoverOverrideCodePrefixRule struct {
	Prefix string
}

var _ CappedHandoverOverrideRule = (*CappedHandoverOverrideCodePrefixRule)(nil)

func (c *CappedHandoverOverrideCodePrefixRule) Check(item *CappedHandoverOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedHandoverOverrideRequiredDescriptionRule struct {
	Message string
}

var _ CappedHandoverOverrideRule = (*CappedHandoverOverrideRequiredDescriptionRule)(nil)

func (c *CappedHandoverOverrideRequiredDescriptionRule) Check(item *CappedHandoverOverride) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedHandoverOverrideRequiredCodeRule struct {
	Message string
}

var _ CappedHandoverOverrideRule = (*CappedHandoverOverrideRequiredCodeRule)(nil)

func (c *CappedHandoverOverrideRequiredCodeRule) Check(item *CappedHandoverOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedHandoverOverrideNameLengthRule struct {
	MaxLength int
}

var _ CappedHandoverOverrideRule = (*CappedHandoverOverrideNameLengthRule)(nil)

func (c *CappedHandoverOverrideNameLengthRule) Check(item *CappedHandoverOverride) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedHandoverOverrideValidator runs every rule of a capped handover override.
type CappedHandoverOverrideValidator struct {
	Rules []CappedHandoverOverrideRule
}

func (c *CappedHandoverOverrideValidator) Validate(item *CappedHandoverOverride) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedHandoverOverrideValidator) RequireValid(item *CappedHandoverOverride) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedHandoverOverrideValidator) ValidateAll(items []*CappedHandoverOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedHandoverOverrideValidator() *CappedHandoverOverrideValidator {
	return &CappedHandoverOverrideValidator{
		Rules: []CappedHandoverOverrideRule{
			&CappedHandoverOverrideAllowedChannelRule{Allowed: []string{"strict", "global"}},
			&CappedHandoverOverrideCodePrefixRule{Prefix: "X"},
			&CappedHandoverOverrideRequiredDescriptionRule{Message: "capped handover override needs this field"},
			&CappedHandoverOverrideRequiredCodeRule{Message: "capped handover override needs a value"},
			&CappedHandoverOverrideNameLengthRule{MaxLength: 1000},
		},
	}
}

// ClassifyCappedHandoverOverride names the band a capped handover override score falls in.
func ClassifyCappedHandoverOverride(score float64) string {
	if score < 51.2 {
		return "watch"
	}
	if score < 56.5 {
		return "medium"
	}
	if score < 61.3 {
		return "ok"
	}
	return "high"
}

// CappedHandoverOverrideBudgetFit counts how many amounts fit in a budget of 46044.0, in order.
func CappedHandoverOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46044.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCappedHandoverOverride runs the default retry policy against a probe that succeeds late.
func ProbeCappedHandoverOverride() int {
	policy := retry.DefaultPolicy("capped-handover-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
