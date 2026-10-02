package budget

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

// FacingWindowStatus where a facing window is in its life cycle.
type FacingWindowStatus string

const (
	FacingWindowStatusOpen     FacingWindowStatus = "open"
	FacingWindowStatusInReview FacingWindowStatus = "in_review"
	FacingWindowStatusResolved FacingWindowStatus = "resolved"
	FacingWindowStatusReopened FacingWindowStatus = "reopened"
	FacingWindowStatusArchived FacingWindowStatus = "archived"
)

// FacingWindow is a facing window. Its code is unique within a tenant.
type FacingWindow struct {
	Code         string
	Name         string
	Brand        string
	Currency     string
	WindowDays   int
	Amount       float64
	ShelfCode    string
	ListPrice    float64
	ReorderPoint int
	MarginRate   float64
	SKU          string
	Status       FacingWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingWindow) IsTerminal() bool {
	switch f.Status {
	case FacingWindowStatusArchived:
		return true
	}
	return false
}

func (f *FacingWindow) CanMoveTo(next FacingWindowStatus) bool {
	switch f.Status {
	case FacingWindowStatusOpen:
		switch next {
		case FacingWindowStatusReopened:
			return true
		}
		return false
	case FacingWindowStatusInReview:
		switch next {
		case FacingWindowStatusArchived:
			return true
		}
		return false
	case FacingWindowStatusResolved:
		return next == FacingWindowStatusReopened || next == FacingWindowStatusArchived
	case FacingWindowStatusReopened:
		switch next {
		case FacingWindowStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FacingWindow) MoveTo(next FacingWindowStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing window %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingWindow) Label() string {
	return fmt.Sprintf("%v %v", "facing window", f.Code)
}

func (f *FacingWindow) AdjustedVolume() float64 {
	return math.Round(f.ListPrice*float64(f.WindowDays)*100) / 100
}

func (f *FacingWindow) Copy() *FacingWindow {
	return &FacingWindow{
		Code:         f.Code,
		Name:         f.Name,
		Brand:        f.Brand,
		Currency:     f.Currency,
		WindowDays:   f.WindowDays,
		Amount:       f.Amount,
		ShelfCode:    f.ShelfCode,
		ListPrice:    f.ListPrice,
		ReorderPoint: f.ReorderPoint,
		MarginRate:   f.MarginRate,
		SKU:          f.SKU,
		Status:       f.Status,
	}
}

func (f *FacingWindow) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingWindow starts a facing window in status open.
func NewFacingWindow(code string, name string) *FacingWindow {
	return &FacingWindow{
		Code:         code,
		Name:         name,
		Brand:        "",
		Currency:     "",
		WindowDays:   0,
		Amount:       0.0,
		ShelfCode:    "",
		ListPrice:    0.0,
		ReorderPoint: 0,
		MarginRate:   0.0,
		SKU:          "",
		Status:       FacingWindowStatusOpen,
	}
}

// FacingWindowRule is a rule a facing window must pass. Check returns its problems, or none.
type FacingWindowRule interface {
	Check(item *FacingWindow) []string
}

type FacingWindowAllowedCodeRule struct {
	Allowed []string
}

var _ FacingWindowRule = (*FacingWindowAllowedCodeRule)(nil)

func (f *FacingWindowAllowedCodeRule) Check(item *FacingWindow) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type FacingWindowListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FacingWindowRule = (*FacingWindowListPriceRangeRule)(nil)

func (f *FacingWindowListPriceRangeRule) Check(item *FacingWindow) []string {
	value := item.ListPrice
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingWindowCodePrefixRule struct {
	Prefix string
}

var _ FacingWindowRule = (*FacingWindowCodePrefixRule)(nil)

func (f *FacingWindowCodePrefixRule) Check(item *FacingWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingWindowCurrencyLengthRule struct {
	MaxLength int
}

var _ FacingWindowRule = (*FacingWindowCurrencyLengthRule)(nil)

func (f *FacingWindowCurrencyLengthRule) Check(item *FacingWindow) []string {
	size := len(item.Currency)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingWindowRequiredNameRule struct {
	Message string
}

var _ FacingWindowRule = (*FacingWindowRequiredNameRule)(nil)

func (f *FacingWindowRequiredNameRule) Check(item *FacingWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingWindowValidator runs every rule of a facing window.
type FacingWindowValidator struct {
	Rules []FacingWindowRule
}

func (f *FacingWindowValidator) Validate(item *FacingWindow) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingWindowValidator) RequireValid(item *FacingWindow) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingWindowValidator) ValidateAll(items []*FacingWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingWindowValidator() *FacingWindowValidator {
	return &FacingWindowValidator{
		Rules: []FacingWindowRule{
			&FacingWindowAllowedCodeRule{Allowed: []string{}},
			&FacingWindowListPriceRangeRule{Min: 7.2, Max: 2763.3},
			&FacingWindowCodePrefixRule{Prefix: "Q"},
			&FacingWindowCurrencyLengthRule{MaxLength: 86400},
			&FacingWindowRequiredNameRule{Message: "facing window needs this field"},
		},
	}
}

// FacingWindowReport totals of facing windows by name.
type FacingWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingWindowReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingWindowReport(title string, items []*FacingWindow, clockValue clock.Clock) *FacingWindowReport {
	groups := collections.GroupBy(items, func(entry *FacingWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingWindow) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeFacingWindowCode puts a facing window code in its canonical FW- form.
func NormalizeFacingWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FW-") {
		return clean
	}
	return fmt.Sprintf("FW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FacingWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFacingWindow runs the default retry policy against a probe that succeeds late.
func ProbeFacingWindow() int {
	policy := retry.DefaultPolicy("facing-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyFacingWindow names the band a facing window score falls in.
func ClassifyFacingWindow(score float64) string {
	if score < 16.0 {
		return "high"
	}
	if score < 36.2 {
		return "minimal"
	}
	if score < 38.6 {
		return "medium"
	}
	if score < 83.5 {
		return "critical"
	}
	return "watch"
}
