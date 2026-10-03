package tier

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

// ScorecardMilestoneStatus where a scorecard milestone is in its life cycle.
type ScorecardMilestoneStatus string

const (
	ScorecardMilestoneStatusPlanned    ScorecardMilestoneStatus = "planned"
	ScorecardMilestoneStatusScheduled  ScorecardMilestoneStatus = "scheduled"
	ScorecardMilestoneStatusInProgress ScorecardMilestoneStatus = "in_progress"
	ScorecardMilestoneStatusCompleted  ScorecardMilestoneStatus = "completed"
	ScorecardMilestoneStatusCancelled  ScorecardMilestoneStatus = "cancelled"
)

// ScorecardMilestone is a scorecard milestone as the scorecard team keeps it.
type ScorecardMilestone struct {
	Code         string
	Name         string
	Archived     bool
	LeadTimeDays int
	GraceDays    int
	Maximum      float64
	ShelfCode    string
	ListPrice    float64
	StoreID      string
	SKU          string
	Weight       float64
	Status       ScorecardMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardMilestone) IsTerminal() bool {
	switch s.Status {
	case ScorecardMilestoneStatusCancelled:
		return true
	}
	return false
}

func (s *ScorecardMilestone) CanMoveTo(next ScorecardMilestoneStatus) bool {
	switch s.Status {
	case ScorecardMilestoneStatusPlanned:
		switch next {
		case ScorecardMilestoneStatusCompleted:
			return true
		}
		return false
	case ScorecardMilestoneStatusScheduled:
		return next == ScorecardMilestoneStatusInProgress
	case ScorecardMilestoneStatusInProgress:
		return next == ScorecardMilestoneStatusCompleted
	case ScorecardMilestoneStatusCompleted:
		return next == ScorecardMilestoneStatusCancelled
	}
	return false
}

func (s *ScorecardMilestone) MoveTo(next ScorecardMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardMilestone) Label() string {
	return fmt.Sprintf("%v %v", "scorecard milestone", s.Code)
}

func (s *ScorecardMilestone) WeightedTotal() float64 {
	return math.Round(s.Weight*float64(s.LeadTimeDays)*100) / 100
}

func (s *ScorecardMilestone) Copy() *ScorecardMilestone {
	return &ScorecardMilestone{
		Code:         s.Code,
		Name:         s.Name,
		Archived:     s.Archived,
		LeadTimeDays: s.LeadTimeDays,
		GraceDays:    s.GraceDays,
		Maximum:      s.Maximum,
		ShelfCode:    s.ShelfCode,
		ListPrice:    s.ListPrice,
		StoreID:      s.StoreID,
		SKU:          s.SKU,
		Weight:       s.Weight,
		Status:       s.Status,
	}
}

func (s *ScorecardMilestone) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScorecardMilestone starts a scorecard milestone in status planned.
func NewScorecardMilestone(code string, name string) *ScorecardMilestone {
	return &ScorecardMilestone{
		Code:         code,
		Name:         name,
		Archived:     false,
		LeadTimeDays: 0,
		GraceDays:    0,
		Maximum:      0.0,
		ShelfCode:    "",
		ListPrice:    0.0,
		StoreID:      "",
		SKU:          "",
		Weight:       0.0,
		Status:       ScorecardMilestoneStatusPlanned,
	}
}

// ScorecardMilestoneStore keeps scorecard milestones by code.
type ScorecardMilestoneStore interface {
	Find(code string) (*ScorecardMilestone, bool)
	Save(item *ScorecardMilestone)
	Remove(code string) bool
	List() []*ScorecardMilestone
}

// MemoryScorecardMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryScorecardMilestoneStore struct {
	Items map[string]*ScorecardMilestone
	Order []string
}

var _ ScorecardMilestoneStore = (*MemoryScorecardMilestoneStore)(nil)

