package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentAssignmentStatus where a appointment assignment is in its life cycle.
type AppointmentAssignmentStatus string

const (
	AppointmentAssignmentStatusOpen     AppointmentAssignmentStatus = "open"
	AppointmentAssignmentStatusInReview AppointmentAssignmentStatus = "in_review"
	AppointmentAssignmentStatusResolved AppointmentAssignmentStatus = "resolved"
	AppointmentAssignmentStatusReopened AppointmentAssignmentStatus = "reopened"
	AppointmentAssignmentStatusArchived AppointmentAssignmentStatus = "archived"
)

// AppointmentAssignment is a appointment assignment as the appointment team keeps it.
type AppointmentAssignment struct {
	Code         string
	Label        string
	DiscountRate float64
	UpdatedAt    int
	Ratio        float64
	Limit        int
	Archived     bool
	Quantity     int
	Weight       float64
	GraceDays    int
	Notes        string
	Status       AppointmentAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentAssignment) IsTerminal() bool {
	switch a.Status {
	case AppointmentAssignmentStatusArchived:
		return true
	}
	return false
}

func (a *AppointmentAssignment) CanMoveTo(next AppointmentAssignmentStatus) bool {
	switch a.Status {
	case AppointmentAssignmentStatusOpen:
		switch next {
		case AppointmentAssignmentStatusInReview, AppointmentAssignmentStatusArchived:
			return true
		}
		return false
	case AppointmentAssignmentStatusInReview:
		return next == AppointmentAssignmentStatusReopened || next == AppointmentAssignmentStatusArchived
	case AppointmentAssignmentStatusResolved:
		return next == AppointmentAssignmentStatusReopened || next == AppointmentAssignmentStatusArchived
	case AppointmentAssignmentStatusReopened:
		return next == AppointmentAssignmentStatusArchived
	}
	return false
}

func (a *AppointmentAssignment) MoveTo(next AppointmentAssignmentStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment assignment %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AppointmentAssignment) AdjustedVolume() float64 {
	return math.Round(a.DiscountRate*a.Weight*100) / 100
}

func (a *AppointmentAssignment) Copy() *AppointmentAssignment {
	return &AppointmentAssignment{
		Code:         a.Code,
		Label:        a.Label,
		DiscountRate: a.DiscountRate,
		UpdatedAt:    a.UpdatedAt,
		Ratio:        a.Ratio,
		Limit:        a.Limit,
		Archived:     a.Archived,
		Quantity:     a.Quantity,
		Weight:       a.Weight,
		GraceDays:    a.GraceDays,
		Notes:        a.Notes,
		Status:       a.Status,
	}
}

func (a *AppointmentAssignment) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAppointmentAssignment starts a appointment assignment in status open.
func NewAppointmentAssignment(code string, label string) *AppointmentAssignment {
	return &AppointmentAssignment{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		UpdatedAt:    0,
		Ratio:        0.0,
		Limit:        0,
		Archived:     false,
		Quantity:     0,
		Weight:       0.0,
		GraceDays:    0,
		Notes:        "",
		Status:       AppointmentAssignmentStatusOpen,
	}
}

// AppointmentAssignmentView how screens and exports show a appointment assignment.
type AppointmentAssignmentView struct {
	Code             string
	LabelText        string
	DiscountRateText string
	UpdatedAt        string
	Ratio            string
	Limit            string
	ArchivedText     string
	Quantity         string
	Weight           string
	GraceDays        string
	Notes            string
	StatusLabel      string
}

func ToAppointmentAssignmentView(item *AppointmentAssignment) *AppointmentAssignmentView {
	return &AppointmentAssignmentView{
		Code:             text.Truncate(item.Code, 80),
		LabelText:        text.Truncate(item.Label, 120),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Limit:            strconv.Itoa(item.Limit),
		ArchivedText:     fmt.Sprintf("%v", item.Archived),
		Quantity:         strconv.Itoa(item.Quantity),
		Weight:           strconv.FormatFloat(item.Weight, 'f', 2, 64),
		GraceDays:        strconv.Itoa(item.GraceDays),
		Notes:            item.Notes,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentAssignmentViews(items []*AppointmentAssignment) []*AppointmentAssignmentView {
	views := []*AppointmentAssignmentView{}
	for _, item := range items {
		views = append(views, ToAppointmentAssignmentView(item))
	}
	return views
}

func SumAppointmentAssignmentView(view *AppointmentAssignmentView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedDiscountRate + float64(parsedUpdatedAt) + parsedRatio, nil
}

// AppointmentAssignmentReport totals of appointment assignments by label.
type AppointmentAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentAssignmentReport) Render() string {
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

func BuildAppointmentAssignmentReport(title string, items []*AppointmentAssignment, clockValue clock.Clock) *AppointmentAssignmentReport {
	groups := collections.GroupBy(items, func(entry *AppointmentAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentAssignment) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeAppointmentAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAppointmentAssignment names the band a appointment assignment score falls in.
func ClassifyAppointmentAssignment(score float64) string {
	if score < 33.7 {
		return "low"
	}
	if score < 57.8 {
		return "critical"
	}
	if score < 82.8 {
		return "ok"
	}
	return "medium"
}

// AppointmentAssignmentBudgetFit counts how many amounts fit in a budget of 5296.0, in order.
func AppointmentAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5296.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AppointmentAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
