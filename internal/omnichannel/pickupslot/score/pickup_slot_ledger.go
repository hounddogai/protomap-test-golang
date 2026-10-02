package score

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotLedgerStatus where a pickup slot ledger is in its life cycle.
type PickupSlotLedgerStatus string

const (
	PickupSlotLedgerStatusProposed  PickupSlotLedgerStatus = "proposed"
	PickupSlotLedgerStatusApproved  PickupSlotLedgerStatus = "approved"
	PickupSlotLedgerStatusRejected  PickupSlotLedgerStatus = "rejected"
	PickupSlotLedgerStatusWithdrawn PickupSlotLedgerStatus = "withdrawn"
)

// PickupSlotLedger is a pickup slot ledger. Its code is unique within a tenant.
type PickupSlotLedger struct {
	Code       string
	Name       string
	EndsAt     int
	Amount     float64
	MarginRate float64
	Country    string
	ListPrice  float64
	Brand      string
	PackSize   int
	Status     PickupSlotLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotLedger) IsTerminal() bool {
	switch p.Status {
	case PickupSlotLedgerStatusWithdrawn:
		return true
	}
	return false
}

func (p *PickupSlotLedger) CanMoveTo(next PickupSlotLedgerStatus) bool {
	switch p.Status {
	case PickupSlotLedgerStatusProposed:
		return next == PickupSlotLedgerStatusApproved || next == PickupSlotLedgerStatusRejected
	case PickupSlotLedgerStatusApproved:
		return next == PickupSlotLedgerStatusRejected || next == PickupSlotLedgerStatusWithdrawn
	case PickupSlotLedgerStatusRejected:
		return next == PickupSlotLedgerStatusWithdrawn
	}
	return false
}

func (p *PickupSlotLedger) MoveTo(next PickupSlotLedgerStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot ledger %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotLedger) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PickupSlotLedger) WeightedValue() float64 {
	return math.Round((float64(p.EndsAt)-p.ListPrice)*100) / 100
}

func (p *PickupSlotLedger) Copy() *PickupSlotLedger {
	return &PickupSlotLedger{
		Code:       p.Code,
		Name:       p.Name,
		EndsAt:     p.EndsAt,
		Amount:     p.Amount,
		MarginRate: p.MarginRate,
		Country:    p.Country,
		ListPrice:  p.ListPrice,
		Brand:      p.Brand,
		PackSize:   p.PackSize,
		Status:     p.Status,
	}
}

func (p *PickupSlotLedger) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPickupSlotLedger starts a pickup slot ledger in status proposed.
func NewPickupSlotLedger(code string, name string) *PickupSlotLedger {
	return &PickupSlotLedger{
		Code:       code,
		Name:       name,
		EndsAt:     0,
		Amount:     0.0,
		MarginRate: 0.0,
		Country:    "",
		ListPrice:  0.0,
		Brand:      "",
		PackSize:   0,
		Status:     PickupSlotLedgerStatusProposed,
	}
}

// PickupSlotLedgerRule is a rule a pickup slot ledger must pass. Check returns its problems, or none.
type PickupSlotLedgerRule interface {
	Check(item *PickupSlotLedger) []string
}

type PickupSlotLedgerRequiredCountryRule struct {
	Message string
}

var _ PickupSlotLedgerRule = (*PickupSlotLedgerRequiredCountryRule)(nil)

func (p *PickupSlotLedgerRequiredCountryRule) Check(item *PickupSlotLedger) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotLedgerCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotLedgerRule = (*PickupSlotLedgerCodeLengthRule)(nil)

func (p *PickupSlotLedgerCodeLengthRule) Check(item *PickupSlotLedger) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotLedgerRequiredCodeRule struct {
	Message string
}

var _ PickupSlotLedgerRule = (*PickupSlotLedgerRequiredCodeRule)(nil)