func (m *MemoryScorecardMilestoneStore) Find(code string) (*ScorecardMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardMilestoneStore) Save(item *ScorecardMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardMilestoneStore) Remove(code string) bool {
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

func (m *MemoryScorecardMilestoneStore) List() []*ScorecardMilestone {
	out := []*ScorecardMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardMilestoneStore() ScorecardMilestoneStore {
	return &MemoryScorecardMilestoneStore{Items: map[string]*ScorecardMilestone{}, Order: []string{}}
}

// CachedScorecardMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedScorecardMilestoneStore struct {
	Inner  ScorecardMilestoneStore
	Cache  *cache.TTLCache[*ScorecardMilestone]
	Hits   int
	Misses int
}

var _ ScorecardMilestoneStore = (*CachedScorecardMilestoneStore)(nil)

func (c *CachedScorecardMilestoneStore) Find(code string) (*ScorecardMilestone, bool) {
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

func (c *CachedScorecardMilestoneStore) Save(item *ScorecardMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardMilestoneStore) List() []*ScorecardMilestone {
	return c.Inner.List()
}

func NewCachedScorecardMilestoneStore(inner ScorecardMilestoneStore, ttl int, clockValue clock.Clock) ScorecardMilestoneStore {
	return &CachedScorecardMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardMilestone](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardMilestoneQuery selects scorecard milestones. Empty fields match all.
type ScorecardMilestoneQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ScorecardMilestoneQuery) Matches(item *ScorecardMilestone) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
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

func (s *ScorecardMilestoneQuery) Apply(items []*ScorecardMilestone) []*ScorecardMilestone {
	matched := collections.Filter(items, func(candidate *ScorecardMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardMilestones(store ScorecardMilestoneStore, query *ScorecardMilestoneQuery) []*ScorecardMilestone {
	return query.Apply(store.List())
}

// ScorecardMilestoneModifier is one step of the scorecard milestone calculation.
type ScorecardMilestoneModifier interface {
	Describe() string
	Adjust(item *ScorecardMilestone, value float64) float64
}

type FlaggedScorecardMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardMilestoneModifier = (*FlaggedScorecardMilestoneAdjuster)(nil)

func (f *FlaggedScorecardMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardMilestoneAdjuster) Adjust(item *ScorecardMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingScorecardMilestoneAdjuster struct {
	Step float64
}

var _ ScorecardMilestoneModifier = (*RoundingScorecardMilestoneAdjuster)(nil)

func (r *RoundingScorecardMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardMilestoneAdjuster) Adjust(item *ScorecardMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredScorecardMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardMilestoneModifier = (*TieredScorecardMilestoneAdjuster)(nil)

func (tsma *TieredScorecardMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsma.Bounds))
}

func (tsma *TieredScorecardMilestoneAdjuster) Adjust(item *ScorecardMilestone, value float64) float64 {
	for index := range len(tsma.Bounds) {
		if value <= tsma.Bounds[index] && index < len(tsma.Rates) {
			return value * tsma.Rates[index]
		}
	}
	return value
}

// ScorecardMilestoneEngine runs the scorecard milestone steps in order and keeps a trace of each.
type ScorecardMilestoneEngine struct {
	Steps   []ScorecardMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardMilestoneEngine) Price(item *ScorecardMilestone) float64 {
	current := item.WeightedTotal()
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

func (s *ScorecardMilestoneEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardMilestoneEngine) EvaluateAll(items []*ScorecardMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScorecardMilestoneEngine(flagsValue *flags.Registry) *ScorecardMilestoneEngine {
	return &ScorecardMilestoneEngine{
		Steps: []ScorecardMilestoneModifier{
			&FlaggedScorecardMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-milestone-regional",
				Percent: 7.0,
			},
			&RoundingScorecardMilestoneAdjuster{Step: 0.5},
			&TieredScorecardMilestoneAdjuster{
				Bounds: []float64{866.0, 993.0, 2578.0, 8235.0},
				Rates:  []float64{0.96, 1.12, 0.91, 0.85},
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 8850.6,
	}
}

// ScorecardMilestoneView how screens and exports show a scorecard milestone.
type ScorecardMilestoneView struct {
	Code          string
	Name          string
	Archived      string
	LeadTimeDays  string
	GraceDays     string
	MaximumText   string
	ShelfCodeText string
	ListPriceText string
	StoreID       string
	SKUText       string
	Weight        string
	StatusLabel   string
}

func ToScorecardMilestoneView(item *ScorecardMilestone) *ScorecardMilestoneView {
	return &ScorecardMilestoneView{
		Code:          item.Code,
		Name:          item.Name,
		Archived:      fmt.Sprintf("%v", item.Archived),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		GraceDays:     strconv.Itoa(item.GraceDays),
		MaximumText:   strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ShelfCodeText: item.ShelfCode,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StoreID:       item.StoreID,
		SKUText:       text.Truncate(item.SKU, 40),
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardMilestoneViews(items []*ScorecardMilestone) []*ScorecardMilestoneView {
	views := []*ScorecardMilestoneView{}
	for _, item := range items {
		views = append(views, ToScorecardMilestoneView(item))
	}
	return views
}

func SumScorecardMilestoneView(view *ScorecardMilestoneView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedGraceDays) + parsedMaximum, nil
}

// ScorecardMilestoneReport totals of scorecard milestones by name.
type ScorecardMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardMilestoneReport) Render() string {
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

func BuildScorecardMilestoneReport(title string, items []*ScorecardMilestone, clockValue clock.Clock) *ScorecardMilestoneReport {
	groups := collections.GroupBy(items, func(entry *ScorecardMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScorecardMilestone) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ScorecardMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScorecardMilestoneBudgetFit counts how many amounts fit in a budget of 22286.0, in order.
func ScorecardMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22286.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScorecardMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.08
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeScorecardMilestoneCode puts a scorecard milestone code in its canonical SM- form.
func NormalizeScorecardMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SM-") {
		return clean
	}
	return fmt.Sprintf("SM-%v", strings.ReplaceAll(clean, " ", "-"))
}
