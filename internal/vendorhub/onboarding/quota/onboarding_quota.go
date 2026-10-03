// Package quota holds the onboarding quota records of vendorhub's onboarding work, and the rules, stores, and
// calculations around them.
package quota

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

// OnboardingQuotaStatus where a onboarding quota is in its life cycle.
type OnboardingQuotaStatus string

const (
	OnboardingQuotaStatusCreated   OnboardingQuotaStatus = "created"
	OnboardingQuotaStatusValidated OnboardingQuotaStatus = "validated"
	OnboardingQuotaStatusPublished OnboardingQuotaStatus = "published"
	OnboardingQuotaStatusRetired   OnboardingQuotaStatus = "retired"
)

// OnboardingQuota is the record of a onboarding quota and its current status.
type OnboardingQuota struct {
	Code      string
	Title     string
	ShelfCode string
	Attempts  int
	Retries   int
	Archived  bool
	Phone     string
	Capacity  int
	Maximum   float64
	Ceiling   float64
	Status    OnboardingQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingQuota) IsTerminal() bool {
	switch o.Status {
	case OnboardingQuotaStatusRetired:
		return true
	}
	return false
}

func (o *OnboardingQuota) CanMoveTo(next OnboardingQuotaStatus) bool {
	switch o.Status {
	case OnboardingQuotaStatusCreated:
		switch next {
		case OnboardingQuotaStatusRetired:
			return true
		}
		return false
	case OnboardingQuotaStatusValidated:
		return next == OnboardingQuotaStatusRetired
	case OnboardingQuotaStatusPublished:
		return next == OnboardingQuotaStatusRetired
	}
	return false
}

func (o *OnboardingQuota) MoveTo(next OnboardingQuotaStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding quota %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingQuota) Label() string {
	return fmt.Sprintf("%v %v", "onboarding quota", o.Code)
}

func (o *OnboardingQuota) AdjustedValue() float64 {
	return math.Round((float64(o.Retries)-o.Maximum)*100) / 100
}

func (o *OnboardingQuota) Copy() *OnboardingQuota {
	return &OnboardingQuota{
		Code:      o.Code,
		Title:     o.Title,
		ShelfCode: o.ShelfCode,
		Attempts:  o.Attempts,
		Retries:   o.Retries,
		Archived:  o.Archived,
		Phone:     o.Phone,
		Capacity:  o.Capacity,
		Maximum:   o.Maximum,
		Ceiling:   o.Ceiling,
		Status:    o.Status,
	}
}

func (o *OnboardingQuota) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingQuota starts a onboarding quota in status created.
func NewOnboardingQuota(code string, title string) *OnboardingQuota {
	return &OnboardingQuota{
		Code:      code,
		Title:     title,
		ShelfCode: "",
		Attempts:  0,
		Retries:   0,
		Archived:  false,
		Phone:     "",
		Capacity:  0,
		Maximum:   0.0,
		Ceiling:   0.0,
		Status:    OnboardingQuotaStatusCreated,
	}
}

// OnboardingQuotaRule is a rule a onboarding quota must pass. Check returns its problems, or none.
type OnboardingQuotaRule interface {
	Check(item *OnboardingQuota) []string
}

type OnboardingQuotaCodePrefixRule struct {
	Prefix string
}

var _ OnboardingQuotaRule = (*OnboardingQuotaCodePrefixRule)(nil)

