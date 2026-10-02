package exception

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

// LenientCatalogFeedVarianceStatus where a lenient catalog feed variance is in its life cycle.
type LenientCatalogFeedVarianceStatus string

const (
	LenientCatalogFeedVarianceStatusOpen     LenientCatalogFeedVarianceStatus = "open"
	LenientCatalogFeedVarianceStatusInReview LenientCatalogFeedVarianceStatus = "in_review"
	LenientCatalogFeedVarianceStatusResolved LenientCatalogFeedVarianceStatus = "resolved"
	LenientCatalogFeedVarianceStatusReopened LenientCatalogFeedVarianceStatus = "reopened"
	LenientCatalogFeedVarianceStatusArchived LenientCatalogFeedVarianceStatus = "archived"
)

// LenientCatalogFeedVariance is a lenient catalog feed variance. Its code is unique within a tenant.
type LenientCatalogFeedVariance struct {
	Code     string
	Label    string
	Ratio    float64
	Approved bool
	TaxCode  string
	Score    float64
	Revision int
	Phone    string
	Cost     float64
	Status   LenientCatalogFeedVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientCatalogFeedVariance) IsTerminal() bool {
	switch l.Status {
	case LenientCatalogFeedVarianceStatusArchived:
		return true
	}
	return false
}

func (l *LenientCatalogFeedVariance) CanMoveTo(next LenientCatalogFeedVarianceStatus) bool {
	switch l.Status {
	case LenientCatalogFeedVarianceStatusOpen:
		switch next {
		case LenientCatalogFeedVarianceStatusResolved, LenientCatalogFeedVarianceStatusReopened:
			return true
		}
		return false
	case LenientCatalogFeedVarianceStatusInReview:
		return next == LenientCatalogFeedVarianceStatusResolved || next == LenientCatalogFeedVarianceStatusArchived
	case LenientCatalogFeedVarianceStatusResolved:
		switch next {
		case LenientCatalogFeedVarianceStatusReopened:
			return true
		}
		return false
	case LenientCatalogFeedVarianceStatusReopened:
		switch next {
		case LenientCatalogFeedVarianceStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LenientCatalogFeedVariance) MoveTo(next LenientCatalogFeedVarianceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient catalog feed variance %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LenientCatalogFeedVariance) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LenientCatalogFeedVariance) WeightedValue() float64 {
	return math.Round((l.Ratio+l.Cost)*100) / 100
}

func (l *LenientCatalogFeedVariance) Copy() *LenientCatalogFeedVariance {
	return &LenientCatalogFeedVariance{
		Code:     l.Code,
		Label:    l.Label,
		Ratio:    l.Ratio,
		Approved: l.Approved,
		TaxCode:  l.TaxCode,
		Score:    l.Score,
		Revision: l.Revision,
		Phone:    l.Phone,
		Cost:     l.Cost,
		Status:   l.Status,
	}
}

func (l *LenientCatalogFeedVariance) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLenientCatalogFeedVariance starts a lenient catalog feed variance in status open.
func NewLenientCatalogFeedVariance(code string, label string) *LenientCatalogFeedVariance {
	return &LenientCatalogFeedVariance{
		Code:     code,
		Label:    label,
		Ratio:    0.0,
		Approved: false,
		TaxCode:  "",
		Score:    0.0,
		Revision: 0,
		Phone:    "",
		Cost:     0.0,
		Status:   LenientCatalogFeedVarianceStatusOpen,
	}
}

// LenientCatalogFeedVarianceRule is a rule a lenient catalog feed variance must pass. Check returns its
// problems, or none.
type LenientCatalogFeedVarianceRule interface {
	Check(item *LenientCatalogFeedVariance) []string
}

type LenientCatalogFeedVarianceCodePrefixRule struct {
	Prefix string
}

var _ LenientCatalogFeedVarianceRule = (*LenientCatalogFeedVarianceCodePrefixRule)(nil)

func (l *LenientCatalogFeedVarianceCodePrefixRule) Check(item *LenientCatalogFeedVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientCatalogFeedVarianceCodeLengthRule struct {
	MaxLength int
}

var _ LenientCatalogFeedVarianceRule = (*LenientCatalogFeedVarianceCodeLengthRule)(nil)

func (l *LenientCatalogFeedVarianceCodeLengthRule) Check(item *LenientCatalogFeedVariance) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientCatalogFeedVarianceRatioRangeRule struct {
	Min float64
	Max float64
}

var _ LenientCatalogFeedVarianceRule = (*LenientCatalogFeedVarianceRatioRangeRule)(nil)

func (l *LenientCatalogFeedVarianceRatioRangeRule) Check(item *LenientCatalogFeedVariance) []string {
	value := item.Ratio
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, l.Max))
	}
	return problems
}

