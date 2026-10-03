package target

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

// AdaptiveElasticityEntryStatus where a adaptive elasticity entry is in its life cycle.
type AdaptiveElasticityEntryStatus string

const (
	AdaptiveElasticityEntryStatusDraft     AdaptiveElasticityEntryStatus = "draft"
	AdaptiveElasticityEntryStatusPending   AdaptiveElasticityEntryStatus = "pending"
	AdaptiveElasticityEntryStatusActive    AdaptiveElasticityEntryStatus = "active"
	AdaptiveElasticityEntryStatusSuspended AdaptiveElasticityEntryStatus = "suspended"
	AdaptiveElasticityEntryStatusClosed    AdaptiveElasticityEntryStatus = "closed"
)

// AdaptiveElasticityEntry is one adaptive elasticity entry, with what the planners need to act on it.
type AdaptiveElasticityEntry struct {
	Code        string
	Title       string
	Approved    bool
	Archived    bool
	Notes       string
	EndsAt      int
	Retries     int
	Maximum     float64
	UpdatedAt   int
	Ratio       float64
	Description string
	Status      AdaptiveElasticityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveElasticityEntry) IsTerminal() bool {
	switch a.Status {
	case AdaptiveElasticityEntryStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveElasticityEntry) CanMoveTo(next AdaptiveElasticityEntryStatus) bool {
	switch a.Status {
	case AdaptiveElasticityEntryStatusDraft:
		switch next {
		case AdaptiveElasticityEntryStatusPending, AdaptiveElasticityEntryStatusActive:
			return true
		}
		return false
	case AdaptiveElasticityEntryStatusPending:
		return next == AdaptiveElasticityEntryStatusActive || next == AdaptiveElasticityEntryStatusClosed
	case AdaptiveElasticityEntryStatusActive:
		switch next {
		case AdaptiveElasticityEntryStatusSuspended:
			return true
		}
		return false
	case AdaptiveElasticityEntryStatusSuspended:
		return next == AdaptiveElasticityEntryStatusClosed
	}
	return false
}

func (a *AdaptiveElasticityEntry) MoveTo(next AdaptiveElasticityEntryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive elasticity entry %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptiveElasticityEntry) Label() string {
	return fmt.Sprintf("%v %v", "adaptive elasticity entry", a.Code)
}

func (a *AdaptiveElasticityEntry) EffectiveValue() float64 {
	return math.Round((float64(a.Retries)-a.Maximum)*100) / 100
}

func (a *AdaptiveElasticityEntry) Copy() *AdaptiveElasticityEntry {
	return &AdaptiveElasticityEntry{
		Code:        a.Code,
		Title:       a.Title,
		Approved:    a.Approved,
		Archived:    a.Archived,
		Notes:       a.Notes,
		EndsAt:      a.EndsAt,
		Retries:     a.Retries,
		Maximum:     a.Maximum,
		UpdatedAt:   a.UpdatedAt,
		Ratio:       a.Ratio,
		Description: a.Description,
		Status:      a.Status,
	}
}

func (a *AdaptiveElasticityEntry) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveElasticityEntry starts a adaptive elasticity entry in status draft.
func NewAdaptiveElasticityEntry(code string, title string) *AdaptiveElasticityEntry {
	return &AdaptiveElasticityEntry{
		Code:        code,
		Title:       title,
		Approved:    false,
		Archived:    false,
		Notes:       "",
		EndsAt:      0,
		Retries:     0,
		Maximum:     0.0,
		UpdatedAt:   0,
		Ratio:       0.0,
		Description: "",
		Status:      AdaptiveElasticityEntryStatusDraft,
	}
}

// AdaptiveElasticityEntryRule is a rule a adaptive elasticity entry must pass. Check returns its problems, or
// none.
type AdaptiveElasticityEntryRule interface {
	Check(item *AdaptiveElasticityEntry) []string
}

type AdaptiveElasticityEntryRequiredDescriptionRule struct {
	Message string
}

var _ AdaptiveElasticityEntryRule = (*AdaptiveElasticityEntryRequiredDescriptionRule)(nil)

func (a *AdaptiveElasticityEntryRequiredDescriptionRule) Check(item *AdaptiveElasticityEntry) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveElasticityEntryRequiredTitleRule struct {
	Message string
}

var _ AdaptiveElasticityEntryRule = (*AdaptiveElasticityEntryRequiredTitleRule)(nil)

func (a *AdaptiveElasticityEntryRequiredTitleRule) Check(item *AdaptiveElasticityEntry) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveElasticityEntryMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveElasticityEntryRule = (*AdaptiveElasticityEntryMaximumRangeRule)(nil)

func (a *AdaptiveElasticityEntryMaximumRangeRule) Check(item *AdaptiveElasticityEntry) []string {
	value := item.Maximum
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveElasticityEntryApprovedGuardRule struct {
	Limit int
}

var _ AdaptiveElasticityEntryRule = (*AdaptiveElasticityEntryApprovedGuardRule)(nil)

func (a *AdaptiveElasticityEntryApprovedGuardRule) Check(item *AdaptiveElasticityEntry) []string {
	if item.Approved && item.EndsAt > a.Limit {
		return []string{fmt.Sprintf("ends at %v exceeds %v while approved", item.EndsAt, a.Limit)}
	}
	return []string{}
}

// AdaptiveElasticityEntryValidator runs every rule of a adaptive elasticity entry.
type AdaptiveElasticityEntryValidator struct {
	Rules []AdaptiveElasticityEntryRule
}

func (a *AdaptiveElasticityEntryValidator) Validate(item *AdaptiveElasticityEntry) []string {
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

func (a *AdaptiveElasticityEntryValidator) RequireValid(item *AdaptiveElasticityEntry) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveElasticityEntryValidator) ValidateAll(items []*AdaptiveElasticityEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveElasticityEntryValidator() *AdaptiveElasticityEntryValidator {
	return &AdaptiveElasticityEntryValidator{
		Rules: []AdaptiveElasticityEntryRule{
			&AdaptiveElasticityEntryRequiredDescriptionRule{Message: "adaptive elasticity entry needs an entry"},
			&AdaptiveElasticityEntryRequiredTitleRule{Message: "adaptive elasticity entry needs a value"},
			&AdaptiveElasticityEntryMaximumRangeRule{Min: 9.9, Max: 775.6},
			&AdaptiveElasticityEntryApprovedGuardRule{Limit: 16},
		},
	}
}

// AdaptiveElasticityEntryView how screens and exports show a adaptive elasticity entry.
type AdaptiveElasticityEntryView struct {
	Code         string
	Title        string
	ApprovedText string
	Archived     string
	Notes        string
	EndsAt       string
	RetriesText  string
	Maximum      string
	UpdatedAt    string
	RatioText    string
	Description  string
	StatusLabel  string
}

func ToAdaptiveElasticityEntryView(item *AdaptiveElasticityEntry) *AdaptiveElasticityEntryView {
	return &AdaptiveElasticityEntryView{
		Code:         item.Code,
		Title:        item.Title,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Archived:     fmt.Sprintf("%v", item.Archived),
		Notes:        item.Notes,
		EndsAt:       strconv.Itoa(item.EndsAt),
		RetriesText:  strconv.Itoa(item.Retries),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Description:  item.Description,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveElasticityEntryViews(items []*AdaptiveElasticityEntry) []*AdaptiveElasticityEntryView {
	views := []*AdaptiveElasticityEntryView{}
	for _, item := range items {
		views = append(views, ToAdaptiveElasticityEntryView(item))
	}
	return views
}

func SumAdaptiveElasticityEntryView(view *AdaptiveElasticityEntryView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedRetries) + parsedMaximum, nil
}

// AdaptiveElasticityEntryReport totals of adaptive elasticity entries by title.
type AdaptiveElasticityEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveElasticityEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveElasticityEntryReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAdaptiveElasticityEntryReport(title string, items []*AdaptiveElasticityEntry, clockValue clock.Clock) *AdaptiveElasticityEntryReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveElasticityEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveElasticityEntry) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveElasticityEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AdaptiveElasticityEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeAdaptiveElasticityEntry runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveElasticityEntry() int {
	policy := retry.DefaultPolicy("adaptive-elasticity-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
