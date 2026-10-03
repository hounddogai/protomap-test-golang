package milestone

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

// UpliftReservationStatus where a uplift reservation is in its life cycle.
type UpliftReservationStatus string

const (
	UpliftReservationStatusIdle     UpliftReservationStatus = "idle"
	UpliftReservationStatusWarming  UpliftReservationStatus = "warming"
	UpliftReservationStatusReady    UpliftReservationStatus = "ready"
	UpliftReservationStatusDraining UpliftReservationStatus = "draining"
	UpliftReservationStatusStopped  UpliftReservationStatus = "stopped"
)

// UpliftReservation is the record of a uplift reservation and its current status.
type UpliftReservation struct {
	Code       string
	Label      string
	WindowDays int
	Quantity   int
	ShelfCode  string
	Timezone   string
	Status     UpliftReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftReservation) IsTerminal() bool {
	switch u.Status {
	case UpliftReservationStatusStopped:
		return true
	}
	return false
}

func (u *UpliftReservation) CanMoveTo(next UpliftReservationStatus) bool {
	switch u.Status {
	case UpliftReservationStatusIdle:
		switch next {
		case UpliftReservationStatusStopped:
			return true
		}
		return false
	case UpliftReservationStatusWarming:
		return next == UpliftReservationStatusReady || next == UpliftReservationStatusStopped
	case UpliftReservationStatusReady:
		switch next {
		case UpliftReservationStatusDraining, UpliftReservationStatusStopped:
			return true
		}
		return false
	case UpliftReservationStatusDraining:
		switch next {
		case UpliftReservationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftReservation) MoveTo(next UpliftReservationStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift reservation %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "uplift reservation", u.Code)
}

func (u *UpliftReservation) EffectiveTotal() float64 {
	return math.Round(float64(u.WindowDays)*float64(u.Quantity)*100) / 100
}

func (u *UpliftReservation) Copy() *UpliftReservation {
	return &UpliftReservation{
		Code:       u.Code,
		Label:      u.Label,
		WindowDays: u.WindowDays,
		Quantity:   u.Quantity,
		ShelfCode:  u.ShelfCode,
		Timezone:   u.Timezone,
		Status:     u.Status,
	}
}

func (u *UpliftReservation) GroupKey() string {
	return text.Normalize(u.Label)
}

// NewUpliftReservation starts a uplift reservation in status idle.
func NewUpliftReservation(code string, label string) *UpliftReservation {
	return &UpliftReservation{
		Code:       code,
		Label:      label,
		WindowDays: 0,
		Quantity:   0,
		ShelfCode:  "",
		Timezone:   "",
		Status:     UpliftReservationStatusIdle,
	}
}

// UpliftReservationRule is a rule a uplift reservation must pass. Check returns its problems, or none.
type UpliftReservationRule interface {
	Check(item *UpliftReservation) []string
}

type UpliftReservationQuantityRangeRule struct {
	Min int
	Max int
}

var _ UpliftReservationRule = (*UpliftReservationQuantityRangeRule)(nil)

func (u *UpliftReservationQuantityRangeRule) Check(item *UpliftReservation) []string {
	value := item.Quantity
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftReservationCodePrefixRule struct {
	Prefix string
}

var _ UpliftReservationRule = (*UpliftReservationCodePrefixRule)(nil)

func (u *UpliftReservationCodePrefixRule) Check(item *UpliftReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftReservationRequiredShelfCodeRule struct {
	Message string
}

var _ UpliftReservationRule = (*UpliftReservationRequiredShelfCodeRule)(nil)

func (u *UpliftReservationRequiredShelfCodeRule) Check(item *UpliftReservation) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftReservationValidator runs every rule of a uplift reservation.
type UpliftReservationValidator struct {
	Rules []UpliftReservationRule
}

func (u *UpliftReservationValidator) Validate(item *UpliftReservation) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftReservationValidator) RequireValid(item *UpliftReservation) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftReservationValidator) ValidateAll(items []*UpliftReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftReservationValidator() *UpliftReservationValidator {
	return &UpliftReservationValidator{
		Rules: []UpliftReservationRule{
			&UpliftReservationQuantityRangeRule{Min: 80, Max: 255},
			&UpliftReservationCodePrefixRule{Prefix: "X"},
			&UpliftReservationRequiredShelfCodeRule{Message: "uplift reservation needs a value"},
		},
	}
}

// UpliftReservationReport totals of uplift reservations by label.
type UpliftReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftReservationReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftReservationReport(title string, items []*UpliftReservation, clockValue clock.Clock) *UpliftReservationReport {
	groups := collections.GroupBy(items, func(entry *UpliftReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *UpliftReservation) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &UpliftReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeUpliftReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// UpliftReservationBudgetFit counts how many amounts fit in a budget of 77477.0, in order.
func UpliftReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77477.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func UpliftReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeUpliftReservation runs the default retry policy against a probe that succeeds late.
func ProbeUpliftReservation() int {
	policy := retry.DefaultPolicy("uplift-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
