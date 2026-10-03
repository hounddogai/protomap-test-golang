package target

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

// PriceLadderProfileStatus where a price ladder profile is in its life cycle.
type PriceLadderProfileStatus string

const (
	PriceLadderProfileStatusOpen     PriceLadderProfileStatus = "open"
	PriceLadderProfileStatusInReview PriceLadderProfileStatus = "in_review"
	PriceLadderProfileStatusResolved PriceLadderProfileStatus = "resolved"
	PriceLadderProfileStatusReopened PriceLadderProfileStatus = "reopened"
	PriceLadderProfileStatusArchived PriceLadderProfileStatus = "archived"
)

// PriceLadderProfile is one price ladder profile, with what the planners need to act on it.
type PriceLadderProfile struct {
	Code       string
	Title      string
	FloorValue float64
	Tags       []string
	Currency   string
	OwnerID    string
	ListPrice  float64
	VendorID   string
	Status     PriceLadderProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderProfile) IsTerminal() bool {
	switch p.Status {
	case PriceLadderProfileStatusArchived:
		return true
	}
	return false
}

func (p *PriceLadderProfile) CanMoveTo(next PriceLadderProfileStatus) bool {
	switch p.Status {
	case PriceLadderProfileStatusOpen:
		switch next {
		case PriceLadderProfileStatusResolved:
			return true
		}
		return false
	case PriceLadderProfileStatusInReview:
		return next == PriceLadderProfileStatusResolved
	case PriceLadderProfileStatusResolved:
		return next == PriceLadderProfileStatusArchived
	case PriceLadderProfileStatusReopened:
		return next == PriceLadderProfileStatusArchived
	}
	return false
}

func (p *PriceLadderProfile) MoveTo(next PriceLadderProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderProfile) Label() string {
	return fmt.Sprintf("%v %v", "price ladder profile", p.Code)
}

func (p *PriceLadderProfile) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PriceLadderProfile) WeightedVolume() float64 {
	return math.Round((p.ListPrice-p.FloorValue)*100) / 100
}

func (p *PriceLadderProfile) Copy() *PriceLadderProfile {
	return &PriceLadderProfile{
		Code:       p.Code,
		Title:      p.Title,
		FloorValue: p.FloorValue,
		Tags:       p.Tags,
		Currency:   p.Currency,
		OwnerID:    p.OwnerID,
		ListPrice:  p.ListPrice,
		VendorID:   p.VendorID,
		Status:     p.Status,
	}
}

func (p *PriceLadderProfile) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceLadderProfile starts a price ladder profile in status open.
func NewPriceLadderProfile(code string, title string) *PriceLadderProfile {
	return &PriceLadderProfile{
		Code:       code,
		Title:      title,
		FloorValue: 0.0,
		Tags:       []string{},
		Currency:   "",
		OwnerID:    "",
		ListPrice:  0.0,
		VendorID:   "",
		Status:     PriceLadderProfileStatusOpen,
	}
}

// PriceLadderProfileStore keeps price ladder profiles by code.
type PriceLadderProfileStore interface {
	Find(code string) (*PriceLadderProfile, bool)
	Save(item *PriceLadderProfile)
	Remove(code string) bool
	List() []*PriceLadderProfile
}

// MemoryPriceLadderProfileStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderProfileStore struct {
	Items map[string]*PriceLadderProfile
	Order []string
}

var _ PriceLadderProfileStore = (*MemoryPriceLadderProfileStore)(nil)

func (m *MemoryPriceLadderProfileStore) Find(code string) (*PriceLadderProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderProfileStore) Save(item *PriceLadderProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderProfileStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderProfileStore) List() []*PriceLadderProfile {
	out := []*PriceLadderProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderProfileStore() PriceLadderProfileStore {
	return &MemoryPriceLadderProfileStore{Items: map[string]*PriceLadderProfile{}, Order: []string{}}
}

// CachedPriceLadderProfileStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderProfileStore struct {
	Inner  PriceLadderProfileStore
	Cache  *cache.TTLCache[*PriceLadderProfile]
	Hits   int
	Misses int
}

var _ PriceLadderProfileStore = (*CachedPriceLadderProfileStore)(nil)

func (c *CachedPriceLadderProfileStore) Find(code string) (*PriceLadderProfile, bool) {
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

func (c *CachedPriceLadderProfileStore) Save(item *PriceLadderProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderProfileStore) List() []*PriceLadderProfile {
	return c.Inner.List()
}

func NewCachedPriceLadderProfileStore(inner PriceLadderProfileStore, ttl int, clockValue clock.Clock) PriceLadderProfileStore {
	return &CachedPriceLadderProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderProfileQuery selects price ladder profiles. Empty fields match all.
type PriceLadderProfileQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PriceLadderProfileQuery) Matches(item *PriceLadderProfile) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderProfileQuery) Apply(items []*PriceLadderProfile) []*PriceLadderProfile {
	matched := collections.Filter(items, func(candidate *PriceLadderProfile) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderProfiles(store PriceLadderProfileStore, query *PriceLadderProfileQuery) []*PriceLadderProfile {
	return query.Apply(store.List())
}

// PriceLadderProfileView how screens and exports show a price ladder profile.
type PriceLadderProfileView struct {
	Code           string
	Title          string
	FloorValueText string
	CurrencyText   string
	OwnerID        string
	ListPrice      string
	VendorID       string
	StatusLabel    string
}

func ToPriceLadderProfileView(item *PriceLadderProfile) *PriceLadderProfileView {
	return &PriceLadderProfileView{
		Code:           item.Code,
		Title:          item.Title,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		CurrencyText:   item.Currency,
		OwnerID:        item.OwnerID,
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		VendorID:       item.VendorID,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderProfileViews(items []*PriceLadderProfile) []*PriceLadderProfileView {
	views := []*PriceLadderProfileView{}
	for _, item := range items {
		views = append(views, ToPriceLadderProfileView(item))
	}
	return views
}

func SumPriceLadderProfileView(view *PriceLadderProfileView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedFloorValue + parsedListPrice, nil
}

// PriceLadderProfileReport totals of price ladder profiles by title.
type PriceLadderProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderProfileReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPriceLadderProfileReport(title string, items []*PriceLadderProfile, clockValue clock.Clock) *PriceLadderProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &PriceLadderProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizePriceLadderProfileCode puts a price ladder profile code in its canonical PLP- form.
func NormalizePriceLadderProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLP-") {
		return clean
	}
	return fmt.Sprintf("PLP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PriceLadderProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// PriceLadderProfileBudgetFit counts how many amounts fit in a budget of 60464.0, in order.
func PriceLadderProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60464.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PriceLadderProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
