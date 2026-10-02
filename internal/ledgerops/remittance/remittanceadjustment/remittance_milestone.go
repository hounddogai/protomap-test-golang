package remittanceadjustment

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceMilestoneStatus where a remittance milestone is in its life cycle.
type RemittanceMilestoneStatus string

const (
	RemittanceMilestoneStatusIdle     RemittanceMilestoneStatus = "idle"
	RemittanceMilestoneStatusWarming  RemittanceMilestoneStatus = "warming"
	RemittanceMilestoneStatusReady    RemittanceMilestoneStatus = "ready"
	RemittanceMilestoneStatusDraining RemittanceMilestoneStatus = "draining"
	RemittanceMilestoneStatusStopped  RemittanceMilestoneStatus = "stopped"
)

// RemittanceMilestone is a remittance milestone as the remittance team keeps it.
type RemittanceMilestone struct {
	Code    string
	Label   string
	Locale  string
	Country string
	Region  string
	SKU     string
	Amount  float64
	Status  RemittanceMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceMilestone) IsTerminal() bool {
	switch r.Status {
	case RemittanceMilestoneStatusStopped:
		return true
	}
	return false
}

func (r *RemittanceMilestone) CanMoveTo(next RemittanceMilestoneStatus) bool {
	switch r.Status {
	case RemittanceMilestoneStatusIdle:
		switch next {
		case RemittanceMilestoneStatusStopped:
			return true
		}
		return false
	case RemittanceMilestoneStatusWarming:
		switch next {
		case RemittanceMilestoneStatusStopped:
			return true
		}
		return false
	case RemittanceMilestoneStatusReady:
		switch next {
		case RemittanceMilestoneStatusDraining, RemittanceMilestoneStatusStopped:
			return true
		}
		return false
	case RemittanceMilestoneStatusDraining:
		switch next {
		case RemittanceMilestoneStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceMilestone) MoveTo(next RemittanceMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RemittanceMilestone) MeasuredValue() float64 {
	return r.Amount
}

func (r *RemittanceMilestone) Copy() *RemittanceMilestone {
	return &RemittanceMilestone{
		Code:    r.Code,
		Label:   r.Label,
		Locale:  r.Locale,
		Country: r.Country,
		Region:  r.Region,
		SKU:     r.SKU,
		Amount:  r.Amount,
		Status:  r.Status,
	}
}

func (r *RemittanceMilestone) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRemittanceMilestone starts a remittance milestone in status idle.
func NewRemittanceMilestone(code string, label string) *RemittanceMilestone {
	return &RemittanceMilestone{
		Code:    code,
		Label:   label,
		Locale:  "",
		Country: "",
		Region:  "",
		SKU:     "",
		Amount:  0.0,
		Status:  RemittanceMilestoneStatusIdle,
	}
}

// RemittanceMilestoneRule is a rule a remittance milestone must pass. Check returns its problems, or none.
type RemittanceMilestoneRule interface {
	Check(item *RemittanceMilestone) []string
}

type RemittanceMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ RemittanceMilestoneRule = (*RemittanceMilestoneLabelLengthRule)(nil)

func (r *RemittanceMilestoneLabelLengthRule) Check(item *RemittanceMilestone) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceMilestoneCodePrefixRule struct {
	Prefix string
}

var _ RemittanceMilestoneRule = (*RemittanceMilestoneCodePrefixRule)(nil)

func (r *RemittanceMilestoneCodePrefixRule) Check(item *RemittanceMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceMilestoneLocaleLengthRule struct {
	MaxLength int
}

var _ RemittanceMilestoneRule = (*RemittanceMilestoneLocaleLengthRule)(nil)

func (r *RemittanceMilestoneLocaleLengthRule) Check(item *RemittanceMilestone) []string {
	size := len(item.Locale)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceMilestoneCountryLengthRule struct {
	MaxLength int
}

var _ RemittanceMilestoneRule = (*RemittanceMilestoneCountryLengthRule)(nil)

func (r *RemittanceMilestoneCountryLengthRule) Check(item *RemittanceMilestone) []string {
	size := len(item.Country)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceMilestoneAllowedRegionRule struct {
	Allowed []string
}

var _ RemittanceMilestoneRule = (*RemittanceMilestoneAllowedRegionRule)(nil)

func (r *RemittanceMilestoneAllowedRegionRule) Check(item *RemittanceMilestone) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is unknown", item.Region)}
	}
	return []string{}
}

// RemittanceMilestoneValidator runs every rule of a remittance milestone.
type RemittanceMilestoneValidator struct {
	Rules []RemittanceMilestoneRule
}

func (r *RemittanceMilestoneValidator) Validate(item *RemittanceMilestone) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RemittanceMilestoneValidator) RequireValid(item *RemittanceMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceMilestoneValidator) ValidateAll(items []*RemittanceMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceMilestoneValidator() *RemittanceMilestoneValidator {
	return &RemittanceMilestoneValidator{
		Rules: []RemittanceMilestoneRule{
			&RemittanceMilestoneLabelLengthRule{MaxLength: 255},
			&RemittanceMilestoneCodePrefixRule{Prefix: "X"},
			&RemittanceMilestoneLocaleLengthRule{MaxLength: 32},
			&RemittanceMilestoneCountryLengthRule{MaxLength: 255},
			&RemittanceMilestoneAllowedRegionRule{Allowed: []string{"weighted"}},
		},
	}
}

// RemittanceMilestoneView how screens and exports show a remittance milestone.
type RemittanceMilestoneView struct {
	CodeText    string
	Label       string
	Locale      string
	Country     string
	Region      string
	SKU         string
	Amount      string
	StatusLabel string
}

func ToRemittanceMilestoneView(item *RemittanceMilestone) *RemittanceMilestoneView {
	return &RemittanceMilestoneView{
		CodeText:    text.Truncate(item.Code, 120),
		Label:       item.Label,
		Locale:      text.Truncate(item.Locale, 64),
		Country:     item.Country,
		Region:      item.Region,
		SKU:         item.SKU,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceMilestoneViews(items []*RemittanceMilestone) []*RemittanceMilestoneView {
	views := []*RemittanceMilestoneView{}
	for _, item := range items {
		views = append(views, ToRemittanceMilestoneView(item))
	}
	return views
}

func SumRemittanceMilestoneView(view *RemittanceMilestoneView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// RemittanceMilestoneReport totals of remittance milestones by locale.
type RemittanceMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceMilestoneReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceMilestoneReport(title string, items []*RemittanceMilestone, clockValue clock.Clock) *RemittanceMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &RemittanceMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRemittanceMilestoneCode puts a remittance milestone code in its canonical RM- form.
func NormalizeRemittanceMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RM-") {
		return clean
	}
	return fmt.Sprintf("RM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRemittanceMilestone names the band a remittance milestone score falls in.
func ClassifyRemittanceMilestone(score float64) string {
	if score < 15.7 {
		return "ok"
	}
	if score < 19.7 {
		return "critical"
	}
	return "minimal"
}
