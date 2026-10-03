package schedule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionBudgetStatus where a attribution budget is in its life cycle.
type AttributionBudgetStatus string

const (
	AttributionBudgetStatusRequested AttributionBudgetStatus = "requested"
	AttributionBudgetStatusGranted   AttributionBudgetStatus = "granted"
	AttributionBudgetStatusRevoked   AttributionBudgetStatus = "revoked"
	AttributionBudgetStatusExpired   AttributionBudgetStatus = "expired"
)

// AttributionBudget is one attribution budget, with what the planners need to act on it.
type AttributionBudget struct {
	Code      string
	Label     string
	Amount    float64
	Rate      float64
	Pinned    bool
	Approved  bool
	Notes     string
	GraceDays int
	Status    AttributionBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionBudget) IsTerminal() bool {
	switch a.Status {
	case AttributionBudgetStatusExpired:
		return true
	}
	return false
}

func (a *AttributionBudget) CanMoveTo(next AttributionBudgetStatus) bool {
	switch a.Status {
	case AttributionBudgetStatusRequested:
		switch next {
		case AttributionBudgetStatusGranted, AttributionBudgetStatusExpired:
			return true
		}
		return false
	case AttributionBudgetStatusGranted:
		return next == AttributionBudgetStatusRevoked || next == AttributionBudgetStatusExpired
	case AttributionBudgetStatusRevoked:
		switch next {
		case AttributionBudgetStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionBudget) MoveTo(next AttributionBudgetStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution budget %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionBudget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AttributionBudget) WeightedVolume() float64 {
	return math.Round(a.Amount*float64(a.GraceDays)*100) / 100
}

func (a *AttributionBudget) Copy() *AttributionBudget {
	return &AttributionBudget{
		Code:      a.Code,
		Label:     a.Label,
		Amount:    a.Amount,
		Rate:      a.Rate,
		Pinned:    a.Pinned,
		Approved:  a.Approved,
		Notes:     a.Notes,
		GraceDays: a.GraceDays,
		Status:    a.Status,
	}
}

func (a *AttributionBudget) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAttributionBudget starts a attribution budget in status requested.
func NewAttributionBudget(code string, label string) *AttributionBudget {
	return &AttributionBudget{
		Code:      code,
		Label:     label,
		Amount:    0.0,
		Rate:      0.0,
		Pinned:    false,
		Approved:  false,
		Notes:     "",
		GraceDays: 0,
		Status:    AttributionBudgetStatusRequested,
	}
}

// AttributionBudgetRule is a rule a attribution budget must pass. Check returns its problems, or none.
type AttributionBudgetRule interface {
	Check(item *AttributionBudget) []string
}

type AttributionBudgetRequiredLabelRule struct {
	Message string
}

var _ AttributionBudgetRule = (*AttributionBudgetRequiredLabelRule)(nil)

func (a *AttributionBudgetRequiredLabelRule) Check(item *AttributionBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionBudgetAllowedCodeRule struct {
	Allowed []string
}

var _ AttributionBudgetRule = (*AttributionBudgetAllowedCodeRule)(nil)

func (a *AttributionBudgetAllowedCodeRule) Check(item *AttributionBudget) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type AttributionBudgetPinnedGuardRule struct {
	Limit float64
}

var _ AttributionBudgetRule = (*AttributionBudgetPinnedGuardRule)(nil)

func (a *AttributionBudgetPinnedGuardRule) Check(item *AttributionBudget) []string {
	if item.Pinned && item.Amount > a.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while pinned", item.Amount, a.Limit)}
	}
	return []string{}
}

// AttributionBudgetValidator runs every rule of a attribution budget.
type AttributionBudgetValidator struct {
	Rules []AttributionBudgetRule
}

func (a *AttributionBudgetValidator) Validate(item *AttributionBudget) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionBudgetValidator) RequireValid(item *AttributionBudget) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionBudgetValidator) ValidateAll(items []*AttributionBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionBudgetValidator() *AttributionBudgetValidator {
	return &AttributionBudgetValidator{
		Rules: []AttributionBudgetRule{
			&AttributionBudgetRequiredLabelRule{Message: "attribution budget needs this field"},
			&AttributionBudgetAllowedCodeRule{Allowed: []string{"capped", "capped", "legacy"}},
			&AttributionBudgetPinnedGuardRule{Limit: 8.8},
		},
	}
}

// AttributionBudgetView how screens and exports show a attribution budget.
type AttributionBudgetView struct {
	CodeText     string
	LabelText    string
	Amount       string
	Rate         string
	PinnedText   string
	ApprovedText string
	Notes        string
	GraceDays    string
	StatusLabel  string
}

func ToAttributionBudgetView(item *AttributionBudget) *AttributionBudgetView {
	return &AttributionBudgetView{
		CodeText:     item.Code,
		LabelText:    text.Truncate(item.Label, 120),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Notes:        item.Notes,
		GraceDays:    strconv.Itoa(item.GraceDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionBudgetViews(items []*AttributionBudget) []*AttributionBudgetView {
	views := []*AttributionBudgetView{}
	for _, item := range items {
		views = append(views, ToAttributionBudgetView(item))
	}
	return views
}

func SumAttributionBudgetView(view *AttributionBudgetView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedAmount + parsedRate + float64(parsedGraceDays), nil
}

// ClassifyAttributionBudget names the band a attribution budget score falls in.
func ClassifyAttributionBudget(score float64) string {
	if score < 51.4 {
		return "elevated"
	}
	if score < 55.3 {
		return "watch"
	}
	return "ok"
}

// ProbeAttributionBudget runs the default retry policy against a probe that succeeds late.
func ProbeAttributionBudget() int {
	policy := retry.DefaultPolicy("attribution-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
