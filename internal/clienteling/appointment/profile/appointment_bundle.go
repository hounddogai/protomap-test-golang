package profile

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentBundleStatus where a appointment bundle is in its life cycle.
type AppointmentBundleStatus string

const (
	AppointmentBundleStatusIdle     AppointmentBundleStatus = "idle"
	AppointmentBundleStatusWarming  AppointmentBundleStatus = "warming"
	AppointmentBundleStatusReady    AppointmentBundleStatus = "ready"
	AppointmentBundleStatusDraining AppointmentBundleStatus = "draining"
	AppointmentBundleStatusStopped  AppointmentBundleStatus = "stopped"
)

// AppointmentBundle is a appointment bundle as the appointment team keeps it.
type AppointmentBundle struct {
	Code       string
	Label      string
	BasketSize int
	Priority   int
	VendorID   string
	Minimum    float64
	ExpiresAt  int
	Revision   int
	Weight     float64
	Brand      string
	Status     AppointmentBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentBundle) IsTerminal() bool {
	switch a.Status {
	case AppointmentBundleStatusStopped:
		return true
	}
	return false
}

func (a *AppointmentBundle) CanMoveTo(next AppointmentBundleStatus) bool {
	switch a.Status {
	case AppointmentBundleStatusIdle:
		return next == AppointmentBundleStatusDraining || next == AppointmentBundleStatusStopped
	case AppointmentBundleStatusWarming:
		switch next {
		case AppointmentBundleStatusReady, AppointmentBundleStatusDraining:
			return true
		}
		return false
	case AppointmentBundleStatusReady:
		switch next {
		case AppointmentBundleStatusDraining, AppointmentBundleStatusStopped:
			return true
		}
		return false
	case AppointmentBundleStatusDraining:
		switch next {
		case AppointmentBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentBundle) MoveTo(next AppointmentBundleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment bundle %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	a.Revision += 1
	return nil
}

func (a *AppointmentBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AppointmentBundle) NetLoad() float64 {
	return math.Round((float64(a.Revision)-float64(a.BasketSize))*100) / 100
}

func (a *AppointmentBundle) Copy() *AppointmentBundle {
	return &AppointmentBundle{
		Code:       a.Code,
		Label:      a.Label,
		BasketSize: a.BasketSize,
		Priority:   a.Priority,
		VendorID:   a.VendorID,
		Minimum:    a.Minimum,
		ExpiresAt:  a.ExpiresAt,
		Revision:   a.Revision,
		Weight:     a.Weight,
		Brand:      a.Brand,
		Status:     a.Status,
	}
}

func (a *AppointmentBundle) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAppointmentBundle starts a appointment bundle in status idle.
func NewAppointmentBundle(code string, label string) *AppointmentBundle {
	return &AppointmentBundle{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		Priority:   0,
		VendorID:   "",
		Minimum:    0.0,
		ExpiresAt:  0,
		Revision:   0,
		Weight:     0.0,
		Brand:      "",
		Status:     AppointmentBundleStatusIdle,
	}
}

// AppointmentBundleRule is a rule a appointment bundle must pass. Check returns its problems, or none.
type AppointmentBundleRule interface {
	Check(item *AppointmentBundle) []string
}

type AppointmentBundleRequiredCodeRule struct {
	Message string
}

var _ AppointmentBundleRule = (*AppointmentBundleRequiredCodeRule)(nil)

func (a *AppointmentBundleRequiredCodeRule) Check(item *AppointmentBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentBundleLabelLengthRule struct {
	MaxLength int
}

var _ AppointmentBundleRule = (*AppointmentBundleLabelLengthRule)(nil)

func (a *AppointmentBundleLabelLengthRule) Check(item *AppointmentBundle) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentBundlePriorityRangeRule struct {
	Min int
	Max int
}

var _ AppointmentBundleRule = (*AppointmentBundlePriorityRangeRule)(nil)

func (a *AppointmentBundlePriorityRangeRule) Check(item *AppointmentBundle) []string {
	value := item.Priority
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentBundleBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ AppointmentBundleRule = (*AppointmentBundleBasketSizeRangeRule)(nil)

func (a *AppointmentBundleBasketSizeRangeRule) Check(item *AppointmentBundle) []string {
	value := item.BasketSize
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, a.Max))
	}
	return problems
}

// AppointmentBundleValidator runs every rule of a appointment bundle.
type AppointmentBundleValidator struct {
	Rules []AppointmentBundleRule
}

func (a *AppointmentBundleValidator) Validate(item *AppointmentBundle) []string {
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

func (a *AppointmentBundleValidator) RequireValid(item *AppointmentBundle) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentBundleValidator) ValidateAll(items []*AppointmentBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentBundleValidator() *AppointmentBundleValidator {
	return &AppointmentBundleValidator{
		Rules: []AppointmentBundleRule{
			&AppointmentBundleRequiredCodeRule{Message: "appointment bundle needs a value"},
			&AppointmentBundleLabelLengthRule{MaxLength: 80},
			&AppointmentBundlePriorityRangeRule{Min: 64, Max: 80},
			&AppointmentBundleBasketSizeRangeRule{Min: 32, Max: 120},
		},
	}
}

// AppointmentBundleReport totals of appointment bundles by label.
type AppointmentBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentBundleReport) Render() string {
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

func BuildAppointmentBundleReport(title string, items []*AppointmentBundle, clockValue clock.Clock) *AppointmentBundleReport {
	groups := collections.GroupBy(items, func(entry *AppointmentBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentBundle) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeAppointmentBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAppointmentBundle names the band a appointment bundle score falls in.
func ClassifyAppointmentBundle(score float64) string {
	if score < 1.9 {
		return "critical"
	}
	if score < 58.5 {
		return "medium"
	}
	if score < 90.0 {
		return "low"
	}
	if score < 94.7 {
		return "elevated"
	}
	return "ok"
}

// ProbeAppointmentBundle runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentBundle() int {
	policy := retry.DefaultPolicy("appointment-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
