package schedule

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

// BatchedWishlistSlotStatus where a batched wishlist slot is in its life cycle.
type BatchedWishlistSlotStatus string

const (
	BatchedWishlistSlotStatusPlanned    BatchedWishlistSlotStatus = "planned"
	BatchedWishlistSlotStatusScheduled  BatchedWishlistSlotStatus = "scheduled"
	BatchedWishlistSlotStatusInProgress BatchedWishlistSlotStatus = "in_progress"
	BatchedWishlistSlotStatusCompleted  BatchedWishlistSlotStatus = "completed"
	BatchedWishlistSlotStatusCancelled  BatchedWishlistSlotStatus = "cancelled"
)

// BatchedWishlistSlot is the record of a batched wishlist slot and its current status.
type BatchedWishlistSlot struct {
	Code       string
	Name       string
	Brand      string
	Segment    string
	FloorValue float64
	Status     BatchedWishlistSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedWishlistSlot) IsTerminal() bool {
	switch b.Status {
	case BatchedWishlistSlotStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedWishlistSlot) CanMoveTo(next BatchedWishlistSlotStatus) bool {
	switch b.Status {
	case BatchedWishlistSlotStatusPlanned:
		return next == BatchedWishlistSlotStatusScheduled || next == BatchedWishlistSlotStatusInProgress
	case BatchedWishlistSlotStatusScheduled:
		return next == BatchedWishlistSlotStatusCompleted
	case BatchedWishlistSlotStatusInProgress:
		return next == BatchedWishlistSlotStatusCompleted || next == BatchedWishlistSlotStatusCancelled
	case BatchedWishlistSlotStatusCompleted:
		switch next {
		case BatchedWishlistSlotStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedWishlistSlot) MoveTo(next BatchedWishlistSlotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched wishlist slot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedWishlistSlot) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Name)
}

func (b *BatchedWishlistSlot) MeasuredValue() float64 {
	return b.FloorValue
}

func (b *BatchedWishlistSlot) Copy() *BatchedWishlistSlot {
	return &BatchedWishlistSlot{
		Code:       b.Code,
		Name:       b.Name,
		Brand:      b.Brand,
		Segment:    b.Segment,
		FloorValue: b.FloorValue,
		Status:     b.Status,
	}
}

func (b *BatchedWishlistSlot) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBatchedWishlistSlot starts a batched wishlist slot in status planned.
func NewBatchedWishlistSlot(code string, name string) *BatchedWishlistSlot {
	return &BatchedWishlistSlot{
		Code:       code,
		Name:       name,
		Brand:      "",
		Segment:    "",
		FloorValue: 0.0,
		Status:     BatchedWishlistSlotStatusPlanned,
	}
}

// BatchedWishlistSlotRule is a rule a batched wishlist slot must pass. Check returns its problems, or none.
type BatchedWishlistSlotRule interface {
	Check(item *BatchedWishlistSlot) []string
}

type BatchedWishlistSlotRequiredBrandRule struct {
	Message string
}

var _ BatchedWishlistSlotRule = (*BatchedWishlistSlotRequiredBrandRule)(nil)

func (b *BatchedWishlistSlotRequiredBrandRule) Check(item *BatchedWishlistSlot) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedWishlistSlotFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedWishlistSlotRule = (*BatchedWishlistSlotFloorValueRangeRule)(nil)

func (b *BatchedWishlistSlotFloorValueRangeRule) Check(item *BatchedWishlistSlot) []string {
	value := item.FloorValue
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedWishlistSlotRequiredSegmentRule struct {
	Message string
}

var _ BatchedWishlistSlotRule = (*BatchedWishlistSlotRequiredSegmentRule)(nil)

func (b *BatchedWishlistSlotRequiredSegmentRule) Check(item *BatchedWishlistSlot) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedWishlistSlotValidator runs every rule of a batched wishlist slot.
type BatchedWishlistSlotValidator struct {
	Rules []BatchedWishlistSlotRule
}

func (b *BatchedWishlistSlotValidator) Validate(item *BatchedWishlistSlot) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedWishlistSlotValidator) RequireValid(item *BatchedWishlistSlot) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedWishlistSlotValidator) ValidateAll(items []*BatchedWishlistSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedWishlistSlotValidator() *BatchedWishlistSlotValidator {
	return &BatchedWishlistSlotValidator{
		Rules: []BatchedWishlistSlotRule{
			&BatchedWishlistSlotRequiredBrandRule{Message: "batched wishlist slot needs a value"},
			&BatchedWishlistSlotFloorValueRangeRule{Min: 0.4, Max: 206.3},
			&BatchedWishlistSlotRequiredSegmentRule{Message: "batched wishlist slot needs a value"},
		},
	}
}

// BatchedWishlistSlotReport totals of batched wishlist slots by segment.
type BatchedWishlistSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedWishlistSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedWishlistSlotReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"segment", "count", "total", "share"})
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

func BuildBatchedWishlistSlotReport(title string, items []*BatchedWishlistSlot, clockValue clock.Clock) *BatchedWishlistSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &BatchedWishlistSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func BatchedWishlistSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.15
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BatchedWishlistSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// NormalizeBatchedWishlistSlotCode puts a batched wishlist slot code in its canonical BWS- form.
func NormalizeBatchedWishlistSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BWS-") {
		return clean
	}
	return fmt.Sprintf("BWS-%v", strings.ReplaceAll(clean, " ", "-"))
}
