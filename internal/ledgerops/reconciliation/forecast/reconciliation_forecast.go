// Package forecast holds the reconciliation forecast records of ledgerops's reconciliation work, and the
// rules, stores, and calculations around them.
package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationForecastStatus where a reconciliation forecast is in its life cycle.
type ReconciliationForecastStatus string

const (
	ReconciliationForecastStatusCreated   ReconciliationForecastStatus = "created"
	ReconciliationForecastStatusValidated ReconciliationForecastStatus = "validated"
	ReconciliationForecastStatusPublished ReconciliationForecastStatus = "published"
	ReconciliationForecastStatusRetired   ReconciliationForecastStatus = "retired"
)

// ReconciliationForecast is the record of a reconciliation forecast and its current status.
type ReconciliationForecast struct {
	Code      string
	Title     string
	Country   string
	Currency  string
	Ratio     float64
	Checksum  string
	Version   int
	UpdatedAt int
	ExpiresAt int
	Status    ReconciliationForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationForecast) IsTerminal() bool {
	switch r.Status {
	case ReconciliationForecastStatusRetired:
		return true
	}
	return false
}

func (r *ReconciliationForecast) CanMoveTo(next ReconciliationForecastStatus) bool {
	switch r.Status {
	case ReconciliationForecastStatusCreated:
		return next == ReconciliationForecastStatusValidated
	case ReconciliationForecastStatusValidated:
		return next == ReconciliationForecastStatusPublished
	case ReconciliationForecastStatusPublished:
		return next == ReconciliationForecastStatusRetired
	}
	return false
}

func (r *ReconciliationForecast) MoveTo(next ReconciliationForecastStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation forecast %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	r.Version += 1
	return nil
}

func (r *ReconciliationForecast) Label() string {
	return fmt.Sprintf("%v %v", "reconciliation forecast", r.Code)
}

func (r *ReconciliationForecast) WeightedTotal() float64 {
	return math.Round((float64(r.Version)+float64(r.UpdatedAt))*100) / 100
}

func (r *ReconciliationForecast) Copy() *ReconciliationForecast {
	return &ReconciliationForecast{
		Code:      r.Code,
		Title:     r.Title,
		Country:   r.Country,
		Currency:  r.Currency,
		Ratio:     r.Ratio,
		Checksum:  r.Checksum,
		Version:   r.Version,
		UpdatedAt: r.UpdatedAt,
		ExpiresAt: r.ExpiresAt,
		Status:    r.Status,
	}
}

func (r *ReconciliationForecast) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewReconciliationForecast starts a reconciliation forecast in status created.
func NewReconciliationForecast(code string, title string) *ReconciliationForecast {
	return &ReconciliationForecast{
		Code:      code,
		Title:     title,
		Country:   "",
		Currency:  "",
		Ratio:     0.0,
		Checksum:  "",
		Version:   0,
		UpdatedAt: 0,
		ExpiresAt: 0,
		Status:    ReconciliationForecastStatusCreated,
	}
}

// ReconciliationForecastRule is a rule a reconciliation forecast must pass. Check returns its problems, or
// none.
type ReconciliationForecastRule interface {
	Check(item *ReconciliationForecast) []string
}

type ReconciliationForecastUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationForecastRule = (*ReconciliationForecastUpdatedAtRangeRule)(nil)

func (r *ReconciliationForecastUpdatedAtRangeRule) Check(item *ReconciliationForecast) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationForecastCurrencyLengthRule struct {
	MaxLength int
}

var _ ReconciliationForecastRule = (*ReconciliationForecastCurrencyLengthRule)(nil)

func (r *ReconciliationForecastCurrencyLengthRule) Check(item *ReconciliationForecast) []string {
	size := len(item.Currency)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationForecastCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationForecastRule = (*ReconciliationForecastCodePrefixRule)(nil)

func (r *ReconciliationForecastCodePrefixRule) Check(item *ReconciliationForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// ReconciliationForecastValidator runs every rule of a reconciliation forecast.
type ReconciliationForecastValidator struct {
	Rules []ReconciliationForecastRule
}

func (r *ReconciliationForecastValidator) Validate(item *ReconciliationForecast) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationForecastValidator) RequireValid(item *ReconciliationForecast) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationForecastValidator) ValidateAll(items []*ReconciliationForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationForecastValidator() *ReconciliationForecastValidator {
	return &ReconciliationForecastValidator{
		Rules: []ReconciliationForecastRule{
			&ReconciliationForecastUpdatedAtRangeRule{Min: 16, Max: 255},
			&ReconciliationForecastCurrencyLengthRule{MaxLength: 3600},
			&ReconciliationForecastCodePrefixRule{Prefix: "X"},
		},
	}
}

// ReconciliationForecastView how screens and exports show a reconciliation forecast.
type ReconciliationForecastView struct {
	Code          string
	Title         string
	Country       string
	Currency      string
	RatioText     string
	Checksum      string
	Version       string
	UpdatedAt     string
	ExpiresAtText string
	StatusLabel   string
}

func ToReconciliationForecastView(item *ReconciliationForecast) *ReconciliationForecastView {
	return &ReconciliationForecastView{
		Code:          item.Code,
		Title:         item.Title,
		Country:       item.Country,
		Currency:      item.Currency,
		RatioText:     strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Checksum:      item.Checksum,
		Version:       strconv.Itoa(item.Version),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationForecastViews(items []*ReconciliationForecast) []*ReconciliationForecastView {
	views := []*ReconciliationForecastView{}
	for _, item := range items {
		views = append(views, ToReconciliationForecastView(item))
	}
	return views
}

func SumReconciliationForecastView(view *ReconciliationForecastView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedRatio + float64(parsedVersion) + float64(parsedUpdatedAt), nil
}

// ReconciliationForecastReport totals of reconciliation forecasts by country.
type ReconciliationForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationForecastReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationForecastReport(title string, items []*ReconciliationForecast, clockValue clock.Clock) *ReconciliationForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &ReconciliationForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeReconciliationForecastCode puts a reconciliation forecast code in its canonical RF- form.
func NormalizeReconciliationForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RF-") {
		return clean
	}
	return fmt.Sprintf("RF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeReconciliationForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeReconciliationForecast runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationForecast() int {
	policy := retry.DefaultPolicy("reconciliation-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ReconciliationForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
