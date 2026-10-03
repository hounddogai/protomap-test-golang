// Package review holds the journal review records of ledgerops's journal work, and the rules, stores, and
// calculations around them.
package review

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalReviewStatus where a journal review is in its life cycle.
type JournalReviewStatus string

const (
	JournalReviewStatusOpen     JournalReviewStatus = "open"
	JournalReviewStatusInReview JournalReviewStatus = "in_review"
	JournalReviewStatusResolved JournalReviewStatus = "resolved"
	JournalReviewStatusReopened JournalReviewStatus = "reopened"
	JournalReviewStatusArchived JournalReviewStatus = "archived"
)

// JournalReview is one journal review, with what the planners need to act on it.
type JournalReview struct {
	Code     string
	Title    string
	Limit    int
	Attempts int
	Amount   float64
	Maximum  float64
	Status   JournalReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalReview) IsTerminal() bool {
	switch j.Status {
	case JournalReviewStatusArchived:
		return true
	}
	return false
}

func (j *JournalReview) CanMoveTo(next JournalReviewStatus) bool {
	switch j.Status {
	case JournalReviewStatusOpen:
		switch next {
		case JournalReviewStatusInReview, JournalReviewStatusArchived:
			return true
		}
		return false
	case JournalReviewStatusInReview:
		return next == JournalReviewStatusResolved || next == JournalReviewStatusReopened
	case JournalReviewStatusResolved:
		switch next {
		case JournalReviewStatusReopened, JournalReviewStatusArchived:
			return true
		}
		return false
	case JournalReviewStatusReopened:
		switch next {
		case JournalReviewStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (j *JournalReview) MoveTo(next JournalReviewStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal review %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalReview) Label() string {
	return fmt.Sprintf("%v: %v", j.Code, j.Title)
}

func (j *JournalReview) ProjectedValue() float64 {
	return math.Round((j.Amount-float64(j.Limit))*100) / 100
}

func (j *JournalReview) Copy() *JournalReview {
	return &JournalReview{
		Code:     j.Code,
		Title:    j.Title,
		Limit:    j.Limit,
		Attempts: j.Attempts,
		Amount:   j.Amount,
		Maximum:  j.Maximum,
		Status:   j.Status,
	}
}

func (j *JournalReview) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalReview starts a journal review in status open.
func NewJournalReview(code string, title string) *JournalReview {
	return &JournalReview{
		Code:     code,
		Title:    title,
		Limit:    0,
		Attempts: 0,
		Amount:   0.0,
		Maximum:  0.0,
		Status:   JournalReviewStatusOpen,
	}
}

// JournalReviewRule is a rule a journal review must pass. Check returns its problems, or none.
type JournalReviewRule interface {
	Check(item *JournalReview) []string
}

type JournalReviewAttemptsRangeRule struct {
	Min int
	Max int
}

var _ JournalReviewRule = (*JournalReviewAttemptsRangeRule)(nil)

func (j *JournalReviewAttemptsRangeRule) Check(item *JournalReview) []string {
	value := item.Attempts
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalReviewAmountRangeRule struct {
	Min float64
	Max float64
}

var _ JournalReviewRule = (*JournalReviewAmountRangeRule)(nil)

func (j *JournalReviewAmountRangeRule) Check(item *JournalReview) []string {
	value := item.Amount
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, j.Max))
	}
	return problems
}

type JournalReviewRequiredTitleRule struct {
	Message string
}

var _ JournalReviewRule = (*JournalReviewRequiredTitleRule)(nil)

func (j *JournalReviewRequiredTitleRule) Check(item *JournalReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalReviewRequiredCodeRule struct {
	Message string
}

var _ JournalReviewRule = (*JournalReviewRequiredCodeRule)(nil)

func (j *JournalReviewRequiredCodeRule) Check(item *JournalReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalReviewTitleLengthRule struct {
	MaxLength int
}

var _ JournalReviewRule = (*JournalReviewTitleLengthRule)(nil)

func (j *JournalReviewTitleLengthRule) Check(item *JournalReview) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

// JournalReviewValidator runs every rule of a journal review.
type JournalReviewValidator struct {
	Rules []JournalReviewRule
}

func (j *JournalReviewValidator) Validate(item *JournalReview) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalReviewValidator) RequireValid(item *JournalReview) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalReviewValidator) ValidateAll(items []*JournalReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalReviewValidator() *JournalReviewValidator {
	return &JournalReviewValidator{
		Rules: []JournalReviewRule{
			&JournalReviewAttemptsRangeRule{Min: 32, Max: 80},
			&JournalReviewAmountRangeRule{Min: 8.4, Max: 555.5},
			&JournalReviewRequiredTitleRule{Message: "journal review needs an entry"},
			&JournalReviewRequiredCodeRule{Message: "journal review needs an entry"},
			&JournalReviewTitleLengthRule{MaxLength: 86400},
		},
	}
}

// JournalReviewModifier is one step of the journal review calculation.
type JournalReviewModifier interface {
	Describe() string
	Adjust(item *JournalReview, value float64) float64
}

type CapJournalReviewAdjuster struct {
	Cap float64
}

var _ JournalReviewModifier = (*CapJournalReviewAdjuster)(nil)

func (c *CapJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalReviewAdjuster) Adjust(item *JournalReview, value float64) float64 {
	return min(value, c.Cap)
}

type TieredJournalReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalReviewModifier = (*TieredJournalReviewAdjuster)(nil)

func (tjra *TieredJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjra.Bounds))
}

