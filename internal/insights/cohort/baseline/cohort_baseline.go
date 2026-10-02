// Package baseline holds the cohort baseline records of insights's cohort work, and the rules, stores, and
// calculations around them.
package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortBaselineStatus where a cohort baseline is in its life cycle.
type CohortBaselineStatus string

const (
	CohortBaselineStatusRequested CohortBaselineStatus = "requested"
	CohortBaselineStatusGranted   CohortBaselineStatus = "granted"
	CohortBaselineStatusRevoked   CohortBaselineStatus = "revoked"
	CohortBaselineStatusExpired   CohortBaselineStatus = "expired"
)

// CohortBaseline is a cohort baseline as the cohort team keeps it.
type CohortBaseline struct {
	Code      string
	Title     string
	PackSize  int
	Notes     string
	Maximum   float64
	UpdatedAt int
	Status    CohortBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortBaseline) IsTerminal() bool {
	switch c.Status {
	case CohortBaselineStatusExpired:
		return true
	}
	return false
}

func (c *CohortBaseline) CanMoveTo(next CohortBaselineStatus) bool {
	switch c.Status {
	case CohortBaselineStatusRequested:
		return next == CohortBaselineStatusGranted
	case CohortBaselineStatusGranted:
		return next == CohortBaselineStatusRevoked || next == CohortBaselineStatusExpired
	case CohortBaselineStatusRevoked:
		return next == CohortBaselineStatusExpired
	}
	return false
}

func (c *CohortBaseline) MoveTo(next CohortBaselineStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort baseline %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CohortBaseline) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CohortBaseline) AdjustedVolume() float64 {
	return math.Round((c.Maximum-float64(c.UpdatedAt))*100) / 100
}

func (c *CohortBaseline) Copy() *CohortBaseline {
	return &CohortBaseline{
		Code:      c.Code,
		Title:     c.Title,
		PackSize:  c.PackSize,
		Notes:     c.Notes,
		Maximum:   c.Maximum,
		UpdatedAt: c.UpdatedAt,
		Status:    c.Status,
	}
}

func (c *CohortBaseline) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCohortBaseline starts a cohort baseline in status requested.
func NewCohortBaseline(code string, title string) *CohortBaseline {
	return &CohortBaseline{
		Code:      code,
		Title:     title,
		PackSize:  0,
		Notes:     "",
		Maximum:   0.0,
		UpdatedAt: 0,
		Status:    CohortBaselineStatusRequested,
	}
}

// CohortBaselineRule is a rule a cohort baseline must pass. Check returns its problems, or none.
type CohortBaselineRule interface {
	Check(item *CohortBaseline) []string
}

type CohortBaselineAllowedTitleRule struct {
	Allowed []string
}

var _ CohortBaselineRule = (*CohortBaselineAllowedTitleRule)(nil)

func (c *CohortBaselineAllowedTitleRule) Check(item *CohortBaseline) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type CohortBaselineMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CohortBaselineRule = (*CohortBaselineMaximumRangeRule)(nil)

func (c *CohortBaselineMaximumRangeRule) Check(item *CohortBaseline) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortBaselineRequiredNotesRule struct {
	Message string
}

var _ CohortBaselineRule = (*CohortBaselineRequiredNotesRule)(nil)

func (c *CohortBaselineRequiredNotesRule) Check(item *CohortBaseline) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortBaselineRequiredCodeRule struct {
	Message string
}

var _ CohortBaselineRule = (*CohortBaselineRequiredCodeRule)(nil)

func (c *CohortBaselineRequiredCodeRule) Check(item *CohortBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortBaselinePackSizeRangeRule struct {
	Min int
	Max int
}

var _ CohortBaselineRule = (*CohortBaselinePackSizeRangeRule)(nil)

func (c *CohortBaselinePackSizeRangeRule) Check(item *CohortBaseline) []string {
	value := item.PackSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, c.Max))
	}
	return problems
}

type CohortBaselineRequiredTitleRule struct {
	Message string
}

var _ CohortBaselineRule = (*CohortBaselineRequiredTitleRule)(nil)

