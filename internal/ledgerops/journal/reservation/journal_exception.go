package reservation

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

// JournalExceptionStatus where a journal exception is in its life cycle.
type JournalExceptionStatus string

const (
	JournalExceptionStatusPlanned    JournalExceptionStatus = "planned"
	JournalExceptionStatusScheduled  JournalExceptionStatus = "scheduled"
	JournalExceptionStatusInProgress JournalExceptionStatus = "in_progress"
	JournalExceptionStatusCompleted  JournalExceptionStatus = "completed"
	JournalExceptionStatusCancelled  JournalExceptionStatus = "cancelled"
)

// JournalException is a journal exception. Its code is unique within a tenant.
type JournalException struct {
	Code      string
	Name      string
	PackSize  int
	Minimum   float64
	EndsAt    int
	ExpiresAt int
	UpdatedAt int
	SKU       string
	BatchSize int
	Status    JournalExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalException) IsTerminal() bool {
	switch j.Status {
	case JournalExceptionStatusCancelled:
		return true
	}
	return false
}

func (j *JournalException) CanMoveTo(next JournalExceptionStatus) bool {
	switch j.Status {
	case JournalExceptionStatusPlanned:
		return next == JournalExceptionStatusInProgress || next == JournalExceptionStatusCancelled
	case JournalExceptionStatusScheduled:
		return next == JournalExceptionStatusCompleted
	case JournalExceptionStatusInProgress:
		switch next {
		case JournalExceptionStatusCompleted:
			return true
		}
		return false
	case JournalExceptionStatusCompleted:
		return next == JournalExceptionStatusCancelled
	}
	return false
}

func (j *JournalException) MoveTo(next JournalExceptionStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal exception %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.EndsAt = int(time.Now().Unix())
	return nil
}

func (j *JournalException) Label() string {
	return fmt.Sprintf("%v %v", "journal exception", j.Code)
}

func (j *JournalException) EffectiveExposure() float64 {
	return math.Round(float64(j.ExpiresAt)*j.Minimum*100) / 100
}

func (j *JournalException) Copy() *JournalException {
	return &JournalException{
		Code:      j.Code,
		Name:      j.Name,
		PackSize:  j.PackSize,
		Minimum:   j.Minimum,
		EndsAt:    j.EndsAt,
		ExpiresAt: j.ExpiresAt,
		UpdatedAt: j.UpdatedAt,
		SKU:       j.SKU,
		BatchSize: j.BatchSize,
		Status:    j.Status,
	}
}

func (j *JournalException) GroupKey() string {
	return text.Normalize(j.Name)
}

// NewJournalException starts a journal exception in status planned.
func NewJournalException(code string, name string) *JournalException {
	return &JournalException{
		Code:      code,
		Name:      name,
		PackSize:  0,
		Minimum:   0.0,
		EndsAt:    0,
		ExpiresAt: 0,
		UpdatedAt: 0,
		SKU:       "",
		BatchSize: 0,
		Status:    JournalExceptionStatusPlanned,
	}
}

// JournalExceptionRule is a rule a journal exception must pass. Check returns its problems, or none.
type JournalExceptionRule interface {
	Check(item *JournalException) []string
}

type JournalExceptionNameLengthRule struct {
	MaxLength int
}

var _ JournalExceptionRule = (*JournalExceptionNameLengthRule)(nil)

func (j *JournalExceptionNameLengthRule) Check(item *JournalException) []string {
	size := len(item.Name)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalExceptionCodeLengthRule struct {
	MaxLength int
}

var _ JournalExceptionRule = (*JournalExceptionCodeLengthRule)(nil)

func (j *JournalExceptionCodeLengthRule) Check(item *JournalException) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalExceptionExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ JournalExceptionRule = (*JournalExceptionExpiresAtRangeRule)(nil)

func (j *JournalExceptionExpiresAtRangeRule) Check(item *JournalException) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, j.Max))
	}
	return problems
}

type JournalExceptionRequiredSKURule struct {
	Message string
}

var _ JournalExceptionRule = (*JournalExceptionRequiredSKURule)(nil)

func (j *JournalExceptionRequiredSKURule) Check(item *JournalException) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalExceptionRequiredNameRule struct {
	Message string
}

var _ JournalExceptionRule = (*JournalExceptionRequiredNameRule)(nil)

func (j *JournalExceptionRequiredNameRule) Check(item *JournalException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalExceptionValidator runs every rule of a journal exception.
type JournalExceptionValidator struct {
	Rules []JournalExceptionRule
}

func (j *JournalExceptionValidator) Validate(item *JournalException) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalExceptionValidator) RequireValid(item *JournalException) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalExceptionValidator) ValidateAll(items []*JournalException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalExceptionValidator() *JournalExceptionValidator {
	return &JournalExceptionValidator{
		Rules: []JournalExceptionRule{
			&JournalExceptionNameLengthRule{MaxLength: 16},
			&JournalExceptionCodeLengthRule{MaxLength: 255},
			&JournalExceptionExpiresAtRangeRule{Min: 64, Max: 255},
			&JournalExceptionRequiredSKURule{Message: "journal exception needs an entry"},
			&JournalExceptionRequiredNameRule{Message: "journal exception needs a value"},
		},
	}
}

// JournalExceptionReport totals of journal exceptions by name.
type JournalExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalExceptionReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalExceptionReport(title string, items []*JournalException, clockValue clock.Clock) *JournalExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &JournalExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeJournalExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// JournalExceptionBudgetFit counts how many amounts fit in a budget of 75999.0, in order.
func JournalExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75999.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeJournalException runs the default retry policy against a probe that succeeds late.
func ProbeJournalException() int {
	policy := retry.DefaultPolicy("journal-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
