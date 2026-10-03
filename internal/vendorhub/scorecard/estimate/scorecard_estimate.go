// Package estimate holds the scorecard estimate records of vendorhub's scorecard work, and the rules, stores,
// and calculations around them.
package estimate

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

// ScorecardEstimateStatus where a scorecard estimate is in its life cycle.
type ScorecardEstimateStatus string

const (
	ScorecardEstimateStatusProposed  ScorecardEstimateStatus = "proposed"
	ScorecardEstimateStatusApproved  ScorecardEstimateStatus = "approved"
	ScorecardEstimateStatusRejected  ScorecardEstimateStatus = "rejected"
	ScorecardEstimateStatusWithdrawn ScorecardEstimateStatus = "withdrawn"
)

// ScorecardEstimate is the record of a scorecard estimate and its current status.
type ScorecardEstimate struct {
	Code     string
	Name     string
	Cost     float64
	Rate     float64
	Category string
	Active   bool
	Status   ScorecardEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardEstimate) IsTerminal() bool {
	switch s.Status {
	case ScorecardEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScorecardEstimate) CanMoveTo(next ScorecardEstimateStatus) bool {
	switch s.Status {
	case ScorecardEstimateStatusProposed:
		return next == ScorecardEstimateStatusWithdrawn
	case ScorecardEstimateStatusApproved:
		switch next {
		case ScorecardEstimateStatusRejected, ScorecardEstimateStatusWithdrawn:
			return true
		}
		return false
	case ScorecardEstimateStatusRejected:
		return next == ScorecardEstimateStatusWithdrawn
	}
	return false
}

func (s *ScorecardEstimate) MoveTo(next ScorecardEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardEstimate) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ScorecardEstimate) NetExposure() float64 {
	return math.Round(s.Rate*s.Cost*100) / 100
}

func (s *ScorecardEstimate) Copy() *ScorecardEstimate {
	return &ScorecardEstimate{
		Code:     s.Code,
		Name:     s.Name,
		Cost:     s.Cost,
		Rate:     s.Rate,
		Category: s.Category,
		Active:   s.Active,
		Status:   s.Status,
	}
}

func (s *ScorecardEstimate) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScorecardEstimate starts a scorecard estimate in status proposed.
func NewScorecardEstimate(code string, name string) *ScorecardEstimate {
	return &ScorecardEstimate{
		Code:     code,
		Name:     name,
		Cost:     0.0,
		Rate:     0.0,
		Category: "",
		Active:   false,
		Status:   ScorecardEstimateStatusProposed,
	}
}

// ScorecardEstimateStore keeps scorecard estimates by code.
type ScorecardEstimateStore interface {
	Find(code string) (*ScorecardEstimate, bool)
	Save(item *ScorecardEstimate)
	Remove(code string) bool
	List() []*ScorecardEstimate
}

// MemoryScorecardEstimateStore keeps records in memory, in the order they were first saved.
type MemoryScorecardEstimateStore struct {
	Items map[string]*ScorecardEstimate
	Order []string
}

var _ ScorecardEstimateStore = (*MemoryScorecardEstimateStore)(nil)

