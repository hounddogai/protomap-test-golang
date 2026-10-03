package score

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

// ManualPromoPlanScoreStatus where a manual promo plan score is in its life cycle.
type ManualPromoPlanScoreStatus string

const (
	ManualPromoPlanScoreStatusOpen     ManualPromoPlanScoreStatus = "open"
	ManualPromoPlanScoreStatusInReview ManualPromoPlanScoreStatus = "in_review"
	ManualPromoPlanScoreStatusResolved ManualPromoPlanScoreStatus = "resolved"
	ManualPromoPlanScoreStatusReopened ManualPromoPlanScoreStatus = "reopened"
	ManualPromoPlanScoreStatusArchived ManualPromoPlanScoreStatus = "archived"
)

// ManualPromoPlanScore is a manual promo plan score as the promo plan team keeps it.
type ManualPromoPlanScore struct {
	Code      string
	Name      string
	Cost      float64
	PromoCode string
	UnitPrice float64
	Approved  bool
	Visible   bool
	Notes     string
	Channel   string
	ExpiresAt int
	Status    ManualPromoPlanScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPromoPlanScore) IsTerminal() bool {
	switch m.Status {
	case ManualPromoPlanScoreStatusArchived:
		return true
	}
	return false
}

func (m *ManualPromoPlanScore) CanMoveTo(next ManualPromoPlanScoreStatus) bool {
	switch m.Status {
	case ManualPromoPlanScoreStatusOpen:
		switch next {
		case ManualPromoPlanScoreStatusResolved, ManualPromoPlanScoreStatusReopened:
			return true
		}
		return false
	case ManualPromoPlanScoreStatusInReview:
		return next == ManualPromoPlanScoreStatusReopened || next == ManualPromoPlanScoreStatusArchived
	case ManualPromoPlanScoreStatusResolved:
		return next == ManualPromoPlanScoreStatusArchived
	case ManualPromoPlanScoreStatusReopened:
		return next == ManualPromoPlanScoreStatusArchived
	}
	return false
}

func (m *ManualPromoPlanScore) MoveTo(next ManualPromoPlanScoreStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual promo plan score %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *ManualPromoPlanScore) Label() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Name)
}

func (m *ManualPromoPlanScore) WeightedLoad() float64 {
	return math.Round(m.UnitPrice*float64(m.ExpiresAt)*100) / 100
}

func (m *ManualPromoPlanScore) Copy() *ManualPromoPlanScore {
	return &ManualPromoPlanScore{
		Code:      m.Code,
		Name:      m.Name,
		Cost:      m.Cost,
		PromoCode: m.PromoCode,
		UnitPrice: m.UnitPrice,
		Approved:  m.Approved,
		Visible:   m.Visible,
		Notes:     m.Notes,
		Channel:   m.Channel,
		ExpiresAt: m.ExpiresAt,
		Status:    m.Status,
	}
}

func (m *ManualPromoPlanScore) GroupKey() string {
	return text.Normalize(m.Channel)
}

// NewManualPromoPlanScore starts a manual promo plan score in status open.
func NewManualPromoPlanScore(code string, name string) *ManualPromoPlanScore {
	return &ManualPromoPlanScore{
		Code:      code,
		Name:      name,
		Cost:      0.0,
		PromoCode: "",
		UnitPrice: 0.0,
		Approved:  false,
		Visible:   false,
		Notes:     "",
		Channel:   "",
		ExpiresAt: 0,
		Status:    ManualPromoPlanScoreStatusOpen,
	}
}

// ManualPromoPlanScoreRule is a rule a manual promo plan score must pass. Check returns its problems, or
// none.
type ManualPromoPlanScoreRule interface {
	Check(item *ManualPromoPlanScore) []string
}

type ManualPromoPlanScoreNameLengthRule struct {
	MaxLength int
}

var _ ManualPromoPlanScoreRule = (*ManualPromoPlanScoreNameLengthRule)(nil)

