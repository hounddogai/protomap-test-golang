package checkpoint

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

// LenientLookbookTemplateStatus where a lenient lookbook template is in its life cycle.
type LenientLookbookTemplateStatus string

const (
	LenientLookbookTemplateStatusPlanned    LenientLookbookTemplateStatus = "planned"
	LenientLookbookTemplateStatusScheduled  LenientLookbookTemplateStatus = "scheduled"
	LenientLookbookTemplateStatusInProgress LenientLookbookTemplateStatus = "in_progress"
	LenientLookbookTemplateStatusCompleted  LenientLookbookTemplateStatus = "completed"
	LenientLookbookTemplateStatusCancelled  LenientLookbookTemplateStatus = "cancelled"
)

// LenientLookbookTemplate is a lenient lookbook template. Its code is unique within a tenant.
type LenientLookbookTemplate struct {
	Code      string
	Name      string
	OwnerID   string
	Rate      float64
	Unit      string
	Weight    float64
	Capacity  int
	PromoCode string
	Checksum  string
	Status    LenientLookbookTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientLookbookTemplate) IsTerminal() bool {
	switch l.Status {
	case LenientLookbookTemplateStatusCancelled:
		return true
	}
	return false
}

func (l *LenientLookbookTemplate) CanMoveTo(next LenientLookbookTemplateStatus) bool {
	switch l.Status {
	case LenientLookbookTemplateStatusPlanned:
		switch next {
		case LenientLookbookTemplateStatusScheduled, LenientLookbookTemplateStatusInProgress:
			return true
		}
		return false
	case LenientLookbookTemplateStatusScheduled:
		switch next {
		case LenientLookbookTemplateStatusCancelled:
			return true
		}
		return false
	case LenientLookbookTemplateStatusInProgress:
		switch next {
		case LenientLookbookTemplateStatusCompleted:
			return true
		}
		return false
	case LenientLookbookTemplateStatusCompleted:
		return next == LenientLookbookTemplateStatusCancelled
	}
	return false
}

func (l *LenientLookbookTemplate) MoveTo(next LenientLookbookTemplateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient lookbook template %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientLookbookTemplate) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LenientLookbookTemplate) AdjustedExposure() float64 {
	return math.Round((l.Weight+l.Rate)*100) / 100
}

func (l *LenientLookbookTemplate) Copy() *LenientLookbookTemplate {
	return &LenientLookbookTemplate{
		Code:      l.Code,
		Name:      l.Name,
		OwnerID:   l.OwnerID,
		Rate:      l.Rate,
		Unit:      l.Unit,
		Weight:    l.Weight,
		Capacity:  l.Capacity,
		PromoCode: l.PromoCode,
		Checksum:  l.Checksum,
		Status:    l.Status,
	}
}

func (l *LenientLookbookTemplate) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLenientLookbookTemplate starts a lenient lookbook template in status planned.
func NewLenientLookbookTemplate(code string, name string) *LenientLookbookTemplate {
	return &LenientLookbookTemplate{
		Code:      code,
		Name:      name,
		OwnerID:   "",
		Rate:      0.0,
		Unit:      "",
		Weight:    0.0,
		Capacity:  0,
		PromoCode: "",
		Checksum:  "",
		Status:    LenientLookbookTemplateStatusPlanned,
	}
}

// LenientLookbookTemplateRule is a rule a lenient lookbook template must pass. Check returns its problems, or
// none.
type LenientLookbookTemplateRule interface {
	Check(item *LenientLookbookTemplate) []string
}

type LenientLookbookTemplateRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientLookbookTemplateRule = (*LenientLookbookTemplateRateRangeRule)(nil)

func (l *LenientLookbookTemplateRateRangeRule) Check(item *LenientLookbookTemplate) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

type LenientLookbookTemplateAllowedUnitRule struct {
	Allowed []string
}

var _ LenientLookbookTemplateRule = (*LenientLookbookTemplateAllowedUnitRule)(nil)

