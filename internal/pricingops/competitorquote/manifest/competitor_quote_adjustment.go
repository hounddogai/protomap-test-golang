package manifest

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

// CompetitorQuoteAdjustmentStatus where a competitor quote adjustment is in its life cycle.
type CompetitorQuoteAdjustmentStatus string

const (
	CompetitorQuoteAdjustmentStatusIdle     CompetitorQuoteAdjustmentStatus = "idle"
	CompetitorQuoteAdjustmentStatusWarming  CompetitorQuoteAdjustmentStatus = "warming"
	CompetitorQuoteAdjustmentStatusReady    CompetitorQuoteAdjustmentStatus = "ready"
	CompetitorQuoteAdjustmentStatusDraining CompetitorQuoteAdjustmentStatus = "draining"
	CompetitorQuoteAdjustmentStatusStopped  CompetitorQuoteAdjustmentStatus = "stopped"
)

// CompetitorQuoteAdjustment is a competitor quote adjustment as the competitor quote team keeps it.
type CompetitorQuoteAdjustment struct {
	Code       string
	Name       string
	Threshold  float64
	Reviewer   string
	MarginRate float64
	Source     string
	Attempts   int
	Cost       float64
	WindowDays int
	Pinned     bool
	Status     CompetitorQuoteAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteAdjustment) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteAdjustmentStatusStopped:
		return true
	}
	return false
}

func (c *CompetitorQuoteAdjustment) CanMoveTo(next CompetitorQuoteAdjustmentStatus) bool {
	switch c.Status {
	case CompetitorQuoteAdjustmentStatusIdle:
		return next == CompetitorQuoteAdjustmentStatusReady
	case CompetitorQuoteAdjustmentStatusWarming:
		return next == CompetitorQuoteAdjustmentStatusReady
	case CompetitorQuoteAdjustmentStatusReady:
		switch next {
		case CompetitorQuoteAdjustmentStatusDraining:
			return true
		}
		return false
	case CompetitorQuoteAdjustmentStatusDraining:
		return next == CompetitorQuoteAdjustmentStatusStopped
	}
	return false
}

func (c *CompetitorQuoteAdjustment) MoveTo(next CompetitorQuoteAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteAdjustment) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CompetitorQuoteAdjustment) EffectiveExposure() float64 {
	return math.Round(c.MarginRate*c.Cost*100) / 100
}

func (c *CompetitorQuoteAdjustment) Copy() *CompetitorQuoteAdjustment {
	return &CompetitorQuoteAdjustment{
		Code:       c.Code,
		Name:       c.Name,
		Threshold:  c.Threshold,
		Reviewer:   c.Reviewer,
		MarginRate: c.MarginRate,
		Source:     c.Source,
		Attempts:   c.Attempts,
		Cost:       c.Cost,
		WindowDays: c.WindowDays,
		Pinned:     c.Pinned,
		Status:     c.Status,
	}
}

func (c *CompetitorQuoteAdjustment) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCompetitorQuoteAdjustment starts a competitor quote adjustment in status idle.
func NewCompetitorQuoteAdjustment(code string, name string) *CompetitorQuoteAdjustment {
	return &CompetitorQuoteAdjustment{
		Code:       code,
		Name:       name,
		Threshold:  0.0,
		Reviewer:   "",
		MarginRate: 0.0,
		Source:     "",
		Attempts:   0,
		Cost:       0.0,
		WindowDays: 0,
		Pinned:     false,
		Status:     CompetitorQuoteAdjustmentStatusIdle,
	}
}

// CompetitorQuoteAdjustmentStore keeps competitor quote adjustments by code.
type CompetitorQuoteAdjustmentStore interface {
	Find(code string) (*CompetitorQuoteAdjustment, bool)
	Save(item *CompetitorQuoteAdjustment)
	Remove(code string) bool
	List() []*CompetitorQuoteAdjustment
}

// MemoryCompetitorQuoteAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteAdjustmentStore struct {
	Items map[string]*CompetitorQuoteAdjustment
	Order []string
}

var _ CompetitorQuoteAdjustmentStore = (*MemoryCompetitorQuoteAdjustmentStore)(nil)

