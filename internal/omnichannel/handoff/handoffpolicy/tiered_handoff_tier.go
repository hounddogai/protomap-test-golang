package handoffpolicy

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredHandoffTierStatus where a tiered handoff tier is in its life cycle.
type TieredHandoffTierStatus string

const (
	TieredHandoffTierStatusOpen     TieredHandoffTierStatus = "open"
	TieredHandoffTierStatusInReview TieredHandoffTierStatus = "in_review"
	TieredHandoffTierStatusResolved TieredHandoffTierStatus = "resolved"
	TieredHandoffTierStatusReopened TieredHandoffTierStatus = "reopened"
	TieredHandoffTierStatusArchived TieredHandoffTierStatus = "archived"
)

// TieredHandoffTier is a tiered handoff tier. Its code is unique within a tenant.
type TieredHandoffTier struct {
	Code     string
	Label    string
	Amount   float64
	Reviewer string
	VendorID string
	Status   TieredHandoffTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tht *TieredHandoffTier) IsTerminal() bool {
	switch tht.Status {
	case TieredHandoffTierStatusArchived:
		return true
	}
	return false
}

func (tht *TieredHandoffTier) CanMoveTo(next TieredHandoffTierStatus) bool {
	switch tht.Status {
	case TieredHandoffTierStatusOpen:
		return next == TieredHandoffTierStatusReopened
	case TieredHandoffTierStatusInReview:
		switch next {
		case TieredHandoffTierStatusResolved:
			return true
		}
		return false
	case TieredHandoffTierStatusResolved:
		switch next {
		case TieredHandoffTierStatusArchived:
			return true
		}
		return false
	case TieredHandoffTierStatusReopened:
		switch next {
		case TieredHandoffTierStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (tht *TieredHandoffTier) MoveTo(next TieredHandoffTierStatus) error {
	if !tht.CanMoveTo(next) {
		return fmt.Errorf("tiered handoff tier %v cannot move from %v to %v", tht.Code, tht.Status, next)
	}
	tht.Status = next
	return nil
}

func (tht *TieredHandoffTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "tiered handoff tier", tht.Code)
}

func (tht *TieredHandoffTier) MeasuredValue() float64 {
	return tht.Amount
}

func (tht *TieredHandoffTier) Copy() *TieredHandoffTier {
	return &TieredHandoffTier{
		Code:     tht.Code,
		Label:    tht.Label,
		Amount:   tht.Amount,
		Reviewer: tht.Reviewer,
		VendorID: tht.VendorID,
		Status:   tht.Status,
	}
}

func (tht *TieredHandoffTier) GroupKey() string {
	return text.Normalize(tht.Label)
}

// NewTieredHandoffTier starts a tiered handoff tier in status open.
func NewTieredHandoffTier(code string, label string) *TieredHandoffTier {
	return &TieredHandoffTier{
		Code:     code,
		Label:    label,
		Amount:   0.0,
		Reviewer: "",
		VendorID: "",
		Status:   TieredHandoffTierStatusOpen,
	}
}

// TieredHandoffTierRule is a rule a tiered handoff tier must pass. Check returns its problems, or none.
type TieredHandoffTierRule interface {
	Check(item *TieredHandoffTier) []string
}

type TieredHandoffTierRequiredVendorIDRule struct {
	Message string
}

var _ TieredHandoffTierRule = (*TieredHandoffTierRequiredVendorIDRule)(nil)

func (thtrvir *TieredHandoffTierRequiredVendorIDRule) Check(item *TieredHandoffTier) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{thtrvir.Message}
	}
	return []string{}
}

type TieredHandoffTierRequiredCodeRule struct {
	Message string
}

var _ TieredHandoffTierRule = (*TieredHandoffTierRequiredCodeRule)(nil)

func (thtrcr *TieredHandoffTierRequiredCodeRule) Check(item *TieredHandoffTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{thtrcr.Message}
	}
	return []string{}
}

