package proposalgroup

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

// DefaultOrderProposalNoticeStatus where a default order proposal notice is in its life cycle.
type DefaultOrderProposalNoticeStatus string

const (
	DefaultOrderProposalNoticeStatusDraft     DefaultOrderProposalNoticeStatus = "draft"
	DefaultOrderProposalNoticeStatusPending   DefaultOrderProposalNoticeStatus = "pending"
	DefaultOrderProposalNoticeStatusActive    DefaultOrderProposalNoticeStatus = "active"
	DefaultOrderProposalNoticeStatusSuspended DefaultOrderProposalNoticeStatus = "suspended"
	DefaultOrderProposalNoticeStatusClosed    DefaultOrderProposalNoticeStatus = "closed"
)

// DefaultOrderProposalNotice is one default order proposal notice, with what the planners need to act on it.
type DefaultOrderProposalNotice struct {
	Code       string
	Name       string
	MarginRate float64
	Category   string
	Rate       float64
	Status     DefaultOrderProposalNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultOrderProposalNotice) IsTerminal() bool {
	switch d.Status {
	case DefaultOrderProposalNoticeStatusClosed:
		return true
	}
	return false
}

func (d *DefaultOrderProposalNotice) CanMoveTo(next DefaultOrderProposalNoticeStatus) bool {
	switch d.Status {
	case DefaultOrderProposalNoticeStatusDraft:
		switch next {
		case DefaultOrderProposalNoticeStatusActive, DefaultOrderProposalNoticeStatusSuspended:
			return true
		}
		return false
	case DefaultOrderProposalNoticeStatusPending:
		return next == DefaultOrderProposalNoticeStatusSuspended || next == DefaultOrderProposalNoticeStatusClosed
	case DefaultOrderProposalNoticeStatusActive:
		return next == DefaultOrderProposalNoticeStatusSuspended || next == DefaultOrderProposalNoticeStatusClosed
	case DefaultOrderProposalNoticeStatusSuspended:
		return next == DefaultOrderProposalNoticeStatusClosed
	}
	return false
}

func (d *DefaultOrderProposalNotice) MoveTo(next DefaultOrderProposalNoticeStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default order proposal notice %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultOrderProposalNotice) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DefaultOrderProposalNotice) ProjectedExposure() float64 {
	return math.Round((d.Rate-d.MarginRate)*100) / 100
}

func (d *DefaultOrderProposalNotice) Copy() *DefaultOrderProposalNotice {
	return &DefaultOrderProposalNotice{
		Code:       d.Code,
		Name:       d.Name,
		MarginRate: d.MarginRate,
		Category:   d.Category,
		Rate:       d.Rate,
		Status:     d.Status,
	}
}

func (d *DefaultOrderProposalNotice) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDefaultOrderProposalNotice starts a default order proposal notice in status draft.
func NewDefaultOrderProposalNotice(code string, name string) *DefaultOrderProposalNotice {
	return &DefaultOrderProposalNotice{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		Category:   "",
		Rate:       0.0,
		Status:     DefaultOrderProposalNoticeStatusDraft,
	}
}

// DefaultOrderProposalNoticeStore keeps default order proposal notices by code.
type DefaultOrderProposalNoticeStore interface {
	Find(code string) (*DefaultOrderProposalNotice, bool)
	Save(item *DefaultOrderProposalNotice)
	Remove(code string) bool
	List() []*DefaultOrderProposalNotice
}

// MemoryDefaultOrderProposalNoticeStore keeps records in memory, in the order they were first saved.
type MemoryDefaultOrderProposalNoticeStore struct {
	Items map[string]*DefaultOrderProposalNotice
	Order []string
}

var _ DefaultOrderProposalNoticeStore = (*MemoryDefaultOrderProposalNoticeStore)(nil)

