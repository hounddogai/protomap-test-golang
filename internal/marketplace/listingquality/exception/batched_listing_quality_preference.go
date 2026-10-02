package exception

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

// BatchedListingQualityPreferenceStatus where a batched listing quality preference is in its life cycle.
type BatchedListingQualityPreferenceStatus string

const (
	BatchedListingQualityPreferenceStatusPlanned    BatchedListingQualityPreferenceStatus = "planned"
	BatchedListingQualityPreferenceStatusScheduled  BatchedListingQualityPreferenceStatus = "scheduled"
	BatchedListingQualityPreferenceStatusInProgress BatchedListingQualityPreferenceStatus = "in_progress"
	BatchedListingQualityPreferenceStatusCompleted  BatchedListingQualityPreferenceStatus = "completed"
	BatchedListingQualityPreferenceStatusCancelled  BatchedListingQualityPreferenceStatus = "cancelled"
)

// BatchedListingQualityPreference is a batched listing quality preference as the listing quality team keeps
// it.
type BatchedListingQualityPreference struct {
	Code      string
	Label     string
	VendorID  string
	Ceiling   float64
	Discount  float64
	Notes     string
	ListPrice float64
	Status    BatchedListingQualityPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedListingQualityPreference) IsTerminal() bool {
	switch b.Status {
	case BatchedListingQualityPreferenceStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedListingQualityPreference) CanMoveTo(next BatchedListingQualityPreferenceStatus) bool {
	switch b.Status {
	case BatchedListingQualityPreferenceStatusPlanned:
		return next == BatchedListingQualityPreferenceStatusScheduled || next == BatchedListingQualityPreferenceStatusInProgress
	case BatchedListingQualityPreferenceStatusScheduled:
		return next == BatchedListingQualityPreferenceStatusInProgress || next == BatchedListingQualityPreferenceStatusCompleted
	case BatchedListingQualityPreferenceStatusInProgress:
		return next == BatchedListingQualityPreferenceStatusCompleted
	case BatchedListingQualityPreferenceStatusCompleted:
		switch next {
		case BatchedListingQualityPreferenceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedListingQualityPreference) MoveTo(next BatchedListingQualityPreferenceStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched listing quality preference %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedListingQualityPreference) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BatchedListingQualityPreference) NetExposure() float64 {
	return math.Round((b.Ceiling+b.Discount)*100) / 100
}

func (b *BatchedListingQualityPreference) Copy() *BatchedListingQualityPreference {
	return &BatchedListingQualityPreference{
		Code:      b.Code,
		Label:     b.Label,
		VendorID:  b.VendorID,
		Ceiling:   b.Ceiling,
		Discount:  b.Discount,
		Notes:     b.Notes,
		ListPrice: b.ListPrice,
		Status:    b.Status,
	}
}

func (b *BatchedListingQualityPreference) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedListingQualityPreference starts a batched listing quality preference in status planned.
func NewBatchedListingQualityPreference(code string, label string) *BatchedListingQualityPreference {
	return &BatchedListingQualityPreference{
		Code:      code,
		Label:     label,
		VendorID:  "",
		Ceiling:   0.0,
		Discount:  0.0,
		Notes:     "",
		ListPrice: 0.0,
		Status:    BatchedListingQualityPreferenceStatusPlanned,
	}
}

// BatchedListingQualityPreferenceRule is a rule a batched listing quality preference must pass. Check returns
// its problems, or none.
type BatchedListingQualityPreferenceRule interface {
	Check(item *BatchedListingQualityPreference) []string
}

type BatchedListingQualityPreferenceVendorIDLengthRule struct {
	MaxLength int
}

var _ BatchedListingQualityPreferenceRule = (*BatchedListingQualityPreferenceVendorIDLengthRule)(nil)

func (b *BatchedListingQualityPreferenceVendorIDLengthRule) Check(item *BatchedListingQualityPreference) []string {
	size := len(item.VendorID)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedListingQualityPreferenceRequiredVendorIDRule struct {
	Message string
}

var _ BatchedListingQualityPreferenceRule = (*BatchedListingQualityPreferenceRequiredVendorIDRule)(nil)

func (b *BatchedListingQualityPreferenceRequiredVendorIDRule) Check(item *BatchedListingQualityPreference) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedListingQualityPreferenceCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedListingQualityPreferenceRule = (*BatchedListingQualityPreferenceCeilingRangeRule)(nil)

func (b *BatchedListingQualityPreferenceCeilingRangeRule) Check(item *BatchedListingQualityPreference) []string {
	value := item.Ceiling
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedListingQualityPreferenceRequiredNotesRule struct {
	Message string
}

var _ BatchedListingQualityPreferenceRule = (*BatchedListingQualityPreferenceRequiredNotesRule)(nil)

func (b *BatchedListingQualityPreferenceRequiredNotesRule) Check(item *BatchedListingQualityPreference) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedListingQualityPreferenceRequiredCodeRule struct {
	Message string
}

var _ BatchedListingQualityPreferenceRule = (*BatchedListingQualityPreferenceRequiredCodeRule)(nil)

func (b *BatchedListingQualityPreferenceRequiredCodeRule) Check(item *BatchedListingQualityPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedListingQualityPreferenceValidator runs every rule of a batched listing quality preference.
type BatchedListingQualityPreferenceValidator struct {
	Rules []BatchedListingQualityPreferenceRule
}

func (b *BatchedListingQualityPreferenceValidator) Validate(item *BatchedListingQualityPreference) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedListingQualityPreferenceValidator) RequireValid(item *BatchedListingQualityPreference) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedListingQualityPreferenceValidator) ValidateAll(items []*BatchedListingQualityPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedListingQualityPreferenceValidator() *BatchedListingQualityPreferenceValidator {
	return &BatchedListingQualityPreferenceValidator{
		Rules: []BatchedListingQualityPreferenceRule{
			&BatchedListingQualityPreferenceVendorIDLengthRule{MaxLength: 120},
			&BatchedListingQualityPreferenceRequiredVendorIDRule{
				Message: "batched listing quality preference needs an entry",
			},
			&BatchedListingQualityPreferenceCeilingRangeRule{Min: 2.1, Max: 4610.5},
			&BatchedListingQualityPreferenceRequiredNotesRule{
				Message: "batched listing quality preference needs this field",
			},
			&BatchedListingQualityPreferenceRequiredCodeRule{
				Message: "batched listing quality preference needs this field",
			},
		},
	}
}

// BatchedListingQualityPreferenceFactor is one step of the batched listing quality preference calculation.
type BatchedListingQualityPreferenceFactor interface {
	Describe() string
	Adjust(item *BatchedListingQualityPreference, value float64) float64
}

type RoundingBatchedListingQualityPreferenceAdjuster struct {
	Step float64
}

var _ BatchedListingQualityPreferenceFactor = (*RoundingBatchedListingQualityPreferenceAdjuster)(nil)

func (r *RoundingBatchedListingQualityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedListingQualityPreferenceAdjuster) Adjust(item *BatchedListingQualityPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelBatchedListingQualityPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ BatchedListingQualityPreferenceFactor = (*LabelBatchedListingQualityPreferenceAdjuster)(nil)

func (l *LabelBatchedListingQualityPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelBatchedListingQualityPreferenceAdjuster) Adjust(item *BatchedListingQualityPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentBatchedListingQualityPreferenceAdjuster struct {
	Percent float64
}

var _ BatchedListingQualityPreferenceFactor = (*PercentBatchedListingQualityPreferenceAdjuster)(nil)

func (p *PercentBatchedListingQualityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedListingQualityPreferenceAdjuster) Adjust(item *BatchedListingQualityPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapBatchedListingQualityPreferenceAdjuster struct {
	Cap float64
}

var _ BatchedListingQualityPreferenceFactor = (*CapBatchedListingQualityPreferenceAdjuster)(nil)

func (c *CapBatchedListingQualityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedListingQualityPreferenceAdjuster) Adjust(item *BatchedListingQualityPreference, value float64) float64 {
	return min(value, c.Cap)
}

type TieredBatchedListingQualityPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedListingQualityPreferenceFactor = (*TieredBatchedListingQualityPreferenceAdjuster)(nil)

func (tblqpa *TieredBatchedListingQualityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tblqpa.Bounds))
}

func (tblqpa *TieredBatchedListingQualityPreferenceAdjuster) Adjust(item *BatchedListingQualityPreference, value float64) float64 {
	for index := range len(tblqpa.Bounds) {
		if value <= tblqpa.Bounds[index] && index < len(tblqpa.Rates) {
			return value * tblqpa.Rates[index]
		}
	}
	return value
}

// BatchedListingQualityPreferenceEngine runs the batched listing quality preference steps in order and keeps
// a trace of each.
type BatchedListingQualityPreferenceEngine struct {
	Steps   []BatchedListingQualityPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedListingQualityPreferenceEngine) Compute(item *BatchedListingQualityPreference) float64 {
	current := item.NetExposure()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedListingQualityPreferenceEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedListingQualityPreferenceEngine) EvaluateAll(items []*BatchedListingQualityPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBatchedListingQualityPreferenceEngine() *BatchedListingQualityPreferenceEngine {
	return &BatchedListingQualityPreferenceEngine{
		Steps: []BatchedListingQualityPreferenceFactor{
			&RoundingBatchedListingQualityPreferenceAdjuster{Step: 5.0},
			&LabelBatchedListingQualityPreferenceAdjuster{
				Factors: map[string]float64{"south": 1.31, "retail": 1.27, "north": 0.75},
			},
			&PercentBatchedListingQualityPreferenceAdjuster{Percent: -23.6},
			&CapBatchedListingQualityPreferenceAdjuster{Cap: 13494.0},
			&TieredBatchedListingQualityPreferenceAdjuster{
				Bounds: []float64{1571.0, 4723.0, 5128.0, 5894.0},
				Rates:  []float64{0.97, 1.13, 0.81, 1.03},
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 18484.9,
	}
}

// BatchedListingQualityPreferenceReport totals of batched listing quality preferences by label.
type BatchedListingQualityPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedListingQualityPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedListingQualityPreferenceReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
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

func BuildBatchedListingQualityPreferenceReport(title string, items []*BatchedListingQualityPreference, clockValue clock.Clock) *BatchedListingQualityPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &BatchedListingQualityPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func BatchedListingQualityPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeBatchedListingQualityPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
