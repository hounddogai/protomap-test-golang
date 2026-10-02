package segment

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

// SafetyStockScoreStatus where a safety stock score is in its life cycle.
type SafetyStockScoreStatus string

const (
	SafetyStockScoreStatusDraft     SafetyStockScoreStatus = "draft"
	SafetyStockScoreStatusPending   SafetyStockScoreStatus = "pending"
	SafetyStockScoreStatusActive    SafetyStockScoreStatus = "active"
	SafetyStockScoreStatusSuspended SafetyStockScoreStatus = "suspended"
	SafetyStockScoreStatusClosed    SafetyStockScoreStatus = "closed"
)

// SafetyStockScore is one safety stock score, with what the planners need to act on it.
type SafetyStockScore struct {
	Code      string
	Name      string
	UnitPrice float64
	ShelfCode string
	Weight    float64
	Status    SafetyStockScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockScore) IsTerminal() bool {
	switch s.Status {
	case SafetyStockScoreStatusClosed:
		return true
	}
	return false
}

func (s *SafetyStockScore) CanMoveTo(next SafetyStockScoreStatus) bool {
	switch s.Status {
	case SafetyStockScoreStatusDraft:
		return next == SafetyStockScoreStatusPending || next == SafetyStockScoreStatusActive
	case SafetyStockScoreStatusPending:
		switch next {
		case SafetyStockScoreStatusActive:
			return true
		}
		return false
	case SafetyStockScoreStatusActive:
		return next == SafetyStockScoreStatusSuspended || next == SafetyStockScoreStatusClosed
	case SafetyStockScoreStatusSuspended:
		switch next {
		case SafetyStockScoreStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockScore) MoveTo(next SafetyStockScoreStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock score %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockScore) Label() string {
	return fmt.Sprintf("%v %v", "safety stock score", s.Code)
}

func (s *SafetyStockScore) AdjustedValue() float64 {
	return math.Round((s.UnitPrice-s.Weight)*100) / 100
}

func (s *SafetyStockScore) Copy() *SafetyStockScore {
	return &SafetyStockScore{
		Code:      s.Code,
		Name:      s.Name,
		UnitPrice: s.UnitPrice,
		ShelfCode: s.ShelfCode,
		Weight:    s.Weight,
		Status:    s.Status,
	}
}

func (s *SafetyStockScore) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSafetyStockScore starts a safety stock score in status draft.
func NewSafetyStockScore(code string, name string) *SafetyStockScore {
	return &SafetyStockScore{
		Code:      code,
		Name:      name,
		UnitPrice: 0.0,
		ShelfCode: "",
		Weight:    0.0,
		Status:    SafetyStockScoreStatusDraft,
	}
}

// SafetyStockScoreStore keeps safety stock scores by code.
type SafetyStockScoreStore interface {
	Find(code string) (*SafetyStockScore, bool)
	Save(item *SafetyStockScore)
	Remove(code string) bool
	List() []*SafetyStockScore
}

// MemorySafetyStockScoreStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockScoreStore struct {
	Items map[string]*SafetyStockScore
	Order []string
}

var _ SafetyStockScoreStore = (*MemorySafetyStockScoreStore)(nil)

func (m *MemorySafetyStockScoreStore) Find(code string) (*SafetyStockScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockScoreStore) Save(item *SafetyStockScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockScoreStore) Remove(code string) bool {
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

func (m *MemorySafetyStockScoreStore) List() []*SafetyStockScore {
	out := []*SafetyStockScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockScoreStore() SafetyStockScoreStore {
	return &MemorySafetyStockScoreStore{Items: map[string]*SafetyStockScore{}, Order: []string{}}
}

// CachedSafetyStockScoreStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockScoreStore struct {
	Inner  SafetyStockScoreStore
	Cache  *cache.TTLCache[*SafetyStockScore]
	Hits   int
	Misses int
}

var _ SafetyStockScoreStore = (*CachedSafetyStockScoreStore)(nil)

func (c *CachedSafetyStockScoreStore) Find(code string) (*SafetyStockScore, bool) {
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

func (c *CachedSafetyStockScoreStore) Save(item *SafetyStockScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockScoreStore) List() []*SafetyStockScore {
	return c.Inner.List()
}

func NewCachedSafetyStockScoreStore(inner SafetyStockScoreStore, ttl int, clockValue clock.Clock) SafetyStockScoreStore {
	return &CachedSafetyStockScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockScoreQuery selects safety stock scores. Empty fields match all.
type SafetyStockScoreQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *SafetyStockScoreQuery) Matches(item *SafetyStockScore) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockScoreQuery) Apply(items []*SafetyStockScore) []*SafetyStockScore {
	matched := collections.Filter(items, func(candidate *SafetyStockScore) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockScores(store SafetyStockScoreStore, query *SafetyStockScoreQuery) []*SafetyStockScore {
	return query.Apply(store.List())
}

// SafetyStockScoreAdjuster is one step of the safety stock score calculation.
type SafetyStockScoreAdjuster interface {
	Describe() string
	Adjust(item *SafetyStockScore, value float64) float64
}

type NameSafetyStockScoreAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockScoreAdjuster = (*NameSafetyStockScoreAdjuster)(nil)

func (n *NameSafetyStockScoreAdjuster) Describe() string {
	return "by name"
}

func (n *NameSafetyStockScoreAdjuster) Adjust(item *SafetyStockScore, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type SafetyStockScoreWeightOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockScoreAdjuster = (*SafetyStockScoreWeightOffsetAdjuster)(nil)

func (s *SafetyStockScoreWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", s.Weight)
}

func (s *SafetyStockScoreWeightOffsetAdjuster) Adjust(item *SafetyStockScore, value float64) float64 {
	return value + item.Weight*s.Weight
}

type FlaggedSafetyStockScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockScoreAdjuster = (*FlaggedSafetyStockScoreAdjuster)(nil)

func (f *FlaggedSafetyStockScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockScoreAdjuster) Adjust(item *SafetyStockScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSafetyStockScoreAdjuster struct {
	Cap float64
}

var _ SafetyStockScoreAdjuster = (*CapSafetyStockScoreAdjuster)(nil)

func (c *CapSafetyStockScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockScoreAdjuster) Adjust(item *SafetyStockScore, value float64) float64 {
	return min(value, c.Cap)
}

type PercentSafetyStockScoreAdjuster struct {
	Percent float64
}

var _ SafetyStockScoreAdjuster = (*PercentSafetyStockScoreAdjuster)(nil)

func (p *PercentSafetyStockScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockScoreAdjuster) Adjust(item *SafetyStockScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SafetyStockScoreEngine runs the safety stock score steps in order and keeps a trace of each.
type SafetyStockScoreEngine struct {
	Steps   []SafetyStockScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockScoreEngine) Run(item *SafetyStockScore) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SafetyStockScoreEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockScoreEngine) EvaluateAll(items []*SafetyStockScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSafetyStockScoreEngine(flagsValue *flags.Registry) *SafetyStockScoreEngine {
	return &SafetyStockScoreEngine{
		Steps: []SafetyStockScoreAdjuster{
			&NameSafetyStockScoreAdjuster{
				Factors: map[string]float64{"south": 1.25, "central": 1.14, "east": 1.0},
			},
			&SafetyStockScoreWeightOffsetAdjuster{Weight: 0.13},
			&FlaggedSafetyStockScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-score-capped",
				Percent: -4.9,
			},
			&CapSafetyStockScoreAdjuster{Cap: 33063.0},
			&PercentSafetyStockScoreAdjuster{Percent: -16.1},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 65741.7,
	}
}

// SafetyStockScoreView how screens and exports show a safety stock score.
type SafetyStockScoreView struct {
	CodeText      string
	Name          string
	UnitPrice     string
	ShelfCodeText string
	WeightText    string
	StatusLabel   string
}

func ToSafetyStockScoreView(item *SafetyStockScore) *SafetyStockScoreView {
	return &SafetyStockScoreView{
		CodeText:      item.Code,
		Name:          text.Truncate(item.Name, 40),
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ShelfCodeText: item.ShelfCode,
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockScoreViews(items []*SafetyStockScore) []*SafetyStockScoreView {
	views := []*SafetyStockScoreView{}
	for _, item := range items {
		views = append(views, ToSafetyStockScoreView(item))
	}
	return views
}

func SumSafetyStockScoreView(view *SafetyStockScoreView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedUnitPrice + parsedWeight, nil
}

// SafetyStockScoreReport totals of safety stock scores by name.
type SafetyStockScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockScoreReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildSafetyStockScoreReport(title string, items []*SafetyStockScore, clockValue clock.Clock) *SafetyStockScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &SafetyStockScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifySafetyStockScore names the band a safety stock score score falls in.
func ClassifySafetyStockScore(score float64) string {
	if score < 55.4 {
		return "watch"
	}
	if score < 83.8 {
		return "high"
	}
	return "minimal"
}

func SafetyStockScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// SafetyStockScoreBudgetFit counts how many amounts fit in a budget of 98220.0, in order.
func SafetyStockScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98220.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeSafetyStockScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
