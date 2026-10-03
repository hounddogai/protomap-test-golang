// Package boxsummary holds the default buy box summary records of marketplace's buy box work, and the rules,
// stores, and calculations around them.
package boxsummary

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

// DefaultBuyBoxSummaryStatus where a default buy box summary is in its life cycle.
type DefaultBuyBoxSummaryStatus string

const (
	DefaultBuyBoxSummaryStatusIdle     DefaultBuyBoxSummaryStatus = "idle"
	DefaultBuyBoxSummaryStatusWarming  DefaultBuyBoxSummaryStatus = "warming"
	DefaultBuyBoxSummaryStatusReady    DefaultBuyBoxSummaryStatus = "ready"
	DefaultBuyBoxSummaryStatusDraining DefaultBuyBoxSummaryStatus = "draining"
	DefaultBuyBoxSummaryStatusStopped  DefaultBuyBoxSummaryStatus = "stopped"
)

// DefaultBuyBoxSummary is one default buy box summary, with what the planners need to act on it.
type DefaultBuyBoxSummary struct {
	Code      string
	Name      string
	Channel   string
	UnitPrice float64
	Limit     int
	Source    string
	Status    DefaultBuyBoxSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultBuyBoxSummary) IsTerminal() bool {
	switch d.Status {
	case DefaultBuyBoxSummaryStatusStopped:
		return true
	}
	return false
}

func (d *DefaultBuyBoxSummary) CanMoveTo(next DefaultBuyBoxSummaryStatus) bool {
	switch d.Status {
	case DefaultBuyBoxSummaryStatusIdle:
		switch next {
		case DefaultBuyBoxSummaryStatusReady, DefaultBuyBoxSummaryStatusStopped:
			return true
		}
		return false
	case DefaultBuyBoxSummaryStatusWarming:
		switch next {
		case DefaultBuyBoxSummaryStatusReady, DefaultBuyBoxSummaryStatusStopped:
			return true
		}
		return false
	case DefaultBuyBoxSummaryStatusReady:
		return next == DefaultBuyBoxSummaryStatusDraining || next == DefaultBuyBoxSummaryStatusStopped
	case DefaultBuyBoxSummaryStatusDraining:
		return next == DefaultBuyBoxSummaryStatusStopped
	}
	return false
}

func (d *DefaultBuyBoxSummary) MoveTo(next DefaultBuyBoxSummaryStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default buy box summary %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultBuyBoxSummary) Label() string {
	return fmt.Sprintf("%v %v", "default buy box summary", d.Code)
}

func (d *DefaultBuyBoxSummary) AdjustedExposure() float64 {
	return math.Round((d.UnitPrice-float64(d.Limit))*100) / 100
}

func (d *DefaultBuyBoxSummary) Copy() *DefaultBuyBoxSummary {
	return &DefaultBuyBoxSummary{
		Code:      d.Code,
		Name:      d.Name,
		Channel:   d.Channel,
		UnitPrice: d.UnitPrice,
		Limit:     d.Limit,
		Source:    d.Source,
		Status:    d.Status,
	}
}

func (d *DefaultBuyBoxSummary) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultBuyBoxSummary starts a default buy box summary in status idle.
func NewDefaultBuyBoxSummary(code string, name string) *DefaultBuyBoxSummary {
	return &DefaultBuyBoxSummary{
		Code:      code,
		Name:      name,
		Channel:   "",
		UnitPrice: 0.0,
		Limit:     0,
		Source:    "",
		Status:    DefaultBuyBoxSummaryStatusIdle,
	}
}

// DefaultBuyBoxSummaryStore keeps default buy box summaries by code.
type DefaultBuyBoxSummaryStore interface {
	Find(code string) (*DefaultBuyBoxSummary, bool)
	Save(item *DefaultBuyBoxSummary)
	Remove(code string) bool
	List() []*DefaultBuyBoxSummary
}

// MemoryDefaultBuyBoxSummaryStore keeps records in memory, in the order they were first saved.
type MemoryDefaultBuyBoxSummaryStore struct {
	Items map[string]*DefaultBuyBoxSummary
	Order []string
}

var _ DefaultBuyBoxSummaryStore = (*MemoryDefaultBuyBoxSummaryStore)(nil)

