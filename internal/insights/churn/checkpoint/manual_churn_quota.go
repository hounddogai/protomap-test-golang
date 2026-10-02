package checkpoint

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

// ManualChurnQuotaStatus where a manual churn quota is in its life cycle.
type ManualChurnQuotaStatus string

const (
	ManualChurnQuotaStatusIdle     ManualChurnQuotaStatus = "idle"
	ManualChurnQuotaStatusWarming  ManualChurnQuotaStatus = "warming"
	ManualChurnQuotaStatusReady    ManualChurnQuotaStatus = "ready"
	ManualChurnQuotaStatusDraining ManualChurnQuotaStatus = "draining"
	ManualChurnQuotaStatusStopped  ManualChurnQuotaStatus = "stopped"
)

// ManualChurnQuota is one manual churn quota, with what the planners need to act on it.
type ManualChurnQuota struct {
	Code         string
	Name         string
	VendorID     string
	Ceiling      float64
	Archived     bool
	PackSize     int
	Discount     float64
	ExternalRef  string
	Priority     int
	ReorderPoint int
	MarginRate   float64
	Status       ManualChurnQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualChurnQuota) IsTerminal() bool {
	switch m.Status {
	case ManualChurnQuotaStatusStopped:
		return true
	}
	return false
}

func (m *ManualChurnQuota) CanMoveTo(next ManualChurnQuotaStatus) bool {
	switch m.Status {
	case ManualChurnQuotaStatusIdle:
		switch next {
		case ManualChurnQuotaStatusDraining:
			return true
		}
		return false
	case ManualChurnQuotaStatusWarming:
		switch next {
		case ManualChurnQuotaStatusStopped:
			return true
		}
		return false
	case ManualChurnQuotaStatusReady:
		switch next {
		case ManualChurnQuotaStatusDraining, ManualChurnQuotaStatusStopped:
			return true
		}
		return false
	case ManualChurnQuotaStatusDraining:
		return next == ManualChurnQuotaStatusStopped
	}
	return false
}

func (m *ManualChurnQuota) MoveTo(next ManualChurnQuotaStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual churn quota %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualChurnQuota) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Name)
}

func (m *ManualChurnQuota) WeightedLoad() float64 {
	return math.Round(m.MarginRate*float64(m.ReorderPoint)*100) / 100
}

func (m *ManualChurnQuota) Copy() *ManualChurnQuota {
	return &ManualChurnQuota{
		Code:         m.Code,
		Name:         m.Name,
		VendorID:     m.VendorID,
		Ceiling:      m.Ceiling,
		Archived:     m.Archived,
		PackSize:     m.PackSize,
		Discount:     m.Discount,
		ExternalRef:  m.ExternalRef,
		Priority:     m.Priority,
		ReorderPoint: m.ReorderPoint,
		MarginRate:   m.MarginRate,
		Status:       m.Status,
	}
}

func (m *ManualChurnQuota) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualChurnQuota starts a manual churn quota in status idle.
func NewManualChurnQuota(code string, name string) *ManualChurnQuota {
	return &ManualChurnQuota{
		Code:         code,
		Name:         name,
		VendorID:     "",
		Ceiling:      0.0,
		Archived:     false,
		PackSize:     0,
		Discount:     0.0,
		ExternalRef:  "",
		Priority:     0,
		ReorderPoint: 0,
		MarginRate:   0.0,
		Status:       ManualChurnQuotaStatusIdle,
	}
}

// ManualChurnQuotaStore keeps manual churn quotas by code.
type ManualChurnQuotaStore interface {
	Find(code string) (*ManualChurnQuota, bool)
	Save(item *ManualChurnQuota)
	Remove(code string) bool
	List() []*ManualChurnQuota
}

// MemoryManualChurnQuotaStore keeps records in memory, in the order they were first saved.
type MemoryManualChurnQuotaStore struct {
	Items map[string]*ManualChurnQuota
	Order []string
}

var _ ManualChurnQuotaStore = (*MemoryManualChurnQuotaStore)(nil)

