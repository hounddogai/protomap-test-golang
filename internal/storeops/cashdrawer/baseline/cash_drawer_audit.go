package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerAuditStatus where a cash drawer audit is in its life cycle.
type CashDrawerAuditStatus string

const (
	CashDrawerAuditStatusRequested CashDrawerAuditStatus = "requested"
	CashDrawerAuditStatusGranted   CashDrawerAuditStatus = "granted"
	CashDrawerAuditStatusRevoked   CashDrawerAuditStatus = "revoked"
	CashDrawerAuditStatusExpired   CashDrawerAuditStatus = "expired"
)

// CashDrawerAudit is a cash drawer audit as the cash drawer team keeps it.
type CashDrawerAudit struct {
	Code      string
	Label     string
	Maximum   float64
	Visible   bool
	Summary   string
	Quantity  int
	Discount  float64
	Capacity  int
	Name      string
	CreatedAt int
	ExpiresAt int
	Status    CashDrawerAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerAudit) IsTerminal() bool {
	switch c.Status {
	case CashDrawerAuditStatusExpired:
		return true
	}
	return false
}

func (c *CashDrawerAudit) CanMoveTo(next CashDrawerAuditStatus) bool {
	switch c.Status {
	case CashDrawerAuditStatusRequested:
		switch next {
		case CashDrawerAuditStatusRevoked, CashDrawerAuditStatusExpired:
			return true
		}
		return false
	case CashDrawerAuditStatusGranted:
		switch next {
		case CashDrawerAuditStatusRevoked, CashDrawerAuditStatusExpired:
			return true
		}
		return false
	case CashDrawerAuditStatusRevoked:
		return next == CashDrawerAuditStatusExpired
	}
	return false
}

func (c *CashDrawerAudit) MoveTo(next CashDrawerAuditStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer audit %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CashDrawerAudit) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cash drawer audit", c.Code)
}

func (c *CashDrawerAudit) EffectiveLoad() float64 {
	return math.Round((c.Discount+float64(c.ExpiresAt))*100) / 100
}

func (c *CashDrawerAudit) Copy() *CashDrawerAudit {
	return &CashDrawerAudit{
		Code:      c.Code,
		Label:     c.Label,
		Maximum:   c.Maximum,
		Visible:   c.Visible,
		Summary:   c.Summary,
		Quantity:  c.Quantity,
		Discount:  c.Discount,
		Capacity:  c.Capacity,
		Name:      c.Name,
		CreatedAt: c.CreatedAt,
		ExpiresAt: c.ExpiresAt,
		Status:    c.Status,
	}
}

func (c *CashDrawerAudit) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCashDrawerAudit starts a cash drawer audit in status requested.
func NewCashDrawerAudit(code string, label string) *CashDrawerAudit {
	return &CashDrawerAudit{
		Code:      code,
		Label:     label,
		Maximum:   0.0,
		Visible:   false,
		Summary:   "",
		Quantity:  0,
		Discount:  0.0,
		Capacity:  0,
		Name:      "",
		CreatedAt: 0,
		ExpiresAt: 0,
		Status:    CashDrawerAuditStatusRequested,
	}
}

// CashDrawerAuditRule is a rule a cash drawer audit must pass. Check returns its problems, or none.
type CashDrawerAuditRule interface {
	Check(item *CashDrawerAudit) []string
}

type CashDrawerAuditCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerAuditRule = (*CashDrawerAuditCodePrefixRule)(nil)

func (c *CashDrawerAuditCodePrefixRule) Check(item *CashDrawerAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerAuditMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerAuditRule = (*CashDrawerAuditMaximumRangeRule)(nil)

func (c *CashDrawerAuditMaximumRangeRule) Check(item *CashDrawerAudit) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerAuditRequiredSummaryRule struct {
	Message string
}

var _ CashDrawerAuditRule = (*CashDrawerAuditRequiredSummaryRule)(nil)

func (c *CashDrawerAuditRequiredSummaryRule) Check(item *CashDrawerAudit) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CashDrawerAuditValidator runs every rule of a cash drawer audit.
type CashDrawerAuditValidator struct {
	Rules []CashDrawerAuditRule
}

func (c *CashDrawerAuditValidator) Validate(item *CashDrawerAudit) []string {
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

func (c *CashDrawerAuditValidator) RequireValid(item *CashDrawerAudit) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerAuditValidator) ValidateAll(items []*CashDrawerAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerAuditValidator() *CashDrawerAuditValidator {
	return &CashDrawerAuditValidator{
		Rules: []CashDrawerAuditRule{
			&CashDrawerAuditCodePrefixRule{Prefix: "Q"},
			&CashDrawerAuditMaximumRangeRule{Min: 6.4, Max: 1464.0},
			&CashDrawerAuditRequiredSummaryRule{Message: "cash drawer audit needs a value"},
		},
	}
}

// CashDrawerAuditView how screens and exports show a cash drawer audit.
type CashDrawerAuditView struct {
	Code        string
	Label       string
	Maximum     string
	Visible     string
	Summary     string
	Quantity    string
	Discount    string
	Capacity    string
	Name        string
	CreatedAt   string
	ExpiresAt   string
	StatusLabel string
}

func ToCashDrawerAuditView(item *CashDrawerAudit) *CashDrawerAuditView {
	return &CashDrawerAuditView{
		Code:        item.Code,
		Label:       item.Label,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Summary:     item.Summary,
		Quantity:    strconv.Itoa(item.Quantity),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Capacity:    strconv.Itoa(item.Capacity),
		Name:        item.Name,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerAuditViews(items []*CashDrawerAudit) []*CashDrawerAuditView {
	views := []*CashDrawerAuditView{}
	for _, item := range items {
		views = append(views, ToCashDrawerAuditView(item))
	}
	return views
}

func SumCashDrawerAuditView(view *CashDrawerAuditView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedMaximum + float64(parsedQuantity) + parsedDiscount, nil
}

// CashDrawerAuditBudgetFit counts how many amounts fit in a budget of 68229.0, in order.
func CashDrawerAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68229.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCashDrawerAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
