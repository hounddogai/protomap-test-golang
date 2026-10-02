package rollup

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalRemittanceSummaryStatus where a regional remittance summary is in its life cycle.
type RegionalRemittanceSummaryStatus string

const (
	RegionalRemittanceSummaryStatusDraft     RegionalRemittanceSummaryStatus = "draft"
	RegionalRemittanceSummaryStatusPending   RegionalRemittanceSummaryStatus = "pending"
	RegionalRemittanceSummaryStatusActive    RegionalRemittanceSummaryStatus = "active"
	RegionalRemittanceSummaryStatusSuspended RegionalRemittanceSummaryStatus = "suspended"
	RegionalRemittanceSummaryStatusClosed    RegionalRemittanceSummaryStatus = "closed"
)

// RegionalRemittanceSummary is the record of a regional remittance summary and its current status.
type RegionalRemittanceSummary struct {
	Code        string
	Title       string
	ExternalRef string
	UpdatedAt   int
	FloorValue  float64
	Approved    bool
	Status      RegionalRemittanceSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalRemittanceSummary) IsTerminal() bool {
	switch r.Status {
	case RegionalRemittanceSummaryStatusClosed:
		return true
	}
	return false
}

func (r *RegionalRemittanceSummary) CanMoveTo(next RegionalRemittanceSummaryStatus) bool {
	switch r.Status {
	case RegionalRemittanceSummaryStatusDraft:
		switch next {
		case RegionalRemittanceSummaryStatusPending, RegionalRemittanceSummaryStatusClosed:
			return true
		}
		return false
	case RegionalRemittanceSummaryStatusPending:
		return next == RegionalRemittanceSummaryStatusSuspended || next == RegionalRemittanceSummaryStatusClosed
	case RegionalRemittanceSummaryStatusActive:
		switch next {
		case RegionalRemittanceSummaryStatusClosed:
			return true
		}
		return false
	case RegionalRemittanceSummaryStatusSuspended:
		switch next {
		case RegionalRemittanceSummaryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalRemittanceSummary) MoveTo(next RegionalRemittanceSummaryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional remittance summary %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalRemittanceSummary) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RegionalRemittanceSummary) EffectiveVolume() float64 {
	return math.Round((float64(r.UpdatedAt)-r.FloorValue)*100) / 100
}

func (r *RegionalRemittanceSummary) Copy() *RegionalRemittanceSummary {
	return &RegionalRemittanceSummary{
		Code:        r.Code,
		Title:       r.Title,
		ExternalRef: r.ExternalRef,
		UpdatedAt:   r.UpdatedAt,
		FloorValue:  r.FloorValue,
		Approved:    r.Approved,
		Status:      r.Status,
	}
}

func (r *RegionalRemittanceSummary) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRegionalRemittanceSummary starts a regional remittance summary in status draft.
func NewRegionalRemittanceSummary(code string, title string) *RegionalRemittanceSummary {
	return &RegionalRemittanceSummary{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		UpdatedAt:   0,
		FloorValue:  0.0,
		Approved:    false,
		Status:      RegionalRemittanceSummaryStatusDraft,
	}
}

// RegionalRemittanceSummaryRule is a rule a regional remittance summary must pass. Check returns its
// problems, or none.
type RegionalRemittanceSummaryRule interface {
	Check(item *RegionalRemittanceSummary) []string
}

type RegionalRemittanceSummaryTitleLengthRule struct {
	MaxLength int
}

var _ RegionalRemittanceSummaryRule = (*RegionalRemittanceSummaryTitleLengthRule)(nil)

func (r *RegionalRemittanceSummaryTitleLengthRule) Check(item *RegionalRemittanceSummary) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalRemittanceSummaryApprovedGuardRule struct {
	Limit int
}

var _ RegionalRemittanceSummaryRule = (*RegionalRemittanceSummaryApprovedGuardRule)(nil)

func (r *RegionalRemittanceSummaryApprovedGuardRule) Check(item *RegionalRemittanceSummary) []string {
	if item.Approved && item.UpdatedAt > r.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while approved", item.UpdatedAt, r.Limit)}
	}
	return []string{}
}

type RegionalRemittanceSummaryCodeLengthRule struct {
	MaxLength int
}

var _ RegionalRemittanceSummaryRule = (*RegionalRemittanceSummaryCodeLengthRule)(nil)

func (r *RegionalRemittanceSummaryCodeLengthRule) Check(item *RegionalRemittanceSummary) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalRemittanceSummaryUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RegionalRemittanceSummaryRule = (*RegionalRemittanceSummaryUpdatedAtRangeRule)(nil)

func (r *RegionalRemittanceSummaryUpdatedAtRangeRule) Check(item *RegionalRemittanceSummary) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

// RegionalRemittanceSummaryValidator runs every rule of a regional remittance summary.
type RegionalRemittanceSummaryValidator struct {
	Rules []RegionalRemittanceSummaryRule
}

func (r *RegionalRemittanceSummaryValidator) Validate(item *RegionalRemittanceSummary) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalRemittanceSummaryValidator) RequireValid(item *RegionalRemittanceSummary) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalRemittanceSummaryValidator) ValidateAll(items []*RegionalRemittanceSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalRemittanceSummaryValidator() *RegionalRemittanceSummaryValidator {
	return &RegionalRemittanceSummaryValidator{
		Rules: []RegionalRemittanceSummaryRule{
			&RegionalRemittanceSummaryTitleLengthRule{MaxLength: 16},
			&RegionalRemittanceSummaryApprovedGuardRule{Limit: 86400},
			&RegionalRemittanceSummaryCodeLengthRule{MaxLength: 64},
			&RegionalRemittanceSummaryUpdatedAtRangeRule{Min: 16, Max: 255},
		},
	}
}

func MergeRegionalRemittanceSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RegionalRemittanceSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