func (m *MemoryDefaultOrderProposalNoticeStore) Find(code string) (*DefaultOrderProposalNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultOrderProposalNoticeStore) Save(item *DefaultOrderProposalNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultOrderProposalNoticeStore) Remove(code string) bool {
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

func (m *MemoryDefaultOrderProposalNoticeStore) List() []*DefaultOrderProposalNotice {
	out := []*DefaultOrderProposalNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultOrderProposalNoticeStore() DefaultOrderProposalNoticeStore {
	return &MemoryDefaultOrderProposalNoticeStore{
		Items: map[string]*DefaultOrderProposalNotice{},
		Order: []string{},
	}
}

// CachedDefaultOrderProposalNoticeStore serves reads from a short-lived cache in front of another store.
type CachedDefaultOrderProposalNoticeStore struct {
	Inner  DefaultOrderProposalNoticeStore
	Cache  *cache.TTLCache[*DefaultOrderProposalNotice]
	Hits   int
	Misses int
}

var _ DefaultOrderProposalNoticeStore = (*CachedDefaultOrderProposalNoticeStore)(nil)

func (c *CachedDefaultOrderProposalNoticeStore) Find(code string) (*DefaultOrderProposalNotice, bool) {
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

func (c *CachedDefaultOrderProposalNoticeStore) Save(item *DefaultOrderProposalNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultOrderProposalNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultOrderProposalNoticeStore) List() []*DefaultOrderProposalNotice {
	return c.Inner.List()
}

func NewCachedDefaultOrderProposalNoticeStore(inner DefaultOrderProposalNoticeStore, ttl int, clockValue clock.Clock) DefaultOrderProposalNoticeStore {
	return &CachedDefaultOrderProposalNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultOrderProposalNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultOrderProposalNoticeQuery selects default order proposal notices. Empty fields match all.
type DefaultOrderProposalNoticeQuery struct {
	Category      string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (d *DefaultOrderProposalNoticeQuery) Matches(item *DefaultOrderProposalNotice) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.MarginRate < d.MinMarginRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultOrderProposalNoticeQuery) Apply(items []*DefaultOrderProposalNotice) []*DefaultOrderProposalNotice {
	matched := collections.Filter(items, func(candidate *DefaultOrderProposalNotice) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultOrderProposalNotices(store DefaultOrderProposalNoticeStore, query *DefaultOrderProposalNoticeQuery) []*DefaultOrderProposalNotice {
	return query.Apply(store.List())
}

// DefaultOrderProposalNoticeStep is one step of the default order proposal notice calculation.
type DefaultOrderProposalNoticeStep interface {
	Describe() string
	Adjust(item *DefaultOrderProposalNotice, value float64) float64
}

type CapDefaultOrderProposalNoticeAdjuster struct {
	Cap float64
}

var _ DefaultOrderProposalNoticeStep = (*CapDefaultOrderProposalNoticeAdjuster)(nil)

func (c *CapDefaultOrderProposalNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultOrderProposalNoticeAdjuster) Adjust(item *DefaultOrderProposalNotice, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDefaultOrderProposalNoticeAdjuster struct {
	Minimum float64
}

var _ DefaultOrderProposalNoticeStep = (*MinimumDefaultOrderProposalNoticeAdjuster)(nil)

func (m *MinimumDefaultOrderProposalNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultOrderProposalNoticeAdjuster) Adjust(item *DefaultOrderProposalNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingDefaultOrderProposalNoticeAdjuster struct {
	Step float64
}

var _ DefaultOrderProposalNoticeStep = (*RoundingDefaultOrderProposalNoticeAdjuster)(nil)

func (r *RoundingDefaultOrderProposalNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultOrderProposalNoticeAdjuster) Adjust(item *DefaultOrderProposalNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDefaultOrderProposalNoticeAdjuster struct {
	Percent float64
}

var _ DefaultOrderProposalNoticeStep = (*PercentDefaultOrderProposalNoticeAdjuster)(nil)

func (p *PercentDefaultOrderProposalNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultOrderProposalNoticeAdjuster) Adjust(item *DefaultOrderProposalNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultOrderProposalNoticeEngine runs the default order proposal notice steps in order and keeps a trace of
// each.
type DefaultOrderProposalNoticeEngine struct {
	Steps   []DefaultOrderProposalNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultOrderProposalNoticeEngine) Price(item *DefaultOrderProposalNotice) float64 {
	current := item.ProjectedExposure()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultOrderProposalNoticeEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultOrderProposalNoticeEngine) EvaluateAll(items []*DefaultOrderProposalNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultOrderProposalNoticeEngine() *DefaultOrderProposalNoticeEngine {
	return &DefaultOrderProposalNoticeEngine{
		Steps: []DefaultOrderProposalNoticeStep{
			&CapDefaultOrderProposalNoticeAdjuster{Cap: 20967.0},
			&MinimumDefaultOrderProposalNoticeAdjuster{Minimum: 41.0},
			&RoundingDefaultOrderProposalNoticeAdjuster{Step: 1.0},
			&PercentDefaultOrderProposalNoticeAdjuster{Percent: -17.4},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 23253.7,
	}
}

// DefaultOrderProposalNoticeView how screens and exports show a default order proposal notice.
type DefaultOrderProposalNoticeView struct {
	Code        string
	Name        string
	MarginRate  string
	Category    string
	Rate        string
	StatusLabel string
}

func ToDefaultOrderProposalNoticeView(item *DefaultOrderProposalNotice) *DefaultOrderProposalNoticeView {
	return &DefaultOrderProposalNoticeView{
		Code:        text.Truncate(item.Code, 40),
		Name:        item.Name,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Category:    text.Truncate(item.Category, 80),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultOrderProposalNoticeViews(items []*DefaultOrderProposalNotice) []*DefaultOrderProposalNoticeView {
	views := []*DefaultOrderProposalNoticeView{}
	for _, item := range items {
		views = append(views, ToDefaultOrderProposalNoticeView(item))
	}
	return views
}

func SumDefaultOrderProposalNoticeView(view *DefaultOrderProposalNoticeView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedMarginRate + parsedRate, nil
}

// DefaultOrderProposalNoticeReport totals of default order proposal notices by category.
type DefaultOrderProposalNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultOrderProposalNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultOrderProposalNoticeReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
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

func BuildDefaultOrderProposalNoticeReport(title string, items []*DefaultOrderProposalNotice, clockValue clock.Clock) *DefaultOrderProposalNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &DefaultOrderProposalNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DefaultOrderProposalNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeDefaultOrderProposalNotice runs the default retry policy against a probe that succeeds late.
func ProbeDefaultOrderProposalNotice() int {
	policy := retry.DefaultPolicy("default-order-proposal-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
