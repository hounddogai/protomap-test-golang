package transferreservation

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferBudgetStatus where a transfer budget is in its life cycle.
type TransferBudgetStatus string

const (
	TransferBudgetStatusRequested TransferBudgetStatus = "requested"
	TransferBudgetStatusGranted   TransferBudgetStatus = "granted"
	TransferBudgetStatusRevoked   TransferBudgetStatus = "revoked"
	TransferBudgetStatusExpired   TransferBudgetStatus = "expired"
)

// TransferBudget is one transfer budget, with what the planners need to act on it.
type TransferBudget struct {
	Code     string
	Title    string
	Margin   float64
	Reviewer string
	Active   bool
	Status   TransferBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tb *TransferBudget) IsTerminal() bool {
	switch tb.Status {
	case TransferBudgetStatusExpired:
		return true
	}
	return false
}

func (tb *TransferBudget) CanMoveTo(next TransferBudgetStatus) bool {
	switch tb.Status {
	case TransferBudgetStatusRequested:
		switch next {
		case TransferBudgetStatusRevoked:
			return true
		}
		return false
	case TransferBudgetStatusGranted:
		switch next {
		case TransferBudgetStatusRevoked, TransferBudgetStatusExpired:
			return true
		}
		return false
	case TransferBudgetStatusRevoked:
		switch next {
		case TransferBudgetStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tb *TransferBudget) MoveTo(next TransferBudgetStatus) error {
	if !tb.CanMoveTo(next) {
		return fmt.Errorf("transfer budget %v cannot move from %v to %v", tb.Code, tb.Status, next)
	}
	tb.Status = next
	return nil
}

func (tb *TransferBudget) Label() string {
	return fmt.Sprintf("%v [%v]", tb.Code, tb.Title)
}

func (tb *TransferBudget) MeasuredValue() float64 {
	return tb.Margin
}

func (tb *TransferBudget) Copy() *TransferBudget {
	return &TransferBudget{
		Code:     tb.Code,
		Title:    tb.Title,
		Margin:   tb.Margin,
		Reviewer: tb.Reviewer,
		Active:   tb.Active,
		Status:   tb.Status,
	}
}

func (tb *TransferBudget) GroupKey() string {
	return text.Normalize(tb.Title)
}

// NewTransferBudget starts a transfer budget in status requested.
func NewTransferBudget(code string, title string) *TransferBudget {
	return &TransferBudget{
		Code:     code,
		Title:    title,
		Margin:   0.0,
		Reviewer: "",
		Active:   false,
		Status:   TransferBudgetStatusRequested,
	}
}

// TransferBudgetRule is a rule a transfer budget must pass. Check returns its problems, or none.
type TransferBudgetRule interface {
	Check(item *TransferBudget) []string
}

type TransferBudgetRequiredReviewerRule struct {
	Message string
}

var _ TransferBudgetRule = (*TransferBudgetRequiredReviewerRule)(nil)

func (tbrrr *TransferBudgetRequiredReviewerRule) Check(item *TransferBudget) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{tbrrr.Message}
	}
	return []string{}
}

type TransferBudgetMarginRangeRule struct {
	Min float64
	Max float64
}

var _ TransferBudgetRule = (*TransferBudgetMarginRangeRule)(nil)

func (tbmrr *TransferBudgetMarginRangeRule) Check(item *TransferBudget) []string {
	value := item.Margin
	if value < tbmrr.Min || value > tbmrr.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, tbmrr.Min, tbmrr.Max)}
	}
	return []string{}
}

type TransferBudgetAllowedCodeRule struct {
	Allowed []string
}

var _ TransferBudgetRule = (*TransferBudgetAllowedCodeRule)(nil)

func (tbacr *TransferBudgetAllowedCodeRule) Check(item *TransferBudget) []string {
	if len(tbacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tbacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type TransferBudgetReviewerLengthRule struct {
	MaxLength int
}

var _ TransferBudgetRule = (*TransferBudgetReviewerLengthRule)(nil)

func (tbrlr *TransferBudgetReviewerLengthRule) Check(item *TransferBudget) []string {
	size := len(item.Reviewer)
	if size > tbrlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, tbrlr.MaxLength)}
	}
	return []string{}
}

type TransferBudgetRequiredCodeRule struct {
	Message string
}

var _ TransferBudgetRule = (*TransferBudgetRequiredCodeRule)(nil)

func (tbrcr *TransferBudgetRequiredCodeRule) Check(item *TransferBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tbrcr.Message}
	}
	return []string{}
}

type TransferBudgetActiveGuardRule struct {
	Limit float64
}

var _ TransferBudgetRule = (*TransferBudgetActiveGuardRule)(nil)

func (tbagr *TransferBudgetActiveGuardRule) Check(item *TransferBudget) []string {
	if item.Active && item.Margin > tbagr.Limit {
		return []string{fmt.Sprintf("margin %v exceeds %v while active", item.Margin, tbagr.Limit)}
	}
	return []string{}
}

// TransferBudgetValidator runs every rule of a transfer budget.
type TransferBudgetValidator struct {
	Rules []TransferBudgetRule
}

func (tbv *TransferBudgetValidator) Validate(item *TransferBudget) []string {
	problems := []string{}
	for _, rule := range tbv.Rules {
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

func (tbv *TransferBudgetValidator) RequireValid(item *TransferBudget) error {
	problems := tbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tbv *TransferBudgetValidator) ValidateAll(items []*TransferBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferBudgetValidator() *TransferBudgetValidator {
	return &TransferBudgetValidator{
		Rules: []TransferBudgetRule{
			&TransferBudgetRequiredReviewerRule{Message: "transfer budget needs a value"},
			&TransferBudgetMarginRangeRule{Min: 6.5, Max: 911.5},
			&TransferBudgetAllowedCodeRule{Allowed: []string{}},
			&TransferBudgetReviewerLengthRule{MaxLength: 80},
			&TransferBudgetRequiredCodeRule{Message: "transfer budget needs an entry"},
			&TransferBudgetActiveGuardRule{Limit: 1.1},
		},
	}
}

// TransferBudgetView how screens and exports show a transfer budget.
type TransferBudgetView struct {
	CodeText    string
	Title       string
	MarginText  string
	Reviewer    string
	Active      string
	StatusLabel string
}

func ToTransferBudgetView(item *TransferBudget) *TransferBudgetView {
	return &TransferBudgetView{
		CodeText:    item.Code,
		Title:       text.Truncate(item.Title, 40),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Reviewer:    item.Reviewer,
		Active:      fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTransferBudgetViews(items []*TransferBudget) []*TransferBudgetView {
	views := []*TransferBudgetView{}
	for _, item := range items {
		views = append(views, ToTransferBudgetView(item))
	}
	return views
}

func SumTransferBudgetView(view *TransferBudgetView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

// ClassifyTransferBudget names the band a transfer budget score falls in.
func ClassifyTransferBudget(score float64) string {
	if score < 50.8 {
		return "low"
	}
	if score < 95.9 {
		return "watch"
	}
	return "elevated"
}

func TransferBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TransferBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// NormalizeTransferBudgetCode puts a transfer budget code in its canonical TB- form.
func NormalizeTransferBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TB-") {
		return clean
	}
	return fmt.Sprintf("TB-%v", strings.ReplaceAll(clean, " ", "-"))
}
