package plan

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

// ClearanceEntryStatus where a clearance entry is in its life cycle.
type ClearanceEntryStatus string

const (
	ClearanceEntryStatusNew     ClearanceEntryStatus = "new"
	ClearanceEntryStatusQueued  ClearanceEntryStatus = "queued"
	ClearanceEntryStatusRunning ClearanceEntryStatus = "running"
	ClearanceEntryStatusDone    ClearanceEntryStatus = "done"
	ClearanceEntryStatusFailed  ClearanceEntryStatus = "failed"
)

// ClearanceEntry is a clearance entry as the clearance team keeps it.
type ClearanceEntry struct {
	Code       string
	Label      string
	Locale     string
	Sequence   int
	Phone      string
	Country    string
	Timezone   string
	VendorID   string
	Ceiling    float64
	Reviewer   string
	WindowDays int
	Status     ClearanceEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceEntry) IsTerminal() bool {
	switch c.Status {
	case ClearanceEntryStatusFailed:
		return true
	}
	return false
}

func (c *ClearanceEntry) CanMoveTo(next ClearanceEntryStatus) bool {
	switch c.Status {
	case ClearanceEntryStatusNew:
		return next == ClearanceEntryStatusRunning
	case ClearanceEntryStatusQueued:
		switch next {
		case ClearanceEntryStatusRunning:
			return true
		}
		return false
	case ClearanceEntryStatusRunning:
		return next == ClearanceEntryStatusDone || next == ClearanceEntryStatusFailed
	case ClearanceEntryStatusDone:
		switch next {
		case ClearanceEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceEntry) MoveTo(next ClearanceEntryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance entry %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceEntry) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "clearance entry", c.Code)
}

func (c *ClearanceEntry) EffectiveVolume() float64 {
	return math.Round((float64(c.Sequence)-c.Ceiling)*100) / 100
}

func (c *ClearanceEntry) Copy() *ClearanceEntry {
	return &ClearanceEntry{
		Code:       c.Code,
		Label:      c.Label,
		Locale:     c.Locale,
		Sequence:   c.Sequence,
		Phone:      c.Phone,
		Country:    c.Country,
		Timezone:   c.Timezone,
		VendorID:   c.VendorID,
		Ceiling:    c.Ceiling,
		Reviewer:   c.Reviewer,
		WindowDays: c.WindowDays,
		Status:     c.Status,
	}
}

func (c *ClearanceEntry) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewClearanceEntry starts a clearance entry in status new.
func NewClearanceEntry(code string, label string) *ClearanceEntry {
	return &ClearanceEntry{
		Code:       code,
		Label:      label,
		Locale:     "",
		Sequence:   0,
		Phone:      "",
		Country:    "",
		Timezone:   "",
		VendorID:   "",
		Ceiling:    0.0,
		Reviewer:   "",
		WindowDays: 0,
		Status:     ClearanceEntryStatusNew,
	}
}

// ClearanceEntryRule is a rule a clearance entry must pass. Check returns its problems, or none.
type ClearanceEntryRule interface {
	Check(item *ClearanceEntry) []string
}

type ClearanceEntryRequiredCodeRule struct {
	Message string
}

var _ ClearanceEntryRule = (*ClearanceEntryRequiredCodeRule)(nil)

func (c *ClearanceEntryRequiredCodeRule) Check(item *ClearanceEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceEntryPhoneLengthRule struct {
	MaxLength int
}

var _ ClearanceEntryRule = (*ClearanceEntryPhoneLengthRule)(nil)

func (c *ClearanceEntryPhoneLengthRule) Check(item *ClearanceEntry) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceEntryLabelLengthRule struct {
	MaxLength int
}

var _ ClearanceEntryRule = (*ClearanceEntryLabelLengthRule)(nil)

func (c *ClearanceEntryLabelLengthRule) Check(item *ClearanceEntry) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceEntryRequiredLocaleRule struct {
	Message string
}

var _ ClearanceEntryRule = (*ClearanceEntryRequiredLocaleRule)(nil)

func (c *ClearanceEntryRequiredLocaleRule) Check(item *ClearanceEntry) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceEntrySequenceRangeRule struct {
	Min int
	Max int
}

var _ ClearanceEntryRule = (*ClearanceEntrySequenceRangeRule)(nil)

func (c *ClearanceEntrySequenceRangeRule) Check(item *ClearanceEntry) []string {
	value := item.Sequence
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, c.Max))
	}
	return problems
}

type ClearanceEntryCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceEntryRule = (*ClearanceEntryCodeLengthRule)(nil)

