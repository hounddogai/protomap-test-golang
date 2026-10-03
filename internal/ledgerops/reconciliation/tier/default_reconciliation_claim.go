package tier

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

// DefaultReconciliationClaimStatus where a default reconciliation claim is in its life cycle.
type DefaultReconciliationClaimStatus string

const (
	DefaultReconciliationClaimStatusIdle     DefaultReconciliationClaimStatus = "idle"
	DefaultReconciliationClaimStatusWarming  DefaultReconciliationClaimStatus = "warming"
	DefaultReconciliationClaimStatusReady    DefaultReconciliationClaimStatus = "ready"
	DefaultReconciliationClaimStatusDraining DefaultReconciliationClaimStatus = "draining"
	DefaultReconciliationClaimStatusStopped  DefaultReconciliationClaimStatus = "stopped"
)

// DefaultReconciliationClaim is a default reconciliation claim as the reconciliation team keeps it.
type DefaultReconciliationClaim struct {
	Code         string
	Label        string
	ContactEmail string
	UpdatedAt    int
	Active       bool
	Limit        int
	PromoCode    string
	Country      string
	Status       DefaultReconciliationClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultReconciliationClaim) IsTerminal() bool {
	switch d.Status {
	case DefaultReconciliationClaimStatusStopped:
		return true
	}
	return false
}

func (d *DefaultReconciliationClaim) CanMoveTo(next DefaultReconciliationClaimStatus) bool {
	switch d.Status {
	case DefaultReconciliationClaimStatusIdle:
		return next == DefaultReconciliationClaimStatusStopped
	case DefaultReconciliationClaimStatusWarming:
		return next == DefaultReconciliationClaimStatusReady || next == DefaultReconciliationClaimStatusStopped
	case DefaultReconciliationClaimStatusReady:
		return next == DefaultReconciliationClaimStatusDraining || next == DefaultReconciliationClaimStatusStopped
	case DefaultReconciliationClaimStatusDraining:
		switch next {
		case DefaultReconciliationClaimStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultReconciliationClaim) MoveTo(next DefaultReconciliationClaimStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default reconciliation claim %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultReconciliationClaim) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default reconciliation claim", d.Code)
}

func (d *DefaultReconciliationClaim) ProjectedTotal() float64 {
	return math.Round((float64(d.UpdatedAt)-float64(d.Limit))*100) / 100
}

func (d *DefaultReconciliationClaim) Copy() *DefaultReconciliationClaim {
	return &DefaultReconciliationClaim{
		Code:         d.Code,
		Label:        d.Label,
		ContactEmail: d.ContactEmail,
		UpdatedAt:    d.UpdatedAt,
		Active:       d.Active,
		Limit:        d.Limit,
		PromoCode:    d.PromoCode,
		Country:      d.Country,
		Status:       d.Status,
	}
}

func (d *DefaultReconciliationClaim) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDefaultReconciliationClaim starts a default reconciliation claim in status idle.
func NewDefaultReconciliationClaim(code string, label string) *DefaultReconciliationClaim {
	return &DefaultReconciliationClaim{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		UpdatedAt:    0,
		Active:       false,
		Limit:        0,
		PromoCode:    "",
		Country:      "",
		Status:       DefaultReconciliationClaimStatusIdle,
	}
}

// DefaultReconciliationClaimRule is a rule a default reconciliation claim must pass. Check returns its
// problems, or none.
type DefaultReconciliationClaimRule interface {
	Check(item *DefaultReconciliationClaim) []string
}

type DefaultReconciliationClaimContactEmailLengthRule struct {
	MaxLength int
}

var _ DefaultReconciliationClaimRule = (*DefaultReconciliationClaimContactEmailLengthRule)(nil)

func (d *DefaultReconciliationClaimContactEmailLengthRule) Check(item *DefaultReconciliationClaim) []string {
	size := len(item.ContactEmail)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultReconciliationClaimRequiredCodeRule struct {
	Message string
}

var _ DefaultReconciliationClaimRule = (*DefaultReconciliationClaimRequiredCodeRule)(nil)

func (d *DefaultReconciliationClaimRequiredCodeRule) Check(item *DefaultReconciliationClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultReconciliationClaimLabelLengthRule struct {
	MaxLength int
}

var _ DefaultReconciliationClaimRule = (*DefaultReconciliationClaimLabelLengthRule)(nil)

func (d *DefaultReconciliationClaimLabelLengthRule) Check(item *DefaultReconciliationClaim) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultReconciliationClaimActiveGuardRule struct {
	Limit int
}

var _ DefaultReconciliationClaimRule = (*DefaultReconciliationClaimActiveGuardRule)(nil)

func (d *DefaultReconciliationClaimActiveGuardRule) Check(item *DefaultReconciliationClaim) []string {
	if item.Active && item.UpdatedAt > d.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while active", item.UpdatedAt, d.Limit)}
	}
	return []string{}
}

type DefaultReconciliationClaimCodePrefixRule struct {
	Prefix string
}

var _ DefaultReconciliationClaimRule = (*DefaultReconciliationClaimCodePrefixRule)(nil)

func (d *DefaultReconciliationClaimCodePrefixRule) Check(item *DefaultReconciliationClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultReconciliationClaimAllowedCodeRule struct {
	Allowed []string
}

var _ DefaultReconciliationClaimRule = (*DefaultReconciliationClaimAllowedCodeRule)(nil)

func (d *DefaultReconciliationClaimAllowedCodeRule) Check(item *DefaultReconciliationClaim) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

// DefaultReconciliationClaimValidatorExtra runs every rule of a default reconciliation claim.
type DefaultReconciliationClaimValidatorExtra struct {
	Rules []DefaultReconciliationClaimRule
}

func (d *DefaultReconciliationClaimValidatorExtra) Validate(item *DefaultReconciliationClaim) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultReconciliationClaimValidatorExtra) RequireValid(item *DefaultReconciliationClaim) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultReconciliationClaimValidatorExtra) ValidateAll(items []*DefaultReconciliationClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultReconciliationClaimValidator() *DefaultReconciliationClaimValidatorExtra {
	return &DefaultReconciliationClaimValidatorExtra{
		Rules: []DefaultReconciliationClaimRule{
			&DefaultReconciliationClaimContactEmailLengthRule{MaxLength: 120},
			&DefaultReconciliationClaimRequiredCodeRule{
				Message: "default reconciliation claim needs this field",
			},
			&DefaultReconciliationClaimLabelLengthRule{MaxLength: 80},
			&DefaultReconciliationClaimActiveGuardRule{Limit: 120},
			&DefaultReconciliationClaimCodePrefixRule{Prefix: "Q"},
			&DefaultReconciliationClaimAllowedCodeRule{Allowed: []string{"weighted"}},
		},
	}
}

// DefaultReconciliationClaimReport totals of default reconciliation claims by country.
type DefaultReconciliationClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultReconciliationClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultReconciliationClaimReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultReconciliationClaimReport(title string, items []*DefaultReconciliationClaim, clockValue clock.Clock) *DefaultReconciliationClaimReport {
	groups := collections.GroupBy(items, func(entry *DefaultReconciliationClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultReconciliationClaim) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultReconciliationClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultReconciliationClaimBudgetFit counts how many amounts fit in a budget of 68842.0, in order.
func DefaultReconciliationClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68842.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDefaultReconciliationClaimCode puts a default reconciliation claim code in its canonical DRC-
// form.
func NormalizeDefaultReconciliationClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DRC-") {
		return clean
	}
	return fmt.Sprintf("DRC-%v", strings.ReplaceAll(clean, " ", "-"))
}
