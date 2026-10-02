package template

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

// ManualElasticityNoticeStatus where a manual elasticity notice is in its life cycle.
type ManualElasticityNoticeStatus string

const (
	ManualElasticityNoticeStatusDraft     ManualElasticityNoticeStatus = "draft"
	ManualElasticityNoticeStatusPending   ManualElasticityNoticeStatus = "pending"
	ManualElasticityNoticeStatusActive    ManualElasticityNoticeStatus = "active"
	ManualElasticityNoticeStatusSuspended ManualElasticityNoticeStatus = "suspended"
	ManualElasticityNoticeStatusClosed    ManualElasticityNoticeStatus = "closed"
)

// ManualElasticityNotice is a manual elasticity notice as the elasticity team keeps it.
type ManualElasticityNotice struct {
	Code      string
	Name      string
	Archived  bool
	Retries   int
	Budget    float64
	OwnerID   string
	ExpiresAt int
	Priority  int
	Amount    float64
	Reviewer  string
	Margin    float64
	Status    ManualElasticityNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualElasticityNotice) IsTerminal() bool {
	switch m.Status {
	case ManualElasticityNoticeStatusClosed:
		return true
	}
	return false
}

func (m *ManualElasticityNotice) CanMoveTo(next ManualElasticityNoticeStatus) bool {
	switch m.Status {
	case ManualElasticityNoticeStatusDraft:
		switch next {
		case ManualElasticityNoticeStatusActive, ManualElasticityNoticeStatusClosed:
			return true
		}
		return false
	case ManualElasticityNoticeStatusPending:
		return next == ManualElasticityNoticeStatusClosed
	case ManualElasticityNoticeStatusActive:
		return next == ManualElasticityNoticeStatusClosed
	case ManualElasticityNoticeStatusSuspended:
		switch next {
		case ManualElasticityNoticeStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (m *ManualElasticityNotice) MoveTo(next ManualElasticityNoticeStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual elasticity notice %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *ManualElasticityNotice) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Name)
}

func (m *ManualElasticityNotice) EffectiveValue() float64 {
	return math.Round((float64(m.Retries)+m.Margin)*100) / 100
}

func (m *ManualElasticityNotice) Copy() *ManualElasticityNotice {
	return &ManualElasticityNotice{
		Code:      m.Code,
		Name:      m.Name,
		Archived:  m.Archived,
		Retries:   m.Retries,
		Budget:    m.Budget,
		OwnerID:   m.OwnerID,
		ExpiresAt: m.ExpiresAt,
		Priority:  m.Priority,
		Amount:    m.Amount,
		Reviewer:  m.Reviewer,
		Margin:    m.Margin,
		Status:    m.Status,
	}
}

func (m *ManualElasticityNotice) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualElasticityNotice starts a manual elasticity notice in status draft.
func NewManualElasticityNotice(code string, name string) *ManualElasticityNotice {
	return &ManualElasticityNotice{
		Code:      code,
		Name:      name,
		Archived:  false,
		Retries:   0,
		Budget:    0.0,
		OwnerID:   "",
		ExpiresAt: 0,
		Priority:  0,
		Amount:    0.0,
		Reviewer:  "",
		Margin:    0.0,
		Status:    ManualElasticityNoticeStatusDraft,
	}
}

// ManualElasticityNoticeRule is a rule a manual elasticity notice must pass. Check returns its problems, or
// none.
type ManualElasticityNoticeRule interface {
	Check(item *ManualElasticityNotice) []string
}

type ManualElasticityNoticePriorityRangeRule struct {
	Min int
	Max int
}

var _ ManualElasticityNoticeRule = (*ManualElasticityNoticePriorityRangeRule)(nil)

func (m *ManualElasticityNoticePriorityRangeRule) Check(item *ManualElasticityNotice) []string {
	value := item.Priority
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualElasticityNoticeCodeLengthRule struct {
	MaxLength int
}

var _ ManualElasticityNoticeRule = (*ManualElasticityNoticeCodeLengthRule)(nil)

func (m *ManualElasticityNoticeCodeLengthRule) Check(item *ManualElasticityNotice) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualElasticityNoticeRequiredReviewerRule struct {
	Message string
}

var _ ManualElasticityNoticeRule = (*ManualElasticityNoticeRequiredReviewerRule)(nil)

func (m *ManualElasticityNoticeRequiredReviewerRule) Check(item *ManualElasticityNotice) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualElasticityNoticeValidator runs every rule of a manual elasticity notice.
type ManualElasticityNoticeValidator struct {
	Rules []ManualElasticityNoticeRule
}

func (m *ManualElasticityNoticeValidator) Validate(item *ManualElasticityNotice) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualElasticityNoticeValidator) RequireValid(item *ManualElasticityNotice) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualElasticityNoticeValidator) ValidateAll(items []*ManualElasticityNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualElasticityNoticeValidator() *ManualElasticityNoticeValidator {
	return &ManualElasticityNoticeValidator{
		Rules: []ManualElasticityNoticeRule{
			&ManualElasticityNoticePriorityRangeRule{Min: 120, Max: 86400},
			&ManualElasticityNoticeCodeLengthRule{MaxLength: 1000},
			&ManualElasticityNoticeRequiredReviewerRule{Message: "manual elasticity notice needs this field"},
		},
	}
}

// ManualElasticityNoticeReport totals of manual elasticity notices by name.
type ManualElasticityNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualElasticityNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualElasticityNoticeReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualElasticityNoticeReport(title string, items []*ManualElasticityNotice, clockValue clock.Clock) *ManualElasticityNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &ManualElasticityNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeManualElasticityNoticeCode puts a manual elasticity notice code in its canonical MEN- form.
func NormalizeManualElasticityNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MEN-") {
		return clean
	}
	return fmt.Sprintf("MEN-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeManualElasticityNotice runs the default retry policy against a probe that succeeds late.
func ProbeManualElasticityNotice() int {
	policy := retry.DefaultPolicy("manual-elasticity-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualElasticityNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
