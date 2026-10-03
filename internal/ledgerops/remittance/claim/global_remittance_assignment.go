package claim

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

// GlobalRemittanceAssignmentStatus where a global remittance assignment is in its life cycle.
type GlobalRemittanceAssignmentStatus string

const (
	GlobalRemittanceAssignmentStatusPlanned    GlobalRemittanceAssignmentStatus = "planned"
	GlobalRemittanceAssignmentStatusScheduled  GlobalRemittanceAssignmentStatus = "scheduled"
	GlobalRemittanceAssignmentStatusInProgress GlobalRemittanceAssignmentStatus = "in_progress"
	GlobalRemittanceAssignmentStatusCompleted  GlobalRemittanceAssignmentStatus = "completed"
	GlobalRemittanceAssignmentStatusCancelled  GlobalRemittanceAssignmentStatus = "cancelled"
)

// GlobalRemittanceAssignment is a global remittance assignment as the remittance team keeps it.
type GlobalRemittanceAssignment struct {
	Code            string
	Title           string
	Attributes      map[string]string
	Attempts        int
	ExpiresAt       int
	VendorID        string
	DurationMinutes int
	Approved        bool
	SKU             string
	Revision        int
	Minimum         float64
	Status          GlobalRemittanceAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalRemittanceAssignment) IsTerminal() bool {
	switch g.Status {
	case GlobalRemittanceAssignmentStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalRemittanceAssignment) CanMoveTo(next GlobalRemittanceAssignmentStatus) bool {
	switch g.Status {
	case GlobalRemittanceAssignmentStatusPlanned:
		return next == GlobalRemittanceAssignmentStatusCompleted || next == GlobalRemittanceAssignmentStatusCancelled
	case GlobalRemittanceAssignmentStatusScheduled:
		switch next {
		case GlobalRemittanceAssignmentStatusInProgress, GlobalRemittanceAssignmentStatusCancelled:
			return true
		}
		return false
	case GlobalRemittanceAssignmentStatusInProgress:
		return next == GlobalRemittanceAssignmentStatusCompleted || next == GlobalRemittanceAssignmentStatusCancelled
	case GlobalRemittanceAssignmentStatusCompleted:
		return next == GlobalRemittanceAssignmentStatusCancelled
	}
	return false
}

func (g *GlobalRemittanceAssignment) MoveTo(next GlobalRemittanceAssignmentStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global remittance assignment %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.ExpiresAt = int(time.Now().Unix())
	g.Revision += 1
	return nil
}

func (g *GlobalRemittanceAssignment) Label() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Title)
}

