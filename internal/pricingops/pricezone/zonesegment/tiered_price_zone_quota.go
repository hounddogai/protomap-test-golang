package zonesegment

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

// TieredPriceZoneQuotaStatus where a tiered price zone quota is in its life cycle.
type TieredPriceZoneQuotaStatus string

const (
	TieredPriceZoneQuotaStatusDraft     TieredPriceZoneQuotaStatus = "draft"
	TieredPriceZoneQuotaStatusPending   TieredPriceZoneQuotaStatus = "pending"
	TieredPriceZoneQuotaStatusActive    TieredPriceZoneQuotaStatus = "active"
	TieredPriceZoneQuotaStatusSuspended TieredPriceZoneQuotaStatus = "suspended"
	TieredPriceZoneQuotaStatusClosed    TieredPriceZoneQuotaStatus = "closed"
)

// TieredPriceZoneQuota is a tiered price zone quota. Its code is unique within a tenant.
type TieredPriceZoneQuota struct {
	Code       string
	Label      string
	Sequence   int
	Timezone   string
	MarginRate float64
	Pinned     bool
	Status     TieredPriceZoneQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpzq *TieredPriceZoneQuota) IsTerminal() bool {
	switch tpzq.Status {
	case TieredPriceZoneQuotaStatusClosed:
		return true
	}
	return false
}

func (tpzq *TieredPriceZoneQuota) CanMoveTo(next TieredPriceZoneQuotaStatus) bool {
	switch tpzq.Status {
	case TieredPriceZoneQuotaStatusDraft:
		switch next {
		case TieredPriceZoneQuotaStatusActive:
			return true
		}
		return false
	case TieredPriceZoneQuotaStatusPending:
		return next == TieredPriceZoneQuotaStatusSuspended || next == TieredPriceZoneQuotaStatusClosed
	case TieredPriceZoneQuotaStatusActive:
		return next == TieredPriceZoneQuotaStatusClosed
	case TieredPriceZoneQuotaStatusSuspended:
		return next == TieredPriceZoneQuotaStatusClosed
	}
	return false
}

func (tpzq *TieredPriceZoneQuota) MoveTo(next TieredPriceZoneQuotaStatus) error {
	if !tpzq.CanMoveTo(next) {
		return fmt.Errorf("tiered price zone quota %v cannot move from %v to %v", tpzq.Code, tpzq.Status, next)
	}
	tpzq.Status = next
	return nil
}

func (tpzq *TieredPriceZoneQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", tpzq.Code, tpzq.Label)
}

func (tpzq *TieredPriceZoneQuota) AdjustedLoad() float64 {
	return math.Round((tpzq.MarginRate+float64(tpzq.Sequence))*100) / 100
}

func (tpzq *TieredPriceZoneQuota) Copy() *TieredPriceZoneQuota {
	return &TieredPriceZoneQuota{
		Code:       tpzq.Code,
		Label:      tpzq.Label,
		Sequence:   tpzq.Sequence,
		Timezone:   tpzq.Timezone,
		MarginRate: tpzq.MarginRate,
		Pinned:     tpzq.Pinned,
		Status:     tpzq.Status,
	}
}

func (tpzq *TieredPriceZoneQuota) GroupKey() string {
	return text.Normalize(tpzq.Label)
}

// NewTieredPriceZoneQuota starts a tiered price zone quota in status draft.
func NewTieredPriceZoneQuota(code string, label string) *TieredPriceZoneQuota {
	return &TieredPriceZoneQuota{
		Code:       code,
		Label:      label,
		Sequence:   0,
		Timezone:   "",
		MarginRate: 0.0,
		Pinned:     false,
		Status:     TieredPriceZoneQuotaStatusDraft,
	}
}

// TieredPriceZoneQuotaStore keeps tiered price zone quotas by code.
type TieredPriceZoneQuotaStore interface {
	Find(code string) (*TieredPriceZoneQuota, bool)
	Save(item *TieredPriceZoneQuota)
	Remove(code string) bool
	List() []*TieredPriceZoneQuota
}

// MemoryTieredPriceZoneQuotaStore keeps records in memory, in the order they were first saved.
type MemoryTieredPriceZoneQuotaStore struct {
	Items map[string]*TieredPriceZoneQuota
	Order []string
}

var _ TieredPriceZoneQuotaStore = (*MemoryTieredPriceZoneQuotaStore)(nil)

