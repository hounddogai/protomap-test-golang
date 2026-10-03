package estimate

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

// AttributionTierStatus where a attribution tier is in its life cycle.
type AttributionTierStatus string

const (
	AttributionTierStatusRequested AttributionTierStatus = "requested"
	AttributionTierStatusGranted   AttributionTierStatus = "granted"
	AttributionTierStatusRevoked   AttributionTierStatus = "revoked"
	AttributionTierStatusExpired   AttributionTierStatus = "expired"
)

// AttributionTier is a attribution tier as the attribution team keeps it.
type AttributionTier struct {
	Code      string
	Label     string
	Country   string
	Active    bool
	Discount  float64
	GraceDays int
	Archived  bool
	Summary   string
	Status    AttributionTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionTier) IsTerminal() bool {
	switch a.Status {
	case AttributionTierStatusExpired:
		return true
	}
	return false
}

func (a *AttributionTier) CanMoveTo(next AttributionTierStatus) bool {
	switch a.Status {
	case AttributionTierStatusRequested:
		switch next {
		case AttributionTierStatusExpired:
			return true
		}
		return false
	case AttributionTierStatusGranted:
		switch next {
		case AttributionTierStatusRevoked, AttributionTierStatusExpired:
			return true
		}
		return false
	case AttributionTierStatusRevoked:
		switch next {
		case AttributionTierStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionTier) MoveTo(next AttributionTierStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution tier %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "attribution tier", a.Code)
}

func (a *AttributionTier) EffectiveTotal() float64 {
	return math.Round((float64(a.GraceDays)-a.Discount)*100) / 100
}

func (a *AttributionTier) Copy() *AttributionTier {
	return &AttributionTier{
		Code:      a.Code,
		Label:     a.Label,
		Country:   a.Country,
		Active:    a.Active,
		Discount:  a.Discount,
		GraceDays: a.GraceDays,
		Archived:  a.Archived,
		Summary:   a.Summary,
		Status:    a.Status,
	}
}

func (a *AttributionTier) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAttributionTier starts a attribution tier in status requested.
func NewAttributionTier(code string, label string) *AttributionTier {
	return &AttributionTier{
		Code:      code,
		Label:     label,
		Country:   "",
		Active:    false,
		Discount:  0.0,
		GraceDays: 0,
		Archived:  false,
		Summary:   "",
		Status:    AttributionTierStatusRequested,
	}
}

// AttributionTierRule is a rule a attribution tier must pass. Check returns its problems, or none.
type AttributionTierRule interface {
	Check(item *AttributionTier) []string
}

type AttributionTierActiveGuardRule struct {
	Limit float64
}

var _ AttributionTierRule = (*AttributionTierActiveGuardRule)(nil)

func (a *AttributionTierActiveGuardRule) Check(item *AttributionTier) []string {
	if item.Active && item.Discount > a.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while active", item.Discount, a.Limit)}
	}
	return []string{}
}

type AttributionTierCountryLengthRule struct {
	MaxLength int
}

var _ AttributionTierRule = (*AttributionTierCountryLengthRule)(nil)

func (a *AttributionTierCountryLengthRule) Check(item *AttributionTier) []string {
	size := len(item.Country)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionTierCodePrefixRule struct {
	Prefix string
}

var _ AttributionTierRule = (*AttributionTierCodePrefixRule)(nil)

func (a *AttributionTierCodePrefixRule) Check(item *AttributionTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AttributionTierRequiredCodeRule struct {
	Message string
}

var _ AttributionTierRule = (*AttributionTierRequiredCodeRule)(nil)

func (a *AttributionTierRequiredCodeRule) Check(item *AttributionTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionTierGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ AttributionTierRule = (*AttributionTierGraceDaysRangeRule)(nil)

func (a *AttributionTierGraceDaysRangeRule) Check(item *AttributionTier) []string {
	value := item.GraceDays
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, a.Max))
	}
	return problems
}

// AttributionTierValidator runs every rule of a attribution tier.
type AttributionTierValidator struct {
	Rules []AttributionTierRule
}

