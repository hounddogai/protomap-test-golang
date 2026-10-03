// Package batch holds the default handover batch records of storeops's handover work, and the rules, stores,
// and calculations around them.
package batch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultHandoverBatchStatus where a default handover batch is in its life cycle.
type DefaultHandoverBatchStatus string

const (
	DefaultHandoverBatchStatusCreated   DefaultHandoverBatchStatus = "created"
	DefaultHandoverBatchStatusValidated DefaultHandoverBatchStatus = "validated"
	DefaultHandoverBatchStatusPublished DefaultHandoverBatchStatus = "published"
	DefaultHandoverBatchStatusRetired   DefaultHandoverBatchStatus = "retired"
)

// DefaultHandoverBatch is a default handover batch as the handover team keeps it.
type DefaultHandoverBatch struct {
	Code         string
	Title        string
	Timezone     string
	Country      string
	WindowDays   int
	ContactEmail string
	StartsAt     int
	Status       DefaultHandoverBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultHandoverBatch) IsTerminal() bool {
	switch d.Status {
	case DefaultHandoverBatchStatusRetired:
		return true
	}
	return false
}

func (d *DefaultHandoverBatch) CanMoveTo(next DefaultHandoverBatchStatus) bool {
	switch d.Status {
	case DefaultHandoverBatchStatusCreated:
		switch next {
		case DefaultHandoverBatchStatusPublished, DefaultHandoverBatchStatusRetired:
			return true
		}
		return false
	case DefaultHandoverBatchStatusValidated:
		return next == DefaultHandoverBatchStatusPublished || next == DefaultHandoverBatchStatusRetired
	case DefaultHandoverBatchStatusPublished:
		switch next {
		case DefaultHandoverBatchStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultHandoverBatch) MoveTo(next DefaultHandoverBatchStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default handover batch %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultHandoverBatch) Label() string {
	return fmt.Sprintf("%v %v", "default handover batch", d.Code)
}

func (d *DefaultHandoverBatch) AdjustedVolume() float64 {
	return math.Round((float64(d.StartsAt)+float64(d.WindowDays))*100) / 100
}

func (d *DefaultHandoverBatch) Copy() *DefaultHandoverBatch {
	return &DefaultHandoverBatch{
		Code:         d.Code,
		Title:        d.Title,
		Timezone:     d.Timezone,
		Country:      d.Country,
		WindowDays:   d.WindowDays,
		ContactEmail: d.ContactEmail,
		StartsAt:     d.StartsAt,
		Status:       d.Status,
	}
}

func (d *DefaultHandoverBatch) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDefaultHandoverBatch starts a default handover batch in status created.
func NewDefaultHandoverBatch(code string, title string) *DefaultHandoverBatch {
	return &DefaultHandoverBatch{
		Code:         code,
		Title:        title,
		Timezone:     "",
		Country:      "",
		WindowDays:   0,
		ContactEmail: "",
		StartsAt:     0,
		Status:       DefaultHandoverBatchStatusCreated,
	}
}

// DefaultHandoverBatchRule is a rule a default handover batch must pass. Check returns its problems, or none.
type DefaultHandoverBatchRule interface {
	Check(item *DefaultHandoverBatch) []string
}

type DefaultHandoverBatchCodePrefixRule struct {
	Prefix string
}

var _ DefaultHandoverBatchRule = (*DefaultHandoverBatchCodePrefixRule)(nil)

func (d *DefaultHandoverBatchCodePrefixRule) Check(item *DefaultHandoverBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultHandoverBatchCountryLengthRule struct {
	MaxLength int
}

var _ DefaultHandoverBatchRule = (*DefaultHandoverBatchCountryLengthRule)(nil)

func (d *DefaultHandoverBatchCountryLengthRule) Check(item *DefaultHandoverBatch) []string {
	size := len(item.Country)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultHandoverBatchRequiredTitleRule struct {
	Message string
}

var _ DefaultHandoverBatchRule = (*DefaultHandoverBatchRequiredTitleRule)(nil)

func (d *DefaultHandoverBatchRequiredTitleRule) Check(item *DefaultHandoverBatch) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultHandoverBatchRequiredCountryRule struct {
	Message string
}

var _ DefaultHandoverBatchRule = (*DefaultHandoverBatchRequiredCountryRule)(nil)

func (d *DefaultHandoverBatchRequiredCountryRule) Check(item *DefaultHandoverBatch) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultHandoverBatchCodeLengthRule struct {
	MaxLength int
}

var _ DefaultHandoverBatchRule = (*DefaultHandoverBatchCodeLengthRule)(nil)

func (d *DefaultHandoverBatchCodeLengthRule) Check(item *DefaultHandoverBatch) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultHandoverBatchValidator runs every rule of a default handover batch.
type DefaultHandoverBatchValidator struct {
	Rules []DefaultHandoverBatchRule
}

func (d *DefaultHandoverBatchValidator) Validate(item *DefaultHandoverBatch) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultHandoverBatchValidator) RequireValid(item *DefaultHandoverBatch) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultHandoverBatchValidator) ValidateAll(items []*DefaultHandoverBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultHandoverBatchValidator() *DefaultHandoverBatchValidator {
	return &DefaultHandoverBatchValidator{
		Rules: []DefaultHandoverBatchRule{
			&DefaultHandoverBatchCodePrefixRule{Prefix: "X"},
			&DefaultHandoverBatchCountryLengthRule{MaxLength: 16},
			&DefaultHandoverBatchRequiredTitleRule{Message: "default handover batch needs a value"},
			&DefaultHandoverBatchRequiredCountryRule{Message: "default handover batch needs an entry"},
			&DefaultHandoverBatchCodeLengthRule{MaxLength: 80},
		},
	}
}

// DefaultHandoverBatchModifier is one step of the default handover batch calculation.
type DefaultHandoverBatchModifier interface {
	Describe() string
	Adjust(item *DefaultHandoverBatch, value float64) float64
}

type MinimumDefaultHandoverBatchAdjuster struct {
	Minimum float64
}

var _ DefaultHandoverBatchModifier = (*MinimumDefaultHandoverBatchAdjuster)(nil)

func (m *MinimumDefaultHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultHandoverBatchAdjuster) Adjust(item *DefaultHandoverBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDefaultHandoverBatchAdjuster struct {
	Percent float64
}

var _ DefaultHandoverBatchModifier = (*PercentDefaultHandoverBatchAdjuster)(nil)

func (p *PercentDefaultHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultHandoverBatchAdjuster) Adjust(item *DefaultHandoverBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDefaultHandoverBatchAdjuster struct {
	Cap float64
}

var _ DefaultHandoverBatchModifier = (*CapDefaultHandoverBatchAdjuster)(nil)

func (c *CapDefaultHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultHandoverBatchAdjuster) Adjust(item *DefaultHandoverBatch, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedDefaultHandoverBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultHandoverBatchModifier = (*FlaggedDefaultHandoverBatchAdjuster)(nil)

func (f *FlaggedDefaultHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultHandoverBatchAdjuster) Adjust(item *DefaultHandoverBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DefaultHandoverBatchWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ DefaultHandoverBatchModifier = (*DefaultHandoverBatchWindowDaysOffsetAdjuster)(nil)

func (d *DefaultHandoverBatchWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", d.Weight)
}

func (d *DefaultHandoverBatchWindowDaysOffsetAdjuster) Adjust(item *DefaultHandoverBatch, value float64) float64 {
	return value + float64(item.WindowDays)*d.Weight
}

// DefaultHandoverBatchEngine runs the default handover batch steps in order and keeps a trace of each.
type DefaultHandoverBatchEngine struct {
	Steps   []DefaultHandoverBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultHandoverBatchEngine) Price(item *DefaultHandoverBatch) float64 {
	current := item.AdjustedVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultHandoverBatchEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultHandoverBatchEngine) EvaluateAll(items []*DefaultHandoverBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultHandoverBatchEngine(flagsValue *flags.Registry) *DefaultHandoverBatchEngine {
	return &DefaultHandoverBatchEngine{
		Steps: []DefaultHandoverBatchModifier{
			&MinimumDefaultHandoverBatchAdjuster{Minimum: 12.1},
			&PercentDefaultHandoverBatchAdjuster{Percent: 24.4},
			&CapDefaultHandoverBatchAdjuster{Cap: 40269.0},
			&FlaggedDefaultHandoverBatchAdjuster{
				Flags:   flagsValue,
				Flag:    "default-handover-batch-default",
				Percent: -3.1,
			},
			&DefaultHandoverBatchWindowDaysOffsetAdjuster{Weight: 1.73},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 22357.6,
	}
}

// DefaultHandoverBatchView how screens and exports show a default handover batch.
type DefaultHandoverBatchView struct {
	CodeText         string
	TitleText        string
	Timezone         string
	Country          string
	WindowDays       string
	ContactEmailText string
	StartsAt         string
	StatusLabel      string
}

func ToDefaultHandoverBatchView(item *DefaultHandoverBatch) *DefaultHandoverBatchView {
	return &DefaultHandoverBatchView{
		CodeText:         item.Code,
		TitleText:        item.Title,
		Timezone:         text.Truncate(item.Timezone, 64),
		Country:          item.Country,
		WindowDays:       strconv.Itoa(item.WindowDays),
		ContactEmailText: text.Truncate(item.ContactEmail, 120),
		StartsAt:         strconv.Itoa(item.StartsAt),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultHandoverBatchViews(items []*DefaultHandoverBatch) []*DefaultHandoverBatchView {
	views := []*DefaultHandoverBatchView{}
	for _, item := range items {
		views = append(views, ToDefaultHandoverBatchView(item))
	}
	return views
}

func SumDefaultHandoverBatchView(view *DefaultHandoverBatchView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedStartsAt), nil
}

// DefaultHandoverBatchReport totals of default handover batches by country.
type DefaultHandoverBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultHandoverBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultHandoverBatchReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"country", "count", "total", "share"})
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

func BuildDefaultHandoverBatchReport(title string, items []*DefaultHandoverBatch, clockValue clock.Clock) *DefaultHandoverBatchReport {
	groups := collections.GroupBy(items, func(entry *DefaultHandoverBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultHandoverBatch) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultHandoverBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultHandoverBatch names the band a default handover batch score falls in.
func ClassifyDefaultHandoverBatch(score float64) string {
	if score < 54.5 {
		return "critical"
	}
	if score < 72.1 {
		return "medium"
	}
	if score < 99.4 {
		return "minimal"
	}
	return "watch"
}

// NormalizeDefaultHandoverBatchCode puts a default handover batch code in its canonical DHB- form.
func NormalizeDefaultHandoverBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DHB-") {
		return clean
	}
	return fmt.Sprintf("DHB-%v", strings.ReplaceAll(clean, " ", "-"))
}