func (m *MemoryCompetitorQuoteAdjustmentStore) Find(code string) (*CompetitorQuoteAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteAdjustmentStore) Save(item *CompetitorQuoteAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteAdjustmentStore) List() []*CompetitorQuoteAdjustment {
	out := []*CompetitorQuoteAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteAdjustmentStore() CompetitorQuoteAdjustmentStore {
	return &MemoryCompetitorQuoteAdjustmentStore{
		Items: map[string]*CompetitorQuoteAdjustment{},
		Order: []string{},
	}
}

// CachedCompetitorQuoteAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteAdjustmentStore struct {
	Inner  CompetitorQuoteAdjustmentStore
	Cache  *cache.TTLCache[*CompetitorQuoteAdjustment]
	Hits   int
	Misses int
}

var _ CompetitorQuoteAdjustmentStore = (*CachedCompetitorQuoteAdjustmentStore)(nil)

func (c *CachedCompetitorQuoteAdjustmentStore) Find(code string) (*CompetitorQuoteAdjustment, bool) {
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

func (c *CachedCompetitorQuoteAdjustmentStore) Save(item *CompetitorQuoteAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteAdjustmentStore) List() []*CompetitorQuoteAdjustment {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteAdjustmentStore(inner CompetitorQuoteAdjustmentStore, ttl int, clockValue clock.Clock) CompetitorQuoteAdjustmentStore {
	return &CachedCompetitorQuoteAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteAdjustmentQuery selects competitor quote adjustments. Empty fields match all.
type CompetitorQuoteAdjustmentQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (c *CompetitorQuoteAdjustmentQuery) Matches(item *CompetitorQuoteAdjustment) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.MarginRate < c.MinMarginRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteAdjustmentQuery) Apply(items []*CompetitorQuoteAdjustment) []*CompetitorQuoteAdjustment {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteAdjustment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteAdjustments(store CompetitorQuoteAdjustmentStore, query *CompetitorQuoteAdjustmentQuery) []*CompetitorQuoteAdjustment {
	return query.Apply(store.List())
}

// CompetitorQuoteAdjustmentView how screens and exports show a competitor quote adjustment.
type CompetitorQuoteAdjustmentView struct {
	Code          string
	Name          string
	ThresholdText string
	Reviewer      string
	MarginRate    string
	Source        string
	Attempts      string
	CostText      string
	WindowDays    string
	PinnedText    string
	StatusLabel   string
}

func ToCompetitorQuoteAdjustmentView(item *CompetitorQuoteAdjustment) *CompetitorQuoteAdjustmentView {
	return &CompetitorQuoteAdjustmentView{
		Code:          item.Code,
		Name:          item.Name,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Reviewer:      item.Reviewer,
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Source:        text.Truncate(item.Source, 80),
		Attempts:      strconv.Itoa(item.Attempts),
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		WindowDays:    strconv.Itoa(item.WindowDays),
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteAdjustmentViews(items []*CompetitorQuoteAdjustment) []*CompetitorQuoteAdjustmentView {
	views := []*CompetitorQuoteAdjustmentView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteAdjustmentView(item))
	}
	return views
}

func SumCompetitorQuoteAdjustmentView(view *CompetitorQuoteAdjustmentView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedThreshold + parsedMarginRate + float64(parsedAttempts), nil
}

// CompetitorQuoteAdjustmentReport totals of competitor quote adjustments by source.
type CompetitorQuoteAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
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

func BuildCompetitorQuoteAdjustmentReport(title string, items []*CompetitorQuoteAdjustment, clockValue clock.Clock) *CompetitorQuoteAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &CompetitorQuoteAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteAdjustmentBudgetFit counts how many amounts fit in a budget of 4789.0, in order.
func CompetitorQuoteAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4789.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCompetitorQuoteAdjustment names the band a competitor quote adjustment score falls in.
func ClassifyCompetitorQuoteAdjustment(score float64) string {
	if score < 9.7 {
		return "ok"
	}
	if score < 12.5 {
		return "low"
	}
	if score < 65.7 {
		return "medium"
	}
	return "elevated"
}

// NormalizeCompetitorQuoteAdjustmentCode puts a competitor quote adjustment code in its canonical CQA- form.
func NormalizeCompetitorQuoteAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQA-") {
		return clean
	}
	return fmt.Sprintf("CQA-%v", strings.ReplaceAll(clean, " ", "-"))
}
