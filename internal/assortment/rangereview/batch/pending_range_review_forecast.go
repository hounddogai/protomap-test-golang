package batch

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingRangeReviewForecastStatus where a pending range review forecast is in its life cycle.
type PendingRangeReviewForecastStatus string

const (
	PendingRangeReviewForecastStatusRequested PendingRangeReviewForecastStatus = "requested"
	PendingRangeReviewForecastStatusGranted   PendingRangeReviewForecastStatus = "granted"
	PendingRangeReviewForecastStatusRevoked   PendingRangeReviewForecastStatus = "revoked"
	PendingRangeReviewForecastStatusExpired   PendingRangeReviewForecastStatus = "expired"
)

// PendingRangeReviewForecast is one pending range review forecast, with what the planners need to act on it.
type PendingRangeReviewForecast struct {
	Code     string
	Label    string
	StartsAt int
	Cost     float64
	Segment  string
	Aisle    string
	Approved bool
	Ratio    float64
	Rate     float64
	Pinned   bool
	Status   PendingRangeReviewForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingRangeReviewForecast) IsTerminal() bool {
	switch p.Status {
	case PendingRangeReviewForecastStatusExpired:
		return true
	}
	return false
}

func (p *PendingRangeReviewForecast) CanMoveTo(next PendingRangeReviewForecastStatus) bool {
	switch p.Status {
	case PendingRangeReviewForecastStatusRequested:
		switch next {
		case PendingRangeReviewForecastStatusGranted, PendingRangeReviewForecastStatusExpired:
			return true
		}
		return false
	case PendingRangeReviewForecastStatusGranted:
		return next == PendingRangeReviewForecastStatusRevoked || next == PendingRangeReviewForecastStatusExpired
	case PendingRangeReviewForecastStatusRevoked:
		switch next {
		case PendingRangeReviewForecastStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingRangeReviewForecast) MoveTo(next PendingRangeReviewForecastStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending range review forecast %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PendingRangeReviewForecast) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PendingRangeReviewForecast) NetVolume() float64 {
	return math.Round((p.Cost+p.Rate)*100) / 100
}

func (p *PendingRangeReviewForecast) Copy() *PendingRangeReviewForecast {
	return &PendingRangeReviewForecast{
		Code:     p.Code,
		Label:    p.Label,
		StartsAt: p.StartsAt,
		Cost:     p.Cost,
		Segment:  p.Segment,
		Aisle:    p.Aisle,
		Approved: p.Approved,
		Ratio:    p.Ratio,
		Rate:     p.Rate,
		Pinned:   p.Pinned,
		Status:   p.Status,
	}
}

func (p *PendingRangeReviewForecast) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPendingRangeReviewForecast starts a pending range review forecast in status requested.
func NewPendingRangeReviewForecast(code string, label string) *PendingRangeReviewForecast {
	return &PendingRangeReviewForecast{
		Code:     code,
		Label:    label,
		StartsAt: 0,
		Cost:     0.0,
		Segment:  "",
		Aisle:    "",
		Approved: false,
		Ratio:    0.0,
		Rate:     0.0,
		Pinned:   false,
		Status:   PendingRangeReviewForecastStatusRequested,
	}
}

// PendingRangeReviewForecastRule is a rule a pending range review forecast must pass. Check returns its
// problems, or none.
type PendingRangeReviewForecastRule interface {
	Check(item *PendingRangeReviewForecast) []string
}

type PendingRangeReviewForecastRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PendingRangeReviewForecastRule = (*PendingRangeReviewForecastRatioRangeRule)(nil)

func (p *PendingRangeReviewForecastRatioRangeRule) Check(item *PendingRangeReviewForecast) []string {
	value := item.Ratio
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, p.Max))
	}
	return problems
}

type PendingRangeReviewForecastLabelLengthRule struct {
	MaxLength int
}

var _ PendingRangeReviewForecastRule = (*PendingRangeReviewForecastLabelLengthRule)(nil)

func (p *PendingRangeReviewForecastLabelLengthRule) Check(item *PendingRangeReviewForecast) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRangeReviewForecastCodeLengthRule struct {
	MaxLength int
}

var _ PendingRangeReviewForecastRule = (*PendingRangeReviewForecastCodeLengthRule)(nil)

func (p *PendingRangeReviewForecastCodeLengthRule) Check(item *PendingRangeReviewForecast) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRangeReviewForecastStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PendingRangeReviewForecastRule = (*PendingRangeReviewForecastStartsAtRangeRule)(nil)

func (p *PendingRangeReviewForecastStartsAtRangeRule) Check(item *PendingRangeReviewForecast) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingRangeReviewForecastAisleLengthRule struct {
	MaxLength int
}

var _ PendingRangeReviewForecastRule = (*PendingRangeReviewForecastAisleLengthRule)(nil)

