package budget

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalOnboardingAgreementStatus where a regional onboarding agreement is in its life cycle.
type RegionalOnboardingAgreementStatus string

const (
	RegionalOnboardingAgreementStatusOpen     RegionalOnboardingAgreementStatus = "open"
	RegionalOnboardingAgreementStatusInReview RegionalOnboardingAgreementStatus = "in_review"
	RegionalOnboardingAgreementStatusResolved RegionalOnboardingAgreementStatus = "resolved"
	RegionalOnboardingAgreementStatusReopened RegionalOnboardingAgreementStatus = "reopened"
	RegionalOnboardingAgreementStatusArchived RegionalOnboardingAgreementStatus = "archived"
)

// RegionalOnboardingAgreement is the record of a regional onboarding agreement and its current status.
type RegionalOnboardingAgreement struct {
	Code      string
	Label     string
	Region    string
	Priority  int
	Summary   string
	Limit     int
	Aisle     string
	BatchSize int
	Channel   string
	Source    string
	Unit      string
	Status    RegionalOnboardingAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalOnboardingAgreement) IsTerminal() bool {
	switch r.Status {
	case RegionalOnboardingAgreementStatusArchived:
		return true
	}
	return false
}

func (r *RegionalOnboardingAgreement) CanMoveTo(next RegionalOnboardingAgreementStatus) bool {
	switch r.Status {
	case RegionalOnboardingAgreementStatusOpen:
		return next == RegionalOnboardingAgreementStatusInReview
	case RegionalOnboardingAgreementStatusInReview:
		switch next {
		case RegionalOnboardingAgreementStatusResolved:
			return true
		}
		return false
	case RegionalOnboardingAgreementStatusResolved:
		return next == RegionalOnboardingAgreementStatusReopened || next == RegionalOnboardingAgreementStatusArchived
	case RegionalOnboardingAgreementStatusReopened:
		switch next {
		case RegionalOnboardingAgreementStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalOnboardingAgreement) MoveTo(next RegionalOnboardingAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional onboarding agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalOnboardingAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RegionalOnboardingAgreement) WeightedExposure() float64 {
	return math.Round((float64(r.Priority)-float64(r.BatchSize))*100) / 100
}

func (r *RegionalOnboardingAgreement) Copy() *RegionalOnboardingAgreement {
	return &RegionalOnboardingAgreement{
		Code:      r.Code,
		Label:     r.Label,
		Region:    r.Region,
		Priority:  r.Priority,
		Summary:   r.Summary,
		Limit:     r.Limit,
		Aisle:     r.Aisle,
		BatchSize: r.BatchSize,
		Channel:   r.Channel,
		Source:    r.Source,
		Unit:      r.Unit,
		Status:    r.Status,
	}
}

func (r *RegionalOnboardingAgreement) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRegionalOnboardingAgreement starts a regional onboarding agreement in status open.
func NewRegionalOnboardingAgreement(code string, label string) *RegionalOnboardingAgreement {
	return &RegionalOnboardingAgreement{
		Code:      code,
		Label:     label,
		Region:    "",
		Priority:  0,
		Summary:   "",
		Limit:     0,
		Aisle:     "",
		BatchSize: 0,
		Channel:   "",
		Source:    "",
		Unit:      "",
		Status:    RegionalOnboardingAgreementStatusOpen,
	}
}

// RegionalOnboardingAgreementRule is a rule a regional onboarding agreement must pass. Check returns its
// problems, or none.
type RegionalOnboardingAgreementRule interface {
	Check(item *RegionalOnboardingAgreement) []string
}

type RegionalOnboardingAgreementCodeLengthRule struct {
	MaxLength int
}

var _ RegionalOnboardingAgreementRule = (*RegionalOnboardingAgreementCodeLengthRule)(nil)

func (r *RegionalOnboardingAgreementCodeLengthRule) Check(item *RegionalOnboardingAgreement) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalOnboardingAgreementSummaryLengthRule struct {
	MaxLength int
}

var _ RegionalOnboardingAgreementRule = (*RegionalOnboardingAgreementSummaryLengthRule)(nil)

func (r *RegionalOnboardingAgreementSummaryLengthRule) Check(item *RegionalOnboardingAgreement) []string {
	size := len(item.Summary)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalOnboardingAgreementRequiredLabelRule struct {
	Message string
}

var _ RegionalOnboardingAgreementRule = (*RegionalOnboardingAgreementRequiredLabelRule)(nil)

func (r *RegionalOnboardingAgreementRequiredLabelRule) Check(item *RegionalOnboardingAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalOnboardingAgreementCodePrefixRule struct {
	Prefix string
}

var _ RegionalOnboardingAgreementRule = (*RegionalOnboardingAgreementCodePrefixRule)(nil)

func (r *RegionalOnboardingAgreementCodePrefixRule) Check(item *RegionalOnboardingAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalOnboardingAgreementRequiredRegionRule struct {
	Message string
}

var _ RegionalOnboardingAgreementRule = (*RegionalOnboardingAgreementRequiredRegionRule)(nil)

func (r *RegionalOnboardingAgreementRequiredRegionRule) Check(item *RegionalOnboardingAgreement) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalOnboardingAgreementLimitRangeRule struct {
	Min int
	Max int
}

var _ RegionalOnboardingAgreementRule = (*RegionalOnboardingAgreementLimitRangeRule)(nil)

func (r *RegionalOnboardingAgreementLimitRangeRule) Check(item *RegionalOnboardingAgreement) []string {
	value := item.Limit
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, r.Max))
	}
	return problems
}

// RegionalOnboardingAgreementValidator runs every rule of a regional onboarding agreement.
type RegionalOnboardingAgreementValidator struct {
	Rules []RegionalOnboardingAgreementRule
}

func (r *RegionalOnboardingAgreementValidator) Validate(item *RegionalOnboardingAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalOnboardingAgreementValidator) RequireValid(item *RegionalOnboardingAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalOnboardingAgreementValidator) ValidateAll(items []*RegionalOnboardingAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalOnboardingAgreementValidator() *RegionalOnboardingAgreementValidator {
	return &RegionalOnboardingAgreementValidator{
		Rules: []RegionalOnboardingAgreementRule{
			&RegionalOnboardingAgreementCodeLengthRule{MaxLength: 3600},
			&RegionalOnboardingAgreementSummaryLengthRule{MaxLength: 16},
			&RegionalOnboardingAgreementRequiredLabelRule{
				Message: "regional onboarding agreement needs an entry",
			},
			&RegionalOnboardingAgreementCodePrefixRule{Prefix: "Q"},
			&RegionalOnboardingAgreementRequiredRegionRule{
				Message: "regional onboarding agreement needs this field",
			},
			&RegionalOnboardingAgreementLimitRangeRule{Min: 32, Max: 1000},
		},
	}
}

// RegionalOnboardingAgreementReport totals of regional onboarding agreements by region.
type RegionalOnboardingAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalOnboardingAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalOnboardingAgreementReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalOnboardingAgreementReport(title string, items []*RegionalOnboardingAgreement, clockValue clock.Clock) *RegionalOnboardingAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &RegionalOnboardingAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeRegionalOnboardingAgreement runs the default retry policy against a probe that succeeds late.
func ProbeRegionalOnboardingAgreement() int {
	policy := retry.DefaultPolicy("regional-onboarding-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeRegionalOnboardingAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRegionalOnboardingAgreementCode puts a regional onboarding agreement code in its canonical ROA-
// form.
func NormalizeRegionalOnboardingAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ROA-") {
		return clean
	}
	return fmt.Sprintf("ROA-%v", strings.ReplaceAll(clean, " ", "-"))
}
