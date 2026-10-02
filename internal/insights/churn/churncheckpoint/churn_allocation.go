package churncheckpoint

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

// ChurnAllocationStatus where a churn allocation is in its life cycle.
type ChurnAllocationStatus string

const (
	ChurnAllocationStatusProposed  ChurnAllocationStatus = "proposed"
	ChurnAllocationStatusApproved  ChurnAllocationStatus = "approved"
	ChurnAllocationStatusRejected  ChurnAllocationStatus = "rejected"
	ChurnAllocationStatusWithdrawn ChurnAllocationStatus = "withdrawn"
)

// ChurnAllocation is one churn allocation, with what the planners need to act on it.
type ChurnAllocation struct {
	Code     string
	Title    string
	PackSize int
	VendorID string
	StartsAt int
	EndsAt   int
	Region   string
	Attempts int
	Status   ChurnAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnAllocation) IsTerminal() bool {
	switch c.Status {
	case ChurnAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChurnAllocation) CanMoveTo(next ChurnAllocationStatus) bool {
	switch c.Status {
	case ChurnAllocationStatusProposed:
		switch next {
		case ChurnAllocationStatusApproved, ChurnAllocationStatusRejected:
			return true
		}
		return false
	case ChurnAllocationStatusApproved:
		return next == ChurnAllocationStatusRejected || next == ChurnAllocationStatusWithdrawn
	case ChurnAllocationStatusRejected:
		switch next {
		case ChurnAllocationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnAllocation) MoveTo(next ChurnAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnAllocation) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *ChurnAllocation) NetVolume() float64 {
	return math.Round((float64(c.Attempts)-float64(c.EndsAt))*100) / 100
}

func (c *ChurnAllocation) Copy() *ChurnAllocation {
	return &ChurnAllocation{
		Code:     c.Code,
		Title:    c.Title,
		PackSize: c.PackSize,
		VendorID: c.VendorID,
		StartsAt: c.StartsAt,
		EndsAt:   c.EndsAt,
		Region:   c.Region,
		Attempts: c.Attempts,
		Status:   c.Status,
	}
}

func (c *ChurnAllocation) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewChurnAllocation starts a churn allocation in status proposed.
func NewChurnAllocation(code string, title string) *ChurnAllocation {
	return &ChurnAllocation{
		Code:     code,
		Title:    title,
		PackSize: 0,
		VendorID: "",
		StartsAt: 0,
		EndsAt:   0,
		Region:   "",
		Attempts: 0,
		Status:   ChurnAllocationStatusProposed,
	}
}

// ChurnAllocationReport totals of churn allocations by region.
type ChurnAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnAllocationReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChurnAllocationReport(title string, items []*ChurnAllocation, clockValue clock.Clock) *ChurnAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &ChurnAllocationReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ChurnAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeChurnAllocation runs the default retry policy against a probe that succeeds late.
func ProbeChurnAllocation() int {
	policy := retry.DefaultPolicy("churn-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChurnAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
