package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalLookbookReviewStatus where a global lookbook review is in its life cycle.
type GlobalLookbookReviewStatus string

const (
	GlobalLookbookReviewStatusIdle     GlobalLookbookReviewStatus = "idle"
	GlobalLookbookReviewStatusWarming  GlobalLookbookReviewStatus = "warming"
	GlobalLookbookReviewStatusReady    GlobalLookbookReviewStatus = "ready"
	GlobalLookbookReviewStatusDraining GlobalLookbookReviewStatus = "draining"
	GlobalLookbookReviewStatusStopped  GlobalLookbookReviewStatus = "stopped"
)

// GlobalLookbookReview is one global lookbook review, with what the planners need to act on it.
type GlobalLookbookReview struct {
	Code     string
	Name     string
	Weight   float64
	VendorID string
	Margin   float64
	Quantity int
	Priority int
	Status   GlobalLookbookReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalLookbookReview) IsTerminal() bool {
	switch g.Status {
	case GlobalLookbookReviewStatusStopped:
		return true
	}
	return false
}

func (g *GlobalLookbookReview) CanMoveTo(next GlobalLookbookReviewStatus) bool {
	switch g.Status {
	case GlobalLookbookReviewStatusIdle:
		return next == GlobalLookbookReviewStatusDraining
	case GlobalLookbookReviewStatusWarming:
		return next == GlobalLookbookReviewStatusReady || next == GlobalLookbookReviewStatusStopped
	case GlobalLookbookReviewStatusReady:
		switch next {
		case GlobalLookbookReviewStatusDraining, GlobalLookbookReviewStatusStopped:
			return true
		}
		return false
	case GlobalLookbookReviewStatusDraining:
		return next == GlobalLookbookReviewStatusStopped
	}
	return false
}

func (g *GlobalLookbookReview) MoveTo(next GlobalLookbookReviewStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global lookbook review %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalLookbookReview) Label() string {
	return fmt.Sprintf("%v %v", "global lookbook review", g.Code)
}

func (g *GlobalLookbookReview) ProjectedTotal() float64 {
	return math.Round((g.Weight+g.Margin)*100) / 100
}

func (g *GlobalLookbookReview) Copy() *GlobalLookbookReview {
	return &GlobalLookbookReview{
		Code:     g.Code,
		Name:     g.Name,
		Weight:   g.Weight,
		VendorID: g.VendorID,
		Margin:   g.Margin,
		Quantity: g.Quantity,
		Priority: g.Priority,
		Status:   g.Status,
	}
}

func (g *GlobalLookbookReview) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalLookbookReview starts a global lookbook review in status idle.
func NewGlobalLookbookReview(code string, name string) *GlobalLookbookReview {
	return &GlobalLookbookReview{
		Code:     code,
		Name:     name,
		Weight:   0.0,
		VendorID: "",
		Margin:   0.0,
		Quantity: 0,
		Priority: 0,
		Status:   GlobalLookbookReviewStatusIdle,
	}
}

// GlobalLookbookReviewRule is a rule a global lookbook review must pass. Check returns its problems, or none.
type GlobalLookbookReviewRule interface {
	Check(item *GlobalLookbookReview) []string
}

type GlobalLookbookReviewWeightRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalLookbookReviewRule = (*GlobalLookbookReviewWeightRangeRule)(nil)

func (g *GlobalLookbookReviewWeightRangeRule) Check(item *GlobalLookbookReview) []string {
	value := item.Weight
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalLookbookReviewNameLengthRule struct {
	MaxLength int
}

var _ GlobalLookbookReviewRule = (*GlobalLookbookReviewNameLengthRule)(nil)

func (g *GlobalLookbookReviewNameLengthRule) Check(item *GlobalLookbookReview) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalLookbookReviewCodePrefixRule struct {
	Prefix string
}

var _ GlobalLookbookReviewRule = (*GlobalLookbookReviewCodePrefixRule)(nil)

func (g *GlobalLookbookReviewCodePrefixRule) Check(item *GlobalLookbookReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalLookbookReviewMarginRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalLookbookReviewRule = (*GlobalLookbookReviewMarginRangeRule)(nil)

func (g *GlobalLookbookReviewMarginRangeRule) Check(item *GlobalLookbookReview) []string {
	value := item.Margin
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, g.Max))
	}
	return problems
}

// GlobalLookbookReviewValidator runs every rule of a global lookbook review.
type GlobalLookbookReviewValidator struct {
	Rules []GlobalLookbookReviewRule
}

