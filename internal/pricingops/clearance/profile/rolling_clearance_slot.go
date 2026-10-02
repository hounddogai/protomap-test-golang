package profile

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingClearanceSlotStatus where a rolling clearance slot is in its life cycle.
type RollingClearanceSlotStatus string

const (
	RollingClearanceSlotStatusDraft     RollingClearanceSlotStatus = "draft"
	RollingClearanceSlotStatusPending   RollingClearanceSlotStatus = "pending"
	RollingClearanceSlotStatusActive    RollingClearanceSlotStatus = "active"
	RollingClearanceSlotStatusSuspended RollingClearanceSlotStatus = "suspended"
	RollingClearanceSlotStatusClosed    RollingClearanceSlotStatus = "closed"
)

// RollingClearanceSlot is one rolling clearance slot, with what the planners need to act on it.
type RollingClearanceSlot struct {
	Code            string
	Name            string
	DurationMinutes int
	UnitPrice       float64
	TaxCode         string
	PromoCode       string
	Discount        float64
	BasketSize      int
	Revision        int
	SKU             string
	Status          RollingClearanceSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingClearanceSlot) IsTerminal() bool {
	switch r.Status {
	case RollingClearanceSlotStatusClosed:
		return true
	}
	return false
}

func (r *RollingClearanceSlot) CanMoveTo(next RollingClearanceSlotStatus) bool {
	switch r.Status {
	case RollingClearanceSlotStatusDraft:
		return next == RollingClearanceSlotStatusActive
	case RollingClearanceSlotStatusPending:
		return next == RollingClearanceSlotStatusClosed
	case RollingClearanceSlotStatusActive:
		switch next {
		case RollingClearanceSlotStatusSuspended:
			return true
		}
		return false
	case RollingClearanceSlotStatusSuspended:
		switch next {
		case RollingClearanceSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingClearanceSlot) MoveTo(next RollingClearanceSlotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling clearance slot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RollingClearanceSlot) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingClearanceSlot) NetLoad() float64 {
	return math.Round((float64(r.BasketSize)-float64(r.DurationMinutes))*100) / 100
}

func (r *RollingClearanceSlot) Copy() *RollingClearanceSlot {
	return &RollingClearanceSlot{
		Code:            r.Code,
		Name:            r.Name,
		DurationMinutes: r.DurationMinutes,
		UnitPrice:       r.UnitPrice,
		TaxCode:         r.TaxCode,
		PromoCode:       r.PromoCode,
		Discount:        r.Discount,
		BasketSize:      r.BasketSize,
		Revision:        r.Revision,
		SKU:             r.SKU,
		Status:          r.Status,
	}
}

func (r *RollingClearanceSlot) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingClearanceSlot starts a rolling clearance slot in status draft.
func NewRollingClearanceSlot(code string, name string) *RollingClearanceSlot {
	return &RollingClearanceSlot{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		UnitPrice:       0.0,
		TaxCode:         "",
		PromoCode:       "",
		Discount:        0.0,
		BasketSize:      0,
		Revision:        0,
		SKU:             "",
		Status:          RollingClearanceSlotStatusDraft,
	}
}

// RollingClearanceSlotRule is a rule a rolling clearance slot must pass. Check returns its problems, or none.
type RollingClearanceSlotRule interface {
	Check(item *RollingClearanceSlot) []string
}

type RollingClearanceSlotRequiredNameRule struct {
	Message string
}

var _ RollingClearanceSlotRule = (*RollingClearanceSlotRequiredNameRule)(nil)

func (r *RollingClearanceSlotRequiredNameRule) Check(item *RollingClearanceSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingClearanceSlotRequiredPromoCodeRule struct {
	Message string
}

var _ RollingClearanceSlotRule = (*RollingClearanceSlotRequiredPromoCodeRule)(nil)

func (r *RollingClearanceSlotRequiredPromoCodeRule) Check(item *RollingClearanceSlot) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingClearanceSlotRequiredCodeRule struct {
	Message string
}

var _ RollingClearanceSlotRule = (*RollingClearanceSlotRequiredCodeRule)(nil)

func (r *RollingClearanceSlotRequiredCodeRule) Check(item *RollingClearanceSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingClearanceSlotDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ RollingClearanceSlotRule = (*RollingClearanceSlotDiscountRangeRule)(nil)

func (r *RollingClearanceSlotDiscountRangeRule) Check(item *RollingClearanceSlot) []string {
	value := item.Discount
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, r.Max))
	}
	return problems
}

// RollingClearanceSlotValidator runs every rule of a rolling clearance slot.
type RollingClearanceSlotValidator struct {
	Rules []RollingClearanceSlotRule
}

func (r *RollingClearanceSlotValidator) Validate(item *RollingClearanceSlot) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingClearanceSlotValidator) RequireValid(item *RollingClearanceSlot) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingClearanceSlotValidator) ValidateAll(items []*RollingClearanceSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingClearanceSlotValidator() *RollingClearanceSlotValidator {
	return &RollingClearanceSlotValidator{
		Rules: []RollingClearanceSlotRule{
			&RollingClearanceSlotRequiredNameRule{Message: "rolling clearance slot needs a value"},
			&RollingClearanceSlotRequiredPromoCodeRule{Message: "rolling clearance slot needs an entry"},
			&RollingClearanceSlotRequiredCodeRule{Message: "rolling clearance slot needs a value"},
			&RollingClearanceSlotDiscountRangeRule{Min: 5.5, Max: 1599.6},
		},
	}
}

// RollingClearanceSlotView how screens and exports show a rolling clearance slot.
type RollingClearanceSlotView struct {
	Code            string
	NameText        string
	DurationMinutes string
	UnitPrice       string
	TaxCodeText     string
	PromoCodeText   string
	DiscountText    string
	BasketSize      string
	Revision        string
	SKU             string
	StatusLabel     string
}

func ToRollingClearanceSlotView(item *RollingClearanceSlot) *RollingClearanceSlotView {
	return &RollingClearanceSlotView{
		Code:            item.Code,
		NameText:        item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		UnitPrice:       strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		TaxCodeText:     item.TaxCode,
		PromoCodeText:   item.PromoCode,
		DiscountText:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		BasketSize:      strconv.Itoa(item.BasketSize),
		Revision:        strconv.Itoa(item.Revision),
		SKU:             item.SKU,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRollingClearanceSlotViews(items []*RollingClearanceSlot) []*RollingClearanceSlotView {
	views := []*RollingClearanceSlotView{}
	for _, item := range items {
		views = append(views, ToRollingClearanceSlotView(item))
	}
	return views
}

func SumRollingClearanceSlotView(view *RollingClearanceSlotView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedUnitPrice + parsedDiscount, nil
}

// ProbeRollingClearanceSlot runs the default retry policy against a probe that succeeds late.
func ProbeRollingClearanceSlot() int {
	policy := retry.DefaultPolicy("rolling-clearance-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyRollingClearanceSlot names the band a rolling clearance slot score falls in.
func ClassifyRollingClearanceSlot(score float64) string {
	if score < 24.0 {
		return "ok"
	}
	if score < 35.4 {
		return "medium"
	}
	if score < 65.0 {
		return "watch"
	}
	if score < 67.2 {
		return "minimal"
	}
	return "low"
}

// RollingClearanceSlotBudgetFit counts how many amounts fit in a budget of 93609.0, in order.
func RollingClearanceSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 93609.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RollingClearanceSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
