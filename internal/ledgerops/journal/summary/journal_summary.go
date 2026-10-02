// Package summary holds the journal summary records of ledgerops's journal work, and the rules, stores, and
// calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalSummaryStatus where a journal summary is in its life cycle.
type JournalSummaryStatus string

const (
	JournalSummaryStatusRequested JournalSummaryStatus = "requested"
	JournalSummaryStatusGranted   JournalSummaryStatus = "granted"
	JournalSummaryStatusRevoked   JournalSummaryStatus = "revoked"
	JournalSummaryStatusExpired   JournalSummaryStatus = "expired"
)

// JournalSummary is one journal summary, with what the planners need to act on it.
type JournalSummary struct {
	Code       string
	Title      string
	Label      string
	Approved   bool
	Attempts   int
	Priority   int
	ExpiresAt  int
	PackSize   int
	Quantity   int
	BasketSize int
	Status     JournalSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalSummary) IsTerminal() bool {
	switch j.Status {
	case JournalSummaryStatusExpired:
		return true
	}
	return false
}

func (j *JournalSummary) CanMoveTo(next JournalSummaryStatus) bool {
	switch j.Status {
	case JournalSummaryStatusRequested:
		switch next {
		case JournalSummaryStatusRevoked, JournalSummaryStatusExpired:
			return true
		}
		return false
	case JournalSummaryStatusGranted:
		switch next {
		case JournalSummaryStatusRevoked:
			return true
		}
		return false
	case JournalSummaryStatusRevoked:
		switch next {
		case JournalSummaryStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (j *JournalSummary) MoveTo(next JournalSummaryStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal summary %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (j *JournalSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "journal summary", j.Code)
}

func (j *JournalSummary) NetVolume() float64 {
	return math.Round((float64(j.PackSize)+float64(j.ExpiresAt))*100) / 100
}

func (j *JournalSummary) Copy() *JournalSummary {
	return &JournalSummary{
		Code:       j.Code,
		Title:      j.Title,
		Label:      j.Label,
		Approved:   j.Approved,
		Attempts:   j.Attempts,
		Priority:   j.Priority,
		ExpiresAt:  j.ExpiresAt,
		PackSize:   j.PackSize,
		Quantity:   j.Quantity,
		BasketSize: j.BasketSize,
		Status:     j.Status,
	}
}

func (j *JournalSummary) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalSummary starts a journal summary in status requested.
func NewJournalSummary(code string, title string) *JournalSummary {
	return &JournalSummary{
		Code:       code,
		Title:      title,
		Label:      "",
		Approved:   false,
		Attempts:   0,
		Priority:   0,
		ExpiresAt:  0,
		PackSize:   0,
		Quantity:   0,
		BasketSize: 0,
		Status:     JournalSummaryStatusRequested,
	}
}

// JournalSummaryRule is a rule a journal summary must pass. Check returns its problems, or none.
type JournalSummaryRule interface {
	Check(item *JournalSummary) []string
}

type JournalSummaryRequiredTitleRule struct {
	Message string
}

var _ JournalSummaryRule = (*JournalSummaryRequiredTitleRule)(nil)

func (j *JournalSummaryRequiredTitleRule) Check(item *JournalSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalSummaryLabelLengthRule struct {
	MaxLength int
}

var _ JournalSummaryRule = (*JournalSummaryLabelLengthRule)(nil)

func (j *JournalSummaryLabelLengthRule) Check(item *JournalSummary) []string {
	size := len(item.Label)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalSummaryAllowedTitleRule struct {
	Allowed []string
}

var _ JournalSummaryRule = (*JournalSummaryAllowedTitleRule)(nil)

func (j *JournalSummaryAllowedTitleRule) Check(item *JournalSummary) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is below minimum", item.Title)}
	}
	return []string{}
}

type JournalSummaryTitleLengthRule struct {
	MaxLength int
}

var _ JournalSummaryRule = (*JournalSummaryTitleLengthRule)(nil)

func (j *JournalSummaryTitleLengthRule) Check(item *JournalSummary) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalSummaryCodeLengthRule struct {
	MaxLength int
}

var _ JournalSummaryRule = (*JournalSummaryCodeLengthRule)(nil)

func (j *JournalSummaryCodeLengthRule) Check(item *JournalSummary) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalSummaryRequiredCodeRule struct {
	Message string
}

var _ JournalSummaryRule = (*JournalSummaryRequiredCodeRule)(nil)

func (j *JournalSummaryRequiredCodeRule) Check(item *JournalSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalSummaryValidator runs every rule of a journal summary.
type JournalSummaryValidator struct {
	Rules []JournalSummaryRule
}

func (j *JournalSummaryValidator) Validate(item *JournalSummary) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalSummaryValidator) RequireValid(item *JournalSummary) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalSummaryValidator) ValidateAll(items []*JournalSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalSummaryValidator() *JournalSummaryValidator {
	return &JournalSummaryValidator{
		Rules: []JournalSummaryRule{
			&JournalSummaryRequiredTitleRule{Message: "journal summary needs a value"},
			&JournalSummaryLabelLengthRule{MaxLength: 64},
			&JournalSummaryAllowedTitleRule{Allowed: []string{"global", "global", "manual"}},
			&JournalSummaryTitleLengthRule{MaxLength: 3600},
			&JournalSummaryCodeLengthRule{MaxLength: 86400},
			&JournalSummaryRequiredCodeRule{Message: "journal summary needs a value"},
		},
	}
}

// JournalSummaryAdjuster is one step of the journal summary calculation.
type JournalSummaryAdjuster interface {
	Describe() string
	Adjust(item *JournalSummary, value float64) float64
}

type RoundingJournalSummaryAdjuster struct {
	Step float64
}

var _ JournalSummaryAdjuster = (*RoundingJournalSummaryAdjuster)(nil)

func (r *RoundingJournalSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalSummaryAdjuster) Adjust(item *JournalSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumJournalSummaryAdjuster struct {
	Minimum float64
}

var _ JournalSummaryAdjuster = (*MinimumJournalSummaryAdjuster)(nil)

func (m *MinimumJournalSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalSummaryAdjuster) Adjust(item *JournalSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleJournalSummaryAdjuster struct {
	Factors map[string]float64
}

var _ JournalSummaryAdjuster = (*TitleJournalSummaryAdjuster)(nil)

func (tjsa *TitleJournalSummaryAdjuster) Describe() string {
	return "by title"
}

func (tjsa *TitleJournalSummaryAdjuster) Adjust(item *JournalSummary, value float64) float64 {
	factor, ok := tjsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentJournalSummaryAdjuster struct {
	Percent float64
}

var _ JournalSummaryAdjuster = (*PercentJournalSummaryAdjuster)(nil)

func (p *PercentJournalSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalSummaryAdjuster) Adjust(item *JournalSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// JournalSummaryEngine runs the journal summary steps in order and keeps a trace of each.
type JournalSummaryEngine struct {
	Steps   []JournalSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalSummaryEngine) Evaluate(item *JournalSummary) float64 {
	current := item.NetVolume()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalSummaryEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalSummaryEngine) EvaluateAll(items []*JournalSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Evaluate(item)
	}
	return results
}

func DefaultJournalSummaryEngine() *JournalSummaryEngine {
	return &JournalSummaryEngine{
		Steps: []JournalSummaryAdjuster{
			&RoundingJournalSummaryAdjuster{Step: 0.5},
			&MinimumJournalSummaryAdjuster{Minimum: 2.2},
			&TitleJournalSummaryAdjuster{
				Factors: map[string]float64{"north": 1.38, "west": 1.18, "south": 1.26},
			},
			&PercentJournalSummaryAdjuster{Percent: 21.8},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 86252.8,
	}
}

// JournalSummaryView how screens and exports show a journal summary.
type JournalSummaryView struct {
	Code         string
	TitleText    string
	Label        string
	ApprovedText string
	Attempts     string
	PriorityText string
	ExpiresAt    string
	PackSize     string
	QuantityText string
	BasketSize   string
	StatusLabel  string
}

func ToJournalSummaryView(item *JournalSummary) *JournalSummaryView {
	return &JournalSummaryView{
		Code:         text.Truncate(item.Code, 40),
		TitleText:    text.Truncate(item.Title, 80),
		Label:        text.Truncate(item.Label, 40),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Attempts:     strconv.Itoa(item.Attempts),
		PriorityText: strconv.Itoa(item.Priority),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		PackSize:     strconv.Itoa(item.PackSize),
		QuantityText: strconv.Itoa(item.Quantity),
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToJournalSummaryViews(items []*JournalSummary) []*JournalSummaryView {
	views := []*JournalSummaryView{}
	for _, item := range items {
		views = append(views, ToJournalSummaryView(item))
	}
	return views
}

func SumJournalSummaryView(view *JournalSummaryView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedPriority) + float64(parsedExpiresAt), nil
}

func JournalSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeJournalSummaryCode puts a journal summary code in its canonical JS- form.
func NormalizeJournalSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JS-") {
		return clean
	}
	return fmt.Sprintf("JS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeJournalSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func JournalSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
