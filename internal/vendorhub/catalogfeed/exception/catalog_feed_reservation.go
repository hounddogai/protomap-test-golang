package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedReservationStatus where a catalog feed reservation is in its life cycle.
type CatalogFeedReservationStatus string

const (
	CatalogFeedReservationStatusIdle     CatalogFeedReservationStatus = "idle"
	CatalogFeedReservationStatusWarming  CatalogFeedReservationStatus = "warming"
	CatalogFeedReservationStatusReady    CatalogFeedReservationStatus = "ready"
	CatalogFeedReservationStatusDraining CatalogFeedReservationStatus = "draining"
	CatalogFeedReservationStatusStopped  CatalogFeedReservationStatus = "stopped"
)

// CatalogFeedReservation is one catalog feed reservation, with what the planners need to act on it.
type CatalogFeedReservation struct {
	Code       string
	Name       string
	Aisle      string
	FloorValue float64
	TaxCode    string
	Status     CatalogFeedReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedReservation) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedReservationStatusStopped:
		return true
	}
	return false
}

func (c *CatalogFeedReservation) CanMoveTo(next CatalogFeedReservationStatus) bool {
	switch c.Status {
	case CatalogFeedReservationStatusIdle:
		return next == CatalogFeedReservationStatusDraining || next == CatalogFeedReservationStatusStopped
	case CatalogFeedReservationStatusWarming:
		return next == CatalogFeedReservationStatusReady || next == CatalogFeedReservationStatusStopped
	case CatalogFeedReservationStatusReady:
		return next == CatalogFeedReservationStatusStopped
	case CatalogFeedReservationStatusDraining:
		switch next {
		case CatalogFeedReservationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedReservation) MoveTo(next CatalogFeedReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedReservation) Label() string {
	return fmt.Sprintf("%v %v", "catalog feed reservation", c.Code)
}

func (c *CatalogFeedReservation) MeasuredValue() float64 {
	return c.FloorValue
}

func (c *CatalogFeedReservation) Copy() *CatalogFeedReservation {
	return &CatalogFeedReservation{
		Code:       c.Code,
		Name:       c.Name,
		Aisle:      c.Aisle,
		FloorValue: c.FloorValue,
		TaxCode:    c.TaxCode,
		Status:     c.Status,
	}
}

func (c *CatalogFeedReservation) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCatalogFeedReservation starts a catalog feed reservation in status idle.
func NewCatalogFeedReservation(code string, name string) *CatalogFeedReservation {
	return &CatalogFeedReservation{
		Code:       code,
		Name:       name,
		Aisle:      "",
		FloorValue: 0.0,
		TaxCode:    "",
		Status:     CatalogFeedReservationStatusIdle,
	}
}

// CatalogFeedReservationRule is a rule a catalog feed reservation must pass. Check returns its problems, or
// none.
type CatalogFeedReservationRule interface {
	Check(item *CatalogFeedReservation) []string
}

type CatalogFeedReservationAllowedNameRule struct {
	Allowed []string
}

var _ CatalogFeedReservationRule = (*CatalogFeedReservationAllowedNameRule)(nil)

func (c *CatalogFeedReservationAllowedNameRule) Check(item *CatalogFeedReservation) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type CatalogFeedReservationRequiredNameRule struct {
	Message string
}

var _ CatalogFeedReservationRule = (*CatalogFeedReservationRequiredNameRule)(nil)

func (c *CatalogFeedReservationRequiredNameRule) Check(item *CatalogFeedReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedReservationRequiredAisleRule struct {
	Message string
}

var _ CatalogFeedReservationRule = (*CatalogFeedReservationRequiredAisleRule)(nil)

func (c *CatalogFeedReservationRequiredAisleRule) Check(item *CatalogFeedReservation) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedReservationAisleLengthRule struct {
	MaxLength int
}

var _ CatalogFeedReservationRule = (*CatalogFeedReservationAisleLengthRule)(nil)

func (c *CatalogFeedReservationAisleLengthRule) Check(item *CatalogFeedReservation) []string {
	size := len(item.Aisle)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedReservationFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedReservationRule = (*CatalogFeedReservationFloorValueRangeRule)(nil)

func (c *CatalogFeedReservationFloorValueRangeRule) Check(item *CatalogFeedReservation) []string {
	value := item.FloorValue
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CatalogFeedReservationValidator runs every rule of a catalog feed reservation.
type CatalogFeedReservationValidator struct {
	Rules []CatalogFeedReservationRule
}

func (c *CatalogFeedReservationValidator) Validate(item *CatalogFeedReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedReservationValidator) RequireValid(item *CatalogFeedReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedReservationValidator) ValidateAll(items []*CatalogFeedReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedReservationValidator() *CatalogFeedReservationValidator {
	return &CatalogFeedReservationValidator{
		Rules: []CatalogFeedReservationRule{
			&CatalogFeedReservationAllowedNameRule{Allowed: []string{"scheduled", "batched"}},
			&CatalogFeedReservationRequiredNameRule{Message: "catalog feed reservation needs this field"},
			&CatalogFeedReservationRequiredAisleRule{Message: "catalog feed reservation needs a value"},
			&CatalogFeedReservationAisleLengthRule{MaxLength: 32},
			&CatalogFeedReservationFloorValueRangeRule{Min: 2.2, Max: 1306.9},
		},
	}
}

// CatalogFeedReservationStep is one step of the catalog feed reservation calculation.
type CatalogFeedReservationStep interface {
	Describe() string
	Adjust(item *CatalogFeedReservation, value float64) float64
}

type CatalogFeedReservationFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedReservationStep = (*CatalogFeedReservationFloorValueOffsetAdjuster)(nil)

func (c *CatalogFeedReservationFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", c.Weight)
}

func (c *CatalogFeedReservationFloorValueOffsetAdjuster) Adjust(item *CatalogFeedReservation, value float64) float64 {
	return value + item.FloorValue*c.Weight
}

type NameCatalogFeedReservationAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedReservationStep = (*NameCatalogFeedReservationAdjuster)(nil)

func (n *NameCatalogFeedReservationAdjuster) Describe() string {
	return "by name"
}

func (n *NameCatalogFeedReservationAdjuster) Adjust(item *CatalogFeedReservation, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingCatalogFeedReservationAdjuster struct {
	Step float64
}

var _ CatalogFeedReservationStep = (*RoundingCatalogFeedReservationAdjuster)(nil)

func (r *RoundingCatalogFeedReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedReservationAdjuster) Adjust(item *CatalogFeedReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapCatalogFeedReservationAdjuster struct {
	Cap float64
}

var _ CatalogFeedReservationStep = (*CapCatalogFeedReservationAdjuster)(nil)

func (c *CapCatalogFeedReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedReservationAdjuster) Adjust(item *CatalogFeedReservation, value float64) float64 {
	return min(value, c.Cap)
}

// CatalogFeedReservationEngine runs the catalog feed reservation steps in order and keeps a trace of each.
type CatalogFeedReservationEngine struct {
	Steps   []CatalogFeedReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedReservationEngine) Compute(item *CatalogFeedReservation) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CatalogFeedReservationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedReservationEngine) EvaluateAll(items []*CatalogFeedReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCatalogFeedReservationEngine() *CatalogFeedReservationEngine {
	return &CatalogFeedReservationEngine{
		Steps: []CatalogFeedReservationStep{
			&CatalogFeedReservationFloorValueOffsetAdjuster{Weight: 0.64},
			&NameCatalogFeedReservationAdjuster{
				Factors: map[string]float64{"south": 1.25, "west": 1.3, "online": 0.7},
			},
			&RoundingCatalogFeedReservationAdjuster{Step: 0.5},
			&CapCatalogFeedReservationAdjuster{Cap: 7509.0},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 58895.0,
	}
}

// CatalogFeedReservationView how screens and exports show a catalog feed reservation.
type CatalogFeedReservationView struct {
	Code        string
	Name        string
	Aisle       string
	FloorValue  string
	TaxCode     string
	StatusLabel string
}

func ToCatalogFeedReservationView(item *CatalogFeedReservation) *CatalogFeedReservationView {
	return &CatalogFeedReservationView{
		Code:        item.Code,
		Name:        item.Name,
		Aisle:       item.Aisle,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		TaxCode:     item.TaxCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedReservationViews(items []*CatalogFeedReservation) []*CatalogFeedReservationView {
	views := []*CatalogFeedReservationView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedReservationView(item))
	}
	return views
}

func SumCatalogFeedReservationView(view *CatalogFeedReservationView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedFloorValue, nil
}

// ClassifyCatalogFeedReservation names the band a catalog feed reservation score falls in.
func ClassifyCatalogFeedReservation(score float64) string {
	if score < 16.5 {
		return "high"
	}
	if score < 47.7 {
		return "minimal"
	}
	if score < 52.7 {
		return "ok"
	}
	if score < 94.3 {
		return "elevated"
	}
	return "medium"
}

func CatalogFeedReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func CatalogFeedReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