type TieredHandoffTierCodeLengthRule struct {
	MaxLength int
}

var _ TieredHandoffTierRule = (*TieredHandoffTierCodeLengthRule)(nil)

func (thtclr *TieredHandoffTierCodeLengthRule) Check(item *TieredHandoffTier) []string {
	size := len(item.Code)
	if size > thtclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, thtclr.MaxLength)}
	}
	return []string{}
}

type TieredHandoffTierReviewerLengthRule struct {
	MaxLength int
}

var _ TieredHandoffTierRule = (*TieredHandoffTierReviewerLengthRule)(nil)

func (thtrlr *TieredHandoffTierReviewerLengthRule) Check(item *TieredHandoffTier) []string {
	size := len(item.Reviewer)
	if size > thtrlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, thtrlr.MaxLength)}
	}
	return []string{}
}

type TieredHandoffTierRequiredReviewerRule struct {
	Message string
}

var _ TieredHandoffTierRule = (*TieredHandoffTierRequiredReviewerRule)(nil)

func (thtrrr *TieredHandoffTierRequiredReviewerRule) Check(item *TieredHandoffTier) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{thtrrr.Message}
	}
	return []string{}
}

type TieredHandoffTierVendorIDLengthRule struct {
	MaxLength int
}

var _ TieredHandoffTierRule = (*TieredHandoffTierVendorIDLengthRule)(nil)

func (thtvilr *TieredHandoffTierVendorIDLengthRule) Check(item *TieredHandoffTier) []string {
	size := len(item.VendorID)
	if size > thtvilr.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, thtvilr.MaxLength)}
	}
	return []string{}
}

// TieredHandoffTierValidator runs every rule of a tiered handoff tier.
type TieredHandoffTierValidator struct {
	Rules []TieredHandoffTierRule
}

func (thtv *TieredHandoffTierValidator) Validate(item *TieredHandoffTier) []string {
	problems := []string{}
	for _, rule := range thtv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (thtv *TieredHandoffTierValidator) RequireValid(item *TieredHandoffTier) error {
	problems := thtv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (thtv *TieredHandoffTierValidator) ValidateAll(items []*TieredHandoffTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := thtv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredHandoffTierValidator() *TieredHandoffTierValidator {
	return &TieredHandoffTierValidator{
		Rules: []TieredHandoffTierRule{
			&TieredHandoffTierRequiredVendorIDRule{Message: "tiered handoff tier needs a value"},
			&TieredHandoffTierRequiredCodeRule{Message: "tiered handoff tier needs this field"},
			&TieredHandoffTierCodeLengthRule{MaxLength: 80},
			&TieredHandoffTierReviewerLengthRule{MaxLength: 86400},
			&TieredHandoffTierRequiredReviewerRule{Message: "tiered handoff tier needs this field"},
			&TieredHandoffTierVendorIDLengthRule{MaxLength: 86400},
		},
	}
}

// TieredHandoffTierView how screens and exports show a tiered handoff tier.
type TieredHandoffTierView struct {
	Code         string
	Label        string
	Amount       string
	ReviewerText string
	VendorIDText string
	StatusLabel  string
}

func ToTieredHandoffTierView(item *TieredHandoffTier) *TieredHandoffTierView {
	return &TieredHandoffTierView{
		Code:         text.Truncate(item.Code, 80),
		Label:        item.Label,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ReviewerText: item.Reviewer,
		VendorIDText: item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTieredHandoffTierViews(items []*TieredHandoffTier) []*TieredHandoffTierView {
	views := []*TieredHandoffTierView{}
	for _, item := range items {
		views = append(views, ToTieredHandoffTierView(item))
	}
	return views
}

func SumTieredHandoffTierView(view *TieredHandoffTierView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// TieredHandoffTierBudgetFit counts how many amounts fit in a budget of 92950.0, in order.
func TieredHandoffTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92950.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeTieredHandoffTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TieredHandoffTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
