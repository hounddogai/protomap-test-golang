package disputeplan

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeMetricStatus where a dispute metric is in its life cycle.
type DisputeMetricStatus string

const (
	DisputeMetricStatusCreated   DisputeMetricStatus = "created"
	DisputeMetricStatusValidated DisputeMetricStatus = "validated"
	DisputeMetricStatusPublished DisputeMetricStatus = "published"
	DisputeMetricStatusRetired   DisputeMetricStatus = "retired"
)

// DisputeMetric is a dispute metric as the dispute team keeps it.
type DisputeMetric struct {
	Code      string
	Name      string
	PromoCode string
	SKU       string
	StoreID   string
	Score     float64
	Status    DisputeMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeMetric) IsTerminal() bool {
	switch d.Status {
	case DisputeMetricStatusRetired:
		return true
	}
	return false
}

func (d *DisputeMetric) CanMoveTo(next DisputeMetricStatus) bool {
	switch d.Status {
	case DisputeMetricStatusCreated:
		switch next {
		case DisputeMetricStatusPublished:
			return true
		}
		return false
	case DisputeMetricStatusValidated:
		switch next {
		case DisputeMetricStatusPublished, DisputeMetricStatusRetired:
			return true
		}
		return false
	case DisputeMetricStatusPublished:
		switch next {
		case DisputeMetricStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeMetric) MoveTo(next DisputeMetricStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute metric %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeMetric) Label() string {
	return fmt.Sprintf("%v %v", "dispute metric", d.Code)
}

func (d *DisputeMetric) MeasuredValue() float64 {
	return d.Score
}

func (d *DisputeMetric) Copy() *DisputeMetric {
	return &DisputeMetric{
		Code:      d.Code,
		Name:      d.Name,
		PromoCode: d.PromoCode,
		SKU:       d.SKU,
		StoreID:   d.StoreID,
		Score:     d.Score,
		Status:    d.Status,
	}
}

func (d *DisputeMetric) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDisputeMetric starts a dispute metric in status created.
func NewDisputeMetric(code string, name string) *DisputeMetric {
	return &DisputeMetric{
		Code:      code,
		Name:      name,
		PromoCode: "",
		SKU:       "",
		StoreID:   "",
		Score:     0.0,
		Status:    DisputeMetricStatusCreated,
	}
}

// DisputeMetricStore keeps dispute metrics by code.
type DisputeMetricStore interface {
	Find(code string) (*DisputeMetric, bool)
	Save(item *DisputeMetric)
	Remove(code string) bool
	List() []*DisputeMetric
}

// MemoryDisputeMetricStore keeps records in memory, in the order they were first saved.
type MemoryDisputeMetricStore struct {
	Items map[string]*DisputeMetric
	Order []string
}

var _ DisputeMetricStore = (*MemoryDisputeMetricStore)(nil)

func (m *MemoryDisputeMetricStore) Find(code string) (*DisputeMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeMetricStore) Save(item *DisputeMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeMetricStore) Remove(code string) bool {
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

func (m *MemoryDisputeMetricStore) List() []*DisputeMetric {
	out := []*DisputeMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeMetricStore() DisputeMetricStore {
	return &MemoryDisputeMetricStore{Items: map[string]*DisputeMetric{}, Order: []string{}}
}

// CachedDisputeMetricStore serves reads from a short-lived cache in front of another store.
type CachedDisputeMetricStore struct {
	Inner  DisputeMetricStore
	Cache  *cache.TTLCache[*DisputeMetric]
	Hits   int
	Misses int
}

var _ DisputeMetricStore = (*CachedDisputeMetricStore)(nil)

func (c *CachedDisputeMetricStore) Find(code string) (*DisputeMetric, bool) {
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

func (c *CachedDisputeMetricStore) Save(item *DisputeMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeMetricStore) List() []*DisputeMetric {
	return c.Inner.List()
}

func NewCachedDisputeMetricStore(inner DisputeMetricStore, ttl int, clockValue clock.Clock) DisputeMetricStore {
	return &CachedDisputeMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeMetricQuery selects dispute metrics. Empty fields match all.
type DisputeMetricQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (d *DisputeMetricQuery) Matches(item *DisputeMetric) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.Score < d.MinScore {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeMetricQuery) Apply(items []*DisputeMetric) []*DisputeMetric {
	matched := collections.Filter(items, func(candidate *DisputeMetric) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeMetrics(store DisputeMetricStore, query *DisputeMetricQuery) []*DisputeMetric {
	return query.Apply(store.List())
}

// DisputeMetricAdjuster is one step of the dispute metric calculation.
type DisputeMetricAdjuster interface {
	Describe() string
	Adjust(item *DisputeMetric, value float64) float64
}

type CapDisputeMetricAdjuster struct {
	Cap float64
}

var _ DisputeMetricAdjuster = (*CapDisputeMetricAdjuster)(nil)

func (c *CapDisputeMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeMetricAdjuster) Adjust(item *DisputeMetric, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDisputeMetricAdjuster struct {
	Step float64
}

var _ DisputeMetricAdjuster = (*RoundingDisputeMetricAdjuster)(nil)

func (r *RoundingDisputeMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeMetricAdjuster) Adjust(item *DisputeMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumDisputeMetricAdjuster struct {
	Minimum float64
}

var _ DisputeMetricAdjuster = (*MinimumDisputeMetricAdjuster)(nil)

func (m *MinimumDisputeMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDisputeMetricAdjuster) Adjust(item *DisputeMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type DisputeMetricScoreOffsetAdjuster struct {
	Weight float64
}

var _ DisputeMetricAdjuster = (*DisputeMetricScoreOffsetAdjuster)(nil)

func (d *DisputeMetricScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", d.Weight)
}

func (d *DisputeMetricScoreOffsetAdjuster) Adjust(item *DisputeMetric, value float64) float64 {
	return value + item.Score*d.Weight
}

// DisputeMetricEngine runs the dispute metric steps in order and keeps a trace of each.
type DisputeMetricEngine struct {
	Steps   []DisputeMetricAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeMetricEngine) Evaluate(item *DisputeMetric) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeMetricEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeMetricEngine) EvaluateAll(items []*DisputeMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeMetricEngine() *DisputeMetricEngine {
	return &DisputeMetricEngine{
		Steps: []DisputeMetricAdjuster{
			&CapDisputeMetricAdjuster{Cap: 27292.0},
			&RoundingDisputeMetricAdjuster{Step: 1.0},
			&MinimumDisputeMetricAdjuster{Minimum: 21.4},
			&DisputeMetricScoreOffsetAdjuster{Weight: 0.65},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 48666.7,
	}
}

// DisputeMetricView how screens and exports show a dispute metric.
type DisputeMetricView struct {
	Code          string
	NameText      string
	PromoCodeText string
	SKU           string
	StoreID       string
	Score         string
	StatusLabel   string
}

func ToDisputeMetricView(item *DisputeMetric) *DisputeMetricView {
	return &DisputeMetricView{
		Code:          item.Code,
		NameText:      item.Name,
		PromoCodeText: item.PromoCode,
		SKU:           text.Truncate(item.SKU, 80),
		StoreID:       text.Truncate(item.StoreID, 40),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeMetricViews(items []*DisputeMetric) []*DisputeMetricView {
	views := []*DisputeMetricView{}
	for _, item := range items {
		views = append(views, ToDisputeMetricView(item))
	}
	return views
}

func SumDisputeMetricView(view *DisputeMetricView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func DisputeMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DisputeMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
