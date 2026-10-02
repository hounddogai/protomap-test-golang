// Package checkpoint holds the cohort checkpoint records of insights's cohort work, and the rules, stores,
// and calculations around them.
package checkpoint

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortCheckpointStatus where a cohort checkpoint is in its life cycle.
type CohortCheckpointStatus string

const (
	CohortCheckpointStatusCreated   CohortCheckpointStatus = "created"
	CohortCheckpointStatusValidated CohortCheckpointStatus = "validated"
	CohortCheckpointStatusPublished CohortCheckpointStatus = "published"
	CohortCheckpointStatusRetired   CohortCheckpointStatus = "retired"
)

// CohortCheckpoint is one cohort checkpoint, with what the planners need to act on it.
type CohortCheckpoint struct {
	Code         string
	Title        string
	StoreID      string
	LeadTimeDays int
	ReorderPoint int
	Status       CohortCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortCheckpoint) IsTerminal() bool {
	switch c.Status {
	case CohortCheckpointStatusRetired:
		return true
	}
	return false
}

func (c *CohortCheckpoint) CanMoveTo(next CohortCheckpointStatus) bool {
	switch c.Status {
	case CohortCheckpointStatusCreated:
		switch next {
		case CohortCheckpointStatusPublished:
			return true
		}
		return false
	case CohortCheckpointStatusValidated:
		switch next {
		case CohortCheckpointStatusRetired:
			return true
		}
		return false
	case CohortCheckpointStatusPublished:
		switch next {
		case CohortCheckpointStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortCheckpoint) MoveTo(next CohortCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CohortCheckpoint) AdjustedTotal() float64 {
	return math.Round(float64(c.ReorderPoint)*float64(c.LeadTimeDays)*100) / 100
}

func (c *CohortCheckpoint) Copy() *CohortCheckpoint {
	return &CohortCheckpoint{
		Code:         c.Code,
		Title:        c.Title,
		StoreID:      c.StoreID,
		LeadTimeDays: c.LeadTimeDays,
		ReorderPoint: c.ReorderPoint,
		Status:       c.Status,
	}
}

func (c *CohortCheckpoint) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCohortCheckpoint starts a cohort checkpoint in status created.
func NewCohortCheckpoint(code string, title string) *CohortCheckpoint {
	return &CohortCheckpoint{
		Code:         code,
		Title:        title,
		StoreID:      "",
		LeadTimeDays: 0,
		ReorderPoint: 0,
		Status:       CohortCheckpointStatusCreated,
	}
}

// CohortCheckpointRule is a rule a cohort checkpoint must pass. Check returns its problems, or none.
type CohortCheckpointRule interface {
	Check(item *CohortCheckpoint) []string
}

type CohortCheckpointCodePrefixRule struct {
	Prefix string
}

var _ CohortCheckpointRule = (*CohortCheckpointCodePrefixRule)(nil)

func (c *CohortCheckpointCodePrefixRule) Check(item *CohortCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ CohortCheckpointRule = (*CohortCheckpointCodeLengthRule)(nil)

func (c *CohortCheckpointCodeLengthRule) Check(item *CohortCheckpoint) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortCheckpointLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ CohortCheckpointRule = (*CohortCheckpointLeadTimeDaysRangeRule)(nil)

func (c *CohortCheckpointLeadTimeDaysRangeRule) Check(item *CohortCheckpoint) []string {
	value := item.LeadTimeDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortCheckpointReorderPointRangeRule struct {
	Min int
	Max int
}

var _ CohortCheckpointRule = (*CohortCheckpointReorderPointRangeRule)(nil)

func (c *CohortCheckpointReorderPointRangeRule) Check(item *CohortCheckpoint) []string {
	value := item.ReorderPoint
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CohortCheckpointValidator runs every rule of a cohort checkpoint.
type CohortCheckpointValidator struct {
	Rules []CohortCheckpointRule
}

func (c *CohortCheckpointValidator) Validate(item *CohortCheckpoint) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortCheckpointValidator) RequireValid(item *CohortCheckpoint) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortCheckpointValidator) ValidateAll(items []*CohortCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortCheckpointValidator() *CohortCheckpointValidator {
	return &CohortCheckpointValidator{
		Rules: []CohortCheckpointRule{
			&CohortCheckpointCodePrefixRule{Prefix: "ACM"},
			&CohortCheckpointCodeLengthRule{MaxLength: 64},
			&CohortCheckpointLeadTimeDaysRangeRule{Min: 32, Max: 80},
			&CohortCheckpointReorderPointRangeRule{Min: 3600, Max: 3600},
		},
	}
}

// ProbeCohortCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeCohortCheckpoint() int {
	policy := retry.DefaultPolicy("cohort-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CohortCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
