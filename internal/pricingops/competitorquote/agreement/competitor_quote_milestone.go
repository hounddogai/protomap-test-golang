package agreement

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

// CompetitorQuoteMilestoneStatus where a competitor quote milestone is in its life cycle.
type CompetitorQuoteMilestoneStatus string

const (
	CompetitorQuoteMilestoneStatusRequested CompetitorQuoteMilestoneStatus = "requested"
	CompetitorQuoteMilestoneStatusGranted   CompetitorQuoteMilestoneStatus = "granted"
	CompetitorQuoteMilestoneStatusRevoked   CompetitorQuoteMilestoneStatus = "revoked"
	CompetitorQuoteMilestoneStatusExpired   CompetitorQuoteMilestoneStatus = "expired"
)

// CompetitorQuoteMilestone is a competitor quote milestone. Its code is unique within a tenant.
type CompetitorQuoteMilestone struct {
	Code     string
	Name     string
	Country  string
	Margin   float64
	Approved bool
	Timezone string
	Checksum string
	Region   string
	Source   string
	Summary  string
	Status   CompetitorQuoteMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteMilestone) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteMilestoneStatusExpired:
		return true
	}
	return false
}

func (c *CompetitorQuoteMilestone) CanMoveTo(next CompetitorQuoteMilestoneStatus) bool {
	switch c.Status {
	case CompetitorQuoteMilestoneStatusRequested:
		return next == CompetitorQuoteMilestoneStatusRevoked || next == CompetitorQuoteMilestoneStatusExpired
	case CompetitorQuoteMilestoneStatusGranted:
		return next == CompetitorQuoteMilestoneStatusExpired
	case CompetitorQuoteMilestoneStatusRevoked:
		switch next {
		case CompetitorQuoteMilestoneStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteMilestone) MoveTo(next CompetitorQuoteMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *CompetitorQuoteMilestone) MeasuredValue() float64 {
	return c.Margin
}

func (c *CompetitorQuoteMilestone) Copy() *CompetitorQuoteMilestone {
	return &CompetitorQuoteMilestone{
		Code:     c.Code,
		Name:     c.Name,
		Country:  c.Country,
		Margin:   c.Margin,
		Approved: c.Approved,
		Timezone: c.Timezone,
		Checksum: c.Checksum,
		Region:   c.Region,
		Source:   c.Source,
		Summary:  c.Summary,
		Status:   c.Status,
	}
}

func (c *CompetitorQuoteMilestone) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCompetitorQuoteMilestone starts a competitor quote milestone in status requested.
func NewCompetitorQuoteMilestone(code string, name string) *CompetitorQuoteMilestone {
	return &CompetitorQuoteMilestone{
		Code:     code,
		Name:     name,
		Country:  "",
		Margin:   0.0,
		Approved: false,
		Timezone: "",
		Checksum: "",
		Region:   "",
		Source:   "",
		Summary:  "",
		Status:   CompetitorQuoteMilestoneStatusRequested,
	}
}

// CompetitorQuoteMilestoneStore keeps competitor quote milestones by code.
type CompetitorQuoteMilestoneStore interface {
	Find(code string) (*CompetitorQuoteMilestone, bool)
	Save(item *CompetitorQuoteMilestone)
	Remove(code string) bool
	List() []*CompetitorQuoteMilestone
}

// MemoryCompetitorQuoteMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteMilestoneStore struct {
	Items map[string]*CompetitorQuoteMilestone
	Order []string
}

var _ CompetitorQuoteMilestoneStore = (*MemoryCompetitorQuoteMilestoneStore)(nil)

func (m *MemoryCompetitorQuoteMilestoneStore) Find(code string) (*CompetitorQuoteMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteMilestoneStore) Save(item *CompetitorQuoteMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteMilestoneStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteMilestoneStore) List() []*CompetitorQuoteMilestone {
	out := []*CompetitorQuoteMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteMilestoneStore() CompetitorQuoteMilestoneStore {
	return &MemoryCompetitorQuoteMilestoneStore{
		Items: map[string]*CompetitorQuoteMilestone{},
		Order: []string{},
	}
}

// CachedCompetitorQuoteMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteMilestoneStore struct {
	Inner  CompetitorQuoteMilestoneStore
	Cache  *cache.TTLCache[*CompetitorQuoteMilestone]
	Hits   int
	Misses int
}

var _ CompetitorQuoteMilestoneStore = (*CachedCompetitorQuoteMilestoneStore)(nil)

func (c *CachedCompetitorQuoteMilestoneStore) Find(code string) (*CompetitorQuoteMilestone, bool) {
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

func (c *CachedCompetitorQuoteMilestoneStore) Save(item *CompetitorQuoteMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteMilestoneStore) List() []*CompetitorQuoteMilestone {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteMilestoneStore(inner CompetitorQuoteMilestoneStore, ttl int, clockValue clock.Clock) CompetitorQuoteMilestoneStore {
	return &CachedCompetitorQuoteMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteMilestoneQuery selects competitor quote milestones. Empty fields match all.
type CompetitorQuoteMilestoneQuery struct {
	Country   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CompetitorQuoteMilestoneQuery) Matches(item *CompetitorQuoteMilestone) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteMilestoneQuery) Apply(items []*CompetitorQuoteMilestone) []*CompetitorQuoteMilestone {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteMilestones(store CompetitorQuoteMilestoneStore, query *CompetitorQuoteMilestoneQuery) []*CompetitorQuoteMilestone {
	return query.Apply(store.List())
}

// CompetitorQuoteMilestoneFactor is one step of the competitor quote milestone calculation.
type CompetitorQuoteMilestoneFactor interface {
	Describe() string
	Adjust(item *CompetitorQuoteMilestone, value float64) float64
}

type MinimumCompetitorQuoteMilestoneAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteMilestoneFactor = (*MinimumCompetitorQuoteMilestoneAdjuster)(nil)

func (m *MinimumCompetitorQuoteMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteMilestoneAdjuster) Adjust(item *CompetitorQuoteMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredCompetitorQuoteMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteMilestoneFactor = (*TieredCompetitorQuoteMilestoneAdjuster)(nil)

func (tcqma *TieredCompetitorQuoteMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqma.Bounds))
}

func (tcqma *TieredCompetitorQuoteMilestoneAdjuster) Adjust(item *CompetitorQuoteMilestone, value float64) float64 {
	for index := range len(tcqma.Bounds) {
		if value <= tcqma.Bounds[index] && index < len(tcqma.Rates) {
			return value * tcqma.Rates[index]
		}
	}
	return value
}

type FlaggedCompetitorQuoteMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteMilestoneFactor = (*FlaggedCompetitorQuoteMilestoneAdjuster)(nil)

func (f *FlaggedCompetitorQuoteMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteMilestoneAdjuster) Adjust(item *CompetitorQuoteMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentCompetitorQuoteMilestoneAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteMilestoneFactor = (*PercentCompetitorQuoteMilestoneAdjuster)(nil)

func (p *PercentCompetitorQuoteMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteMilestoneAdjuster) Adjust(item *CompetitorQuoteMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CountryCompetitorQuoteMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteMilestoneFactor = (*CountryCompetitorQuoteMilestoneAdjuster)(nil)

func (c *CountryCompetitorQuoteMilestoneAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCompetitorQuoteMilestoneAdjuster) Adjust(item *CompetitorQuoteMilestone, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CompetitorQuoteMilestoneEngine runs the competitor quote milestone steps in order and keeps a trace of
// each.
type CompetitorQuoteMilestoneEngine struct {
	Steps   []CompetitorQuoteMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteMilestoneEngine) Run(item *CompetitorQuoteMilestone) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteMilestoneEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteMilestoneEngine) EvaluateAll(items []*CompetitorQuoteMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteMilestoneEngine(flagsValue *flags.Registry) *CompetitorQuoteMilestoneEngine {
	return &CompetitorQuoteMilestoneEngine{
		Steps: []CompetitorQuoteMilestoneFactor{
			&MinimumCompetitorQuoteMilestoneAdjuster{Minimum: 41.2},
			&TieredCompetitorQuoteMilestoneAdjuster{
				Bounds: []float64{1470.0, 3811.0, 8244.0, 9293.0},
				Rates:  []float64{0.83, 1.08, 1.1, 0.9},
			},
			&FlaggedCompetitorQuoteMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-milestone-seasonal",
				Percent: -6.7,
			},
			&PercentCompetitorQuoteMilestoneAdjuster{Percent: 23.2},
			&CountryCompetitorQuoteMilestoneAdjuster{Factors: map[string]float64{"south": 0.89, "retail": 1.17}},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 85335.6,
	}
}

// CompetitorQuoteMilestoneView how screens and exports show a competitor quote milestone.
type CompetitorQuoteMilestoneView struct {
	Code        string
	Name        string
	Country     string
	Margin      string
	Approved    string
	Timezone    string
	Checksum    string
	Region      string
	Source      string
	Summary     string
	StatusLabel string
}

func ToCompetitorQuoteMilestoneView(item *CompetitorQuoteMilestone) *CompetitorQuoteMilestoneView {
	return &CompetitorQuoteMilestoneView{
		Code:        item.Code,
		Name:        item.Name,
		Country:     item.Country,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Approved:    fmt.Sprintf("%v", item.Approved),
		Timezone:    item.Timezone,
		Checksum:    item.Checksum,
		Region:      item.Region,
		Source:      text.Truncate(item.Source, 80),
		Summary:     item.Summary,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteMilestoneViews(items []*CompetitorQuoteMilestone) []*CompetitorQuoteMilestoneView {
	views := []*CompetitorQuoteMilestoneView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteMilestoneView(item))
	}
	return views
}

func SumCompetitorQuoteMilestoneView(view *CompetitorQuoteMilestoneView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

// CompetitorQuoteMilestoneReport totals of competitor quote milestones by country.
type CompetitorQuoteMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteMilestoneReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"country", "count", "total", "share"})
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

func BuildCompetitorQuoteMilestoneReport(title string, items []*CompetitorQuoteMilestone, clockValue clock.Clock) *CompetitorQuoteMilestoneReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteMilestone) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteMilestoneBudgetFit counts how many amounts fit in a budget of 2964.0, in order.
func CompetitorQuoteMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2964.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCompetitorQuoteMilestone names the band a competitor quote milestone score falls in.
func ClassifyCompetitorQuoteMilestone(score float64) string {
	if score < 12.0 {
		return "low"
	}
	if score < 61.4 {
		return "critical"
	}
	if score < 96.7 {
		return "minimal"
	}
	return "elevated"
}
