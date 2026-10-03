package preference

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketTargetStatus where a basket target is in its life cycle.
type BasketTargetStatus string

const (
	BasketTargetStatusCreated   BasketTargetStatus = "created"
	BasketTargetStatusValidated BasketTargetStatus = "validated"
	BasketTargetStatusPublished BasketTargetStatus = "published"
	BasketTargetStatusRetired   BasketTargetStatus = "retired"
)

// BasketTarget is one basket target, with what the planners need to act on it.
type BasketTarget struct {
	Code            string
	Name            string
	BatchSize       int
	Maximum         float64
	DurationMinutes int
	ExternalRef     string
	VendorID        string
	Discount        float64
	Currency        string
	Label           string
	ExpiresAt       int
	Status          BasketTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketTarget) IsTerminal() bool {
	switch b.Status {
	case BasketTargetStatusRetired:
		return true
	}
	return false
}

func (b *BasketTarget) CanMoveTo(next BasketTargetStatus) bool {
	switch b.Status {
	case BasketTargetStatusCreated:
		switch next {
		case BasketTargetStatusPublished, BasketTargetStatusRetired:
			return true
		}
		return false
	case BasketTargetStatusValidated:
		return next == BasketTargetStatusPublished
	case BasketTargetStatusPublished:
		return next == BasketTargetStatusRetired
	}
	return false
}

func (b *BasketTarget) MoveTo(next BasketTargetStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket target %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (b *BasketTarget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "basket target", b.Code)
}

func (b *BasketTarget) EffectiveLoad() float64 {
	return math.Round(float64(b.DurationMinutes)*b.Maximum*100) / 100
}

func (b *BasketTarget) Copy() *BasketTarget {
	return &BasketTarget{
		Code:            b.Code,
		Name:            b.Name,
		BatchSize:       b.BatchSize,
		Maximum:         b.Maximum,
		DurationMinutes: b.DurationMinutes,
		ExternalRef:     b.ExternalRef,
		VendorID:        b.VendorID,
		Discount:        b.Discount,
		Currency:        b.Currency,
		Label:           b.Label,
		ExpiresAt:       b.ExpiresAt,
		Status:          b.Status,
	}
}

func (b *BasketTarget) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketTarget starts a basket target in status created.
func NewBasketTarget(code string, name string) *BasketTarget {
	return &BasketTarget{
		Code:            code,
		Name:            name,
		BatchSize:       0,
		Maximum:         0.0,
		DurationMinutes: 0,
		ExternalRef:     "",
		VendorID:        "",
		Discount:        0.0,
		Currency:        "",
		Label:           "",
		ExpiresAt:       0,
		Status:          BasketTargetStatusCreated,
	}
}

// BasketTargetRule is a rule a basket target must pass. Check returns its problems, or none.
type BasketTargetRule interface {
	Check(item *BasketTarget) []string
}

type BasketTargetVendorIDLengthRule struct {
	MaxLength int
}

var _ BasketTargetRule = (*BasketTargetVendorIDLengthRule)(nil)

func (b *BasketTargetVendorIDLengthRule) Check(item *BasketTarget) []string {
	size := len(item.VendorID)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketTargetRequiredCodeRule struct {
	Message string
}

var _ BasketTargetRule = (*BasketTargetRequiredCodeRule)(nil)

func (b *BasketTargetRequiredCodeRule) Check(item *BasketTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketTargetExternalRefLengthRule struct {
	MaxLength int
}

var _ BasketTargetRule = (*BasketTargetExternalRefLengthRule)(nil)

func (b *BasketTargetExternalRefLengthRule) Check(item *BasketTarget) []string {
	size := len(item.ExternalRef)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketTargetCodePrefixRule struct {
	Prefix string
}

var _ BasketTargetRule = (*BasketTargetCodePrefixRule)(nil)

func (b *BasketTargetCodePrefixRule) Check(item *BasketTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketTargetAllowedLabelRule struct {
	Allowed []string
}

var _ BasketTargetRule = (*BasketTargetAllowedLabelRule)(nil)

func (b *BasketTargetAllowedLabelRule) Check(item *BasketTarget) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is not allowed", item.Label)}
	}
	return []string{}
}

type BasketTargetCodeLengthRule struct {
	MaxLength int
}

var _ BasketTargetRule = (*BasketTargetCodeLengthRule)(nil)

func (b *BasketTargetCodeLengthRule) Check(item *BasketTarget) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BasketTargetValidator runs every rule of a basket target.
type BasketTargetValidator struct {
	Rules []BasketTargetRule
}

func (b *BasketTargetValidator) Validate(item *BasketTarget) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketTargetValidator) RequireValid(item *BasketTarget) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketTargetValidator) ValidateAll(items []*BasketTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketTargetValidator() *BasketTargetValidator {
	return &BasketTargetValidator{
		Rules: []BasketTargetRule{
			&BasketTargetVendorIDLengthRule{MaxLength: 80},
			&BasketTargetRequiredCodeRule{Message: "basket target needs this field"},
			&BasketTargetExternalRefLengthRule{MaxLength: 80},
			&BasketTargetCodePrefixRule{Prefix: "OPS"},
			&BasketTargetAllowedLabelRule{Allowed: []string{"seasonal", "scheduled"}},
			&BasketTargetCodeLengthRule{MaxLength: 3600},
		},
	}
}

// BasketTargetView how screens and exports show a basket target.
type BasketTargetView struct {
	Code            string
	NameText        string
	BatchSize       string
	Maximum         string
	DurationMinutes string
	ExternalRef     string
	VendorID        string
	Discount        string
	Currency        string
	Label           string
	ExpiresAt       string
	StatusLabel     string
}

func ToBasketTargetView(item *BasketTarget) *BasketTargetView {
	return &BasketTargetView{
		Code:            item.Code,
		NameText:        item.Name,
		BatchSize:       strconv.Itoa(item.BatchSize),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		ExternalRef:     item.ExternalRef,
		VendorID:        text.Truncate(item.VendorID, 80),
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Currency:        item.Currency,
		Label:           item.Label,
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToBasketTargetViews(items []*BasketTarget) []*BasketTargetView {
	views := []*BasketTargetView{}
	for _, item := range items {
		views = append(views, ToBasketTargetView(item))
	}
	return views
}

func SumBasketTargetView(view *BasketTargetView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedBatchSize) + parsedMaximum + float64(parsedDurationMinutes), nil
}

// NormalizeBasketTargetCode puts a basket target code in its canonical BT- form.
func NormalizeBasketTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BT-") {
		return clean
	}
	return fmt.Sprintf("BT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BasketTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func BasketTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
