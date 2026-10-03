package adaptivechurndraft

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

// ChurnOverrideStatus where a churn override is in its life cycle.
type ChurnOverrideStatus string

const (
	ChurnOverrideStatusRequested ChurnOverrideStatus = "requested"
	ChurnOverrideStatusGranted   ChurnOverrideStatus = "granted"
	ChurnOverrideStatusRevoked   ChurnOverrideStatus = "revoked"
	ChurnOverrideStatusExpired   ChurnOverrideStatus = "expired"
)

// ChurnOverride is one churn override, with what the planners need to act on it.
type ChurnOverride struct {
	Code       string
	Label      string
	Category   string
	Visible    bool
	Discount   float64
	Phone      string
	Currency   string
	Attributes map[string]string
	Margin     float64
	Weight     float64
	MarginRate float64
	Status     ChurnOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnOverride) IsTerminal() bool {
	switch c.Status {
	case ChurnOverrideStatusExpired:
		return true
	}
	return false
}

func (c *ChurnOverride) CanMoveTo(next ChurnOverrideStatus) bool {
	switch c.Status {
	case ChurnOverrideStatusRequested:
		return next == ChurnOverrideStatusRevoked || next == ChurnOverrideStatusExpired
	case ChurnOverrideStatusGranted:
		return next == ChurnOverrideStatusRevoked
	case ChurnOverrideStatusRevoked:
		return next == ChurnOverrideStatusExpired
	}
	return false
}

func (c *ChurnOverride) MoveTo(next ChurnOverrideStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn override %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnOverride) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ChurnOverride) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ChurnOverride) AdjustedLoad() float64 {
	return math.Round((c.Weight-c.Margin)*100) / 100
}

func (c *ChurnOverride) Copy() *ChurnOverride {
	return &ChurnOverride{
		Code:       c.Code,
		Label:      c.Label,
		Category:   c.Category,
		Visible:    c.Visible,
		Discount:   c.Discount,
		Phone:      c.Phone,
		Currency:   c.Currency,
		Attributes: c.Attributes,
		Margin:     c.Margin,
		Weight:     c.Weight,
		MarginRate: c.MarginRate,
		Status:     c.Status,
	}
}

func (c *ChurnOverride) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewChurnOverride starts a churn override in status requested.
func NewChurnOverride(code string, label string) *ChurnOverride {
	return &ChurnOverride{
		Code:       code,
		Label:      label,
		Category:   "",
		Visible:    false,
		Discount:   0.0,
		Phone:      "",
		Currency:   "",
		Attributes: map[string]string{},
		Margin:     0.0,
		Weight:     0.0,
		MarginRate: 0.0,
		Status:     ChurnOverrideStatusRequested,
	}
}

// ChurnOverrideRule is a rule a churn override must pass. Check returns its problems, or none.
type ChurnOverrideRule interface {
	Check(item *ChurnOverride) []string
}

type ChurnOverrideLabelLengthRule struct {
	MaxLength int
}

var _ ChurnOverrideRule = (*ChurnOverrideLabelLengthRule)(nil)

func (c *ChurnOverrideLabelLengthRule) Check(item *ChurnOverride) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnOverrideDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnOverrideRule = (*ChurnOverrideDiscountRangeRule)(nil)

func (c *ChurnOverrideDiscountRangeRule) Check(item *ChurnOverride) []string {
	value := item.Discount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, c.Max))
	}
	return problems
}

type ChurnOverrideMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnOverrideRule = (*ChurnOverrideMarginRateRangeRule)(nil)

func (c *ChurnOverrideMarginRateRangeRule) Check(item *ChurnOverride) []string {
	value := item.MarginRate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChurnOverridePhoneLengthRule struct {
	MaxLength int
}

var _ ChurnOverrideRule = (*ChurnOverridePhoneLengthRule)(nil)

func (c *ChurnOverridePhoneLengthRule) Check(item *ChurnOverride) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChurnOverrideValidator runs every rule of a churn override.
type ChurnOverrideValidator struct {
	Rules []ChurnOverrideRule
}

func (c *ChurnOverrideValidator) Validate(item *ChurnOverride) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChurnOverrideValidator) RequireValid(item *ChurnOverride) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnOverrideValidator) ValidateAll(items []*ChurnOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnOverrideValidator() *ChurnOverrideValidator {
	return &ChurnOverrideValidator{
		Rules: []ChurnOverrideRule{
			&ChurnOverrideLabelLengthRule{MaxLength: 1000},
			&ChurnOverrideDiscountRangeRule{Min: 9.3, Max: 4556.9},
			&ChurnOverrideMarginRateRangeRule{Min: 2.6, Max: 714.3},
			&ChurnOverridePhoneLengthRule{MaxLength: 3600},
		},
	}
}

// ChurnOverrideView how screens and exports show a churn override.
type ChurnOverrideView struct {
	Code           string
	Label          string
	Category       string
	VisibleText    string
	Discount       string
	PhoneText      string
	Currency       string
	Margin         string
	Weight         string
	MarginRateText string
	StatusLabel    string
}

func ToChurnOverrideView(item *ChurnOverride) *ChurnOverrideView {
	return &ChurnOverrideView{
		Code:           item.Code,
		Label:          item.Label,
		Category:       text.Truncate(item.Category, 120),
		VisibleText:    fmt.Sprintf("%v", item.Visible),
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		PhoneText:      item.Phone,
		Currency:       item.Currency,
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToChurnOverrideViews(items []*ChurnOverride) []*ChurnOverrideView {
	views := []*ChurnOverrideView{}
	for _, item := range items {
		views = append(views, ToChurnOverrideView(item))
	}
	return views
}

func SumChurnOverrideView(view *ChurnOverrideView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedDiscount + parsedMargin + parsedWeight, nil
}

// ChurnOverrideReport totals of churn overrides by category.
type ChurnOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnOverrideReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChurnOverrideReport(title string, items []*ChurnOverride, clockValue clock.Clock) *ChurnOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &ChurnOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeChurnOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ChurnOverrideBudgetFit counts how many amounts fit in a budget of 86420.0, in order.
func ChurnOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86420.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
