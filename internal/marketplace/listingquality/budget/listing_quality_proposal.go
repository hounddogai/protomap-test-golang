package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityProposalStatus where a listing quality proposal is in its life cycle.
type ListingQualityProposalStatus string

const (
	ListingQualityProposalStatusPlanned    ListingQualityProposalStatus = "planned"
	ListingQualityProposalStatusScheduled  ListingQualityProposalStatus = "scheduled"
	ListingQualityProposalStatusInProgress ListingQualityProposalStatus = "in_progress"
	ListingQualityProposalStatusCompleted  ListingQualityProposalStatus = "completed"
	ListingQualityProposalStatusCancelled  ListingQualityProposalStatus = "cancelled"
)

// ListingQualityProposal is a listing quality proposal. Its code is unique within a tenant.
type ListingQualityProposal struct {
	Code    string
	Title   string
	EndsAt  int
	Summary string
	Visible bool
	Country string
	Status  ListingQualityProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityProposal) IsTerminal() bool {
	switch l.Status {
	case ListingQualityProposalStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityProposal) CanMoveTo(next ListingQualityProposalStatus) bool {
	switch l.Status {
	case ListingQualityProposalStatusPlanned:
		switch next {
		case ListingQualityProposalStatusScheduled:
			return true
		}
		return false
	case ListingQualityProposalStatusScheduled:
		return next == ListingQualityProposalStatusInProgress || next == ListingQualityProposalStatusCompleted
	case ListingQualityProposalStatusInProgress:
		switch next {
		case ListingQualityProposalStatusCompleted, ListingQualityProposalStatusCancelled:
			return true
		}
		return false
	case ListingQualityProposalStatusCompleted:
		return next == ListingQualityProposalStatusCancelled
	}
	return false
}

func (l *ListingQualityProposal) MoveTo(next ListingQualityProposalStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality proposal %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityProposal) Label() string {
	return fmt.Sprintf("%v %v", "listing quality proposal", l.Code)
}

func (l *ListingQualityProposal) MeasuredValue() float64 {
	return float64(l.EndsAt)
}

func (l *ListingQualityProposal) Copy() *ListingQualityProposal {
	return &ListingQualityProposal{
		Code:    l.Code,
		Title:   l.Title,
		EndsAt:  l.EndsAt,
		Summary: l.Summary,
		Visible: l.Visible,
		Country: l.Country,
		Status:  l.Status,
	}
}

func (l *ListingQualityProposal) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewListingQualityProposal starts a listing quality proposal in status planned.
func NewListingQualityProposal(code string, title string) *ListingQualityProposal {
	return &ListingQualityProposal{
		Code:    code,
		Title:   title,
		EndsAt:  0,
		Summary: "",
		Visible: false,
		Country: "",
		Status:  ListingQualityProposalStatusPlanned,
	}
}

// ListingQualityProposalStore keeps listing quality proposals by code.
type ListingQualityProposalStore interface {
	Find(code string) (*ListingQualityProposal, bool)
	Save(item *ListingQualityProposal)
	Remove(code string) bool
	List() []*ListingQualityProposal
}

// MemoryListingQualityProposalStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityProposalStore struct {
	Items map[string]*ListingQualityProposal
	Order []string
}

var _ ListingQualityProposalStore = (*MemoryListingQualityProposalStore)(nil)

