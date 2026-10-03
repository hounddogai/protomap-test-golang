package template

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

// BuyBoxEstimateStatus where a buy box estimate is in its life cycle.
type BuyBoxEstimateStatus string

const (
	BuyBoxEstimateStatusCreated   BuyBoxEstimateStatus = "created"
	BuyBoxEstimateStatusValidated BuyBoxEstimateStatus = "validated"
	BuyBoxEstimateStatusPublished BuyBoxEstimateStatus = "published"
	BuyBoxEstimateStatusRetired   BuyBoxEstimateStatus = "retired"
)

// BuyBoxEstimate is a buy box estimate. Its code is unique within a tenant.
type BuyBoxEstimate struct {
	Code       string
	Title      string
	ListPrice  float64
	OwnerID    string
	Country    string
	SKU        string
	Unit       string
	VendorID   string
	FloorValue float64
	Status     BuyBoxEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxEstimate) IsTerminal() bool {
	switch b.Status {
	case BuyBoxEstimateStatusRetired:
		return true
	}
	return false
}

func (b *BuyBoxEstimate) CanMoveTo(next BuyBoxEstimateStatus) bool {
	switch b.Status {
	case BuyBoxEstimateStatusCreated:
		switch next {
		case BuyBoxEstimateStatusPublished:
			return true
		}
		return false
	case BuyBoxEstimateStatusValidated:
		switch next {
		case BuyBoxEstimateStatusPublished:
			return true
		}
		return false
	case BuyBoxEstimateStatusPublished:
		switch next {
		case BuyBoxEstimateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxEstimate) MoveTo(next BuyBoxEstimateStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box estimate %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxEstimate) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Title)
}

func (b *BuyBoxEstimate) EffectiveLoad() float64 {
	return math.Round(b.FloorValue*b.ListPrice*100) / 100
}

func (b *BuyBoxEstimate) Copy() *BuyBoxEstimate {
	return &BuyBoxEstimate{
		Code:       b.Code,
		Title:      b.Title,
		ListPrice:  b.ListPrice,
		OwnerID:    b.OwnerID,
		Country:    b.Country,
		SKU:        b.SKU,
		Unit:       b.Unit,
		VendorID:   b.VendorID,
		FloorValue: b.FloorValue,
		Status:     b.Status,
	}
}

func (b *BuyBoxEstimate) GroupKey() string {
	return text.Normalize(b.Country)
}

// NewBuyBoxEstimate starts a buy box estimate in status created.
func NewBuyBoxEstimate(code string, title string) *BuyBoxEstimate {
	return &BuyBoxEstimate{
		Code:       code,
		Title:      title,
		ListPrice:  0.0,
		OwnerID:    "",
		Country:    "",
		SKU:        "",
		Unit:       "",
		VendorID:   "",
		FloorValue: 0.0,
		Status:     BuyBoxEstimateStatusCreated,
	}
}

// BuyBoxEstimateRule is a rule a buy box estimate must pass. Check returns its problems, or none.
type BuyBoxEstimateRule interface {
	Check(item *BuyBoxEstimate) []string
}

type BuyBoxEstimateAllowedTitleRule struct {
	Allowed []string
}

var _ BuyBoxEstimateRule = (*BuyBoxEstimateAllowedTitleRule)(nil)

func (b *BuyBoxEstimateAllowedTitleRule) Check(item *BuyBoxEstimate) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

type BuyBoxEstimateCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxEstimateRule = (*BuyBoxEstimateCodePrefixRule)(nil)

func (b *BuyBoxEstimateCodePrefixRule) Check(item *BuyBoxEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BuyBoxEstimateCountryLengthRule struct {
	MaxLength int
}

var _ BuyBoxEstimateRule = (*BuyBoxEstimateCountryLengthRule)(nil)

func (b *BuyBoxEstimateCountryLengthRule) Check(item *BuyBoxEstimate) []string {
	size := len(item.Country)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxEstimateRequiredCountryRule struct {
	Message string
}

var _ BuyBoxEstimateRule = (*BuyBoxEstimateRequiredCountryRule)(nil)

func (b *BuyBoxEstimateRequiredCountryRule) Check(item *BuyBoxEstimate) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxEstimateRequiredCodeRule struct {
	Message string
}

var _ BuyBoxEstimateRule = (*BuyBoxEstimateRequiredCodeRule)(nil)

func (b *BuyBoxEstimateRequiredCodeRule) Check(item *BuyBoxEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BuyBoxEstimateValidator runs every rule of a buy box estimate.
type BuyBoxEstimateValidator struct {
	Rules []BuyBoxEstimateRule
}

func (b *BuyBoxEstimateValidator) Validate(item *BuyBoxEstimate) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BuyBoxEstimateValidator) RequireValid(item *BuyBoxEstimate) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxEstimateValidator) ValidateAll(items []*BuyBoxEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxEstimateValidator() *BuyBoxEstimateValidator {
	return &BuyBoxEstimateValidator{
		Rules: []BuyBoxEstimateRule{
			&BuyBoxEstimateAllowedTitleRule{Allowed: []string{"fallback"}},
			&BuyBoxEstimateCodePrefixRule{Prefix: "ACM"},
			&BuyBoxEstimateCountryLengthRule{MaxLength: 86400},
			&BuyBoxEstimateRequiredCountryRule{Message: "buy box estimate needs this field"},
			&BuyBoxEstimateRequiredCodeRule{Message: "buy box estimate needs a value"},
		},
	}
}

// BuyBoxEstimateView how screens and exports show a buy box estimate.
type BuyBoxEstimateView struct {
	Code           string
	Title          string
	ListPrice      string
	OwnerID        string
	Country        string
	SKU            string
	UnitText       string
	VendorID       string
	FloorValueText string
	StatusLabel    string
}

func ToBuyBoxEstimateView(item *BuyBoxEstimate) *BuyBoxEstimateView {
	return &BuyBoxEstimateView{
		Code:           text.Truncate(item.Code, 40),
		Title:          text.Truncate(item.Title, 64),
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		OwnerID:        item.OwnerID,
		Country:        item.Country,
		SKU:            text.Truncate(item.SKU, 40),
		UnitText:       text.Truncate(item.Unit, 64),
		VendorID:       text.Truncate(item.VendorID, 40),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxEstimateViews(items []*BuyBoxEstimate) []*BuyBoxEstimateView {
	views := []*BuyBoxEstimateView{}
	for _, item := range items {
		views = append(views, ToBuyBoxEstimateView(item))
	}
	return views
}

func SumBuyBoxEstimateView(view *BuyBoxEstimateView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedListPrice + parsedFloorValue, nil
}

// BuyBoxEstimateReport totals of buy box estimates by country.
type BuyBoxEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxEstimateReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxEstimateReport(title string, items []*BuyBoxEstimate, clockValue clock.Clock) *BuyBoxEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &BuyBoxEstimateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BuyBoxEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeBuyBoxEstimateCode puts a buy box estimate code in its canonical BBE- form.
func NormalizeBuyBoxEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBE-") {
		return clean
	}
	return fmt.Sprintf("BBE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BuyBoxEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
