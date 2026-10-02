package milestone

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

// StrictCashDrawerVarianceStatus where a strict cash drawer variance is in its life cycle.
type StrictCashDrawerVarianceStatus string

const (
	StrictCashDrawerVarianceStatusIdle     StrictCashDrawerVarianceStatus = "idle"
	StrictCashDrawerVarianceStatusWarming  StrictCashDrawerVarianceStatus = "warming"
	StrictCashDrawerVarianceStatusReady    StrictCashDrawerVarianceStatus = "ready"
	StrictCashDrawerVarianceStatusDraining StrictCashDrawerVarianceStatus = "draining"
	StrictCashDrawerVarianceStatusStopped  StrictCashDrawerVarianceStatus = "stopped"
)

// StrictCashDrawerVariance is a strict cash drawer variance. Its code is unique within a tenant.
type StrictCashDrawerVariance struct {
	Code         string
	Title        string
	ExternalRef  string
	Visible      bool
	Score        float64
	Limit        int
	StartsAt     int
	LeadTimeDays int
	Status       StrictCashDrawerVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictCashDrawerVariance) IsTerminal() bool {
	switch s.Status {
	case StrictCashDrawerVarianceStatusStopped:
		return true
	}
	return false
}

func (s *StrictCashDrawerVariance) CanMoveTo(next StrictCashDrawerVarianceStatus) bool {
	switch s.Status {
	case StrictCashDrawerVarianceStatusIdle:
		return next == StrictCashDrawerVarianceStatusWarming || next == StrictCashDrawerVarianceStatusStopped
	case StrictCashDrawerVarianceStatusWarming:
		return next == StrictCashDrawerVarianceStatusDraining || next == StrictCashDrawerVarianceStatusStopped
	case StrictCashDrawerVarianceStatusReady:
		switch next {
		case StrictCashDrawerVarianceStatusDraining, StrictCashDrawerVarianceStatusStopped:
			return true
		}
		return false
	case StrictCashDrawerVarianceStatusDraining:
		switch next {
		case StrictCashDrawerVarianceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StrictCashDrawerVariance) MoveTo(next StrictCashDrawerVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict cash drawer variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *StrictCashDrawerVariance) Label() string {
	return fmt.Sprintf("%v %v", "strict cash drawer variance", s.Code)
}

func (s *StrictCashDrawerVariance) ProjectedTotal() float64 {
	return math.Round((float64(s.StartsAt)-float64(s.LeadTimeDays))*100) / 100
}

func (s *StrictCashDrawerVariance) Copy() *StrictCashDrawerVariance {
	return &StrictCashDrawerVariance{
		Code:         s.Code,
		Title:        s.Title,
		ExternalRef:  s.ExternalRef,
		Visible:      s.Visible,
		Score:        s.Score,
		Limit:        s.Limit,
		StartsAt:     s.StartsAt,
		LeadTimeDays: s.LeadTimeDays,
		Status:       s.Status,
	}
}

func (s *StrictCashDrawerVariance) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictCashDrawerVariance starts a strict cash drawer variance in status idle.
func NewStrictCashDrawerVariance(code string, title string) *StrictCashDrawerVariance {
	return &StrictCashDrawerVariance{
		Code:         code,
		Title:        title,
		ExternalRef:  "",
		Visible:      false,
		Score:        0.0,
		Limit:        0,
		StartsAt:     0,
		LeadTimeDays: 0,
		Status:       StrictCashDrawerVarianceStatusIdle,
	}
}

// StrictCashDrawerVarianceStore keeps strict cash drawer variances by code.
type StrictCashDrawerVarianceStore interface {
	Find(code string) (*StrictCashDrawerVariance, bool)
	Save(item *StrictCashDrawerVariance)
	Remove(code string) bool
	List() []*StrictCashDrawerVariance
}

// MemoryStrictCashDrawerVarianceStore keeps records in memory, in the order they were first saved.
type MemoryStrictCashDrawerVarianceStore struct {
	Items map[string]*StrictCashDrawerVariance
	Order []string
}

var _ StrictCashDrawerVarianceStore = (*MemoryStrictCashDrawerVarianceStore)(nil)

func (m *MemoryStrictCashDrawerVarianceStore) Find(code string) (*StrictCashDrawerVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictCashDrawerVarianceStore) Save(item *StrictCashDrawerVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictCashDrawerVarianceStore) Remove(code string) bool {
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

func (m *MemoryStrictCashDrawerVarianceStore) List() []*StrictCashDrawerVariance {
	out := []*StrictCashDrawerVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictCashDrawerVarianceStore() StrictCashDrawerVarianceStore {
	return &MemoryStrictCashDrawerVarianceStore{
		Items: map[string]*StrictCashDrawerVariance{},
		Order: []string{},
	}
}

// CachedStrictCashDrawerVarianceStore serves reads from a short-lived cache in front of another store.
type CachedStrictCashDrawerVarianceStore struct {
	Inner  StrictCashDrawerVarianceStore
	Cache  *cache.TTLCache[*StrictCashDrawerVariance]
	Hits   int
	Misses int
}

var _ StrictCashDrawerVarianceStore = (*CachedStrictCashDrawerVarianceStore)(nil)

func (c *CachedStrictCashDrawerVarianceStore) Find(code string) (*StrictCashDrawerVariance, bool) {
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

func (c *CachedStrictCashDrawerVarianceStore) Save(item *StrictCashDrawerVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictCashDrawerVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictCashDrawerVarianceStore) List() []*StrictCashDrawerVariance {
	return c.Inner.List()
}

func NewCachedStrictCashDrawerVarianceStore(inner StrictCashDrawerVarianceStore, ttl int, clockValue clock.Clock) StrictCashDrawerVarianceStore {
	return &CachedStrictCashDrawerVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictCashDrawerVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictCashDrawerVarianceQuery selects strict cash drawer variances. Empty fields match all.
type StrictCashDrawerVarianceQuery struct {
	Title    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (s *StrictCashDrawerVarianceQuery) Matches(item *StrictCashDrawerVariance) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Limit < s.MinLimit {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictCashDrawerVarianceQuery) Apply(items []*StrictCashDrawerVariance) []*StrictCashDrawerVariance {
	matched := collections.Filter(items, func(candidate *StrictCashDrawerVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictCashDrawerVariances(store StrictCashDrawerVarianceStore, query *StrictCashDrawerVarianceQuery) []*StrictCashDrawerVariance {
	return query.Apply(store.List())
}

// StrictCashDrawerVarianceAdjuster is one step of the strict cash drawer variance calculation.
type StrictCashDrawerVarianceAdjuster interface {
	Describe() string
	Adjust(item *StrictCashDrawerVariance, value float64) float64
}

type StrictCashDrawerVarianceLimitOffsetAdjuster struct {
	Weight float64
}

var _ StrictCashDrawerVarianceAdjuster = (*StrictCashDrawerVarianceLimitOffsetAdjuster)(nil)

func (s *StrictCashDrawerVarianceLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", s.Weight)
}

func (s *StrictCashDrawerVarianceLimitOffsetAdjuster) Adjust(item *StrictCashDrawerVariance, value float64) float64 {
	return value + float64(item.Limit)*s.Weight
}

type FlaggedStrictCashDrawerVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictCashDrawerVarianceAdjuster = (*FlaggedStrictCashDrawerVarianceAdjuster)(nil)

func (f *FlaggedStrictCashDrawerVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictCashDrawerVarianceAdjuster) Adjust(item *StrictCashDrawerVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingStrictCashDrawerVarianceAdjuster struct {
	Step float64
}

var _ StrictCashDrawerVarianceAdjuster = (*RoundingStrictCashDrawerVarianceAdjuster)(nil)

func (r *RoundingStrictCashDrawerVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictCashDrawerVarianceAdjuster) Adjust(item *StrictCashDrawerVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// StrictCashDrawerVarianceEngine runs the strict cash drawer variance steps in order and keeps a trace of
// each.
type StrictCashDrawerVarianceEngine struct {
	Steps   []StrictCashDrawerVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictCashDrawerVarianceEngine) Price(item *StrictCashDrawerVariance) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictCashDrawerVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictCashDrawerVarianceEngine) EvaluateAll(items []*StrictCashDrawerVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStrictCashDrawerVarianceEngine(flagsValue *flags.Registry) *StrictCashDrawerVarianceEngine {
	return &StrictCashDrawerVarianceEngine{
		Steps: []StrictCashDrawerVarianceAdjuster{
			&StrictCashDrawerVarianceLimitOffsetAdjuster{Weight: 1.88},
			&FlaggedStrictCashDrawerVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-cash-drawer-variance-lenient",
				Percent: 4.0,
			},
			&RoundingStrictCashDrawerVarianceAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 91168.6,
	}
}

// StrictCashDrawerVarianceView how screens and exports show a strict cash drawer variance.
type StrictCashDrawerVarianceView struct {
	Code         string
	TitleText    string
	ExternalRef  string
	Visible      string
	ScoreText    string
	Limit        string
	StartsAt     string
	LeadTimeDays string
	StatusLabel  string
}

func ToStrictCashDrawerVarianceView(item *StrictCashDrawerVariance) *StrictCashDrawerVarianceView {
	return &StrictCashDrawerVarianceView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 80),
		ExternalRef:  item.ExternalRef,
		Visible:      fmt.Sprintf("%v", item.Visible),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		Limit:        strconv.Itoa(item.Limit),
		StartsAt:     strconv.Itoa(item.StartsAt),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictCashDrawerVarianceViews(items []*StrictCashDrawerVariance) []*StrictCashDrawerVarianceView {
	views := []*StrictCashDrawerVarianceView{}
	for _, item := range items {
		views = append(views, ToStrictCashDrawerVarianceView(item))
	}
	return views
}

func SumStrictCashDrawerVarianceView(view *StrictCashDrawerVarianceView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedScore + float64(parsedLimit) + float64(parsedStartsAt), nil
}

// StrictCashDrawerVarianceReport totals of strict cash drawer variances by title.
type StrictCashDrawerVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictCashDrawerVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictCashDrawerVarianceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildStrictCashDrawerVarianceReport(title string, items []*StrictCashDrawerVariance, clockValue clock.Clock) *StrictCashDrawerVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &StrictCashDrawerVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func StrictCashDrawerVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MergeStrictCashDrawerVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// StrictCashDrawerVarianceBudgetFit counts how many amounts fit in a budget of 62322.0, in order.
func StrictCashDrawerVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62322.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StrictCashDrawerVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
