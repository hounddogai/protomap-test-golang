package mapping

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

// FeeBudgetStatus where a fee budget is in its life cycle.
type FeeBudgetStatus string

const (
	FeeBudgetStatusPlanned    FeeBudgetStatus = "planned"
	FeeBudgetStatusScheduled  FeeBudgetStatus = "scheduled"
	FeeBudgetStatusInProgress FeeBudgetStatus = "in_progress"
	FeeBudgetStatusCompleted  FeeBudgetStatus = "completed"
	FeeBudgetStatusCancelled  FeeBudgetStatus = "cancelled"
)

// FeeBudget is one fee budget, with what the planners need to act on it.
type FeeBudget struct {
	Code       string
	Label      string
	Checksum   string
	Budget     float64
	Channel    string
	FloorValue float64
	Ceiling    float64
	Active     bool
	Status     FeeBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeBudget) IsTerminal() bool {
	switch f.Status {
	case FeeBudgetStatusCancelled:
		return true
	}
	return false
}

func (f *FeeBudget) CanMoveTo(next FeeBudgetStatus) bool {
	switch f.Status {
	case FeeBudgetStatusPlanned:
		switch next {
		case FeeBudgetStatusScheduled:
			return true
		}
		return false
	case FeeBudgetStatusScheduled:
		switch next {
		case FeeBudgetStatusCompleted:
			return true
		}
		return false
	case FeeBudgetStatusInProgress:
		switch next {
		case FeeBudgetStatusCancelled:
			return true
		}
		return false
	case FeeBudgetStatusCompleted:
		return next == FeeBudgetStatusCancelled
	}
	return false
}

func (f *FeeBudget) MoveTo(next FeeBudgetStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee budget %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeBudget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FeeBudget) NetTotal() float64 {
	return math.Round((f.FloorValue+f.Budget)*100) / 100
}

func (f *FeeBudget) Copy() *FeeBudget {
	return &FeeBudget{
		Code:       f.Code,
		Label:      f.Label,
		Checksum:   f.Checksum,
		Budget:     f.Budget,
		Channel:    f.Channel,
		FloorValue: f.FloorValue,
		Ceiling:    f.Ceiling,
		Active:     f.Active,
		Status:     f.Status,
	}
}

func (f *FeeBudget) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFeeBudget starts a fee budget in status planned.
func NewFeeBudget(code string, label string) *FeeBudget {
	return &FeeBudget{
		Code:       code,
		Label:      label,
		Checksum:   "",
		Budget:     0.0,
		Channel:    "",
		FloorValue: 0.0,
		Ceiling:    0.0,
		Active:     false,
		Status:     FeeBudgetStatusPlanned,
	}
}

// FeeBudgetRule is a rule a fee budget must pass. Check returns its problems, or none.
type FeeBudgetRule interface {
	Check(item *FeeBudget) []string
}

type FeeBudgetCodePrefixRule struct {
	Prefix string
}

var _ FeeBudgetRule = (*FeeBudgetCodePrefixRule)(nil)

func (f *FeeBudgetCodePrefixRule) Check(item *FeeBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FeeBudgetCodeLengthRule struct {
	MaxLength int
}

var _ FeeBudgetRule = (*FeeBudgetCodeLengthRule)(nil)

func (f *FeeBudgetCodeLengthRule) Check(item *FeeBudget) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeBudgetCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ FeeBudgetRule = (*FeeBudgetCeilingRangeRule)(nil)

func (f *FeeBudgetCeilingRangeRule) Check(item *FeeBudget) []string {
	value := item.Ceiling
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FeeBudgetValidator runs every rule of a fee budget.
type FeeBudgetValidator struct {
	Rules []FeeBudgetRule
}

func (f *FeeBudgetValidator) Validate(item *FeeBudget) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeBudgetValidator) RequireValid(item *FeeBudget) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeBudgetValidator) ValidateAll(items []*FeeBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeBudgetValidator() *FeeBudgetValidator {
	return &FeeBudgetValidator{
		Rules: []FeeBudgetRule{
			&FeeBudgetCodePrefixRule{Prefix: "X"},
			&FeeBudgetCodeLengthRule{MaxLength: 80},
			&FeeBudgetCeilingRangeRule{Min: 4.6, Max: 3054.6},
		},
	}
}

// FeeBudgetView how screens and exports show a fee budget.
type FeeBudgetView struct {
	Code        string
	LabelText   string
	Checksum    string
	Budget      string
	Channel     string
	FloorValue  string
	Ceiling     string
	ActiveText  string
	StatusLabel string
}

func ToFeeBudgetView(item *FeeBudget) *FeeBudgetView {
	return &FeeBudgetView{
		Code:        text.Truncate(item.Code, 40),
		LabelText:   item.Label,
		Checksum:    item.Checksum,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Channel:     item.Channel,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeBudgetViews(items []*FeeBudget) []*FeeBudgetView {
	views := []*FeeBudgetView{}
	for _, item := range items {
		views = append(views, ToFeeBudgetView(item))
	}
	return views
}

func SumFeeBudgetView(view *FeeBudgetView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedBudget + parsedFloorValue + parsedCeiling, nil
}

// FeeBudgetReport totals of fee budgets by channel.
type FeeBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeBudgetReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeBudgetReport(title string, items []*FeeBudget, clockValue clock.Clock) *FeeBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &FeeBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyFeeBudget names the band a fee budget score falls in.
func ClassifyFeeBudget(score float64) string {
	if score < 1.5 {
		return "watch"
	}
	if score < 18.5 {
		return "medium"
	}
	if score < 32.9 {
		return "ok"
	}
	if score < 67.9 {
		return "low"
	}
	return "elevated"
}

// NormalizeFeeBudgetCode puts a fee budget code in its canonical FB- form.
func NormalizeFeeBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FB-") {
		return clean
	}
	return fmt.Sprintf("FB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFeeBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FeeBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