func (l *LenientLookbookTemplateAllowedUnitRule) Check(item *LenientLookbookTemplate) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is missing", item.Unit)}
	}
	return []string{}
}

type LenientLookbookTemplateCodePrefixRule struct {
	Prefix string
}

var _ LenientLookbookTemplateRule = (*LenientLookbookTemplateCodePrefixRule)(nil)

func (l *LenientLookbookTemplateCodePrefixRule) Check(item *LenientLookbookTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientLookbookTemplateRequiredCodeRule struct {
	Message string
}

var _ LenientLookbookTemplateRule = (*LenientLookbookTemplateRequiredCodeRule)(nil)

func (l *LenientLookbookTemplateRequiredCodeRule) Check(item *LenientLookbookTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientLookbookTemplateValidator runs every rule of a lenient lookbook template.
type LenientLookbookTemplateValidator struct {
	Rules []LenientLookbookTemplateRule
}

func (l *LenientLookbookTemplateValidator) Validate(item *LenientLookbookTemplate) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientLookbookTemplateValidator) RequireValid(item *LenientLookbookTemplate) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientLookbookTemplateValidator) ValidateAll(items []*LenientLookbookTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientLookbookTemplateValidator() *LenientLookbookTemplateValidator {
	return &LenientLookbookTemplateValidator{
		Rules: []LenientLookbookTemplateRule{
			&LenientLookbookTemplateRateRangeRule{Min: 1.0, Max: 3329.6},
			&LenientLookbookTemplateAllowedUnitRule{Allowed: []string{"lenient"}},
			&LenientLookbookTemplateCodePrefixRule{Prefix: "X"},
			&LenientLookbookTemplateRequiredCodeRule{Message: "lenient lookbook template needs a value"},
		},
	}
}

// LenientLookbookTemplateView how screens and exports show a lenient lookbook template.
type LenientLookbookTemplateView struct {
	Code          string
	Name          string
	OwnerIDText   string
	Rate          string
	UnitText      string
	Weight        string
	CapacityText  string
	PromoCodeText string
	Checksum      string
	StatusLabel   string
}

func ToLenientLookbookTemplateView(item *LenientLookbookTemplate) *LenientLookbookTemplateView {
	return &LenientLookbookTemplateView{
		Code:          text.Truncate(item.Code, 80),
		Name:          item.Name,
		OwnerIDText:   text.Truncate(item.OwnerID, 40),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		UnitText:      text.Truncate(item.Unit, 64),
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		CapacityText:  strconv.Itoa(item.Capacity),
		PromoCodeText: item.PromoCode,
		Checksum:      item.Checksum,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientLookbookTemplateViews(items []*LenientLookbookTemplate) []*LenientLookbookTemplateView {
	views := []*LenientLookbookTemplateView{}
	for _, item := range items {
		views = append(views, ToLenientLookbookTemplateView(item))
	}
	return views
}

func SumLenientLookbookTemplateView(view *LenientLookbookTemplateView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedRate + parsedWeight + float64(parsedCapacity), nil
}

// LenientLookbookTemplateReport totals of lenient lookbook templates by unit.
type LenientLookbookTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientLookbookTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientLookbookTemplateReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientLookbookTemplateReport(title string, items []*LenientLookbookTemplate, clockValue clock.Clock) *LenientLookbookTemplateReport {
	groups := collections.GroupBy(items, func(entry *LenientLookbookTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientLookbookTemplate) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientLookbookTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeLenientLookbookTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyLenientLookbookTemplate names the band a lenient lookbook template score falls in.
func ClassifyLenientLookbookTemplate(score float64) string {
	if score < 1.8 {
		return "ok"
	}
	if score < 79.2 {
		return "watch"
	}
	return "high"
}

// ProbeLenientLookbookTemplate runs the default retry policy against a probe that succeeds late.
func ProbeLenientLookbookTemplate() int {
	policy := retry.DefaultPolicy("lenient-lookbook-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LenientLookbookTemplateBudgetFit counts how many amounts fit in a budget of 51835.0, in order.
func LenientLookbookTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51835.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
