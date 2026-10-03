package policy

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

// ShipFromStoreTierStatus where a ship from store tier is in its life cycle.
type ShipFromStoreTierStatus string

const (
	ShipFromStoreTierStatusPlanned    ShipFromStoreTierStatus = "planned"
	ShipFromStoreTierStatusScheduled  ShipFromStoreTierStatus = "scheduled"
	ShipFromStoreTierStatusInProgress ShipFromStoreTierStatus = "in_progress"
	ShipFromStoreTierStatusCompleted  ShipFromStoreTierStatus = "completed"
	ShipFromStoreTierStatusCancelled  ShipFromStoreTierStatus = "cancelled"
)

// ShipFromStoreTier is the record of a ship from store tier and its current status.
type ShipFromStoreTier struct {
	Code         string
	Name         string
	DiscountRate float64
	Quantity     int
	OwnerID      string
	ListPrice    float64
	Status       ShipFromStoreTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreTier) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreTierStatusCancelled:
		return true
	}
	return false
}

func (s *ShipFromStoreTier) CanMoveTo(next ShipFromStoreTierStatus) bool {
	switch s.Status {
	case ShipFromStoreTierStatusPlanned:
		switch next {
		case ShipFromStoreTierStatusScheduled:
			return true
		}
		return false
	case ShipFromStoreTierStatusScheduled:
		switch next {
		case ShipFromStoreTierStatusCancelled:
			return true
		}
		return false
	case ShipFromStoreTierStatusInProgress:
		switch next {
		case ShipFromStoreTierStatusCompleted, ShipFromStoreTierStatusCancelled:
			return true
		}
		return false
	case ShipFromStoreTierStatusCompleted:
		return next == ShipFromStoreTierStatusCancelled
	}
	return false
}

func (s *ShipFromStoreTier) MoveTo(next ShipFromStoreTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreTier) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ShipFromStoreTier) WeightedExposure() float64 {
	return math.Round((s.ListPrice+float64(s.Quantity))*100) / 100
}

func (s *ShipFromStoreTier) Copy() *ShipFromStoreTier {
	return &ShipFromStoreTier{
		Code:         s.Code,
		Name:         s.Name,
		DiscountRate: s.DiscountRate,
		Quantity:     s.Quantity,
		OwnerID:      s.OwnerID,
		ListPrice:    s.ListPrice,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreTier) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShipFromStoreTier starts a ship from store tier in status planned.
func NewShipFromStoreTier(code string, name string) *ShipFromStoreTier {
	return &ShipFromStoreTier{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Quantity:     0,
		OwnerID:      "",
		ListPrice:    0.0,
		Status:       ShipFromStoreTierStatusPlanned,
	}
}

// ShipFromStoreTierRule is a rule a ship from store tier must pass. Check returns its problems, or none.
type ShipFromStoreTierRule interface {
	Check(item *ShipFromStoreTier) []string
}

type ShipFromStoreTierOwnerIDLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreTierRule = (*ShipFromStoreTierOwnerIDLengthRule)(nil)

func (s *ShipFromStoreTierOwnerIDLengthRule) Check(item *ShipFromStoreTier) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreTierDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreTierRule = (*ShipFromStoreTierDiscountRateRangeRule)(nil)

func (s *ShipFromStoreTierDiscountRateRangeRule) Check(item *ShipFromStoreTier) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, s.Max))
	}
	return problems
}

type ShipFromStoreTierRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreTierRule = (*ShipFromStoreTierRequiredCodeRule)(nil)

func (s *ShipFromStoreTierRequiredCodeRule) Check(item *ShipFromStoreTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreTierAllowedNameRule struct {
	Allowed []string
}

var _ ShipFromStoreTierRule = (*ShipFromStoreTierAllowedNameRule)(nil)

func (s *ShipFromStoreTierAllowedNameRule) Check(item *ShipFromStoreTier) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type ShipFromStoreTierCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStoreTierRule = (*ShipFromStoreTierCodePrefixRule)(nil)

func (s *ShipFromStoreTierCodePrefixRule) Check(item *ShipFromStoreTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShipFromStoreTierQuantityRangeRule struct {
	Min int
	Max int
}

var _ ShipFromStoreTierRule = (*ShipFromStoreTierQuantityRangeRule)(nil)

func (s *ShipFromStoreTierQuantityRangeRule) Check(item *ShipFromStoreTier) []string {
	value := item.Quantity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, s.Max))
	}
	return problems
}

// ShipFromStoreTierValidator runs every rule of a ship from store tier.
type ShipFromStoreTierValidator struct {
	Rules []ShipFromStoreTierRule
}

func (s *ShipFromStoreTierValidator) Validate(item *ShipFromStoreTier) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreTierValidator) RequireValid(item *ShipFromStoreTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreTierValidator) ValidateAll(items []*ShipFromStoreTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreTierValidator() *ShipFromStoreTierValidator {
	return &ShipFromStoreTierValidator{
		Rules: []ShipFromStoreTierRule{
			&ShipFromStoreTierOwnerIDLengthRule{MaxLength: 255},
			&ShipFromStoreTierDiscountRateRangeRule{Min: 5.5, Max: 4065.1},
			&ShipFromStoreTierRequiredCodeRule{Message: "ship from store tier needs a value"},
			&ShipFromStoreTierAllowedNameRule{Allowed: []string{"capped", "batched", "legacy"}},
			&ShipFromStoreTierCodePrefixRule{Prefix: "Q"},
			&ShipFromStoreTierQuantityRangeRule{Min: 32, Max: 120},
		},
	}
}

// ShipFromStoreTierView how screens and exports show a ship from store tier.
type ShipFromStoreTierView struct {
	Code         string
	Name         string
	DiscountRate string
	Quantity     string
	OwnerIDText  string
	ListPrice    string
	StatusLabel  string
}

func ToShipFromStoreTierView(item *ShipFromStoreTier) *ShipFromStoreTierView {
	return &ShipFromStoreTierView{
		Code:         item.Code,
		Name:         item.Name,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Quantity:     strconv.Itoa(item.Quantity),
		OwnerIDText:  item.OwnerID,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreTierViews(items []*ShipFromStoreTier) []*ShipFromStoreTierView {
	views := []*ShipFromStoreTierView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreTierView(item))
	}
	return views
}

func SumShipFromStoreTierView(view *ShipFromStoreTierView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedDiscountRate + float64(parsedQuantity) + parsedListPrice, nil
}

// ShipFromStoreTierReport totals of ship from store tiers by name.
type ShipFromStoreTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreTierReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildShipFromStoreTierReport(title string, items []*ShipFromStoreTier, clockValue clock.Clock) *ShipFromStoreTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &ShipFromStoreTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeShipFromStoreTier runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreTier() int {
	policyValue := retry.DefaultPolicy("ship-from-store-tier")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeShipFromStoreTierCode puts a ship from store tier code in its canonical SFST- form.
func NormalizeShipFromStoreTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFST-") {
		return clean
	}
	return fmt.Sprintf("SFST-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyShipFromStoreTier names the band a ship from store tier score falls in.
func ClassifyShipFromStoreTier(score float64) string {
	if score < 46.9 {
		return "high"
	}
	if score < 55.3 {
		return "minimal"
	}
	if score < 69.2 {
		return "elevated"
	}
	if score < 74.8 {
		return "watch"
	}
	return "critical"
}

// ShipFromStoreTierBudgetFit counts how many amounts fit in a budget of 60860.0, in order.
func ShipFromStoreTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60860.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