func (g *GlobalRemittanceAssignment) Attribute(key string, fallback string) string {
	found, ok := g.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (g *GlobalRemittanceAssignment) WeightedTotal() float64 {
	return math.Round((float64(g.Attempts)-float64(g.Revision))*100) / 100
}

func (g *GlobalRemittanceAssignment) Copy() *GlobalRemittanceAssignment {
	return &GlobalRemittanceAssignment{
		Code:            g.Code,
		Title:           g.Title,
		Attributes:      g.Attributes,
		Attempts:        g.Attempts,
		ExpiresAt:       g.ExpiresAt,
		VendorID:        g.VendorID,
		DurationMinutes: g.DurationMinutes,
		Approved:        g.Approved,
		SKU:             g.SKU,
		Revision:        g.Revision,
		Minimum:         g.Minimum,
		Status:          g.Status,
	}
}

func (g *GlobalRemittanceAssignment) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalRemittanceAssignment starts a global remittance assignment in status planned.
func NewGlobalRemittanceAssignment(code string, title string) *GlobalRemittanceAssignment {
	return &GlobalRemittanceAssignment{
		Code:            code,
		Title:           title,
		Attributes:      map[string]string{},
		Attempts:        0,
		ExpiresAt:       0,
		VendorID:        "",
		DurationMinutes: 0,
		Approved:        false,
		SKU:             "",
		Revision:        0,
		Minimum:         0.0,
		Status:          GlobalRemittanceAssignmentStatusPlanned,
	}
}

// GlobalRemittanceAssignmentAdjuster is one step of the global remittance assignment calculation.
type GlobalRemittanceAssignmentAdjuster interface {
	Describe() string
	Adjust(item *GlobalRemittanceAssignment, value float64) float64
}

type MinimumGlobalRemittanceAssignmentAdjuster struct {
	Minimum float64
}

var _ GlobalRemittanceAssignmentAdjuster = (*MinimumGlobalRemittanceAssignmentAdjuster)(nil)

func (m *MinimumGlobalRemittanceAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalRemittanceAssignmentAdjuster) Adjust(item *GlobalRemittanceAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingGlobalRemittanceAssignmentAdjuster struct {
	Step float64
}

var _ GlobalRemittanceAssignmentAdjuster = (*RoundingGlobalRemittanceAssignmentAdjuster)(nil)

func (r *RoundingGlobalRemittanceAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalRemittanceAssignmentAdjuster) Adjust(item *GlobalRemittanceAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentGlobalRemittanceAssignmentAdjuster struct {
	Percent float64
}

var _ GlobalRemittanceAssignmentAdjuster = (*PercentGlobalRemittanceAssignmentAdjuster)(nil)

func (p *PercentGlobalRemittanceAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalRemittanceAssignmentAdjuster) Adjust(item *GlobalRemittanceAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// GlobalRemittanceAssignmentEngine runs the global remittance assignment steps in order and keeps a trace of
// each.
type GlobalRemittanceAssignmentEngine struct {
	Steps   []GlobalRemittanceAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalRemittanceAssignmentEngine) Price(item *GlobalRemittanceAssignment) float64 {
	current := item.WeightedTotal()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalRemittanceAssignmentEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalRemittanceAssignmentEngine) EvaluateAll(items []*GlobalRemittanceAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Price(item)
	}
	return results
}

func DefaultGlobalRemittanceAssignmentEngine() *GlobalRemittanceAssignmentEngine {
	return &GlobalRemittanceAssignmentEngine{
		Steps: []GlobalRemittanceAssignmentAdjuster{
			&MinimumGlobalRemittanceAssignmentAdjuster{Minimum: 42.2},
			&RoundingGlobalRemittanceAssignmentAdjuster{Step: 0.25},
			&PercentGlobalRemittanceAssignmentAdjuster{Percent: 20.3},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 30898.9,
	}
}

// GlobalRemittanceAssignmentView how screens and exports show a global remittance assignment.
type GlobalRemittanceAssignmentView struct {
	CodeText            string
	TitleText           string
	AttemptsText        string
	ExpiresAtText       string
	VendorIDText        string
	DurationMinutesText string
	Approved            string
	SKU                 string
	Revision            string
	MinimumText         string
	StatusLabel         string
}

func ToGlobalRemittanceAssignmentView(item *GlobalRemittanceAssignment) *GlobalRemittanceAssignmentView {
	return &GlobalRemittanceAssignmentView{
		CodeText:            text.Truncate(item.Code, 80),
		TitleText:           item.Title,
		AttemptsText:        strconv.Itoa(item.Attempts),
		ExpiresAtText:       strconv.Itoa(item.ExpiresAt),
		VendorIDText:        item.VendorID,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Approved:            fmt.Sprintf("%v", item.Approved),
		SKU:                 item.SKU,
		Revision:            strconv.Itoa(item.Revision),
		MinimumText:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalRemittanceAssignmentViews(items []*GlobalRemittanceAssignment) []*GlobalRemittanceAssignmentView {
	views := []*GlobalRemittanceAssignmentView{}
	for _, item := range items {
		views = append(views, ToGlobalRemittanceAssignmentView(item))
	}
	return views
}

func SumGlobalRemittanceAssignmentView(view *GlobalRemittanceAssignmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedExpiresAt) + float64(parsedDurationMinutes), nil
}

// GlobalRemittanceAssignmentReport totals of global remittance assignments by title.
type GlobalRemittanceAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalRemittanceAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalRemittanceAssignmentReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalRemittanceAssignmentReport(title string, items []*GlobalRemittanceAssignment, clockValue clock.Clock) *GlobalRemittanceAssignmentReport {
	groups := collections.GroupBy(items, func(entry *GlobalRemittanceAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalRemittanceAssignment) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalRemittanceAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalRemittanceAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeGlobalRemittanceAssignmentCode puts a global remittance assignment code in its canonical GRA-
// form.
func NormalizeGlobalRemittanceAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GRA-") {
		return clean
	}
	return fmt.Sprintf("GRA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// GlobalRemittanceAssignmentBudgetFit counts how many amounts fit in a budget of 8290.0, in order.
func GlobalRemittanceAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8290.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
