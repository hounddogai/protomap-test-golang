package digest

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookWindowStatus where a lookbook window is in its life cycle.
type LookbookWindowStatus string

const (
	LookbookWindowStatusRequested LookbookWindowStatus = "requested"
	LookbookWindowStatusGranted   LookbookWindowStatus = "granted"
	LookbookWindowStatusRevoked   LookbookWindowStatus = "revoked"
	LookbookWindowStatusExpired   LookbookWindowStatus = "expired"
)

// LookbookWindow is one lookbook window, with what the planners need to act on it.
type LookbookWindow struct {
	Code         string
	Name         string
	Margin       float64
	Priority     int
	Pinned       bool
	DiscountRate float64
	Region       string
	LeadTimeDays int
	Limit        int
	Sequence     int
	BatchSize    int
	Status       LookbookWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookWindow) IsTerminal() bool {
	switch l.Status {
	case LookbookWindowStatusExpired:
		return true
	}
	return false
}

func (l *LookbookWindow) CanMoveTo(next LookbookWindowStatus) bool {
	switch l.Status {
	case LookbookWindowStatusRequested:
		switch next {
		case LookbookWindowStatusRevoked:
			return true
		}
		return false
	case LookbookWindowStatusGranted:
		return next == LookbookWindowStatusRevoked || next == LookbookWindowStatusExpired
	case LookbookWindowStatusRevoked:
		switch next {
		case LookbookWindowStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookWindow) MoveTo(next LookbookWindowStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook window %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookWindow) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LookbookWindow) WeightedVolume() float64 {
	return math.Round(float64(l.BatchSize)*float64(l.Sequence)*100) / 100
}

func (l *LookbookWindow) Copy() *LookbookWindow {
	return &LookbookWindow{
		Code:         l.Code,
		Name:         l.Name,
		Margin:       l.Margin,
		Priority:     l.Priority,
		Pinned:       l.Pinned,
		DiscountRate: l.DiscountRate,
		Region:       l.Region,
		LeadTimeDays: l.LeadTimeDays,
		Limit:        l.Limit,
		Sequence:     l.Sequence,
		BatchSize:    l.BatchSize,
		Status:       l.Status,
	}
}

func (l *LookbookWindow) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLookbookWindow starts a lookbook window in status requested.
func NewLookbookWindow(code string, name string) *LookbookWindow {
	return &LookbookWindow{
		Code:         code,
		Name:         name,
		Margin:       0.0,
		Priority:     0,
		Pinned:       false,
		DiscountRate: 0.0,
		Region:       "",
		LeadTimeDays: 0,
		Limit:        0,
		Sequence:     0,
		BatchSize:    0,
		Status:       LookbookWindowStatusRequested,
	}
}

// LookbookWindowRule is a rule a lookbook window must pass. Check returns its problems, or none.
type LookbookWindowRule interface {
	Check(item *LookbookWindow) []string
}

type LookbookWindowRequiredRegionRule struct {
	Message string
}

var _ LookbookWindowRule = (*LookbookWindowRequiredRegionRule)(nil)

func (l *LookbookWindowRequiredRegionRule) Check(item *LookbookWindow) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookWindowCodePrefixRule struct {
	Prefix string
}

var _ LookbookWindowRule = (*LookbookWindowCodePrefixRule)(nil)

func (l *LookbookWindowCodePrefixRule) Check(item *LookbookWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LookbookWindowRegionLengthRule struct {
	MaxLength int
}

var _ LookbookWindowRule = (*LookbookWindowRegionLengthRule)(nil)

func (l *LookbookWindowRegionLengthRule) Check(item *LookbookWindow) []string {
	size := len(item.Region)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookWindowPinnedGuardRule struct {
	Limit float64
}

var _ LookbookWindowRule = (*LookbookWindowPinnedGuardRule)(nil)

func (l *LookbookWindowPinnedGuardRule) Check(item *LookbookWindow) []string {
	if item.Pinned && item.Margin > l.Limit {
		return []string{fmt.Sprintf("margin %v exceeds %v while pinned", item.Margin, l.Limit)}
	}
	return []string{}
}

// LookbookWindowValidator runs every rule of a lookbook window.
type LookbookWindowValidator struct {
	Rules []LookbookWindowRule
}

func (l *LookbookWindowValidator) Validate(item *LookbookWindow) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookWindowValidator) RequireValid(item *LookbookWindow) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookWindowValidator) ValidateAll(items []*LookbookWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookWindowValidator() *LookbookWindowValidator {
	return &LookbookWindowValidator{
		Rules: []LookbookWindowRule{
			&LookbookWindowRequiredRegionRule{Message: "lookbook window needs an entry"},
			&LookbookWindowCodePrefixRule{Prefix: "X"},
			&LookbookWindowRegionLengthRule{MaxLength: 32},
			&LookbookWindowPinnedGuardRule{Limit: 1.7},
		},
	}
}

// LookbookWindowFactor is one step of the lookbook window calculation.
type LookbookWindowFactor interface {
	Describe() string
	Adjust(item *LookbookWindow, value float64) float64
}

type FlaggedLookbookWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookWindowFactor = (*FlaggedLookbookWindowAdjuster)(nil)

func (f *FlaggedLookbookWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookWindowAdjuster) Adjust(item *LookbookWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionLookbookWindowAdjuster struct {
	Factors map[string]float64
}

var _ LookbookWindowFactor = (*RegionLookbookWindowAdjuster)(nil)

func (r *RegionLookbookWindowAdjuster) Describe() string {
	return "by region"
}

func (r *RegionLookbookWindowAdjuster) Adjust(item *LookbookWindow, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLookbookWindowAdjuster struct {
	Cap float64
}

var _ LookbookWindowFactor = (*CapLookbookWindowAdjuster)(nil)

func (c *CapLookbookWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookWindowAdjuster) Adjust(item *LookbookWindow, value float64) float64 {
	return min(value, c.Cap)
}

type PercentLookbookWindowAdjuster struct {
	Percent float64
}

var _ LookbookWindowFactor = (*PercentLookbookWindowAdjuster)(nil)

func (p *PercentLookbookWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookWindowAdjuster) Adjust(item *LookbookWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLookbookWindowAdjuster struct {
	Minimum float64
}

var _ LookbookWindowFactor = (*MinimumLookbookWindowAdjuster)(nil)

func (m *MinimumLookbookWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookWindowAdjuster) Adjust(item *LookbookWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LookbookWindowEngine runs the lookbook window steps in order and keeps a trace of each.
type LookbookWindowEngine struct {
	Steps   []LookbookWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookWindowEngine) Run(item *LookbookWindow) float64 {
	current := item.WeightedVolume()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookWindowEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookWindowEngine) EvaluateAll(items []*LookbookWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLookbookWindowEngine(flagsValue *flags.Registry) *LookbookWindowEngine {
	return &LookbookWindowEngine{
		Steps: []LookbookWindowFactor{
			&FlaggedLookbookWindowAdjuster{Flags: flagsValue, Flag: "lookbook-window-adaptive", Percent: -6.4},
			&RegionLookbookWindowAdjuster{
				Factors: map[string]float64{"south": 1.36, "central": 1.22, "retail": 1.37},
			},
			&CapLookbookWindowAdjuster{Cap: 18985.0},
			&PercentLookbookWindowAdjuster{Percent: 13.1},
			&MinimumLookbookWindowAdjuster{Minimum: 21.9},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 76039.2,
	}
}

// LookbookWindowReport totals of lookbook windows by region.
type LookbookWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookWindowReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookWindowReport(title string, items []*LookbookWindow, clockValue clock.Clock) *LookbookWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &LookbookWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func LookbookWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyLookbookWindow names the band a lookbook window score falls in.
func ClassifyLookbookWindow(score float64) string {
	if score < 31.4 {
		return "watch"
	}
	if score < 62.4 {
		return "ok"
	}
	if score < 92.4 {
		return "critical"
	}
	if score < 95.7 {
		return "low"
	}
	return "minimal"
}

// LookbookWindowBudgetFit counts how many amounts fit in a budget of 80821.0, in order.
func LookbookWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80821.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