func (m *MemoryManualChurnQuotaStore) Find(code string) (*ManualChurnQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualChurnQuotaStore) Save(item *ManualChurnQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualChurnQuotaStore) Remove(code string) bool {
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

func (m *MemoryManualChurnQuotaStore) List() []*ManualChurnQuota {
	out := []*ManualChurnQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualChurnQuotaStore() ManualChurnQuotaStore {
	return &MemoryManualChurnQuotaStore{Items: map[string]*ManualChurnQuota{}, Order: []string{}}
}

// CachedManualChurnQuotaStore serves reads from a short-lived cache in front of another store.
type CachedManualChurnQuotaStore struct {
	Inner  ManualChurnQuotaStore
	Cache  *cache.TTLCache[*ManualChurnQuota]
	Hits   int
	Misses int
}

var _ ManualChurnQuotaStore = (*CachedManualChurnQuotaStore)(nil)

func (c *CachedManualChurnQuotaStore) Find(code string) (*ManualChurnQuota, bool) {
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

func (c *CachedManualChurnQuotaStore) Save(item *ManualChurnQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualChurnQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualChurnQuotaStore) List() []*ManualChurnQuota {
	return c.Inner.List()
}

func NewCachedManualChurnQuotaStore(inner ManualChurnQuotaStore, ttl int, clockValue clock.Clock) ManualChurnQuotaStore {
	return &CachedManualChurnQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualChurnQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualChurnQuotaQuery selects manual churn quotas. Empty fields match all.
type ManualChurnQuotaQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (m *ManualChurnQuotaQuery) Matches(item *ManualChurnQuota) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.Ceiling < m.MinCeiling {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualChurnQuotaQuery) Apply(items []*ManualChurnQuota) []*ManualChurnQuota {
	matched := collections.Filter(items, func(candidate *ManualChurnQuota) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualChurnQuotas(store ManualChurnQuotaStore, query *ManualChurnQuotaQuery) []*ManualChurnQuota {
	return query.Apply(store.List())
}

// ManualChurnQuotaModifier is one step of the manual churn quota calculation.
type ManualChurnQuotaModifier interface {
	Describe() string
	Adjust(item *ManualChurnQuota, value float64) float64
}

type PercentManualChurnQuotaAdjuster struct {
	Percent float64
}

var _ ManualChurnQuotaModifier = (*PercentManualChurnQuotaAdjuster)(nil)

func (p *PercentManualChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualChurnQuotaAdjuster) Adjust(item *ManualChurnQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapManualChurnQuotaAdjuster struct {
	Cap float64
}

var _ ManualChurnQuotaModifier = (*CapManualChurnQuotaAdjuster)(nil)

func (c *CapManualChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualChurnQuotaAdjuster) Adjust(item *ManualChurnQuota, value float64) float64 {
	return min(value, c.Cap)
}

type ManualChurnQuotaReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ ManualChurnQuotaModifier = (*ManualChurnQuotaReorderPointOffsetAdjuster)(nil)

func (m *ManualChurnQuotaReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", m.Weight)
}

func (m *ManualChurnQuotaReorderPointOffsetAdjuster) Adjust(item *ManualChurnQuota, value float64) float64 {
	return value + float64(item.ReorderPoint)*m.Weight
}

type TieredManualChurnQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualChurnQuotaModifier = (*TieredManualChurnQuotaAdjuster)(nil)

func (tmcqa *TieredManualChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmcqa.Bounds))
}

func (tmcqa *TieredManualChurnQuotaAdjuster) Adjust(item *ManualChurnQuota, value float64) float64 {
	for index := range len(tmcqa.Bounds) {
		if value <= tmcqa.Bounds[index] && index < len(tmcqa.Rates) {
			return value * tmcqa.Rates[index]
		}
	}
	return value
}

type RoundingManualChurnQuotaAdjuster struct {
	Step float64
}

var _ ManualChurnQuotaModifier = (*RoundingManualChurnQuotaAdjuster)(nil)

func (r *RoundingManualChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualChurnQuotaAdjuster) Adjust(item *ManualChurnQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumManualChurnQuotaAdjuster struct {
	Minimum float64
}

var _ ManualChurnQuotaModifier = (*MinimumManualChurnQuotaAdjuster)(nil)

func (m *MinimumManualChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualChurnQuotaAdjuster) Adjust(item *ManualChurnQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ManualChurnQuotaEngine runs the manual churn quota steps in order and keeps a trace of each.
type ManualChurnQuotaEngine struct {
	Steps   []ManualChurnQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualChurnQuotaEngine) Evaluate(item *ManualChurnQuota) float64 {
	current := item.WeightedLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualChurnQuotaEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualChurnQuotaEngine) EvaluateAll(items []*ManualChurnQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualChurnQuotaEngine() *ManualChurnQuotaEngine {
	return &ManualChurnQuotaEngine{
		Steps: []ManualChurnQuotaModifier{
			&PercentManualChurnQuotaAdjuster{Percent: 8.5},
			&CapManualChurnQuotaAdjuster{Cap: 37625.0},
			&ManualChurnQuotaReorderPointOffsetAdjuster{Weight: 0.18},
			&TieredManualChurnQuotaAdjuster{
				Bounds: []float64{3469.0, 3592.0, 7049.0, 7992.0},
				Rates:  []float64{0.87, 0.96, 0.9, 1.06},
			},
			&RoundingManualChurnQuotaAdjuster{Step: 0.5},
			&MinimumManualChurnQuotaAdjuster{Minimum: 44.4},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 77436.7,
	}
}

// ManualChurnQuotaView how screens and exports show a manual churn quota.
type ManualChurnQuotaView struct {
	Code         string
	NameText     string
	VendorID     string
	CeilingText  string
	Archived     string
	PackSize     string
	Discount     string
	ExternalRef  string
	Priority     string
	ReorderPoint string
	MarginRate   string
	StatusLabel  string
}

func ToManualChurnQuotaView(item *ManualChurnQuota) *ManualChurnQuotaView {
	return &ManualChurnQuotaView{
		Code:         text.Truncate(item.Code, 80),
		NameText:     item.Name,
		VendorID:     item.VendorID,
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Archived:     fmt.Sprintf("%v", item.Archived),
		PackSize:     strconv.Itoa(item.PackSize),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ExternalRef:  item.ExternalRef,
		Priority:     strconv.Itoa(item.Priority),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToManualChurnQuotaViews(items []*ManualChurnQuota) []*ManualChurnQuotaView {
	views := []*ManualChurnQuotaView{}
	for _, item := range items {
		views = append(views, ToManualChurnQuotaView(item))
	}
	return views
}

func SumManualChurnQuotaView(view *ManualChurnQuotaView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedCeiling + float64(parsedPackSize) + parsedDiscount, nil
}

// ManualChurnQuotaReport totals of manual churn quotas by name.
type ManualChurnQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualChurnQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualChurnQuotaReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualChurnQuotaReport(title string, items []*ManualChurnQuota, clockValue clock.Clock) *ManualChurnQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &ManualChurnQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ManualChurnQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyManualChurnQuota names the band a manual churn quota score falls in.
func ClassifyManualChurnQuota(score float64) string {
	if score < 58.5 {
		return "elevated"
	}
	if score < 76.6 {
		return "medium"
	}
	if score < 81.5 {
		return "high"
	}
	return "low"
}

func ManualChurnQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
