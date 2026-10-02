// Package summary holds the clearance summary records of pricingops's clearance work, and the rules, stores,
// and calculations around them.
package summary

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceSummaryStatus where a clearance summary is in its life cycle.
type ClearanceSummaryStatus string

const (
	ClearanceSummaryStatusDraft     ClearanceSummaryStatus = "draft"
	ClearanceSummaryStatusPending   ClearanceSummaryStatus = "pending"
	ClearanceSummaryStatusActive    ClearanceSummaryStatus = "active"
	ClearanceSummaryStatusSuspended ClearanceSummaryStatus = "suspended"
	ClearanceSummaryStatusClosed    ClearanceSummaryStatus = "closed"
)

// ClearanceSummary is a clearance summary as the clearance team keeps it.
type ClearanceSummary struct {
	Code      string
	Title     string
	Unit      string
	ShelfCode string
	Ceiling   float64
	Country   string
	Status    ClearanceSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceSummary) IsTerminal() bool {
	switch c.Status {
	case ClearanceSummaryStatusClosed:
		return true
	}
	return false
}

func (c *ClearanceSummary) CanMoveTo(next ClearanceSummaryStatus) bool {
	switch c.Status {
	case ClearanceSummaryStatusDraft:
		return next == ClearanceSummaryStatusPending
	case ClearanceSummaryStatusPending:
		return next == ClearanceSummaryStatusActive
	case ClearanceSummaryStatusActive:
		return next == ClearanceSummaryStatusClosed
	case ClearanceSummaryStatusSuspended:
		switch next {
		case ClearanceSummaryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceSummary) MoveTo(next ClearanceSummaryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance summary %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceSummary) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *ClearanceSummary) MeasuredValue() float64 {
	return c.Ceiling
}

func (c *ClearanceSummary) Copy() *ClearanceSummary {
	return &ClearanceSummary{
		Code:      c.Code,
		Title:     c.Title,
		Unit:      c.Unit,
		ShelfCode: c.ShelfCode,
		Ceiling:   c.Ceiling,
		Country:   c.Country,
		Status:    c.Status,
	}
}

func (c *ClearanceSummary) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewClearanceSummary starts a clearance summary in status draft.
func NewClearanceSummary(code string, title string) *ClearanceSummary {
	return &ClearanceSummary{
		Code:      code,
		Title:     title,
		Unit:      "",
		ShelfCode: "",
		Ceiling:   0.0,
		Country:   "",
		Status:    ClearanceSummaryStatusDraft,
	}
}

// ClearanceSummaryRule is a rule a clearance summary must pass. Check returns its problems, or none.
type ClearanceSummaryRule interface {
	Check(item *ClearanceSummary) []string
}

type ClearanceSummaryCodePrefixRule struct {
	Prefix string
}

var _ ClearanceSummaryRule = (*ClearanceSummaryCodePrefixRule)(nil)

func (c *ClearanceSummaryCodePrefixRule) Check(item *ClearanceSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClearanceSummaryAllowedTitleRule struct {
	Allowed []string
}

var _ ClearanceSummaryRule = (*ClearanceSummaryAllowedTitleRule)(nil)

func (c *ClearanceSummaryAllowedTitleRule) Check(item *ClearanceSummary) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is expired", item.Title)}
	}
	return []string{}
}

type ClearanceSummaryCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceSummaryRule = (*ClearanceSummaryCodeLengthRule)(nil)

func (c *ClearanceSummaryCodeLengthRule) Check(item *ClearanceSummary) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceSummaryRequiredUnitRule struct {
	Message string
}

var _ ClearanceSummaryRule = (*ClearanceSummaryRequiredUnitRule)(nil)

func (c *ClearanceSummaryRequiredUnitRule) Check(item *ClearanceSummary) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceSummaryRequiredCodeRule struct {
	Message string
}

var _ ClearanceSummaryRule = (*ClearanceSummaryRequiredCodeRule)(nil)

func (c *ClearanceSummaryRequiredCodeRule) Check(item *ClearanceSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceSummaryRequiredShelfCodeRule struct {
	Message string
}

var _ ClearanceSummaryRule = (*ClearanceSummaryRequiredShelfCodeRule)(nil)

func (c *ClearanceSummaryRequiredShelfCodeRule) Check(item *ClearanceSummary) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceSummaryValidator runs every rule of a clearance summary.
type ClearanceSummaryValidator struct {
	Rules []ClearanceSummaryRule
}

func (c *ClearanceSummaryValidator) Validate(item *ClearanceSummary) []string {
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

func (c *ClearanceSummaryValidator) RequireValid(item *ClearanceSummary) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceSummaryValidator) ValidateAll(items []*ClearanceSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceSummaryValidator() *ClearanceSummaryValidator {
	return &ClearanceSummaryValidator{
		Rules: []ClearanceSummaryRule{
			&ClearanceSummaryCodePrefixRule{Prefix: "REF"},
			&ClearanceSummaryAllowedTitleRule{Allowed: []string{"batched", "seasonal", "legacy"}},
			&ClearanceSummaryCodeLengthRule{MaxLength: 1000},
			&ClearanceSummaryRequiredUnitRule{Message: "clearance summary needs a value"},
			&ClearanceSummaryRequiredCodeRule{Message: "clearance summary needs a value"},
			&ClearanceSummaryRequiredShelfCodeRule{Message: "clearance summary needs an entry"},
		},
	}
}

// ClearanceSummaryView how screens and exports show a clearance summary.
type ClearanceSummaryView struct {
	Code        string
	Title       string
	UnitText    string
	ShelfCode   string
	CeilingText string
	CountryText string
	StatusLabel string
}

func ToClearanceSummaryView(item *ClearanceSummary) *ClearanceSummaryView {
	return &ClearanceSummaryView{
		Code:        text.Truncate(item.Code, 80),
		Title:       item.Title,
		UnitText:    item.Unit,
		ShelfCode:   text.Truncate(item.ShelfCode, 64),
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CountryText: text.Truncate(item.Country, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceSummaryViews(items []*ClearanceSummary) []*ClearanceSummaryView {
	views := []*ClearanceSummaryView{}
	for _, item := range items {
		views = append(views, ToClearanceSummaryView(item))
	}
	return views
}

func SumClearanceSummaryView(view *ClearanceSummaryView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCeiling, nil
}

func MergeClearanceSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ClearanceSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
