package proposal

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

// PickupSlotAllocationStatus where a pickup slot allocation is in its life cycle.
type PickupSlotAllocationStatus string

const (
	PickupSlotAllocationStatusNew     PickupSlotAllocationStatus = "new"
	PickupSlotAllocationStatusQueued  PickupSlotAllocationStatus = "queued"
	PickupSlotAllocationStatusRunning PickupSlotAllocationStatus = "running"
	PickupSlotAllocationStatusDone    PickupSlotAllocationStatus = "done"
	PickupSlotAllocationStatusFailed  PickupSlotAllocationStatus = "failed"
)

// PickupSlotAllocation is a pickup slot allocation as the pickup slot team keeps it.
type PickupSlotAllocation struct {
	Code       string
	Title      string
	Notes      string
	Unit       string
	FloorValue float64
	Channel    string
	Aisle      string
	VendorID   string
	Attempts   int
	Brand      string
	ExpiresAt  int
	Status     PickupSlotAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotAllocation) IsTerminal() bool {
	switch p.Status {
	case PickupSlotAllocationStatusFailed:
		return true
	}
	return false
}

func (p *PickupSlotAllocation) CanMoveTo(next PickupSlotAllocationStatus) bool {
	switch p.Status {
	case PickupSlotAllocationStatusNew:
		switch next {
		case PickupSlotAllocationStatusFailed:
			return true
		}
		return false
	case PickupSlotAllocationStatusQueued:
		switch next {
		case PickupSlotAllocationStatusFailed:
			return true
		}
		return false
	case PickupSlotAllocationStatusRunning:
		switch next {
		case PickupSlotAllocationStatusDone, PickupSlotAllocationStatusFailed:
			return true
		}
		return false
	case PickupSlotAllocationStatusDone:
		switch next {
		case PickupSlotAllocationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotAllocation) MoveTo(next PickupSlotAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotAllocation) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot allocation", p.Code)
}

func (p *PickupSlotAllocation) NetLoad() float64 {
	return math.Round((float64(p.Attempts)-float64(p.ExpiresAt))*100) / 100
}

func (p *PickupSlotAllocation) Copy() *PickupSlotAllocation {
	return &PickupSlotAllocation{
		Code:       p.Code,
		Title:      p.Title,
		Notes:      p.Notes,
		Unit:       p.Unit,
		FloorValue: p.FloorValue,
		Channel:    p.Channel,
		Aisle:      p.Aisle,
		VendorID:   p.VendorID,
		Attempts:   p.Attempts,
		Brand:      p.Brand,
		ExpiresAt:  p.ExpiresAt,
		Status:     p.Status,
	}
}

func (p *PickupSlotAllocation) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPickupSlotAllocation starts a pickup slot allocation in status new.
func NewPickupSlotAllocation(code string, title string) *PickupSlotAllocation {
	return &PickupSlotAllocation{
		Code:       code,
		Title:      title,
		Notes:      "",
		Unit:       "",
		FloorValue: 0.0,
		Channel:    "",
		Aisle:      "",
		VendorID:   "",
		Attempts:   0,
		Brand:      "",
		ExpiresAt:  0,
		Status:     PickupSlotAllocationStatusNew,
	}
}

// PickupSlotAllocationRule is a rule a pickup slot allocation must pass. Check returns its problems, or none.
type PickupSlotAllocationRule interface {
	Check(item *PickupSlotAllocation) []string
}

type PickupSlotAllocationUnitLengthRule struct {
	MaxLength int
}

var _ PickupSlotAllocationRule = (*PickupSlotAllocationUnitLengthRule)(nil)

func (p *PickupSlotAllocationUnitLengthRule) Check(item *PickupSlotAllocation) []string {
	size := len(item.Unit)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotAllocationTitleLengthRule struct {
	MaxLength int
}

var _ PickupSlotAllocationRule = (*PickupSlotAllocationTitleLengthRule)(nil)

func (p *PickupSlotAllocationTitleLengthRule) Check(item *PickupSlotAllocation) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotAllocationCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotAllocationRule = (*PickupSlotAllocationCodePrefixRule)(nil)

func (p *PickupSlotAllocationCodePrefixRule) Check(item *PickupSlotAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotAllocationCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotAllocationRule = (*PickupSlotAllocationCodeLengthRule)(nil)

func (p *PickupSlotAllocationCodeLengthRule) Check(item *PickupSlotAllocation) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotAllocationRequiredCodeRule struct {
	Message string
}

var _ PickupSlotAllocationRule = (*PickupSlotAllocationRequiredCodeRule)(nil)

func (p *PickupSlotAllocationRequiredCodeRule) Check(item *PickupSlotAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotAllocationExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotAllocationRule = (*PickupSlotAllocationExpiresAtRangeRule)(nil)

func (p *PickupSlotAllocationExpiresAtRangeRule) Check(item *PickupSlotAllocation) []string {
	value := item.ExpiresAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PickupSlotAllocationValidator runs every rule of a pickup slot allocation.
type PickupSlotAllocationValidator struct {
	Rules []PickupSlotAllocationRule
}

func (p *PickupSlotAllocationValidator) Validate(item *PickupSlotAllocation) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotAllocationValidator) RequireValid(item *PickupSlotAllocation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotAllocationValidator) ValidateAll(items []*PickupSlotAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotAllocationValidator() *PickupSlotAllocationValidator {
	return &PickupSlotAllocationValidator{
		Rules: []PickupSlotAllocationRule{
			&PickupSlotAllocationUnitLengthRule{MaxLength: 32},
			&PickupSlotAllocationTitleLengthRule{MaxLength: 32},
			&PickupSlotAllocationCodePrefixRule{Prefix: "ACM"},
			&PickupSlotAllocationCodeLengthRule{MaxLength: 1000},
			&PickupSlotAllocationRequiredCodeRule{Message: "pickup slot allocation needs this field"},
			&PickupSlotAllocationExpiresAtRangeRule{Min: 120, Max: 255},
		},
	}
}

// PickupSlotAllocationReport totals of pickup slot allocations by unit.
type PickupSlotAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotAllocationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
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

func BuildPickupSlotAllocationReport(title string, items []*PickupSlotAllocation, clockValue clock.Clock) *PickupSlotAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &PickupSlotAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePickupSlotAllocation runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotAllocation() int {
	policy := retry.DefaultPolicy("pickup-slot-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePickupSlotAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
