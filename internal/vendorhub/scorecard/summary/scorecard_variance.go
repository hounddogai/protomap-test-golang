package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardVarianceStatus where a scorecard variance is in its life cycle.
type ScorecardVarianceStatus string

const (
	ScorecardVarianceStatusPlanned    ScorecardVarianceStatus = "planned"
	ScorecardVarianceStatusScheduled  ScorecardVarianceStatus = "scheduled"
	ScorecardVarianceStatusInProgress ScorecardVarianceStatus = "in_progress"
	ScorecardVarianceStatusCompleted  ScorecardVarianceStatus = "completed"
	ScorecardVarianceStatusCancelled  ScorecardVarianceStatus = "cancelled"
)

// ScorecardVariance is the record of a scorecard variance and its current status.
type ScorecardVariance struct {
	Code         string
	Label        string
	Approved     bool
	LeadTimeDays int
	TaxCode      string
	EndsAt       int
	Limit        int
	Status       ScorecardVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardVariance) IsTerminal() bool {
	switch s.Status {
	case ScorecardVarianceStatusCancelled:
		return true
	}
	return false
}

func (s *ScorecardVariance) CanMoveTo(next ScorecardVarianceStatus) bool {
	switch s.Status {
	case ScorecardVarianceStatusPlanned:
		switch next {
		case ScorecardVarianceStatusScheduled, ScorecardVarianceStatusCancelled:
			return true
		}
		return false
	case ScorecardVarianceStatusScheduled:
		return next == ScorecardVarianceStatusInProgress
	case ScorecardVarianceStatusInProgress:
		switch next {
		case ScorecardVarianceStatusCompleted:
			return true
		}
		return false
	case ScorecardVarianceStatusCompleted:
		switch next {
		case ScorecardVarianceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardVariance) MoveTo(next ScorecardVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardVariance) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *ScorecardVariance) NetVolume() float64 {
	return math.Round((float64(s.Limit)-float64(s.EndsAt))*100) / 100
}

func (s *ScorecardVariance) Copy() *ScorecardVariance {
	return &ScorecardVariance{
		Code:         s.Code,
		Label:        s.Label,
		Approved:     s.Approved,
		LeadTimeDays: s.LeadTimeDays,
		TaxCode:      s.TaxCode,
		EndsAt:       s.EndsAt,
		Limit:        s.Limit,
		Status:       s.Status,
	}
}

func (s *ScorecardVariance) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardVariance starts a scorecard variance in status planned.
func NewScorecardVariance(code string, label string) *ScorecardVariance {
	return &ScorecardVariance{
		Code:         code,
		Label:        label,
		Approved:     false,
		LeadTimeDays: 0,
		TaxCode:      "",
		EndsAt:       0,
		Limit:        0,
		Status:       ScorecardVarianceStatusPlanned,
	}
}

// ScorecardVarianceStore keeps scorecard variances by code.
type ScorecardVarianceStore interface {
	Find(code string) (*ScorecardVariance, bool)
	Save(item *ScorecardVariance)
	Remove(code string) bool
	List() []*ScorecardVariance
}

// MemoryScorecardVarianceStore keeps records in memory, in the order they were first saved.
type MemoryScorecardVarianceStore struct {
	Items map[string]*ScorecardVariance
	Order []string
}

var _ ScorecardVarianceStore = (*MemoryScorecardVarianceStore)(nil)

func (m *MemoryScorecardVarianceStore) Find(code string) (*ScorecardVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardVarianceStore) Save(item *ScorecardVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardVarianceStore) Remove(code string) bool {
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

func (m *MemoryScorecardVarianceStore) List() []*ScorecardVariance {
	out := []*ScorecardVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardVarianceStore() ScorecardVarianceStore {
	return &MemoryScorecardVarianceStore{Items: map[string]*ScorecardVariance{}, Order: []string{}}
}

// CachedScorecardVarianceStore serves reads from a short-lived cache in front of another store.
type CachedScorecardVarianceStore struct {
	Inner  ScorecardVarianceStore
	Cache  *cache.TTLCache[*ScorecardVariance]
	Hits   int
	Misses int
}

var _ ScorecardVarianceStore = (*CachedScorecardVarianceStore)(nil)

func (c *CachedScorecardVarianceStore) Find(code string) (*ScorecardVariance, bool) {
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

func (c *CachedScorecardVarianceStore) Save(item *ScorecardVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardVarianceStore) List() []*ScorecardVariance {
	return c.Inner.List()
}

func NewCachedScorecardVarianceStore(inner ScorecardVarianceStore, ttl int, clockValue clock.Clock) ScorecardVarianceStore {
	return &CachedScorecardVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardVarianceQuery selects scorecard variances. Empty fields match all.
type ScorecardVarianceQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ScorecardVarianceQuery) Matches(item *ScorecardVariance) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardVarianceQuery) Apply(items []*ScorecardVariance) []*ScorecardVariance {
	matched := collections.Filter(items, func(candidate *ScorecardVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardVariances(store ScorecardVarianceStore, query *ScorecardVarianceQuery) []*ScorecardVariance {
	return query.Apply(store.List())
}

// ScorecardVarianceAdjuster is one step of the scorecard variance calculation.
type ScorecardVarianceAdjuster interface {
	Describe() string
	Adjust(item *ScorecardVariance, value float64) float64
}

type RoundingScorecardVarianceAdjuster struct {
	Step float64
}

var _ ScorecardVarianceAdjuster = (*RoundingScorecardVarianceAdjuster)(nil)

func (r *RoundingScorecardVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardVarianceAdjuster) Adjust(item *ScorecardVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ScorecardVarianceLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardVarianceAdjuster = (*ScorecardVarianceLeadTimeDaysOffsetAdjuster)(nil)

func (s *ScorecardVarianceLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", s.Weight)
}

func (s *ScorecardVarianceLeadTimeDaysOffsetAdjuster) Adjust(item *ScorecardVariance, value float64) float64 {
	return value + float64(item.LeadTimeDays)*s.Weight
}

type CapScorecardVarianceAdjuster struct {
	Cap float64
}

var _ ScorecardVarianceAdjuster = (*CapScorecardVarianceAdjuster)(nil)

func (c *CapScorecardVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardVarianceAdjuster) Adjust(item *ScorecardVariance, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScorecardVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardVarianceAdjuster = (*FlaggedScorecardVarianceAdjuster)(nil)

func (f *FlaggedScorecardVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardVarianceAdjuster) Adjust(item *ScorecardVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredScorecardVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardVarianceAdjuster = (*TieredScorecardVarianceAdjuster)(nil)

func (tsva *TieredScorecardVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsva.Bounds))
}

func (tsva *TieredScorecardVarianceAdjuster) Adjust(item *ScorecardVariance, value float64) float64 {
	for index := range len(tsva.Bounds) {
		if value <= tsva.Bounds[index] && index < len(tsva.Rates) {
			return value * tsva.Rates[index]
		}
	}
	return value
}

type MinimumScorecardVarianceAdjuster struct {
	Minimum float64
}

var _ ScorecardVarianceAdjuster = (*MinimumScorecardVarianceAdjuster)(nil)

func (m *MinimumScorecardVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardVarianceAdjuster) Adjust(item *ScorecardVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScorecardVarianceEngine runs the scorecard variance steps in order and keeps a trace of each.
type ScorecardVarianceEngine struct {
	Steps   []ScorecardVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardVarianceEngine) Evaluate(item *ScorecardVariance) float64 {
	current := item.NetVolume()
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

func (s *ScorecardVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardVarianceEngine) EvaluateAll(items []*ScorecardVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScorecardVarianceEngine(flagsValue *flags.Registry) *ScorecardVarianceEngine {
	return &ScorecardVarianceEngine{
		Steps: []ScorecardVarianceAdjuster{
			&RoundingScorecardVarianceAdjuster{Step: 0.25},
			&ScorecardVarianceLeadTimeDaysOffsetAdjuster{Weight: 0.58},
			&CapScorecardVarianceAdjuster{Cap: 34252.0},
			&FlaggedScorecardVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-variance-batched",
				Percent: 7.4,
			},
			&TieredScorecardVarianceAdjuster{
				Bounds: []float64{922.0, 1200.0, 2411.0, 8085.0},
				Rates:  []float64{0.91, 1.01, 0.86, 0.91},
			},
			&MinimumScorecardVarianceAdjuster{Minimum: 5.3},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 22925.4,
	}
}

// ScorecardVarianceView how screens and exports show a scorecard variance.
type ScorecardVarianceView struct {
	Code         string
	Label        string
	Approved     string
	LeadTimeDays string
	TaxCodeText  string
	EndsAtText   string
	LimitText    string
	StatusLabel  string
}

func ToScorecardVarianceView(item *ScorecardVariance) *ScorecardVarianceView {
	return &ScorecardVarianceView{
		Code:         text.Truncate(item.Code, 80),
		Label:        item.Label,
		Approved:     fmt.Sprintf("%v", item.Approved),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		TaxCodeText:  text.Truncate(item.TaxCode, 80),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		LimitText:    strconv.Itoa(item.Limit),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardVarianceViews(items []*ScorecardVariance) []*ScorecardVarianceView {
	views := []*ScorecardVarianceView{}
	for _, item := range items {
		views = append(views, ToScorecardVarianceView(item))
	}
	return views
}

func SumScorecardVarianceView(view *ScorecardVarianceView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedEndsAt) + float64(parsedLimit), nil
}

// ScorecardVarianceReport totals of scorecard variances by label.
type ScorecardVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardVarianceReport) Render() string {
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

func BuildScorecardVarianceReport(title string, items []*ScorecardVariance, clockValue clock.Clock) *ScorecardVarianceReport {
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
	return &ScorecardVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScorecardVarianceBudgetFit counts how many amounts fit in a budget of 52769.0, in order.
func ScorecardVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52769.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeScorecardVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
