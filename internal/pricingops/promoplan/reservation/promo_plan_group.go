package reservation

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanGroupStatus where a promo plan group is in its life cycle.
type PromoPlanGroupStatus string

const (
	PromoPlanGroupStatusPlanned    PromoPlanGroupStatus = "planned"
	PromoPlanGroupStatusScheduled  PromoPlanGroupStatus = "scheduled"
	PromoPlanGroupStatusInProgress PromoPlanGroupStatus = "in_progress"
	PromoPlanGroupStatusCompleted  PromoPlanGroupStatus = "completed"
	PromoPlanGroupStatusCancelled  PromoPlanGroupStatus = "cancelled"
)

// PromoPlanGroup is a promo plan group. Its code is unique within a tenant.
type PromoPlanGroup struct {
	Code      string
	Label     string
	Archived  bool
	Priority  int
	Amount    float64
	Threshold float64
	PackSize  int
	UnitPrice float64
	Status    PromoPlanGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanGroup) IsTerminal() bool {
	switch p.Status {
	case PromoPlanGroupStatusCancelled:
		return true
	}
	return false
}

func (p *PromoPlanGroup) CanMoveTo(next PromoPlanGroupStatus) bool {
	switch p.Status {
	case PromoPlanGroupStatusPlanned:
		switch next {
		case PromoPlanGroupStatusCompleted:
			return true
		}
		return false
	case PromoPlanGroupStatusScheduled:
		return next == PromoPlanGroupStatusInProgress || next == PromoPlanGroupStatusCompleted
	case PromoPlanGroupStatusInProgress:
		return next == PromoPlanGroupStatusCompleted || next == PromoPlanGroupStatusCancelled
	case PromoPlanGroupStatusCompleted:
		return next == PromoPlanGroupStatusCancelled
	}
	return false
}

func (p *PromoPlanGroup) MoveTo(next PromoPlanGroupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan group %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "promo plan group", p.Code)
}

func (p *PromoPlanGroup) NetExposure() float64 {
	return math.Round((p.Amount+p.UnitPrice)*100) / 100
}

func (p *PromoPlanGroup) Copy() *PromoPlanGroup {
	return &PromoPlanGroup{
		Code:      p.Code,
		Label:     p.Label,
		Archived:  p.Archived,
		Priority:  p.Priority,
		Amount:    p.Amount,
		Threshold: p.Threshold,
		PackSize:  p.PackSize,
		UnitPrice: p.UnitPrice,
		Status:    p.Status,
	}
}

func (p *PromoPlanGroup) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPromoPlanGroup starts a promo plan group in status planned.
func NewPromoPlanGroup(code string, label string) *PromoPlanGroup {
	return &PromoPlanGroup{
		Code:      code,
		Label:     label,
		Archived:  false,
		Priority:  0,
		Amount:    0.0,
		Threshold: 0.0,
		PackSize:  0,
		UnitPrice: 0.0,
		Status:    PromoPlanGroupStatusPlanned,
	}
}

// PromoPlanGroupStore keeps promo plan groups by code.
type PromoPlanGroupStore interface {
	Find(code string) (*PromoPlanGroup, bool)
	Save(item *PromoPlanGroup)
	Remove(code string) bool
	List() []*PromoPlanGroup
}

// MemoryPromoPlanGroupStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanGroupStore struct {
	Items map[string]*PromoPlanGroup
	Order []string
}

var _ PromoPlanGroupStore = (*MemoryPromoPlanGroupStore)(nil)

func (m *MemoryPromoPlanGroupStore) Find(code string) (*PromoPlanGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanGroupStore) Save(item *PromoPlanGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanGroupStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanGroupStore) List() []*PromoPlanGroup {
	out := []*PromoPlanGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanGroupStore() PromoPlanGroupStore {
	return &MemoryPromoPlanGroupStore{Items: map[string]*PromoPlanGroup{}, Order: []string{}}
}

// CachedPromoPlanGroupStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanGroupStore struct {
	Inner  PromoPlanGroupStore
	Cache  *cache.TTLCache[*PromoPlanGroup]
	Hits   int
	Misses int
}

var _ PromoPlanGroupStore = (*CachedPromoPlanGroupStore)(nil)

