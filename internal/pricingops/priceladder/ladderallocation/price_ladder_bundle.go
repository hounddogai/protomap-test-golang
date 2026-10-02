package ladderallocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderBundleStatus where a price ladder bundle is in its life cycle.
type PriceLadderBundleStatus string

const (
	PriceLadderBundleStatusIdle     PriceLadderBundleStatus = "idle"
	PriceLadderBundleStatusWarming  PriceLadderBundleStatus = "warming"
	PriceLadderBundleStatusReady    PriceLadderBundleStatus = "ready"
	PriceLadderBundleStatusDraining PriceLadderBundleStatus = "draining"
	PriceLadderBundleStatusStopped  PriceLadderBundleStatus = "stopped"
)

// PriceLadderBundle is the record of a price ladder bundle and its current status.
type PriceLadderBundle struct {
	Code       string
	Label      string
	SKU        string
	Weight     float64
	Score      float64
	VendorID   string
	PackSize   int
	Locale     string
	Margin     float64
	BasketSize int
	Status     PriceLadderBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderBundle) IsTerminal() bool {
	switch p.Status {
	case PriceLadderBundleStatusStopped:
		return true
	}
	return false
}

func (p *PriceLadderBundle) CanMoveTo(next PriceLadderBundleStatus) bool {
	switch p.Status {
	case PriceLadderBundleStatusIdle:
		return next == PriceLadderBundleStatusReady || next == PriceLadderBundleStatusStopped
	case PriceLadderBundleStatusWarming:
		return next == PriceLadderBundleStatusReady
	case PriceLadderBundleStatusReady:
		return next == PriceLadderBundleStatusDraining
	case PriceLadderBundleStatusDraining:
		switch next {
		case PriceLadderBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderBundle) MoveTo(next PriceLadderBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PriceLadderBundle) AdjustedVolume() float64 {
	return math.Round(float64(p.PackSize)*p.Score*100) / 100
}

func (p *PriceLadderBundle) Copy() *PriceLadderBundle {
	return &PriceLadderBundle{
		Code:       p.Code,
		Label:      p.Label,
		SKU:        p.SKU,
		Weight:     p.Weight,
		Score:      p.Score,
		VendorID:   p.VendorID,
		PackSize:   p.PackSize,
		Locale:     p.Locale,
		Margin:     p.Margin,
		BasketSize: p.BasketSize,
		Status:     p.Status,
	}
}

func (p *PriceLadderBundle) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPriceLadderBundle starts a price ladder bundle in status idle.
func NewPriceLadderBundle(code string, label string) *PriceLadderBundle {
	return &PriceLadderBundle{
		Code:       code,
		Label:      label,
		SKU:        "",
		Weight:     0.0,
		Score:      0.0,
		VendorID:   "",
		PackSize:   0,
		Locale:     "",
		Margin:     0.0,
		BasketSize: 0,
		Status:     PriceLadderBundleStatusIdle,
	}
}

// PriceLadderBundleStore keeps price ladder bundles by code.
type PriceLadderBundleStore interface {
	Find(code string) (*PriceLadderBundle, bool)
	Save(item *PriceLadderBundle)
	Remove(code string) bool
	List() []*PriceLadderBundle
}

// MemoryPriceLadderBundleStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderBundleStore struct {
	Items map[string]*PriceLadderBundle
	Order []string
}

var _ PriceLadderBundleStore = (*MemoryPriceLadderBundleStore)(nil)

func (m *MemoryPriceLadderBundleStore) Find(code string) (*PriceLadderBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderBundleStore) Save(item *PriceLadderBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderBundleStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderBundleStore) List() []*PriceLadderBundle {
	out := []*PriceLadderBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderBundleStore() PriceLadderBundleStore {
	return &MemoryPriceLadderBundleStore{Items: map[string]*PriceLadderBundle{}, Order: []string{}}
}

// CachedPriceLadderBundleStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderBundleStore struct {
	Inner  PriceLadderBundleStore
	Cache  *cache.TTLCache[*PriceLadderBundle]
	Hits   int
	Misses int
}

var _ PriceLadderBundleStore = (*CachedPriceLadderBundleStore)(nil)

func (c *CachedPriceLadderBundleStore) Find(code string) (*PriceLadderBundle, bool) {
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

func (c *CachedPriceLadderBundleStore) Save(item *PriceLadderBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderBundleStore) List() []*PriceLadderBundle {
	return c.Inner.List()
}

func NewCachedPriceLadderBundleStore(inner PriceLadderBundleStore, ttl int, clockValue clock.Clock) PriceLadderBundleStore {
	return &CachedPriceLadderBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderBundleQuery selects price ladder bundles. Empty fields match all.
type PriceLadderBundleQuery struct {
	Locale      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PriceLadderBundleQuery) Matches(item *PriceLadderBundle) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderBundleQuery) Apply(items []*PriceLadderBundle) []*PriceLadderBundle {
	matched := collections.Filter(items, func(candidate *PriceLadderBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderBundles(store PriceLadderBundleStore, query *PriceLadderBundleQuery) []*PriceLadderBundle {
	return query.Apply(store.List())
}

// PriceLadderBundleView how screens and exports show a price ladder bundle.
type PriceLadderBundleView struct {
	Code           string
	Label          string
	SKUText        string
	Weight         string
	ScoreText      string
	VendorIDText   string
	PackSize       string
	Locale         string
	Margin         string
	BasketSizeText string
	StatusLabel    string
}

func ToPriceLadderBundleView(item *PriceLadderBundle) *PriceLadderBundleView {
	return &PriceLadderBundleView{
		Code:           item.Code,
		Label:          item.Label,
		SKUText:        text.Truncate(item.SKU, 40),
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ScoreText:      strconv.FormatFloat(item.Score, 'f', 2, 64),
		VendorIDText:   text.Truncate(item.VendorID, 80),
		PackSize:       strconv.Itoa(item.PackSize),
		Locale:         item.Locale,
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderBundleViews(items []*PriceLadderBundle) []*PriceLadderBundleView {
	views := []*PriceLadderBundleView{}
	for _, item := range items {
		views = append(views, ToPriceLadderBundleView(item))
	}
	return views
}

func SumPriceLadderBundleView(view *PriceLadderBundleView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedWeight + parsedScore + float64(parsedPackSize), nil
}

// PriceLadderBundleReport totals of price ladder bundles by locale.
type PriceLadderBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderBundleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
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

func BuildPriceLadderBundleReport(title string, items []*PriceLadderBundle, clockValue clock.Clock) *PriceLadderBundleReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderBundle) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PriceLadderBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PriceLadderBundleBudgetFit counts how many amounts fit in a budget of 60832.0, in order.
func PriceLadderBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60832.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PriceLadderBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ProbePriceLadderBundle runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderBundle() int {
	policy := retry.DefaultPolicy("price-ladder-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
