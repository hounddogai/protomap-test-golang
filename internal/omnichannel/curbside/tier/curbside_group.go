package tier

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideGroupStatus where a curbside group is in its life cycle.
type CurbsideGroupStatus string

const (
	CurbsideGroupStatusDraft     CurbsideGroupStatus = "draft"
	CurbsideGroupStatusPending   CurbsideGroupStatus = "pending"
	CurbsideGroupStatusActive    CurbsideGroupStatus = "active"
	CurbsideGroupStatusSuspended CurbsideGroupStatus = "suspended"
	CurbsideGroupStatusClosed    CurbsideGroupStatus = "closed"
)

// CurbsideGroup is one curbside group, with what the planners need to act on it.
type CurbsideGroup struct {
	Code         string
	Title        string
	VendorID     string
	PromoCode    string
	Minimum      float64
	Quantity     int
	Notes        string
	LeadTimeDays int
	Archived     bool
	Description  string
	Status       CurbsideGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideGroup) IsTerminal() bool {
	switch c.Status {
	case CurbsideGroupStatusClosed:
		return true
	}
	return false
}

func (c *CurbsideGroup) CanMoveTo(next CurbsideGroupStatus) bool {
	switch c.Status {
	case CurbsideGroupStatusDraft:
		return next == CurbsideGroupStatusPending
	case CurbsideGroupStatusPending:
		return next == CurbsideGroupStatusActive
	case CurbsideGroupStatusActive:
		return next == CurbsideGroupStatusSuspended || next == CurbsideGroupStatusClosed
	case CurbsideGroupStatusSuspended:
		switch next {
		case CurbsideGroupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideGroup) MoveTo(next CurbsideGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideGroup) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CurbsideGroup) NetValue() float64 {
	return math.Round(float64(c.Quantity)*float64(c.LeadTimeDays)*100) / 100
}

func (c *CurbsideGroup) Copy() *CurbsideGroup {
	return &CurbsideGroup{
		Code:         c.Code,
		Title:        c.Title,
		VendorID:     c.VendorID,
		PromoCode:    c.PromoCode,
		Minimum:      c.Minimum,
		Quantity:     c.Quantity,
		Notes:        c.Notes,
		LeadTimeDays: c.LeadTimeDays,
		Archived:     c.Archived,
		Description:  c.Description,
		Status:       c.Status,
	}
}

func (c *CurbsideGroup) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCurbsideGroup starts a curbside group in status draft.
func NewCurbsideGroup(code string, title string) *CurbsideGroup {
	return &CurbsideGroup{
		Code:         code,
		Title:        title,
		VendorID:     "",
		PromoCode:    "",
		Minimum:      0.0,
		Quantity:     0,
		Notes:        "",
		LeadTimeDays: 0,
		Archived:     false,
		Description:  "",
		Status:       CurbsideGroupStatusDraft,
	}
}

// CurbsideGroupRule is a rule a curbside group must pass. Check returns its problems, or none.
type CurbsideGroupRule interface {
	Check(item *CurbsideGroup) []string
}

type CurbsideGroupArchivedGuardRule struct {
	Limit float64
}

var _ CurbsideGroupRule = (*CurbsideGroupArchivedGuardRule)(nil)

func (c *CurbsideGroupArchivedGuardRule) Check(item *CurbsideGroup) []string {
	if item.Archived && item.Minimum > c.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while archived", item.Minimum, c.Limit)}
	}
	return []string{}
}

type CurbsideGroupCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideGroupRule = (*CurbsideGroupCodeLengthRule)(nil)

func (c *CurbsideGroupCodeLengthRule) Check(item *CurbsideGroup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideGroupPromoCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideGroupRule = (*CurbsideGroupPromoCodeLengthRule)(nil)

func (c *CurbsideGroupPromoCodeLengthRule) Check(item *CurbsideGroup) []string {
	size := len(item.PromoCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideGroupMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideGroupRule = (*CurbsideGroupMinimumRangeRule)(nil)

func (c *CurbsideGroupMinimumRangeRule) Check(item *CurbsideGroup) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideGroupRequiredVendorIDRule struct {
	Message string
}

var _ CurbsideGroupRule = (*CurbsideGroupRequiredVendorIDRule)(nil)

func (c *CurbsideGroupRequiredVendorIDRule) Check(item *CurbsideGroup) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CurbsideGroupValidator runs every rule of a curbside group.
type CurbsideGroupValidator struct {
	Rules []CurbsideGroupRule
}

func (c *CurbsideGroupValidator) Validate(item *CurbsideGroup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CurbsideGroupValidator) RequireValid(item *CurbsideGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideGroupValidator) ValidateAll(items []*CurbsideGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideGroupValidator() *CurbsideGroupValidator {
	return &CurbsideGroupValidator{
		Rules: []CurbsideGroupRule{
			&CurbsideGroupArchivedGuardRule{Limit: 8.7},
			&CurbsideGroupCodeLengthRule{MaxLength: 32},
			&CurbsideGroupPromoCodeLengthRule{MaxLength: 120},
			&CurbsideGroupMinimumRangeRule{Min: 9.2, Max: 4059.3},
			&CurbsideGroupRequiredVendorIDRule{Message: "curbside group needs this field"},
		},
	}
}

// CurbsideGroupView how screens and exports show a curbside group.
type CurbsideGroupView struct {
	CodeText     string
	Title        string
	VendorIDText string
	PromoCode    string
	MinimumText  string
	Quantity     string
	Notes        string
	LeadTimeDays string
	ArchivedText string
	Description  string
	StatusLabel  string
}

func ToCurbsideGroupView(item *CurbsideGroup) *CurbsideGroupView {
	return &CurbsideGroupView{
		CodeText:     text.Truncate(item.Code, 120),
		Title:        item.Title,
		VendorIDText: text.Truncate(item.VendorID, 80),
		PromoCode:    item.PromoCode,
		MinimumText:  strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Quantity:     strconv.Itoa(item.Quantity),
		Notes:        item.Notes,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Description:  item.Description,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideGroupViews(items []*CurbsideGroup) []*CurbsideGroupView {
	views := []*CurbsideGroupView{}
	for _, item := range items {
		views = append(views, ToCurbsideGroupView(item))
	}
	return views
}

func SumCurbsideGroupView(view *CurbsideGroupView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedMinimum + float64(parsedQuantity) + float64(parsedLeadTimeDays), nil
}

// CurbsideGroupBudgetFit counts how many amounts fit in a budget of 53446.0, in order.
func CurbsideGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 53446.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CurbsideGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func CurbsideGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
