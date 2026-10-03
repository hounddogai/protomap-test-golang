package segment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotAssignmentStatus where a pickup slot assignment is in its life cycle.
type PickupSlotAssignmentStatus string

const (
	PickupSlotAssignmentStatusPlanned    PickupSlotAssignmentStatus = "planned"
	PickupSlotAssignmentStatusScheduled  PickupSlotAssignmentStatus = "scheduled"
	PickupSlotAssignmentStatusInProgress PickupSlotAssignmentStatus = "in_progress"
	PickupSlotAssignmentStatusCompleted  PickupSlotAssignmentStatus = "completed"
	PickupSlotAssignmentStatusCancelled  PickupSlotAssignmentStatus = "cancelled"
)

// PickupSlotAssignment is the record of a pickup slot assignment and its current status.
type PickupSlotAssignment struct {
	Code      string
	Name      string
	Tags      []string
	Phone     string
	VendorID  string
	OwnerID   string
	ExpiresAt int
	Reviewer  string
	Status    PickupSlotAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotAssignment) IsTerminal() bool {
	switch p.Status {
	case PickupSlotAssignmentStatusCancelled:
		return true
	}
	return false
}

func (p *PickupSlotAssignment) CanMoveTo(next PickupSlotAssignmentStatus) bool {
	switch p.Status {
	case PickupSlotAssignmentStatusPlanned:
		return next == PickupSlotAssignmentStatusCancelled
	case PickupSlotAssignmentStatusScheduled:
		switch next {
		case PickupSlotAssignmentStatusInProgress:
			return true
		}
		return false
	case PickupSlotAssignmentStatusInProgress:
		return next == PickupSlotAssignmentStatusCompleted
	case PickupSlotAssignmentStatusCompleted:
		switch next {
		case PickupSlotAssignmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotAssignment) MoveTo(next PickupSlotAssignmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot assignment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotAssignment) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PickupSlotAssignment) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PickupSlotAssignment) MeasuredValue() float64 {
	return float64(p.ExpiresAt)
}

func (p *PickupSlotAssignment) Copy() *PickupSlotAssignment {
	return &PickupSlotAssignment{
		Code:      p.Code,
		Name:      p.Name,
		Tags:      p.Tags,
		Phone:     p.Phone,
		VendorID:  p.VendorID,
		OwnerID:   p.OwnerID,
		ExpiresAt: p.ExpiresAt,
		Reviewer:  p.Reviewer,
		Status:    p.Status,
	}
}

func (p *PickupSlotAssignment) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotAssignment starts a pickup slot assignment in status planned.
func NewPickupSlotAssignment(code string, name string) *PickupSlotAssignment {
	return &PickupSlotAssignment{
		Code:      code,
		Name:      name,
		Tags:      []string{},
		Phone:     "",
		VendorID:  "",
		OwnerID:   "",
		ExpiresAt: 0,
		Reviewer:  "",
		Status:    PickupSlotAssignmentStatusPlanned,
	}
}

// PickupSlotAssignmentReport totals of pickup slot assignments by name.
type PickupSlotAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotAssignmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPickupSlotAssignmentReport(title string, items []*PickupSlotAssignment, clockValue clock.Clock) *PickupSlotAssignmentReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotAssignment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePickupSlotAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePickupSlotAssignment runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotAssignment() int {
	policy := retry.DefaultPolicy("pickup-slot-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PickupSlotAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PickupSlotAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
