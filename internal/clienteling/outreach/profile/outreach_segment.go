package profile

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

// OutreachSegmentStatus where a outreach segment is in its life cycle.
type OutreachSegmentStatus string

const (
	OutreachSegmentStatusNew     OutreachSegmentStatus = "new"
	OutreachSegmentStatusQueued  OutreachSegmentStatus = "queued"
	OutreachSegmentStatusRunning OutreachSegmentStatus = "running"
	OutreachSegmentStatusDone    OutreachSegmentStatus = "done"
	OutreachSegmentStatusFailed  OutreachSegmentStatus = "failed"
)

// OutreachSegment is the record of a outreach segment and its current status.
type OutreachSegment struct {
	Code     string
	Title    string
	StoreID  string
	Limit    int
	Brand    string
	StartsAt int
	Retries  int
	SKU      string
	Status   OutreachSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachSegment) IsTerminal() bool {
	switch o.Status {
	case OutreachSegmentStatusFailed:
		return true
	}
	return false
}

func (o *OutreachSegment) CanMoveTo(next OutreachSegmentStatus) bool {
	switch o.Status {
	case OutreachSegmentStatusNew:
		switch next {
		case OutreachSegmentStatusQueued, OutreachSegmentStatusRunning:
			return true
		}
		return false
	case OutreachSegmentStatusQueued:
		switch next {
		case OutreachSegmentStatusFailed:
			return true
		}
		return false
	case OutreachSegmentStatusRunning:
		return next == OutreachSegmentStatusDone || next == OutreachSegmentStatusFailed
	case OutreachSegmentStatusDone:
		switch next {
		case OutreachSegmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachSegment) MoveTo(next OutreachSegmentStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach segment %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.StartsAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachSegment) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OutreachSegment) AdjustedVolume() float64 {
	return math.Round(float64(o.Limit)*float64(o.StartsAt)*100) / 100
}

func (o *OutreachSegment) Copy() *OutreachSegment {
	return &OutreachSegment{
		Code:     o.Code,
		Title:    o.Title,
		StoreID:  o.StoreID,
		Limit:    o.Limit,
		Brand:    o.Brand,
		StartsAt: o.StartsAt,
		Retries:  o.Retries,
		SKU:      o.SKU,
		Status:   o.Status,
	}
}

func (o *OutreachSegment) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOutreachSegment starts a outreach segment in status new.
func NewOutreachSegment(code string, title string) *OutreachSegment {
	return &OutreachSegment{
		Code:     code,
		Title:    title,
		StoreID:  "",
		Limit:    0,
		Brand:    "",
		StartsAt: 0,
		Retries:  0,
		SKU:      "",
		Status:   OutreachSegmentStatusNew,
	}
}

// OutreachSegmentRule is a rule a outreach segment must pass. Check returns its problems, or none.
type OutreachSegmentRule interface {
	Check(item *OutreachSegment) []string
}

type OutreachSegmentRetriesRangeRule struct {
	Min int
	Max int
}

var _ OutreachSegmentRule = (*OutreachSegmentRetriesRangeRule)(nil)

func (o *OutreachSegmentRetriesRangeRule) Check(item *OutreachSegment) []string {
	value := item.Retries
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachSegmentRequiredTitleRule struct {
	Message string
}

var _ OutreachSegmentRule = (*OutreachSegmentRequiredTitleRule)(nil)

func (o *OutreachSegmentRequiredTitleRule) Check(item *OutreachSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachSegmentCodePrefixRule struct {
	Prefix string
}

var _ OutreachSegmentRule = (*OutreachSegmentCodePrefixRule)(nil)

func (o *OutreachSegmentCodePrefixRule) Check(item *OutreachSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OutreachSegmentStoreIDLengthRule struct {
	MaxLength int
}

var _ OutreachSegmentRule = (*OutreachSegmentStoreIDLengthRule)(nil)

func (o *OutreachSegmentStoreIDLengthRule) Check(item *OutreachSegment) []string {
	size := len(item.StoreID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OutreachSegmentValidator runs every rule of a outreach segment.
type OutreachSegmentValidator struct {
	Rules []OutreachSegmentRule
}

func (o *OutreachSegmentValidator) Validate(item *OutreachSegment) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachSegmentValidator) RequireValid(item *OutreachSegment) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachSegmentValidator) ValidateAll(items []*OutreachSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachSegmentValidator() *OutreachSegmentValidator {
	return &OutreachSegmentValidator{
		Rules: []OutreachSegmentRule{
			&OutreachSegmentRetriesRangeRule{Min: 1000, Max: 3600},
			&OutreachSegmentRequiredTitleRule{Message: "outreach segment needs an entry"},
			&OutreachSegmentCodePrefixRule{Prefix: "ACM"},
			&OutreachSegmentStoreIDLengthRule{MaxLength: 86400},
		},
	}
}

// OutreachSegmentModifier is one step of the outreach segment calculation.
type OutreachSegmentModifier interface {
	Describe() string
	Adjust(item *OutreachSegment, value float64) float64
}

type RoundingOutreachSegmentAdjuster struct {
	Step float64
}

var _ OutreachSegmentModifier = (*RoundingOutreachSegmentAdjuster)(nil)

func (r *RoundingOutreachSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachSegmentAdjuster) Adjust(item *OutreachSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOutreachSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachSegmentModifier = (*FlaggedOutreachSegmentAdjuster)(nil)

func (f *FlaggedOutreachSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachSegmentAdjuster) Adjust(item *OutreachSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredOutreachSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachSegmentModifier = (*TieredOutreachSegmentAdjuster)(nil)

func (tosa *TieredOutreachSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tosa.Bounds))
}

func (tosa *TieredOutreachSegmentAdjuster) Adjust(item *OutreachSegment, value float64) float64 {
	for index := range len(tosa.Bounds) {
		if value <= tosa.Bounds[index] && index < len(tosa.Rates) {
			return value * tosa.Rates[index]
		}
	}
	return value
}

type PercentOutreachSegmentAdjuster struct {
	Percent float64
}

var _ OutreachSegmentModifier = (*PercentOutreachSegmentAdjuster)(nil)

func (p *PercentOutreachSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachSegmentAdjuster) Adjust(item *OutreachSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleOutreachSegmentAdjuster struct {
	Factors map[string]float64
}

var _ OutreachSegmentModifier = (*TitleOutreachSegmentAdjuster)(nil)

func (tosa *TitleOutreachSegmentAdjuster) Describe() string {
	return "by title"
}

func (tosa *TitleOutreachSegmentAdjuster) Adjust(item *OutreachSegment, value float64) float64 {
	factor, ok := tosa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OutreachSegmentEngine runs the outreach segment steps in order and keeps a trace of each.
type OutreachSegmentEngine struct {
	Steps   []OutreachSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachSegmentEngine) Compute(item *OutreachSegment) float64 {
	current := item.AdjustedVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachSegmentEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachSegmentEngine) EvaluateAll(items []*OutreachSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOutreachSegmentEngine(flagsValue *flags.Registry) *OutreachSegmentEngine {
	return &OutreachSegmentEngine{
		Steps: []OutreachSegmentModifier{
			&RoundingOutreachSegmentAdjuster{Step: 0.1},
			&FlaggedOutreachSegmentAdjuster{Flags: flagsValue, Flag: "outreach-segment-global", Percent: 3.9},
			&TieredOutreachSegmentAdjuster{
				Bounds: []float64{1763.0, 2607.0, 5896.0, 8800.0},
				Rates:  []float64{0.96, 1.11, 0.84, 1.13},
			},
			&PercentOutreachSegmentAdjuster{Percent: 13.2},
			&TitleOutreachSegmentAdjuster{
				Factors: map[string]float64{"east": 0.81, "west": 0.79, "central": 1.26},
			},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 38380.5,
	}
}

// OutreachSegmentReport totals of outreach segments by title.
type OutreachSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachSegmentReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachSegmentReport(title string, items []*OutreachSegment, clockValue clock.Clock) *OutreachSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &OutreachSegmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func OutreachSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeOutreachSegmentCode puts a outreach segment code in its canonical OS- form.
func NormalizeOutreachSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OS-") {
		return clean
	}
	return fmt.Sprintf("OS-%v", strings.ReplaceAll(clean, " ", "-"))
}
