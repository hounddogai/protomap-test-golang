package threshold

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalSettlementSummaryStatus where a regional settlement summary is in its life cycle.
type RegionalSettlementSummaryStatus string

const (
	RegionalSettlementSummaryStatusNew     RegionalSettlementSummaryStatus = "new"
	RegionalSettlementSummaryStatusQueued  RegionalSettlementSummaryStatus = "queued"
	RegionalSettlementSummaryStatusRunning RegionalSettlementSummaryStatus = "running"
	RegionalSettlementSummaryStatusDone    RegionalSettlementSummaryStatus = "done"
	RegionalSettlementSummaryStatusFailed  RegionalSettlementSummaryStatus = "failed"
)

// RegionalSettlementSummary is a regional settlement summary. Its code is unique within a tenant.
type RegionalSettlementSummary struct {
	Code      string
	Label     string
	OwnerID   string
	Timezone  string
	Ceiling   float64
	Cost      float64
	StartsAt  int
	Retries   int
	ExpiresAt int
	BatchSize int
	EndsAt    int
	Status    RegionalSettlementSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalSettlementSummary) IsTerminal() bool {
	switch r.Status {
	case RegionalSettlementSummaryStatusFailed:
		return true
	}
	return false
}

func (r *RegionalSettlementSummary) CanMoveTo(next RegionalSettlementSummaryStatus) bool {
	switch r.Status {
	case RegionalSettlementSummaryStatusNew:
		switch next {
		case RegionalSettlementSummaryStatusDone:
			return true
		}
		return false
	case RegionalSettlementSummaryStatusQueued:
		switch next {
		case RegionalSettlementSummaryStatusRunning, RegionalSettlementSummaryStatusDone:
			return true
		}
		return false
	case RegionalSettlementSummaryStatusRunning:
		switch next {
		case RegionalSettlementSummaryStatusDone, RegionalSettlementSummaryStatusFailed:
			return true
		}
		return false
	case RegionalSettlementSummaryStatusDone:
		return next == RegionalSettlementSummaryStatusFailed
	}
	return false
}

func (r *RegionalSettlementSummary) MoveTo(next RegionalSettlementSummaryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional settlement summary %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalSettlementSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional settlement summary", r.Code)
}

func (r *RegionalSettlementSummary) AdjustedExposure() float64 {
	return math.Round((float64(r.BatchSize)+r.Cost)*100) / 100
}

func (r *RegionalSettlementSummary) Copy() *RegionalSettlementSummary {
	return &RegionalSettlementSummary{
		Code:      r.Code,
		Label:     r.Label,
		OwnerID:   r.OwnerID,
		Timezone:  r.Timezone,
		Ceiling:   r.Ceiling,
		Cost:      r.Cost,
		StartsAt:  r.StartsAt,
		Retries:   r.Retries,
		ExpiresAt: r.ExpiresAt,
		BatchSize: r.BatchSize,
		EndsAt:    r.EndsAt,
		Status:    r.Status,
	}
}

func (r *RegionalSettlementSummary) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalSettlementSummary starts a regional settlement summary in status new.
func NewRegionalSettlementSummary(code string, label string) *RegionalSettlementSummary {
	return &RegionalSettlementSummary{
		Code:      code,
		Label:     label,
		OwnerID:   "",
		Timezone:  "",
		Ceiling:   0.0,
		Cost:      0.0,
		StartsAt:  0,
		Retries:   0,
		ExpiresAt: 0,
		BatchSize: 0,
		EndsAt:    0,
		Status:    RegionalSettlementSummaryStatusNew,
	}
}

// RegionalSettlementSummaryRule is a rule a regional settlement summary must pass. Check returns its
// problems, or none.
type RegionalSettlementSummaryRule interface {
	Check(item *RegionalSettlementSummary) []string
}

type RegionalSettlementSummaryWindowRule struct {
	MaxSpan int
}

var _ RegionalSettlementSummaryRule = (*RegionalSettlementSummaryWindowRule)(nil)

func (r *RegionalSettlementSummaryWindowRule) Check(item *RegionalSettlementSummary) []string {
	if item.StartsAt > item.EndsAt {
		return []string{"starts at is after ends at"}
	}
	if r.MaxSpan > 0 && item.EndsAt-item.StartsAt > r.MaxSpan {
		return []string{fmt.Sprintf("spans more than %v seconds", r.MaxSpan)}
	}
	return []string{}
}

type RegionalSettlementSummaryCodeLengthRule struct {
	MaxLength int
}

var _ RegionalSettlementSummaryRule = (*RegionalSettlementSummaryCodeLengthRule)(nil)

func (r *RegionalSettlementSummaryCodeLengthRule) Check(item *RegionalSettlementSummary) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalSettlementSummaryRequiredOwnerIDRule struct {
	Message string
}

var _ RegionalSettlementSummaryRule = (*RegionalSettlementSummaryRequiredOwnerIDRule)(nil)

func (r *RegionalSettlementSummaryRequiredOwnerIDRule) Check(item *RegionalSettlementSummary) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalSettlementSummaryLabelLengthRule struct {
	MaxLength int
}

var _ RegionalSettlementSummaryRule = (*RegionalSettlementSummaryLabelLengthRule)(nil)

func (r *RegionalSettlementSummaryLabelLengthRule) Check(item *RegionalSettlementSummary) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalSettlementSummaryValidator runs every rule of a regional settlement summary.
type RegionalSettlementSummaryValidator struct {
	Rules []RegionalSettlementSummaryRule
}

func (r *RegionalSettlementSummaryValidator) Validate(item *RegionalSettlementSummary) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalSettlementSummaryValidator) RequireValid(item *RegionalSettlementSummary) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalSettlementSummaryValidator) ValidateAll(items []*RegionalSettlementSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalSettlementSummaryValidator() *RegionalSettlementSummaryValidator {
	return &RegionalSettlementSummaryValidator{
		Rules: []RegionalSettlementSummaryRule{
			&RegionalSettlementSummaryWindowRule{MaxSpan: 255},
			&RegionalSettlementSummaryCodeLengthRule{MaxLength: 255},
			&RegionalSettlementSummaryRequiredOwnerIDRule{Message: "regional settlement summary needs a value"},
			&RegionalSettlementSummaryLabelLengthRule{MaxLength: 86400},
		},
	}
}

func RegionalSettlementSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func RegionalSettlementSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.68
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeRegionalSettlementSummary runs the default retry policy against a probe that succeeds late.
func ProbeRegionalSettlementSummary() int {
	policy := retry.DefaultPolicy("regional-settlement-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RegionalSettlementSummaryBudgetFit counts how many amounts fit in a budget of 96283.0, in order.
func RegionalSettlementSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 96283.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
