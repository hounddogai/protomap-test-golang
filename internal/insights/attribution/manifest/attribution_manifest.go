// Package manifest holds the attribution manifest records of insights's attribution work, and the rules,
// stores, and calculations around them.
package manifest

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

// AttributionManifestStatus where a attribution manifest is in its life cycle.
type AttributionManifestStatus string

const (
	AttributionManifestStatusIdle     AttributionManifestStatus = "idle"
	AttributionManifestStatusWarming  AttributionManifestStatus = "warming"
	AttributionManifestStatusReady    AttributionManifestStatus = "ready"
	AttributionManifestStatusDraining AttributionManifestStatus = "draining"
	AttributionManifestStatusStopped  AttributionManifestStatus = "stopped"
)

// AttributionManifest is one attribution manifest, with what the planners need to act on it.
type AttributionManifest struct {
	Code     string
	Label    string
	StoreID  string
	Attempts int
	Summary  string
	Rate     float64
	Visible  bool
	SKU      string
	Status   AttributionManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionManifest) IsTerminal() bool {
	switch a.Status {
	case AttributionManifestStatusStopped:
		return true
	}
	return false
}

func (a *AttributionManifest) CanMoveTo(next AttributionManifestStatus) bool {
	switch a.Status {
	case AttributionManifestStatusIdle:
		switch next {
		case AttributionManifestStatusDraining, AttributionManifestStatusStopped:
			return true
		}
		return false
	case AttributionManifestStatusWarming:
		return next == AttributionManifestStatusReady
	case AttributionManifestStatusReady:
		switch next {
		case AttributionManifestStatusDraining, AttributionManifestStatusStopped:
			return true
		}
		return false
	case AttributionManifestStatusDraining:
		switch next {
		case AttributionManifestStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionManifest) MoveTo(next AttributionManifestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution manifest %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "attribution manifest", a.Code)
}

func (a *AttributionManifest) EffectiveTotal() float64 {
	return math.Round(a.Rate*float64(a.Attempts)*100) / 100
}

func (a *AttributionManifest) Copy() *AttributionManifest {
	return &AttributionManifest{
		Code:     a.Code,
		Label:    a.Label,
		StoreID:  a.StoreID,
		Attempts: a.Attempts,
		Summary:  a.Summary,
		Rate:     a.Rate,
		Visible:  a.Visible,
		SKU:      a.SKU,
		Status:   a.Status,
	}
}

func (a *AttributionManifest) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAttributionManifest starts a attribution manifest in status idle.
func NewAttributionManifest(code string, label string) *AttributionManifest {
	return &AttributionManifest{
		Code:     code,
		Label:    label,
		StoreID:  "",
		Attempts: 0,
		Summary:  "",
		Rate:     0.0,
		Visible:  false,
		SKU:      "",
		Status:   AttributionManifestStatusIdle,
	}
}

// AttributionManifestRule is a rule a attribution manifest must pass. Check returns its problems, or none.
type AttributionManifestRule interface {
	Check(item *AttributionManifest) []string
}

type AttributionManifestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ AttributionManifestRule = (*AttributionManifestAttemptsRangeRule)(nil)

func (a *AttributionManifestAttemptsRangeRule) Check(item *AttributionManifest) []string {
	value := item.Attempts
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AttributionManifestRequiredSummaryRule struct {
	Message string
}

var _ AttributionManifestRule = (*AttributionManifestRequiredSummaryRule)(nil)

func (a *AttributionManifestRequiredSummaryRule) Check(item *AttributionManifest) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionManifestStoreIDLengthRule struct {
	MaxLength int
}

var _ AttributionManifestRule = (*AttributionManifestStoreIDLengthRule)(nil)

func (a *AttributionManifestStoreIDLengthRule) Check(item *AttributionManifest) []string {
	size := len(item.StoreID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionManifestAllowedSKURule struct {
	Allowed []string
}

var _ AttributionManifestRule = (*AttributionManifestAllowedSKURule)(nil)

func (a *AttributionManifestAllowedSKURule) Check(item *AttributionManifest) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is expired", item.SKU)}
	}
	return []string{}
}

// AttributionManifestValidator runs every rule of a attribution manifest.
type AttributionManifestValidator struct {
	Rules []AttributionManifestRule
}

func (a *AttributionManifestValidator) Validate(item *AttributionManifest) []string {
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

func (a *AttributionManifestValidator) RequireValid(item *AttributionManifest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionManifestValidator) ValidateAll(items []*AttributionManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionManifestValidator() *AttributionManifestValidator {
	return &AttributionManifestValidator{
		Rules: []AttributionManifestRule{
			&AttributionManifestAttemptsRangeRule{Min: 64, Max: 86400},
			&AttributionManifestRequiredSummaryRule{Message: "attribution manifest needs an entry"},
			&AttributionManifestStoreIDLengthRule{MaxLength: 86400},
			&AttributionManifestAllowedSKURule{Allowed: []string{"primary", "tiered"}},
		},
	}
}

// AttributionManifestStep is one step of the attribution manifest calculation.
type AttributionManifestStep interface {
	Describe() string
	Adjust(item *AttributionManifest, value float64) float64
}

type AttributionManifestRateOffsetAdjuster struct {
	Weight float64
}

var _ AttributionManifestStep = (*AttributionManifestRateOffsetAdjuster)(nil)

func (a *AttributionManifestRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", a.Weight)
}

func (a *AttributionManifestRateOffsetAdjuster) Adjust(item *AttributionManifest, value float64) float64 {
	return value + item.Rate*a.Weight
}

type RoundingAttributionManifestAdjuster struct {
	Step float64
}

var _ AttributionManifestStep = (*RoundingAttributionManifestAdjuster)(nil)

func (r *RoundingAttributionManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionManifestAdjuster) Adjust(item *AttributionManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelAttributionManifestAdjuster struct {
	Factors map[string]float64
}

var _ AttributionManifestStep = (*LabelAttributionManifestAdjuster)(nil)

func (l *LabelAttributionManifestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAttributionManifestAdjuster) Adjust(item *AttributionManifest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AttributionManifestEngine runs the attribution manifest steps in order and keeps a trace of each.
type AttributionManifestEngine struct {
	Steps   []AttributionManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionManifestEngine) Run(item *AttributionManifest) float64 {
	current := item.EffectiveTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionManifestEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionManifestEngine) EvaluateAll(items []*AttributionManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAttributionManifestEngine() *AttributionManifestEngine {
	return &AttributionManifestEngine{
		Steps: []AttributionManifestStep{
			&AttributionManifestRateOffsetAdjuster{Weight: 1.37},
			&RoundingAttributionManifestAdjuster{Step: 0.1},
			&LabelAttributionManifestAdjuster{Factors: map[string]float64{"central": 1.37, "north": 0.92}},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 45161.9,
	}
}

// AttributionManifestView how screens and exports show a attribution manifest.
type AttributionManifestView struct {
	Code        string
	LabelText   string
	StoreID     string
	Attempts    string
	Summary     string
	RateText    string
	Visible     string
	SKU         string
	StatusLabel string
}

func ToAttributionManifestView(item *AttributionManifest) *AttributionManifestView {
	return &AttributionManifestView{
		Code:        item.Code,
		LabelText:   item.Label,
		StoreID:     text.Truncate(item.StoreID, 120),
		Attempts:    strconv.Itoa(item.Attempts),
		Summary:     text.Truncate(item.Summary, 64),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Visible:     fmt.Sprintf("%v", item.Visible),
		SKU:         item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionManifestViews(items []*AttributionManifest) []*AttributionManifestView {
	views := []*AttributionManifestView{}
	for _, item := range items {
		views = append(views, ToAttributionManifestView(item))
	}
	return views
}

func SumAttributionManifestView(view *AttributionManifestView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedAttempts) + parsedRate, nil
}

// AttributionManifestReport totals of attribution manifests by label.
type AttributionManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionManifestReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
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

func BuildAttributionManifestReport(title string, items []*AttributionManifest, clockValue clock.Clock) *AttributionManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &AttributionManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AttributionManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeAttributionManifest runs the default retry policy against a probe that succeeds late.
func ProbeAttributionManifest() int {
	policy := retry.DefaultPolicy("attribution-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAttributionManifest names the band a attribution manifest score falls in.
func ClassifyAttributionManifest(score float64) string {
	if score < 38.1 {
		return "critical"
	}
	if score < 92.4 {
		return "minimal"
	}
	return "low"
}
