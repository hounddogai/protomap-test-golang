// Package lenientupliftquota holds the regional uplift quota records of insights's uplift work, and the
// rules, stores, and calculations around them.
package lenientupliftquota

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalUpliftQuotaStatus where a regional uplift quota is in its life cycle.
type RegionalUpliftQuotaStatus string

const (
	RegionalUpliftQuotaStatusIdle     RegionalUpliftQuotaStatus = "idle"
	RegionalUpliftQuotaStatusWarming  RegionalUpliftQuotaStatus = "warming"
	RegionalUpliftQuotaStatusReady    RegionalUpliftQuotaStatus = "ready"
	RegionalUpliftQuotaStatusDraining RegionalUpliftQuotaStatus = "draining"
	RegionalUpliftQuotaStatusStopped  RegionalUpliftQuotaStatus = "stopped"
)

// RegionalUpliftQuota is a regional uplift quota. Its code is unique within a tenant.
type RegionalUpliftQuota struct {
	Code       string
	Label      string
	Priority   int
	Phone      string
	Maximum    float64
	GraceDays  int
	StartsAt   int
	Minimum    float64
	FloorValue float64
	Visible    bool
	Status     RegionalUpliftQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalUpliftQuota) IsTerminal() bool {
	switch r.Status {
	case RegionalUpliftQuotaStatusStopped:
		return true
	}
	return false
}

func (r *RegionalUpliftQuota) CanMoveTo(next RegionalUpliftQuotaStatus) bool {
	switch r.Status {
	case RegionalUpliftQuotaStatusIdle:
		return next == RegionalUpliftQuotaStatusStopped
	case RegionalUpliftQuotaStatusWarming:
		return next == RegionalUpliftQuotaStatusStopped
	case RegionalUpliftQuotaStatusReady:
		switch next {
		case RegionalUpliftQuotaStatusDraining:
			return true
		}
		return false
	case RegionalUpliftQuotaStatusDraining:
		return next == RegionalUpliftQuotaStatusStopped
	}
	return false
}

func (r *RegionalUpliftQuota) MoveTo(next RegionalUpliftQuotaStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional uplift quota %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalUpliftQuota) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RegionalUpliftQuota) WeightedExposure() float64 {
	return math.Round((float64(r.Priority)-r.Maximum)*100) / 100
}

func (r *RegionalUpliftQuota) Copy() *RegionalUpliftQuota {
	return &RegionalUpliftQuota{
		Code:       r.Code,
		Label:      r.Label,
		Priority:   r.Priority,
		Phone:      r.Phone,
		Maximum:    r.Maximum,
		GraceDays:  r.GraceDays,
		StartsAt:   r.StartsAt,
		Minimum:    r.Minimum,
		FloorValue: r.FloorValue,
		Visible:    r.Visible,
		Status:     r.Status,
	}
}

func (r *RegionalUpliftQuota) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalUpliftQuota starts a regional uplift quota in status idle.
func NewRegionalUpliftQuota(code string, label string) *RegionalUpliftQuota {
	return &RegionalUpliftQuota{
		Code:       code,
		Label:      label,
		Priority:   0,
		Phone:      "",
		Maximum:    0.0,
		GraceDays:  0,
		StartsAt:   0,
		Minimum:    0.0,
		FloorValue: 0.0,
		Visible:    false,
		Status:     RegionalUpliftQuotaStatusIdle,
	}
}

// RegionalUpliftQuotaRule is a rule a regional uplift quota must pass. Check returns its problems, or none.
type RegionalUpliftQuotaRule interface {
	Check(item *RegionalUpliftQuota) []string
}

type RegionalUpliftQuotaStartsAtRangeRule struct {
	Min int
	Max int
}

var _ RegionalUpliftQuotaRule = (*RegionalUpliftQuotaStartsAtRangeRule)(nil)

func (r *RegionalUpliftQuotaStartsAtRangeRule) Check(item *RegionalUpliftQuota) []string {
	value := item.StartsAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalUpliftQuotaAllowedCodeRule struct {
	Allowed []string
}

var _ RegionalUpliftQuotaRule = (*RegionalUpliftQuotaAllowedCodeRule)(nil)

func (r *RegionalUpliftQuotaAllowedCodeRule) Check(item *RegionalUpliftQuota) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type RegionalUpliftQuotaRequiredPhoneRule struct {
	Message string
}

var _ RegionalUpliftQuotaRule = (*RegionalUpliftQuotaRequiredPhoneRule)(nil)

func (r *RegionalUpliftQuotaRequiredPhoneRule) Check(item *RegionalUpliftQuota) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalUpliftQuotaValidator runs every rule of a regional uplift quota.
type RegionalUpliftQuotaValidator struct {
	Rules []RegionalUpliftQuotaRule
}

func (r *RegionalUpliftQuotaValidator) Validate(item *RegionalUpliftQuota) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalUpliftQuotaValidator) RequireValid(item *RegionalUpliftQuota) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalUpliftQuotaValidator) ValidateAll(items []*RegionalUpliftQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalUpliftQuotaValidator() *RegionalUpliftQuotaValidator {
	return &RegionalUpliftQuotaValidator{
		Rules: []RegionalUpliftQuotaRule{
			&RegionalUpliftQuotaStartsAtRangeRule{Min: 80, Max: 86400},
			&RegionalUpliftQuotaAllowedCodeRule{Allowed: []string{"weighted", "strict"}},
			&RegionalUpliftQuotaRequiredPhoneRule{Message: "regional uplift quota needs an entry"},
		},
	}
}

func RegionalUpliftQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func RegionalUpliftQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
