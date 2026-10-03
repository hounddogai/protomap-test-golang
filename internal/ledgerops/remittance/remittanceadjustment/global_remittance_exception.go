package remittanceadjustment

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

// GlobalRemittanceExceptionStatus where a global remittance exception is in its life cycle.
type GlobalRemittanceExceptionStatus string

const (
	GlobalRemittanceExceptionStatusOpen     GlobalRemittanceExceptionStatus = "open"
	GlobalRemittanceExceptionStatusInReview GlobalRemittanceExceptionStatus = "in_review"
	GlobalRemittanceExceptionStatusResolved GlobalRemittanceExceptionStatus = "resolved"
	GlobalRemittanceExceptionStatusReopened GlobalRemittanceExceptionStatus = "reopened"
	GlobalRemittanceExceptionStatusArchived GlobalRemittanceExceptionStatus = "archived"
)

// GlobalRemittanceException is one global remittance exception, with what the planners need to act on it.
type GlobalRemittanceException struct {
	Code         string
	Label        string
	Priority     int
	Score        float64
	ListPrice    float64
	Country      string
	Reviewer     string
	Channel      string
	LeadTimeDays int
	Notes        string
	VendorID     string
	Status       GlobalRemittanceExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalRemittanceException) IsTerminal() bool {
	switch g.Status {
	case GlobalRemittanceExceptionStatusArchived:
		return true
	}
	return false
}

func (g *GlobalRemittanceException) CanMoveTo(next GlobalRemittanceExceptionStatus) bool {
	switch g.Status {
	case GlobalRemittanceExceptionStatusOpen:
		switch next {
		case GlobalRemittanceExceptionStatusReopened:
			return true
		}
		return false
	case GlobalRemittanceExceptionStatusInReview:
		return next == GlobalRemittanceExceptionStatusResolved || next == GlobalRemittanceExceptionStatusReopened
	case GlobalRemittanceExceptionStatusResolved:
		return next == GlobalRemittanceExceptionStatusReopened || next == GlobalRemittanceExceptionStatusArchived
	case GlobalRemittanceExceptionStatusReopened:
		return next == GlobalRemittanceExceptionStatusArchived
	}
	return false
}

func (g *GlobalRemittanceException) MoveTo(next GlobalRemittanceExceptionStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global remittance exception %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalRemittanceException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global remittance exception", g.Code)
}

func (g *GlobalRemittanceException) EffectiveVolume() float64 {
	return math.Round(g.ListPrice*g.Score*100) / 100
}

func (g *GlobalRemittanceException) Copy() *GlobalRemittanceException {
	return &GlobalRemittanceException{
		Code:         g.Code,
		Label:        g.Label,
		Priority:     g.Priority,
		Score:        g.Score,
		ListPrice:    g.ListPrice,
		Country:      g.Country,
		Reviewer:     g.Reviewer,
		Channel:      g.Channel,
		LeadTimeDays: g.LeadTimeDays,
		Notes:        g.Notes,
		VendorID:     g.VendorID,
		Status:       g.Status,
	}
}

func (g *GlobalRemittanceException) GroupKey() string {
	return text.Normalize(g.Country)
}

// NewGlobalRemittanceException starts a global remittance exception in status open.
func NewGlobalRemittanceException(code string, label string) *GlobalRemittanceException {
	return &GlobalRemittanceException{
		Code:         code,
		Label:        label,
		Priority:     0,
		Score:        0.0,
		ListPrice:    0.0,
		Country:      "",
		Reviewer:     "",
		Channel:      "",
		LeadTimeDays: 0,
		Notes:        "",
		VendorID:     "",
		Status:       GlobalRemittanceExceptionStatusOpen,
	}
}

// GlobalRemittanceExceptionStore keeps global remittance exceptions by code.
type GlobalRemittanceExceptionStore interface {
	Find(code string) (*GlobalRemittanceException, bool)
	Save(item *GlobalRemittanceException)
	Remove(code string) bool
	List() []*GlobalRemittanceException
}

// MemoryGlobalRemittanceExceptionStore keeps records in memory, in the order they were first saved.
type MemoryGlobalRemittanceExceptionStore struct {
	Items map[string]*GlobalRemittanceException
	Order []string
}

var _ GlobalRemittanceExceptionStore = (*MemoryGlobalRemittanceExceptionStore)(nil)