func (c *ClearanceEntryCodeLengthRule) Check(item *ClearanceEntry) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceEntryValidator runs every rule of a clearance entry.
type ClearanceEntryValidator struct {
	Rules []ClearanceEntryRule
}

func (c *ClearanceEntryValidator) Validate(item *ClearanceEntry) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClearanceEntryValidator) RequireValid(item *ClearanceEntry) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceEntryValidator) ValidateAll(items []*ClearanceEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceEntryValidator() *ClearanceEntryValidator {
	return &ClearanceEntryValidator{
		Rules: []ClearanceEntryRule{
			&ClearanceEntryRequiredCodeRule{Message: "clearance entry needs a value"},
			&ClearanceEntryPhoneLengthRule{MaxLength: 86400},
			&ClearanceEntryLabelLengthRule{MaxLength: 3600},
			&ClearanceEntryRequiredLocaleRule{Message: "clearance entry needs this field"},
			&ClearanceEntrySequenceRangeRule{Min: 16, Max: 80},
			&ClearanceEntryCodeLengthRule{MaxLength: 80},
		},
	}
}

// ClearanceEntryStep is one step of the clearance entry calculation.
type ClearanceEntryStep interface {
	Describe() string
	Adjust(item *ClearanceEntry, value float64) float64
}

type RoundingClearanceEntryAdjuster struct {
	Step float64
}

var _ ClearanceEntryStep = (*RoundingClearanceEntryAdjuster)(nil)

func (r *RoundingClearanceEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceEntryAdjuster) Adjust(item *ClearanceEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapClearanceEntryAdjuster struct {
	Cap float64
}

var _ ClearanceEntryStep = (*CapClearanceEntryAdjuster)(nil)

func (c *CapClearanceEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceEntryAdjuster) Adjust(item *ClearanceEntry, value float64) float64 {
	return min(value, c.Cap)
}

type PercentClearanceEntryAdjuster struct {
	Percent float64
}

var _ ClearanceEntryStep = (*PercentClearanceEntryAdjuster)(nil)

func (p *PercentClearanceEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceEntryAdjuster) Adjust(item *ClearanceEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ClearanceEntryEngine runs the clearance entry steps in order and keeps a trace of each.
type ClearanceEntryEngine struct {
	Steps   []ClearanceEntryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceEntryEngine) Price(item *ClearanceEntry) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceEntryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceEntryEngine) EvaluateAll(items []*ClearanceEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClearanceEntryEngine() *ClearanceEntryEngine {
	return &ClearanceEntryEngine{
		Steps: []ClearanceEntryStep{
			&RoundingClearanceEntryAdjuster{Step: 0.1},
			&CapClearanceEntryAdjuster{Cap: 35532.0},
			&PercentClearanceEntryAdjuster{Percent: -8.5},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 1871.9,
	}
}

// ClearanceEntryView how screens and exports show a clearance entry.
type ClearanceEntryView struct {
	Code           string
	LabelText      string
	Locale         string
	Sequence       string
	Phone          string
	Country        string
	Timezone       string
	VendorID       string
	Ceiling        string
	ReviewerText   string
	WindowDaysText string
	StatusLabel    string
}

func ToClearanceEntryView(item *ClearanceEntry) *ClearanceEntryView {
	return &ClearanceEntryView{
		Code:           item.Code,
		LabelText:      text.Truncate(item.Label, 40),
		Locale:         item.Locale,
		Sequence:       strconv.Itoa(item.Sequence),
		Phone:          item.Phone,
		Country:        item.Country,
		Timezone:       text.Truncate(item.Timezone, 64),
		VendorID:       item.VendorID,
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ReviewerText:   text.Truncate(item.Reviewer, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceEntryViews(items []*ClearanceEntry) []*ClearanceEntryView {
	views := []*ClearanceEntryView{}
	for _, item := range items {
		views = append(views, ToClearanceEntryView(item))
	}
	return views
}

func SumClearanceEntryView(view *ClearanceEntryView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedSequence) + parsedCeiling + float64(parsedWindowDays), nil
}

// ClearanceEntryReport totals of clearance entries by locale.
type ClearanceEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceEntryReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClearanceEntryReport(title string, items []*ClearanceEntry, clockValue clock.Clock) *ClearanceEntryReport {
	groups := collections.GroupBy(items, func(entry *ClearanceEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceEntry) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyClearanceEntry names the band a clearance entry score falls in.
func ClassifyClearanceEntry(score float64) string {
	if score < 24.2 {
		return "minimal"
	}
	if score < 38.3 {
		return "high"
	}
	return "watch"
}

func ClearanceEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeClearanceEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
