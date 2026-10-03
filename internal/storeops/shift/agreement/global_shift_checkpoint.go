package agreement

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

// GlobalShiftCheckpointStatus where a global shift checkpoint is in its life cycle.
type GlobalShiftCheckpointStatus string

const (
	GlobalShiftCheckpointStatusOpen     GlobalShiftCheckpointStatus = "open"
	GlobalShiftCheckpointStatusInReview GlobalShiftCheckpointStatus = "in_review"
	GlobalShiftCheckpointStatusResolved GlobalShiftCheckpointStatus = "resolved"
	GlobalShiftCheckpointStatusReopened GlobalShiftCheckpointStatus = "reopened"
	GlobalShiftCheckpointStatusArchived GlobalShiftCheckpointStatus = "archived"
)

// GlobalShiftCheckpoint is the record of a global shift checkpoint and its current status.
type GlobalShiftCheckpoint struct {
	Code        string
	Name        string
	OwnerID     string
	Description string
	Title       string
	MarginRate  float64
	Sequence    int
	Region      string
	VendorID    string
	PromoCode   string
	Retries     int
	Status      GlobalShiftCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalShiftCheckpoint) IsTerminal() bool {
	switch g.Status {
	case GlobalShiftCheckpointStatusArchived:
		return true
	}
	return false
}

