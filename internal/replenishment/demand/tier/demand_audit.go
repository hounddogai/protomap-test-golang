package tier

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

// DemandAuditStatus where a demand audit is in its life cycle.
type DemandAuditStatus string

const (
	DemandAuditStatusOpen     DemandAuditStatus = "open"
	DemandAuditStatusInReview DemandAuditStatus = "in_review"
	DemandAuditStatusResolved DemandAuditStatus = "resolved"
	DemandAuditStatusReopened DemandAuditStatus = "reopened"
	DemandAuditStatusArchived DemandAuditStatus = "archived"
)

// DemandAudit is the record of a demand audit and its current status.
type DemandAudit struct {
	Code         string
	Label        string
	Aisle        string
	GraceDays    int
	Revision     int
	Visible      bool
	ContactEmail string
	Summary      string
	Weight       float64
	Status       DemandAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandAudit) IsTerminal() bool {
	switch d.Status {
	case DemandAuditStatusArchived:
		return true
	}
	return false
}

func (d *DemandAudit) CanMoveTo(next DemandAuditStatus) bool {
	switch d.Status {
	case DemandAuditStatusOpen:
		return next == DemandAuditStatusResolved || next == DemandAuditStatusArchived
	case DemandAuditStatusInReview:
		return next == DemandAuditStatusResolved
	case DemandAuditStatusResolved:
		switch next {
		case DemandAuditStatusReopened, DemandAuditStatusArchived:
			return true
		}
		return false
	case DemandAuditStatusReopened:
		return next == DemandAuditStatusArchived
	}
	return false
}

func (d *DemandAudit) MoveTo(next DemandAuditStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand audit %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DemandAudit) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "demand audit", d.Code)
}

func (d *DemandAudit) EffectiveValue() float64 {
	return math.Round((float64(d.Revision)-d.Weight)*100) / 100
}

func (d *DemandAudit) Copy() *DemandAudit {
	return &DemandAudit{
		Code:         d.Code,
		Label:        d.Label,
		Aisle:        d.Aisle,
		GraceDays:    d.GraceDays,
		Revision:     d.Revision,
		Visible:      d.Visible,
		ContactEmail: d.ContactEmail,
		Summary:      d.Summary,
		Weight:       d.Weight,
		Status:       d.Status,
	}
}

func (d *DemandAudit) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDemandAudit starts a demand audit in status open.
func NewDemandAudit(code string, label string) *DemandAudit {
	return &DemandAudit{
		Code:         code,
		Label:        label,
		Aisle:        "",
		GraceDays:    0,
		Revision:     0,
		Visible:      false,
		ContactEmail: "",
		Summary:      "",
		Weight:       0.0,
		Status:       DemandAuditStatusOpen,
	}
}

// DemandAuditRule is a rule a demand audit must pass. Check returns its problems, or none.
type DemandAuditRule interface {
	Check(item *DemandAudit) []string
}

type DemandAuditRequiredLabelRule struct {
	Message string
}

var _ DemandAuditRule = (*DemandAuditRequiredLabelRule)(nil)

func (d *DemandAuditRequiredLabelRule) Check(item *DemandAudit) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandAuditRequiredContactEmailRule struct {
	Message string
}

var _ DemandAuditRule = (*DemandAuditRequiredContactEmailRule)(nil)

func (d *DemandAuditRequiredContactEmailRule) Check(item *DemandAudit) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandAuditContactEmailLengthRule struct {
	MaxLength int
}

var _ DemandAuditRule = (*DemandAuditContactEmailLengthRule)(nil)

func (d *DemandAuditContactEmailLengthRule) Check(item *DemandAudit) []string {
	size := len(item.ContactEmail)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DemandAuditValidator runs every rule of a demand audit.
type DemandAuditValidator struct {
	Rules []DemandAuditRule
}

func (d *DemandAuditValidator) Validate(item *DemandAudit) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandAuditValidator) RequireValid(item *DemandAudit) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandAuditValidator) ValidateAll(items []*DemandAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandAuditValidator() *DemandAuditValidator {
	return &DemandAuditValidator{
		Rules: []DemandAuditRule{
			&DemandAuditRequiredLabelRule{Message: "demand audit needs a value"},
			&DemandAuditRequiredContactEmailRule{Message: "demand audit needs this field"},
			&DemandAuditContactEmailLengthRule{MaxLength: 1000},
		},
	}
}

// DemandAuditReport totals of demand audits by label.
type DemandAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandAuditReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDemandAuditReport(title string, items []*DemandAudit, clockValue clock.Clock) *DemandAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &DemandAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DemandAuditBudgetFit counts how many amounts fit in a budget of 3606.0, in order.
func DemandAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3606.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeDemandAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeDemandAuditCode puts a demand audit code in its canonical DA- form.
func NormalizeDemandAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DA-") {
		return clean
	}
	return fmt.Sprintf("DA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DemandAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
