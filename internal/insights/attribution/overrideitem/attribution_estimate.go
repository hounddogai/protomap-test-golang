package overrideitem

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

// AttributionEstimateStatus where a attribution estimate is in its life cycle.
type AttributionEstimateStatus string

const (
	AttributionEstimateStatusIdle     AttributionEstimateStatus = "idle"
	AttributionEstimateStatusWarming  AttributionEstimateStatus = "warming"
	AttributionEstimateStatusReady    AttributionEstimateStatus = "ready"
	AttributionEstimateStatusDraining AttributionEstimateStatus = "draining"
	AttributionEstimateStatusStopped  AttributionEstimateStatus = "stopped"
)

// AttributionEstimate is a attribution estimate. Its code is unique within a tenant.
type AttributionEstimate struct {
	Code       string
	Title      string
	PromoCode  string
	StoreID    string
	Ceiling    float64
	Attributes map[string]string
	SKU        string
	Maximum    float64
	Status     AttributionEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionEstimate) IsTerminal() bool {
	switch a.Status {
	case AttributionEstimateStatusStopped:
		return true
	}
	return false
}

func (a *AttributionEstimate) CanMoveTo(next AttributionEstimateStatus) bool {
	switch a.Status {
	case AttributionEstimateStatusIdle:
		switch next {
		case AttributionEstimateStatusWarming, AttributionEstimateStatusStopped:
			return true
		}
		return false
	case AttributionEstimateStatusWarming:
		switch next {
		case AttributionEstimateStatusDraining, AttributionEstimateStatusStopped:
			return true
		}
		return false
	case AttributionEstimateStatusReady:
		switch next {
		case AttributionEstimateStatusStopped:
			return true
		}
		return false
	case AttributionEstimateStatusDraining:
		return next == AttributionEstimateStatusStopped
	}
	return false
}

func (a *AttributionEstimate) MoveTo(next AttributionEstimateStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution estimate %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionEstimate) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AttributionEstimate) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AttributionEstimate) AdjustedLoad() float64 {
	return math.Round((a.Ceiling-a.Maximum)*100) / 100
}

func (a *AttributionEstimate) Copy() *AttributionEstimate {
	return &AttributionEstimate{
		Code:       a.Code,
		Title:      a.Title,
		PromoCode:  a.PromoCode,
		StoreID:    a.StoreID,
		Ceiling:    a.Ceiling,
		Attributes: a.Attributes,
		SKU:        a.SKU,
		Maximum:    a.Maximum,
		Status:     a.Status,
	}
}

func (a *AttributionEstimate) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAttributionEstimate starts a attribution estimate in status idle.
func NewAttributionEstimate(code string, title string) *AttributionEstimate {
	return &AttributionEstimate{
		Code:       code,
		Title:      title,
		PromoCode:  "",
		StoreID:    "",
		Ceiling:    0.0,
		Attributes: map[string]string{},
		SKU:        "",
		Maximum:    0.0,
		Status:     AttributionEstimateStatusIdle,
	}
}

// AttributionEstimateRule is a rule a attribution estimate must pass. Check returns its problems, or none.
type AttributionEstimateRule interface {
	Check(item *AttributionEstimate) []string
}

type AttributionEstimateCodePrefixRule struct {
	Prefix string
}

var _ AttributionEstimateRule = (*AttributionEstimateCodePrefixRule)(nil)

func (a *AttributionEstimateCodePrefixRule) Check(item *AttributionEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AttributionEstimatePromoCodeLengthRule struct {
	MaxLength int
}

var _ AttributionEstimateRule = (*AttributionEstimatePromoCodeLengthRule)(nil)

func (a *AttributionEstimatePromoCodeLengthRule) Check(item *AttributionEstimate) []string {
	size := len(item.PromoCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionEstimateRequiredCodeRule struct {
	Message string
}

var _ AttributionEstimateRule = (*AttributionEstimateRequiredCodeRule)(nil)

func (a *AttributionEstimateRequiredCodeRule) Check(item *AttributionEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionEstimateValidator runs every rule of a attribution estimate.
type AttributionEstimateValidator struct {
	Rules []AttributionEstimateRule
}

func (a *AttributionEstimateValidator) Validate(item *AttributionEstimate) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionEstimateValidator) RequireValid(item *AttributionEstimate) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionEstimateValidator) ValidateAll(items []*AttributionEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionEstimateValidator() *AttributionEstimateValidator {
	return &AttributionEstimateValidator{
		Rules: []AttributionEstimateRule{
			&AttributionEstimateCodePrefixRule{Prefix: "REF"},
			&AttributionEstimatePromoCodeLengthRule{MaxLength: 64},
			&AttributionEstimateRequiredCodeRule{Message: "attribution estimate needs a value"},
		},
	}
}

// AttributionEstimateView how screens and exports show a attribution estimate.
type AttributionEstimateView struct {
	Code          string
	TitleText     string
	PromoCodeText string
	StoreID       string
	Ceiling       string
	SKU           string
	Maximum       string
	StatusLabel   string
}

func ToAttributionEstimateView(item *AttributionEstimate) *AttributionEstimateView {
	return &AttributionEstimateView{
		Code:          item.Code,
		TitleText:     item.Title,
		PromoCodeText: item.PromoCode,
		StoreID:       item.StoreID,
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		SKU:           item.SKU,
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionEstimateViews(items []*AttributionEstimate) []*AttributionEstimateView {
	views := []*AttributionEstimateView{}
	for _, item := range items {
		views = append(views, ToAttributionEstimateView(item))
	}
	return views
}

func SumAttributionEstimateView(view *AttributionEstimateView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedCeiling + parsedMaximum, nil
}

// AttributionEstimateReport totals of attribution estimates by title.
type AttributionEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionEstimateReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAttributionEstimateReport(title string, items []*AttributionEstimate, clockValue clock.Clock) *AttributionEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &AttributionEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeAttributionEstimate runs the default retry policy against a probe that succeeds late.
func ProbeAttributionEstimate() int {
	policy := retry.DefaultPolicy("attribution-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// AttributionEstimateBudgetFit counts how many amounts fit in a budget of 84443.0, in order.
func AttributionEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84443.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyAttributionEstimate names the band a attribution estimate score falls in.
func ClassifyAttributionEstimate(score float64) string {
	if score < 3.4 {
		return "low"
	}
	if score < 41.3 {
		return "high"
	}
	if score < 90.8 {
		return "elevated"
	}
	return "minimal"
}

func AttributionEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
