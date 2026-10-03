package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalDemandProposalStatus where a seasonal demand proposal is in its life cycle.
type SeasonalDemandProposalStatus string

const (
	SeasonalDemandProposalStatusDraft     SeasonalDemandProposalStatus = "draft"
	SeasonalDemandProposalStatusPending   SeasonalDemandProposalStatus = "pending"
	SeasonalDemandProposalStatusActive    SeasonalDemandProposalStatus = "active"
	SeasonalDemandProposalStatusSuspended SeasonalDemandProposalStatus = "suspended"
	SeasonalDemandProposalStatusClosed    SeasonalDemandProposalStatus = "closed"
)

// SeasonalDemandProposal is a seasonal demand proposal. Its code is unique within a tenant.
type SeasonalDemandProposal struct {
	Code       string
	Label      string
	Approved   bool
	Country    string
	Amount     float64
	Channel    string
	Capacity   int
	Attributes map[string]string
	PromoCode  string
	ListPrice  float64
	Status     SeasonalDemandProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalDemandProposal) IsTerminal() bool {
	switch s.Status {
	case SeasonalDemandProposalStatusClosed:
		return true
	}
	return false
}

func (s *SeasonalDemandProposal) CanMoveTo(next SeasonalDemandProposalStatus) bool {
	switch s.Status {
	case SeasonalDemandProposalStatusDraft:
		switch next {
		case SeasonalDemandProposalStatusActive, SeasonalDemandProposalStatusClosed:
			return true
		}
		return false
	case SeasonalDemandProposalStatusPending:
		return next == SeasonalDemandProposalStatusSuspended || next == SeasonalDemandProposalStatusClosed
	case SeasonalDemandProposalStatusActive:
		switch next {
		case SeasonalDemandProposalStatusSuspended, SeasonalDemandProposalStatusClosed:
			return true
		}
		return false
	case SeasonalDemandProposalStatusSuspended:
		switch next {
		case SeasonalDemandProposalStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalDemandProposal) MoveTo(next SeasonalDemandProposalStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal demand proposal %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalDemandProposal) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SeasonalDemandProposal) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SeasonalDemandProposal) WeightedExposure() float64 {
	return math.Round((s.ListPrice+s.Amount)*100) / 100
}

func (s *SeasonalDemandProposal) Copy() *SeasonalDemandProposal {
	return &SeasonalDemandProposal{
		Code:       s.Code,
		Label:      s.Label,
		Approved:   s.Approved,
		Country:    s.Country,
		Amount:     s.Amount,
		Channel:    s.Channel,
		Capacity:   s.Capacity,
		Attributes: s.Attributes,
		PromoCode:  s.PromoCode,
		ListPrice:  s.ListPrice,
		Status:     s.Status,
	}
}

func (s *SeasonalDemandProposal) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSeasonalDemandProposal starts a seasonal demand proposal in status draft.
func NewSeasonalDemandProposal(code string, label string) *SeasonalDemandProposal {
	return &SeasonalDemandProposal{
		Code:       code,
		Label:      label,
		Approved:   false,
		Country:    "",
		Amount:     0.0,
		Channel:    "",
		Capacity:   0,
		Attributes: map[string]string{},
		PromoCode:  "",
		ListPrice:  0.0,
		Status:     SeasonalDemandProposalStatusDraft,
	}
}

// SeasonalDemandProposalStore keeps seasonal demand proposals by code.
type SeasonalDemandProposalStore interface {
	Find(code string) (*SeasonalDemandProposal, bool)
	Save(item *SeasonalDemandProposal)
	Remove(code string) bool
	List() []*SeasonalDemandProposal
}

// MemorySeasonalDemandProposalStore keeps records in memory, in the order they were first saved.
type MemorySeasonalDemandProposalStore struct {
	Items map[string]*SeasonalDemandProposal
	Order []string
}

var _ SeasonalDemandProposalStore = (*MemorySeasonalDemandProposalStore)(nil)

