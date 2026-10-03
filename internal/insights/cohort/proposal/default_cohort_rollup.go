package proposal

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

// DefaultCohortRollupStatus where a default cohort rollup is in its life cycle.
type DefaultCohortRollupStatus string

const (
	DefaultCohortRollupStatusDraft     DefaultCohortRollupStatus = "draft"
	DefaultCohortRollupStatusPending   DefaultCohortRollupStatus = "pending"
	DefaultCohortRollupStatusActive    DefaultCohortRollupStatus = "active"
	DefaultCohortRollupStatusSuspended DefaultCohortRollupStatus = "suspended"
	DefaultCohortRollupStatusClosed    DefaultCohortRollupStatus = "closed"
)

// DefaultCohortRollup is the record of a default cohort rollup and its current status.
type DefaultCohortRollup struct {
	Code     string
	Title    string
	Archived bool
	Checksum string
	Cost     float64
	Category string
	Status   DefaultCohortRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCohortRollup) IsTerminal() bool {
	switch d.Status {
	case DefaultCohortRollupStatusClosed:
		return true
	}
	return false
}

func (d *DefaultCohortRollup) CanMoveTo(next DefaultCohortRollupStatus) bool {
	switch d.Status {
	case DefaultCohortRollupStatusDraft:
		switch next {
		case DefaultCohortRollupStatusActive, DefaultCohortRollupStatusClosed:
			return true
		}
		return false
	case DefaultCohortRollupStatusPending:
		switch next {
		case DefaultCohortRollupStatusActive:
			return true
		}
		return false
	case DefaultCohortRollupStatusActive:
		return next == DefaultCohortRollupStatusSuspended
	case DefaultCohortRollupStatusSuspended:
		return next == DefaultCohortRollupStatusClosed
	}
	return false
}

func (d *DefaultCohortRollup) MoveTo(next DefaultCohortRollupStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default cohort rollup %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultCohortRollup) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DefaultCohortRollup) MeasuredValue() float64 {
	return d.Cost
}

func (d *DefaultCohortRollup) Copy() *DefaultCohortRollup {
	return &DefaultCohortRollup{
		Code:     d.Code,
		Title:    d.Title,
		Archived: d.Archived,
		Checksum: d.Checksum,
		Cost:     d.Cost,
		Category: d.Category,
		Status:   d.Status,
	}
}

func (d *DefaultCohortRollup) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDefaultCohortRollup starts a default cohort rollup in status draft.
func NewDefaultCohortRollup(code string, title string) *DefaultCohortRollup {
	return &DefaultCohortRollup{
		Code:     code,
		Title:    title,
		Archived: false,
		Checksum: "",
		Cost:     0.0,
		Category: "",
		Status:   DefaultCohortRollupStatusDraft,
	}
}

// DefaultCohortRollupRule is a rule a default cohort rollup must pass. Check returns its problems, or none.
type DefaultCohortRollupRule interface {
	Check(item *DefaultCohortRollup) []string
}

type DefaultCohortRollupArchivedGuardRule struct {
	Limit float64
}

var _ DefaultCohortRollupRule = (*DefaultCohortRollupArchivedGuardRule)(nil)

func (d *DefaultCohortRollupArchivedGuardRule) Check(item *DefaultCohortRollup) []string {
	if item.Archived && item.Cost > d.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while archived", item.Cost, d.Limit)}
	}
	return []string{}
}

type DefaultCohortRollupChecksumLengthRule struct {
	MaxLength int
}

var _ DefaultCohortRollupRule = (*DefaultCohortRollupChecksumLengthRule)(nil)

func (d *DefaultCohortRollupChecksumLengthRule) Check(item *DefaultCohortRollup) []string {
	size := len(item.Checksum)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCohortRollupRequiredCodeRule struct {
	Message string
}

var _ DefaultCohortRollupRule = (*DefaultCohortRollupRequiredCodeRule)(nil)

func (d *DefaultCohortRollupRequiredCodeRule) Check(item *DefaultCohortRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCohortRollupCodeLengthRule struct {
	MaxLength int
}

var _ DefaultCohortRollupRule = (*DefaultCohortRollupCodeLengthRule)(nil)

func (d *DefaultCohortRollupCodeLengthRule) Check(item *DefaultCohortRollup) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCohortRollupRequiredChecksumRule struct {
	Message string
}

var _ DefaultCohortRollupRule = (*DefaultCohortRollupRequiredChecksumRule)(nil)

func (d *DefaultCohortRollupRequiredChecksumRule) Check(item *DefaultCohortRollup) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCohortRollupCostRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultCohortRollupRule = (*DefaultCohortRollupCostRangeRule)(nil)

func (d *DefaultCohortRollupCostRangeRule) Check(item *DefaultCohortRollup) []string {
	value := item.Cost
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultCohortRollupValidator runs every rule of a default cohort rollup.
type DefaultCohortRollupValidator struct {
	Rules []DefaultCohortRollupRule
}

func (d *DefaultCohortRollupValidator) Validate(item *DefaultCohortRollup) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultCohortRollupValidator) RequireValid(item *DefaultCohortRollup) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCohortRollupValidator) ValidateAll(items []*DefaultCohortRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCohortRollupValidator() *DefaultCohortRollupValidator {
	return &DefaultCohortRollupValidator{
		Rules: []DefaultCohortRollupRule{
			&DefaultCohortRollupArchivedGuardRule{Limit: 2.9},
			&DefaultCohortRollupChecksumLengthRule{MaxLength: 120},
			&DefaultCohortRollupRequiredCodeRule{Message: "default cohort rollup needs an entry"},
			&DefaultCohortRollupCodeLengthRule{MaxLength: 80},
			&DefaultCohortRollupRequiredChecksumRule{Message: "default cohort rollup needs an entry"},
			&DefaultCohortRollupCostRangeRule{Min: 6.6, Max: 425.0},
		},
	}
}

// DefaultCohortRollupView how screens and exports show a default cohort rollup.
type DefaultCohortRollupView struct {
	Code        string
	Title       string
	Archived    string
	Checksum    string
	Cost        string
	Category    string
	StatusLabel string
}

func ToDefaultCohortRollupView(item *DefaultCohortRollup) *DefaultCohortRollupView {
	return &DefaultCohortRollupView{
		Code:        item.Code,
		Title:       item.Title,
		Archived:    fmt.Sprintf("%v", item.Archived),
		Checksum:    item.Checksum,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Category:    item.Category,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultCohortRollupViews(items []*DefaultCohortRollup) []*DefaultCohortRollupView {
	views := []*DefaultCohortRollupView{}
	for _, item := range items {
		views = append(views, ToDefaultCohortRollupView(item))
	}
	return views
}

func SumDefaultCohortRollupView(view *DefaultCohortRollupView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCost, nil
}

// DefaultCohortRollupReport totals of default cohort rollups by category.
type DefaultCohortRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultCohortRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultCohortRollupReport) Render() string {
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

func BuildDefaultCohortRollupReport(title string, items []*DefaultCohortRollup, clockValue clock.Clock) *DefaultCohortRollupReport {
	groups := collections.GroupBy(items, func(entry *DefaultCohortRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultCohortRollup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultCohortRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultCohortRollupBudgetFit counts how many amounts fit in a budget of 67309.0, in order.
func DefaultCohortRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67309.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DefaultCohortRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func DefaultCohortRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