func (c *CachedPromoPlanGroupStore) Find(code string) (*PromoPlanGroup, bool) {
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

func (c *CachedPromoPlanGroupStore) Save(item *PromoPlanGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanGroupStore) List() []*PromoPlanGroup {
	return c.Inner.List()
}

func NewCachedPromoPlanGroupStore(inner PromoPlanGroupStore, ttl int, clockValue clock.Clock) PromoPlanGroupStore {
	return &CachedPromoPlanGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanGroupQuery selects promo plan groups. Empty fields match all.
type PromoPlanGroupQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (p *PromoPlanGroupQuery) Matches(item *PromoPlanGroup) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Priority < p.MinPriority {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanGroupQuery) Apply(items []*PromoPlanGroup) []*PromoPlanGroup {
	matched := collections.Filter(items, func(candidate *PromoPlanGroup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanGroups(store PromoPlanGroupStore, query *PromoPlanGroupQuery) []*PromoPlanGroup {
	return query.Apply(store.List())
}

// PromoPlanGroupModifier is one step of the promo plan group calculation.
type PromoPlanGroupModifier interface {
	Describe() string
	Adjust(item *PromoPlanGroup, value float64) float64
}

type FlaggedPromoPlanGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanGroupModifier = (*FlaggedPromoPlanGroupAdjuster)(nil)

func (f *FlaggedPromoPlanGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanGroupAdjuster) Adjust(item *PromoPlanGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPromoPlanGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanGroupModifier = (*TieredPromoPlanGroupAdjuster)(nil)

func (tppga *TieredPromoPlanGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppga.Bounds))
}

func (tppga *TieredPromoPlanGroupAdjuster) Adjust(item *PromoPlanGroup, value float64) float64 {
	for index := range len(tppga.Bounds) {
		if value <= tppga.Bounds[index] && index < len(tppga.Rates) {
			return value * tppga.Rates[index]
		}
	}
	return value
}

type MinimumPromoPlanGroupAdjuster struct {
	Minimum float64
}

var _ PromoPlanGroupModifier = (*MinimumPromoPlanGroupAdjuster)(nil)

func (m *MinimumPromoPlanGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanGroupAdjuster) Adjust(item *PromoPlanGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PromoPlanGroupAmountOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanGroupModifier = (*PromoPlanGroupAmountOffsetAdjuster)(nil)

func (p *PromoPlanGroupAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", p.Weight)
}

func (p *PromoPlanGroupAmountOffsetAdjuster) Adjust(item *PromoPlanGroup, value float64) float64 {
	return value + item.Amount*p.Weight
}

type LabelPromoPlanGroupAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanGroupModifier = (*LabelPromoPlanGroupAdjuster)(nil)

func (l *LabelPromoPlanGroupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPromoPlanGroupAdjuster) Adjust(item *PromoPlanGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PromoPlanGroupEngine runs the promo plan group steps in order and keeps a trace of each.
type PromoPlanGroupEngine struct {
	Steps   []PromoPlanGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanGroupEngine) Evaluate(item *PromoPlanGroup) float64 {
	current := item.NetExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PromoPlanGroupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanGroupEngine) EvaluateAll(items []*PromoPlanGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPromoPlanGroupEngine(flagsValue *flags.Registry) *PromoPlanGroupEngine {
	return &PromoPlanGroupEngine{
		Steps: []PromoPlanGroupModifier{
			&FlaggedPromoPlanGroupAdjuster{Flags: flagsValue, Flag: "promo-plan-group-regional", Percent: -8.2},
			&TieredPromoPlanGroupAdjuster{
				Bounds: []float64{2641.0, 7385.0, 7829.0, 8839.0},
				Rates:  []float64{0.87, 0.92, 0.89, 1.14},
			},
			&MinimumPromoPlanGroupAdjuster{Minimum: 44.8},
			&PromoPlanGroupAmountOffsetAdjuster{Weight: 0.49},
			&LabelPromoPlanGroupAdjuster{Factors: map[string]float64{"south": 1.12}},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 56700.5,
	}
}

// PromoPlanGroupView how screens and exports show a promo plan group.
type PromoPlanGroupView struct {
	Code         string
	LabelText    string
	Archived     string
	Priority     string
	Amount       string
	Threshold    string
	PackSizeText string
	UnitPrice    string
	StatusLabel  string
}

func ToPromoPlanGroupView(item *PromoPlanGroup) *PromoPlanGroupView {
	return &PromoPlanGroupView{
		Code:         item.Code,
		LabelText:    item.Label,
		Archived:     fmt.Sprintf("%v", item.Archived),
		Priority:     strconv.Itoa(item.Priority),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		PackSizeText: strconv.Itoa(item.PackSize),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanGroupViews(items []*PromoPlanGroup) []*PromoPlanGroupView {
	views := []*PromoPlanGroupView{}
	for _, item := range items {
		views = append(views, ToPromoPlanGroupView(item))
	}
	return views
}

func SumPromoPlanGroupView(view *PromoPlanGroupView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedPriority) + parsedAmount + parsedThreshold, nil
}

func MergePromoPlanGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PromoPlanGroupBudgetFit counts how many amounts fit in a budget of 49789.0, in order.
func PromoPlanGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49789.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