func (m *MemoryDefaultBuyBoxSummaryStore) Find(code string) (*DefaultBuyBoxSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultBuyBoxSummaryStore) Save(item *DefaultBuyBoxSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultBuyBoxSummaryStore) Remove(code string) bool {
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

func (m *MemoryDefaultBuyBoxSummaryStore) List() []*DefaultBuyBoxSummary {
	out := []*DefaultBuyBoxSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultBuyBoxSummaryStore() DefaultBuyBoxSummaryStore {
	return &MemoryDefaultBuyBoxSummaryStore{Items: map[string]*DefaultBuyBoxSummary{}, Order: []string{}}
}

// CachedDefaultBuyBoxSummaryStore serves reads from a short-lived cache in front of another store.
type CachedDefaultBuyBoxSummaryStore struct {
	Inner  DefaultBuyBoxSummaryStore
	Cache  *cache.TTLCache[*DefaultBuyBoxSummary]
	Hits   int
	Misses int
}

var _ DefaultBuyBoxSummaryStore = (*CachedDefaultBuyBoxSummaryStore)(nil)

func (c *CachedDefaultBuyBoxSummaryStore) Find(code string) (*DefaultBuyBoxSummary, bool) {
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

func (c *CachedDefaultBuyBoxSummaryStore) Save(item *DefaultBuyBoxSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultBuyBoxSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultBuyBoxSummaryStore) List() []*DefaultBuyBoxSummary {
	return c.Inner.List()
}

func NewCachedDefaultBuyBoxSummaryStore(inner DefaultBuyBoxSummaryStore, ttl int, clockValue clock.Clock) DefaultBuyBoxSummaryStore {
	return &CachedDefaultBuyBoxSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultBuyBoxSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultBuyBoxSummaryQuery selects default buy box summaries. Empty fields match all.
type DefaultBuyBoxSummaryQuery struct {
	Channel  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (d *DefaultBuyBoxSummaryQuery) Matches(item *DefaultBuyBoxSummary) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.Limit < d.MinLimit {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultBuyBoxSummaryQuery) Apply(items []*DefaultBuyBoxSummary) []*DefaultBuyBoxSummary {
	matched := collections.Filter(items, func(candidate *DefaultBuyBoxSummary) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultBuyBoxSummaries(store DefaultBuyBoxSummaryStore, query *DefaultBuyBoxSummaryQuery) []*DefaultBuyBoxSummary {
	return query.Apply(store.List())
}

// DefaultBuyBoxSummaryView how screens and exports show a default buy box summary.
type DefaultBuyBoxSummaryView struct {
	Code          string
	Name          string
	Channel       string
	UnitPriceText string
	Limit         string
	Source        string
	StatusLabel   string
}

func ToDefaultBuyBoxSummaryView(item *DefaultBuyBoxSummary) *DefaultBuyBoxSummaryView {
	return &DefaultBuyBoxSummaryView{
		Code:          item.Code,
		Name:          item.Name,
		Channel:       item.Channel,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Limit:         strconv.Itoa(item.Limit),
		Source:        item.Source,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultBuyBoxSummaryViews(items []*DefaultBuyBoxSummary) []*DefaultBuyBoxSummaryView {
	views := []*DefaultBuyBoxSummaryView{}
	for _, item := range items {
		views = append(views, ToDefaultBuyBoxSummaryView(item))
	}
	return views
}

func SumDefaultBuyBoxSummaryView(view *DefaultBuyBoxSummaryView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedUnitPrice + float64(parsedLimit), nil
}

// DefaultBuyBoxSummaryReport totals of default buy box summaries by channel.
type DefaultBuyBoxSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultBuyBoxSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultBuyBoxSummaryReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultBuyBoxSummaryReport(title string, items []*DefaultBuyBoxSummary, clockValue clock.Clock) *DefaultBuyBoxSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &DefaultBuyBoxSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDefaultBuyBoxSummaryCode puts a default buy box summary code in its canonical DBBS- form.
func NormalizeDefaultBuyBoxSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DBBS-") {
		return clean
	}
	return fmt.Sprintf("DBBS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDefaultBuyBoxSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