func (p *PendingRangeReviewForecastAisleLengthRule) Check(item *PendingRangeReviewForecast) []string {
	size := len(item.Aisle)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRangeReviewForecastRequiredCodeRule struct {
	Message string
}

var _ PendingRangeReviewForecastRule = (*PendingRangeReviewForecastRequiredCodeRule)(nil)

func (p *PendingRangeReviewForecastRequiredCodeRule) Check(item *PendingRangeReviewForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingRangeReviewForecastValidator runs every rule of a pending range review forecast.
type PendingRangeReviewForecastValidator struct {
	Rules []PendingRangeReviewForecastRule
}

func (p *PendingRangeReviewForecastValidator) Validate(item *PendingRangeReviewForecast) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingRangeReviewForecastValidator) RequireValid(item *PendingRangeReviewForecast) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingRangeReviewForecastValidator) ValidateAll(items []*PendingRangeReviewForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingRangeReviewForecastValidator() *PendingRangeReviewForecastValidator {
	return &PendingRangeReviewForecastValidator{
		Rules: []PendingRangeReviewForecastRule{
			&PendingRangeReviewForecastRatioRangeRule{Min: 9.9, Max: 1372.3},
			&PendingRangeReviewForecastLabelLengthRule{MaxLength: 32},
			&PendingRangeReviewForecastCodeLengthRule{MaxLength: 16},
			&PendingRangeReviewForecastStartsAtRangeRule{Min: 16, Max: 1000},
			&PendingRangeReviewForecastAisleLengthRule{MaxLength: 255},
			&PendingRangeReviewForecastRequiredCodeRule{Message: "pending range review forecast needs an entry"},
		},
	}
}

// PendingRangeReviewForecastStore keeps pending range review forecasts by code.
type PendingRangeReviewForecastStore interface {
	Find(code string) (*PendingRangeReviewForecast, bool)
	Save(item *PendingRangeReviewForecast)
	Remove(code string) bool
	List() []*PendingRangeReviewForecast
}

// MemoryPendingRangeReviewForecastStore keeps records in memory, in the order they were first saved.
type MemoryPendingRangeReviewForecastStore struct {
	Items map[string]*PendingRangeReviewForecast
	Order []string
}

var _ PendingRangeReviewForecastStore = (*MemoryPendingRangeReviewForecastStore)(nil)

func (m *MemoryPendingRangeReviewForecastStore) Find(code string) (*PendingRangeReviewForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingRangeReviewForecastStore) Save(item *PendingRangeReviewForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingRangeReviewForecastStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryPendingRangeReviewForecastStore) List() []*PendingRangeReviewForecast {
	out := []*PendingRangeReviewForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingRangeReviewForecastStore() PendingRangeReviewForecastStore {
	return &MemoryPendingRangeReviewForecastStore{
		Items: map[string]*PendingRangeReviewForecast{},
		Order: []string{},
	}
}

// CachedPendingRangeReviewForecastStore serves reads from a short-lived cache in front of another store.
type CachedPendingRangeReviewForecastStore struct {
	Inner  PendingRangeReviewForecastStore
	Cache  *cache.TTLCache[*PendingRangeReviewForecast]
	Hits   int
	Misses int
}

var _ PendingRangeReviewForecastStore = (*CachedPendingRangeReviewForecastStore)(nil)

func (c *CachedPendingRangeReviewForecastStore) Find(code string) (*PendingRangeReviewForecast, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedPendingRangeReviewForecastStore) Save(item *PendingRangeReviewForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingRangeReviewForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingRangeReviewForecastStore) List() []*PendingRangeReviewForecast {
	return c.Inner.List()
}

func NewCachedPendingRangeReviewForecastStore(inner PendingRangeReviewForecastStore, ttl int, clockValue clock.Clock) PendingRangeReviewForecastStore {
	return &CachedPendingRangeReviewForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingRangeReviewForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingRangeReviewForecastQuery selects pending range review forecasts. Empty fields match all.
type PendingRangeReviewForecastQuery struct {
	Segment  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (p *PendingRangeReviewForecastQuery) Matches(item *PendingRangeReviewForecast) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.Cost < p.MinCost {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingRangeReviewForecastQuery) Apply(items []*PendingRangeReviewForecast) []*PendingRangeReviewForecast {
	matched := collections.Filter(items, func(candidate *PendingRangeReviewForecast) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingRangeReviewForecasts(store PendingRangeReviewForecastStore, query *PendingRangeReviewForecastQuery) []*PendingRangeReviewForecast {
	return query.Apply(store.List())
}

// PendingRangeReviewForecastFactor is one step of the pending range review forecast calculation.
type PendingRangeReviewForecastFactor interface {
	Describe() string
	Adjust(item *PendingRangeReviewForecast, value float64) float64
}

type PendingRangeReviewForecastCostOffsetAdjuster struct {
	Weight float64
}

var _ PendingRangeReviewForecastFactor = (*PendingRangeReviewForecastCostOffsetAdjuster)(nil)

func (p *PendingRangeReviewForecastCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PendingRangeReviewForecastCostOffsetAdjuster) Adjust(item *PendingRangeReviewForecast, value float64) float64 {
	return value + item.Cost*p.Weight
}

type MinimumPendingRangeReviewForecastAdjuster struct {
	Minimum float64
}

var _ PendingRangeReviewForecastFactor = (*MinimumPendingRangeReviewForecastAdjuster)(nil)

func (m *MinimumPendingRangeReviewForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingRangeReviewForecastAdjuster) Adjust(item *PendingRangeReviewForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPendingRangeReviewForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingRangeReviewForecastFactor = (*FlaggedPendingRangeReviewForecastAdjuster)(nil)

func (f *FlaggedPendingRangeReviewForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingRangeReviewForecastAdjuster) Adjust(item *PendingRangeReviewForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPendingRangeReviewForecastAdjuster struct {
	Percent float64
}

var _ PendingRangeReviewForecastFactor = (*PercentPendingRangeReviewForecastAdjuster)(nil)

func (p *PercentPendingRangeReviewForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingRangeReviewForecastAdjuster) Adjust(item *PendingRangeReviewForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPendingRangeReviewForecastAdjuster struct {
	Cap float64
}

var _ PendingRangeReviewForecastFactor = (*CapPendingRangeReviewForecastAdjuster)(nil)

func (c *CapPendingRangeReviewForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingRangeReviewForecastAdjuster) Adjust(item *PendingRangeReviewForecast, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPendingRangeReviewForecastAdjuster struct {
	Step float64
}

var _ PendingRangeReviewForecastFactor = (*RoundingPendingRangeReviewForecastAdjuster)(nil)

func (r *RoundingPendingRangeReviewForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingRangeReviewForecastAdjuster) Adjust(item *PendingRangeReviewForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PendingRangeReviewForecastEngine runs the pending range review forecast steps in order and keeps a trace of
// each.
type PendingRangeReviewForecastEngine struct {
	Steps   []PendingRangeReviewForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingRangeReviewForecastEngine) Evaluate(item *PendingRangeReviewForecast) float64 {
	current := item.NetVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingRangeReviewForecastEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingRangeReviewForecastEngine) EvaluateAll(items []*PendingRangeReviewForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingRangeReviewForecastEngine(flagsValue *flags.Registry) *PendingRangeReviewForecastEngine {
	return &PendingRangeReviewForecastEngine{
		Steps: []PendingRangeReviewForecastFactor{
			&PendingRangeReviewForecastCostOffsetAdjuster{Weight: 0.36},
			&MinimumPendingRangeReviewForecastAdjuster{Minimum: 8.9},
			&FlaggedPendingRangeReviewForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-range-review-forecast-fallback",
				Percent: 1.8,
			},
			&PercentPendingRangeReviewForecastAdjuster{Percent: 7.0},
			&CapPendingRangeReviewForecastAdjuster{Cap: 43525.0},
			&RoundingPendingRangeReviewForecastAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 16588.0,
	}
}

// PendingRangeReviewForecastView how screens and exports show a pending range review forecast.
type PendingRangeReviewForecastView struct {
	Code         string
	Label        string
	StartsAt     string
	CostText     string
	SegmentText  string
	AisleText    string
	ApprovedText string
	Ratio        string
	Rate         string
	Pinned       string
	StatusLabel  string
}

func ToPendingRangeReviewForecastView(item *PendingRangeReviewForecast) *PendingRangeReviewForecastView {
	return &PendingRangeReviewForecastView{
		Code:         text.Truncate(item.Code, 40),
		Label:        item.Label,
		StartsAt:     strconv.Itoa(item.StartsAt),
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		SegmentText:  item.Segment,
		AisleText:    item.Aisle,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingRangeReviewForecastViews(items []*PendingRangeReviewForecast) []*PendingRangeReviewForecastView {
	views := []*PendingRangeReviewForecastView{}
	for _, item := range items {
		views = append(views, ToPendingRangeReviewForecastView(item))
	}
	return views
}

func SumPendingRangeReviewForecastView(view *PendingRangeReviewForecastView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedStartsAt) + parsedCost + parsedRatio, nil
}

// PendingRangeReviewForecastReport totals of pending range review forecasts by segment.
type PendingRangeReviewForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingRangeReviewForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingRangeReviewForecastReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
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

func BuildPendingRangeReviewForecastReport(title string, items []*PendingRangeReviewForecast, clockValue clock.Clock) *PendingRangeReviewForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &PendingRangeReviewForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PendingRangeReviewForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbePendingRangeReviewForecast runs the default retry policy against a probe that succeeds late.
func ProbePendingRangeReviewForecast() int {
	policy := retry.DefaultPolicy("pending-range-review-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