func (m *ManualPromoPlanScoreNameLengthRule) Check(item *ManualPromoPlanScore) []string {
	size := len(item.Name)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualPromoPlanScorePromoCodeLengthRule struct {
	MaxLength int
}

var _ ManualPromoPlanScoreRule = (*ManualPromoPlanScorePromoCodeLengthRule)(nil)

func (m *ManualPromoPlanScorePromoCodeLengthRule) Check(item *ManualPromoPlanScore) []string {
	size := len(item.PromoCode)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualPromoPlanScoreApprovedGuardRule struct {
	Limit float64
}

var _ ManualPromoPlanScoreRule = (*ManualPromoPlanScoreApprovedGuardRule)(nil)

func (m *ManualPromoPlanScoreApprovedGuardRule) Check(item *ManualPromoPlanScore) []string {
	if item.Approved && item.Cost > m.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while approved", item.Cost, m.Limit)}
	}
	return []string{}
}

type ManualPromoPlanScoreCodePrefixRule struct {
	Prefix string
}

var _ ManualPromoPlanScoreRule = (*ManualPromoPlanScoreCodePrefixRule)(nil)

func (m *ManualPromoPlanScoreCodePrefixRule) Check(item *ManualPromoPlanScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualPromoPlanScoreRequiredNameRule struct {
	Message string
}

var _ ManualPromoPlanScoreRule = (*ManualPromoPlanScoreRequiredNameRule)(nil)

func (m *ManualPromoPlanScoreRequiredNameRule) Check(item *ManualPromoPlanScore) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPromoPlanScoreCostRangeRule struct {
	Min float64
	Max float64
}

var _ ManualPromoPlanScoreRule = (*ManualPromoPlanScoreCostRangeRule)(nil)

func (m *ManualPromoPlanScoreCostRangeRule) Check(item *ManualPromoPlanScore) []string {
	value := item.Cost
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

// ManualPromoPlanScoreValidator runs every rule of a manual promo plan score.
type ManualPromoPlanScoreValidator struct {
	Rules []ManualPromoPlanScoreRule
}

func (m *ManualPromoPlanScoreValidator) Validate(item *ManualPromoPlanScore) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualPromoPlanScoreValidator) RequireValid(item *ManualPromoPlanScore) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualPromoPlanScoreValidator) ValidateAll(items []*ManualPromoPlanScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualPromoPlanScoreValidator() *ManualPromoPlanScoreValidator {
	return &ManualPromoPlanScoreValidator{
		Rules: []ManualPromoPlanScoreRule{
			&ManualPromoPlanScoreNameLengthRule{MaxLength: 120},
			&ManualPromoPlanScorePromoCodeLengthRule{MaxLength: 16},
			&ManualPromoPlanScoreApprovedGuardRule{Limit: 2.5},
			&ManualPromoPlanScoreCodePrefixRule{Prefix: "REF"},
			&ManualPromoPlanScoreRequiredNameRule{Message: "manual promo plan score needs an entry"},
			&ManualPromoPlanScoreCostRangeRule{Min: 5.7, Max: 4932.9},
		},
	}
}

// ManualPromoPlanScoreReport totals of manual promo plan scores by channel.
type ManualPromoPlanScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualPromoPlanScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualPromoPlanScoreReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"channel", "count", "total", "share"})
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

func BuildManualPromoPlanScoreReport(title string, items []*ManualPromoPlanScore, clockValue clock.Clock) *ManualPromoPlanScoreReport {
	groups := collections.GroupBy(items, func(entry *ManualPromoPlanScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualPromoPlanScore) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualPromoPlanScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyManualPromoPlanScore names the band a manual promo plan score score falls in.
func ClassifyManualPromoPlanScore(scoreValue float64) string {
	if scoreValue < 11.9 {
		return "critical"
	}
	if scoreValue < 45.5 {
		return "low"
	}
	return "elevated"
}

func ManualPromoPlanScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
