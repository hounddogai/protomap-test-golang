package cappedbasketwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictBasketRollupStatus where a strict basket rollup is in its life cycle.
type StrictBasketRollupStatus string

const (
	StrictBasketRollupStatusIdle     StrictBasketRollupStatus = "idle"
	StrictBasketRollupStatusWarming  StrictBasketRollupStatus = "warming"
	StrictBasketRollupStatusReady    StrictBasketRollupStatus = "ready"
	StrictBasketRollupStatusDraining StrictBasketRollupStatus = "draining"
	StrictBasketRollupStatusStopped  StrictBasketRollupStatus = "stopped"
)

// StrictBasketRollup is one strict basket rollup, with what the planners need to act on it.
type StrictBasketRollup struct {
	Code       string
	Label      string
	Weight     float64
	Revision   int
	Aisle      string
	BasketSize int
	Cost       float64
	Currency   string
	Status     StrictBasketRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictBasketRollup) IsTerminal() bool {
	switch s.Status {
	case StrictBasketRollupStatusStopped:
		return true
	}
	return false
}

func (s *StrictBasketRollup) CanMoveTo(next StrictBasketRollupStatus) bool {
	switch s.Status {
	case StrictBasketRollupStatusIdle:
		return next == StrictBasketRollupStatusReady
	case StrictBasketRollupStatusWarming:
		return next == StrictBasketRollupStatusReady
	case StrictBasketRollupStatusReady:
		switch next {
		case StrictBasketRollupStatusStopped:
			return true
		}
		return false
	case StrictBasketRollupStatusDraining:
		return next == StrictBasketRollupStatusStopped
	}
	return false
}

func (s *StrictBasketRollup) MoveTo(next StrictBasketRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict basket rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *StrictBasketRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "strict basket rollup", s.Code)
}

func (s *StrictBasketRollup) WeightedVolume() float64 {
	return math.Round(s.Cost*float64(s.Revision)*100) / 100
}

func (s *StrictBasketRollup) Copy() *StrictBasketRollup {
	return &StrictBasketRollup{
		Code:       s.Code,
		Label:      s.Label,
		Weight:     s.Weight,
		Revision:   s.Revision,
		Aisle:      s.Aisle,
		BasketSize: s.BasketSize,
		Cost:       s.Cost,
		Currency:   s.Currency,
		Status:     s.Status,
	}
}

func (s *StrictBasketRollup) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStrictBasketRollup starts a strict basket rollup in status idle.
func NewStrictBasketRollup(code string, label string) *StrictBasketRollup {
	return &StrictBasketRollup{
		Code:       code,
		Label:      label,
		Weight:     0.0,
		Revision:   0,
		Aisle:      "",
		BasketSize: 0,
		Cost:       0.0,
		Currency:   "",
		Status:     StrictBasketRollupStatusIdle,
	}
}

// StrictBasketRollupStore keeps strict basket rollups by code.
type StrictBasketRollupStore interface {
	Find(code string) (*StrictBasketRollup, bool)
	Save(item *StrictBasketRollup)
	Remove(code string) bool
	List() []*StrictBasketRollup
}

// MemoryStrictBasketRollupStore keeps records in memory, in the order they were first saved.
type MemoryStrictBasketRollupStore struct {
	Items map[string]*StrictBasketRollup
	Order []string
}

var _ StrictBasketRollupStore = (*MemoryStrictBasketRollupStore)(nil)

