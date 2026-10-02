package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferQuotaStatus where a transfer quota is in its life cycle.
type TransferQuotaStatus string

const (
	TransferQuotaStatusOpen     TransferQuotaStatus = "open"
	TransferQuotaStatusInReview TransferQuotaStatus = "in_review"
	TransferQuotaStatusResolved TransferQuotaStatus = "resolved"
	TransferQuotaStatusReopened TransferQuotaStatus = "reopened"
	TransferQuotaStatusArchived TransferQuotaStatus = "archived"
)

// TransferQuota is one transfer quota, with what the planners need to act on it.
type TransferQuota struct {
	Code     string
	Title    string
	Discount float64
	Currency string
	StoreID  string
	Quantity int
	Status   TransferQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tq *TransferQuota) IsTerminal() bool {
	switch tq.Status {
	case TransferQuotaStatusArchived:
		return true
	}
	return false
}

func (tq *TransferQuota) CanMoveTo(next TransferQuotaStatus) bool {
	switch tq.Status {
	case TransferQuotaStatusOpen:
		switch next {
		case TransferQuotaStatusResolved:
			return true
		}
		return false
	case TransferQuotaStatusInReview:
		return next == TransferQuotaStatusReopened || next == TransferQuotaStatusArchived
	case TransferQuotaStatusResolved:
		switch next {
		case TransferQuotaStatusReopened, TransferQuotaStatusArchived:
			return true
		}
		return false
	case TransferQuotaStatusReopened:
		switch next {
		case TransferQuotaStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (tq *TransferQuota) MoveTo(next TransferQuotaStatus) error {
	if !tq.CanMoveTo(next) {
		return fmt.Errorf("transfer quota %v cannot move from %v to %v", tq.Code, tq.Status, next)
	}
	tq.Status = next
	return nil
}

func (tq *TransferQuota) Label() string {
	return fmt.Sprintf("%v / %v", tq.Code, tq.Title)
}

func (tq *TransferQuota) WeightedValue() float64 {
	return math.Round(float64(tq.Quantity)*tq.Discount*100) / 100
}

func (tq *TransferQuota) Copy() *TransferQuota {
	return &TransferQuota{
		Code:     tq.Code,
		Title:    tq.Title,
		Discount: tq.Discount,
		Currency: tq.Currency,
		StoreID:  tq.StoreID,
		Quantity: tq.Quantity,
		Status:   tq.Status,
	}
}

func (tq *TransferQuota) GroupKey() string {
	return text.Normalize(tq.Title)
}

// NewTransferQuota starts a transfer quota in status open.
func NewTransferQuota(code string, title string) *TransferQuota {
	return &TransferQuota{
		Code:     code,
		Title:    title,
		Discount: 0.0,
		Currency: "",
		StoreID:  "",
		Quantity: 0,
		Status:   TransferQuotaStatusOpen,
	}
}

// TransferQuotaRule is a rule a transfer quota must pass. Check returns its problems, or none.
type TransferQuotaRule interface {
	Check(item *TransferQuota) []string
}

type TransferQuotaCodePrefixRule struct {
	Prefix string
}

var _ TransferQuotaRule = (*TransferQuotaCodePrefixRule)(nil)

func (tqcpr *TransferQuotaCodePrefixRule) Check(item *TransferQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tqcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tqcpr.Prefix)}
	}
	return []string{}
}

type TransferQuotaTitleLengthRule struct {
	MaxLength int
}

var _ TransferQuotaRule = (*TransferQuotaTitleLengthRule)(nil)

func (tqtlr *TransferQuotaTitleLengthRule) Check(item *TransferQuota) []string {
	size := len(item.Title)
	if size > tqtlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tqtlr.MaxLength)}
	}
	return []string{}
}

type TransferQuotaRequiredTitleRule struct {
	Message string
}

var _ TransferQuotaRule = (*TransferQuotaRequiredTitleRule)(nil)

func (tqrtr *TransferQuotaRequiredTitleRule) Check(item *TransferQuota) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tqrtr.Message}
	}
	return []string{}
}

type TransferQuotaAllowedStoreIDRule struct {
	Allowed []string
}

var _ TransferQuotaRule = (*TransferQuotaAllowedStoreIDRule)(nil)

func (tqasir *TransferQuotaAllowedStoreIDRule) Check(item *TransferQuota) []string {
	if len(tqasir.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tqasir.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is out of range", item.StoreID)}
	}
	return []string{}
}

