package audit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferScheduleStatus where a transfer schedule is in its life cycle.
type TransferScheduleStatus string

const (
	TransferScheduleStatusDraft     TransferScheduleStatus = "draft"
	TransferScheduleStatusPending   TransferScheduleStatus = "pending"
	TransferScheduleStatusActive    TransferScheduleStatus = "active"
	TransferScheduleStatusSuspended TransferScheduleStatus = "suspended"
	TransferScheduleStatusClosed    TransferScheduleStatus = "closed"
)

// TransferSchedule is a transfer schedule. Its code is unique within a tenant.
type TransferSchedule struct {
	Code        string
	Title       string
	PromoCode   string
	OwnerID     string
	Channel     string
	Description string
	ShelfCode   string
	Amount      float64
	Status      TransferScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TransferSchedule) IsTerminal() bool {
	switch ts.Status {
	case TransferScheduleStatusClosed:
		return true
	}
	return false
}

func (ts *TransferSchedule) CanMoveTo(next TransferScheduleStatus) bool {
	switch ts.Status {
	case TransferScheduleStatusDraft:
		switch next {
		case TransferScheduleStatusActive, TransferScheduleStatusClosed:
			return true
		}
		return false
	case TransferScheduleStatusPending:
		switch next {
		case TransferScheduleStatusActive, TransferScheduleStatusClosed:
			return true
		}
		return false
	case TransferScheduleStatusActive:
		return next == TransferScheduleStatusSuspended || next == TransferScheduleStatusClosed
	case TransferScheduleStatusSuspended:
		switch next {
		case TransferScheduleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (ts *TransferSchedule) MoveTo(next TransferScheduleStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("transfer schedule %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	return nil
}

func (ts *TransferSchedule) Label() string {
	return fmt.Sprintf("%v / %v", ts.Code, ts.Title)
}

func (ts *TransferSchedule) MeasuredValue() float64 {
	return ts.Amount
}

func (ts *TransferSchedule) Copy() *TransferSchedule {
	return &TransferSchedule{
		Code:        ts.Code,
		Title:       ts.Title,
		PromoCode:   ts.PromoCode,
		OwnerID:     ts.OwnerID,
		Channel:     ts.Channel,
		Description: ts.Description,
		ShelfCode:   ts.ShelfCode,
		Amount:      ts.Amount,
		Status:      ts.Status,
	}
}

func (ts *TransferSchedule) GroupKey() string {
	return text.Normalize(ts.Channel)
}

// NewTransferSchedule starts a transfer schedule in status draft.
func NewTransferSchedule(code string, title string) *TransferSchedule {
	return &TransferSchedule{
		Code:        code,
		Title:       title,
		PromoCode:   "",
		OwnerID:     "",
		Channel:     "",
		Description: "",
		ShelfCode:   "",
		Amount:      0.0,
		Status:      TransferScheduleStatusDraft,
	}
}

// TransferScheduleRule is a rule a transfer schedule must pass. Check returns its problems, or none.
type TransferScheduleRule interface {
	Check(item *TransferSchedule) []string
}

type TransferScheduleOwnerIDLengthRule struct {
	MaxLength int
}

var _ TransferScheduleRule = (*TransferScheduleOwnerIDLengthRule)(nil)

func (tsoilr *TransferScheduleOwnerIDLengthRule) Check(item *TransferSchedule) []string {
	size := len(item.OwnerID)
	if size > tsoilr.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, tsoilr.MaxLength)}
	}
	return []string{}
}

type TransferSchedulePromoCodeLengthRule struct {
	MaxLength int
}

var _ TransferScheduleRule = (*TransferSchedulePromoCodeLengthRule)(nil)

func (tspclr *TransferSchedulePromoCodeLengthRule) Check(item *TransferSchedule) []string {
	size := len(item.PromoCode)
	if size > tspclr.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, tspclr.MaxLength)}
	}
	return []string{}
}

type TransferScheduleRequiredCodeRule struct {
	Message string
}

var _ TransferScheduleRule = (*TransferScheduleRequiredCodeRule)(nil)

