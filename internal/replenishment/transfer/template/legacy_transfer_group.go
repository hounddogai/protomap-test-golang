package template

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyTransferGroupStatus where a legacy transfer group is in its life cycle.
type LegacyTransferGroupStatus string

const (
	LegacyTransferGroupStatusProposed  LegacyTransferGroupStatus = "proposed"
	LegacyTransferGroupStatusApproved  LegacyTransferGroupStatus = "approved"
	LegacyTransferGroupStatusRejected  LegacyTransferGroupStatus = "rejected"
	LegacyTransferGroupStatusWithdrawn LegacyTransferGroupStatus = "withdrawn"
)

// LegacyTransferGroup is a legacy transfer group. Its code is unique within a tenant.
type LegacyTransferGroup struct {
	Code      string
	Label     string
	SKU       string
	Score     float64
	Name      string
	Currency  string
	GraceDays int
	Notes     string
	EndsAt    int
	Checksum  string
	Status    LegacyTransferGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyTransferGroup) IsTerminal() bool {
	switch l.Status {
	case LegacyTransferGroupStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyTransferGroup) CanMoveTo(next LegacyTransferGroupStatus) bool {
	switch l.Status {
	case LegacyTransferGroupStatusProposed:
		return next == LegacyTransferGroupStatusRejected
	case LegacyTransferGroupStatusApproved:
		switch next {
		case LegacyTransferGroupStatusRejected:
			return true
		}
		return false
	case LegacyTransferGroupStatusRejected:
		switch next {
		case LegacyTransferGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyTransferGroup) MoveTo(next LegacyTransferGroupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy transfer group %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyTransferGroup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LegacyTransferGroup) ProjectedTotal() float64 {
	return math.Round((float64(l.GraceDays)+float64(l.EndsAt))*100) / 100
}

func (l *LegacyTransferGroup) Copy() *LegacyTransferGroup {
	return &LegacyTransferGroup{
		Code:      l.Code,
		Label:     l.Label,
		SKU:       l.SKU,
		Score:     l.Score,
		Name:      l.Name,
		Currency:  l.Currency,
		GraceDays: l.GraceDays,
		Notes:     l.Notes,
		EndsAt:    l.EndsAt,
		Checksum:  l.Checksum,
		Status:    l.Status,
	}
}

func (l *LegacyTransferGroup) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLegacyTransferGroup starts a legacy transfer group in status proposed.
func NewLegacyTransferGroup(code string, label string) *LegacyTransferGroup {
	return &LegacyTransferGroup{
		Code:      code,
		Label:     label,
		SKU:       "",
		Score:     0.0,
		Name:      "",
		Currency:  "",
		GraceDays: 0,
		Notes:     "",
		EndsAt:    0,
		Checksum:  "",
		Status:    LegacyTransferGroupStatusProposed,
	}
}

// LegacyTransferGroupRule is a rule a legacy transfer group must pass. Check returns its problems, or none.
type LegacyTransferGroupRule interface {
	Check(item *LegacyTransferGroup) []string
}

type LegacyTransferGroupGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ LegacyTransferGroupRule = (*LegacyTransferGroupGraceDaysRangeRule)(nil)

func (l *LegacyTransferGroupGraceDaysRangeRule) Check(item *LegacyTransferGroup) []string {
	value := item.GraceDays
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyTransferGroupRequiredSKURule struct {
	Message string
}

var _ LegacyTransferGroupRule = (*LegacyTransferGroupRequiredSKURule)(nil)

func (l *LegacyTransferGroupRequiredSKURule) Check(item *LegacyTransferGroup) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyTransferGroupCodePrefixRule struct {
	Prefix string
}

var _ LegacyTransferGroupRule = (*LegacyTransferGroupCodePrefixRule)(nil)

func (l *LegacyTransferGroupCodePrefixRule) Check(item *LegacyTransferGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyTransferGroupRequiredNameRule struct {
	Message string
}

var _ LegacyTransferGroupRule = (*LegacyTransferGroupRequiredNameRule)(nil)

func (l *LegacyTransferGroupRequiredNameRule) Check(item *LegacyTransferGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyTransferGroupSKULengthRule struct {
	MaxLength int
}

var _ LegacyTransferGroupRule = (*LegacyTransferGroupSKULengthRule)(nil)

func (l *LegacyTransferGroupSKULengthRule) Check(item *LegacyTransferGroup) []string {
	size := len(item.SKU)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyTransferGroupValidator runs every rule of a legacy transfer group.
type LegacyTransferGroupValidator struct {
	Rules []LegacyTransferGroupRule
}

func (l *LegacyTransferGroupValidator) Validate(item *LegacyTransferGroup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LegacyTransferGroupValidator) RequireValid(item *LegacyTransferGroup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyTransferGroupValidator) ValidateAll(items []*LegacyTransferGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyTransferGroupValidator() *LegacyTransferGroupValidator {
	return &LegacyTransferGroupValidator{
		Rules: []LegacyTransferGroupRule{
			&LegacyTransferGroupGraceDaysRangeRule{Min: 255, Max: 86400},
			&LegacyTransferGroupRequiredSKURule{Message: "legacy transfer group needs this field"},
			&LegacyTransferGroupCodePrefixRule{Prefix: "REF"},
			&LegacyTransferGroupRequiredNameRule{Message: "legacy transfer group needs an entry"},
			&LegacyTransferGroupSKULengthRule{MaxLength: 3600},
		},
	}
}

// ClassifyLegacyTransferGroup names the band a legacy transfer group score falls in.
func ClassifyLegacyTransferGroup(score float64) string {
	if score < 19.3 {
		return "ok"
	}
	if score < 94.2 {
		return "low"
	}
	return "medium"
}

// LegacyTransferGroupBudgetFit counts how many amounts fit in a budget of 89615.0, in order.
func LegacyTransferGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89615.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLegacyTransferGroup runs the default retry policy against a probe that succeeds late.
func ProbeLegacyTransferGroup() int {
	policy := retry.DefaultPolicy("legacy-transfer-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