func (g *GlobalLookbookReviewValidator) Validate(item *GlobalLookbookReview) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalLookbookReviewValidator) RequireValid(item *GlobalLookbookReview) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalLookbookReviewValidator) ValidateAll(items []*GlobalLookbookReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalLookbookReviewValidator() *GlobalLookbookReviewValidator {
	return &GlobalLookbookReviewValidator{
		Rules: []GlobalLookbookReviewRule{
			&GlobalLookbookReviewWeightRangeRule{Min: 3.4, Max: 1303.5},
			&GlobalLookbookReviewNameLengthRule{MaxLength: 80},
			&GlobalLookbookReviewCodePrefixRule{Prefix: "Q"},
			&GlobalLookbookReviewMarginRangeRule{Min: 9.3, Max: 2889.5},
		},
	}
}

// GlobalLookbookReviewAdjuster is one step of the global lookbook review calculation.
type GlobalLookbookReviewAdjuster interface {
	Describe() string
	Adjust(item *GlobalLookbookReview, value float64) float64
}

type CapGlobalLookbookReviewAdjuster struct {
	Cap float64
}

var _ GlobalLookbookReviewAdjuster = (*CapGlobalLookbookReviewAdjuster)(nil)

func (c *CapGlobalLookbookReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalLookbookReviewAdjuster) Adjust(item *GlobalLookbookReview, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumGlobalLookbookReviewAdjuster struct {
	Minimum float64
}

var _ GlobalLookbookReviewAdjuster = (*MinimumGlobalLookbookReviewAdjuster)(nil)

func (m *MinimumGlobalLookbookReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalLookbookReviewAdjuster) Adjust(item *GlobalLookbookReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameGlobalLookbookReviewAdjuster struct {
	Factors map[string]float64
}

var _ GlobalLookbookReviewAdjuster = (*NameGlobalLookbookReviewAdjuster)(nil)

func (n *NameGlobalLookbookReviewAdjuster) Describe() string {
	return "by name"
}

func (n *NameGlobalLookbookReviewAdjuster) Adjust(item *GlobalLookbookReview, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredGlobalLookbookReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalLookbookReviewAdjuster = (*TieredGlobalLookbookReviewAdjuster)(nil)

func (tglra *TieredGlobalLookbookReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tglra.Bounds))
}

func (tglra *TieredGlobalLookbookReviewAdjuster) Adjust(item *GlobalLookbookReview, value float64) float64 {
	for index := range len(tglra.Bounds) {
		if value <= tglra.Bounds[index] && index < len(tglra.Rates) {
			return value * tglra.Rates[index]
		}
	}
	return value
}

type GlobalLookbookReviewMarginOffsetAdjuster struct {
	Weight float64
}

var _ GlobalLookbookReviewAdjuster = (*GlobalLookbookReviewMarginOffsetAdjuster)(nil)

func (g *GlobalLookbookReviewMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", g.Weight)
}

func (g *GlobalLookbookReviewMarginOffsetAdjuster) Adjust(item *GlobalLookbookReview, value float64) float64 {
	return value + item.Margin*g.Weight
}

// GlobalLookbookReviewEngine runs the global lookbook review steps in order and keeps a trace of each.
type GlobalLookbookReviewEngine struct {
	Steps   []GlobalLookbookReviewAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalLookbookReviewEngine) Evaluate(item *GlobalLookbookReview) float64 {
	current := item.ProjectedTotal()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalLookbookReviewEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalLookbookReviewEngine) EvaluateAll(items []*GlobalLookbookReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalLookbookReviewEngine() *GlobalLookbookReviewEngine {
	return &GlobalLookbookReviewEngine{
		Steps: []GlobalLookbookReviewAdjuster{
			&CapGlobalLookbookReviewAdjuster{Cap: 23145.0},
			&MinimumGlobalLookbookReviewAdjuster{Minimum: 27.2},
			&NameGlobalLookbookReviewAdjuster{
				Factors: map[string]float64{"south": 1.3, "online": 1.12, "east": 1.08},
			},
			&TieredGlobalLookbookReviewAdjuster{Bounds: []float64{1777.0, 3559.0}, Rates: []float64{1.13, 0.95}},
			&GlobalLookbookReviewMarginOffsetAdjuster{Weight: 1.19},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 69641.8,
	}
}

// GlobalLookbookReviewReport totals of global lookbook reviews by name.
type GlobalLookbookReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalLookbookReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalLookbookReviewReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalLookbookReviewReport(title string, items []*GlobalLookbookReview, clockValue clock.Clock) *GlobalLookbookReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &GlobalLookbookReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeGlobalLookbookReview runs the default retry policy against a probe that succeeds late.
func ProbeGlobalLookbookReview() int {
	policy := retry.DefaultPolicy("global-lookbook-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalLookbookReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeGlobalLookbookReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