type LenientCatalogFeedVarianceRequiredLabelRule struct {
	Message string
}

var _ LenientCatalogFeedVarianceRule = (*LenientCatalogFeedVarianceRequiredLabelRule)(nil)

func (l *LenientCatalogFeedVarianceRequiredLabelRule) Check(item *LenientCatalogFeedVariance) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCatalogFeedVarianceAllowedTaxCodeRule struct {
	Allowed []string
}

var _ LenientCatalogFeedVarianceRule = (*LenientCatalogFeedVarianceAllowedTaxCodeRule)(nil)

func (l *LenientCatalogFeedVarianceAllowedTaxCodeRule) Check(item *LenientCatalogFeedVariance) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is stale", item.TaxCode)}
	}
	return []string{}
}

type LenientCatalogFeedVarianceLabelLengthRule struct {
	MaxLength int
}

var _ LenientCatalogFeedVarianceRule = (*LenientCatalogFeedVarianceLabelLengthRule)(nil)

func (l *LenientCatalogFeedVarianceLabelLengthRule) Check(item *LenientCatalogFeedVariance) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LenientCatalogFeedVarianceValidator runs every rule of a lenient catalog feed variance.
type LenientCatalogFeedVarianceValidator struct {
	Rules []LenientCatalogFeedVarianceRule
}

func (l *LenientCatalogFeedVarianceValidator) Validate(item *LenientCatalogFeedVariance) []string {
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

func (l *LenientCatalogFeedVarianceValidator) RequireValid(item *LenientCatalogFeedVariance) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientCatalogFeedVarianceValidator) ValidateAll(items []*LenientCatalogFeedVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientCatalogFeedVarianceValidator() *LenientCatalogFeedVarianceValidator {
	return &LenientCatalogFeedVarianceValidator{
		Rules: []LenientCatalogFeedVarianceRule{
			&LenientCatalogFeedVarianceCodePrefixRule{Prefix: "ACM"},
			&LenientCatalogFeedVarianceCodeLengthRule{MaxLength: 32},
			&LenientCatalogFeedVarianceRatioRangeRule{Min: 2.2, Max: 1336.1},
			&LenientCatalogFeedVarianceRequiredLabelRule{
				Message: "lenient catalog feed variance needs this field",
			},
			&LenientCatalogFeedVarianceAllowedTaxCodeRule{Allowed: []string{}},
			&LenientCatalogFeedVarianceLabelLengthRule{MaxLength: 86400},
		},
	}
}

// LenientCatalogFeedVarianceReport totals of lenient catalog feed variances by label.
type LenientCatalogFeedVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientCatalogFeedVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientCatalogFeedVarianceReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientCatalogFeedVarianceReport(title string, items []*LenientCatalogFeedVariance, clockValue clock.Clock) *LenientCatalogFeedVarianceReport {
	groups := collections.GroupBy(items, func(entry *LenientCatalogFeedVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientCatalogFeedVariance) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientCatalogFeedVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LenientCatalogFeedVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeLenientCatalogFeedVariance runs the default retry policy against a probe that succeeds late.
func ProbeLenientCatalogFeedVariance() int {
	policy := retry.DefaultPolicy("lenient-catalog-feed-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
