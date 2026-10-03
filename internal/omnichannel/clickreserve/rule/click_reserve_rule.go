// Package rule holds the click reserve rule records of omnichannel's click reserve work, and the rules,
// stores, and calculations around them.
package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveRuleStatus where a click reserve rule is in its life cycle.
type ClickReserveRuleStatus string

const (
	ClickReserveRuleStatusNew     ClickReserveRuleStatus = "new"
	ClickReserveRuleStatusQueued  ClickReserveRuleStatus = "queued"
	ClickReserveRuleStatusRunning ClickReserveRuleStatus = "running"
	ClickReserveRuleStatusDone    ClickReserveRuleStatus = "done"
	ClickReserveRuleStatusFailed  ClickReserveRuleStatus = "failed"
)

// ClickReserveRule is a click reserve rule. Its code is unique within a tenant.
type ClickReserveRule struct {
	Code    string
	Label   string
	Visible bool
	Cost    float64
	OwnerID string
	Ceiling float64
	Status  ClickReserveRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveRule) IsTerminal() bool {
	switch c.Status {
	case ClickReserveRuleStatusFailed:
		return true
	}
	return false
}

func (c *ClickReserveRule) CanMoveTo(next ClickReserveRuleStatus) bool {
	switch c.Status {
	case ClickReserveRuleStatusNew:
		return next == ClickReserveRuleStatusQueued
	case ClickReserveRuleStatusQueued:
		return next == ClickReserveRuleStatusRunning || next == ClickReserveRuleStatusDone
	case ClickReserveRuleStatusRunning:
		return next == ClickReserveRuleStatusDone
	case ClickReserveRuleStatusDone:
		switch next {
		case ClickReserveRuleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveRule) MoveTo(next ClickReserveRuleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve rule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveRule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *ClickReserveRule) NetLoad() float64 {
	return math.Round((c.Ceiling+c.Cost)*100) / 100
}

func (c *ClickReserveRule) Copy() *ClickReserveRule {
	return &ClickReserveRule{
		Code:    c.Code,
		Label:   c.Label,
		Visible: c.Visible,
		Cost:    c.Cost,
		OwnerID: c.OwnerID,
		Ceiling: c.Ceiling,
		Status:  c.Status,
	}
}

func (c *ClickReserveRule) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClickReserveRule starts a click reserve rule in status new.
func NewClickReserveRule(code string, label string) *ClickReserveRule {
	return &ClickReserveRule{
		Code:    code,
		Label:   label,
		Visible: false,
		Cost:    0.0,
		OwnerID: "",
		Ceiling: 0.0,
		Status:  ClickReserveRuleStatusNew,
	}
}

// ClickReserveRuleStore keeps click reserve rules by code.
type ClickReserveRuleStore interface {
	Find(code string) (*ClickReserveRule, bool)
	Save(item *ClickReserveRule)
	Remove(code string) bool
	List() []*ClickReserveRule
}

// MemoryClickReserveRuleStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveRuleStore struct {
	Items map[string]*ClickReserveRule
	Order []string
}

var _ ClickReserveRuleStore = (*MemoryClickReserveRuleStore)(nil)

func (m *MemoryClickReserveRuleStore) Find(code string) (*ClickReserveRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveRuleStore) Save(item *ClickReserveRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveRuleStore) Remove(code string) bool {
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

func (m *MemoryClickReserveRuleStore) List() []*ClickReserveRule {
	out := []*ClickReserveRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveRuleStore() ClickReserveRuleStore {
	return &MemoryClickReserveRuleStore{Items: map[string]*ClickReserveRule{}, Order: []string{}}
}

// CachedClickReserveRuleStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveRuleStore struct {
	Inner  ClickReserveRuleStore
	Cache  *cache.TTLCache[*ClickReserveRule]
	Hits   int
	Misses int
}

var _ ClickReserveRuleStore = (*CachedClickReserveRuleStore)(nil)

func (c *CachedClickReserveRuleStore) Find(code string) (*ClickReserveRule, bool) {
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

func (c *CachedClickReserveRuleStore) Save(item *ClickReserveRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveRuleStore) List() []*ClickReserveRule {
	return c.Inner.List()
}

func NewCachedClickReserveRuleStore(inner ClickReserveRuleStore, ttl int, clockValue clock.Clock) ClickReserveRuleStore {
	return &CachedClickReserveRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveRuleQuery selects click reserve rules. Empty fields match all.
type ClickReserveRuleQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *ClickReserveRuleQuery) Matches(item *ClickReserveRule) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Cost < c.MinCost {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveRuleQuery) Apply(items []*ClickReserveRule) []*ClickReserveRule {
	matched := collections.Filter(items, func(candidate *ClickReserveRule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveRules(store ClickReserveRuleStore, query *ClickReserveRuleQuery) []*ClickReserveRule {
	return query.Apply(store.List())
}

// ClickReserveRuleStep is one step of the click reserve rule calculation.
type ClickReserveRuleStep interface {
	Describe() string
	Adjust(item *ClickReserveRule, value float64) float64
}

type PercentClickReserveRuleAdjuster struct {
	Percent float64
}

var _ ClickReserveRuleStep = (*PercentClickReserveRuleAdjuster)(nil)

func (p *PercentClickReserveRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveRuleAdjuster) Adjust(item *ClickReserveRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapClickReserveRuleAdjuster struct {
	Cap float64
}

var _ ClickReserveRuleStep = (*CapClickReserveRuleAdjuster)(nil)

func (c *CapClickReserveRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveRuleAdjuster) Adjust(item *ClickReserveRule, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumClickReserveRuleAdjuster struct {
	Minimum float64
}

var _ ClickReserveRuleStep = (*MinimumClickReserveRuleAdjuster)(nil)

func (m *MinimumClickReserveRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveRuleAdjuster) Adjust(item *ClickReserveRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredClickReserveRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveRuleStep = (*TieredClickReserveRuleAdjuster)(nil)

func (tcrra *TieredClickReserveRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrra.Bounds))
}

func (tcrra *TieredClickReserveRuleAdjuster) Adjust(item *ClickReserveRule, value float64) float64 {
	for index := range len(tcrra.Bounds) {
		if value <= tcrra.Bounds[index] && index < len(tcrra.Rates) {
			return value * tcrra.Rates[index]
		}
	}
	return value
}

type ClickReserveRuleCostOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveRuleStep = (*ClickReserveRuleCostOffsetAdjuster)(nil)

func (c *ClickReserveRuleCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", c.Weight)
}

func (c *ClickReserveRuleCostOffsetAdjuster) Adjust(item *ClickReserveRule, value float64) float64 {
	return value + item.Cost*c.Weight
}

// ClickReserveRuleEngine runs the click reserve rule steps in order and keeps a trace of each.
type ClickReserveRuleEngine struct {
	Steps   []ClickReserveRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveRuleEngine) Price(item *ClickReserveRule) float64 {
	current := item.NetLoad()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClickReserveRuleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveRuleEngine) EvaluateAll(items []*ClickReserveRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClickReserveRuleEngine() *ClickReserveRuleEngine {
	return &ClickReserveRuleEngine{
		Steps: []ClickReserveRuleStep{
			&PercentClickReserveRuleAdjuster{Percent: 20.1},
			&CapClickReserveRuleAdjuster{Cap: 2976.0},
			&MinimumClickReserveRuleAdjuster{Minimum: 44.8},
			&TieredClickReserveRuleAdjuster{Bounds: []float64{5201.0, 5785.0}, Rates: []float64{0.93, 0.99}},
			&ClickReserveRuleCostOffsetAdjuster{Weight: 0.27},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 41989.9,
	}
}

// ClickReserveRuleView how screens and exports show a click reserve rule.
type ClickReserveRuleView struct {
	Code        string
	Label       string
	VisibleText string
	CostText    string
	OwnerID     string
	Ceiling     string
	StatusLabel string
}

func ToClickReserveRuleView(item *ClickReserveRule) *ClickReserveRuleView {
	return &ClickReserveRuleView{
		Code:        item.Code,
		Label:       item.Label,
		VisibleText: fmt.Sprintf("%v", item.Visible),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		OwnerID:     item.OwnerID,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveRuleViews(items []*ClickReserveRule) []*ClickReserveRuleView {
	views := []*ClickReserveRuleView{}
	for _, item := range items {
		views = append(views, ToClickReserveRuleView(item))
	}
	return views
}

func SumClickReserveRuleView(view *ClickReserveRuleView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCost + parsedCeiling, nil
}

// ClickReserveRuleReport totals of click reserve rules by label.
type ClickReserveRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveRuleReport) Render() string {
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

func BuildClickReserveRuleReport(title string, items []*ClickReserveRule, clockValue clock.Clock) *ClickReserveRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &ClickReserveRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeClickReserveRuleCode puts a click reserve rule code in its canonical CRR- form.
func NormalizeClickReserveRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRR-") {
		return clean
	}
	return fmt.Sprintf("CRR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeClickReserveRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ClickReserveRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ClickReserveRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
