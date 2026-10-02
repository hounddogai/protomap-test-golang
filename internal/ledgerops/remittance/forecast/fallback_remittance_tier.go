package forecast

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackRemittanceTierStatus where a fallback remittance tier is in its life cycle.
type FallbackRemittanceTierStatus string

const (
	FallbackRemittanceTierStatusProposed  FallbackRemittanceTierStatus = "proposed"
	FallbackRemittanceTierStatusApproved  FallbackRemittanceTierStatus = "approved"
	FallbackRemittanceTierStatusRejected  FallbackRemittanceTierStatus = "rejected"
	FallbackRemittanceTierStatusWithdrawn FallbackRemittanceTierStatus = "withdrawn"
)

// FallbackRemittanceTier is a fallback remittance tier. Its code is unique within a tenant.
type FallbackRemittanceTier struct {
	Code         string
	Name         string
	Pinned       bool
	Title        string
	OwnerID      string
	SKU          string
	ContactEmail string
	Threshold    float64
	Locale       string
	ExternalRef  string
	Maximum      float64
	Status       FallbackRemittanceTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackRemittanceTier) IsTerminal() bool {
	switch f.Status {
	case FallbackRemittanceTierStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackRemittanceTier) CanMoveTo(next FallbackRemittanceTierStatus) bool {
	switch f.Status {
	case FallbackRemittanceTierStatusProposed:
		switch next {
		case FallbackRemittanceTierStatusApproved, FallbackRemittanceTierStatusRejected:
			return true
		}
		return false
	case FallbackRemittanceTierStatusApproved:
		return next == FallbackRemittanceTierStatusWithdrawn
	case FallbackRemittanceTierStatusRejected:
		switch next {
		case FallbackRemittanceTierStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackRemittanceTier) MoveTo(next FallbackRemittanceTierStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback remittance tier %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackRemittanceTier) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FallbackRemittanceTier) EffectiveVolume() float64 {
	return math.Round((f.Threshold-f.Maximum)*100) / 100
}

func (f *FallbackRemittanceTier) Copy() *FallbackRemittanceTier {
	return &FallbackRemittanceTier{
		Code:         f.Code,
		Name:         f.Name,
		Pinned:       f.Pinned,
		Title:        f.Title,
		OwnerID:      f.OwnerID,
		SKU:          f.SKU,
		ContactEmail: f.ContactEmail,
		Threshold:    f.Threshold,
		Locale:       f.Locale,
		ExternalRef:  f.ExternalRef,
		Maximum:      f.Maximum,
		Status:       f.Status,
	}
}

func (f *FallbackRemittanceTier) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFallbackRemittanceTier starts a fallback remittance tier in status proposed.
func NewFallbackRemittanceTier(code string, name string) *FallbackRemittanceTier {
	return &FallbackRemittanceTier{
		Code:         code,
		Name:         name,
		Pinned:       false,
		Title:        "",
		OwnerID:      "",
		SKU:          "",
		ContactEmail: "",
		Threshold:    0.0,
		Locale:       "",
		ExternalRef:  "",
		Maximum:      0.0,
		Status:       FallbackRemittanceTierStatusProposed,
	}
}

// FallbackRemittanceTierRule is a rule a fallback remittance tier must pass. Check returns its problems, or
// none.
type FallbackRemittanceTierRule interface {
	Check(item *FallbackRemittanceTier) []string
}

type FallbackRemittanceTierAllowedNameRule struct {
	Allowed []string
}

var _ FallbackRemittanceTierRule = (*FallbackRemittanceTierAllowedNameRule)(nil)

func (f *FallbackRemittanceTierAllowedNameRule) Check(item *FallbackRemittanceTier) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type FallbackRemittanceTierRequiredCodeRule struct {
	Message string
}

var _ FallbackRemittanceTierRule = (*FallbackRemittanceTierRequiredCodeRule)(nil)

func (f *FallbackRemittanceTierRequiredCodeRule) Check(item *FallbackRemittanceTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackRemittanceTierTitleLengthRule struct {
	MaxLength int
}

var _ FallbackRemittanceTierRule = (*FallbackRemittanceTierTitleLengthRule)(nil)

func (f *FallbackRemittanceTierTitleLengthRule) Check(item *FallbackRemittanceTier) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackRemittanceTierCodePrefixRule struct {
	Prefix string
}

var _ FallbackRemittanceTierRule = (*FallbackRemittanceTierCodePrefixRule)(nil)

func (f *FallbackRemittanceTierCodePrefixRule) Check(item *FallbackRemittanceTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FallbackRemittanceTierValidator runs every rule of a fallback remittance tier.
type FallbackRemittanceTierValidator struct {
	Rules []FallbackRemittanceTierRule
}

func (f *FallbackRemittanceTierValidator) Validate(item *FallbackRemittanceTier) []string {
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

func (f *FallbackRemittanceTierValidator) RequireValid(item *FallbackRemittanceTier) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackRemittanceTierValidator) ValidateAll(items []*FallbackRemittanceTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackRemittanceTierValidator() *FallbackRemittanceTierValidator {
	return &FallbackRemittanceTierValidator{
		Rules: []FallbackRemittanceTierRule{
			&FallbackRemittanceTierAllowedNameRule{Allowed: []string{}},
			&FallbackRemittanceTierRequiredCodeRule{Message: "fallback remittance tier needs a value"},
			&FallbackRemittanceTierTitleLengthRule{MaxLength: 64},
			&FallbackRemittanceTierCodePrefixRule{Prefix: "REF"},
		},
	}
}

func MergeFallbackRemittanceTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FallbackRemittanceTierBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func FallbackRemittanceTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
