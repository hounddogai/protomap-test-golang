package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveDemandCycleStatus where a adaptive demand cycle is in its life cycle.
type AdaptiveDemandCycleStatus string

const (
	AdaptiveDemandCycleStatusProposed  AdaptiveDemandCycleStatus = "proposed"
	AdaptiveDemandCycleStatusApproved  AdaptiveDemandCycleStatus = "approved"
	AdaptiveDemandCycleStatusRejected  AdaptiveDemandCycleStatus = "rejected"
	AdaptiveDemandCycleStatusWithdrawn AdaptiveDemandCycleStatus = "withdrawn"
)

// AdaptiveDemandCycle is one adaptive demand cycle, with what the planners need to act on it.
type AdaptiveDemandCycle struct {
	Code         string
	Title        string
	GraceDays    int
	LeadTimeDays int
	StoreID      string
	Status       AdaptiveDemandCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveDemandCycle) IsTerminal() bool {
	switch a.Status {
	case AdaptiveDemandCycleStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptiveDemandCycle) CanMoveTo(next AdaptiveDemandCycleStatus) bool {
	switch a.Status {
	case AdaptiveDemandCycleStatusProposed:
		switch next {
		case AdaptiveDemandCycleStatusRejected:
			return true
		}
		return false
	case AdaptiveDemandCycleStatusApproved:
		return next == AdaptiveDemandCycleStatusRejected || next == AdaptiveDemandCycleStatusWithdrawn
	case AdaptiveDemandCycleStatusRejected:
		switch next {
		case AdaptiveDemandCycleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveDemandCycle) MoveTo(next AdaptiveDemandCycleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive demand cycle %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveDemandCycle) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Title)
}

func (a *AdaptiveDemandCycle) ProjectedLoad() float64 {
	return math.Round((float64(a.GraceDays)+float64(a.LeadTimeDays))*100) / 100
}

func (a *AdaptiveDemandCycle) Copy() *AdaptiveDemandCycle {
	return &AdaptiveDemandCycle{
		Code:         a.Code,
		Title:        a.Title,
		GraceDays:    a.GraceDays,
		LeadTimeDays: a.LeadTimeDays,
		StoreID:      a.StoreID,
		Status:       a.Status,
	}
}

func (a *AdaptiveDemandCycle) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveDemandCycle starts a adaptive demand cycle in status proposed.
func NewAdaptiveDemandCycle(code string, title string) *AdaptiveDemandCycle {
	return &AdaptiveDemandCycle{
		Code:         code,
		Title:        title,
		GraceDays:    0,
		LeadTimeDays: 0,
		StoreID:      "",
		Status:       AdaptiveDemandCycleStatusProposed,
	}
}

// AdaptiveDemandCycleStore keeps adaptive demand cycles by code.
type AdaptiveDemandCycleStore interface {
	Find(code string) (*AdaptiveDemandCycle, bool)
	Save(item *AdaptiveDemandCycle)
	Remove(code string) bool
	List() []*AdaptiveDemandCycle
}

// MemoryAdaptiveDemandCycleStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveDemandCycleStore struct {
	Items map[string]*AdaptiveDemandCycle
	Order []string
}

var _ AdaptiveDemandCycleStore = (*MemoryAdaptiveDemandCycleStore)(nil)

func (m *MemoryAdaptiveDemandCycleStore) Find(code string) (*AdaptiveDemandCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveDemandCycleStore) Save(item *AdaptiveDemandCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveDemandCycleStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveDemandCycleStore) List() []*AdaptiveDemandCycle {
	out := []*AdaptiveDemandCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveDemandCycleStore() AdaptiveDemandCycleStore {
	return &MemoryAdaptiveDemandCycleStore{Items: map[string]*AdaptiveDemandCycle{}, Order: []string{}}
}

// CachedAdaptiveDemandCycleStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveDemandCycleStore struct {
	Inner  AdaptiveDemandCycleStore
	Cache  *cache.TTLCache[*AdaptiveDemandCycle]
	Hits   int
	Misses int
}

var _ AdaptiveDemandCycleStore = (*CachedAdaptiveDemandCycleStore)(nil)