func (m *MemoryStrictBasketRollupStore) Find(code string) (*StrictBasketRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictBasketRollupStore) Save(item *StrictBasketRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictBasketRollupStore) Remove(code string) bool {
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

func (m *MemoryStrictBasketRollupStore) List() []*StrictBasketRollup {
	out := []*StrictBasketRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictBasketRollupStore() StrictBasketRollupStore {
	return &MemoryStrictBasketRollupStore{Items: map[string]*StrictBasketRollup{}, Order: []string{}}
}

// CachedStrictBasketRollupStore serves reads from a short-lived cache in front of another store.
type CachedStrictBasketRollupStore struct {
	Inner  StrictBasketRollupStore
	Cache  *cache.TTLCache[*StrictBasketRollup]
	Hits   int
	Misses int
}

var _ StrictBasketRollupStore = (*CachedStrictBasketRollupStore)(nil)

func (c *CachedStrictBasketRollupStore) Find(code string) (*StrictBasketRollup, bool) {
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

func (c *CachedStrictBasketRollupStore) Save(item *StrictBasketRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictBasketRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictBasketRollupStore) List() []*StrictBasketRollup {
	return c.Inner.List()
}

func NewCachedStrictBasketRollupStore(inner StrictBasketRollupStore, ttl int, clockValue clock.Clock) StrictBasketRollupStore {
	return &CachedStrictBasketRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictBasketRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictBasketRollupQuery selects strict basket rollups. Empty fields match all.
type StrictBasketRollupQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (s *StrictBasketRollupQuery) Matches(item *StrictBasketRollup) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Revision < s.MinRevision {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictBasketRollupQuery) Apply(items []*StrictBasketRollup) []*StrictBasketRollup {
	matched := collections.Filter(items, func(candidate *StrictBasketRollup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictBasketRollups(store StrictBasketRollupStore, query *StrictBasketRollupQuery) []*StrictBasketRollup {
	return query.Apply(store.List())
}

// StrictBasketRollupFactor is one step of the strict basket rollup calculation.
type StrictBasketRollupFactor interface {
	Describe() string
	Adjust(item *StrictBasketRollup, value float64) float64
}

type RoundingStrictBasketRollupAdjuster struct {
	Step float64
}

var _ StrictBasketRollupFactor = (*RoundingStrictBasketRollupAdjuster)(nil)

func (r *RoundingStrictBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictBasketRollupAdjuster) Adjust(item *StrictBasketRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumStrictBasketRollupAdjuster struct {
	Minimum float64
}

var _ StrictBasketRollupFactor = (*MinimumStrictBasketRollupAdjuster)(nil)

func (m *MinimumStrictBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictBasketRollupAdjuster) Adjust(item *StrictBasketRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapStrictBasketRollupAdjuster struct {
	Cap float64
}

var _ StrictBasketRollupFactor = (*CapStrictBasketRollupAdjuster)(nil)

func (c *CapStrictBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictBasketRollupAdjuster) Adjust(item *StrictBasketRollup, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedStrictBasketRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictBasketRollupFactor = (*FlaggedStrictBasketRollupAdjuster)(nil)

func (f *FlaggedStrictBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictBasketRollupAdjuster) Adjust(item *StrictBasketRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredStrictBasketRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictBasketRollupFactor = (*TieredStrictBasketRollupAdjuster)(nil)

func (tsbra *TieredStrictBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsbra.Bounds))
}

func (tsbra *TieredStrictBasketRollupAdjuster) Adjust(item *StrictBasketRollup, value float64) float64 {
	for index := range len(tsbra.Bounds) {
		if value <= tsbra.Bounds[index] && index < len(tsbra.Rates) {
			return value * tsbra.Rates[index]
		}
	}
	return value
}

// StrictBasketRollupEngine runs the strict basket rollup steps in order and keeps a trace of each.
type StrictBasketRollupEngine struct {
	Steps   []StrictBasketRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictBasketRollupEngine) Run(item *StrictBasketRollup) float64 {
	current := item.WeightedVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictBasketRollupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictBasketRollupEngine) EvaluateAll(items []*StrictBasketRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStrictBasketRollupEngine(flagsValue *flags.Registry) *StrictBasketRollupEngine {
	return &StrictBasketRollupEngine{
		Steps: []StrictBasketRollupFactor{
			&RoundingStrictBasketRollupAdjuster{Step: 1.0},
			&MinimumStrictBasketRollupAdjuster{Minimum: 19.9},
			&CapStrictBasketRollupAdjuster{Cap: 35049.0},
			&FlaggedStrictBasketRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-basket-rollup-fallback",
				Percent: 3.5,
			},
			&TieredStrictBasketRollupAdjuster{Bounds: []float64{1116.0, 6989.0}, Rates: []float64{1.11, 0.83}},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 77861.5,
	}
}

// StrictBasketRollupView how screens and exports show a strict basket rollup.
type StrictBasketRollupView struct {
	Code           string
	LabelText      string
	Weight         string
	RevisionText   string
	AisleText      string
	BasketSizeText string
	Cost           string
	Currency       string
	StatusLabel    string
}

func ToStrictBasketRollupView(item *StrictBasketRollup) *StrictBasketRollupView {
	return &StrictBasketRollupView{
		Code:           item.Code,
		LabelText:      item.Label,
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		RevisionText:   strconv.Itoa(item.Revision),
		AisleText:      item.Aisle,
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Cost:           strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Currency:       item.Currency,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToStrictBasketRollupViews(items []*StrictBasketRollup) []*StrictBasketRollupView {
	views := []*StrictBasketRollupView{}
	for _, item := range items {
		views = append(views, ToStrictBasketRollupView(item))
	}
	return views
}

func SumStrictBasketRollupView(view *StrictBasketRollupView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedWeight + float64(parsedRevision) + float64(parsedBasketSize), nil
}

// StrictBasketRollupReport totals of strict basket rollups by label.
type StrictBasketRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictBasketRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictBasketRollupReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStrictBasketRollupReport(title string, items []*StrictBasketRollup, clockValue clock.Clock) *StrictBasketRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &StrictBasketRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func StrictBasketRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// StrictBasketRollupBudgetFit counts how many amounts fit in a budget of 92357.0, in order.
func StrictBasketRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92357.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StrictBasketRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeStrictBasketRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
