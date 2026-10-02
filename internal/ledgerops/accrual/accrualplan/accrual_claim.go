package accrualplan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualClaimStatus where a accrual claim is in its life cycle.
type AccrualClaimStatus string

const (
	AccrualClaimStatusNew     AccrualClaimStatus = "new"
	AccrualClaimStatusQueued  AccrualClaimStatus = "queued"
	AccrualClaimStatusRunning AccrualClaimStatus = "running"
	AccrualClaimStatusDone    AccrualClaimStatus = "done"
	AccrualClaimStatusFailed  AccrualClaimStatus = "failed"
)

// AccrualClaim is one accrual claim, with what the planners need to act on it.
type AccrualClaim struct {
	Code       string
	Name       string
	Sequence   int
	FloorValue float64
	Locale     string
	Label      string
	Attributes map[string]string
	Unit       string
	StartsAt   int
	Summary    string
	Maximum    float64
	Status     AccrualClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualClaim) IsTerminal() bool {
	switch a.Status {
	case AccrualClaimStatusFailed:
		return true
	}
	return false
}

func (a *AccrualClaim) CanMoveTo(next AccrualClaimStatus) bool {
	switch a.Status {
	case AccrualClaimStatusNew:
		return next == AccrualClaimStatusQueued || next == AccrualClaimStatusFailed
	case AccrualClaimStatusQueued:
		return next == AccrualClaimStatusRunning || next == AccrualClaimStatusDone
	case AccrualClaimStatusRunning:
		switch next {
		case AccrualClaimStatusDone:
			return true
		}
		return false
	case AccrualClaimStatusDone:
		return next == AccrualClaimStatusFailed
	}
	return false
}

func (a *AccrualClaim) MoveTo(next AccrualClaimStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual claim %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.StartsAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualClaim) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual claim", a.Code)
}

func (a *AccrualClaim) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AccrualClaim) AdjustedLoad() float64 {
	return math.Round((a.FloorValue+float64(a.Sequence))*100) / 100
}

func (a *AccrualClaim) Copy() *AccrualClaim {
	return &AccrualClaim{
		Code:       a.Code,
		Name:       a.Name,
		Sequence:   a.Sequence,
		FloorValue: a.FloorValue,
		Locale:     a.Locale,
		Label:      a.Label,
		Attributes: a.Attributes,
		Unit:       a.Unit,
		StartsAt:   a.StartsAt,
		Summary:    a.Summary,
		Maximum:    a.Maximum,
		Status:     a.Status,
	}
}

func (a *AccrualClaim) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAccrualClaim starts a accrual claim in status new.
func NewAccrualClaim(code string, name string) *AccrualClaim {
	return &AccrualClaim{
		Code:       code,
		Name:       name,
		Sequence:   0,
		FloorValue: 0.0,
		Locale:     "",
		Label:      "",
		Attributes: map[string]string{},
		Unit:       "",
		StartsAt:   0,
		Summary:    "",
		Maximum:    0.0,
		Status:     AccrualClaimStatusNew,
	}
}

// AccrualClaimRule is a rule a accrual claim must pass. Check returns its problems, or none.
type AccrualClaimRule interface {
	Check(item *AccrualClaim) []string
}

type AccrualClaimFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualClaimRule = (*AccrualClaimFloorValueRangeRule)(nil)

func (a *AccrualClaimFloorValueRangeRule) Check(item *AccrualClaim) []string {
	value := item.FloorValue
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualClaimLocaleLengthRule struct {
	MaxLength int
}

var _ AccrualClaimRule = (*AccrualClaimLocaleLengthRule)(nil)

func (a *AccrualClaimLocaleLengthRule) Check(item *AccrualClaim) []string {
	size := len(item.Locale)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualClaimRequiredLabelRule struct {
	Message string
}

var _ AccrualClaimRule = (*AccrualClaimRequiredLabelRule)(nil)

func (a *AccrualClaimRequiredLabelRule) Check(item *AccrualClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualClaimStartsAtRangeRule struct {
	Min int
	Max int
}

var _ AccrualClaimRule = (*AccrualClaimStartsAtRangeRule)(nil)

func (a *AccrualClaimStartsAtRangeRule) Check(item *AccrualClaim) []string {
	value := item.StartsAt
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualClaimAllowedCodeRule struct {
	Allowed []string
}

var _ AccrualClaimRule = (*AccrualClaimAllowedCodeRule)(nil)

func (a *AccrualClaimAllowedCodeRule) Check(item *AccrualClaim) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type AccrualClaimNameLengthRule struct {
	MaxLength int
}

var _ AccrualClaimRule = (*AccrualClaimNameLengthRule)(nil)

func (a *AccrualClaimNameLengthRule) Check(item *AccrualClaim) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualClaimValidator runs every rule of a accrual claim.
type AccrualClaimValidator struct {
	Rules []AccrualClaimRule
}

func (a *AccrualClaimValidator) Validate(item *AccrualClaim) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualClaimValidator) RequireValid(item *AccrualClaim) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualClaimValidator) ValidateAll(items []*AccrualClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualClaimValidator() *AccrualClaimValidator {
	return &AccrualClaimValidator{
		Rules: []AccrualClaimRule{
			&AccrualClaimFloorValueRangeRule{Min: 7.7, Max: 3678.3},
			&AccrualClaimLocaleLengthRule{MaxLength: 255},
			&AccrualClaimRequiredLabelRule{Message: "accrual claim needs a value"},
			&AccrualClaimStartsAtRangeRule{Min: 80, Max: 1000},
			&AccrualClaimAllowedCodeRule{Allowed: []string{"primary", "default", "adaptive"}},
			&AccrualClaimNameLengthRule{MaxLength: 3600},
		},
	}
}

// AccrualClaimReport totals of accrual claims by locale.
type AccrualClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualClaimReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"locale", "count", "total", "share"})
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

func BuildAccrualClaimReport(title string, items []*AccrualClaim, clockValue clock.Clock) *AccrualClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &AccrualClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AccrualClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func AccrualClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAccrualClaimCode puts a accrual claim code in its canonical AC- form.
func NormalizeAccrualClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AC-") {
		return clean
	}
	return fmt.Sprintf("AC-%v", strings.ReplaceAll(clean, " ", "-"))
}
