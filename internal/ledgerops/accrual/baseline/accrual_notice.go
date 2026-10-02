package baseline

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

// AccrualNoticeStatus where a accrual notice is in its life cycle.
type AccrualNoticeStatus string

const (
	AccrualNoticeStatusDraft     AccrualNoticeStatus = "draft"
	AccrualNoticeStatusPending   AccrualNoticeStatus = "pending"
	AccrualNoticeStatusActive    AccrualNoticeStatus = "active"
	AccrualNoticeStatusSuspended AccrualNoticeStatus = "suspended"
	AccrualNoticeStatusClosed    AccrualNoticeStatus = "closed"
)

// AccrualNotice is a accrual notice. Its code is unique within a tenant.
type AccrualNotice struct {
	Code       string
	Label      string
	Quantity   int
	Rate       float64
	UnitPrice  float64
	SKU        string
	MarginRate float64
	Status     AccrualNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualNotice) IsTerminal() bool {
	switch a.Status {
	case AccrualNoticeStatusClosed:
		return true
	}
	return false
}

func (a *AccrualNotice) CanMoveTo(next AccrualNoticeStatus) bool {
	switch a.Status {
	case AccrualNoticeStatusDraft:
		switch next {
		case AccrualNoticeStatusPending, AccrualNoticeStatusSuspended:
			return true
		}
		return false
	case AccrualNoticeStatusPending:
		switch next {
		case AccrualNoticeStatusActive, AccrualNoticeStatusClosed:
			return true
		}
		return false
	case AccrualNoticeStatusActive:
		return next == AccrualNoticeStatusSuspended || next == AccrualNoticeStatusClosed
	case AccrualNoticeStatusSuspended:
		return next == AccrualNoticeStatusClosed
	}
	return false
}

func (a *AccrualNotice) MoveTo(next AccrualNoticeStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual notice %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualNotice) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AccrualNotice) ProjectedVolume() float64 {
	return math.Round(a.UnitPrice*a.MarginRate*100) / 100
}

func (a *AccrualNotice) Copy() *AccrualNotice {
	return &AccrualNotice{
		Code:       a.Code,
		Label:      a.Label,
		Quantity:   a.Quantity,
		Rate:       a.Rate,
		UnitPrice:  a.UnitPrice,
		SKU:        a.SKU,
		MarginRate: a.MarginRate,
		Status:     a.Status,
	}
}

func (a *AccrualNotice) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualNotice starts a accrual notice in status draft.
func NewAccrualNotice(code string, label string) *AccrualNotice {
	return &AccrualNotice{
		Code:       code,
		Label:      label,
		Quantity:   0,
		Rate:       0.0,
		UnitPrice:  0.0,
		SKU:        "",
		MarginRate: 0.0,
		Status:     AccrualNoticeStatusDraft,
	}
}

// AccrualNoticeRule is a rule a accrual notice must pass. Check returns its problems, or none.
type AccrualNoticeRule interface {
	Check(item *AccrualNotice) []string
}

type AccrualNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ AccrualNoticeRule = (*AccrualNoticeAllowedCodeRule)(nil)

func (a *AccrualNoticeAllowedCodeRule) Check(item *AccrualNotice) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type AccrualNoticeRateRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualNoticeRule = (*AccrualNoticeRateRangeRule)(nil)

func (a *AccrualNoticeRateRangeRule) Check(item *AccrualNotice) []string {
	value := item.Rate
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualNoticeCodePrefixRule struct {
	Prefix string
}

var _ AccrualNoticeRule = (*AccrualNoticeCodePrefixRule)(nil)

func (a *AccrualNoticeCodePrefixRule) Check(item *AccrualNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualNoticeMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualNoticeRule = (*AccrualNoticeMarginRateRangeRule)(nil)

func (a *AccrualNoticeMarginRateRangeRule) Check(item *AccrualNotice) []string {
	value := item.MarginRate
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AccrualNoticeValidator runs every rule of a accrual notice.
type AccrualNoticeValidator struct {
	Rules []AccrualNoticeRule
}

func (a *AccrualNoticeValidator) Validate(item *AccrualNotice) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualNoticeValidator) RequireValid(item *AccrualNotice) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualNoticeValidator) ValidateAll(items []*AccrualNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualNoticeValidator() *AccrualNoticeValidator {
	return &AccrualNoticeValidator{
		Rules: []AccrualNoticeRule{
			&AccrualNoticeAllowedCodeRule{Allowed: []string{"weighted"}},
			&AccrualNoticeRateRangeRule{Min: 2.8, Max: 3409.4},
			&AccrualNoticeCodePrefixRule{Prefix: "OPS"},
			&AccrualNoticeMarginRateRangeRule{Min: 3.5, Max: 951.7},
		},
	}
}

// AccrualNoticeReport totals of accrual notices by label.
type AccrualNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualNoticeReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualNoticeReport(title string, items []*AccrualNotice, clockValue clock.Clock) *AccrualNoticeReport {
	groups := collections.GroupBy(items, func(entry *AccrualNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualNotice) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AccrualNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeAccrualNotice runs the default retry policy against a probe that succeeds late.
func ProbeAccrualNotice() int {
	policy := retry.DefaultPolicy("accrual-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAccrualNotice names the band a accrual notice score falls in.
func ClassifyAccrualNotice(score float64) string {
	if score < 14.9 {
		return "high"
	}
	if score < 51.1 {
		return "elevated"
	}
	return "critical"
}

// NormalizeAccrualNoticeCode puts a accrual notice code in its canonical AN- form.
func NormalizeAccrualNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AN-") {
		return clean
	}
	return fmt.Sprintf("AN-%v", strings.ReplaceAll(clean, " ", "-"))
}
