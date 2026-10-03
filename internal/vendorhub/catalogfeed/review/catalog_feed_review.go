// Package review holds the catalog feed review records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package review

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

// CatalogFeedReviewStatus where a catalog feed review is in its life cycle.
type CatalogFeedReviewStatus string

const (
	CatalogFeedReviewStatusRequested CatalogFeedReviewStatus = "requested"
	CatalogFeedReviewStatusGranted   CatalogFeedReviewStatus = "granted"
	CatalogFeedReviewStatusRevoked   CatalogFeedReviewStatus = "revoked"
	CatalogFeedReviewStatusExpired   CatalogFeedReviewStatus = "expired"
)

// CatalogFeedReview is one catalog feed review, with what the planners need to act on it.
type CatalogFeedReview struct {
	Code        string
	Label       string
	Capacity    int
	Reviewer    string
	Version     int
	Sequence    int
	Notes       string
	ExternalRef string
	Discount    float64
	Status      CatalogFeedReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedReview) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedReviewStatusExpired:
		return true
	}
	return false
}

func (c *CatalogFeedReview) CanMoveTo(next CatalogFeedReviewStatus) bool {
	switch c.Status {
	case CatalogFeedReviewStatusRequested:
		return next == CatalogFeedReviewStatusGranted
	case CatalogFeedReviewStatusGranted:
		return next == CatalogFeedReviewStatusRevoked || next == CatalogFeedReviewStatusExpired
	case CatalogFeedReviewStatusRevoked:
		return next == CatalogFeedReviewStatusExpired
	}
	return false
}

func (c *CatalogFeedReview) MoveTo(next CatalogFeedReviewStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed review %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CatalogFeedReview) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CatalogFeedReview) ProjectedLoad() float64 {
	return math.Round((float64(c.Capacity)+c.Discount)*100) / 100
}

func (c *CatalogFeedReview) Copy() *CatalogFeedReview {
	return &CatalogFeedReview{
		Code:        c.Code,
		Label:       c.Label,
		Capacity:    c.Capacity,
		Reviewer:    c.Reviewer,
		Version:     c.Version,
		Sequence:    c.Sequence,
		Notes:       c.Notes,
		ExternalRef: c.ExternalRef,
		Discount:    c.Discount,
		Status:      c.Status,
	}
}

func (c *CatalogFeedReview) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCatalogFeedReview starts a catalog feed review in status requested.
func NewCatalogFeedReview(code string, label string) *CatalogFeedReview {
	return &CatalogFeedReview{
		Code:        code,
		Label:       label,
		Capacity:    0,
		Reviewer:    "",
		Version:     0,
		Sequence:    0,
		Notes:       "",
		ExternalRef: "",
		Discount:    0.0,
		Status:      CatalogFeedReviewStatusRequested,
	}
}

// CatalogFeedReviewStore keeps catalog feed reviews by code.
type CatalogFeedReviewStore interface {
	Find(code string) (*CatalogFeedReview, bool)
	Save(item *CatalogFeedReview)
	Remove(code string) bool
	List() []*CatalogFeedReview
}

// MemoryCatalogFeedReviewStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedReviewStore struct {
	Items map[string]*CatalogFeedReview
	Order []string
}

var _ CatalogFeedReviewStore = (*MemoryCatalogFeedReviewStore)(nil)

func (m *MemoryCatalogFeedReviewStore) Find(code string) (*CatalogFeedReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedReviewStore) Save(item *CatalogFeedReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedReviewStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedReviewStore) List() []*CatalogFeedReview {
	out := []*CatalogFeedReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedReviewStore() CatalogFeedReviewStore {
	return &MemoryCatalogFeedReviewStore{Items: map[string]*CatalogFeedReview{}, Order: []string{}}
}

// CachedCatalogFeedReviewStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedReviewStore struct {
	Inner  CatalogFeedReviewStore
	Cache  *cache.TTLCache[*CatalogFeedReview]
	Hits   int
	Misses int
}

var _ CatalogFeedReviewStore = (*CachedCatalogFeedReviewStore)(nil)