func (m *MemoryListingQualityProposalStore) Find(code string) (*ListingQualityProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityProposalStore) Save(item *ListingQualityProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityProposalStore) Remove(code string) bool {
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

func (m *MemoryListingQualityProposalStore) List() []*ListingQualityProposal {
	out := []*ListingQualityProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityProposalStore() ListingQualityProposalStore {
	return &MemoryListingQualityProposalStore{Items: map[string]*ListingQualityProposal{}, Order: []string{}}
}

// CachedListingQualityProposalStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityProposalStore struct {
	Inner  ListingQualityProposalStore
	Cache  *cache.TTLCache[*ListingQualityProposal]
	Hits   int
	Misses int
}

var _ ListingQualityProposalStore = (*CachedListingQualityProposalStore)(nil)

func (c *CachedListingQualityProposalStore) Find(code string) (*ListingQualityProposal, bool) {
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

func (c *CachedListingQualityProposalStore) Save(item *ListingQualityProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityProposalStore) List() []*ListingQualityProposal {
	return c.Inner.List()
}

func NewCachedListingQualityProposalStore(inner ListingQualityProposalStore, ttl int, clockValue clock.Clock) ListingQualityProposalStore {
	return &CachedListingQualityProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityProposal](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityProposalQuery selects listing quality proposals. Empty fields match all.
type ListingQualityProposalQuery struct {
	Country   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (l *ListingQualityProposalQuery) Matches(item *ListingQualityProposal) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.EndsAt < l.MinEndsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityProposalQuery) Apply(items []*ListingQualityProposal) []*ListingQualityProposal {
	matched := collections.Filter(items, func(candidate *ListingQualityProposal) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityProposals(store ListingQualityProposalStore, query *ListingQualityProposalQuery) []*ListingQualityProposal {
	return query.Apply(store.List())
}

// ListingQualityProposalAdjuster is one step of the listing quality proposal calculation.
type ListingQualityProposalAdjuster interface {
	Describe() string
	Adjust(item *ListingQualityProposal, value float64) float64
}

type MinimumListingQualityProposalAdjuster struct {
	Minimum float64
}

var _ ListingQualityProposalAdjuster = (*MinimumListingQualityProposalAdjuster)(nil)

func (m *MinimumListingQualityProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityProposalAdjuster) Adjust(item *ListingQualityProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingListingQualityProposalAdjuster struct {
	Step float64
}

var _ ListingQualityProposalAdjuster = (*RoundingListingQualityProposalAdjuster)(nil)

func (r *RoundingListingQualityProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityProposalAdjuster) Adjust(item *ListingQualityProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapListingQualityProposalAdjuster struct {
	Cap float64
}

var _ ListingQualityProposalAdjuster = (*CapListingQualityProposalAdjuster)(nil)

func (c *CapListingQualityProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityProposalAdjuster) Adjust(item *ListingQualityProposal, value float64) float64 {
	return min(value, c.Cap)
}

type PercentListingQualityProposalAdjuster struct {
	Percent float64
}

var _ ListingQualityProposalAdjuster = (*PercentListingQualityProposalAdjuster)(nil)

func (p *PercentListingQualityProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityProposalAdjuster) Adjust(item *ListingQualityProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredListingQualityProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityProposalAdjuster = (*TieredListingQualityProposalAdjuster)(nil)

func (tlqpa *TieredListingQualityProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqpa.Bounds))
}

func (tlqpa *TieredListingQualityProposalAdjuster) Adjust(item *ListingQualityProposal, value float64) float64 {
	for index := range len(tlqpa.Bounds) {
		if value <= tlqpa.Bounds[index] && index < len(tlqpa.Rates) {
			return value * tlqpa.Rates[index]
		}
	}
	return value
}

type CountryListingQualityProposalAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityProposalAdjuster = (*CountryListingQualityProposalAdjuster)(nil)

func (c *CountryListingQualityProposalAdjuster) Describe() string {
	return "by country"
}

func (c *CountryListingQualityProposalAdjuster) Adjust(item *ListingQualityProposal, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ListingQualityProposalEngine runs the listing quality proposal steps in order and keeps a trace of each.
type ListingQualityProposalEngine struct {
	Steps   []ListingQualityProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityProposalEngine) Price(item *ListingQualityProposal) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityProposalEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityProposalEngine) EvaluateAll(items []*ListingQualityProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingQualityProposalEngine() *ListingQualityProposalEngine {
	return &ListingQualityProposalEngine{
		Steps: []ListingQualityProposalAdjuster{
			&MinimumListingQualityProposalAdjuster{Minimum: 43.0},
			&RoundingListingQualityProposalAdjuster{Step: 5.0},
			&CapListingQualityProposalAdjuster{Cap: 22668.0},
			&PercentListingQualityProposalAdjuster{Percent: -5.9},
			&TieredListingQualityProposalAdjuster{
				Bounds: []float64{1937.0, 4403.0, 9370.0, 9925.0},
				Rates:  []float64{0.95, 0.82, 1.09, 1.13},
			},
			&CountryListingQualityProposalAdjuster{Factors: map[string]float64{"east": 0.83}},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 43625.2,
	}
}

// ListingQualityProposalView how screens and exports show a listing quality proposal.
type ListingQualityProposalView struct {
	CodeText    string
	Title       string
	EndsAt      string
	Summary     string
	Visible     string
	Country     string
	StatusLabel string
}

func ToListingQualityProposalView(item *ListingQualityProposal) *ListingQualityProposalView {
	return &ListingQualityProposalView{
		CodeText:    item.Code,
		Title:       item.Title,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Summary:     text.Truncate(item.Summary, 40),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Country:     text.Truncate(item.Country, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityProposalViews(items []*ListingQualityProposal) []*ListingQualityProposalView {
	views := []*ListingQualityProposalView{}
	for _, item := range items {
		views = append(views, ToListingQualityProposalView(item))
	}
	return views
}

func SumListingQualityProposalView(view *ListingQualityProposalView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

// ListingQualityProposalReport totals of listing quality proposals by country.
type ListingQualityProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityProposalReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingQualityProposalReport(title string, items []*ListingQualityProposal, clockValue clock.Clock) *ListingQualityProposalReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityProposal) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyListingQualityProposal names the band a listing quality proposal score falls in.
func ClassifyListingQualityProposal(score float64) string {
	if score < 86.1 {
		return "ok"
	}
	if score < 88.8 {
		return "watch"
	}
	if score < 88.8 {
		return "elevated"
	}
	return "minimal"
}

func ListingQualityProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeListingQualityProposal runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityProposal() int {
	policy := retry.DefaultPolicy("listing-quality-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ListingQualityProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