func (c *CachedAdaptiveDemandCycleStore) Find(code string) (*AdaptiveDemandCycle, bool) {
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

func (c *CachedAdaptiveDemandCycleStore) Save(item *AdaptiveDemandCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveDemandCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveDemandCycleStore) List() []*AdaptiveDemandCycle {
	return c.Inner.List()
}

func NewCachedAdaptiveDemandCycleStore(inner AdaptiveDemandCycleStore, ttl int, clockValue clock.Clock) AdaptiveDemandCycleStore {
	return &CachedAdaptiveDemandCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveDemandCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveDemandCycleQuery selects adaptive demand cycles. Empty fields match all.
type AdaptiveDemandCycleQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (a *AdaptiveDemandCycleQuery) Matches(item *AdaptiveDemandCycle) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.GraceDays < a.MinGraceDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveDemandCycleQuery) Apply(items []*AdaptiveDemandCycle) []*AdaptiveDemandCycle {
	matched := collections.Filter(items, func(candidate *AdaptiveDemandCycle) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveDemandCycles(store AdaptiveDemandCycleStore, query *AdaptiveDemandCycleQuery) []*AdaptiveDemandCycle {
	return query.Apply(store.List())
}

// AdaptiveDemandCycleModifier is one step of the adaptive demand cycle calculation.
type AdaptiveDemandCycleModifier interface {
	Describe() string
	Adjust(item *AdaptiveDemandCycle, value float64) float64
}

type CapAdaptiveDemandCycleAdjuster struct {
	Cap float64
}

var _ AdaptiveDemandCycleModifier = (*CapAdaptiveDemandCycleAdjuster)(nil)

func (c *CapAdaptiveDemandCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveDemandCycleAdjuster) Adjust(item *AdaptiveDemandCycle, value float64) float64 {
	return min(value, c.Cap)
}

type AdaptiveDemandCycleLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveDemandCycleModifier = (*AdaptiveDemandCycleLeadTimeDaysOffsetAdjuster)(nil)

func (a *AdaptiveDemandCycleLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", a.Weight)
}

func (a *AdaptiveDemandCycleLeadTimeDaysOffsetAdjuster) Adjust(item *AdaptiveDemandCycle, value float64) float64 {
	return value + float64(item.LeadTimeDays)*a.Weight
}

type FlaggedAdaptiveDemandCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveDemandCycleModifier = (*FlaggedAdaptiveDemandCycleAdjuster)(nil)

func (f *FlaggedAdaptiveDemandCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveDemandCycleAdjuster) Adjust(item *AdaptiveDemandCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredAdaptiveDemandCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveDemandCycleModifier = (*TieredAdaptiveDemandCycleAdjuster)(nil)

func (tadca *TieredAdaptiveDemandCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tadca.Bounds))
}

func (tadca *TieredAdaptiveDemandCycleAdjuster) Adjust(item *AdaptiveDemandCycle, value float64) float64 {
	for index := range len(tadca.Bounds) {
		if value <= tadca.Bounds[index] && index < len(tadca.Rates) {
			return value * tadca.Rates[index]
		}
	}
	return value
}

type PercentAdaptiveDemandCycleAdjuster struct {
	Percent float64
}

var _ AdaptiveDemandCycleModifier = (*PercentAdaptiveDemandCycleAdjuster)(nil)

func (p *PercentAdaptiveDemandCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveDemandCycleAdjuster) Adjust(item *AdaptiveDemandCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptiveDemandCycleEngine runs the adaptive demand cycle steps in order and keeps a trace of each.
type AdaptiveDemandCycleEngine struct {
	Steps   []AdaptiveDemandCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveDemandCycleEngine) Compute(item *AdaptiveDemandCycle) float64 {
	current := item.ProjectedLoad()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptiveDemandCycleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveDemandCycleEngine) EvaluateAll(items []*AdaptiveDemandCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAdaptiveDemandCycleEngine(flagsValue *flags.Registry) *AdaptiveDemandCycleEngine {
	return &AdaptiveDemandCycleEngine{
		Steps: []AdaptiveDemandCycleModifier{
			&CapAdaptiveDemandCycleAdjuster{Cap: 3979.0},
			&AdaptiveDemandCycleLeadTimeDaysOffsetAdjuster{Weight: 0.38},
			&FlaggedAdaptiveDemandCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-demand-cycle-primary",
				Percent: -3.7,
			},
			&TieredAdaptiveDemandCycleAdjuster{
				Bounds: []float64{558.0, 2405.0, 6174.0},
				Rates:  []float64{0.95, 1.01, 1.06},
			},
			&PercentAdaptiveDemandCycleAdjuster{Percent: 1.4},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 66078.9,
	}
}

// AdaptiveDemandCycleView how screens and exports show a adaptive demand cycle.
type AdaptiveDemandCycleView struct {
	Code          string
	Title         string
	GraceDaysText string
	LeadTimeDays  string
	StoreID       string
	StatusLabel   string
}

func ToAdaptiveDemandCycleView(item *AdaptiveDemandCycle) *AdaptiveDemandCycleView {
	return &AdaptiveDemandCycleView{
		Code:          item.Code,
		Title:         item.Title,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		StoreID:       text.Truncate(item.StoreID, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveDemandCycleViews(items []*AdaptiveDemandCycle) []*AdaptiveDemandCycleView {
	views := []*AdaptiveDemandCycleView{}
	for _, item := range items {
		views = append(views, ToAdaptiveDemandCycleView(item))
	}
	return views
}

func SumAdaptiveDemandCycleView(view *AdaptiveDemandCycleView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedLeadTimeDays), nil
}

func AdaptiveDemandCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// AdaptiveDemandCycleBudgetFit counts how many amounts fit in a budget of 34087.0, in order.
func AdaptiveDemandCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34087.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeAdaptiveDemandCycleCode puts a adaptive demand cycle code in its canonical ADC- form.
func NormalizeAdaptiveDemandCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ADC-") {
		return clean
	}
	return fmt.Sprintf("ADC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyAdaptiveDemandCycle names the band a adaptive demand cycle score falls in.
func ClassifyAdaptiveDemandCycle(score float64) string {
	if score < 16.7 {
		return "ok"
	}
	if score < 24.2 {
		return "watch"
	}
	if score < 61.1 {
		return "elevated"
	}
	if score < 67.8 {
		return "minimal"
	}
	return "low"
}