func (c *CachedCatalogFeedReviewStore) Find(code string) (*CatalogFeedReview, bool) {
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

func (c *CachedCatalogFeedReviewStore) Save(item *CatalogFeedReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedReviewStore) List() []*CatalogFeedReview {
	return c.Inner.List()
}

func NewCachedCatalogFeedReviewStore(inner CatalogFeedReviewStore, ttl int, clockValue clock.Clock) CatalogFeedReviewStore {
	return &CachedCatalogFeedReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedReviewQuery selects catalog feed reviews. Empty fields match all.
type CatalogFeedReviewQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CatalogFeedReviewQuery) Matches(item *CatalogFeedReview) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedReviewQuery) Apply(items []*CatalogFeedReview) []*CatalogFeedReview {
	matched := collections.Filter(items, func(candidate *CatalogFeedReview) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedReviews(store CatalogFeedReviewStore, query *CatalogFeedReviewQuery) []*CatalogFeedReview {
	return query.Apply(store.List())
}

// CatalogFeedReviewAdjuster is one step of the catalog feed review calculation.
type CatalogFeedReviewAdjuster interface {
	Describe() string
	Adjust(item *CatalogFeedReview, value float64) float64
}

type CatalogFeedReviewVersionOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedReviewAdjuster = (*CatalogFeedReviewVersionOffsetAdjuster)(nil)

func (c *CatalogFeedReviewVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", c.Weight)
}

func (c *CatalogFeedReviewVersionOffsetAdjuster) Adjust(item *CatalogFeedReview, value float64) float64 {
	return value + float64(item.Version)*c.Weight
}

type FlaggedCatalogFeedReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedReviewAdjuster = (*FlaggedCatalogFeedReviewAdjuster)(nil)

func (f *FlaggedCatalogFeedReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedReviewAdjuster) Adjust(item *CatalogFeedReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCatalogFeedReviewAdjuster struct {
	Minimum float64
}

var _ CatalogFeedReviewAdjuster = (*MinimumCatalogFeedReviewAdjuster)(nil)

func (m *MinimumCatalogFeedReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedReviewAdjuster) Adjust(item *CatalogFeedReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CatalogFeedReviewEngine runs the catalog feed review steps in order and keeps a trace of each.
type CatalogFeedReviewEngine struct {
	Steps   []CatalogFeedReviewAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedReviewEngine) Compute(item *CatalogFeedReview) float64 {
	current := item.ProjectedLoad()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CatalogFeedReviewEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedReviewEngine) EvaluateAll(items []*CatalogFeedReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCatalogFeedReviewEngine(flagsValue *flags.Registry) *CatalogFeedReviewEngine {
	return &CatalogFeedReviewEngine{
		Steps: []CatalogFeedReviewAdjuster{
			&CatalogFeedReviewVersionOffsetAdjuster{Weight: 0.04},
			&FlaggedCatalogFeedReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-review-fallback",
				Percent: -4.9,
			},
			&MinimumCatalogFeedReviewAdjuster{Minimum: 17.3},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 9554.7,
	}
}

// CatalogFeedReviewView how screens and exports show a catalog feed review.
type CatalogFeedReviewView struct {
	Code        string
	Label       string
	Capacity    string
	Reviewer    string
	Version     string
	Sequence    string
	Notes       string
	ExternalRef string
	Discount    string
	StatusLabel string
}

func ToCatalogFeedReviewView(item *CatalogFeedReview) *CatalogFeedReviewView {
	return &CatalogFeedReviewView{
		Code:        item.Code,
		Label:       item.Label,
		Capacity:    strconv.Itoa(item.Capacity),
		Reviewer:    item.Reviewer,
		Version:     strconv.Itoa(item.Version),
		Sequence:    strconv.Itoa(item.Sequence),
		Notes:       item.Notes,
		ExternalRef: item.ExternalRef,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedReviewViews(items []*CatalogFeedReview) []*CatalogFeedReviewView {
	views := []*CatalogFeedReviewView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedReviewView(item))
	}
	return views
}

func SumCatalogFeedReviewView(view *CatalogFeedReviewView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedVersion) + float64(parsedSequence), nil
}

// CatalogFeedReviewReport totals of catalog feed reviews by label.
type CatalogFeedReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedReviewReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCatalogFeedReviewReport(title string, items []*CatalogFeedReview, clockValue clock.Clock) *CatalogFeedReviewReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedReview) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedReviewBudgetFit counts how many amounts fit in a budget of 18796.0, in order.
func CatalogFeedReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18796.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CatalogFeedReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
