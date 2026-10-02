// Package profile holds the demand profile records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package profile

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

// DemandProfileStatus where a demand profile is in its life cycle.
type DemandProfileStatus string

const (
	DemandProfileStatusIdle     DemandProfileStatus = "idle"
	DemandProfileStatusWarming  DemandProfileStatus = "warming"
	DemandProfileStatusReady    DemandProfileStatus = "ready"
	DemandProfileStatusDraining DemandProfileStatus = "draining"
	DemandProfileStatusStopped  DemandProfileStatus = "stopped"
)

// DemandProfile is a demand profile as the demand team keeps it.
type DemandProfile struct {
	Code       string
	Title      string
	Category   string
	Budget     float64
	UnitPrice  float64
	FloorValue float64
	Score      float64
	Ratio      float64
	Status     DemandProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandProfile) IsTerminal() bool {
	switch d.Status {
	case DemandProfileStatusStopped:
		return true
	}
	return false
}

func (d *DemandProfile) CanMoveTo(next DemandProfileStatus) bool {
	switch d.Status {
	case DemandProfileStatusIdle:
		return next == DemandProfileStatusReady || next == DemandProfileStatusDraining
	case DemandProfileStatusWarming:
		return next == DemandProfileStatusDraining || next == DemandProfileStatusStopped
	case DemandProfileStatusReady:
		switch next {
		case DemandProfileStatusDraining:
			return true
		}
		return false
	case DemandProfileStatusDraining:
		return next == DemandProfileStatusStopped
	}
	return false
}

func (d *DemandProfile) MoveTo(next DemandProfileStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand profile %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandProfile) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DemandProfile) WeightedValue() float64 {
	return math.Round(d.Budget*d.Score*100) / 100
}

func (d *DemandProfile) Copy() *DemandProfile {
	return &DemandProfile{
		Code:       d.Code,
		Title:      d.Title,
		Category:   d.Category,
		Budget:     d.Budget,
		UnitPrice:  d.UnitPrice,
		FloorValue: d.FloorValue,
		Score:      d.Score,
		Ratio:      d.Ratio,
		Status:     d.Status,
	}
}

func (d *DemandProfile) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDemandProfile starts a demand profile in status idle.
func NewDemandProfile(code string, title string) *DemandProfile {
	return &DemandProfile{
		Code:       code,
		Title:      title,
		Category:   "",
		Budget:     0.0,
		UnitPrice:  0.0,
		FloorValue: 0.0,
		Score:      0.0,
		Ratio:      0.0,
		Status:     DemandProfileStatusIdle,
	}
}

// DemandProfileRule is a rule a demand profile must pass. Check returns its problems, or none.
type DemandProfileRule interface {
	Check(item *DemandProfile) []string
}

type DemandProfileUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ DemandProfileRule = (*DemandProfileUnitPriceRangeRule)(nil)

func (d *DemandProfileUnitPriceRangeRule) Check(item *DemandProfile) []string {
	value := item.UnitPrice
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandProfileRequiredCodeRule struct {
	Message string
}

var _ DemandProfileRule = (*DemandProfileRequiredCodeRule)(nil)

func (d *DemandProfileRequiredCodeRule) Check(item *DemandProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandProfileScoreRangeRule struct {
	Min float64
	Max float64
}

var _ DemandProfileRule = (*DemandProfileScoreRangeRule)(nil)

func (d *DemandProfileScoreRangeRule) Check(item *DemandProfile) []string {
	value := item.Score
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandProfileRequiredCategoryRule struct {
	Message string
}

var _ DemandProfileRule = (*DemandProfileRequiredCategoryRule)(nil)

func (d *DemandProfileRequiredCategoryRule) Check(item *DemandProfile) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandProfileAllowedCategoryRule struct {
	Allowed []string
}

var _ DemandProfileRule = (*DemandProfileAllowedCategoryRule)(nil)

func (d *DemandProfileAllowedCategoryRule) Check(item *DemandProfile) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is duplicated", item.Category)}
	}
	return []string{}
}

// DemandProfileValidator runs every rule of a demand profile.
type DemandProfileValidator struct {
	Rules []DemandProfileRule
}

func (d *DemandProfileValidator) Validate(item *DemandProfile) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandProfileValidator) RequireValid(item *DemandProfile) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandProfileValidator) ValidateAll(items []*DemandProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandProfileValidator() *DemandProfileValidator {
	return &DemandProfileValidator{
		Rules: []DemandProfileRule{
			&DemandProfileUnitPriceRangeRule{Min: 3.5, Max: 1320.2},
			&DemandProfileRequiredCodeRule{Message: "demand profile needs an entry"},
			&DemandProfileScoreRangeRule{Min: 5.2, Max: 1989.7},
			&DemandProfileRequiredCategoryRule{Message: "demand profile needs an entry"},
			&DemandProfileAllowedCategoryRule{Allowed: []string{"strict", "strict"}},
		},
	}
}

// DemandProfileView how screens and exports show a demand profile.
type DemandProfileView struct {
	Code        string
	Title       string
	Category    string
	Budget      string
	UnitPrice   string
	FloorValue  string
	ScoreText   string
	Ratio       string
	StatusLabel string
}

func ToDemandProfileView(item *DemandProfile) *DemandProfileView {
	return &DemandProfileView{
		Code:        item.Code,
		Title:       item.Title,
		Category:    item.Category,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDemandProfileViews(items []*DemandProfile) []*DemandProfileView {
	views := []*DemandProfileView{}
	for _, item := range items {
		views = append(views, ToDemandProfileView(item))
	}
	return views
}

func SumDemandProfileView(view *DemandProfileView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedBudget + parsedUnitPrice + parsedFloorValue, nil
}

// DemandProfileReport totals of demand profiles by category.
type DemandProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandProfileReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDemandProfileReport(title string, items []*DemandProfile, clockValue clock.Clock) *DemandProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &DemandProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func DemandProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyDemandProfile names the band a demand profile score falls in.
func ClassifyDemandProfile(score float64) string {
	if score < 46.1 {
		return "elevated"
	}
	if score < 57.0 {
		return "critical"
	}
	if score < 83.0 {
		return "low"
	}
	return "medium"
}
