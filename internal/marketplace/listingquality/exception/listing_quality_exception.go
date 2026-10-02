// Package exception holds the listing quality exception records of marketplace's listing quality work, and
// the rules, stores, and calculations around them.
package exception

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

// ListingQualityExceptionStatus where a listing quality exception is in its life cycle.
type ListingQualityExceptionStatus string

const (
	ListingQualityExceptionStatusRequested ListingQualityExceptionStatus = "requested"
	ListingQualityExceptionStatusGranted   ListingQualityExceptionStatus = "granted"
	ListingQualityExceptionStatusRevoked   ListingQualityExceptionStatus = "revoked"
	ListingQualityExceptionStatusExpired   ListingQualityExceptionStatus = "expired"
)

// ListingQualityException is a listing quality exception as the listing quality team keeps it.
type ListingQualityException struct {
	Code         string
	Name         string
	Locale       string
	Discount     float64
	Country      string
	BasketSize   int
	Label        string
	Cost         float64
	Attempts     int
	Amount       float64
	DiscountRate float64
	Status       ListingQualityExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityException) IsTerminal() bool {
	switch l.Status {
	case ListingQualityExceptionStatusExpired:
		return true
	}
	return false
}

func (l *ListingQualityException) CanMoveTo(next ListingQualityExceptionStatus) bool {
	switch l.Status {
	case ListingQualityExceptionStatusRequested:
		switch next {
		case ListingQualityExceptionStatusRevoked, ListingQualityExceptionStatusExpired:
			return true
		}
		return false
	case ListingQualityExceptionStatusGranted:
		switch next {
		case ListingQualityExceptionStatusRevoked, ListingQualityExceptionStatusExpired:
			return true
		}
		return false
	case ListingQualityExceptionStatusRevoked:
		switch next {
		case ListingQualityExceptionStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityException) MoveTo(next ListingQualityExceptionStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality exception %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality exception", l.Code)
}

func (l *ListingQualityException) NetVolume() float64 {
	return math.Round((l.Cost+float64(l.BasketSize))*100) / 100
}

func (l *ListingQualityException) Copy() *ListingQualityException {
	return &ListingQualityException{
		Code:         l.Code,
		Name:         l.Name,
		Locale:       l.Locale,
		Discount:     l.Discount,
		Country:      l.Country,
		BasketSize:   l.BasketSize,
		Label:        l.Label,
		Cost:         l.Cost,
		Attempts:     l.Attempts,
		Amount:       l.Amount,
		DiscountRate: l.DiscountRate,
		Status:       l.Status,
	}
}

func (l *ListingQualityException) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewListingQualityException starts a listing quality exception in status requested.
func NewListingQualityException(code string, name string) *ListingQualityException {
	return &ListingQualityException{
		Code:         code,
		Name:         name,
		Locale:       "",
		Discount:     0.0,
		Country:      "",
		BasketSize:   0,
		Label:        "",
		Cost:         0.0,
		Attempts:     0,
		Amount:       0.0,
		DiscountRate: 0.0,
		Status:       ListingQualityExceptionStatusRequested,
	}
}

// ListingQualityExceptionRule is a rule a listing quality exception must pass. Check returns its problems, or
// none.
type ListingQualityExceptionRule interface {
	Check(item *ListingQualityException) []string
}

type ListingQualityExceptionRequiredLocaleRule struct {
	Message string
}

var _ ListingQualityExceptionRule = (*ListingQualityExceptionRequiredLocaleRule)(nil)

func (l *ListingQualityExceptionRequiredLocaleRule) Check(item *ListingQualityException) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityExceptionBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityExceptionRule = (*ListingQualityExceptionBasketSizeRangeRule)(nil)

func (l *ListingQualityExceptionBasketSizeRangeRule) Check(item *ListingQualityException) []string {
	value := item.BasketSize
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityExceptionCostRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityExceptionRule = (*ListingQualityExceptionCostRangeRule)(nil)

func (l *ListingQualityExceptionCostRangeRule) Check(item *ListingQualityException) []string {
	value := item.Cost
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityExceptionCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityExceptionRule = (*ListingQualityExceptionCodePrefixRule)(nil)

func (l *ListingQualityExceptionCodePrefixRule) Check(item *ListingQualityException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingQualityExceptionNameLengthRule struct {
	MaxLength int
}

var _ ListingQualityExceptionRule = (*ListingQualityExceptionNameLengthRule)(nil)

func (l *ListingQualityExceptionNameLengthRule) Check(item *ListingQualityException) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityExceptionRequiredCodeRule struct {
	Message string
}

var _ ListingQualityExceptionRule = (*ListingQualityExceptionRequiredCodeRule)(nil)

func (l *ListingQualityExceptionRequiredCodeRule) Check(item *ListingQualityException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityExceptionValidator runs every rule of a listing quality exception.
type ListingQualityExceptionValidator struct {
	Rules []ListingQualityExceptionRule
}

func (l *ListingQualityExceptionValidator) Validate(item *ListingQualityException) []string {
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

func (l *ListingQualityExceptionValidator) RequireValid(item *ListingQualityException) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityExceptionValidator) ValidateAll(items []*ListingQualityException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityExceptionValidator() *ListingQualityExceptionValidator {
	return &ListingQualityExceptionValidator{
		Rules: []ListingQualityExceptionRule{
			&ListingQualityExceptionRequiredLocaleRule{Message: "listing quality exception needs an entry"},
			&ListingQualityExceptionBasketSizeRangeRule{Min: 255, Max: 3600},
			&ListingQualityExceptionCostRangeRule{Min: 4.0, Max: 2296.9},
			&ListingQualityExceptionCodePrefixRule{Prefix: "Q"},
			&ListingQualityExceptionNameLengthRule{MaxLength: 80},
			&ListingQualityExceptionRequiredCodeRule{Message: "listing quality exception needs a value"},
		},
	}
}

// ListingQualityExceptionView how screens and exports show a listing quality exception.
type ListingQualityExceptionView struct {
	CodeText     string
	Name         string
	Locale       string
	Discount     string
	Country      string
	BasketSize   string
	Label        string
	Cost         string
	Attempts     string
	Amount       string
	DiscountRate string
	StatusLabel  string
}

func ToListingQualityExceptionView(item *ListingQualityException) *ListingQualityExceptionView {
	return &ListingQualityExceptionView{
		CodeText:     item.Code,
		Name:         item.Name,
		Locale:       text.Truncate(item.Locale, 40),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Country:      text.Truncate(item.Country, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Label:        item.Label,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityExceptionViews(items []*ListingQualityException) []*ListingQualityExceptionView {
	views := []*ListingQualityExceptionView{}
	for _, item := range items {
		views = append(views, ToListingQualityExceptionView(item))
	}
	return views
}

func SumListingQualityExceptionView(view *ListingQualityExceptionView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedDiscount + float64(parsedBasketSize) + parsedCost, nil
}

// ListingQualityExceptionReport totals of listing quality exceptions by locale.
type ListingQualityExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityExceptionReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"locale", "count", "total", "share"})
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

func BuildListingQualityExceptionReport(title string, items []*ListingQualityException, clockValue clock.Clock) *ListingQualityExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &ListingQualityExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ListingQualityExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyListingQualityException names the band a listing quality exception score falls in.
func ClassifyListingQualityException(score float64) string {
	if score < 42.9 {
		return "low"
	}
	if score < 96.1 {
		return "elevated"
	}
	return "ok"
}

// NormalizeListingQualityExceptionCode puts a listing quality exception code in its canonical LQE- form.
func NormalizeListingQualityExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQE-") {
		return clean
	}
	return fmt.Sprintf("LQE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeListingQualityException runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityException() int {
	policy := retry.DefaultPolicy("listing-quality-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