func (a *AttributionTierValidator) Validate(item *AttributionTier) []string {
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

func (a *AttributionTierValidator) RequireValid(item *AttributionTier) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionTierValidator) ValidateAll(items []*AttributionTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionTierValidator() *AttributionTierValidator {
	return &AttributionTierValidator{
		Rules: []AttributionTierRule{
			&AttributionTierActiveGuardRule{Limit: 1.7},
			&AttributionTierCountryLengthRule{MaxLength: 120},
			&AttributionTierCodePrefixRule{Prefix: "Q"},
			&AttributionTierRequiredCodeRule{Message: "attribution tier needs an entry"},
			&AttributionTierGraceDaysRangeRule{Min: 32, Max: 80},
		},
	}
}

// AttributionTierAdjuster is one step of the attribution tier calculation.
type AttributionTierAdjuster interface {
	Describe() string
	Adjust(item *AttributionTier, value float64) float64
}

type CountryAttributionTierAdjuster struct {
	Factors map[string]float64
}

var _ AttributionTierAdjuster = (*CountryAttributionTierAdjuster)(nil)

func (c *CountryAttributionTierAdjuster) Describe() string {
	return "by country"
}

func (c *CountryAttributionTierAdjuster) Adjust(item *AttributionTier, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingAttributionTierAdjuster struct {
	Step float64
}

var _ AttributionTierAdjuster = (*RoundingAttributionTierAdjuster)(nil)

func (r *RoundingAttributionTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionTierAdjuster) Adjust(item *AttributionTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAttributionTierAdjuster struct {
	Minimum float64
}

var _ AttributionTierAdjuster = (*MinimumAttributionTierAdjuster)(nil)

func (m *MinimumAttributionTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionTierAdjuster) Adjust(item *AttributionTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAttributionTierAdjuster struct {
	Cap float64
}

var _ AttributionTierAdjuster = (*CapAttributionTierAdjuster)(nil)

func (c *CapAttributionTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionTierAdjuster) Adjust(item *AttributionTier, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAttributionTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionTierAdjuster = (*TieredAttributionTierAdjuster)(nil)

func (tata *TieredAttributionTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tata.Bounds))
}

func (tata *TieredAttributionTierAdjuster) Adjust(item *AttributionTier, value float64) float64 {
	for index := range len(tata.Bounds) {
		if value <= tata.Bounds[index] && index < len(tata.Rates) {
			return value * tata.Rates[index]
		}
	}
	return value
}

type PercentAttributionTierAdjuster struct {
	Percent float64
}

var _ AttributionTierAdjuster = (*PercentAttributionTierAdjuster)(nil)

func (p *PercentAttributionTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionTierAdjuster) Adjust(item *AttributionTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AttributionTierEngine runs the attribution tier steps in order and keeps a trace of each.
type AttributionTierEngine struct {
	Steps   []AttributionTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionTierEngine) Run(item *AttributionTier) float64 {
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

func (a *AttributionTierEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionTierEngine) EvaluateAll(items []*AttributionTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAttributionTierEngine() *AttributionTierEngine {
	return &AttributionTierEngine{
		Steps: []AttributionTierAdjuster{
			&CountryAttributionTierAdjuster{Factors: map[string]float64{"online": 1.27}},
			&RoundingAttributionTierAdjuster{Step: 5.0},
			&MinimumAttributionTierAdjuster{Minimum: 21.4},
			&CapAttributionTierAdjuster{Cap: 36817.0},
			&TieredAttributionTierAdjuster{
				Bounds: []float64{1267.0, 4394.0, 4935.0, 6881.0},
				Rates:  []float64{1.07, 0.95, 1.09, 1.12},
			},
			&PercentAttributionTierAdjuster{Percent: -24.2},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 44975.4,
	}
}

// AttributionTierView how screens and exports show a attribution tier.
type AttributionTierView struct {
	CodeText      string
	Label         string
	Country       string
	Active        string
	Discount      string
	GraceDaysText string
	Archived      string
	Summary       string
	StatusLabel   string
}

func ToAttributionTierView(item *AttributionTier) *AttributionTierView {
	return &AttributionTierView{
		CodeText:      text.Truncate(item.Code, 64),
		Label:         item.Label,
		Country:       item.Country,
		Active:        fmt.Sprintf("%v", item.Active),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Archived:      fmt.Sprintf("%v", item.Archived),
		Summary:       text.Truncate(item.Summary, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionTierViews(items []*AttributionTier) []*AttributionTierView {
	views := []*AttributionTierView{}
	for _, item := range items {
		views = append(views, ToAttributionTierView(item))
	}
	return views
}

func SumAttributionTierView(view *AttributionTierView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedDiscount + float64(parsedGraceDays), nil
}

// AttributionTierReport totals of attribution tiers by country.
type AttributionTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionTierReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"country", "count", "total", "share"})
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

func BuildAttributionTierReport(title string, items []*AttributionTier, clockValue clock.Clock) *AttributionTierReport {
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
	return &AttributionTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeAttributionTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAttributionTierCode puts a attribution tier code in its canonical AT- form.
func NormalizeAttributionTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AT-") {
		return clean
	}
	return fmt.Sprintf("AT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AttributionTierBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func AttributionTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
