package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityManifestStatus where a elasticity manifest is in its life cycle.
type ElasticityManifestStatus string

const (
	ElasticityManifestStatusIdle     ElasticityManifestStatus = "idle"
	ElasticityManifestStatusWarming  ElasticityManifestStatus = "warming"
	ElasticityManifestStatusReady    ElasticityManifestStatus = "ready"
	ElasticityManifestStatusDraining ElasticityManifestStatus = "draining"
	ElasticityManifestStatusStopped  ElasticityManifestStatus = "stopped"
)

// ElasticityManifest is the record of a elasticity manifest and its current status.
type ElasticityManifest struct {
	Code         string
	Title        string
	BasketSize   int
	ListPrice    float64
	Amount       float64
	EndsAt       int
	DiscountRate float64
	Revision     int
	Archived     bool
	Label        string
	Score        float64
	Status       ElasticityManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityManifest) IsTerminal() bool {
	switch e.Status {
	case ElasticityManifestStatusStopped:
		return true
	}
	return false
}

func (e *ElasticityManifest) CanMoveTo(next ElasticityManifestStatus) bool {
	switch e.Status {
	case ElasticityManifestStatusIdle:
		switch next {
		case ElasticityManifestStatusDraining, ElasticityManifestStatusStopped:
			return true
		}
		return false
	case ElasticityManifestStatusWarming:
		return next == ElasticityManifestStatusDraining
	case ElasticityManifestStatusReady:
		switch next {
		case ElasticityManifestStatusDraining, ElasticityManifestStatusStopped:
			return true
		}
		return false
	case ElasticityManifestStatusDraining:
		return next == ElasticityManifestStatusStopped
	}
	return false
}

func (e *ElasticityManifest) MoveTo(next ElasticityManifestStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity manifest %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.EndsAt = int(time.Now().Unix())
	e.Revision += 1
	return nil
}

func (e *ElasticityManifest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Title)
}

func (e *ElasticityManifest) ProjectedVolume() float64 {
	return math.Round(e.ListPrice*float64(e.EndsAt)*100) / 100
}

func (e *ElasticityManifest) Copy() *ElasticityManifest {
	return &ElasticityManifest{
		Code:         e.Code,
		Title:        e.Title,
		BasketSize:   e.BasketSize,
		ListPrice:    e.ListPrice,
		Amount:       e.Amount,
		EndsAt:       e.EndsAt,
		DiscountRate: e.DiscountRate,
		Revision:     e.Revision,
		Archived:     e.Archived,
		Label:        e.Label,
		Score:        e.Score,
		Status:       e.Status,
	}
}

func (e *ElasticityManifest) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewElasticityManifest starts a elasticity manifest in status idle.
func NewElasticityManifest(code string, title string) *ElasticityManifest {
	return &ElasticityManifest{
		Code:         code,
		Title:        title,
		BasketSize:   0,
		ListPrice:    0.0,
		Amount:       0.0,
		EndsAt:       0,
		DiscountRate: 0.0,
		Revision:     0,
		Archived:     false,
		Label:        "",
		Score:        0.0,
		Status:       ElasticityManifestStatusIdle,
	}
}

// ElasticityManifestRule is a rule a elasticity manifest must pass. Check returns its problems, or none.
type ElasticityManifestRule interface {
	Check(item *ElasticityManifest) []string
}

type ElasticityManifestRequiredLabelRule struct {
	Message string
}

var _ ElasticityManifestRule = (*ElasticityManifestRequiredLabelRule)(nil)

