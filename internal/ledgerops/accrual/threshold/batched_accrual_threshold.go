// Package threshold holds the batched accrual threshold records of ledgerops's accrual work, and the rules,
// stores, and calculations around them.
package threshold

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

// BatchedAccrualThresholdStatus where a batched accrual threshold is in its life cycle.
type BatchedAccrualThresholdStatus string

const (
	BatchedAccrualThresholdStatusPlanned    BatchedAccrualThresholdStatus = "planned"
	BatchedAccrualThresholdStatusScheduled  BatchedAccrualThresholdStatus = "scheduled"
	BatchedAccrualThresholdStatusInProgress BatchedAccrualThresholdStatus = "in_progress"
	BatchedAccrualThresholdStatusCompleted  BatchedAccrualThresholdStatus = "completed"
	BatchedAccrualThresholdStatusCancelled  BatchedAccrualThresholdStatus = "cancelled"
)

// BatchedAccrualThreshold is a batched accrual threshold. Its code is unique within a tenant.
type BatchedAccrualThreshold struct {
	Code       string
	Name       string
	Country    string
	Attributes map[string]string
	Locale     string
	Revision   int
	Pinned     bool
	Rate       float64
	UpdatedAt  int
	Cost       float64
	Margin     float64
	Status     BatchedAccrualThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedAccrualThreshold) IsTerminal() bool {
	switch b.Status {
	case BatchedAccrualThresholdStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedAccrualThreshold) CanMoveTo(next BatchedAccrualThresholdStatus) bool {
	switch b.Status {
	case BatchedAccrualThresholdStatusPlanned:
		return next == BatchedAccrualThresholdStatusScheduled
	case BatchedAccrualThresholdStatusScheduled:
		return next == BatchedAccrualThresholdStatusInProgress
	case BatchedAccrualThresholdStatusInProgress:
		switch next {
		case BatchedAccrualThresholdStatusCompleted, BatchedAccrualThresholdStatusCancelled:
			return true
		}
		return false
	case BatchedAccrualThresholdStatusCompleted:
		return next == BatchedAccrualThresholdStatusCancelled
	}
	return false
}

func (b *BatchedAccrualThreshold) MoveTo(next BatchedAccrualThresholdStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched accrual threshold %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	b.Revision += 1
	return nil
}

func (b *BatchedAccrualThreshold) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Name)
}

func (b *BatchedAccrualThreshold) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedAccrualThreshold) NetTotal() float64 {
	return math.Round(b.Rate*b.Cost*100) / 100
}

func (b *BatchedAccrualThreshold) Copy() *BatchedAccrualThreshold {
	return &BatchedAccrualThreshold{
		Code:       b.Code,
		Name:       b.Name,
		Country:    b.Country,
		Attributes: b.Attributes,
		Locale:     b.Locale,
		Revision:   b.Revision,
		Pinned:     b.Pinned,
		Rate:       b.Rate,
		UpdatedAt:  b.UpdatedAt,
		Cost:       b.Cost,
		Margin:     b.Margin,
		Status:     b.Status,
	}
}

func (b *BatchedAccrualThreshold) GroupKey() string {
	return text.Normalize(b.Country)
}

// NewBatchedAccrualThreshold starts a batched accrual threshold in status planned.
func NewBatchedAccrualThreshold(code string, name string) *BatchedAccrualThreshold {
	return &BatchedAccrualThreshold{
		Code:       code,
		Name:       name,
		Country:    "",
		Attributes: map[string]string{},
		Locale:     "",
		Revision:   0,
		Pinned:     false,
		Rate:       0.0,
		UpdatedAt:  0,
		Cost:       0.0,
		Margin:     0.0,
		Status:     BatchedAccrualThresholdStatusPlanned,
	}
}

// BatchedAccrualThresholdRule is a rule a batched accrual threshold must pass. Check returns its problems, or
// none.
type BatchedAccrualThresholdRule interface {
	Check(item *BatchedAccrualThreshold) []string
}

type BatchedAccrualThresholdUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ BatchedAccrualThresholdRule = (*BatchedAccrualThresholdUpdatedAtRangeRule)(nil)