func (c *CohortBaselineRequiredTitleRule) Check(item *CohortBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortBaselineValidator runs every rule of a cohort baseline.
type CohortBaselineValidator struct {
	Rules []CohortBaselineRule
}

func (c *CohortBaselineValidator) Validate(item *CohortBaseline) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortBaselineValidator) RequireValid(item *CohortBaseline) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortBaselineValidator) ValidateAll(items []*CohortBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortBaselineValidator() *CohortBaselineValidator {
	return &CohortBaselineValidator{
		Rules: []CohortBaselineRule{
			&CohortBaselineAllowedTitleRule{Allowed: []string{"adaptive", "primary", "primary"}},
			&CohortBaselineMaximumRangeRule{Min: 2.9, Max: 235.3},
			&CohortBaselineRequiredNotesRule{Message: "cohort baseline needs a value"},
			&CohortBaselineRequiredCodeRule{Message: "cohort baseline needs an entry"},
			&CohortBaselinePackSizeRangeRule{Min: 1000, Max: 86400},
			&CohortBaselineRequiredTitleRule{Message: "cohort baseline needs this field"},
		},
	}
}

// CohortBaselineAdjuster is one step of the cohort baseline calculation.
type CohortBaselineAdjuster interface {
	Describe() string
	Adjust(item *CohortBaseline, value float64) float64
}

type CohortBaselineMaximumOffsetAdjuster struct {
	Weight float64
}

var _ CohortBaselineAdjuster = (*CohortBaselineMaximumOffsetAdjuster)(nil)

func (c *CohortBaselineMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", c.Weight)
}

func (c *CohortBaselineMaximumOffsetAdjuster) Adjust(item *CohortBaseline, value float64) float64 {
	return value + item.Maximum*c.Weight
}

type RoundingCohortBaselineAdjuster struct {
	Step float64
}

var _ CohortBaselineAdjuster = (*RoundingCohortBaselineAdjuster)(nil)

func (r *RoundingCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortBaselineAdjuster) Adjust(item *CohortBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapCohortBaselineAdjuster struct {
	Cap float64
}

var _ CohortBaselineAdjuster = (*CapCohortBaselineAdjuster)(nil)

func (c *CapCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortBaselineAdjuster) Adjust(item *CohortBaseline, value float64) float64 {
	return min(value, c.Cap)
}

// CohortBaselineEngine runs the cohort baseline steps in order and keeps a trace of each.
type CohortBaselineEngine struct {
	Steps   []CohortBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortBaselineEngine) Evaluate(item *CohortBaseline) float64 {
	current := item.AdjustedVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CohortBaselineEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortBaselineEngine) EvaluateAll(items []*CohortBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCohortBaselineEngine() *CohortBaselineEngine {
	return &CohortBaselineEngine{
		Steps: []CohortBaselineAdjuster{
			&CohortBaselineMaximumOffsetAdjuster{Weight: 1.98},
			&RoundingCohortBaselineAdjuster{Step: 0.25},
			&CapCohortBaselineAdjuster{Cap: 46079.0},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 31175.3,
	}
}

// CohortBaselineView how screens and exports show a cohort baseline.
type CohortBaselineView struct {
	Code         string
	TitleText    string
	PackSizeText string
	Notes        string
	Maximum      string
	UpdatedAt    string
	StatusLabel  string
}

func ToCohortBaselineView(item *CohortBaseline) *CohortBaselineView {
	return &CohortBaselineView{
		Code:         item.Code,
		TitleText:    item.Title,
		PackSizeText: strconv.Itoa(item.PackSize),
		Notes:        text.Truncate(item.Notes, 120),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCohortBaselineViews(items []*CohortBaseline) []*CohortBaselineView {
	views := []*CohortBaselineView{}
	for _, item := range items {
		views = append(views, ToCohortBaselineView(item))
	}
	return views
}

func SumCohortBaselineView(view *CohortBaselineView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedPackSize) + parsedMaximum + float64(parsedUpdatedAt), nil
}

func CohortBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 3.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CohortBaselineBudgetFit counts how many amounts fit in a budget of 91038.0, in order.
func CohortBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91038.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCohortBaseline runs the default retry policy against a probe that succeeds late.
func ProbeCohortBaseline() int {
	policy := retry.DefaultPolicy("cohort-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeCohortBaselineCode puts a cohort baseline code in its canonical CB- form.
func NormalizeCohortBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CB-") {
		return clean
	}
	return fmt.Sprintf("CB-%v", strings.ReplaceAll(clean, " ", "-"))
}
