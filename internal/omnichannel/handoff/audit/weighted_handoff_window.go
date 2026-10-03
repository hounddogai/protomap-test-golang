package audit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedHandoffWindowStatus where a weighted handoff window is in its life cycle.
type WeightedHandoffWindowStatus string

const (
	WeightedHandoffWindowStatusIdle     WeightedHandoffWindowStatus = "idle"
	WeightedHandoffWindowStatusWarming  WeightedHandoffWindowStatus = "warming"
	WeightedHandoffWindowStatusReady    WeightedHandoffWindowStatus = "ready"
	WeightedHandoffWindowStatusDraining WeightedHandoffWindowStatus = "draining"
	WeightedHandoffWindowStatusStopped  WeightedHandoffWindowStatus = "stopped"
)

// WeightedHandoffWindow is a weighted handoff window. Its code is unique within a tenant.
type WeightedHandoffWindow struct {
	Code         string
	Label        string
	Margin       float64
	ReorderPoint int
	Channel      string
	Status       WeightedHandoffWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedHandoffWindow) IsTerminal() bool {
	switch w.Status {
	case WeightedHandoffWindowStatusStopped:
		return true
	}
	return false
}

func (w *WeightedHandoffWindow) CanMoveTo(next WeightedHandoffWindowStatus) bool {
	switch w.Status {
	case WeightedHandoffWindowStatusIdle:
		return next == WeightedHandoffWindowStatusDraining
	case WeightedHandoffWindowStatusWarming:
		return next == WeightedHandoffWindowStatusReady || next == WeightedHandoffWindowStatusDraining
	case WeightedHandoffWindowStatusReady:
		switch next {
		case WeightedHandoffWindowStatusDraining, WeightedHandoffWindowStatusStopped:
			return true
		}
		return false
	case WeightedHandoffWindowStatusDraining:
		switch next {
		case WeightedHandoffWindowStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedHandoffWindow) MoveTo(next WeightedHandoffWindowStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted handoff window %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedHandoffWindow) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WeightedHandoffWindow) ProjectedLoad() float64 {
	return math.Round((w.Margin+float64(w.ReorderPoint))*100) / 100
}

func (w *WeightedHandoffWindow) Copy() *WeightedHandoffWindow {
	return &WeightedHandoffWindow{
		Code:         w.Code,
		Label:        w.Label,
		Margin:       w.Margin,
		ReorderPoint: w.ReorderPoint,
		Channel:      w.Channel,
		Status:       w.Status,
	}
}

func (w *WeightedHandoffWindow) GroupKey() string {
	return text.Normalize(w.Channel)
}

// NewWeightedHandoffWindow starts a weighted handoff window in status idle.
func NewWeightedHandoffWindow(code string, label string) *WeightedHandoffWindow {
	return &WeightedHandoffWindow{
		Code:         code,
		Label:        label,
		Margin:       0.0,
		ReorderPoint: 0,
		Channel:      "",
		Status:       WeightedHandoffWindowStatusIdle,
	}
}

// WeightedHandoffWindowRule is a rule a weighted handoff window must pass. Check returns its problems, or
// none.
type WeightedHandoffWindowRule interface {
	Check(item *WeightedHandoffWindow) []string
}

type WeightedHandoffWindowAllowedLabelRule struct {
	Allowed []string
}

var _ WeightedHandoffWindowRule = (*WeightedHandoffWindowAllowedLabelRule)(nil)

func (w *WeightedHandoffWindowAllowedLabelRule) Check(item *WeightedHandoffWindow) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

type WeightedHandoffWindowLabelLengthRule struct {
	MaxLength int
}

var _ WeightedHandoffWindowRule = (*WeightedHandoffWindowLabelLengthRule)(nil)

func (w *WeightedHandoffWindowLabelLengthRule) Check(item *WeightedHandoffWindow) []string {
	size := len(item.Label)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedHandoffWindowReorderPointRangeRule struct {
	Min int
	Max int
}

var _ WeightedHandoffWindowRule = (*WeightedHandoffWindowReorderPointRangeRule)(nil)

func (w *WeightedHandoffWindowReorderPointRangeRule) Check(item *WeightedHandoffWindow) []string {
	value := item.ReorderPoint
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedHandoffWindowChannelLengthRule struct {
	MaxLength int
}

var _ WeightedHandoffWindowRule = (*WeightedHandoffWindowChannelLengthRule)(nil)

func (w *WeightedHandoffWindowChannelLengthRule) Check(item *WeightedHandoffWindow) []string {
	size := len(item.Channel)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedHandoffWindowRequiredChannelRule struct {
	Message string
}

var _ WeightedHandoffWindowRule = (*WeightedHandoffWindowRequiredChannelRule)(nil)

func (w *WeightedHandoffWindowRequiredChannelRule) Check(item *WeightedHandoffWindow) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedHandoffWindowCodePrefixRule struct {
	Prefix string
}

var _ WeightedHandoffWindowRule = (*WeightedHandoffWindowCodePrefixRule)(nil)

func (w *WeightedHandoffWindowCodePrefixRule) Check(item *WeightedHandoffWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

// WeightedHandoffWindowValidator runs every rule of a weighted handoff window.
type WeightedHandoffWindowValidator struct {
	Rules []WeightedHandoffWindowRule
}

func (w *WeightedHandoffWindowValidator) Validate(item *WeightedHandoffWindow) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedHandoffWindowValidator) RequireValid(item *WeightedHandoffWindow) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedHandoffWindowValidator) ValidateAll(items []*WeightedHandoffWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedHandoffWindowValidator() *WeightedHandoffWindowValidator {
	return &WeightedHandoffWindowValidator{
		Rules: []WeightedHandoffWindowRule{
			&WeightedHandoffWindowAllowedLabelRule{Allowed: []string{"strict", "strict", "weighted"}},
			&WeightedHandoffWindowLabelLengthRule{MaxLength: 80},
			&WeightedHandoffWindowReorderPointRangeRule{Min: 1000, Max: 3600},
			&WeightedHandoffWindowChannelLengthRule{MaxLength: 120},
			&WeightedHandoffWindowRequiredChannelRule{Message: "weighted handoff window needs this field"},
			&WeightedHandoffWindowCodePrefixRule{Prefix: "X"},
		},
	}
}

// WeightedHandoffWindowStore keeps weighted handoff windows by code.
type WeightedHandoffWindowStore interface {
	Find(code string) (*WeightedHandoffWindow, bool)
	Save(item *WeightedHandoffWindow)
	Remove(code string) bool
	List() []*WeightedHandoffWindow
}

// MemoryWeightedHandoffWindowStore keeps records in memory, in the order they were first saved.
type MemoryWeightedHandoffWindowStore struct {
	Items map[string]*WeightedHandoffWindow
	Order []string
}

var _ WeightedHandoffWindowStore = (*MemoryWeightedHandoffWindowStore)(nil)

func (m *MemoryWeightedHandoffWindowStore) Find(code string) (*WeightedHandoffWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedHandoffWindowStore) Save(item *WeightedHandoffWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedHandoffWindowStore) Remove(code string) bool {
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

func (m *MemoryWeightedHandoffWindowStore) List() []*WeightedHandoffWindow {
	out := []*WeightedHandoffWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedHandoffWindowStore() WeightedHandoffWindowStore {
	return &MemoryWeightedHandoffWindowStore{Items: map[string]*WeightedHandoffWindow{}, Order: []string{}}
}

// CachedWeightedHandoffWindowStore serves reads from a short-lived cache in front of another store.
type CachedWeightedHandoffWindowStore struct {
	Inner  WeightedHandoffWindowStore
	Cache  *cache.TTLCache[*WeightedHandoffWindow]
	Hits   int
	Misses int
}

var _ WeightedHandoffWindowStore = (*CachedWeightedHandoffWindowStore)(nil)

func (c *CachedWeightedHandoffWindowStore) Find(code string) (*WeightedHandoffWindow, bool) {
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

func (c *CachedWeightedHandoffWindowStore) Save(item *WeightedHandoffWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedHandoffWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedHandoffWindowStore) List() []*WeightedHandoffWindow {
	return c.Inner.List()
}

func NewCachedWeightedHandoffWindowStore(inner WeightedHandoffWindowStore, ttl int, clockValue clock.Clock) WeightedHandoffWindowStore {
	return &CachedWeightedHandoffWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedHandoffWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedHandoffWindowQuery selects weighted handoff windows. Empty fields match all.
type WeightedHandoffWindowQuery struct {
	Channel         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (w *WeightedHandoffWindowQuery) Matches(item *WeightedHandoffWindow) bool {
	if w.Channel != "" && text.Normalize(item.Channel) != text.Normalize(w.Channel) {
		return false
	}
	if item.ReorderPoint < w.MinReorderPoint {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedHandoffWindowQuery) Apply(items []*WeightedHandoffWindow) []*WeightedHandoffWindow {
	matched := collections.Filter(items, func(candidate *WeightedHandoffWindow) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedHandoffWindows(store WeightedHandoffWindowStore, query *WeightedHandoffWindowQuery) []*WeightedHandoffWindow {
	return query.Apply(store.List())
}

// WeightedHandoffWindowFactor is one step of the weighted handoff window calculation.
type WeightedHandoffWindowFactor interface {
	Describe() string
	Adjust(item *WeightedHandoffWindow, value float64) float64
}

type MinimumWeightedHandoffWindowAdjuster struct {
	Minimum float64
}

var _ WeightedHandoffWindowFactor = (*MinimumWeightedHandoffWindowAdjuster)(nil)

func (m *MinimumWeightedHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedHandoffWindowAdjuster) Adjust(item *WeightedHandoffWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredWeightedHandoffWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedHandoffWindowFactor = (*TieredWeightedHandoffWindowAdjuster)(nil)

func (twhwa *TieredWeightedHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twhwa.Bounds))
}

func (twhwa *TieredWeightedHandoffWindowAdjuster) Adjust(item *WeightedHandoffWindow, value float64) float64 {
	for index := range len(twhwa.Bounds) {
		if value <= twhwa.Bounds[index] && index < len(twhwa.Rates) {
			return value * twhwa.Rates[index]
		}
	}
	return value
}

type PercentWeightedHandoffWindowAdjuster struct {
	Percent float64
}

var _ WeightedHandoffWindowFactor = (*PercentWeightedHandoffWindowAdjuster)(nil)

func (p *PercentWeightedHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedHandoffWindowAdjuster) Adjust(item *WeightedHandoffWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelWeightedHandoffWindowAdjuster struct {
	Factors map[string]float64
}

var _ WeightedHandoffWindowFactor = (*ChannelWeightedHandoffWindowAdjuster)(nil)

func (c *ChannelWeightedHandoffWindowAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelWeightedHandoffWindowAdjuster) Adjust(item *WeightedHandoffWindow, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedHandoffWindowEngine runs the weighted handoff window steps in order and keeps a trace of each.
type WeightedHandoffWindowEngine struct {
	Steps   []WeightedHandoffWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedHandoffWindowEngine) Compute(item *WeightedHandoffWindow) float64 {
	current := item.ProjectedLoad()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedHandoffWindowEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedHandoffWindowEngine) EvaluateAll(items []*WeightedHandoffWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedHandoffWindowEngine() *WeightedHandoffWindowEngine {
	return &WeightedHandoffWindowEngine{
		Steps: []WeightedHandoffWindowFactor{
			&MinimumWeightedHandoffWindowAdjuster{Minimum: 32.8},
			&TieredWeightedHandoffWindowAdjuster{
				Bounds: []float64{256.0, 6198.0, 8557.0},
				Rates:  []float64{0.88, 0.81, 1.01},
			},
			&PercentWeightedHandoffWindowAdjuster{Percent: 24.1},
			&ChannelWeightedHandoffWindowAdjuster{Factors: map[string]float64{"central": 1.11, "east": 1.14}},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 65567.2,
	}
}

// WeightedHandoffWindowView how screens and exports show a weighted handoff window.
type WeightedHandoffWindowView struct {
	CodeText     string
	Label        string
	MarginText   string
	ReorderPoint string
	Channel      string
	StatusLabel  string
}

func ToWeightedHandoffWindowView(item *WeightedHandoffWindow) *WeightedHandoffWindowView {
	return &WeightedHandoffWindowView{
		CodeText:     item.Code,
		Label:        item.Label,
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Channel:      text.Truncate(item.Channel, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedHandoffWindowViews(items []*WeightedHandoffWindow) []*WeightedHandoffWindowView {
	views := []*WeightedHandoffWindowView{}
	for _, item := range items {
		views = append(views, ToWeightedHandoffWindowView(item))
	}
	return views
}

func SumWeightedHandoffWindowView(view *WeightedHandoffWindowView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedMargin + float64(parsedReorderPoint), nil
}

// WeightedHandoffWindowReport totals of weighted handoff windows by channel.
type WeightedHandoffWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedHandoffWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedHandoffWindowReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedHandoffWindowReport(title string, items []*WeightedHandoffWindow, clockValue clock.Clock) *WeightedHandoffWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &WeightedHandoffWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedHandoffWindowCode puts a weighted handoff window code in its canonical WHW- form.
func NormalizeWeightedHandoffWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WHW-") {
		return clean
	}
	return fmt.Sprintf("WHW-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWeightedHandoffWindow runs the default retry policy against a probe that succeeds late.
func ProbeWeightedHandoffWindow() int {
	policy := retry.DefaultPolicy("weighted-handoff-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// WeightedHandoffWindowBudgetFit counts how many amounts fit in a budget of 89528.0, in order.
func WeightedHandoffWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89528.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyWeightedHandoffWindow names the band a weighted handoff window score falls in.
func ClassifyWeightedHandoffWindow(score float64) string {
	if score < 5.2 {
		return "low"
	}
	if score < 18.7 {
		return "medium"
	}
	if score < 48.5 {
		return "watch"
	}
	if score < 68.8 {
		return "elevated"
	}
	return "ok"
}