func (tsrcr *TransferScheduleRequiredCodeRule) Check(item *TransferSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tsrcr.Message}
	}
	return []string{}
}

type TransferScheduleAllowedShelfCodeRule struct {
	Allowed []string
}

var _ TransferScheduleRule = (*TransferScheduleAllowedShelfCodeRule)(nil)

func (tsascr *TransferScheduleAllowedShelfCodeRule) Check(item *TransferSchedule) []string {
	if len(tsascr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tsascr.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is above maximum", item.ShelfCode)}
	}
	return []string{}
}

type TransferScheduleRequiredTitleRule struct {
	Message string
}

var _ TransferScheduleRule = (*TransferScheduleRequiredTitleRule)(nil)

func (tsrtr *TransferScheduleRequiredTitleRule) Check(item *TransferSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tsrtr.Message}
	}
	return []string{}
}

type TransferScheduleAmountRangeRule struct {
	Min float64
	Max float64
}

var _ TransferScheduleRule = (*TransferScheduleAmountRangeRule)(nil)

func (tsarr *TransferScheduleAmountRangeRule) Check(item *TransferSchedule) []string {
	value := item.Amount
	if value < tsarr.Min || value > tsarr.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, tsarr.Min, tsarr.Max)}
	}
	return []string{}
}

// TransferScheduleValidator runs every rule of a transfer schedule.
type TransferScheduleValidator struct {
	Rules []TransferScheduleRule
}

func (tsv *TransferScheduleValidator) Validate(item *TransferSchedule) []string {
	problems := []string{}
	for _, rule := range tsv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tsv *TransferScheduleValidator) RequireValid(item *TransferSchedule) error {
	problems := tsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsv *TransferScheduleValidator) ValidateAll(items []*TransferSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferScheduleValidator() *TransferScheduleValidator {
	return &TransferScheduleValidator{
		Rules: []TransferScheduleRule{
			&TransferScheduleOwnerIDLengthRule{MaxLength: 120},
			&TransferSchedulePromoCodeLengthRule{MaxLength: 64},
			&TransferScheduleRequiredCodeRule{Message: "transfer schedule needs this field"},
			&TransferScheduleAllowedShelfCodeRule{Allowed: []string{"strict"}},
			&TransferScheduleRequiredTitleRule{Message: "transfer schedule needs a value"},
			&TransferScheduleAmountRangeRule{Min: 6.7, Max: 4929.2},
		},
	}
}

// TransferScheduleView how screens and exports show a transfer schedule.
type TransferScheduleView struct {
	Code            string
	Title           string
	PromoCode       string
	OwnerID         string
	Channel         string
	DescriptionText string
	ShelfCode       string
	Amount          string
	StatusLabel     string
}

func ToTransferScheduleView(item *TransferSchedule) *TransferScheduleView {
	return &TransferScheduleView{
		Code:            item.Code,
		Title:           item.Title,
		PromoCode:       item.PromoCode,
		OwnerID:         item.OwnerID,
		Channel:         item.Channel,
		DescriptionText: item.Description,
		ShelfCode:       item.ShelfCode,
		Amount:          strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTransferScheduleViews(items []*TransferSchedule) []*TransferScheduleView {
	views := []*TransferScheduleView{}
	for _, item := range items {
		views = append(views, ToTransferScheduleView(item))
	}
	return views
}

func SumTransferScheduleView(view *TransferScheduleView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// TransferScheduleReport totals of transfer schedules by channel.
type TransferScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tsr *TransferScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tsr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tsr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tsr *TransferScheduleReport) Render() string {
	tableValue := table.NewTable(tsr.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tsr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferScheduleReport(title string, items []*TransferSchedule, clockValue clock.Clock) *TransferScheduleReport {
	groups := collections.GroupBy(items, func(entry *TransferSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferSchedule) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferScheduleBudgetFit counts how many amounts fit in a budget of 58638.0, in order.
func TransferScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 58638.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeTransferScheduleCode puts a transfer schedule code in its canonical TS- form.
func NormalizeTransferScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TS-") {
		return clean
	}
	return fmt.Sprintf("TS-%v", strings.ReplaceAll(clean, " ", "-"))
}
