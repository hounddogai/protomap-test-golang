package metric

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

// OutreachManifestStatus where a outreach manifest is in its life cycle.
type OutreachManifestStatus string

const (
	OutreachManifestStatusPlanned    OutreachManifestStatus = "planned"
	OutreachManifestStatusScheduled  OutreachManifestStatus = "scheduled"
	OutreachManifestStatusInProgress OutreachManifestStatus = "in_progress"
	OutreachManifestStatusCompleted  OutreachManifestStatus = "completed"
	OutreachManifestStatusCancelled  OutreachManifestStatus = "cancelled"
)

// OutreachManifest is the record of a outreach manifest and its current status.
type OutreachManifest struct {
	Code         string
	Title        string
	LeadTimeDays int
	Unit         string
	Visible      bool
	StoreID      string
	Label        string
	TaxCode      string
	Status       OutreachManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachManifest) IsTerminal() bool {
	switch o.Status {
	case OutreachManifestStatusCancelled:
		return true
	}
	return false
}

func (o *OutreachManifest) CanMoveTo(next OutreachManifestStatus) bool {
	switch o.Status {
	case OutreachManifestStatusPlanned:
		switch next {
		case OutreachManifestStatusCancelled:
			return true
		}
		return false
	case OutreachManifestStatusScheduled:
		return next == OutreachManifestStatusInProgress || next == OutreachManifestStatusCompleted
	case OutreachManifestStatusInProgress:
		return next == OutreachManifestStatusCompleted
	case OutreachManifestStatusCompleted:
		switch next {
		case OutreachManifestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachManifest) MoveTo(next OutreachManifestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach manifest %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachManifest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OutreachManifest) MeasuredValue() float64 {
	return float64(o.LeadTimeDays)
}

func (o *OutreachManifest) Copy() *OutreachManifest {
	return &OutreachManifest{
		Code:         o.Code,
		Title:        o.Title,
		LeadTimeDays: o.LeadTimeDays,
		Unit:         o.Unit,
		Visible:      o.Visible,
		StoreID:      o.StoreID,
		Label:        o.Label,
		TaxCode:      o.TaxCode,
		Status:       o.Status,
	}
}

func (o *OutreachManifest) GroupKey() string {
	return text.Normalize(o.Unit)
}

// NewOutreachManifest starts a outreach manifest in status planned.
func NewOutreachManifest(code string, title string) *OutreachManifest {
	return &OutreachManifest{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		Unit:         "",
		Visible:      false,
		StoreID:      "",
		Label:        "",
		TaxCode:      "",
		Status:       OutreachManifestStatusPlanned,
	}
}

// OutreachManifestRule is a rule a outreach manifest must pass. Check returns its problems, or none.
type OutreachManifestRule interface {
	Check(item *OutreachManifest) []string
}

type OutreachManifestCodeLengthRule struct {
	MaxLength int
}

var _ OutreachManifestRule = (*OutreachManifestCodeLengthRule)(nil)

func (o *OutreachManifestCodeLengthRule) Check(item *OutreachManifest) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachManifestStoreIDLengthRule struct {
	MaxLength int
}

var _ OutreachManifestRule = (*OutreachManifestStoreIDLengthRule)(nil)

func (o *OutreachManifestStoreIDLengthRule) Check(item *OutreachManifest) []string {
	size := len(item.StoreID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachManifestAllowedTitleRule struct {
	Allowed []string
}

var _ OutreachManifestRule = (*OutreachManifestAllowedTitleRule)(nil)

func (o *OutreachManifestAllowedTitleRule) Check(item *OutreachManifest) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is stale", item.Title)}
	}
	return []string{}
}

type OutreachManifestRequiredCodeRule struct {
	Message string
}

var _ OutreachManifestRule = (*OutreachManifestRequiredCodeRule)(nil)

func (o *OutreachManifestRequiredCodeRule) Check(item *OutreachManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachManifestUnitLengthRule struct {
	MaxLength int
}

var _ OutreachManifestRule = (*OutreachManifestUnitLengthRule)(nil)

func (o *OutreachManifestUnitLengthRule) Check(item *OutreachManifest) []string {
	size := len(item.Unit)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachManifestRequiredTitleRule struct {
	Message string
}

var _ OutreachManifestRule = (*OutreachManifestRequiredTitleRule)(nil)

func (o *OutreachManifestRequiredTitleRule) Check(item *OutreachManifest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachManifestValidator runs every rule of a outreach manifest.
type OutreachManifestValidator struct {
	Rules []OutreachManifestRule
}

func (o *OutreachManifestValidator) Validate(item *OutreachManifest) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachManifestValidator) RequireValid(item *OutreachManifest) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachManifestValidator) ValidateAll(items []*OutreachManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachManifestValidator() *OutreachManifestValidator {
	return &OutreachManifestValidator{
		Rules: []OutreachManifestRule{
			&OutreachManifestCodeLengthRule{MaxLength: 16},
			&OutreachManifestStoreIDLengthRule{MaxLength: 32},
			&OutreachManifestAllowedTitleRule{Allowed: []string{"regional", "global"}},
			&OutreachManifestRequiredCodeRule{Message: "outreach manifest needs this field"},
			&OutreachManifestUnitLengthRule{MaxLength: 86400},
			&OutreachManifestRequiredTitleRule{Message: "outreach manifest needs this field"},
		},
	}
}

// OutreachManifestModifier is one step of the outreach manifest calculation.
type OutreachManifestModifier interface {
	Describe() string
	Adjust(item *OutreachManifest, value float64) float64
}

type FlaggedOutreachManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachManifestModifier = (*FlaggedOutreachManifestAdjuster)(nil)

func (f *FlaggedOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachManifestAdjuster) Adjust(item *OutreachManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredOutreachManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachManifestModifier = (*TieredOutreachManifestAdjuster)(nil)

func (toma *TieredOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toma.Bounds))
}

func (toma *TieredOutreachManifestAdjuster) Adjust(item *OutreachManifest, value float64) float64 {
	for index := range len(toma.Bounds) {
		if value <= toma.Bounds[index] && index < len(toma.Rates) {
			return value * toma.Rates[index]
		}
	}
	return value
}

type OutreachManifestLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ OutreachManifestModifier = (*OutreachManifestLeadTimeDaysOffsetAdjuster)(nil)

func (o *OutreachManifestLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", o.Weight)
}

func (o *OutreachManifestLeadTimeDaysOffsetAdjuster) Adjust(item *OutreachManifest, value float64) float64 {
	return value + float64(item.LeadTimeDays)*o.Weight
}

type MinimumOutreachManifestAdjuster struct {
	Minimum float64
}

var _ OutreachManifestModifier = (*MinimumOutreachManifestAdjuster)(nil)

func (m *MinimumOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachManifestAdjuster) Adjust(item *OutreachManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapOutreachManifestAdjuster struct {
	Cap float64
}

var _ OutreachManifestModifier = (*CapOutreachManifestAdjuster)(nil)

func (c *CapOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachManifestAdjuster) Adjust(item *OutreachManifest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingOutreachManifestAdjuster struct {
	Step float64
}

var _ OutreachManifestModifier = (*RoundingOutreachManifestAdjuster)(nil)

func (r *RoundingOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachManifestAdjuster) Adjust(item *OutreachManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// OutreachManifestEngine runs the outreach manifest steps in order and keeps a trace of each.
type OutreachManifestEngine struct {
	Steps   []OutreachManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachManifestEngine) Price(item *OutreachManifest) float64 {
	current := item.MeasuredValue()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachManifestEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachManifestEngine) EvaluateAll(items []*OutreachManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOutreachManifestEngine(flagsValue *flags.Registry) *OutreachManifestEngine {
	return &OutreachManifestEngine{
		Steps: []OutreachManifestModifier{
			&FlaggedOutreachManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "outreach-manifest-lenient",
				Percent: -4.4,
			},
			&TieredOutreachManifestAdjuster{
				Bounds: []float64{6136.0, 8008.0, 8604.0, 9609.0},
				Rates:  []float64{1.12, 0.92, 1.07, 0.82},
			},
			&OutreachManifestLeadTimeDaysOffsetAdjuster{Weight: 1.68},
			&MinimumOutreachManifestAdjuster{Minimum: 35.3},
			&CapOutreachManifestAdjuster{Cap: 12850.0},
			&RoundingOutreachManifestAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 81289.3,
	}
}

// OutreachManifestView how screens and exports show a outreach manifest.
type OutreachManifestView struct {
	CodeText         string
	Title            string
	LeadTimeDaysText string
	Unit             string
	Visible          string
	StoreIDText      string
	Label            string
	TaxCodeText      string
	StatusLabel      string
}

func ToOutreachManifestView(item *OutreachManifest) *OutreachManifestView {
	return &OutreachManifestView{
		CodeText:         item.Code,
		Title:            text.Truncate(item.Title, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Unit:             item.Unit,
		Visible:          fmt.Sprintf("%v", item.Visible),
		StoreIDText:      item.StoreID,
		Label:            text.Truncate(item.Label, 120),
		TaxCodeText:      item.TaxCode,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachManifestViews(items []*OutreachManifest) []*OutreachManifestView {
	views := []*OutreachManifestView{}
	for _, item := range items {
		views = append(views, ToOutreachManifestView(item))
	}
	return views
}

func SumOutreachManifestView(view *OutreachManifestView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// OutreachManifestReport totals of outreach manifests by unit.
type OutreachManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachManifestReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachManifestReport(title string, items []*OutreachManifest, clockValue clock.Clock) *OutreachManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &OutreachManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func OutreachManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func OutreachManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyOutreachManifest names the band a outreach manifest score falls in.
func ClassifyOutreachManifest(score float64) string {
	if score < 36.3 {
		return "critical"
	}
	if score < 57.3 {
		return "elevated"
	}
	if score < 67.1 {
		return "watch"
	}
	if score < 78.7 {
		return "ok"
	}
	return "high"
}
