package entry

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

// CashDrawerMappingStatus where a cash drawer mapping is in its life cycle.
type CashDrawerMappingStatus string

const (
	CashDrawerMappingStatusPlanned    CashDrawerMappingStatus = "planned"
	CashDrawerMappingStatusScheduled  CashDrawerMappingStatus = "scheduled"
	CashDrawerMappingStatusInProgress CashDrawerMappingStatus = "in_progress"
	CashDrawerMappingStatusCompleted  CashDrawerMappingStatus = "completed"
	CashDrawerMappingStatusCancelled  CashDrawerMappingStatus = "cancelled"
)

// CashDrawerMapping is one cash drawer mapping, with what the planners need to act on it.
type CashDrawerMapping struct {
	Code       string
	Name       string
	Cost       float64
	Attempts   int
	Archived   bool
	Score      float64
	WindowDays int
	Status     CashDrawerMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerMapping) IsTerminal() bool {
	switch c.Status {
	case CashDrawerMappingStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerMapping) CanMoveTo(next CashDrawerMappingStatus) bool {
	switch c.Status {
	case CashDrawerMappingStatusPlanned:
		switch next {
		case CashDrawerMappingStatusCompleted, CashDrawerMappingStatusCancelled:
			return true
		}
		return false
	case CashDrawerMappingStatusScheduled:
		return next == CashDrawerMappingStatusInProgress
	case CashDrawerMappingStatusInProgress:
		switch next {
		case CashDrawerMappingStatusCompleted:
			return true
		}
		return false
	case CashDrawerMappingStatusCompleted:
		return next == CashDrawerMappingStatusCancelled
	}
	return false
}

func (c *CashDrawerMapping) MoveTo(next CashDrawerMappingStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer mapping %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerMapping) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *CashDrawerMapping) EffectiveVolume() float64 {
	return math.Round((float64(c.Attempts)+c.Cost)*100) / 100
}

func (c *CashDrawerMapping) Copy() *CashDrawerMapping {
	return &CashDrawerMapping{
		Code:       c.Code,
		Name:       c.Name,
		Cost:       c.Cost,
		Attempts:   c.Attempts,
		Archived:   c.Archived,
		Score:      c.Score,
		WindowDays: c.WindowDays,
		Status:     c.Status,
	}
}

func (c *CashDrawerMapping) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCashDrawerMapping starts a cash drawer mapping in status planned.
func NewCashDrawerMapping(code string, name string) *CashDrawerMapping {
	return &CashDrawerMapping{
		Code:       code,
		Name:       name,
		Cost:       0.0,
		Attempts:   0,
		Archived:   false,
		Score:      0.0,
		WindowDays: 0,
		Status:     CashDrawerMappingStatusPlanned,
	}
}

// CashDrawerMappingStore keeps cash drawer mappings by code.
type CashDrawerMappingStore interface {
	Find(code string) (*CashDrawerMapping, bool)
	Save(item *CashDrawerMapping)
	Remove(code string) bool
	List() []*CashDrawerMapping
}

// MemoryCashDrawerMappingStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerMappingStore struct {
	Items map[string]*CashDrawerMapping
	Order []string
}

var _ CashDrawerMappingStore = (*MemoryCashDrawerMappingStore)(nil)

func (m *MemoryCashDrawerMappingStore) Find(code string) (*CashDrawerMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerMappingStore) Save(item *CashDrawerMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerMappingStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerMappingStore) List() []*CashDrawerMapping {
	out := []*CashDrawerMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerMappingStore() CashDrawerMappingStore {
	return &MemoryCashDrawerMappingStore{Items: map[string]*CashDrawerMapping{}, Order: []string{}}
}

// CachedCashDrawerMappingStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerMappingStore struct {
	Inner  CashDrawerMappingStore
	Cache  *cache.TTLCache[*CashDrawerMapping]
	Hits   int
	Misses int
}

var _ CashDrawerMappingStore = (*CachedCashDrawerMappingStore)(nil)

