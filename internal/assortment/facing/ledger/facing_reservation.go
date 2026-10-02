package ledger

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

// FacingReservationStatus where a facing reservation is in its life cycle.
type FacingReservationStatus string

const (
	FacingReservationStatusIdle     FacingReservationStatus = "idle"
	FacingReservationStatusWarming  FacingReservationStatus = "warming"
	FacingReservationStatusReady    FacingReservationStatus = "ready"
	FacingReservationStatusDraining FacingReservationStatus = "draining"
	FacingReservationStatusStopped  FacingReservationStatus = "stopped"
)

// FacingReservation is one facing reservation, with what the planners need to act on it.
type FacingReservation struct {
	Code         string
	Title        string
	ReorderPoint int
	TaxCode      string
	Priority     int
	Weight       float64
	ExpiresAt    int
	Status       FacingReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingReservation) IsTerminal() bool {
	switch f.Status {
	case FacingReservationStatusStopped:
		return true
	}
	return false
}

func (f *FacingReservation) CanMoveTo(next FacingReservationStatus) bool {
	switch f.Status {
	case FacingReservationStatusIdle:
		return next == FacingReservationStatusWarming
	case FacingReservationStatusWarming:
		return next == FacingReservationStatusReady
	case FacingReservationStatusReady:
		return next == FacingReservationStatusDraining
	case FacingReservationStatusDraining:
		return next == FacingReservationStatusStopped
	}
	return false
}

func (f *FacingReservation) MoveTo(next FacingReservationStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing reservation %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FacingReservation) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FacingReservation) NetVolume() float64 {
	return math.Round((float64(f.ExpiresAt)+float64(f.ReorderPoint))*100) / 100
}

func (f *FacingReservation) Copy() *FacingReservation {
	return &FacingReservation{
		Code:         f.Code,
		Title:        f.Title,
		ReorderPoint: f.ReorderPoint,
		TaxCode:      f.TaxCode,
		Priority:     f.Priority,
		Weight:       f.Weight,
		ExpiresAt:    f.ExpiresAt,
		Status:       f.Status,
	}
}

func (f *FacingReservation) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFacingReservation starts a facing reservation in status idle.
func NewFacingReservation(code string, title string) *FacingReservation {
	return &FacingReservation{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		TaxCode:      "",
		Priority:     0,
		Weight:       0.0,
		ExpiresAt:    0,
		Status:       FacingReservationStatusIdle,
	}
}

// FacingReservationRule is a rule a facing reservation must pass. Check returns its problems, or none.
type FacingReservationRule interface {
	Check(item *FacingReservation) []string
}

type FacingReservationWeightRangeRule struct {
	Min float64
	Max float64
}

var _ FacingReservationRule = (*FacingReservationWeightRangeRule)(nil)

func (f *FacingReservationWeightRangeRule) Check(item *FacingReservation) []string {
	value := item.Weight
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingReservationPriorityRangeRule struct {
	Min int
	Max int
}

var _ FacingReservationRule = (*FacingReservationPriorityRangeRule)(nil)

func (f *FacingReservationPriorityRangeRule) Check(item *FacingReservation) []string {
	value := item.Priority
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingReservationRequiredTitleRule struct {
	Message string
}

var _ FacingReservationRule = (*FacingReservationRequiredTitleRule)(nil)

func (f *FacingReservationRequiredTitleRule) Check(item *FacingReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingReservationExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ FacingReservationRule = (*FacingReservationExpiresAtRangeRule)(nil)

func (f *FacingReservationExpiresAtRangeRule) Check(item *FacingReservation) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, f.Max))
	}
	return problems
}

// FacingReservationValidator runs every rule of a facing reservation.
type FacingReservationValidator struct {
	Rules []FacingReservationRule
}

func (f *FacingReservationValidator) Validate(item *FacingReservation) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingReservationValidator) RequireValid(item *FacingReservation) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingReservationValidator) ValidateAll(items []*FacingReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingReservationValidator() *FacingReservationValidator {
	return &FacingReservationValidator{
		Rules: []FacingReservationRule{
			&FacingReservationWeightRangeRule{Min: 3.4, Max: 1543.6},
			&FacingReservationPriorityRangeRule{Min: 64, Max: 255},
			&FacingReservationRequiredTitleRule{Message: "facing reservation needs this field"},
			&FacingReservationExpiresAtRangeRule{Min: 32, Max: 1000},
		},
	}
}

// FacingReservationView how screens and exports show a facing reservation.
type FacingReservationView struct {
	Code         string
	Title        string
	ReorderPoint string
	TaxCode      string
	Priority     string
	Weight       string
	ExpiresAt    string
	StatusLabel  string
}

func ToFacingReservationView(item *FacingReservation) *FacingReservationView {
	return &FacingReservationView{
		Code:         text.Truncate(item.Code, 120),
		Title:        text.Truncate(item.Title, 80),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		TaxCode:      item.TaxCode,
		Priority:     strconv.Itoa(item.Priority),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingReservationViews(items []*FacingReservation) []*FacingReservationView {
	views := []*FacingReservationView{}
	for _, item := range items {
		views = append(views, ToFacingReservationView(item))
	}
	return views
}

func SumFacingReservationView(view *FacingReservationView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedPriority) + parsedWeight, nil
}

// FacingReservationReport totals of facing reservations by title.
type FacingReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingReservationReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingReservationReport(title string, items []*FacingReservation, clockValue clock.Clock) *FacingReservationReport {
	groups := collections.GroupBy(items, func(entry *FacingReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingReservation) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyFacingReservation names the band a facing reservation score falls in.
func ClassifyFacingReservation(score float64) string {
	if score < 8.6 {
		return "medium"
	}
	if score < 15.0 {
		return "critical"
	}
	if score < 48.2 {
		return "high"
	}
	if score < 85.9 {
		return "ok"
	}
	return "elevated"
}

func FacingReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// NormalizeFacingReservationCode puts a facing reservation code in its canonical FR- form.
func NormalizeFacingReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FR-") {
		return clean
	}
	return fmt.Sprintf("FR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFacingReservation runs the default retry policy against a probe that succeeds late.
func ProbeFacingReservation() int {
	policy := retry.DefaultPolicy("facing-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
