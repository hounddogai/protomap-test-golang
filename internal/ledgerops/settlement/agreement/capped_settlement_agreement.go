// Package agreement holds the capped settlement agreement records of ledgerops's settlement work, and the
// rules, stores, and calculations around them.
package agreement

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedSettlementAgreementStatus where a capped settlement agreement is in its life cycle.
type CappedSettlementAgreementStatus string

const (
	CappedSettlementAgreementStatusDraft     CappedSettlementAgreementStatus = "draft"
	CappedSettlementAgreementStatusPending   CappedSettlementAgreementStatus = "pending"
	CappedSettlementAgreementStatusActive    CappedSettlementAgreementStatus = "active"
	CappedSettlementAgreementStatusSuspended CappedSettlementAgreementStatus = "suspended"
	CappedSettlementAgreementStatusClosed    CappedSettlementAgreementStatus = "closed"
)

// CappedSettlementAgreement is one capped settlement agreement, with what the planners need to act on it.
type CappedSettlementAgreement struct {
	Code            string
	Label           string
	Threshold       float64
	ExternalRef     string
	Country         string
	OwnerID         string
	Notes           string
	Name            string
	DurationMinutes int
	ReorderPoint    int
	Brand           string
	Status          CappedSettlementAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedSettlementAgreement) IsTerminal() bool {
	switch c.Status {
	case CappedSettlementAgreementStatusClosed:
		return true
	}
	return false
}

func (c *CappedSettlementAgreement) CanMoveTo(next CappedSettlementAgreementStatus) bool {
	switch c.Status {
	case CappedSettlementAgreementStatusDraft:
		return next == CappedSettlementAgreementStatusPending
	case CappedSettlementAgreementStatusPending:
		return next == CappedSettlementAgreementStatusActive
	case CappedSettlementAgreementStatusActive:
		switch next {
		case CappedSettlementAgreementStatusSuspended, CappedSettlementAgreementStatusClosed:
			return true
		}
		return false
	case CappedSettlementAgreementStatusSuspended:
		switch next {
		case CappedSettlementAgreementStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedSettlementAgreement) MoveTo(next CappedSettlementAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped settlement agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedSettlementAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CappedSettlementAgreement) NetLoad() float64 {
	return math.Round(float64(c.ReorderPoint)*float64(c.DurationMinutes)*100) / 100
}

func (c *CappedSettlementAgreement) Copy() *CappedSettlementAgreement {
	return &CappedSettlementAgreement{
		Code:            c.Code,
		Label:           c.Label,
		Threshold:       c.Threshold,
		ExternalRef:     c.ExternalRef,
		Country:         c.Country,
		OwnerID:         c.OwnerID,
		Notes:           c.Notes,
		Name:            c.Name,
		DurationMinutes: c.DurationMinutes,
		ReorderPoint:    c.ReorderPoint,
		Brand:           c.Brand,
		Status:          c.Status,
	}
}

func (c *CappedSettlementAgreement) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCappedSettlementAgreement starts a capped settlement agreement in status draft.
func NewCappedSettlementAgreement(code string, label string) *CappedSettlementAgreement {
	return &CappedSettlementAgreement{
		Code:            code,
		Label:           label,
		Threshold:       0.0,
		ExternalRef:     "",
		Country:         "",
		OwnerID:         "",
		Notes:           "",
		Name:            "",
		DurationMinutes: 0,
		ReorderPoint:    0,
		Brand:           "",
		Status:          CappedSettlementAgreementStatusDraft,
	}
}

// CappedSettlementAgreementRule is a rule a capped settlement agreement must pass. Check returns its
// problems, or none.
type CappedSettlementAgreementRule interface {
	Check(item *CappedSettlementAgreement) []string
}

type CappedSettlementAgreementReorderPointRangeRule struct {
	Min int
	Max int
}

var _ CappedSettlementAgreementRule = (*CappedSettlementAgreementReorderPointRangeRule)(nil)

func (c *CappedSettlementAgreementReorderPointRangeRule) Check(item *CappedSettlementAgreement) []string {
	value := item.ReorderPoint
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedSettlementAgreementLabelLengthRule struct {
	MaxLength int
}

var _ CappedSettlementAgreementRule = (*CappedSettlementAgreementLabelLengthRule)(nil)

func (c *CappedSettlementAgreementLabelLengthRule) Check(item *CappedSettlementAgreement) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedSettlementAgreementAllowedCountryRule struct {
	Allowed []string
}

var _ CappedSettlementAgreementRule = (*CappedSettlementAgreementAllowedCountryRule)(nil)

func (c *CappedSettlementAgreementAllowedCountryRule) Check(item *CappedSettlementAgreement) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is missing", item.Country)}
	}
	return []string{}
}

// CappedSettlementAgreementValidator runs every rule of a capped settlement agreement.
type CappedSettlementAgreementValidator struct {
	Rules []CappedSettlementAgreementRule
}

func (c *CappedSettlementAgreementValidator) Validate(item *CappedSettlementAgreement) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedSettlementAgreementValidator) RequireValid(item *CappedSettlementAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedSettlementAgreementValidator) ValidateAll(items []*CappedSettlementAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedSettlementAgreementValidator() *CappedSettlementAgreementValidator {
	return &CappedSettlementAgreementValidator{
		Rules: []CappedSettlementAgreementRule{
			&CappedSettlementAgreementReorderPointRangeRule{Min: 16, Max: 1000},
			&CappedSettlementAgreementLabelLengthRule{MaxLength: 86400},
			&CappedSettlementAgreementAllowedCountryRule{Allowed: []string{"weighted", "manual", "tiered"}},
		},
	}
}

// CappedSettlementAgreementView how screens and exports show a capped settlement agreement.
type CappedSettlementAgreementView struct {
	Code            string
	Label           string
	Threshold       string
	ExternalRef     string
	Country         string
	OwnerIDText     string
	Notes           string
	Name            string
	DurationMinutes string
	ReorderPoint    string
	Brand           string
	StatusLabel     string
}

func ToCappedSettlementAgreementView(item *CappedSettlementAgreement) *CappedSettlementAgreementView {
	return &CappedSettlementAgreementView{
		Code:            item.Code,
		Label:           text.Truncate(item.Label, 80),
		Threshold:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ExternalRef:     item.ExternalRef,
		Country:         text.Truncate(item.Country, 80),
		OwnerIDText:     item.OwnerID,
		Notes:           item.Notes,
		Name:            item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		ReorderPoint:    strconv.Itoa(item.ReorderPoint),
		Brand:           item.Brand,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCappedSettlementAgreementViews(items []*CappedSettlementAgreement) []*CappedSettlementAgreementView {
	views := []*CappedSettlementAgreementView{}
	for _, item := range items {
		views = append(views, ToCappedSettlementAgreementView(item))
	}
	return views
}

func SumCappedSettlementAgreementView(view *CappedSettlementAgreementView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedThreshold + float64(parsedDurationMinutes) + float64(parsedReorderPoint), nil
}

// NormalizeCappedSettlementAgreementCode puts a capped settlement agreement code in its canonical CSA- form.
func NormalizeCappedSettlementAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CSA-") {
		return clean
	}
	return fmt.Sprintf("CSA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeCappedSettlementAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CappedSettlementAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func CappedSettlementAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