func (c *CachedCashDrawerMappingStore) Find(code string) (*CashDrawerMapping, bool) {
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

func (c *CachedCashDrawerMappingStore) Save(item *CashDrawerMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerMappingStore) List() []*CashDrawerMapping {
	return c.Inner.List()
}

func NewCachedCashDrawerMappingStore(inner CashDrawerMappingStore, ttl int, clockValue clock.Clock) CashDrawerMappingStore {
	return &CachedCashDrawerMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerMappingQuery selects cash drawer mappings. Empty fields match all.
type CashDrawerMappingQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *CashDrawerMappingQuery) Matches(item *CashDrawerMapping) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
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

func (c *CashDrawerMappingQuery) Apply(items []*CashDrawerMapping) []*CashDrawerMapping {
	matched := collections.Filter(items, func(candidate *CashDrawerMapping) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerMappings(store CashDrawerMappingStore, query *CashDrawerMappingQuery) []*CashDrawerMapping {
	return query.Apply(store.List())
}

// CashDrawerMappingAdjuster is one step of the cash drawer mapping calculation.
type CashDrawerMappingAdjuster interface {
	Describe() string
	Adjust(item *CashDrawerMapping, value float64) float64
}

type FlaggedCashDrawerMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerMappingAdjuster = (*FlaggedCashDrawerMappingAdjuster)(nil)

func (f *FlaggedCashDrawerMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerMappingAdjuster) Adjust(item *CashDrawerMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameCashDrawerMappingAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerMappingAdjuster = (*NameCashDrawerMappingAdjuster)(nil)

func (n *NameCashDrawerMappingAdjuster) Describe() string {
	return "by name"
}

func (n *NameCashDrawerMappingAdjuster) Adjust(item *CashDrawerMapping, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCashDrawerMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerMappingAdjuster = (*TieredCashDrawerMappingAdjuster)(nil)

func (tcdma *TieredCashDrawerMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdma.Bounds))
}

func (tcdma *TieredCashDrawerMappingAdjuster) Adjust(item *CashDrawerMapping, value float64) float64 {
	for index := range len(tcdma.Bounds) {
		if value <= tcdma.Bounds[index] && index < len(tcdma.Rates) {
			return value * tcdma.Rates[index]
		}
	}
	return value
}

type CapCashDrawerMappingAdjuster struct {
	Cap float64
}

var _ CashDrawerMappingAdjuster = (*CapCashDrawerMappingAdjuster)(nil)

func (c *CapCashDrawerMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerMappingAdjuster) Adjust(item *CashDrawerMapping, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCashDrawerMappingAdjuster struct {
	Percent float64
}

var _ CashDrawerMappingAdjuster = (*PercentCashDrawerMappingAdjuster)(nil)

func (p *PercentCashDrawerMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCashDrawerMappingAdjuster) Adjust(item *CashDrawerMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumCashDrawerMappingAdjuster struct {
	Minimum float64
}

var _ CashDrawerMappingAdjuster = (*MinimumCashDrawerMappingAdjuster)(nil)

func (m *MinimumCashDrawerMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerMappingAdjuster) Adjust(item *CashDrawerMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CashDrawerMappingEngine runs the cash drawer mapping steps in order and keeps a trace of each.
type CashDrawerMappingEngine struct {
	Steps   []CashDrawerMappingAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerMappingEngine) Price(item *CashDrawerMapping) float64 {
	current := item.EffectiveVolume()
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

func (c *CashDrawerMappingEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerMappingEngine) EvaluateAll(items []*CashDrawerMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCashDrawerMappingEngine(flagsValue *flags.Registry) *CashDrawerMappingEngine {
	return &CashDrawerMappingEngine{
		Steps: []CashDrawerMappingAdjuster{
			&FlaggedCashDrawerMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "cash-drawer-mapping-strict",
				Percent: 6.2,
			},
			&NameCashDrawerMappingAdjuster{Factors: map[string]float64{"west": 1.37}},
			&TieredCashDrawerMappingAdjuster{
				Bounds: []float64{5115.0, 9517.0, 9919.0},
				Rates:  []float64{0.9, 1.18, 1.04},
			},
			&CapCashDrawerMappingAdjuster{Cap: 24072.0},
			&PercentCashDrawerMappingAdjuster{Percent: 7.2},
			&MinimumCashDrawerMappingAdjuster{Minimum: 39.7},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 5760.2,
	}
}

// CashDrawerMappingView how screens and exports show a cash drawer mapping.
type CashDrawerMappingView struct {
	Code        string
	Name        string
	Cost        string
	Attempts    string
	Archived    string
	ScoreText   string
	WindowDays  string
	StatusLabel string
}

func ToCashDrawerMappingView(item *CashDrawerMapping) *CashDrawerMappingView {
	return &CashDrawerMappingView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 120),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		Archived:    fmt.Sprintf("%v", item.Archived),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerMappingViews(items []*CashDrawerMapping) []*CashDrawerMappingView {
	views := []*CashDrawerMappingView{}
	for _, item := range items {
		views = append(views, ToCashDrawerMappingView(item))
	}
	return views
}

func SumCashDrawerMappingView(view *CashDrawerMappingView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedCost + float64(parsedAttempts) + parsedScore, nil
}

func CashDrawerMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func CashDrawerMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CashDrawerMappingBudgetFit counts how many amounts fit in a budget of 5416.0, in order.
func CashDrawerMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5416.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCashDrawerMappingCode puts a cash drawer mapping code in its canonical CDM- form.
func NormalizeCashDrawerMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDM-") {
		return clean
	}
	return fmt.Sprintf("CDM-%v", strings.ReplaceAll(clean, " ", "-"))
}
