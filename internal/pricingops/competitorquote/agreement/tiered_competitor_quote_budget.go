package agreement

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredCompetitorQuoteBudgetStatus where a tiered competitor quote budget is in its life cycle.
type TieredCompetitorQuoteBudgetStatus string

const (
	TieredCompetitorQuoteBudgetStatusPlanned    TieredCompetitorQuoteBudgetStatus = "planned"
	TieredCompetitorQuoteBudgetStatusScheduled  TieredCompetitorQuoteBudgetStatus = "scheduled"
	TieredCompetitorQuoteBudgetStatusInProgress TieredCompetitorQuoteBudgetStatus = "in_progress"
	TieredCompetitorQuoteBudgetStatusCompleted  TieredCompetitorQuoteBudgetStatus = "completed"
	TieredCompetitorQuoteBudgetStatusCancelled  TieredCompetitorQuoteBudgetStatus = "cancelled"
)

// TieredCompetitorQuoteBudget is a tiered competitor quote budget. Its code is unique within a tenant.
type TieredCompetitorQuoteBudget struct {
	Code       string
	Title      string
	Currency   string
	Approved   bool
	StoreID    string
	Visible    bool
	FloorValue float64
	Ceiling    float64
	Status     TieredCompetitorQuoteBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tcqb *TieredCompetitorQuoteBudget) IsTerminal() bool {
	switch tcqb.Status {
	case TieredCompetitorQuoteBudgetStatusCancelled:
		return true
	}
	return false
}

func (tcqb *TieredCompetitorQuoteBudget) CanMoveTo(next TieredCompetitorQuoteBudgetStatus) bool {
	switch tcqb.Status {
	case TieredCompetitorQuoteBudgetStatusPlanned:
		switch next {
		case TieredCompetitorQuoteBudgetStatusCompleted:
			return true
		}
		return false
	case TieredCompetitorQuoteBudgetStatusScheduled:
		switch next {
		case TieredCompetitorQuoteBudgetStatusCancelled:
			return true
		}
		return false
	case TieredCompetitorQuoteBudgetStatusInProgress:
		switch next {
		case TieredCompetitorQuoteBudgetStatusCompleted, TieredCompetitorQuoteBudgetStatusCancelled:
			return true
		}
		return false
	case TieredCompetitorQuoteBudgetStatusCompleted:
		return next == TieredCompetitorQuoteBudgetStatusCancelled
	}
	return false
}

func (tcqb *TieredCompetitorQuoteBudget) MoveTo(next TieredCompetitorQuoteBudgetStatus) error {
	if !tcqb.CanMoveTo(next) {
		return fmt.Errorf("tiered competitor quote budget %v cannot move from %v to %v", tcqb.Code, tcqb.Status, next)
	}
	tcqb.Status = next
	return nil
}

func (tcqb *TieredCompetitorQuoteBudget) Label() string {
	return fmt.Sprintf("%v: %v", tcqb.Code, tcqb.Title)
}

func (tcqb *TieredCompetitorQuoteBudget) EffectiveTotal() float64 {
	return math.Round((tcqb.FloorValue-tcqb.Ceiling)*100) / 100
}

func (tcqb *TieredCompetitorQuoteBudget) Copy() *TieredCompetitorQuoteBudget {
	return &TieredCompetitorQuoteBudget{
		Code:       tcqb.Code,
		Title:      tcqb.Title,
		Currency:   tcqb.Currency,
		Approved:   tcqb.Approved,
		StoreID:    tcqb.StoreID,
		Visible:    tcqb.Visible,
		FloorValue: tcqb.FloorValue,
		Ceiling:    tcqb.Ceiling,
		Status:     tcqb.Status,
	}
}

func (tcqb *TieredCompetitorQuoteBudget) GroupKey() string {
	return text.Normalize(tcqb.Title)
}

// NewTieredCompetitorQuoteBudget starts a tiered competitor quote budget in status planned.
func NewTieredCompetitorQuoteBudget(code string, title string) *TieredCompetitorQuoteBudget {
	return &TieredCompetitorQuoteBudget{
		Code:       code,
		Title:      title,
		Currency:   "",
		Approved:   false,
		StoreID:    "",
		Visible:    false,
		FloorValue: 0.0,
		Ceiling:    0.0,
		Status:     TieredCompetitorQuoteBudgetStatusPlanned,
	}
}

// TieredCompetitorQuoteBudgetRule is a rule a tiered competitor quote budget must pass. Check returns its
// problems, or none.
type TieredCompetitorQuoteBudgetRule interface {
	Check(item *TieredCompetitorQuoteBudget) []string
}

type TieredCompetitorQuoteBudgetCurrencyLengthRule struct {
	MaxLength int
}