func (tjra *TieredJournalReviewAdjuster) Adjust(item *JournalReview, value float64) float64 {
	for index := range len(tjra.Bounds) {
		if value <= tjra.Bounds[index] && index < len(tjra.Rates) {
			return value * tjra.Rates[index]
		}
	}
	return value
}

type MinimumJournalReviewAdjuster struct {
	Minimum float64
}

var _ JournalReviewModifier = (*MinimumJournalReviewAdjuster)(nil)

func (m *MinimumJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalReviewAdjuster) Adjust(item *JournalReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedJournalReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalReviewModifier = (*FlaggedJournalReviewAdjuster)(nil)

func (f *FlaggedJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalReviewAdjuster) Adjust(item *JournalReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentJournalReviewAdjuster struct {
	Percent float64
}

var _ JournalReviewModifier = (*PercentJournalReviewAdjuster)(nil)

func (p *PercentJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalReviewAdjuster) Adjust(item *JournalReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// JournalReviewEngine runs the journal review steps in order and keeps a trace of each.
type JournalReviewEngine struct {
	Steps   []JournalReviewModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalReviewEngine) Price(item *JournalReview) float64 {
	current := item.ProjectedValue()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalReviewEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalReviewEngine) EvaluateAll(items []*JournalReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Price(item)
	}
	return results
}

func DefaultJournalReviewEngine(flagsValue *flags.Registry) *JournalReviewEngine {
	return &JournalReviewEngine{
		Steps: []JournalReviewModifier{
			&CapJournalReviewAdjuster{Cap: 27438.0},
			&TieredJournalReviewAdjuster{Bounds: []float64{723.0, 2360.0}, Rates: []float64{0.99, 1.19}},
			&MinimumJournalReviewAdjuster{Minimum: 37.7},
			&FlaggedJournalReviewAdjuster{Flags: flagsValue, Flag: "journal-review-batched", Percent: 2.2},
			&PercentJournalReviewAdjuster{Percent: -18.8},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 20998.7,
	}
}

// JournalReviewView how screens and exports show a journal review.
type JournalReviewView struct {
	Code         string
	Title        string
	Limit        string
	AttemptsText string
	Amount       string
	Maximum      string
	StatusLabel  string
}

func ToJournalReviewView(item *JournalReview) *JournalReviewView {
	return &JournalReviewView{
		Code:         item.Code,
		Title:        item.Title,
		Limit:        strconv.Itoa(item.Limit),
		AttemptsText: strconv.Itoa(item.Attempts),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToJournalReviewViews(items []*JournalReview) []*JournalReviewView {
	views := []*JournalReviewView{}
	for _, item := range items {
		views = append(views, ToJournalReviewView(item))
	}
	return views
}

func SumJournalReviewView(view *JournalReviewView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedLimit) + float64(parsedAttempts) + parsedAmount, nil
}

// JournalReviewReport totals of journal reviews by title.
type JournalReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalReviewReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalReviewReport(title string, items []*JournalReview, clockValue clock.Clock) *JournalReviewReport {
	groups := collections.GroupBy(items, func(entry *JournalReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalReview) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func JournalReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyJournalReview names the band a journal review score falls in.
func ClassifyJournalReview(score float64) string {
	if score < 19.5 {
		return "minimal"
	}
	if score < 38.1 {
		return "medium"
	}
	if score < 71.2 {
		return "elevated"
	}
	return "low"
}