func (m *MemoryScorecardEstimateStore) Find(code string) (*ScorecardEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardEstimateStore) Save(item *ScorecardEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardEstimateStore) Remove(code string) bool {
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

func (m *MemoryScorecardEstimateStore) List() []*ScorecardEstimate {
	out := []*ScorecardEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardEstimateStore() ScorecardEstimateStore {
	return &MemoryScorecardEstimateStore{Items: map[string]*ScorecardEstimate{}, Order: []string{}}
}

// CachedScorecardEstimateStore serves reads from a short-lived cache in front of another store.
type CachedScorecardEstimateStore struct {
	Inner  ScorecardEstimateStore
	Cache  *cache.TTLCache[*ScorecardEstimate]
	Hits   int
	Misses int
}

var _ ScorecardEstimateStore = (*CachedScorecardEstimateStore)(nil)

func (c *CachedScorecardEstimateStore) Find(code string) (*ScorecardEstimate, bool) {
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

func (c *CachedScorecardEstimateStore) Save(item *ScorecardEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardEstimateStore) List() []*ScorecardEstimate {
	return c.Inner.List()
}

func NewCachedScorecardEstimateStore(inner ScorecardEstimateStore, ttl int, clockValue clock.Clock) ScorecardEstimateStore {
	return &CachedScorecardEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardEstimateQuery selects scorecard estimates. Empty fields match all.
type ScorecardEstimateQuery struct {
	Category string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *ScorecardEstimateQuery) Matches(item *ScorecardEstimate) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardEstimateQuery) Apply(items []*ScorecardEstimate) []*ScorecardEstimate {
	matched := collections.Filter(items, func(candidate *ScorecardEstimate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardEstimates(store ScorecardEstimateStore, query *ScorecardEstimateQuery) []*ScorecardEstimate {
	return query.Apply(store.List())
}

// ScorecardEstimateFactor is one step of the scorecard estimate calculation.
type ScorecardEstimateFactor interface {
	Describe() string
	Adjust(item *ScorecardEstimate, value float64) float64
}

type FlaggedScorecardEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardEstimateFactor = (*FlaggedScorecardEstimateAdjuster)(nil)

func (f *FlaggedScorecardEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardEstimateAdjuster) Adjust(item *ScorecardEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapScorecardEstimateAdjuster struct {
	Cap float64
}

var _ ScorecardEstimateFactor = (*CapScorecardEstimateAdjuster)(nil)

func (c *CapScorecardEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardEstimateAdjuster) Adjust(item *ScorecardEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type ScorecardEstimateRateOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardEstimateFactor = (*ScorecardEstimateRateOffsetAdjuster)(nil)

func (s *ScorecardEstimateRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", s.Weight)
}

func (s *ScorecardEstimateRateOffsetAdjuster) Adjust(item *ScorecardEstimate, value float64) float64 {
	return value + item.Rate*s.Weight
}

type RoundingScorecardEstimateAdjuster struct {
	Step float64
}

var _ ScorecardEstimateFactor = (*RoundingScorecardEstimateAdjuster)(nil)

func (r *RoundingScorecardEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardEstimateAdjuster) Adjust(item *ScorecardEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScorecardEstimateEngine runs the scorecard estimate steps in order and keeps a trace of each.
type ScorecardEstimateEngine struct {
	Steps   []ScorecardEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardEstimateEngine) Price(item *ScorecardEstimate) float64 {
	current := item.NetExposure()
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

func (s *ScorecardEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardEstimateEngine) EvaluateAll(items []*ScorecardEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScorecardEstimateEngine(flagsValue *flags.Registry) *ScorecardEstimateEngine {
	return &ScorecardEstimateEngine{
		Steps: []ScorecardEstimateFactor{
			&FlaggedScorecardEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-estimate-regional",
				Percent: -5.2,
			},
			&CapScorecardEstimateAdjuster{Cap: 12650.0},
			&ScorecardEstimateRateOffsetAdjuster{Weight: 0.45},
			&RoundingScorecardEstimateAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 13473.1,
	}
}

// ScorecardEstimateView how screens and exports show a scorecard estimate.
type ScorecardEstimateView struct {
	Code        string
	Name        string
	Cost        string
	Rate        string
	Category    string
	Active      string
	StatusLabel string
}

func ToScorecardEstimateView(item *ScorecardEstimate) *ScorecardEstimateView {
	return &ScorecardEstimateView{
		Code:        item.Code,
		Name:        item.Name,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Category:    item.Category,
		Active:      fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardEstimateViews(items []*ScorecardEstimate) []*ScorecardEstimateView {
	views := []*ScorecardEstimateView{}
	for _, item := range items {
		views = append(views, ToScorecardEstimateView(item))
	}
	return views
}

func SumScorecardEstimateView(view *ScorecardEstimateView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedCost + parsedRate, nil
}

// ScorecardEstimateReport totals of scorecard estimates by category.
type ScorecardEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardEstimateReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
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

func BuildScorecardEstimateReport(title string, items []*ScorecardEstimate, clockValue clock.Clock) *ScorecardEstimateReport {
	groups := collections.GroupBy(items, func(entry *ScorecardEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScorecardEstimate) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ScorecardEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeScorecardEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ScorecardEstimateBudgetFit counts how many amounts fit in a budget of 66140.0, in order.
func ScorecardEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66140.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScorecardEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScorecardEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
