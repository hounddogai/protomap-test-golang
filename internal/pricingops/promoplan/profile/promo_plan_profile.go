// Package profile holds the promo plan profile records of pricingops's promo plan work, and the rules,
// stores, and calculations around them.
package profile

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanProfileStatus where a promo plan profile is in its life cycle.
type PromoPlanProfileStatus string

const (
	PromoPlanProfileStatusCreated   PromoPlanProfileStatus = "created"
	PromoPlanProfileStatusValidated PromoPlanProfileStatus = "validated"
	PromoPlanProfileStatusPublished PromoPlanProfileStatus = "published"
	PromoPlanProfileStatusRetired   PromoPlanProfileStatus = "retired"
)

// PromoPlanProfile is a promo plan profile as the promo plan team keeps it.
type PromoPlanProfile struct {
	Code     string
	Name     string
	StoreID  string
	StartsAt int
	Phone    string
	Summary  string
	Timezone string
	Status   PromoPlanProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanProfile) IsTerminal() bool {
	switch p.Status {
	case PromoPlanProfileStatusRetired:
		return true
	}
	return false
}

func (p *PromoPlanProfile) CanMoveTo(next PromoPlanProfileStatus) bool {
	switch p.Status {
	case PromoPlanProfileStatusCreated:
		switch next {
		case PromoPlanProfileStatusRetired:
			return true
		}
		return false
	case PromoPlanProfileStatusValidated:
		return next == PromoPlanProfileStatusPublished
	case PromoPlanProfileStatusPublished:
		switch next {
		case PromoPlanProfileStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanProfile) MoveTo(next PromoPlanProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanProfile) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PromoPlanProfile) MeasuredValue() float64 {
	return float64(p.StartsAt)
}

func (p *PromoPlanProfile) Copy() *PromoPlanProfile {
	return &PromoPlanProfile{
		Code:     p.Code,
		Name:     p.Name,
		StoreID:  p.StoreID,
		StartsAt: p.StartsAt,
		Phone:    p.Phone,
		Summary:  p.Summary,
		Timezone: p.Timezone,
		Status:   p.Status,
	}
}

func (p *PromoPlanProfile) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPromoPlanProfile starts a promo plan profile in status created.
func NewPromoPlanProfile(code string, name string) *PromoPlanProfile {
	return &PromoPlanProfile{
		Code:     code,
		Name:     name,
		StoreID:  "",
		StartsAt: 0,
		Phone:    "",
		Summary:  "",
		Timezone: "",
		Status:   PromoPlanProfileStatusCreated,
	}
}

// PromoPlanProfileRule is a rule a promo plan profile must pass. Check returns its problems, or none.
type PromoPlanProfileRule interface {
	Check(item *PromoPlanProfile) []string
}

type PromoPlanProfileAllowedStoreIDRule struct {
	Allowed []string
}

var _ PromoPlanProfileRule = (*PromoPlanProfileAllowedStoreIDRule)(nil)

func (p *PromoPlanProfileAllowedStoreIDRule) Check(item *PromoPlanProfile) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is blocked", item.StoreID)}
	}
	return []string{}
}

type PromoPlanProfileCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanProfileRule = (*PromoPlanProfileCodeLengthRule)(nil)

func (p *PromoPlanProfileCodeLengthRule) Check(item *PromoPlanProfile) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanProfileRequiredNameRule struct {
	Message string
}

var _ PromoPlanProfileRule = (*PromoPlanProfileRequiredNameRule)(nil)

func (p *PromoPlanProfileRequiredNameRule) Check(item *PromoPlanProfile) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanProfileCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanProfileRule = (*PromoPlanProfileCodePrefixRule)(nil)

func (p *PromoPlanProfileCodePrefixRule) Check(item *PromoPlanProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PromoPlanProfileNameLengthRule struct {
	MaxLength int
}

var _ PromoPlanProfileRule = (*PromoPlanProfileNameLengthRule)(nil)

func (p *PromoPlanProfileNameLengthRule) Check(item *PromoPlanProfile) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanProfileValidator runs every rule of a promo plan profile.
type PromoPlanProfileValidator struct {
	Rules []PromoPlanProfileRule
}

func (p *PromoPlanProfileValidator) Validate(item *PromoPlanProfile) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanProfileValidator) RequireValid(item *PromoPlanProfile) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanProfileValidator) ValidateAll(items []*PromoPlanProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanProfileValidator() *PromoPlanProfileValidator {
	return &PromoPlanProfileValidator{
		Rules: []PromoPlanProfileRule{
			&PromoPlanProfileAllowedStoreIDRule{Allowed: []string{"manual", "rolling", "lenient"}},
			&PromoPlanProfileCodeLengthRule{MaxLength: 32},
			&PromoPlanProfileRequiredNameRule{Message: "promo plan profile needs this field"},
			&PromoPlanProfileCodePrefixRule{Prefix: "OPS"},
			&PromoPlanProfileNameLengthRule{MaxLength: 1000},
		},
	}
}

// PromoPlanProfileView how screens and exports show a promo plan profile.
type PromoPlanProfileView struct {
	Code         string
	NameText     string
	StoreIDText  string
	StartsAtText string
	Phone        string
	Summary      string
	TimezoneText string
	StatusLabel  string
}

func ToPromoPlanProfileView(item *PromoPlanProfile) *PromoPlanProfileView {
	return &PromoPlanProfileView{
		Code:         text.Truncate(item.Code, 80),
		NameText:     item.Name,
		StoreIDText:  text.Truncate(item.StoreID, 64),
		StartsAtText: strconv.Itoa(item.StartsAt),
		Phone:        item.Phone,
		Summary:      item.Summary,
		TimezoneText: item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanProfileViews(items []*PromoPlanProfile) []*PromoPlanProfileView {
	views := []*PromoPlanProfileView{}
	for _, item := range items {
		views = append(views, ToPromoPlanProfileView(item))
	}
	return views
}

func SumPromoPlanProfileView(view *PromoPlanProfileView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedStartsAt), nil
}

// ProbePromoPlanProfile runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanProfile() int {
	policy := retry.DefaultPolicy("promo-plan-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PromoPlanProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
