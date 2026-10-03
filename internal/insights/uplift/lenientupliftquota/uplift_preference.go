package lenientupliftquota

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

// UpliftPreferenceStatus where a uplift preference is in its life cycle.
type UpliftPreferenceStatus string

const (
	UpliftPreferenceStatusRequested UpliftPreferenceStatus = "requested"
	UpliftPreferenceStatusGranted   UpliftPreferenceStatus = "granted"
	UpliftPreferenceStatusRevoked   UpliftPreferenceStatus = "revoked"
	UpliftPreferenceStatusExpired   UpliftPreferenceStatus = "expired"
)

// UpliftPreference is the record of a uplift preference and its current status.
type UpliftPreference struct {
	Code         string
	Name         string
	ContactEmail string
	Summary      string
	Quantity     int
	Timezone     string
	TaxCode      string
	BatchSize    int
	Retries      int
	Status       UpliftPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftPreference) IsTerminal() bool {
	switch u.Status {
	case UpliftPreferenceStatusExpired:
		return true
	}
	return false
}

func (u *UpliftPreference) CanMoveTo(next UpliftPreferenceStatus) bool {
	switch u.Status {
	case UpliftPreferenceStatusRequested:
		return next == UpliftPreferenceStatusGranted
	case UpliftPreferenceStatusGranted:
		switch next {
		case UpliftPreferenceStatusRevoked:
			return true
		}
		return false
	case UpliftPreferenceStatusRevoked:
		return next == UpliftPreferenceStatusExpired
	}
	return false
}

func (u *UpliftPreference) MoveTo(next UpliftPreferenceStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift preference %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftPreference) Label() string {
	return fmt.Sprintf("%v [%v]", u.Code, u.Name)
}

func (u *UpliftPreference) WeightedLoad() float64 {
	return math.Round((float64(u.Quantity)-float64(u.BatchSize))*100) / 100
}

func (u *UpliftPreference) Copy() *UpliftPreference {
	return &UpliftPreference{
		Code:         u.Code,
		Name:         u.Name,
		ContactEmail: u.ContactEmail,
		Summary:      u.Summary,
		Quantity:     u.Quantity,
		Timezone:     u.Timezone,
		TaxCode:      u.TaxCode,
		BatchSize:    u.BatchSize,
		Retries:      u.Retries,
		Status:       u.Status,
	}
}

func (u *UpliftPreference) GroupKey() string {
	return text.Normalize(u.Name)
}

// NewUpliftPreference starts a uplift preference in status requested.
func NewUpliftPreference(code string, name string) *UpliftPreference {
	return &UpliftPreference{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		Summary:      "",
		Quantity:     0,
		Timezone:     "",
		TaxCode:      "",
		BatchSize:    0,
		Retries:      0,
		Status:       UpliftPreferenceStatusRequested,
	}
}

// UpliftPreferenceRule is a rule a uplift preference must pass. Check returns its problems, or none.
type UpliftPreferenceRule interface {
	Check(item *UpliftPreference) []string
}

type UpliftPreferenceQuantityRangeRule struct {
	Min int
	Max int
}

var _ UpliftPreferenceRule = (*UpliftPreferenceQuantityRangeRule)(nil)

func (u *UpliftPreferenceQuantityRangeRule) Check(item *UpliftPreference) []string {
	value := item.Quantity
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, u.Max))
	}
	return problems
}

type UpliftPreferenceNameLengthRule struct {
	MaxLength int
}

var _ UpliftPreferenceRule = (*UpliftPreferenceNameLengthRule)(nil)

func (u *UpliftPreferenceNameLengthRule) Check(item *UpliftPreference) []string {
	size := len(item.Name)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftPreferenceRequiredSummaryRule struct {
	Message string
}

var _ UpliftPreferenceRule = (*UpliftPreferenceRequiredSummaryRule)(nil)

func (u *UpliftPreferenceRequiredSummaryRule) Check(item *UpliftPreference) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftPreferenceValidator runs every rule of a uplift preference.
type UpliftPreferenceValidator struct {
	Rules []UpliftPreferenceRule
}

func (u *UpliftPreferenceValidator) Validate(item *UpliftPreference) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftPreferenceValidator) RequireValid(item *UpliftPreference) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftPreferenceValidator) ValidateAll(items []*UpliftPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftPreferenceValidator() *UpliftPreferenceValidator {
	return &UpliftPreferenceValidator{
		Rules: []UpliftPreferenceRule{
			&UpliftPreferenceQuantityRangeRule{Min: 255, Max: 1000},
			&UpliftPreferenceNameLengthRule{MaxLength: 1000},
			&UpliftPreferenceRequiredSummaryRule{Message: "uplift preference needs a value"},
		},
	}
}

// UpliftPreferenceStep is one step of the uplift preference calculation.
type UpliftPreferenceStep interface {
	Describe() string
	Adjust(item *UpliftPreference, value float64) float64
}

type TieredUpliftPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftPreferenceStep = (*TieredUpliftPreferenceAdjuster)(nil)

func (tupa *TieredUpliftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tupa.Bounds))
}

