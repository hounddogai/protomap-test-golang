package review

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxRequestStatus where a buy box request is in its life cycle.
type BuyBoxRequestStatus string

const (
	BuyBoxRequestStatusRequested BuyBoxRequestStatus = "requested"
	BuyBoxRequestStatusGranted   BuyBoxRequestStatus = "granted"
	BuyBoxRequestStatusRevoked   BuyBoxRequestStatus = "revoked"
	BuyBoxRequestStatusExpired   BuyBoxRequestStatus = "expired"
)

// BuyBoxRequest is a buy box request. Its code is unique within a tenant.
type BuyBoxRequest struct {
	Code        string
	Name        string
	SKU         string
	ExternalRef string
	Weight      float64
	Pinned      bool
	Status      BuyBoxRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxRequest) IsTerminal() bool {
	switch b.Status {
	case BuyBoxRequestStatusExpired:
		return true
	}
	return false
}

func (b *BuyBoxRequest) CanMoveTo(next BuyBoxRequestStatus) bool {
	switch b.Status {
	case BuyBoxRequestStatusRequested:
		return next == BuyBoxRequestStatusGranted
	case BuyBoxRequestStatusGranted:
		return next == BuyBoxRequestStatusRevoked || next == BuyBoxRequestStatusExpired
	case BuyBoxRequestStatusRevoked:
		switch next {
		case BuyBoxRequestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxRequest) MoveTo(next BuyBoxRequestStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box request %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxRequest) Label() string {
	return fmt.Sprintf("%v %v", "buy box request", b.Code)
}

func (b *BuyBoxRequest) MeasuredValue() float64 {
	return b.Weight
}

func (b *BuyBoxRequest) Copy() *BuyBoxRequest {
	return &BuyBoxRequest{
		Code:        b.Code,
		Name:        b.Name,
		SKU:         b.SKU,
		ExternalRef: b.ExternalRef,
		Weight:      b.Weight,
		Pinned:      b.Pinned,
		Status:      b.Status,
	}
}

func (b *BuyBoxRequest) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBuyBoxRequest starts a buy box request in status requested.
func NewBuyBoxRequest(code string, name string) *BuyBoxRequest {
	return &BuyBoxRequest{
		Code:        code,
		Name:        name,
		SKU:         "",
		ExternalRef: "",
		Weight:      0.0,
		Pinned:      false,
		Status:      BuyBoxRequestStatusRequested,
	}
}

// BuyBoxRequestRule is a rule a buy box request must pass. Check returns its problems, or none.
type BuyBoxRequestRule interface {
	Check(item *BuyBoxRequest) []string
}

type BuyBoxRequestExternalRefLengthRule struct {
	MaxLength int
}

var _ BuyBoxRequestRule = (*BuyBoxRequestExternalRefLengthRule)(nil)

func (b *BuyBoxRequestExternalRefLengthRule) Check(item *BuyBoxRequest) []string {
	size := len(item.ExternalRef)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxRequestCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxRequestRule = (*BuyBoxRequestCodeLengthRule)(nil)

func (b *BuyBoxRequestCodeLengthRule) Check(item *BuyBoxRequest) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxRequestWeightRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxRequestRule = (*BuyBoxRequestWeightRangeRule)(nil)

func (b *BuyBoxRequestWeightRangeRule) Check(item *BuyBoxRequest) []string {
	value := item.Weight
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxRequestNameLengthRule struct {
	MaxLength int
}

var _ BuyBoxRequestRule = (*BuyBoxRequestNameLengthRule)(nil)

func (b *BuyBoxRequestNameLengthRule) Check(item *BuyBoxRequest) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BuyBoxRequestValidator runs every rule of a buy box request.
type BuyBoxRequestValidator struct {
	Rules []BuyBoxRequestRule
}

func (b *BuyBoxRequestValidator) Validate(item *BuyBoxRequest) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxRequestValidator) RequireValid(item *BuyBoxRequest) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxRequestValidator) ValidateAll(items []*BuyBoxRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxRequestValidator() *BuyBoxRequestValidator {
	return &BuyBoxRequestValidator{
		Rules: []BuyBoxRequestRule{
			&BuyBoxRequestExternalRefLengthRule{MaxLength: 32},
			&BuyBoxRequestCodeLengthRule{MaxLength: 1000},
			&BuyBoxRequestWeightRangeRule{Min: 3.7, Max: 2555.1},
			&BuyBoxRequestNameLengthRule{MaxLength: 120},
		},
	}
}

// BuyBoxRequestView how screens and exports show a buy box request.
type BuyBoxRequestView struct {
	Code        string
	Name        string
	SKU         string
	ExternalRef string
	Weight      string
	Pinned      string
	StatusLabel string
}

func ToBuyBoxRequestView(item *BuyBoxRequest) *BuyBoxRequestView {
	return &BuyBoxRequestView{
		Code:        item.Code,
		Name:        item.Name,
		SKU:         item.SKU,
		ExternalRef: item.ExternalRef,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxRequestViews(items []*BuyBoxRequest) []*BuyBoxRequestView {
	views := []*BuyBoxRequestView{}
	for _, item := range items {
		views = append(views, ToBuyBoxRequestView(item))
	}
	return views
}

func SumBuyBoxRequestView(view *BuyBoxRequestView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedWeight, nil
}

func BuyBoxRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.78
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// BuyBoxRequestBudgetFit counts how many amounts fit in a budget of 25485.0, in order.
func BuyBoxRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25485.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BuyBoxRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func BuyBoxRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
