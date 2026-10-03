package mapping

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

// CappedShiftOverrideStatus where a capped shift override is in its life cycle.
type CappedShiftOverrideStatus string

const (
	CappedShiftOverrideStatusCreated   CappedShiftOverrideStatus = "created"
	CappedShiftOverrideStatusValidated CappedShiftOverrideStatus = "validated"
	CappedShiftOverrideStatusPublished CappedShiftOverrideStatus = "published"
	CappedShiftOverrideStatusRetired   CappedShiftOverrideStatus = "retired"
)

// CappedShiftOverride is a capped shift override as the shift team keeps it.
type CappedShiftOverride struct {
	Code       string
	Label      string
	Discount   float64
	Visible    bool
	Active     bool
	BasketSize int
	Status     CappedShiftOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedShiftOverride) IsTerminal() bool {
	switch c.Status {
	case CappedShiftOverrideStatusRetired:
		return true
	}
	return false
}

func (c *CappedShiftOverride) CanMoveTo(next CappedShiftOverrideStatus) bool {
	switch c.Status {
	case CappedShiftOverrideStatusCreated:
		switch next {
		case CappedShiftOverrideStatusRetired:
			return true
		}
		return false
	case CappedShiftOverrideStatusValidated:
		return next == CappedShiftOverrideStatusRetired
	case CappedShiftOverrideStatusPublished:
		switch next {
		case CappedShiftOverrideStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedShiftOverride) MoveTo(next CappedShiftOverrideStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped shift override %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedShiftOverride) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CappedShiftOverride) EffectiveLoad() float64 {
	return math.Round(float64(c.BasketSize)*c.Discount*100) / 100
}

func (c *CappedShiftOverride) Copy() *CappedShiftOverride {
	return &CappedShiftOverride{
		Code:       c.Code,
		Label:      c.Label,
		Discount:   c.Discount,
		Visible:    c.Visible,
		Active:     c.Active,
		BasketSize: c.BasketSize,
		Status:     c.Status,
	}
}

func (c *CappedShiftOverride) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedShiftOverride starts a capped shift override in status created.
func NewCappedShiftOverride(code string, label string) *CappedShiftOverride {
	return &CappedShiftOverride{
		Code:       code,
		Label:      label,
		Discount:   0.0,
		Visible:    false,
		Active:     false,
		BasketSize: 0,
		Status:     CappedShiftOverrideStatusCreated,
	}
}

// CappedShiftOverrideStore keeps capped shift overrides by code.
type CappedShiftOverrideStore interface {
	Find(code string) (*CappedShiftOverride, bool)
	Save(item *CappedShiftOverride)
	Remove(code string) bool
	List() []*CappedShiftOverride
}

// MemoryCappedShiftOverrideStore keeps records in memory, in the order they were first saved.
type MemoryCappedShiftOverrideStore struct {
	Items map[string]*CappedShiftOverride
	Order []string
}

var _ CappedShiftOverrideStore = (*MemoryCappedShiftOverrideStore)(nil)

func (m *MemoryCappedShiftOverrideStore) Find(code string) (*CappedShiftOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedShiftOverrideStore) Save(item *CappedShiftOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedShiftOverrideStore) Remove(code string) bool {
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

func (m *MemoryCappedShiftOverrideStore) List() []*CappedShiftOverride {
	out := []*CappedShiftOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedShiftOverrideStore() CappedShiftOverrideStore {
	return &MemoryCappedShiftOverrideStore{Items: map[string]*CappedShiftOverride{}, Order: []string{}}
}

// CachedCappedShiftOverrideStore serves reads from a short-lived cache in front of another store.
type CachedCappedShiftOverrideStore struct {
	Inner  CappedShiftOverrideStore
	Cache  *cache.TTLCache[*CappedShiftOverride]
	Hits   int
	Misses int
}

var _ CappedShiftOverrideStore = (*CachedCappedShiftOverrideStore)(nil)

func (c *CachedCappedShiftOverrideStore) Find(code string) (*CappedShiftOverride, bool) {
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

func (c *CachedCappedShiftOverrideStore) Save(item *CappedShiftOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedShiftOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedShiftOverrideStore) List() []*CappedShiftOverride {
	return c.Inner.List()
}

func NewCachedCappedShiftOverrideStore(inner CappedShiftOverrideStore, ttl int, clockValue clock.Clock) CappedShiftOverrideStore {
	return &CachedCappedShiftOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedShiftOverride](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedShiftOverrideQuery selects capped shift overrides. Empty fields match all.
type CappedShiftOverrideQuery struct {
	Label         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (c *CappedShiftOverrideQuery) Matches(item *CappedShiftOverride) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.BasketSize < c.MinBasketSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedShiftOverrideQuery) Apply(items []*CappedShiftOverride) []*CappedShiftOverride {
	matched := collections.Filter(items, func(candidate *CappedShiftOverride) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedShiftOverrides(store CappedShiftOverrideStore, query *CappedShiftOverrideQuery) []*CappedShiftOverride {
	return query.Apply(store.List())
}

// CappedShiftOverrideFactor is one step of the capped shift override calculation.
type CappedShiftOverrideFactor interface {
	Describe() string
	Adjust(item *CappedShiftOverride, value float64) float64
}

type CappedShiftOverrideDiscountOffsetAdjuster struct {
	Weight float64
}

var _ CappedShiftOverrideFactor = (*CappedShiftOverrideDiscountOffsetAdjuster)(nil)

func (c *CappedShiftOverrideDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *CappedShiftOverrideDiscountOffsetAdjuster) Adjust(item *CappedShiftOverride, value float64) float64 {
	return value + item.Discount*c.Weight
}

type CapCappedShiftOverrideAdjuster struct {
	Cap float64
}

var _ CappedShiftOverrideFactor = (*CapCappedShiftOverrideAdjuster)(nil)

func (c *CapCappedShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedShiftOverrideAdjuster) Adjust(item *CappedShiftOverride, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCappedShiftOverrideAdjuster struct {
	Minimum float64
}

var _ CappedShiftOverrideFactor = (*MinimumCappedShiftOverrideAdjuster)(nil)

func (m *MinimumCappedShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedShiftOverrideAdjuster) Adjust(item *CappedShiftOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCappedShiftOverrideAdjuster struct {
	Step float64
}

var _ CappedShiftOverrideFactor = (*RoundingCappedShiftOverrideAdjuster)(nil)

func (r *RoundingCappedShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedShiftOverrideAdjuster) Adjust(item *CappedShiftOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredCappedShiftOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedShiftOverrideFactor = (*TieredCappedShiftOverrideAdjuster)(nil)

func (tcsoa *TieredCappedShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsoa.Bounds))
}

func (tcsoa *TieredCappedShiftOverrideAdjuster) Adjust(item *CappedShiftOverride, value float64) float64 {
	for index := range len(tcsoa.Bounds) {
		if value <= tcsoa.Bounds[index] && index < len(tcsoa.Rates) {
			return value * tcsoa.Rates[index]
		}
	}
	return value
}

type LabelCappedShiftOverrideAdjuster struct {
	Factors map[string]float64
}

var _ CappedShiftOverrideFactor = (*LabelCappedShiftOverrideAdjuster)(nil)

func (l *LabelCappedShiftOverrideAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCappedShiftOverrideAdjuster) Adjust(item *CappedShiftOverride, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CappedShiftOverrideEngine runs the capped shift override steps in order and keeps a trace of each.
type CappedShiftOverrideEngine struct {
	Steps   []CappedShiftOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedShiftOverrideEngine) Compute(item *CappedShiftOverride) float64 {
	current := item.EffectiveLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedShiftOverrideEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedShiftOverrideEngine) EvaluateAll(items []*CappedShiftOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedShiftOverrideEngine() *CappedShiftOverrideEngine {
	return &CappedShiftOverrideEngine{
		Steps: []CappedShiftOverrideFactor{
			&CappedShiftOverrideDiscountOffsetAdjuster{Weight: 0.57},
			&CapCappedShiftOverrideAdjuster{Cap: 1891.0},
			&MinimumCappedShiftOverrideAdjuster{Minimum: 18.0},
			&RoundingCappedShiftOverrideAdjuster{Step: 0.25},
			&TieredCappedShiftOverrideAdjuster{
				Bounds: []float64{1723.0, 3633.0, 7967.0},
				Rates:  []float64{1.12, 0.87, 1.04},
			},
			&LabelCappedShiftOverrideAdjuster{
				Factors: map[string]float64{"north": 0.97, "west": 0.82, "central": 0.82},
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 2773.0,
	}
}

// CappedShiftOverrideView how screens and exports show a capped shift override.
type CappedShiftOverrideView struct {
	Code         string
	Label        string
	DiscountText string
	Visible      string
	Active       string
	BasketSize   string
	StatusLabel  string
}

func ToCappedShiftOverrideView(item *CappedShiftOverride) *CappedShiftOverrideView {
	return &CappedShiftOverrideView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Visible:      fmt.Sprintf("%v", item.Visible),
		Active:       fmt.Sprintf("%v", item.Active),
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedShiftOverrideViews(items []*CappedShiftOverride) []*CappedShiftOverrideView {
	views := []*CappedShiftOverrideView{}
	for _, item := range items {
		views = append(views, ToCappedShiftOverrideView(item))
	}
	return views
}

func SumCappedShiftOverrideView(view *CappedShiftOverrideView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedDiscount + float64(parsedBasketSize), nil
}

// CappedShiftOverrideReport totals of capped shift overrides by label.
type CappedShiftOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedShiftOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedShiftOverrideReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCappedShiftOverrideReport(title string, items []*CappedShiftOverride, clockValue clock.Clock) *CappedShiftOverrideReport {
	groups := collections.GroupBy(items, func(entry *CappedShiftOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedShiftOverride) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedShiftOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedShiftOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeCappedShiftOverrideCode puts a capped shift override code in its canonical CSO- form.
func NormalizeCappedShiftOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CSO-") {
		return clean
	}
	return fmt.Sprintf("CSO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CappedShiftOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ProbeCappedShiftOverride runs the default retry policy against a probe that succeeds late.
func ProbeCappedShiftOverride() int {
	policy := retry.DefaultPolicy("capped-shift-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
