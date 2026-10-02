package policy

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingShipFromStorePolicyRule is a rule a rolling ship from store policy must pass. Check returns its
// problems, or none.
type RollingShipFromStorePolicyRule interface {
	Check(item *RollingShipFromStorePolicy) []string
}

type RollingShipFromStorePolicyAllowedCurrencyRule struct {
	Allowed []string
}

var _ RollingShipFromStorePolicyRule = (*RollingShipFromStorePolicyAllowedCurrencyRule)(nil)

func (r *RollingShipFromStorePolicyAllowedCurrencyRule) Check(item *RollingShipFromStorePolicy) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is above maximum", item.Currency)}
	}
	return []string{}
}

type RollingShipFromStorePolicyAmountRangeRule struct {
	Min float64
	Max float64
}

var _ RollingShipFromStorePolicyRule = (*RollingShipFromStorePolicyAmountRangeRule)(nil)

func (r *RollingShipFromStorePolicyAmountRangeRule) Check(item *RollingShipFromStorePolicy) []string {
	value := item.Amount
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingShipFromStorePolicyRequiredCurrencyRule struct {
	Message string
}

var _ RollingShipFromStorePolicyRule = (*RollingShipFromStorePolicyRequiredCurrencyRule)(nil)

func (r *RollingShipFromStorePolicyRequiredCurrencyRule) Check(item *RollingShipFromStorePolicy) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingShipFromStorePolicyValidator runs every rule of a rolling ship from store policy.
type RollingShipFromStorePolicyValidator struct {
	Rules []RollingShipFromStorePolicyRule
}

func (r *RollingShipFromStorePolicyValidator) Validate(item *RollingShipFromStorePolicy) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingShipFromStorePolicyValidator) RequireValid(item *RollingShipFromStorePolicy) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingShipFromStorePolicyValidator) ValidateAll(items []*RollingShipFromStorePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingShipFromStorePolicyValidator() *RollingShipFromStorePolicyValidator {
	return &RollingShipFromStorePolicyValidator{
		Rules: []RollingShipFromStorePolicyRule{
			&RollingShipFromStorePolicyAllowedCurrencyRule{Allowed: []string{"global", "fallback", "scheduled"}},
			&RollingShipFromStorePolicyAmountRangeRule{Min: 0.6, Max: 1971.8},
			&RollingShipFromStorePolicyRequiredCurrencyRule{
				Message: "rolling ship from store policy needs an entry",
			},
		},
	}
}

// RollingShipFromStorePolicyView how screens and exports show a rolling ship from store policy.
type RollingShipFromStorePolicyView struct {
	Code           string
	Title          string
	Unit           string
	CurrencyText   string
	PackSize       string
	Checksum       string
	Amount         string
	CategoryText   string
	FloorValueText string
	GraceDaysText  string
	Threshold      string
	StatusLabel    string
}

func ToRollingShipFromStorePolicyView(item *RollingShipFromStorePolicy) *RollingShipFromStorePolicyView {
	return &RollingShipFromStorePolicyView{
		Code:           item.Code,
		Title:          item.Title,
		Unit:           text.Truncate(item.Unit, 64),
		CurrencyText:   text.Truncate(item.Currency, 64),
		PackSize:       strconv.Itoa(item.PackSize),
		Checksum:       item.Checksum,
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CategoryText:   item.Category,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		GraceDaysText:  strconv.Itoa(item.GraceDays),
		Threshold:      strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRollingShipFromStorePolicyViews(items []*RollingShipFromStorePolicy) []*RollingShipFromStorePolicyView {
	views := []*RollingShipFromStorePolicyView{}
	for _, item := range items {
		views = append(views, ToRollingShipFromStorePolicyView(item))
	}
	return views
}

func SumRollingShipFromStorePolicyView(view *RollingShipFromStorePolicyView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedPackSize) + parsedAmount + parsedFloorValue, nil
}

func RollingShipFromStorePolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeRollingShipFromStorePolicyCode puts a rolling ship from store policy code in its canonical RSFSP-
// form.
func NormalizeRollingShipFromStorePolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RSFSP-") {
		return clean
	}
	return fmt.Sprintf("RSFSP-%v", strings.ReplaceAll(clean, " ", "-"))
}
