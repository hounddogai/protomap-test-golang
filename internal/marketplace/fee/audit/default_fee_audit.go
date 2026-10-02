// Package audit holds the default fee audit records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package audit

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

// DefaultFeeAuditStatus where a default fee audit is in its life cycle.
type DefaultFeeAuditStatus string

const (
	DefaultFeeAuditStatusRequested DefaultFeeAuditStatus = "requested"
	DefaultFeeAuditStatusGranted   DefaultFeeAuditStatus = "granted"
	DefaultFeeAuditStatusRevoked   DefaultFeeAuditStatus = "revoked"
	DefaultFeeAuditStatusExpired   DefaultFeeAuditStatus = "expired"
)

// DefaultFeeAudit is one default fee audit, with what the planners need to act on it.
type DefaultFeeAudit struct {
	Code         string
	Name         string
	Timezone     string
	GraceDays    int
	ReorderPoint int
	PackSize     int
	UnitPrice    float64
	CreatedAt    int
	Status       DefaultFeeAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultFeeAudit) IsTerminal() bool {
	switch d.Status {
	case DefaultFeeAuditStatusExpired:
		return true
	}
	return false
}

func (d *DefaultFeeAudit) CanMoveTo(next DefaultFeeAuditStatus) bool {
	switch d.Status {
	case DefaultFeeAuditStatusRequested:
		switch next {
		case DefaultFeeAuditStatusGranted, DefaultFeeAuditStatusExpired:
			return true
		}
		return false
	case DefaultFeeAuditStatusGranted:
		return next == DefaultFeeAuditStatusExpired
	case DefaultFeeAuditStatusRevoked:
		return next == DefaultFeeAuditStatusExpired
	}
	return false
}

func (d *DefaultFeeAudit) MoveTo(next DefaultFeeAuditStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default fee audit %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultFeeAudit) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Name)
}

func (d *DefaultFeeAudit) WeightedValue() float64 {
	return math.Round((float64(d.CreatedAt)+float64(d.ReorderPoint))*100) / 100
}

func (d *DefaultFeeAudit) Copy() *DefaultFeeAudit {
	return &DefaultFeeAudit{
		Code:         d.Code,
		Name:         d.Name,
		Timezone:     d.Timezone,
		GraceDays:    d.GraceDays,
		ReorderPoint: d.ReorderPoint,
		PackSize:     d.PackSize,
		UnitPrice:    d.UnitPrice,
		CreatedAt:    d.CreatedAt,
		Status:       d.Status,
	}
}

func (d *DefaultFeeAudit) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultFeeAudit starts a default fee audit in status requested.
func NewDefaultFeeAudit(code string, name string) *DefaultFeeAudit {
	return &DefaultFeeAudit{
		Code:         code,
		Name:         name,
		Timezone:     "",
		GraceDays:    0,
		ReorderPoint: 0,
		PackSize:     0,
		UnitPrice:    0.0,
		CreatedAt:    0,
		Status:       DefaultFeeAuditStatusRequested,
	}
}

// DefaultFeeAuditRule is a rule a default fee audit must pass. Check returns its problems, or none.
type DefaultFeeAuditRule interface {
	Check(item *DefaultFeeAudit) []string
}

type DefaultFeeAuditPackSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultFeeAuditRule = (*DefaultFeeAuditPackSizeRangeRule)(nil)

func (d *DefaultFeeAuditPackSizeRangeRule) Check(item *DefaultFeeAudit) []string {
	value := item.PackSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultFeeAuditCodeLengthRule struct {
	MaxLength int
}

var _ DefaultFeeAuditRule = (*DefaultFeeAuditCodeLengthRule)(nil)

func (d *DefaultFeeAuditCodeLengthRule) Check(item *DefaultFeeAudit) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultFeeAuditTimezoneLengthRule struct {
	MaxLength int
}

var _ DefaultFeeAuditRule = (*DefaultFeeAuditTimezoneLengthRule)(nil)

func (d *DefaultFeeAuditTimezoneLengthRule) Check(item *DefaultFeeAudit) []string {
	size := len(item.Timezone)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultFeeAuditValidator runs every rule of a default fee audit.
type DefaultFeeAuditValidator struct {
	Rules []DefaultFeeAuditRule
}

func (d *DefaultFeeAuditValidator) Validate(item *DefaultFeeAudit) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultFeeAuditValidator) RequireValid(item *DefaultFeeAudit) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultFeeAuditValidator) ValidateAll(items []*DefaultFeeAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultFeeAuditValidator() *DefaultFeeAuditValidator {
	return &DefaultFeeAuditValidator{
		Rules: []DefaultFeeAuditRule{
			&DefaultFeeAuditPackSizeRangeRule{Min: 16, Max: 32},
			&DefaultFeeAuditCodeLengthRule{MaxLength: 1000},
			&DefaultFeeAuditTimezoneLengthRule{MaxLength: 120},
		},
	}
}

// DefaultFeeAuditFactor is one step of the default fee audit calculation.
type DefaultFeeAuditFactor interface {
	Describe() string
	Adjust(item *DefaultFeeAudit, value float64) float64
}

type FlaggedDefaultFeeAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultFeeAuditFactor = (*FlaggedDefaultFeeAuditAdjuster)(nil)

func (f *FlaggedDefaultFeeAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultFeeAuditAdjuster) Adjust(item *DefaultFeeAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDefaultFeeAuditAdjuster struct {
	Percent float64
}

var _ DefaultFeeAuditFactor = (*PercentDefaultFeeAuditAdjuster)(nil)

func (p *PercentDefaultFeeAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultFeeAuditAdjuster) Adjust(item *DefaultFeeAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDefaultFeeAuditAdjuster struct {
	Minimum float64
}

var _ DefaultFeeAuditFactor = (*MinimumDefaultFeeAuditAdjuster)(nil)

func (m *MinimumDefaultFeeAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultFeeAuditAdjuster) Adjust(item *DefaultFeeAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DefaultFeeAuditEngine runs the default fee audit steps in order and keeps a trace of each.
type DefaultFeeAuditEngine struct {
	Steps   []DefaultFeeAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultFeeAuditEngine) Compute(item *DefaultFeeAudit) float64 {
	current := item.WeightedValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultFeeAuditEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultFeeAuditEngine) EvaluateAll(items []*DefaultFeeAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultFeeAuditEngine(flagsValue *flags.Registry) *DefaultFeeAuditEngine {
	return &DefaultFeeAuditEngine{
		Steps: []DefaultFeeAuditFactor{
			&FlaggedDefaultFeeAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "default-fee-audit-scheduled",
				Percent: -9.1,
			},
			&PercentDefaultFeeAuditAdjuster{Percent: -22.9},
			&MinimumDefaultFeeAuditAdjuster{Minimum: 25.9},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 50031.4,
	}
}

// DefaultFeeAuditReport totals of default fee audits by name.
type DefaultFeeAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultFeeAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultFeeAuditReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultFeeAuditReport(title string, items []*DefaultFeeAudit, clockValue clock.Clock) *DefaultFeeAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &DefaultFeeAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func DefaultFeeAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeDefaultFeeAuditCode puts a default fee audit code in its canonical DFA- form.
func NormalizeDefaultFeeAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DFA-") {
		return clean
	}
	return fmt.Sprintf("DFA-%v", strings.ReplaceAll(clean, " ", "-"))
}