func (m *MemoryGlobalRemittanceExceptionStore) Find(code string) (*GlobalRemittanceException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalRemittanceExceptionStore) Save(item *GlobalRemittanceException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalRemittanceExceptionStore) Remove(code string) bool {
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

func (m *MemoryGlobalRemittanceExceptionStore) List() []*GlobalRemittanceException {
	out := []*GlobalRemittanceException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalRemittanceExceptionStore() GlobalRemittanceExceptionStore {
	return &MemoryGlobalRemittanceExceptionStore{
		Items: map[string]*GlobalRemittanceException{},
		Order: []string{},
	}
}

// CachedGlobalRemittanceExceptionStore serves reads from a short-lived cache in front of another store.
type CachedGlobalRemittanceExceptionStore struct {
	Inner  GlobalRemittanceExceptionStore
	Cache  *cache.TTLCache[*GlobalRemittanceException]
	Hits   int
	Misses int
}

var _ GlobalRemittanceExceptionStore = (*CachedGlobalRemittanceExceptionStore)(nil)

func (c *CachedGlobalRemittanceExceptionStore) Find(code string) (*GlobalRemittanceException, bool) {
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

func (c *CachedGlobalRemittanceExceptionStore) Save(item *GlobalRemittanceException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalRemittanceExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalRemittanceExceptionStore) List() []*GlobalRemittanceException {
	return c.Inner.List()
}

func NewCachedGlobalRemittanceExceptionStore(inner GlobalRemittanceExceptionStore, ttl int, clockValue clock.Clock) GlobalRemittanceExceptionStore {
	return &CachedGlobalRemittanceExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalRemittanceException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalRemittanceExceptionQuery selects global remittance exceptions. Empty fields match all.
type GlobalRemittanceExceptionQuery struct {
	Country      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (g *GlobalRemittanceExceptionQuery) Matches(item *GlobalRemittanceException) bool {
	if g.Country != "" && text.Normalize(item.Country) != text.Normalize(g.Country) {
		return false
	}
	if item.ListPrice < g.MinListPrice {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalRemittanceExceptionQuery) Apply(items []*GlobalRemittanceException) []*GlobalRemittanceException {
	matched := collections.Filter(items, func(candidate *GlobalRemittanceException) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalRemittanceExceptions(store GlobalRemittanceExceptionStore, query *GlobalRemittanceExceptionQuery) []*GlobalRemittanceException {
	return query.Apply(store.List())
}

// GlobalRemittanceExceptionView how screens and exports show a global remittance exception.
type GlobalRemittanceExceptionView struct {
	Code         string
	LabelText    string
	Priority     string
	Score        string
	ListPrice    string
	Country      string
	Reviewer     string
	Channel      string
	LeadTimeDays string
	Notes        string
	VendorID     string
	StatusLabel  string
}

func ToGlobalRemittanceExceptionView(item *GlobalRemittanceException) *GlobalRemittanceExceptionView {
	return &GlobalRemittanceExceptionView{
		Code:         item.Code,
		LabelText:    item.Label,
		Priority:     strconv.Itoa(item.Priority),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Country:      item.Country,
		Reviewer:     item.Reviewer,
		Channel:      item.Channel,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Notes:        item.Notes,
		VendorID:     item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalRemittanceExceptionViews(items []*GlobalRemittanceException) []*GlobalRemittanceExceptionView {
	views := []*GlobalRemittanceExceptionView{}
	for _, item := range items {
		views = append(views, ToGlobalRemittanceExceptionView(item))
	}
	return views
}

func SumGlobalRemittanceExceptionView(view *GlobalRemittanceExceptionView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedPriority) + parsedScore + parsedListPrice, nil
}

// GlobalRemittanceExceptionReport totals of global remittance exceptions by country.
type GlobalRemittanceExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalRemittanceExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalRemittanceExceptionReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalRemittanceExceptionReport(title string, items []*GlobalRemittanceException, clockValue clock.Clock) *GlobalRemittanceExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &GlobalRemittanceExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeGlobalRemittanceExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func GlobalRemittanceExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func GlobalRemittanceExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ClassifyGlobalRemittanceException names the band a global remittance exception score falls in.
func ClassifyGlobalRemittanceException(score float64) string {
	if score < 3.1 {
		return "low"
	}
	if score < 27.5 {
		return "critical"
	}
	if score < 72.7 {
		return "minimal"
	}
	if score < 91.8 {
		return "watch"
	}
	return "elevated"
}
