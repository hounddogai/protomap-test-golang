package slot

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

// AllocationTierStatus where a allocation tier is in its life cycle.
type AllocationTierStatus string

const (
	AllocationTierStatusRequested AllocationTierStatus = "requested"
	AllocationTierStatusGranted   AllocationTierStatus = "granted"
	AllocationTierStatusRevoked   AllocationTierStatus = "revoked"
	AllocationTierStatusExpired   AllocationTierStatus = "expired"
)

// AllocationTier is a allocation tier as the allocation team keeps it.
type AllocationTier struct {
	Code         string
	Label        string
	UnitPrice    float64
	ContactEmail string
	Score        float64
	Locale       string
	Priority     int
	Region       string
	Category     string
	FloorValue   float64
	Status       AllocationTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationTier) IsTerminal() bool {
	switch a.Status {
	case AllocationTierStatusExpired:
		return true
	}
	return false
}

func (a *AllocationTier) CanMoveTo(next AllocationTierStatus) bool {
	switch a.Status {
	case AllocationTierStatusRequested:
		switch next {
		case AllocationTierStatusExpired:
			return true
		}
		return false
	case AllocationTierStatusGranted:
		switch next {
		case AllocationTierStatusRevoked, AllocationTierStatusExpired:
			return true
		}
		return false
	case AllocationTierStatusRevoked:
		return next == AllocationTierStatusExpired
	}
	return false
}

func (a *AllocationTier) MoveTo(next AllocationTierStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation tier %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationTier) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AllocationTier) ProjectedTotal() float64 {
	return math.Round((a.UnitPrice-a.FloorValue)*100) / 100
}

func (a *AllocationTier) Copy() *AllocationTier {
	return &AllocationTier{
		Code:         a.Code,
		Label:        a.Label,
		UnitPrice:    a.UnitPrice,
		ContactEmail: a.ContactEmail,
		Score:        a.Score,
		Locale:       a.Locale,
		Priority:     a.Priority,
		Region:       a.Region,
		Category:     a.Category,
		FloorValue:   a.FloorValue,
		Status:       a.Status,
	}
}

func (a *AllocationTier) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAllocationTier starts a allocation tier in status requested.
func NewAllocationTier(code string, label string) *AllocationTier {
	return &AllocationTier{
		Code:         code,
		Label:        label,
		UnitPrice:    0.0,
		ContactEmail: "",
		Score:        0.0,
		Locale:       "",
		Priority:     0,
		Region:       "",
		Category:     "",
		FloorValue:   0.0,
		Status:       AllocationTierStatusRequested,
	}
}

// AllocationTierRule is a rule a allocation tier must pass. Check returns its problems, or none.
type AllocationTierRule interface {
	Check(item *AllocationTier) []string
}

type AllocationTierCodePrefixRule struct {
	Prefix string
}

var _ AllocationTierRule = (*AllocationTierCodePrefixRule)(nil)

func (a *AllocationTierCodePrefixRule) Check(item *AllocationTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationTierLabelLengthRule struct {
	MaxLength int
}

var _ AllocationTierRule = (*AllocationTierLabelLengthRule)(nil)

func (a *AllocationTierLabelLengthRule) Check(item *AllocationTier) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationTierRequiredLocaleRule struct {
	Message string
}

var _ AllocationTierRule = (*AllocationTierRequiredLocaleRule)(nil)

func (a *AllocationTierRequiredLocaleRule) Check(item *AllocationTier) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationTierAllowedLocaleRule struct {
	Allowed []string
}

var _ AllocationTierRule = (*AllocationTierAllowedLocaleRule)(nil)

func (a *AllocationTierAllowedLocaleRule) Check(item *AllocationTier) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is too long", item.Locale)}
	}
	return []string{}
}

type AllocationTierUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationTierRule = (*AllocationTierUnitPriceRangeRule)(nil)

func (a *AllocationTierUnitPriceRangeRule) Check(item *AllocationTier) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationTierContactEmailLengthRule struct {
	MaxLength int
}

var _ AllocationTierRule = (*AllocationTierContactEmailLengthRule)(nil)

func (a *AllocationTierContactEmailLengthRule) Check(item *AllocationTier) []string {
	size := len(item.ContactEmail)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationTierValidator runs every rule of a allocation tier.
type AllocationTierValidator struct {
	Rules []AllocationTierRule
}

func (a *AllocationTierValidator) Validate(item *AllocationTier) []string {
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

func (a *AllocationTierValidator) RequireValid(item *AllocationTier) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationTierValidator) ValidateAll(items []*AllocationTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationTierValidator() *AllocationTierValidator {
	return &AllocationTierValidator{
		Rules: []AllocationTierRule{
			&AllocationTierCodePrefixRule{Prefix: "OPS"},
			&AllocationTierLabelLengthRule{MaxLength: 64},
			&AllocationTierRequiredLocaleRule{Message: "allocation tier needs a value"},
			&AllocationTierAllowedLocaleRule{Allowed: []string{}},
			&AllocationTierUnitPriceRangeRule{Min: 2.7, Max: 3062.0},
			&AllocationTierContactEmailLengthRule{MaxLength: 3600},
		},
	}
}

// AllocationTierView how screens and exports show a allocation tier.
type AllocationTierView struct {
	CodeText     string
	LabelText    string
	UnitPrice    string
	ContactEmail string
	Score        string
	Locale       string
	Priority     string
	RegionText   string
	CategoryText string
	FloorValue   string
	StatusLabel  string
}

func ToAllocationTierView(item *AllocationTier) *AllocationTierView {
	return &AllocationTierView{
		CodeText:     text.Truncate(item.Code, 64),
		LabelText:    text.Truncate(item.Label, 40),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		Locale:       item.Locale,
		Priority:     strconv.Itoa(item.Priority),
		RegionText:   item.Region,
		CategoryText: item.Category,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationTierViews(items []*AllocationTier) []*AllocationTierView {
	views := []*AllocationTierView{}
	for _, item := range items {
		views = append(views, ToAllocationTierView(item))
	}
	return views
}

func SumAllocationTierView(view *AllocationTierView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedUnitPrice + parsedScore + float64(parsedPriority), nil
}

// AllocationTierReport totals of allocation tiers by locale.
type AllocationTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationTierReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"locale", "count", "total", "share"})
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

func BuildAllocationTierReport(title string, items []*AllocationTier, clockValue clock.Clock) *AllocationTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &AllocationTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyAllocationTier names the band a allocation tier score falls in.
func ClassifyAllocationTier(score float64) string {
	if score < 2.8 {
		return "watch"
	}
	if score < 13.8 {
		return "minimal"
	}
	if score < 17.1 {
		return "high"
	}
	if score < 37.6 {
		return "low"
	}
	return "medium"
}

func AllocationTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.34
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AllocationTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