func (g *GlobalShiftCheckpoint) CanMoveTo(next GlobalShiftCheckpointStatus) bool {
	switch g.Status {
	case GlobalShiftCheckpointStatusOpen:
		switch next {
		case GlobalShiftCheckpointStatusResolved, GlobalShiftCheckpointStatusReopened:
			return true
		}
		return false
	case GlobalShiftCheckpointStatusInReview:
		switch next {
		case GlobalShiftCheckpointStatusReopened:
			return true
		}
		return false
	case GlobalShiftCheckpointStatusResolved:
		return next == GlobalShiftCheckpointStatusArchived
	case GlobalShiftCheckpointStatusReopened:
		switch next {
		case GlobalShiftCheckpointStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalShiftCheckpoint) MoveTo(next GlobalShiftCheckpointStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global shift checkpoint %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalShiftCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Name)
}

func (g *GlobalShiftCheckpoint) EffectiveTotal() float64 {
	return math.Round((float64(g.Sequence)-float64(g.Retries))*100) / 100
}

func (g *GlobalShiftCheckpoint) Copy() *GlobalShiftCheckpoint {
	return &GlobalShiftCheckpoint{
		Code:        g.Code,
		Name:        g.Name,
		OwnerID:     g.OwnerID,
		Description: g.Description,
		Title:       g.Title,
		MarginRate:  g.MarginRate,
		Sequence:    g.Sequence,
		Region:      g.Region,
		VendorID:    g.VendorID,
		PromoCode:   g.PromoCode,
		Retries:     g.Retries,
		Status:      g.Status,
	}
}

func (g *GlobalShiftCheckpoint) GroupKey() string {
	return text.Normalize(g.Region)
}

// NewGlobalShiftCheckpoint starts a global shift checkpoint in status open.
func NewGlobalShiftCheckpoint(code string, name string) *GlobalShiftCheckpoint {
	return &GlobalShiftCheckpoint{
		Code:        code,
		Name:        name,
		OwnerID:     "",
		Description: "",
		Title:       "",
		MarginRate:  0.0,
		Sequence:    0,
		Region:      "",
		VendorID:    "",
		PromoCode:   "",
		Retries:     0,
		Status:      GlobalShiftCheckpointStatusOpen,
	}
}

// GlobalShiftCheckpointFactor is one step of the global shift checkpoint calculation.
type GlobalShiftCheckpointFactor interface {
	Describe() string
	Adjust(item *GlobalShiftCheckpoint, value float64) float64
}

type RoundingGlobalShiftCheckpointAdjuster struct {
	Step float64
}

var _ GlobalShiftCheckpointFactor = (*RoundingGlobalShiftCheckpointAdjuster)(nil)

func (r *RoundingGlobalShiftCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalShiftCheckpointAdjuster) Adjust(item *GlobalShiftCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapGlobalShiftCheckpointAdjuster struct {
	Cap float64
}

var _ GlobalShiftCheckpointFactor = (*CapGlobalShiftCheckpointAdjuster)(nil)

func (c *CapGlobalShiftCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalShiftCheckpointAdjuster) Adjust(item *GlobalShiftCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type PercentGlobalShiftCheckpointAdjuster struct {
	Percent float64
}

var _ GlobalShiftCheckpointFactor = (*PercentGlobalShiftCheckpointAdjuster)(nil)

func (p *PercentGlobalShiftCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalShiftCheckpointAdjuster) Adjust(item *GlobalShiftCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type GlobalShiftCheckpointMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ GlobalShiftCheckpointFactor = (*GlobalShiftCheckpointMarginRateOffsetAdjuster)(nil)

func (g *GlobalShiftCheckpointMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", g.Weight)
}

func (g *GlobalShiftCheckpointMarginRateOffsetAdjuster) Adjust(item *GlobalShiftCheckpoint, value float64) float64 {
	return value + item.MarginRate*g.Weight
}

type RegionGlobalShiftCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ GlobalShiftCheckpointFactor = (*RegionGlobalShiftCheckpointAdjuster)(nil)

func (r *RegionGlobalShiftCheckpointAdjuster) Describe() string {
	return "by region"
}

func (r *RegionGlobalShiftCheckpointAdjuster) Adjust(item *GlobalShiftCheckpoint, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// GlobalShiftCheckpointEngine runs the global shift checkpoint steps in order and keeps a trace of each.
type GlobalShiftCheckpointEngine struct {
	Steps   []GlobalShiftCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalShiftCheckpointEngine) Run(item *GlobalShiftCheckpoint) float64 {
	current := item.EffectiveTotal()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalShiftCheckpointEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalShiftCheckpointEngine) EvaluateAll(items []*GlobalShiftCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalShiftCheckpointEngine() *GlobalShiftCheckpointEngine {
	return &GlobalShiftCheckpointEngine{
		Steps: []GlobalShiftCheckpointFactor{
			&RoundingGlobalShiftCheckpointAdjuster{Step: 0.05},
			&CapGlobalShiftCheckpointAdjuster{Cap: 13376.0},
			&PercentGlobalShiftCheckpointAdjuster{Percent: 19.0},
			&GlobalShiftCheckpointMarginRateOffsetAdjuster{Weight: 1.99},
			&RegionGlobalShiftCheckpointAdjuster{Factors: map[string]float64{"west": 1.03, "retail": 1.05}},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 64334.9,
	}
}

// GlobalShiftCheckpointView how screens and exports show a global shift checkpoint.
type GlobalShiftCheckpointView struct {
	Code         string
	Name         string
	OwnerID      string
	Description  string
	TitleText    string
	MarginRate   string
	Sequence     string
	Region       string
	VendorIDText string
	PromoCode    string
	RetriesText  string
	StatusLabel  string
}

func ToGlobalShiftCheckpointView(item *GlobalShiftCheckpoint) *GlobalShiftCheckpointView {
	return &GlobalShiftCheckpointView{
		Code:         item.Code,
		Name:         item.Name,
		OwnerID:      item.OwnerID,
		Description:  item.Description,
		TitleText:    text.Truncate(item.Title, 64),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Sequence:     strconv.Itoa(item.Sequence),
		Region:       item.Region,
		VendorIDText: item.VendorID,
		PromoCode:    item.PromoCode,
		RetriesText:  strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalShiftCheckpointViews(items []*GlobalShiftCheckpoint) []*GlobalShiftCheckpointView {
	views := []*GlobalShiftCheckpointView{}
	for _, item := range items {
		views = append(views, ToGlobalShiftCheckpointView(item))
	}
	return views
}

func SumGlobalShiftCheckpointView(view *GlobalShiftCheckpointView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedMarginRate + float64(parsedSequence) + float64(parsedRetries), nil
}

// GlobalShiftCheckpointReport totals of global shift checkpoints by region.
type GlobalShiftCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalShiftCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalShiftCheckpointReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"region", "count", "total", "share"})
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

func BuildGlobalShiftCheckpointReport(title string, items []*GlobalShiftCheckpoint, clockValue clock.Clock) *GlobalShiftCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &GlobalShiftCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeGlobalShiftCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeGlobalShiftCheckpoint() int {
	policy := retry.DefaultPolicy("global-shift-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalShiftCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeGlobalShiftCheckpointCode puts a global shift checkpoint code in its canonical GSC- form.
func NormalizeGlobalShiftCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GSC-") {
		return clean
	}
	return fmt.Sprintf("GSC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeGlobalShiftCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