func (tupa *TieredUpliftPreferenceAdjuster) Adjust(item *UpliftPreference, value float64) float64 {
	for index := range len(tupa.Bounds) {
		if value <= tupa.Bounds[index] && index < len(tupa.Rates) {
			return value * tupa.Rates[index]
		}
	}
	return value
}

type CapUpliftPreferenceAdjuster struct {
	Cap float64
}

var _ UpliftPreferenceStep = (*CapUpliftPreferenceAdjuster)(nil)

func (c *CapUpliftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftPreferenceAdjuster) Adjust(item *UpliftPreference, value float64) float64 {
	return min(value, c.Cap)
}

type UpliftPreferenceBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ UpliftPreferenceStep = (*UpliftPreferenceBatchSizeOffsetAdjuster)(nil)

func (u *UpliftPreferenceBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", u.Weight)
}

func (u *UpliftPreferenceBatchSizeOffsetAdjuster) Adjust(item *UpliftPreference, value float64) float64 {
	return value + float64(item.BatchSize)*u.Weight
}

// UpliftPreferenceEngine runs the uplift preference steps in order and keeps a trace of each.
type UpliftPreferenceEngine struct {
	Steps   []UpliftPreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftPreferenceEngine) Price(item *UpliftPreference) float64 {
	current := item.WeightedLoad()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftPreferenceEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftPreferenceEngine) EvaluateAll(items []*UpliftPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Price(item)
	}
	return results
}

func DefaultUpliftPreferenceEngine() *UpliftPreferenceEngine {
	return &UpliftPreferenceEngine{
		Steps: []UpliftPreferenceStep{
			&TieredUpliftPreferenceAdjuster{
				Bounds: []float64{2004.0, 5777.0, 7003.0},
				Rates:  []float64{0.84, 0.97, 0.88},
			},
			&CapUpliftPreferenceAdjuster{Cap: 6407.0},
			&UpliftPreferenceBatchSizeOffsetAdjuster{Weight: 0.46},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 87761.8,
	}
}

// UpliftPreferenceView how screens and exports show a uplift preference.
type UpliftPreferenceView struct {
	Code         string
	NameText     string
	ContactEmail string
	SummaryText  string
	Quantity     string
	TimezoneText string
	TaxCodeText  string
	BatchSize    string
	Retries      string
	StatusLabel  string
}

func ToUpliftPreferenceView(item *UpliftPreference) *UpliftPreferenceView {
	return &UpliftPreferenceView{
		Code:         item.Code,
		NameText:     item.Name,
		ContactEmail: item.ContactEmail,
		SummaryText:  text.Truncate(item.Summary, 40),
		Quantity:     strconv.Itoa(item.Quantity),
		TimezoneText: text.Truncate(item.Timezone, 40),
		TaxCodeText:  item.TaxCode,
		BatchSize:    strconv.Itoa(item.BatchSize),
		Retries:      strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftPreferenceViews(items []*UpliftPreference) []*UpliftPreferenceView {
	views := []*UpliftPreferenceView{}
	for _, item := range items {
		views = append(views, ToUpliftPreferenceView(item))
	}
	return views
}

func SumUpliftPreferenceView(view *UpliftPreferenceView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedBatchSize) + float64(parsedRetries), nil
}

// UpliftPreferenceReport totals of uplift preferences by name.
type UpliftPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftPreferenceReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftPreferenceReport(title string, items []*UpliftPreference, clockValue clock.Clock) *UpliftPreferenceReport {
	groups := collections.GroupBy(items, func(entry *UpliftPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *UpliftPreference) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &UpliftPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeUpliftPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func UpliftPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