func (p *PickupSlotLedgerRequiredCodeRule) Check(item *PickupSlotLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PickupSlotLedgerValidator runs every rule of a pickup slot ledger.
type PickupSlotLedgerValidator struct {
	Rules []PickupSlotLedgerRule
}

func (p *PickupSlotLedgerValidator) Validate(item *PickupSlotLedger) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotLedgerValidator) RequireValid(item *PickupSlotLedger) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotLedgerValidator) ValidateAll(items []*PickupSlotLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotLedgerValidator() *PickupSlotLedgerValidator {
	return &PickupSlotLedgerValidator{
		Rules: []PickupSlotLedgerRule{
			&PickupSlotLedgerRequiredCountryRule{Message: "pickup slot ledger needs this field"},
			&PickupSlotLedgerCodeLengthRule{MaxLength: 1000},
			&PickupSlotLedgerRequiredCodeRule{Message: "pickup slot ledger needs this field"},
		},
	}
}

// PickupSlotLedgerFactor is one step of the pickup slot ledger calculation.
type PickupSlotLedgerFactor interface {
	Describe() string
	Adjust(item *PickupSlotLedger, value float64) float64
}

type CountryPickupSlotLedgerAdjuster struct {
	Factors map[string]float64
}

var _ PickupSlotLedgerFactor = (*CountryPickupSlotLedgerAdjuster)(nil)

func (c *CountryPickupSlotLedgerAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPickupSlotLedgerAdjuster) Adjust(item *PickupSlotLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPickupSlotLedgerAdjuster struct {
	Minimum float64
}

var _ PickupSlotLedgerFactor = (*MinimumPickupSlotLedgerAdjuster)(nil)

func (m *MinimumPickupSlotLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotLedgerAdjuster) Adjust(item *PickupSlotLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPickupSlotLedgerAdjuster struct {
	Cap float64
}

var _ PickupSlotLedgerFactor = (*CapPickupSlotLedgerAdjuster)(nil)

func (c *CapPickupSlotLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotLedgerAdjuster) Adjust(item *PickupSlotLedger, value float64) float64 {
	return min(value, c.Cap)
}

// PickupSlotLedgerEngine runs the pickup slot ledger steps in order and keeps a trace of each.
type PickupSlotLedgerEngine struct {
	Steps   []PickupSlotLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotLedgerEngine) Evaluate(item *PickupSlotLedger) float64 {
	current := item.WeightedValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PickupSlotLedgerEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotLedgerEngine) EvaluateAll(items []*PickupSlotLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPickupSlotLedgerEngine() *PickupSlotLedgerEngine {
	return &PickupSlotLedgerEngine{
		Steps: []PickupSlotLedgerFactor{
			&CountryPickupSlotLedgerAdjuster{Factors: map[string]float64{"retail": 1.11, "south": 1.11}},
			&MinimumPickupSlotLedgerAdjuster{Minimum: 32.1},
			&CapPickupSlotLedgerAdjuster{Cap: 13514.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 91546.1,
	}
}

// PickupSlotLedgerView how screens and exports show a pickup slot ledger.
type PickupSlotLedgerView struct {
	CodeText       string
	Name           string
	EndsAt         string
	AmountText     string
	MarginRateText string
	Country        string
	ListPriceText  string
	Brand          string
	PackSize       string
	StatusLabel    string
}

func ToPickupSlotLedgerView(item *PickupSlotLedger) *PickupSlotLedgerView {
	return &PickupSlotLedgerView{
		CodeText:       item.Code,
		Name:           item.Name,
		EndsAt:         strconv.Itoa(item.EndsAt),
		AmountText:     strconv.FormatFloat(item.Amount, 'f', 2, 64),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Country:        item.Country,
		ListPriceText:  strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Brand:          item.Brand,
		PackSize:       strconv.Itoa(item.PackSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotLedgerViews(items []*PickupSlotLedger) []*PickupSlotLedgerView {
	views := []*PickupSlotLedgerView{}
	for _, item := range items {
		views = append(views, ToPickupSlotLedgerView(item))
	}
	return views
}

func SumPickupSlotLedgerView(view *PickupSlotLedgerView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedEndsAt) + parsedAmount + parsedMarginRate, nil
}

// PickupSlotLedgerReport totals of pickup slot ledgers by country.
type PickupSlotLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotLedgerReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPickupSlotLedgerReport(title string, items []*PickupSlotLedger, clockValue clock.Clock) *PickupSlotLedgerReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotLedger) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PickupSlotLedgerBudgetFit counts how many amounts fit in a budget of 72681.0, in order.
func PickupSlotLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72681.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PickupSlotLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
