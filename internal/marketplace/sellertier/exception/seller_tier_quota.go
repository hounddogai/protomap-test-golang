package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierQuotaStatus where a seller tier quota is in its life cycle.
type SellerTierQuotaStatus string

const (
	SellerTierQuotaStatusDraft     SellerTierQuotaStatus = "draft"
	SellerTierQuotaStatusPending   SellerTierQuotaStatus = "pending"
	SellerTierQuotaStatusActive    SellerTierQuotaStatus = "active"
	SellerTierQuotaStatusSuspended SellerTierQuotaStatus = "suspended"
	SellerTierQuotaStatusClosed    SellerTierQuotaStatus = "closed"
)

// SellerTierQuota is a seller tier quota as the seller tier team keeps it.
type SellerTierQuota struct {
	Code      string
	Label     string
	Archived  bool
	Budget    float64
	Timezone  string
	Brand     string
	EndsAt    int
	Aisle     string
	UnitPrice float64
	Priority  int
	Status    SellerTierQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierQuota) IsTerminal() bool {
	switch s.Status {
	case SellerTierQuotaStatusClosed:
		return true
	}
	return false
}

func (s *SellerTierQuota) CanMoveTo(next SellerTierQuotaStatus) bool {
	switch s.Status {
	case SellerTierQuotaStatusDraft:
		switch next {
		case SellerTierQuotaStatusClosed:
			return true
		}
		return false
	case SellerTierQuotaStatusPending:
		return next == SellerTierQuotaStatusActive || next == SellerTierQuotaStatusClosed
	case SellerTierQuotaStatusActive:
		switch next {
		case SellerTierQuotaStatusClosed:
			return true
		}
		return false
	case SellerTierQuotaStatusSuspended:
		switch next {
		case SellerTierQuotaStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierQuota) MoveTo(next SellerTierQuotaStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier quota %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SellerTierQuota) AdjustedTotal() float64 {
	return math.Round((s.Budget+float64(s.Priority))*100) / 100
}

func (s *SellerTierQuota) Copy() *SellerTierQuota {
	return &SellerTierQuota{
		Code:      s.Code,
		Label:     s.Label,
		Archived:  s.Archived,
		Budget:    s.Budget,
		Timezone:  s.Timezone,
		Brand:     s.Brand,
		EndsAt:    s.EndsAt,
		Aisle:     s.Aisle,
		UnitPrice: s.UnitPrice,
		Priority:  s.Priority,
		Status:    s.Status,
	}
}

func (s *SellerTierQuota) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSellerTierQuota starts a seller tier quota in status draft.
func NewSellerTierQuota(code string, label string) *SellerTierQuota {
	return &SellerTierQuota{
		Code:      code,
		Label:     label,
		Archived:  false,
		Budget:    0.0,
		Timezone:  "",
		Brand:     "",
		EndsAt:    0,
		Aisle:     "",
		UnitPrice: 0.0,
		Priority:  0,
		Status:    SellerTierQuotaStatusDraft,
	}
}

// SellerTierQuotaRule is a rule a seller tier quota must pass. Check returns its problems, or none.
type SellerTierQuotaRule interface {
	Check(item *SellerTierQuota) []string
}

type SellerTierQuotaLabelLengthRule struct {
	MaxLength int
}

var _ SellerTierQuotaRule = (*SellerTierQuotaLabelLengthRule)(nil)

func (s *SellerTierQuotaLabelLengthRule) Check(item *SellerTierQuota) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierQuotaRequiredTimezoneRule struct {
	Message string
}

var _ SellerTierQuotaRule = (*SellerTierQuotaRequiredTimezoneRule)(nil)

func (s *SellerTierQuotaRequiredTimezoneRule) Check(item *SellerTierQuota) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierQuotaPriorityRangeRule struct {
	Min int
	Max int
}

var _ SellerTierQuotaRule = (*SellerTierQuotaPriorityRangeRule)(nil)

func (s *SellerTierQuotaPriorityRangeRule) Check(item *SellerTierQuota) []string {
	value := item.Priority
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierQuotaCodePrefixRule struct {
	Prefix string
}

var _ SellerTierQuotaRule = (*SellerTierQuotaCodePrefixRule)(nil)

func (s *SellerTierQuotaCodePrefixRule) Check(item *SellerTierQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SellerTierQuotaBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierQuotaRule = (*SellerTierQuotaBudgetRangeRule)(nil)

func (s *SellerTierQuotaBudgetRangeRule) Check(item *SellerTierQuota) []string {
	value := item.Budget
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierQuotaArchivedGuardRule struct {
	Limit float64
}

var _ SellerTierQuotaRule = (*SellerTierQuotaArchivedGuardRule)(nil)

func (s *SellerTierQuotaArchivedGuardRule) Check(item *SellerTierQuota) []string {
	if item.Archived && item.Budget > s.Limit {
		return []string{fmt.Sprintf("budget %v exceeds %v while archived", item.Budget, s.Limit)}
	}
	return []string{}
}

// SellerTierQuotaValidator runs every rule of a seller tier quota.
type SellerTierQuotaValidator struct {
	Rules []SellerTierQuotaRule
}

func (s *SellerTierQuotaValidator) Validate(item *SellerTierQuota) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierQuotaValidator) RequireValid(item *SellerTierQuota) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierQuotaValidator) ValidateAll(items []*SellerTierQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierQuotaValidator() *SellerTierQuotaValidator {
	return &SellerTierQuotaValidator{
		Rules: []SellerTierQuotaRule{
			&SellerTierQuotaLabelLengthRule{MaxLength: 1000},
			&SellerTierQuotaRequiredTimezoneRule{Message: "seller tier quota needs this field"},
			&SellerTierQuotaPriorityRangeRule{Min: 1000, Max: 3600},
			&SellerTierQuotaCodePrefixRule{Prefix: "REF"},
			&SellerTierQuotaBudgetRangeRule{Min: 8.4, Max: 2441.1},
			&SellerTierQuotaArchivedGuardRule{Limit: 2.5},
		},
	}
}

func MergeSellerTierQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSellerTierQuota runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierQuota() int {
	policy := retry.DefaultPolicy("seller-tier-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SellerTierQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.02
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