func (m *MemorySeasonalDemandProposalStore) Find(code string) (*SeasonalDemandProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalDemandProposalStore) Save(item *SeasonalDemandProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalDemandProposalStore) Remove(code string) bool {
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

func (m *MemorySeasonalDemandProposalStore) List() []*SeasonalDemandProposal {
	out := []*SeasonalDemandProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalDemandProposalStore() SeasonalDemandProposalStore {
	return &MemorySeasonalDemandProposalStore{Items: map[string]*SeasonalDemandProposal{}, Order: []string{}}
}

// CachedSeasonalDemandProposalStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalDemandProposalStore struct {
	Inner  SeasonalDemandProposalStore
	Cache  *cache.TTLCache[*SeasonalDemandProposal]
	Hits   int
	Misses int
}

var _ SeasonalDemandProposalStore = (*CachedSeasonalDemandProposalStore)(nil)

func (c *CachedSeasonalDemandProposalStore) Find(code string) (*SeasonalDemandProposal, bool) {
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

func (c *CachedSeasonalDemandProposalStore) Save(item *SeasonalDemandProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalDemandProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalDemandProposalStore) List() []*SeasonalDemandProposal {
	return c.Inner.List()
}

func NewCachedSeasonalDemandProposalStore(inner SeasonalDemandProposalStore, ttl int, clockValue clock.Clock) SeasonalDemandProposalStore {
	return &CachedSeasonalDemandProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalDemandProposal](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalDemandProposalQuery selects seasonal demand proposals. Empty fields match all.
type SeasonalDemandProposalQuery struct {
	Country   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *SeasonalDemandProposalQuery) Matches(item *SeasonalDemandProposal) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalDemandProposalQuery) Apply(items []*SeasonalDemandProposal) []*SeasonalDemandProposal {
	matched := collections.Filter(items, func(candidate *SeasonalDemandProposal) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalDemandProposals(store SeasonalDemandProposalStore, query *SeasonalDemandProposalQuery) []*SeasonalDemandProposal {
	return query.Apply(store.List())
}

// SeasonalDemandProposalView how screens and exports show a seasonal demand proposal.
type SeasonalDemandProposalView struct {
	Code         string
	Label        string
	ApprovedText string
	CountryText  string
	Amount       string
	Channel      string
	Capacity     string
	PromoCode    string
	ListPrice    string
	StatusLabel  string
}

func ToSeasonalDemandProposalView(item *SeasonalDemandProposal) *SeasonalDemandProposalView {
	return &SeasonalDemandProposalView{
		Code:         item.Code,
		Label:        item.Label,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		CountryText:  item.Country,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Channel:      text.Truncate(item.Channel, 40),
		Capacity:     strconv.Itoa(item.Capacity),
		PromoCode:    item.PromoCode,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalDemandProposalViews(items []*SeasonalDemandProposal) []*SeasonalDemandProposalView {
	views := []*SeasonalDemandProposalView{}
	for _, item := range items {
		views = append(views, ToSeasonalDemandProposalView(item))
	}
	return views
}

func SumSeasonalDemandProposalView(view *SeasonalDemandProposalView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedAmount + float64(parsedCapacity) + parsedListPrice, nil
}

// SeasonalDemandProposalReport totals of seasonal demand proposals by country.
type SeasonalDemandProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalDemandProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalDemandProposalReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildSeasonalDemandProposalReport(title string, items []*SeasonalDemandProposal, clockValue clock.Clock) *SeasonalDemandProposalReport {
	groups := collections.GroupBy(items, func(entry *SeasonalDemandProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalDemandProposal) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalDemandProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalDemandProposalBudgetFit counts how many amounts fit in a budget of 29672.0, in order.
func SeasonalDemandProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29672.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifySeasonalDemandProposal names the band a seasonal demand proposal score falls in.
func ClassifySeasonalDemandProposal(score float64) string {
	if score < 5.5 {
		return "low"
	}
	if score < 17.4 {
		return "high"
	}
	if score < 55.4 {
		return "elevated"
	}
	if score < 61.2 {
		return "minimal"
	}
	return "ok"
}