// TransferQuotaValidator runs every rule of a transfer quota.
type TransferQuotaValidator struct {
	Rules []TransferQuotaRule
}

func (tqv *TransferQuotaValidator) Validate(item *TransferQuota) []string {
	problems := []string{}
	for _, rule := range tqv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tqv *TransferQuotaValidator) RequireValid(item *TransferQuota) error {
	problems := tqv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tqv *TransferQuotaValidator) ValidateAll(items []*TransferQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tqv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferQuotaValidator() *TransferQuotaValidator {
	return &TransferQuotaValidator{
		Rules: []TransferQuotaRule{
			&TransferQuotaCodePrefixRule{Prefix: "ACM"},
			&TransferQuotaTitleLengthRule{MaxLength: 80},
			&TransferQuotaRequiredTitleRule{Message: "transfer quota needs an entry"},
			&TransferQuotaAllowedStoreIDRule{Allowed: []string{"strict", "manual"}},
		},
	}
}

// TransferQuotaModifier is one step of the transfer quota calculation.
type TransferQuotaModifier interface {
	Describe() string
	Adjust(item *TransferQuota, value float64) float64
}

type MinimumTransferQuotaAdjuster struct {
	Minimum float64
}

var _ TransferQuotaModifier = (*MinimumTransferQuotaAdjuster)(nil)

func (m *MinimumTransferQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferQuotaAdjuster) Adjust(item *TransferQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedTransferQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferQuotaModifier = (*FlaggedTransferQuotaAdjuster)(nil)

func (f *FlaggedTransferQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferQuotaAdjuster) Adjust(item *TransferQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingTransferQuotaAdjuster struct {
	Step float64
}

var _ TransferQuotaModifier = (*RoundingTransferQuotaAdjuster)(nil)

func (r *RoundingTransferQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferQuotaAdjuster) Adjust(item *TransferQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TransferQuotaEngine runs the transfer quota steps in order and keeps a trace of each.
type TransferQuotaEngine struct {
	Steps   []TransferQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tqe *TransferQuotaEngine) Evaluate(item *TransferQuota) float64 {
	current := item.WeightedValue()
	tqe.Trace = []string{}
	for index := range len(tqe.Steps) {
		step := tqe.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tqe.Trace = append(tqe.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tqe.Floor {
		return tqe.Floor
	}
	if current > tqe.Ceiling {
		return tqe.Ceiling
	}
	return current
}

func (tqe *TransferQuotaEngine) Explain() string {
	return strings.Join(tqe.Trace, "\n")
}

func (tqe *TransferQuotaEngine) EvaluateAll(items []*TransferQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tqe.Evaluate(item)
	}
	return results
}

func DefaultTransferQuotaEngine(flagsValue *flags.Registry) *TransferQuotaEngine {
	return &TransferQuotaEngine{
		Steps: []TransferQuotaModifier{
			&MinimumTransferQuotaAdjuster{Minimum: 6.7},
			&FlaggedTransferQuotaAdjuster{Flags: flagsValue, Flag: "transfer-quota-capped", Percent: 5.3},
			&RoundingTransferQuotaAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 99318.7,
	}
}

// TransferQuotaView how screens and exports show a transfer quota.
type TransferQuotaView struct {
	Code         string
	Title        string
	DiscountText string
	CurrencyText string
	StoreID      string
	Quantity     string
	StatusLabel  string
}

func ToTransferQuotaView(item *TransferQuota) *TransferQuotaView {
	return &TransferQuotaView{
		Code:         item.Code,
		Title:        item.Title,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CurrencyText: text.Truncate(item.Currency, 64),
		StoreID:      item.StoreID,
		Quantity:     strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTransferQuotaViews(items []*TransferQuota) []*TransferQuotaView {
	views := []*TransferQuotaView{}
	for _, item := range items {
		views = append(views, ToTransferQuotaView(item))
	}
	return views
}

func SumTransferQuotaView(view *TransferQuotaView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedDiscount + float64(parsedQuantity), nil
}

// TransferQuotaBudgetFit counts how many amounts fit in a budget of 17268.0, in order.
func TransferQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17268.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TransferQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func TransferQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeTransferQuotaCode puts a transfer quota code in its canonical TQ- form.
func NormalizeTransferQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TQ-") {
		return clean
	}
	return fmt.Sprintf("TQ-%v", strings.ReplaceAll(clean, " ", "-"))
}