func (m *MemoryTieredPriceZoneQuotaStore) Find(code string) (*TieredPriceZoneQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPriceZoneQuotaStore) Save(item *TieredPriceZoneQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPriceZoneQuotaStore) Remove(code string) bool {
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

func (m *MemoryTieredPriceZoneQuotaStore) List() []*TieredPriceZoneQuota {
	out := []*TieredPriceZoneQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPriceZoneQuotaStore() TieredPriceZoneQuotaStore {
	return &MemoryTieredPriceZoneQuotaStore{Items: map[string]*TieredPriceZoneQuota{}, Order: []string{}}
}

// CachedTieredPriceZoneQuotaStore serves reads from a short-lived cache in front of another store.
type CachedTieredPriceZoneQuotaStore struct {
	Inner  TieredPriceZoneQuotaStore
	Cache  *cache.TTLCache[*TieredPriceZoneQuota]
	Hits   int
	Misses int
}

var _ TieredPriceZoneQuotaStore = (*CachedTieredPriceZoneQuotaStore)(nil)

func (c *CachedTieredPriceZoneQuotaStore) Find(code string) (*TieredPriceZoneQuota, bool) {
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

func (c *CachedTieredPriceZoneQuotaStore) Save(item *TieredPriceZoneQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPriceZoneQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPriceZoneQuotaStore) List() []*TieredPriceZoneQuota {
	return c.Inner.List()
}

func NewCachedTieredPriceZoneQuotaStore(inner TieredPriceZoneQuotaStore, ttl int, clockValue clock.Clock) TieredPriceZoneQuotaStore {
	return &CachedTieredPriceZoneQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPriceZoneQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPriceZoneQuotaQuery selects tiered price zone quotas. Empty fields match all.
type TieredPriceZoneQuotaQuery struct {
	Label       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (tpzqq *TieredPriceZoneQuotaQuery) Matches(item *TieredPriceZoneQuota) bool {
	if tpzqq.Label != "" && text.Normalize(item.Label) != text.Normalize(tpzqq.Label) {
		return false
	}
	if item.Sequence < tpzqq.MinSequence {
		return false
	}
	if len(tpzqq.Statuses) > 0 && !slices.Contains(tpzqq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpzqq *TieredPriceZoneQuotaQuery) Apply(items []*TieredPriceZoneQuota) []*TieredPriceZoneQuota {
	matched := collections.Filter(items, func(candidate *TieredPriceZoneQuota) bool { return tpzqq.Matches(candidate) })
	if tpzqq.Limit > 0 && len(matched) > tpzqq.Limit {
		return collections.Take(matched, tpzqq.Limit)
	}
	return matched
}

func FindTieredPriceZoneQuotas(store TieredPriceZoneQuotaStore, query *TieredPriceZoneQuotaQuery) []*TieredPriceZoneQuota {
	return query.Apply(store.List())
}

// TieredPriceZoneQuotaModifier is one step of the tiered price zone quota calculation.
type TieredPriceZoneQuotaModifier interface {
	Describe() string
	Adjust(item *TieredPriceZoneQuota, value float64) float64
}

type RoundingTieredPriceZoneQuotaAdjuster struct {
	Step float64
}

var _ TieredPriceZoneQuotaModifier = (*RoundingTieredPriceZoneQuotaAdjuster)(nil)

func (r *RoundingTieredPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredPriceZoneQuotaAdjuster) Adjust(item *TieredPriceZoneQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentTieredPriceZoneQuotaAdjuster struct {
	Percent float64
}

var _ TieredPriceZoneQuotaModifier = (*PercentTieredPriceZoneQuotaAdjuster)(nil)

func (p *PercentTieredPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredPriceZoneQuotaAdjuster) Adjust(item *TieredPriceZoneQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredTieredPriceZoneQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredPriceZoneQuotaModifier = (*TieredTieredPriceZoneQuotaAdjuster)(nil)

func (ttpzqa *TieredTieredPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttpzqa.Bounds))
}

func (ttpzqa *TieredTieredPriceZoneQuotaAdjuster) Adjust(item *TieredPriceZoneQuota, value float64) float64 {
	for index := range len(ttpzqa.Bounds) {
		if value <= ttpzqa.Bounds[index] && index < len(ttpzqa.Rates) {
			return value * ttpzqa.Rates[index]
		}
	}
	return value
}

type FlaggedTieredPriceZoneQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredPriceZoneQuotaModifier = (*FlaggedTieredPriceZoneQuotaAdjuster)(nil)

func (f *FlaggedTieredPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredPriceZoneQuotaAdjuster) Adjust(item *TieredPriceZoneQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapTieredPriceZoneQuotaAdjuster struct {
	Cap float64
}

var _ TieredPriceZoneQuotaModifier = (*CapTieredPriceZoneQuotaAdjuster)(nil)

func (c *CapTieredPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredPriceZoneQuotaAdjuster) Adjust(item *TieredPriceZoneQuota, value float64) float64 {
	return min(value, c.Cap)
}

// TieredPriceZoneQuotaEngine runs the tiered price zone quota steps in order and keeps a trace of each.
type TieredPriceZoneQuotaEngine struct {
	Steps   []TieredPriceZoneQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpzqe *TieredPriceZoneQuotaEngine) Evaluate(item *TieredPriceZoneQuota) float64 {
	current := item.AdjustedLoad()
	tpzqe.Trace = []string{}
	for _, step := range tpzqe.Steps {
		next := step.Adjust(item, current)
		tpzqe.Trace = append(tpzqe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tpzqe.Floor, tpzqe.Ceiling)
}

func (tpzqe *TieredPriceZoneQuotaEngine) Explain() string {
	return strings.Join(tpzqe.Trace, "\n")
}

func (tpzqe *TieredPriceZoneQuotaEngine) EvaluateAll(items []*TieredPriceZoneQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpzqe.Evaluate(item)
	}
	return results
}

func DefaultTieredPriceZoneQuotaEngine(flagsValue *flags.Registry) *TieredPriceZoneQuotaEngine {
	return &TieredPriceZoneQuotaEngine{
		Steps: []TieredPriceZoneQuotaModifier{
			&RoundingTieredPriceZoneQuotaAdjuster{Step: 0.1},
			&PercentTieredPriceZoneQuotaAdjuster{Percent: -20.4},
			&TieredTieredPriceZoneQuotaAdjuster{Bounds: []float64{4859.0, 7777.0}, Rates: []float64{1.08, 1.03}},
			&FlaggedTieredPriceZoneQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-price-zone-quota-legacy",
				Percent: 3.2,
			},
			&CapTieredPriceZoneQuotaAdjuster{Cap: 1002.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 31382.1,
	}
}

// TieredPriceZoneQuotaView how screens and exports show a tiered price zone quota.
type TieredPriceZoneQuotaView struct {
	Code           string
	LabelText      string
	Sequence       string
	Timezone       string
	MarginRateText string
	Pinned         string
	StatusLabel    string
}

func ToTieredPriceZoneQuotaView(item *TieredPriceZoneQuota) *TieredPriceZoneQuotaView {
	return &TieredPriceZoneQuotaView{
		Code:           item.Code,
		LabelText:      text.Truncate(item.Label, 64),
		Sequence:       strconv.Itoa(item.Sequence),
		Timezone:       item.Timezone,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Pinned:         fmt.Sprintf("%v", item.Pinned),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToTieredPriceZoneQuotaViews(items []*TieredPriceZoneQuota) []*TieredPriceZoneQuotaView {
	views := []*TieredPriceZoneQuotaView{}
	for _, item := range items {
		views = append(views, ToTieredPriceZoneQuotaView(item))
	}
	return views
}

func SumTieredPriceZoneQuotaView(view *TieredPriceZoneQuotaView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedSequence) + parsedMarginRate, nil
}

// TieredPriceZoneQuotaReport totals of tiered price zone quotas by label.
type TieredPriceZoneQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tpzqr *TieredPriceZoneQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tpzqr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tpzqr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tpzqr *TieredPriceZoneQuotaReport) Render() string {
	tableValue := table.NewTable(tpzqr.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tpzqr.Totals)) {
		total := tpzqr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tpzqr.Totals)) {
		total := tpzqr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tpzqr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredPriceZoneQuotaReport(title string, items []*TieredPriceZoneQuota, clockValue clock.Clock) *TieredPriceZoneQuotaReport {
	groups := collections.GroupBy(items, func(entry *TieredPriceZoneQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredPriceZoneQuota) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredPriceZoneQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeTieredPriceZoneQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// TieredPriceZoneQuotaBudgetFit counts how many amounts fit in a budget of 37998.0, in order.
func TieredPriceZoneQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 37998.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
