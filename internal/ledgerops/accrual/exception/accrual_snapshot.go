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

// AccrualSnapshotStatus where a accrual snapshot is in its life cycle.
type AccrualSnapshotStatus string

const (
	AccrualSnapshotStatusNew     AccrualSnapshotStatus = "new"
	AccrualSnapshotStatusQueued  AccrualSnapshotStatus = "queued"
	AccrualSnapshotStatusRunning AccrualSnapshotStatus = "running"
	AccrualSnapshotStatusDone    AccrualSnapshotStatus = "done"
	AccrualSnapshotStatusFailed  AccrualSnapshotStatus = "failed"
)

// AccrualSnapshot is a accrual snapshot. Its code is unique within a tenant.
type AccrualSnapshot struct {
	Code      string
	Label     string
	Source    string
	Amount    float64
	Country   string
	Unit      string
	VendorID  string
	Threshold float64
	Status    AccrualSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualSnapshot) IsTerminal() bool {
	switch a.Status {
	case AccrualSnapshotStatusFailed:
		return true
	}
	return false
}

func (a *AccrualSnapshot) CanMoveTo(next AccrualSnapshotStatus) bool {
	switch a.Status {
	case AccrualSnapshotStatusNew:
		switch next {
		case AccrualSnapshotStatusQueued, AccrualSnapshotStatusFailed:
			return true
		}
		return false
	case AccrualSnapshotStatusQueued:
		return next == AccrualSnapshotStatusFailed
	case AccrualSnapshotStatusRunning:
		switch next {
		case AccrualSnapshotStatusDone, AccrualSnapshotStatusFailed:
			return true
		}
		return false
	case AccrualSnapshotStatusDone:
		return next == AccrualSnapshotStatusFailed
	}
	return false
}

func (a *AccrualSnapshot) MoveTo(next AccrualSnapshotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual snapshot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AccrualSnapshot) AdjustedExposure() float64 {
	return math.Round((a.Threshold+a.Amount)*100) / 100
}

func (a *AccrualSnapshot) Copy() *AccrualSnapshot {
	return &AccrualSnapshot{
		Code:      a.Code,
		Label:     a.Label,
		Source:    a.Source,
		Amount:    a.Amount,
		Country:   a.Country,
		Unit:      a.Unit,
		VendorID:  a.VendorID,
		Threshold: a.Threshold,
		Status:    a.Status,
	}
}

func (a *AccrualSnapshot) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAccrualSnapshot starts a accrual snapshot in status new.
func NewAccrualSnapshot(code string, label string) *AccrualSnapshot {
	return &AccrualSnapshot{
		Code:      code,
		Label:     label,
		Source:    "",
		Amount:    0.0,
		Country:   "",
		Unit:      "",
		VendorID:  "",
		Threshold: 0.0,
		Status:    AccrualSnapshotStatusNew,
	}
}

// AccrualSnapshotRule is a rule a accrual snapshot must pass. Check returns its problems, or none.
type AccrualSnapshotRule interface {
	Check(item *AccrualSnapshot) []string
}

type AccrualSnapshotSourceLengthRule struct {
	MaxLength int
}

var _ AccrualSnapshotRule = (*AccrualSnapshotSourceLengthRule)(nil)

func (a *AccrualSnapshotSourceLengthRule) Check(item *AccrualSnapshot) []string {
	size := len(item.Source)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualSnapshotLabelLengthRule struct {
	MaxLength int
}

var _ AccrualSnapshotRule = (*AccrualSnapshotLabelLengthRule)(nil)

func (a *AccrualSnapshotLabelLengthRule) Check(item *AccrualSnapshot) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualSnapshotRequiredCodeRule struct {
	Message string
}

var _ AccrualSnapshotRule = (*AccrualSnapshotRequiredCodeRule)(nil)

func (a *AccrualSnapshotRequiredCodeRule) Check(item *AccrualSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualSnapshotRequiredLabelRule struct {
	Message string
}

var _ AccrualSnapshotRule = (*AccrualSnapshotRequiredLabelRule)(nil)

func (a *AccrualSnapshotRequiredLabelRule) Check(item *AccrualSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualSnapshotValidator runs every rule of a accrual snapshot.
type AccrualSnapshotValidator struct {
	Rules []AccrualSnapshotRule
}

func (a *AccrualSnapshotValidator) Validate(item *AccrualSnapshot) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualSnapshotValidator) RequireValid(item *AccrualSnapshot) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualSnapshotValidator) ValidateAll(items []*AccrualSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualSnapshotValidator() *AccrualSnapshotValidator {
	return &AccrualSnapshotValidator{
		Rules: []AccrualSnapshotRule{
			&AccrualSnapshotSourceLengthRule{MaxLength: 16},
			&AccrualSnapshotLabelLengthRule{MaxLength: 86400},
			&AccrualSnapshotRequiredCodeRule{Message: "accrual snapshot needs a value"},
			&AccrualSnapshotRequiredLabelRule{Message: "accrual snapshot needs a value"},
		},
	}
}

// AccrualSnapshotView how screens and exports show a accrual snapshot.
type AccrualSnapshotView struct {
	Code        string
	LabelText   string
	Source      string
	Amount      string
	CountryText string
	UnitText    string
	VendorID    string
	Threshold   string
	StatusLabel string
}

func ToAccrualSnapshotView(item *AccrualSnapshot) *AccrualSnapshotView {
	return &AccrualSnapshotView{
		Code:        item.Code,
		LabelText:   item.Label,
		Source:      item.Source,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CountryText: item.Country,
		UnitText:    item.Unit,
		VendorID:    text.Truncate(item.VendorID, 40),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualSnapshotViews(items []*AccrualSnapshot) []*AccrualSnapshotView {
	views := []*AccrualSnapshotView{}
	for _, item := range items {
		views = append(views, ToAccrualSnapshotView(item))
	}
	return views
}

func SumAccrualSnapshotView(view *AccrualSnapshotView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedAmount + parsedThreshold, nil
}

// AccrualSnapshotReport totals of accrual snapshots by source.
type AccrualSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualSnapshotReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"source", "count", "total", "share"})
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

func BuildAccrualSnapshotReport(title string, items []*AccrualSnapshot, clockValue clock.Clock) *AccrualSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &AccrualSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeAccrualSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeAccrualSnapshot() int {
	policy := retry.DefaultPolicy("accrual-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AccrualSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ClassifyAccrualSnapshot names the band a accrual snapshot score falls in.
func ClassifyAccrualSnapshot(score float64) string {
	if score < 7.5 {
		return "elevated"
	}
	if score < 19.6 {
		return "ok"
	}
	if score < 42.6 {
		return "watch"
	}
	if score < 88.1 {
		return "minimal"
	}
	return "high"
}
