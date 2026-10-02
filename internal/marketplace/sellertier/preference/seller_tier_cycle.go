package preference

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

// SellerTierCycleStatus where a seller tier cycle is in its life cycle.
type SellerTierCycleStatus string

const (
	SellerTierCycleStatusPlanned    SellerTierCycleStatus = "planned"
	SellerTierCycleStatusScheduled  SellerTierCycleStatus = "scheduled"
	SellerTierCycleStatusInProgress SellerTierCycleStatus = "in_progress"
	SellerTierCycleStatusCompleted  SellerTierCycleStatus = "completed"
	SellerTierCycleStatusCancelled  SellerTierCycleStatus = "cancelled"
)

// SellerTierCycle is a seller tier cycle. Its code is unique within a tenant.
type SellerTierCycle struct {
	Code            string
	Label           string
	Amount          float64
	Aisle           string
	PromoCode       string
	OwnerID         string
	BasketSize      int
	DurationMinutes int
	Visible         bool
	Active          bool
	Status          SellerTierCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierCycle) IsTerminal() bool {
	switch s.Status {
	case SellerTierCycleStatusCancelled:
		return true
	}
	return false
}

func (s *SellerTierCycle) CanMoveTo(next SellerTierCycleStatus) bool {
	switch s.Status {
	case SellerTierCycleStatusPlanned:
		switch next {
		case SellerTierCycleStatusCompleted, SellerTierCycleStatusCancelled:
			return true
		}
		return false
	case SellerTierCycleStatusScheduled:
		switch next {
		case SellerTierCycleStatusInProgress, SellerTierCycleStatusCompleted:
			return true
		}
		return false
	case SellerTierCycleStatusInProgress:
		return next == SellerTierCycleStatusCompleted || next == SellerTierCycleStatusCancelled
	case SellerTierCycleStatusCompleted:
		return next == SellerTierCycleStatusCancelled
	}
	return false
}

func (s *SellerTierCycle) MoveTo(next SellerTierCycleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier cycle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierCycle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "seller tier cycle", s.Code)
}

func (s *SellerTierCycle) WeightedExposure() float64 {
	return math.Round((float64(s.BasketSize)-s.Amount)*100) / 100
}

func (s *SellerTierCycle) Copy() *SellerTierCycle {
	return &SellerTierCycle{
		Code:            s.Code,
		Label:           s.Label,
		Amount:          s.Amount,
		Aisle:           s.Aisle,
		PromoCode:       s.PromoCode,
		OwnerID:         s.OwnerID,
		BasketSize:      s.BasketSize,
		DurationMinutes: s.DurationMinutes,
		Visible:         s.Visible,
		Active:          s.Active,
		Status:          s.Status,
	}
}

func (s *SellerTierCycle) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSellerTierCycle starts a seller tier cycle in status planned.
func NewSellerTierCycle(code string, label string) *SellerTierCycle {
	return &SellerTierCycle{
		Code:            code,
		Label:           label,
		Amount:          0.0,
		Aisle:           "",
		PromoCode:       "",
		OwnerID:         "",
		BasketSize:      0,
		DurationMinutes: 0,
		Visible:         false,
		Active:          false,
		Status:          SellerTierCycleStatusPlanned,
	}
}

// SellerTierCycleRule is a rule a seller tier cycle must pass. Check returns its problems, or none.
type SellerTierCycleRule interface {
	Check(item *SellerTierCycle) []string
}

type SellerTierCycleRequiredPromoCodeRule struct {
	Message string
}

var _ SellerTierCycleRule = (*SellerTierCycleRequiredPromoCodeRule)(nil)

func (s *SellerTierCycleRequiredPromoCodeRule) Check(item *SellerTierCycle) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierCycleAllowedLabelRule struct {
	Allowed []string
}

var _ SellerTierCycleRule = (*SellerTierCycleAllowedLabelRule)(nil)

func (s *SellerTierCycleAllowedLabelRule) Check(item *SellerTierCycle) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type SellerTierCyclePromoCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierCycleRule = (*SellerTierCyclePromoCodeLengthRule)(nil)

func (s *SellerTierCyclePromoCodeLengthRule) Check(item *SellerTierCycle) []string {
	size := len(item.PromoCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierCycleValidator runs every rule of a seller tier cycle.
type SellerTierCycleValidator struct {
	Rules []SellerTierCycleRule
}

func (s *SellerTierCycleValidator) Validate(item *SellerTierCycle) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SellerTierCycleValidator) RequireValid(item *SellerTierCycle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierCycleValidator) ValidateAll(items []*SellerTierCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierCycleValidator() *SellerTierCycleValidator {
	return &SellerTierCycleValidator{
		Rules: []SellerTierCycleRule{
			&SellerTierCycleRequiredPromoCodeRule{Message: "seller tier cycle needs this field"},
			&SellerTierCycleAllowedLabelRule{Allowed: []string{"legacy", "primary", "global"}},
			&SellerTierCyclePromoCodeLengthRule{MaxLength: 86400},
		},
	}
}

// SellerTierCycleView how screens and exports show a seller tier cycle.
type SellerTierCycleView struct {
	CodeText        string
	Label           string
	AmountText      string
	AisleText       string
	PromoCode       string
	OwnerID         string
	BasketSize      string
	DurationMinutes string
	VisibleText     string
	Active          string
	StatusLabel     string
}

func ToSellerTierCycleView(item *SellerTierCycle) *SellerTierCycleView {
	return &SellerTierCycleView{
		CodeText:        item.Code,
		Label:           text.Truncate(item.Label, 80),
		AmountText:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		AisleText:       item.Aisle,
		PromoCode:       item.PromoCode,
		OwnerID:         text.Truncate(item.OwnerID, 40),
		BasketSize:      strconv.Itoa(item.BasketSize),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		VisibleText:     fmt.Sprintf("%v", item.Visible),
		Active:          fmt.Sprintf("%v", item.Active),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierCycleViews(items []*SellerTierCycle) []*SellerTierCycleView {
	views := []*SellerTierCycleView{}
	for _, item := range items {
		views = append(views, ToSellerTierCycleView(item))
	}
	return views
}

func SumSellerTierCycleView(view *SellerTierCycleView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedAmount + float64(parsedBasketSize) + float64(parsedDurationMinutes), nil
}

// SellerTierCycleReport totals of seller tier cycles by label.
type SellerTierCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierCycleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSellerTierCycleReport(title string, items []*SellerTierCycle, clockValue clock.Clock) *SellerTierCycleReport {
	groups := collections.GroupBy(items, func(entry *SellerTierCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SellerTierCycle) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &SellerTierCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeSellerTierCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSellerTierCycle runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierCycle() int {
	policy := retry.DefaultPolicy("seller-tier-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySellerTierCycle names the band a seller tier cycle score falls in.
func ClassifySellerTierCycle(score float64) string {
	if score < 5.0 {
		return "ok"
	}
	if score < 25.7 {
		return "critical"
	}
	if score < 56.9 {
		return "elevated"
	}
	if score < 73.5 {
		return "high"
	}
	return "watch"
}

// SellerTierCycleBudgetFit counts how many amounts fit in a budget of 33675.0, in order.
func SellerTierCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33675.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
