// Package agreement holds the appointment agreement records of clienteling's appointment work, and the rules,
// stores, and calculations around them.
package agreement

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

// AppointmentAgreementStatus where a appointment agreement is in its life cycle.
type AppointmentAgreementStatus string

const (
	AppointmentAgreementStatusNew     AppointmentAgreementStatus = "new"
	AppointmentAgreementStatusQueued  AppointmentAgreementStatus = "queued"
	AppointmentAgreementStatusRunning AppointmentAgreementStatus = "running"
	AppointmentAgreementStatusDone    AppointmentAgreementStatus = "done"
	AppointmentAgreementStatusFailed  AppointmentAgreementStatus = "failed"
)

// AppointmentAgreement is a appointment agreement. Its code is unique within a tenant.
type AppointmentAgreement struct {
	Code        string
	Label       string
	Margin      float64
	Unit        string
	Title       string
	MarginRate  float64
	Visible     bool
	Ratio       float64
	Ceiling     float64
	Description string
	Status      AppointmentAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentAgreement) IsTerminal() bool {
	switch a.Status {
	case AppointmentAgreementStatusFailed:
		return true
	}
	return false
}

func (a *AppointmentAgreement) CanMoveTo(next AppointmentAgreementStatus) bool {
	switch a.Status {
	case AppointmentAgreementStatusNew:
		return next == AppointmentAgreementStatusQueued || next == AppointmentAgreementStatusFailed
	case AppointmentAgreementStatusQueued:
		switch next {
		case AppointmentAgreementStatusDone, AppointmentAgreementStatusFailed:
			return true
		}
		return false
	case AppointmentAgreementStatusRunning:
		return next == AppointmentAgreementStatusDone
	case AppointmentAgreementStatusDone:
		switch next {
		case AppointmentAgreementStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentAgreement) MoveTo(next AppointmentAgreementStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment agreement %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AppointmentAgreement) EffectiveExposure() float64 {
	return math.Round(a.Ratio*a.MarginRate*100) / 100
}

func (a *AppointmentAgreement) Copy() *AppointmentAgreement {
	return &AppointmentAgreement{
		Code:        a.Code,
		Label:       a.Label,
		Margin:      a.Margin,
		Unit:        a.Unit,
		Title:       a.Title,
		MarginRate:  a.MarginRate,
		Visible:     a.Visible,
		Ratio:       a.Ratio,
		Ceiling:     a.Ceiling,
		Description: a.Description,
		Status:      a.Status,
	}
}

func (a *AppointmentAgreement) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAppointmentAgreement starts a appointment agreement in status new.
func NewAppointmentAgreement(code string, label string) *AppointmentAgreement {
	return &AppointmentAgreement{
		Code:        code,
		Label:       label,
		Margin:      0.0,
		Unit:        "",
		Title:       "",
		MarginRate:  0.0,
		Visible:     false,
		Ratio:       0.0,
		Ceiling:     0.0,
		Description: "",
		Status:      AppointmentAgreementStatusNew,
	}
}

// AppointmentAgreementRule is a rule a appointment agreement must pass. Check returns its problems, or none.
type AppointmentAgreementRule interface {
	Check(item *AppointmentAgreement) []string
}

type AppointmentAgreementRequiredTitleRule struct {
	Message string
}

var _ AppointmentAgreementRule = (*AppointmentAgreementRequiredTitleRule)(nil)

func (a *AppointmentAgreementRequiredTitleRule) Check(item *AppointmentAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentAgreementRequiredLabelRule struct {
	Message string
}

var _ AppointmentAgreementRule = (*AppointmentAgreementRequiredLabelRule)(nil)

func (a *AppointmentAgreementRequiredLabelRule) Check(item *AppointmentAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentAgreementCodePrefixRule struct {
	Prefix string
}

var _ AppointmentAgreementRule = (*AppointmentAgreementCodePrefixRule)(nil)

func (a *AppointmentAgreementCodePrefixRule) Check(item *AppointmentAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AppointmentAgreementTitleLengthRule struct {
	MaxLength int
}

var _ AppointmentAgreementRule = (*AppointmentAgreementTitleLengthRule)(nil)

func (a *AppointmentAgreementTitleLengthRule) Check(item *AppointmentAgreement) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentAgreementMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentAgreementRule = (*AppointmentAgreementMarginRateRangeRule)(nil)

func (a *AppointmentAgreementMarginRateRangeRule) Check(item *AppointmentAgreement) []string {
	value := item.MarginRate
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, a.Max))
	}
	return problems
}

// AppointmentAgreementValidator runs every rule of a appointment agreement.
type AppointmentAgreementValidator struct {
	Rules []AppointmentAgreementRule
}

func (a *AppointmentAgreementValidator) Validate(item *AppointmentAgreement) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentAgreementValidator) RequireValid(item *AppointmentAgreement) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentAgreementValidator) ValidateAll(items []*AppointmentAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentAgreementValidator() *AppointmentAgreementValidator {
	return &AppointmentAgreementValidator{
		Rules: []AppointmentAgreementRule{
			&AppointmentAgreementRequiredTitleRule{Message: "appointment agreement needs this field"},
			&AppointmentAgreementRequiredLabelRule{Message: "appointment agreement needs an entry"},
			&AppointmentAgreementCodePrefixRule{Prefix: "X"},
			&AppointmentAgreementTitleLengthRule{MaxLength: 255},
			&AppointmentAgreementMarginRateRangeRule{Min: 4.7, Max: 3465.7},
		},
	}
}

// AppointmentAgreementReport totals of appointment agreements by unit.
type AppointmentAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentAgreementReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentAgreementReport(title string, items []*AppointmentAgreement, clockValue clock.Clock) *AppointmentAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &AppointmentAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AppointmentAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// AppointmentAgreementBudgetFit counts how many amounts fit in a budget of 92501.0, in order.
func AppointmentAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92501.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeAppointmentAgreementCode puts a appointment agreement code in its canonical AA- form.
func NormalizeAppointmentAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AA-") {
		return clean
	}
	return fmt.Sprintf("AA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AppointmentAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
