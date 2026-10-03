// Package rollup holds the rolling curbside rollup records of omnichannel's curbside work, and the rules,
// stores, and calculations around them.
package rollup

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

// RollingCurbsideRollupStatus where a rolling curbside rollup is in its life cycle.
type RollingCurbsideRollupStatus string

const (
	RollingCurbsideRollupStatusRequested RollingCurbsideRollupStatus = "requested"
	RollingCurbsideRollupStatusGranted   RollingCurbsideRollupStatus = "granted"
	RollingCurbsideRollupStatusRevoked   RollingCurbsideRollupStatus = "revoked"
	RollingCurbsideRollupStatusExpired   RollingCurbsideRollupStatus = "expired"
)

// RollingCurbsideRollup is a rolling curbside rollup. Its code is unique within a tenant.
type RollingCurbsideRollup struct {
	Code      string
	Title     string
	Aisle     string
	Name      string
	GraceDays int
	Status    RollingCurbsideRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingCurbsideRollup) IsTerminal() bool {
	switch r.Status {
	case RollingCurbsideRollupStatusExpired:
		return true
	}
	return false
}

func (r *RollingCurbsideRollup) CanMoveTo(next RollingCurbsideRollupStatus) bool {
	switch r.Status {
	case RollingCurbsideRollupStatusRequested:
		return next == RollingCurbsideRollupStatusGranted || next == RollingCurbsideRollupStatusExpired
	case RollingCurbsideRollupStatusGranted:
		return next == RollingCurbsideRollupStatusRevoked || next == RollingCurbsideRollupStatusExpired
	case RollingCurbsideRollupStatusRevoked:
		return next == RollingCurbsideRollupStatusExpired
	}
	return false
}

func (r *RollingCurbsideRollup) MoveTo(next RollingCurbsideRollupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling curbside rollup %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingCurbsideRollup) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RollingCurbsideRollup) MeasuredValue() float64 {
	return float64(r.GraceDays)
}

func (r *RollingCurbsideRollup) Copy() *RollingCurbsideRollup {
	return &RollingCurbsideRollup{
		Code:      r.Code,
		Title:     r.Title,
		Aisle:     r.Aisle,
		Name:      r.Name,
		GraceDays: r.GraceDays,
		Status:    r.Status,
	}
}

func (r *RollingCurbsideRollup) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingCurbsideRollup starts a rolling curbside rollup in status requested.
func NewRollingCurbsideRollup(code string, title string) *RollingCurbsideRollup {
	return &RollingCurbsideRollup{
		Code:      code,
		Title:     title,
		Aisle:     "",
		Name:      "",
		GraceDays: 0,
		Status:    RollingCurbsideRollupStatusRequested,
	}
}

// RollingCurbsideRollupRule is a rule a rolling curbside rollup must pass. Check returns its problems, or
// none.
type RollingCurbsideRollupRule interface {
	Check(item *RollingCurbsideRollup) []string
}

type RollingCurbsideRollupRequiredTitleRule struct {
	Message string
}

var _ RollingCurbsideRollupRule = (*RollingCurbsideRollupRequiredTitleRule)(nil)

func (r *RollingCurbsideRollupRequiredTitleRule) Check(item *RollingCurbsideRollup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingCurbsideRollupGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ RollingCurbsideRollupRule = (*RollingCurbsideRollupGraceDaysRangeRule)(nil)

func (r *RollingCurbsideRollupGraceDaysRangeRule) Check(item *RollingCurbsideRollup) []string {
	value := item.GraceDays
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingCurbsideRollupTitleLengthRule struct {
	MaxLength int
}

var _ RollingCurbsideRollupRule = (*RollingCurbsideRollupTitleLengthRule)(nil)

func (r *RollingCurbsideRollupTitleLengthRule) Check(item *RollingCurbsideRollup) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCurbsideRollupRequiredAisleRule struct {
	Message string
}

var _ RollingCurbsideRollupRule = (*RollingCurbsideRollupRequiredAisleRule)(nil)

func (r *RollingCurbsideRollupRequiredAisleRule) Check(item *RollingCurbsideRollup) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingCurbsideRollupCodePrefixRule struct {
	Prefix string
}

var _ RollingCurbsideRollupRule = (*RollingCurbsideRollupCodePrefixRule)(nil)

func (r *RollingCurbsideRollupCodePrefixRule) Check(item *RollingCurbsideRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RollingCurbsideRollupValidator runs every rule of a rolling curbside rollup.
type RollingCurbsideRollupValidator struct {
	Rules []RollingCurbsideRollupRule
}

func (r *RollingCurbsideRollupValidator) Validate(item *RollingCurbsideRollup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingCurbsideRollupValidator) RequireValid(item *RollingCurbsideRollup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingCurbsideRollupValidator) ValidateAll(items []*RollingCurbsideRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingCurbsideRollupValidator() *RollingCurbsideRollupValidator {
	return &RollingCurbsideRollupValidator{
		Rules: []RollingCurbsideRollupRule{
			&RollingCurbsideRollupRequiredTitleRule{Message: "rolling curbside rollup needs this field"},
			&RollingCurbsideRollupGraceDaysRangeRule{Min: 80, Max: 1000},
			&RollingCurbsideRollupTitleLengthRule{MaxLength: 16},
			&RollingCurbsideRollupRequiredAisleRule{Message: "rolling curbside rollup needs a value"},
			&RollingCurbsideRollupCodePrefixRule{Prefix: "REF"},
		},
	}
}

// RollingCurbsideRollupView how screens and exports show a rolling curbside rollup.
type RollingCurbsideRollupView struct {
	CodeText    string
	Title       string
	AisleText   string
	Name        string
	GraceDays   string
	StatusLabel string
}

func ToRollingCurbsideRollupView(item *RollingCurbsideRollup) *RollingCurbsideRollupView {
	return &RollingCurbsideRollupView{
		CodeText:    item.Code,
		Title:       text.Truncate(item.Title, 64),
		AisleText:   item.Aisle,
		Name:        item.Name,
		GraceDays:   strconv.Itoa(item.GraceDays),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingCurbsideRollupViews(items []*RollingCurbsideRollup) []*RollingCurbsideRollupView {
	views := []*RollingCurbsideRollupView{}
	for _, item := range items {
		views = append(views, ToRollingCurbsideRollupView(item))
	}
	return views
}

func SumRollingCurbsideRollupView(view *RollingCurbsideRollupView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedGraceDays), nil
}

// RollingCurbsideRollupReport totals of rolling curbside rollups by title.
type RollingCurbsideRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingCurbsideRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingCurbsideRollupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingCurbsideRollupReport(title string, items []*RollingCurbsideRollup, clockValue clock.Clock) *RollingCurbsideRollupReport {
	groups := collections.GroupBy(items, func(entry *RollingCurbsideRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingCurbsideRollup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingCurbsideRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RollingCurbsideRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeRollingCurbsideRollup runs the default retry policy against a probe that succeeds late.
func ProbeRollingCurbsideRollup() int {
	policy := retry.DefaultPolicy("rolling-curbside-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RollingCurbsideRollupBudgetFit counts how many amounts fit in a budget of 5501.0, in order.
func RollingCurbsideRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5501.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
