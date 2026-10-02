package mapping

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationAgreementStatus where a localization agreement is in its life cycle.
type LocalizationAgreementStatus string

const (
	LocalizationAgreementStatusRequested LocalizationAgreementStatus = "requested"
	LocalizationAgreementStatusGranted   LocalizationAgreementStatus = "granted"
	LocalizationAgreementStatusRevoked   LocalizationAgreementStatus = "revoked"
	LocalizationAgreementStatusExpired   LocalizationAgreementStatus = "expired"
)

// LocalizationAgreement is the record of a localization agreement and its current status.
type LocalizationAgreement struct {
	Code       string
	Title      string
	Minimum    float64
	UpdatedAt  int
	Priority   int
	UnitPrice  float64
	WindowDays int
	Threshold  float64
	Quantity   int
	Status     LocalizationAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationAgreement) IsTerminal() bool {
	switch l.Status {
	case LocalizationAgreementStatusExpired:
		return true
	}
	return false
}

func (l *LocalizationAgreement) CanMoveTo(next LocalizationAgreementStatus) bool {
	switch l.Status {
	case LocalizationAgreementStatusRequested:
		return next == LocalizationAgreementStatusRevoked
	case LocalizationAgreementStatusGranted:
		switch next {
		case LocalizationAgreementStatusRevoked:
			return true
		}
		return false
	case LocalizationAgreementStatusRevoked:
		return next == LocalizationAgreementStatusExpired
	}
	return false
}

func (l *LocalizationAgreement) MoveTo(next LocalizationAgreementStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization agreement %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationAgreement) Label() string {
	return fmt.Sprintf("%v %v", "localization agreement", l.Code)
}

func (l *LocalizationAgreement) EffectiveVolume() float64 {
	return math.Round(float64(l.Quantity)*float64(l.WindowDays)*100) / 100
}

func (l *LocalizationAgreement) Copy() *LocalizationAgreement {
	return &LocalizationAgreement{
		Code:       l.Code,
		Title:      l.Title,
		Minimum:    l.Minimum,
		UpdatedAt:  l.UpdatedAt,
		Priority:   l.Priority,
		UnitPrice:  l.UnitPrice,
		WindowDays: l.WindowDays,
		Threshold:  l.Threshold,
		Quantity:   l.Quantity,
		Status:     l.Status,
	}
}

func (l *LocalizationAgreement) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLocalizationAgreement starts a localization agreement in status requested.
func NewLocalizationAgreement(code string, title string) *LocalizationAgreement {
	return &LocalizationAgreement{
		Code:       code,
		Title:      title,
		Minimum:    0.0,
		UpdatedAt:  0,
		Priority:   0,
		UnitPrice:  0.0,
		WindowDays: 0,
		Threshold:  0.0,
		Quantity:   0,
		Status:     LocalizationAgreementStatusRequested,
	}
}

// LocalizationAgreementRule is a rule a localization agreement must pass. Check returns its problems, or
// none.
type LocalizationAgreementRule interface {
	Check(item *LocalizationAgreement) []string
}

type LocalizationAgreementPriorityRangeRule struct {
	Min int
	Max int
}

var _ LocalizationAgreementRule = (*LocalizationAgreementPriorityRangeRule)(nil)

func (l *LocalizationAgreementPriorityRangeRule) Check(item *LocalizationAgreement) []string {
	value := item.Priority
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationAgreementRequiredCodeRule struct {
	Message string
}

var _ LocalizationAgreementRule = (*LocalizationAgreementRequiredCodeRule)(nil)

func (l *LocalizationAgreementRequiredCodeRule) Check(item *LocalizationAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationAgreementCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationAgreementRule = (*LocalizationAgreementCodeLengthRule)(nil)

func (l *LocalizationAgreementCodeLengthRule) Check(item *LocalizationAgreement) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationAgreementTitleLengthRule struct {
	MaxLength int
}

var _ LocalizationAgreementRule = (*LocalizationAgreementTitleLengthRule)(nil)

func (l *LocalizationAgreementTitleLengthRule) Check(item *LocalizationAgreement) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationAgreementRequiredTitleRule struct {
	Message string
}

var _ LocalizationAgreementRule = (*LocalizationAgreementRequiredTitleRule)(nil)

func (l *LocalizationAgreementRequiredTitleRule) Check(item *LocalizationAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LocalizationAgreementValidator runs every rule of a localization agreement.
type LocalizationAgreementValidator struct {
	Rules []LocalizationAgreementRule
}

func (l *LocalizationAgreementValidator) Validate(item *LocalizationAgreement) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationAgreementValidator) RequireValid(item *LocalizationAgreement) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationAgreementValidator) ValidateAll(items []*LocalizationAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationAgreementValidator() *LocalizationAgreementValidator {
	return &LocalizationAgreementValidator{
		Rules: []LocalizationAgreementRule{
			&LocalizationAgreementPriorityRangeRule{Min: 32, Max: 86400},
			&LocalizationAgreementRequiredCodeRule{Message: "localization agreement needs an entry"},
			&LocalizationAgreementCodeLengthRule{MaxLength: 1000},
			&LocalizationAgreementTitleLengthRule{MaxLength: 16},
			&LocalizationAgreementRequiredTitleRule{Message: "localization agreement needs an entry"},
		},
	}
}

// LocalizationAgreementReport totals of localization agreements by title.
type LocalizationAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationAgreementReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationAgreementReport(title string, items []*LocalizationAgreement, clockValue clock.Clock) *LocalizationAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &LocalizationAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeLocalizationAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LocalizationAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeLocalizationAgreement runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationAgreement() int {
	policy := retry.DefaultPolicy("localization-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
