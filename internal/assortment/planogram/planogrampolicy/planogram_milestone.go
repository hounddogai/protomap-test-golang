package planogrampolicy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramMilestoneStatus where a planogram milestone is in its life cycle.
type PlanogramMilestoneStatus string

const (
	PlanogramMilestoneStatusCreated   PlanogramMilestoneStatus = "created"
	PlanogramMilestoneStatusValidated PlanogramMilestoneStatus = "validated"
	PlanogramMilestoneStatusPublished PlanogramMilestoneStatus = "published"
	PlanogramMilestoneStatusRetired   PlanogramMilestoneStatus = "retired"
)

// PlanogramMilestone is a planogram milestone. Its code is unique within a tenant.
type PlanogramMilestone struct {
	Code         string
	Title        string
	ExternalRef  string
	Retries      int
	StoreID      string
	UnitPrice    float64
	Reviewer     string
	LeadTimeDays int
	FloorValue   float64
	DiscountRate float64
	Status       PlanogramMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramMilestone) IsTerminal() bool {
	switch p.Status {
	case PlanogramMilestoneStatusRetired:
		return true
	}
	return false
}

func (p *PlanogramMilestone) CanMoveTo(next PlanogramMilestoneStatus) bool {
	switch p.Status {
	case PlanogramMilestoneStatusCreated:
		return next == PlanogramMilestoneStatusRetired
	case PlanogramMilestoneStatusValidated:
		return next == PlanogramMilestoneStatusRetired
	case PlanogramMilestoneStatusPublished:
		switch next {
		case PlanogramMilestoneStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramMilestone) MoveTo(next PlanogramMilestoneStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram milestone %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PlanogramMilestone) AdjustedValue() float64 {
	return math.Round(float64(p.LeadTimeDays)*float64(p.Retries)*100) / 100
}

func (p *PlanogramMilestone) Copy() *PlanogramMilestone {
	return &PlanogramMilestone{
		Code:         p.Code,
		Title:        p.Title,
		ExternalRef:  p.ExternalRef,
		Retries:      p.Retries,
		StoreID:      p.StoreID,
		UnitPrice:    p.UnitPrice,
		Reviewer:     p.Reviewer,
		LeadTimeDays: p.LeadTimeDays,
		FloorValue:   p.FloorValue,
		DiscountRate: p.DiscountRate,
		Status:       p.Status,
	}
}

func (p *PlanogramMilestone) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPlanogramMilestone starts a planogram milestone in status created.
func NewPlanogramMilestone(code string, title string) *PlanogramMilestone {
	return &PlanogramMilestone{
		Code:         code,
		Title:        title,
		ExternalRef:  "",
		Retries:      0,
		StoreID:      "",
		UnitPrice:    0.0,
		Reviewer:     "",
		LeadTimeDays: 0,
		FloorValue:   0.0,
		DiscountRate: 0.0,
		Status:       PlanogramMilestoneStatusCreated,
	}
}

// PlanogramMilestoneView how screens and exports show a planogram milestone.
type PlanogramMilestoneView struct {
	Code           string
	Title          string
	ExternalRef    string
	RetriesText    string
	StoreID        string
	UnitPriceText  string
	Reviewer       string
	LeadTimeDays   string
	FloorValueText string
	DiscountRate   string
	StatusLabel    string
}

func ToPlanogramMilestoneView(item *PlanogramMilestone) *PlanogramMilestoneView {
	return &PlanogramMilestoneView{
		Code:           item.Code,
		Title:          text.Truncate(item.Title, 64),
		ExternalRef:    text.Truncate(item.ExternalRef, 64),
		RetriesText:    strconv.Itoa(item.Retries),
		StoreID:        item.StoreID,
		UnitPriceText:  strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Reviewer:       item.Reviewer,
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		DiscountRate:   strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramMilestoneViews(items []*PlanogramMilestone) []*PlanogramMilestoneView {
	views := []*PlanogramMilestoneView{}
	for _, item := range items {
		views = append(views, ToPlanogramMilestoneView(item))
	}
	return views
}

func SumPlanogramMilestoneView(view *PlanogramMilestoneView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedRetries) + parsedUnitPrice + float64(parsedLeadTimeDays), nil
}

// PlanogramMilestoneReport totals of planogram milestones by title.
type PlanogramMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramMilestoneReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPlanogramMilestoneReport(title string, items []*PlanogramMilestone, clockValue clock.Clock) *PlanogramMilestoneReport {
	groups := collections.GroupBy(items, func(entry *PlanogramMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PlanogramMilestone) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PlanogramMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PlanogramMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PlanogramMilestoneBudgetFit counts how many amounts fit in a budget of 88870.0, in order.
func PlanogramMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88870.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePlanogramMilestoneCode puts a planogram milestone code in its canonical PM- form.
func NormalizePlanogramMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PM-") {
		return clean
	}
	return fmt.Sprintf("PM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePlanogramMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