func (e *ElasticityManifestRequiredLabelRule) Check(item *ElasticityManifest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityManifestEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ElasticityManifestRule = (*ElasticityManifestEndsAtRangeRule)(nil)

func (e *ElasticityManifestEndsAtRangeRule) Check(item *ElasticityManifest) []string {
	value := item.EndsAt
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityManifestCodeLengthRule struct {
	MaxLength int
}

var _ ElasticityManifestRule = (*ElasticityManifestCodeLengthRule)(nil)

func (e *ElasticityManifestCodeLengthRule) Check(item *ElasticityManifest) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityManifestArchivedGuardRule struct {
	Limit int
}

var _ ElasticityManifestRule = (*ElasticityManifestArchivedGuardRule)(nil)

func (e *ElasticityManifestArchivedGuardRule) Check(item *ElasticityManifest) []string {
	if item.Archived && item.BasketSize > e.Limit {
		return []string{fmt.Sprintf("basket size %v exceeds %v while archived", item.BasketSize, e.Limit)}
	}
	return []string{}
}

type ElasticityManifestLabelLengthRule struct {
	MaxLength int
}

var _ ElasticityManifestRule = (*ElasticityManifestLabelLengthRule)(nil)

func (e *ElasticityManifestLabelLengthRule) Check(item *ElasticityManifest) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityManifestValidator runs every rule of a elasticity manifest.
type ElasticityManifestValidator struct {
	Rules []ElasticityManifestRule
}

func (e *ElasticityManifestValidator) Validate(item *ElasticityManifest) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *ElasticityManifestValidator) RequireValid(item *ElasticityManifest) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityManifestValidator) ValidateAll(items []*ElasticityManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityManifestValidator() *ElasticityManifestValidator {
	return &ElasticityManifestValidator{
		Rules: []ElasticityManifestRule{
			&ElasticityManifestRequiredLabelRule{Message: "elasticity manifest needs a value"},
			&ElasticityManifestEndsAtRangeRule{Min: 16, Max: 16},
			&ElasticityManifestCodeLengthRule{MaxLength: 120},
			&ElasticityManifestArchivedGuardRule{Limit: 32},
			&ElasticityManifestLabelLengthRule{MaxLength: 3600},
		},
	}
}

// ElasticityManifestFactor is one step of the elasticity manifest calculation.
type ElasticityManifestFactor interface {
	Describe() string
	Adjust(item *ElasticityManifest, value float64) float64
}

type TieredElasticityManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityManifestFactor = (*TieredElasticityManifestAdjuster)(nil)

func (tema *TieredElasticityManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tema.Bounds))
}

func (tema *TieredElasticityManifestAdjuster) Adjust(item *ElasticityManifest, value float64) float64 {
	for index := range len(tema.Bounds) {
		if value <= tema.Bounds[index] && index < len(tema.Rates) {
			return value * tema.Rates[index]
		}
	}
	return value
}

type CapElasticityManifestAdjuster struct {
	Cap float64
}

var _ ElasticityManifestFactor = (*CapElasticityManifestAdjuster)(nil)

func (c *CapElasticityManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityManifestAdjuster) Adjust(item *ElasticityManifest, value float64) float64 {
	return min(value, c.Cap)
}

type ElasticityManifestListPriceOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityManifestFactor = (*ElasticityManifestListPriceOffsetAdjuster)(nil)

func (e *ElasticityManifestListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", e.Weight)
}

func (e *ElasticityManifestListPriceOffsetAdjuster) Adjust(item *ElasticityManifest, value float64) float64 {
	return value + item.ListPrice*e.Weight
}

type FlaggedElasticityManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityManifestFactor = (*FlaggedElasticityManifestAdjuster)(nil)

func (f *FlaggedElasticityManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityManifestAdjuster) Adjust(item *ElasticityManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumElasticityManifestAdjuster struct {
	Minimum float64
}

var _ ElasticityManifestFactor = (*MinimumElasticityManifestAdjuster)(nil)

func (m *MinimumElasticityManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityManifestAdjuster) Adjust(item *ElasticityManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ElasticityManifestEngine runs the elasticity manifest steps in order and keeps a trace of each.
type ElasticityManifestEngine struct {
	Steps   []ElasticityManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityManifestEngine) Run(item *ElasticityManifest) float64 {
	current := item.ProjectedVolume()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *ElasticityManifestEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityManifestEngine) EvaluateAll(items []*ElasticityManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultElasticityManifestEngine(flagsValue *flags.Registry) *ElasticityManifestEngine {
	return &ElasticityManifestEngine{
		Steps: []ElasticityManifestFactor{
			&TieredElasticityManifestAdjuster{
				Bounds: []float64{338.0, 4047.0, 6446.0},
				Rates:  []float64{0.87, 0.85, 1.2},
			},
			&CapElasticityManifestAdjuster{Cap: 16330.0},
			&ElasticityManifestListPriceOffsetAdjuster{Weight: 1.08},
			&FlaggedElasticityManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "elasticity-manifest-scheduled",
				Percent: -8.2,
			},
			&MinimumElasticityManifestAdjuster{Minimum: 19.1},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 70132.3,
	}
}

// ElasticityManifestReport totals of elasticity manifests by title.
type ElasticityManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityManifestReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityManifestReport(title string, items []*ElasticityManifest, clockValue clock.Clock) *ElasticityManifestReport {
	groups := collections.GroupBy(items, func(entry *ElasticityManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityManifest) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ElasticityManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeElasticityManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeElasticityManifestCode puts a elasticity manifest code in its canonical EM- form.
func NormalizeElasticityManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EM-") {
		return clean
	}
	return fmt.Sprintf("EM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeElasticityManifest runs the default retry policy against a probe that succeeds late.
func ProbeElasticityManifest() int {
	policy := retry.DefaultPolicy("elasticity-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