func (o *OnboardingQuotaCodePrefixRule) Check(item *OnboardingQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingQuotaCapacityRangeRule struct {
	Min int
	Max int
}

var _ OnboardingQuotaRule = (*OnboardingQuotaCapacityRangeRule)(nil)

func (o *OnboardingQuotaCapacityRangeRule) Check(item *OnboardingQuota) []string {
	value := item.Capacity
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingQuotaArchivedGuardRule struct {
	Limit int
}

var _ OnboardingQuotaRule = (*OnboardingQuotaArchivedGuardRule)(nil)

func (o *OnboardingQuotaArchivedGuardRule) Check(item *OnboardingQuota) []string {
	if item.Archived && item.Attempts > o.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while archived", item.Attempts, o.Limit)}
	}
	return []string{}
}

type OnboardingQuotaShelfCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingQuotaRule = (*OnboardingQuotaShelfCodeLengthRule)(nil)

func (o *OnboardingQuotaShelfCodeLengthRule) Check(item *OnboardingQuota) []string {
	size := len(item.ShelfCode)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OnboardingQuotaValidator runs every rule of a onboarding quota.
type OnboardingQuotaValidator struct {
	Rules []OnboardingQuotaRule
}

func (o *OnboardingQuotaValidator) Validate(item *OnboardingQuota) []string {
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

func (o *OnboardingQuotaValidator) RequireValid(item *OnboardingQuota) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingQuotaValidator) ValidateAll(items []*OnboardingQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingQuotaValidator() *OnboardingQuotaValidator {
	return &OnboardingQuotaValidator{
		Rules: []OnboardingQuotaRule{
			&OnboardingQuotaCodePrefixRule{Prefix: "Q"},
			&OnboardingQuotaCapacityRangeRule{Min: 32, Max: 80},
			&OnboardingQuotaArchivedGuardRule{Limit: 1000},
			&OnboardingQuotaShelfCodeLengthRule{MaxLength: 64},
		},
	}
}

// OnboardingQuotaFactor is one step of the onboarding quota calculation.
type OnboardingQuotaFactor interface {
	Describe() string
	Adjust(item *OnboardingQuota, value float64) float64
}

type PercentOnboardingQuotaAdjuster struct {
	Percent float64
}

var _ OnboardingQuotaFactor = (*PercentOnboardingQuotaAdjuster)(nil)

func (p *PercentOnboardingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingQuotaAdjuster) Adjust(item *OnboardingQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedOnboardingQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingQuotaFactor = (*FlaggedOnboardingQuotaAdjuster)(nil)

func (f *FlaggedOnboardingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingQuotaAdjuster) Adjust(item *OnboardingQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapOnboardingQuotaAdjuster struct {
	Cap float64
}

var _ OnboardingQuotaFactor = (*CapOnboardingQuotaAdjuster)(nil)

func (c *CapOnboardingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingQuotaAdjuster) Adjust(item *OnboardingQuota, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingOnboardingQuotaAdjuster struct {
	Step float64
}

var _ OnboardingQuotaFactor = (*RoundingOnboardingQuotaAdjuster)(nil)

func (r *RoundingOnboardingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingQuotaAdjuster) Adjust(item *OnboardingQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleOnboardingQuotaAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingQuotaFactor = (*TitleOnboardingQuotaAdjuster)(nil)

func (toqa *TitleOnboardingQuotaAdjuster) Describe() string {
	return "by title"
}

func (toqa *TitleOnboardingQuotaAdjuster) Adjust(item *OnboardingQuota, value float64) float64 {
	factor, ok := toqa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OnboardingQuotaEngine runs the onboarding quota steps in order and keeps a trace of each.
type OnboardingQuotaEngine struct {
	Steps   []OnboardingQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingQuotaEngine) Evaluate(item *OnboardingQuota) float64 {
	current := item.AdjustedValue()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingQuotaEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingQuotaEngine) EvaluateAll(items []*OnboardingQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingQuotaEngine(flagsValue *flags.Registry) *OnboardingQuotaEngine {
	return &OnboardingQuotaEngine{
		Steps: []OnboardingQuotaFactor{
			&PercentOnboardingQuotaAdjuster{Percent: -9.1},
			&FlaggedOnboardingQuotaAdjuster{Flags: flagsValue, Flag: "onboarding-quota-seasonal", Percent: 0.7},
			&CapOnboardingQuotaAdjuster{Cap: 1133.0},
			&RoundingOnboardingQuotaAdjuster{Step: 1.0},
			&TitleOnboardingQuotaAdjuster{Factors: map[string]float64{"online": 0.73, "retail": 1.25}},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 67981.1,
	}
}

// OnboardingQuotaView how screens and exports show a onboarding quota.
type OnboardingQuotaView struct {
	Code          string
	Title         string
	ShelfCodeText string
	AttemptsText  string
	Retries       string
	Archived      string
	Phone         string
	Capacity      string
	Maximum       string
	CeilingText   string
	StatusLabel   string
}

func ToOnboardingQuotaView(item *OnboardingQuota) *OnboardingQuotaView {
	return &OnboardingQuotaView{
		Code:          text.Truncate(item.Code, 40),
		Title:         text.Truncate(item.Title, 40),
		ShelfCodeText: item.ShelfCode,
		AttemptsText:  strconv.Itoa(item.Attempts),
		Retries:       strconv.Itoa(item.Retries),
		Archived:      fmt.Sprintf("%v", item.Archived),
		Phone:         item.Phone,
		Capacity:      strconv.Itoa(item.Capacity),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingQuotaViews(items []*OnboardingQuota) []*OnboardingQuotaView {
	views := []*OnboardingQuotaView{}
	for _, item := range items {
		views = append(views, ToOnboardingQuotaView(item))
	}
	return views
}

func SumOnboardingQuotaView(view *OnboardingQuotaView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedRetries) + float64(parsedCapacity), nil
}

// OnboardingQuotaReport totals of onboarding quotas by title.
type OnboardingQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingQuotaReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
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

func BuildOnboardingQuotaReport(title string, items []*OnboardingQuota, clockValue clock.Clock) *OnboardingQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &OnboardingQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeOnboardingQuotaCode puts a onboarding quota code in its canonical OQ- form.
func NormalizeOnboardingQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OQ-") {
		return clean
	}
	return fmt.Sprintf("OQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeOnboardingQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OnboardingQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