var _ TieredCompetitorQuoteBudgetRule = (*TieredCompetitorQuoteBudgetCurrencyLengthRule)(nil)

func (tcqbclr *TieredCompetitorQuoteBudgetCurrencyLengthRule) Check(item *TieredCompetitorQuoteBudget) []string {
	size := len(item.Currency)
	if size > tcqbclr.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, tcqbclr.MaxLength)}
	}
	return []string{}
}

type TieredCompetitorQuoteBudgetCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ TieredCompetitorQuoteBudgetRule = (*TieredCompetitorQuoteBudgetCeilingRangeRule)(nil)

func (tcqbcrr *TieredCompetitorQuoteBudgetCeilingRangeRule) Check(item *TieredCompetitorQuoteBudget) []string {
	value := item.Ceiling
	if value < tcqbcrr.Min || value > tcqbcrr.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, tcqbcrr.Min, tcqbcrr.Max)}
	}
	return []string{}
}

type TieredCompetitorQuoteBudgetRequiredCurrencyRule struct {
	Message string
}

var _ TieredCompetitorQuoteBudgetRule = (*TieredCompetitorQuoteBudgetRequiredCurrencyRule)(nil)

func (tcqbrcr *TieredCompetitorQuoteBudgetRequiredCurrencyRule) Check(item *TieredCompetitorQuoteBudget) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{tcqbrcr.Message}
	}
	return []string{}
}

type TieredCompetitorQuoteBudgetCodeLengthRule struct {
	MaxLength int
}

var _ TieredCompetitorQuoteBudgetRule = (*TieredCompetitorQuoteBudgetCodeLengthRule)(nil)

func (tcqbclr *TieredCompetitorQuoteBudgetCodeLengthRule) Check(item *TieredCompetitorQuoteBudget) []string {
	size := len(item.Code)
	if size > tcqbclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tcqbclr.MaxLength)}
	}
	return []string{}
}

type TieredCompetitorQuoteBudgetRequiredTitleRule struct {
	Message string
}

var _ TieredCompetitorQuoteBudgetRule = (*TieredCompetitorQuoteBudgetRequiredTitleRule)(nil)

func (tcqbrtr *TieredCompetitorQuoteBudgetRequiredTitleRule) Check(item *TieredCompetitorQuoteBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tcqbrtr.Message}
	}
	return []string{}
}

// TieredCompetitorQuoteBudgetValidator runs every rule of a tiered competitor quote budget.
type TieredCompetitorQuoteBudgetValidator struct {
	Rules []TieredCompetitorQuoteBudgetRule
}

func (tcqbv *TieredCompetitorQuoteBudgetValidator) Validate(item *TieredCompetitorQuoteBudget) []string {
	problems := []string{}
	for _, rule := range tcqbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcqbv *TieredCompetitorQuoteBudgetValidator) RequireValid(item *TieredCompetitorQuoteBudget) error {
	problems := tcqbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcqbv *TieredCompetitorQuoteBudgetValidator) ValidateAll(items []*TieredCompetitorQuoteBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcqbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredCompetitorQuoteBudgetValidator() *TieredCompetitorQuoteBudgetValidator {
	return &TieredCompetitorQuoteBudgetValidator{
		Rules: []TieredCompetitorQuoteBudgetRule{
			&TieredCompetitorQuoteBudgetCurrencyLengthRule{MaxLength: 255},
			&TieredCompetitorQuoteBudgetCeilingRangeRule{Min: 3.2, Max: 1754.1},
			&TieredCompetitorQuoteBudgetRequiredCurrencyRule{
				Message: "tiered competitor quote budget needs this field",
			},
			&TieredCompetitorQuoteBudgetCodeLengthRule{MaxLength: 1000},
			&TieredCompetitorQuoteBudgetRequiredTitleRule{
				Message: "tiered competitor quote budget needs this field",
			},
		},
	}
}

func MergeTieredCompetitorQuoteBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TieredCompetitorQuoteBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyTieredCompetitorQuoteBudget names the band a tiered competitor quote budget score falls in.
func ClassifyTieredCompetitorQuoteBudget(score float64) string {
	if score < 2.5 {
		return "medium"
	}
	if score < 23.6 {
		return "minimal"
	}
	if score < 58.2 {
		return "low"
	}
	return "high"
}

// NormalizeTieredCompetitorQuoteBudgetCode puts a tiered competitor quote budget code in its canonical TCQB-
// form.
func NormalizeTieredCompetitorQuoteBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TCQB-") {
		return clean
	}
	return fmt.Sprintf("TCQB-%v", strings.ReplaceAll(clean, " ", "-"))
}
