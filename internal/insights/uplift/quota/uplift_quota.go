// Package quota holds the uplift quota records of insights's uplift work, and the rules, stores, and
// calculations around them.
package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftQuotaStatus where a uplift quota is in its life cycle.
type UpliftQuotaStatus string

const (
	UpliftQuotaStatusProposed  UpliftQuotaStatus = "proposed"
	UpliftQuotaStatusApproved  UpliftQuotaStatus = "approved"
	UpliftQuotaStatusRejected  UpliftQuotaStatus = "rejected"
	UpliftQuotaStatusWithdrawn UpliftQuotaStatus = "withdrawn"
)

// UpliftQuota is a uplift quota. Its code is unique within a tenant.
type UpliftQuota struct {
	Code        string
	Name        string
	GraceDays   int
	ExternalRef string
	Minimum     float64
	UpdatedAt   int
	ShelfCode   string
	Aisle       string
	Segment     string
	Status      UpliftQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftQuota) IsTerminal() bool {
	switch u.Status {
	case UpliftQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (u *UpliftQuota) CanMoveTo(next UpliftQuotaStatus) bool {
	switch u.Status {
	case UpliftQuotaStatusProposed:
		switch next {
		case UpliftQuotaStatusRejected, UpliftQuotaStatusWithdrawn:
			return true
		}
		return false
	case UpliftQuotaStatusApproved:
		switch next {
		case UpliftQuotaStatusWithdrawn:
			return true
		}
		return false
	case UpliftQuotaStatusRejected:
		return next == UpliftQuotaStatusWithdrawn
	}
	return false
}

func (u *UpliftQuota) MoveTo(next UpliftQuotaStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift quota %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (u *UpliftQuota) Label() string {
	return fmt.Sprintf("%v %v", "uplift quota", u.Code)
}

func (u *UpliftQuota) WeightedLoad() float64 {
	return math.Round(float64(u.GraceDays)*float64(u.UpdatedAt)*100) / 100
}

func (u *UpliftQuota) Copy() *UpliftQuota {
	return &UpliftQuota{
		Code:        u.Code,
		Name:        u.Name,
		GraceDays:   u.GraceDays,
		ExternalRef: u.ExternalRef,
		Minimum:     u.Minimum,
		UpdatedAt:   u.UpdatedAt,
		ShelfCode:   u.ShelfCode,
		Aisle:       u.Aisle,
		Segment:     u.Segment,
		Status:      u.Status,
	}
}

func (u *UpliftQuota) GroupKey() string {
	return text.Normalize(u.Segment)
}

// NewUpliftQuota starts a uplift quota in status proposed.
func NewUpliftQuota(code string, name string) *UpliftQuota {
	return &UpliftQuota{
		Code:        code,
		Name:        name,
		GraceDays:   0,
		ExternalRef: "",
		Minimum:     0.0,
		UpdatedAt:   0,
		ShelfCode:   "",
		Aisle:       "",
		Segment:     "",
		Status:      UpliftQuotaStatusProposed,
	}
}

// UpliftQuotaRule is a rule a uplift quota must pass. Check returns its problems, or none.
type UpliftQuotaRule interface {
	Check(item *UpliftQuota) []string
}

type UpliftQuotaExternalRefLengthRule struct {
	MaxLength int
}

var _ UpliftQuotaRule = (*UpliftQuotaExternalRefLengthRule)(nil)

func (u *UpliftQuotaExternalRefLengthRule) Check(item *UpliftQuota) []string {
	size := len(item.ExternalRef)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftQuotaCodePrefixRule struct {
	Prefix string
}

var _ UpliftQuotaRule = (*UpliftQuotaCodePrefixRule)(nil)

func (u *UpliftQuotaCodePrefixRule) Check(item *UpliftQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftQuotaNameLengthRule struct {
	MaxLength int
}

var _ UpliftQuotaRule = (*UpliftQuotaNameLengthRule)(nil)

func (u *UpliftQuotaNameLengthRule) Check(item *UpliftQuota) []string {
	size := len(item.Name)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftQuotaRequiredNameRule struct {
	Message string
}

var _ UpliftQuotaRule = (*UpliftQuotaRequiredNameRule)(nil)

func (u *UpliftQuotaRequiredNameRule) Check(item *UpliftQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftQuotaValidator runs every rule of a uplift quota.
type UpliftQuotaValidator struct {
	Rules []UpliftQuotaRule
}

func (u *UpliftQuotaValidator) Validate(item *UpliftQuota) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftQuotaValidator) RequireValid(item *UpliftQuota) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftQuotaValidator) ValidateAll(items []*UpliftQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftQuotaValidator() *UpliftQuotaValidator {
	return &UpliftQuotaValidator{
		Rules: []UpliftQuotaRule{
			&UpliftQuotaExternalRefLengthRule{MaxLength: 32},
			&UpliftQuotaCodePrefixRule{Prefix: "OPS"},
			&UpliftQuotaNameLengthRule{MaxLength: 3600},
			&UpliftQuotaRequiredNameRule{Message: "uplift quota needs a value"},
		},
	}
}

// UpliftQuotaModifier is one step of the uplift quota calculation.
type UpliftQuotaModifier interface {
	Describe() string
	Adjust(item *UpliftQuota, value float64) float64
}

type TieredUpliftQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftQuotaModifier = (*TieredUpliftQuotaAdjuster)(nil)

func (tuqa *TieredUpliftQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuqa.Bounds))
}

func (tuqa *TieredUpliftQuotaAdjuster) Adjust(item *UpliftQuota, value float64) float64 {
	for index := range len(tuqa.Bounds) {
		if value <= tuqa.Bounds[index] && index < len(tuqa.Rates) {
			return value * tuqa.Rates[index]
		}
	}
	return value
}

type SegmentUpliftQuotaAdjuster struct {
	Factors map[string]float64
}

var _ UpliftQuotaModifier = (*SegmentUpliftQuotaAdjuster)(nil)

func (s *SegmentUpliftQuotaAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentUpliftQuotaAdjuster) Adjust(item *UpliftQuota, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedUpliftQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftQuotaModifier = (*FlaggedUpliftQuotaAdjuster)(nil)

func (f *FlaggedUpliftQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftQuotaAdjuster) Adjust(item *UpliftQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapUpliftQuotaAdjuster struct {
	Cap float64
}

var _ UpliftQuotaModifier = (*CapUpliftQuotaAdjuster)(nil)

func (c *CapUpliftQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftQuotaAdjuster) Adjust(item *UpliftQuota, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumUpliftQuotaAdjuster struct {
	Minimum float64
}

var _ UpliftQuotaModifier = (*MinimumUpliftQuotaAdjuster)(nil)

func (m *MinimumUpliftQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftQuotaAdjuster) Adjust(item *UpliftQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// UpliftQuotaEngine runs the uplift quota steps in order and keeps a trace of each.
type UpliftQuotaEngine struct {
	Steps   []UpliftQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftQuotaEngine) Run(item *UpliftQuota) float64 {
	current := item.WeightedLoad()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftQuotaEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftQuotaEngine) EvaluateAll(items []*UpliftQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftQuotaEngine(flagsValue *flags.Registry) *UpliftQuotaEngine {
	return &UpliftQuotaEngine{
		Steps: []UpliftQuotaModifier{
			&TieredUpliftQuotaAdjuster{
				Bounds: []float64{2907.0, 5738.0, 5995.0, 6258.0},
				Rates:  []float64{0.85, 1.13, 0.96, 0.97},
			},
			&SegmentUpliftQuotaAdjuster{Factors: map[string]float64{"online": 1.15, "south": 0.98}},
			&FlaggedUpliftQuotaAdjuster{Flags: flagsValue, Flag: "uplift-quota-regional", Percent: 2.2},
			&CapUpliftQuotaAdjuster{Cap: 34888.0},
			&MinimumUpliftQuotaAdjuster{Minimum: 21.9},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 53383.6,
	}
}

// UpliftQuotaReport totals of uplift quotas by segment.
type UpliftQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftQuotaReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftQuotaReport(title string, items []*UpliftQuota, clockValue clock.Clock) *UpliftQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &UpliftQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func UpliftQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func UpliftQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
