package agreement

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingClaimStatus where a facing claim is in its life cycle.
type FacingClaimStatus string

const (
	FacingClaimStatusIdle     FacingClaimStatus = "idle"
	FacingClaimStatusWarming  FacingClaimStatus = "warming"
	FacingClaimStatusReady    FacingClaimStatus = "ready"
	FacingClaimStatusDraining FacingClaimStatus = "draining"
	FacingClaimStatusStopped  FacingClaimStatus = "stopped"
)

// FacingClaim is a facing claim. Its code is unique within a tenant.
type FacingClaim struct {
	Code        string
	Label       string
	Attributes  map[string]string
	Description string
	Threshold   float64
	Capacity    int
	PromoCode   string
	SKU         string
	BatchSize   int
	Reviewer    string
	Status      FacingClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingClaim) IsTerminal() bool {
	switch f.Status {
	case FacingClaimStatusStopped:
		return true
	}
	return false
}

func (f *FacingClaim) CanMoveTo(next FacingClaimStatus) bool {
	switch f.Status {
	case FacingClaimStatusIdle:
		return next == FacingClaimStatusWarming
	case FacingClaimStatusWarming:
		return next == FacingClaimStatusDraining
	case FacingClaimStatusReady:
		switch next {
		case FacingClaimStatusDraining:
			return true
		}
		return false
	case FacingClaimStatusDraining:
		return next == FacingClaimStatusStopped
	}
	return false
}

func (f *FacingClaim) MoveTo(next FacingClaimStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing claim %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingClaim) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "facing claim", f.Code)
}

func (f *FacingClaim) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FacingClaim) ProjectedLoad() float64 {
	return math.Round((float64(f.Capacity)-f.Threshold)*100) / 100
}

func (f *FacingClaim) Copy() *FacingClaim {
	return &FacingClaim{
		Code:        f.Code,
		Label:       f.Label,
		Attributes:  f.Attributes,
		Description: f.Description,
		Threshold:   f.Threshold,
		Capacity:    f.Capacity,
		PromoCode:   f.PromoCode,
		SKU:         f.SKU,
		BatchSize:   f.BatchSize,
		Reviewer:    f.Reviewer,
		Status:      f.Status,
	}
}

func (f *FacingClaim) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFacingClaim starts a facing claim in status idle.
func NewFacingClaim(code string, label string) *FacingClaim {
	return &FacingClaim{
		Code:        code,
		Label:       label,
		Attributes:  map[string]string{},
		Description: "",
		Threshold:   0.0,
		Capacity:    0,
		PromoCode:   "",
		SKU:         "",
		BatchSize:   0,
		Reviewer:    "",
		Status:      FacingClaimStatusIdle,
	}
}

// FacingClaimRule is a rule a facing claim must pass. Check returns its problems, or none.
type FacingClaimRule interface {
	Check(item *FacingClaim) []string
}

type FacingClaimRequiredPromoCodeRule struct {
	Message string
}

var _ FacingClaimRule = (*FacingClaimRequiredPromoCodeRule)(nil)

func (f *FacingClaimRequiredPromoCodeRule) Check(item *FacingClaim) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingClaimDescriptionLengthRule struct {
	MaxLength int
}

var _ FacingClaimRule = (*FacingClaimDescriptionLengthRule)(nil)

func (f *FacingClaimDescriptionLengthRule) Check(item *FacingClaim) []string {
	size := len(item.Description)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingClaimRequiredLabelRule struct {
	Message string
}

var _ FacingClaimRule = (*FacingClaimRequiredLabelRule)(nil)

func (f *FacingClaimRequiredLabelRule) Check(item *FacingClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingClaimRequiredDescriptionRule struct {
	Message string
}

var _ FacingClaimRule = (*FacingClaimRequiredDescriptionRule)(nil)

func (f *FacingClaimRequiredDescriptionRule) Check(item *FacingClaim) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingClaimCodePrefixRule struct {
	Prefix string
}

var _ FacingClaimRule = (*FacingClaimCodePrefixRule)(nil)

func (f *FacingClaimCodePrefixRule) Check(item *FacingClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingClaimCodeLengthRule struct {
	MaxLength int
}

var _ FacingClaimRule = (*FacingClaimCodeLengthRule)(nil)

func (f *FacingClaimCodeLengthRule) Check(item *FacingClaim) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FacingClaimValidator runs every rule of a facing claim.
type FacingClaimValidator struct {
	Rules []FacingClaimRule
}

func (f *FacingClaimValidator) Validate(item *FacingClaim) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingClaimValidator) RequireValid(item *FacingClaim) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingClaimValidator) ValidateAll(items []*FacingClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingClaimValidator() *FacingClaimValidator {
	return &FacingClaimValidator{
		Rules: []FacingClaimRule{
			&FacingClaimRequiredPromoCodeRule{Message: "facing claim needs this field"},
			&FacingClaimDescriptionLengthRule{MaxLength: 3600},
			&FacingClaimRequiredLabelRule{Message: "facing claim needs an entry"},
			&FacingClaimRequiredDescriptionRule{Message: "facing claim needs this field"},
			&FacingClaimCodePrefixRule{Prefix: "Q"},
			&FacingClaimCodeLengthRule{MaxLength: 3600},
		},
	}
}

func FacingClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func FacingClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeFacingClaimCode puts a facing claim code in its canonical FC- form.
func NormalizeFacingClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FC-") {
		return clean
	}
	return fmt.Sprintf("FC-%v", strings.ReplaceAll(clean, " ", "-"))
}