func (b *BatchedAccrualThresholdUpdatedAtRangeRule) Check(item *BatchedAccrualThreshold) []string {
	value := item.UpdatedAt
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedAccrualThresholdCostRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedAccrualThresholdRule = (*BatchedAccrualThresholdCostRangeRule)(nil)

func (b *BatchedAccrualThresholdCostRangeRule) Check(item *BatchedAccrualThreshold) []string {
	value := item.Cost
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedAccrualThresholdRequiredCountryRule struct {
	Message string
}

var _ BatchedAccrualThresholdRule = (*BatchedAccrualThresholdRequiredCountryRule)(nil)

func (b *BatchedAccrualThresholdRequiredCountryRule) Check(item *BatchedAccrualThreshold) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedAccrualThresholdNameLengthRule struct {
	MaxLength int
}

var _ BatchedAccrualThresholdRule = (*BatchedAccrualThresholdNameLengthRule)(nil)

func (b *BatchedAccrualThresholdNameLengthRule) Check(item *BatchedAccrualThreshold) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedAccrualThresholdValidator runs every rule of a batched accrual threshold.
type BatchedAccrualThresholdValidator struct {
	Rules []BatchedAccrualThresholdRule
}

func (b *BatchedAccrualThresholdValidator) Validate(item *BatchedAccrualThreshold) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BatchedAccrualThresholdValidator) RequireValid(item *BatchedAccrualThreshold) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedAccrualThresholdValidator) ValidateAll(items []*BatchedAccrualThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedAccrualThresholdValidator() *BatchedAccrualThresholdValidator {
	return &BatchedAccrualThresholdValidator{
		Rules: []BatchedAccrualThresholdRule{
			&BatchedAccrualThresholdUpdatedAtRangeRule{Min: 255, Max: 3600},
			&BatchedAccrualThresholdCostRangeRule{Min: 1.2, Max: 2866.4},
			&BatchedAccrualThresholdRequiredCountryRule{Message: "batched accrual threshold needs an entry"},
			&BatchedAccrualThresholdNameLengthRule{MaxLength: 32},
		},
	}
}

// BatchedAccrualThresholdView how screens and exports show a batched accrual threshold.
type BatchedAccrualThresholdView struct {
	Code        string
	Name        string
	CountryText string
	Locale      string
	Revision    string
	Pinned      string
	Rate        string
	UpdatedAt   string
	Cost        string
	Margin      string
	StatusLabel string
}

func ToBatchedAccrualThresholdView(item *BatchedAccrualThreshold) *BatchedAccrualThresholdView {
	return &BatchedAccrualThresholdView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 120),
		CountryText: item.Country,
		Locale:      text.Truncate(item.Locale, 80),
		Revision:    strconv.Itoa(item.Revision),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedAccrualThresholdViews(items []*BatchedAccrualThreshold) []*BatchedAccrualThresholdView {
	views := []*BatchedAccrualThresholdView{}
	for _, item := range items {
		views = append(views, ToBatchedAccrualThresholdView(item))
	}
	return views
}

func SumBatchedAccrualThresholdView(view *BatchedAccrualThresholdView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedRevision) + parsedRate + float64(parsedUpdatedAt), nil
}

// BatchedAccrualThresholdReport totals of batched accrual thresholds by country.
type BatchedAccrualThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedAccrualThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedAccrualThresholdReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedAccrualThresholdReport(title string, items []*BatchedAccrualThreshold, clockValue clock.Clock) *BatchedAccrualThresholdReport {
	groups := collections.GroupBy(items, func(entry *BatchedAccrualThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedAccrualThreshold) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedAccrualThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyBatchedAccrualThreshold names the band a batched accrual threshold score falls in.
func ClassifyBatchedAccrualThreshold(score float64) string {
	if score < 47.3 {
		return "low"
	}
	if score < 85.1 {
		return "high"
	}
	if score < 98.9 {
		return "minimal"
	}
	return "critical"
}

func BatchedAccrualThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeBatchedAccrualThresholdCode puts a batched accrual threshold code in its canonical BAT- form.
func NormalizeBatchedAccrualThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BAT-") {
		return clean
	}
	return fmt.Sprintf("BAT-%v", strings.ReplaceAll(clean, " ", "-"))
}
