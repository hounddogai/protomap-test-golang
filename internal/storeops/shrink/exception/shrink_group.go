package exception

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkGroupStatus where a shrink group is in its life cycle.
type ShrinkGroupStatus string

const (
	ShrinkGroupStatusPlanned    ShrinkGroupStatus = "planned"
	ShrinkGroupStatusScheduled  ShrinkGroupStatus = "scheduled"
	ShrinkGroupStatusInProgress ShrinkGroupStatus = "in_progress"
	ShrinkGroupStatusCompleted  ShrinkGroupStatus = "completed"
	ShrinkGroupStatusCancelled  ShrinkGroupStatus = "cancelled"
)

// ShrinkGroup is the record of a shrink group and its current status.
type ShrinkGroup struct {
	Code        string
	Name        string
	Description string
	MarginRate  float64
	PackSize    int
	Country     string
	Capacity    int
	CreatedAt   int
	SKU         string
	OwnerID     string
	Segment     string
	Status      ShrinkGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkGroup) IsTerminal() bool {
	switch s.Status {
	case ShrinkGroupStatusCancelled:
		return true
	}
	return false
}

func (s *ShrinkGroup) CanMoveTo(next ShrinkGroupStatus) bool {
	switch s.Status {
	case ShrinkGroupStatusPlanned:
		switch next {
		case ShrinkGroupStatusScheduled:
			return true
		}
		return false
	case ShrinkGroupStatusScheduled:
		return next == ShrinkGroupStatusCompleted
	case ShrinkGroupStatusInProgress:
		switch next {
		case ShrinkGroupStatusCompleted, ShrinkGroupStatusCancelled:
			return true
		}
		return false
	case ShrinkGroupStatusCompleted:
		return next == ShrinkGroupStatusCancelled
	}
	return false
}

func (s *ShrinkGroup) MoveTo(next ShrinkGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkGroup) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ShrinkGroup) NetExposure() float64 {
	return math.Round((s.MarginRate-float64(s.Capacity))*100) / 100
}

func (s *ShrinkGroup) Copy() *ShrinkGroup {
	return &ShrinkGroup{
		Code:        s.Code,
		Name:        s.Name,
		Description: s.Description,
		MarginRate:  s.MarginRate,
		PackSize:    s.PackSize,
		Country:     s.Country,
		Capacity:    s.Capacity,
		CreatedAt:   s.CreatedAt,
		SKU:         s.SKU,
		OwnerID:     s.OwnerID,
		Segment:     s.Segment,
		Status:      s.Status,
	}
}

func (s *ShrinkGroup) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewShrinkGroup starts a shrink group in status planned.
func NewShrinkGroup(code string, name string) *ShrinkGroup {
	return &ShrinkGroup{
		Code:        code,
		Name:        name,
		Description: "",
		MarginRate:  0.0,
		PackSize:    0,
		Country:     "",
		Capacity:    0,
		CreatedAt:   0,
		SKU:         "",
		OwnerID:     "",
		Segment:     "",
		Status:      ShrinkGroupStatusPlanned,
	}
}

// ShrinkGroupRule is a rule a shrink group must pass. Check returns its problems, or none.
type ShrinkGroupRule interface {
	Check(item *ShrinkGroup) []string
}

type ShrinkGroupCountryLengthRule struct {
	MaxLength int
}

var _ ShrinkGroupRule = (*ShrinkGroupCountryLengthRule)(nil)

func (s *ShrinkGroupCountryLengthRule) Check(item *ShrinkGroup) []string {
	size := len(item.Country)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkGroupNameLengthRule struct {
	MaxLength int
}

var _ ShrinkGroupRule = (*ShrinkGroupNameLengthRule)(nil)

func (s *ShrinkGroupNameLengthRule) Check(item *ShrinkGroup) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkGroupRequiredCodeRule struct {
	Message string
}

var _ ShrinkGroupRule = (*ShrinkGroupRequiredCodeRule)(nil)

func (s *ShrinkGroupRequiredCodeRule) Check(item *ShrinkGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkGroupCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkGroupRule = (*ShrinkGroupCodeLengthRule)(nil)

func (s *ShrinkGroupCodeLengthRule) Check(item *ShrinkGroup) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkGroupValidator runs every rule of a shrink group.
type ShrinkGroupValidator struct {
	Rules []ShrinkGroupRule
}

func (s *ShrinkGroupValidator) Validate(item *ShrinkGroup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkGroupValidator) RequireValid(item *ShrinkGroup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkGroupValidator) ValidateAll(items []*ShrinkGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkGroupValidator() *ShrinkGroupValidator {
	return &ShrinkGroupValidator{
		Rules: []ShrinkGroupRule{
			&ShrinkGroupCountryLengthRule{MaxLength: 1000},
			&ShrinkGroupNameLengthRule{MaxLength: 3600},
			&ShrinkGroupRequiredCodeRule{Message: "shrink group needs this field"},
			&ShrinkGroupCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ClassifyShrinkGroup names the band a shrink group score falls in.
func ClassifyShrinkGroup(score float64) string {
	if score < 27.0 {
		return "medium"
	}
	if score < 56.5 {
		return "high"
	}
	if score < 61.8 {
		return "minimal"
	}
	if score < 67.4 {
		return "watch"
	}
	return "ok"
}

// ShrinkGroupBudgetFit counts how many amounts fit in a budget of 16803.0, in order.
func ShrinkGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16803.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeShrinkGroup runs the default retry policy against a probe that succeeds late.
func ProbeShrinkGroup() int {
	policy := retry.DefaultPolicy("shrink-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ShrinkGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
