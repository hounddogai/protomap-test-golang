package slot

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

// RegionalPreferenceCheckpointStatus where a regional preference checkpoint is in its life cycle.
type RegionalPreferenceCheckpointStatus string

const (
	RegionalPreferenceCheckpointStatusProposed  RegionalPreferenceCheckpointStatus = "proposed"
	RegionalPreferenceCheckpointStatusApproved  RegionalPreferenceCheckpointStatus = "approved"
	RegionalPreferenceCheckpointStatusRejected  RegionalPreferenceCheckpointStatus = "rejected"
	RegionalPreferenceCheckpointStatusWithdrawn RegionalPreferenceCheckpointStatus = "withdrawn"
)

// RegionalPreferenceCheckpoint is the record of a regional preference checkpoint and its current status.
type RegionalPreferenceCheckpoint struct {
	Code        string
	Label       string
	UpdatedAt   int
	Priority    int
	Sequence    int
	Description string
	Phone       string
	TaxCode     string
	Status      RegionalPreferenceCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalPreferenceCheckpoint) IsTerminal() bool {
	switch r.Status {
	case RegionalPreferenceCheckpointStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalPreferenceCheckpoint) CanMoveTo(next RegionalPreferenceCheckpointStatus) bool {
	switch r.Status {
	case RegionalPreferenceCheckpointStatusProposed:
		return next == RegionalPreferenceCheckpointStatusRejected || next == RegionalPreferenceCheckpointStatusWithdrawn
	case RegionalPreferenceCheckpointStatusApproved:
		switch next {
		case RegionalPreferenceCheckpointStatusRejected:
			return true
		}
		return false
	case RegionalPreferenceCheckpointStatusRejected:
		return next == RegionalPreferenceCheckpointStatusWithdrawn
	}
	return false
}

func (r *RegionalPreferenceCheckpoint) MoveTo(next RegionalPreferenceCheckpointStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional preference checkpoint %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalPreferenceCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional preference checkpoint", r.Code)
}

func (r *RegionalPreferenceCheckpoint) NetVolume() float64 {
	return math.Round((float64(r.Sequence)-float64(r.UpdatedAt))*100) / 100
}

func (r *RegionalPreferenceCheckpoint) Copy() *RegionalPreferenceCheckpoint {
	return &RegionalPreferenceCheckpoint{
		Code:        r.Code,
		Label:       r.Label,
		UpdatedAt:   r.UpdatedAt,
		Priority:    r.Priority,
		Sequence:    r.Sequence,
		Description: r.Description,
		Phone:       r.Phone,
		TaxCode:     r.TaxCode,
		Status:      r.Status,
	}
}

func (r *RegionalPreferenceCheckpoint) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalPreferenceCheckpoint starts a regional preference checkpoint in status proposed.
func NewRegionalPreferenceCheckpoint(code string, label string) *RegionalPreferenceCheckpoint {
	return &RegionalPreferenceCheckpoint{
		Code:        code,
		Label:       label,
		UpdatedAt:   0,
		Priority:    0,
		Sequence:    0,
		Description: "",
		Phone:       "",
		TaxCode:     "",
		Status:      RegionalPreferenceCheckpointStatusProposed,
	}
}

// RegionalPreferenceCheckpointRule is a rule a regional preference checkpoint must pass. Check returns its
// problems, or none.
type RegionalPreferenceCheckpointRule interface {
	Check(item *RegionalPreferenceCheckpoint) []string
}

type RegionalPreferenceCheckpointPhoneLengthRule struct {
	MaxLength int
}

var _ RegionalPreferenceCheckpointRule = (*RegionalPreferenceCheckpointPhoneLengthRule)(nil)

func (r *RegionalPreferenceCheckpointPhoneLengthRule) Check(item *RegionalPreferenceCheckpoint) []string {
	size := len(item.Phone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalPreferenceCheckpointUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RegionalPreferenceCheckpointRule = (*RegionalPreferenceCheckpointUpdatedAtRangeRule)(nil)

func (r *RegionalPreferenceCheckpointUpdatedAtRangeRule) Check(item *RegionalPreferenceCheckpoint) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalPreferenceCheckpointRequiredCodeRule struct {
	Message string
}

var _ RegionalPreferenceCheckpointRule = (*RegionalPreferenceCheckpointRequiredCodeRule)(nil)

func (r *RegionalPreferenceCheckpointRequiredCodeRule) Check(item *RegionalPreferenceCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalPreferenceCheckpointValidator runs every rule of a regional preference checkpoint.
type RegionalPreferenceCheckpointValidator struct {
	Rules []RegionalPreferenceCheckpointRule
}

func (r *RegionalPreferenceCheckpointValidator) Validate(item *RegionalPreferenceCheckpoint) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalPreferenceCheckpointValidator) RequireValid(item *RegionalPreferenceCheckpoint) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalPreferenceCheckpointValidator) ValidateAll(items []*RegionalPreferenceCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalPreferenceCheckpointValidator() *RegionalPreferenceCheckpointValidator {
	return &RegionalPreferenceCheckpointValidator{
		Rules: []RegionalPreferenceCheckpointRule{
			&RegionalPreferenceCheckpointPhoneLengthRule{MaxLength: 3600},
			&RegionalPreferenceCheckpointUpdatedAtRangeRule{Min: 32, Max: 3600},
			&RegionalPreferenceCheckpointRequiredCodeRule{
				Message: "regional preference checkpoint needs a value",
			},
		},
	}
}

// RegionalPreferenceCheckpointReport totals of regional preference checkpoints by label.
type RegionalPreferenceCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalPreferenceCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalPreferenceCheckpointReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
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

func BuildRegionalPreferenceCheckpointReport(title string, items []*RegionalPreferenceCheckpoint, clockValue clock.Clock) *RegionalPreferenceCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &RegionalPreferenceCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalPreferenceCheckpointBudgetFit counts how many amounts fit in a budget of 76215.0, in order.
func RegionalPreferenceCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 76215.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalPreferenceCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
