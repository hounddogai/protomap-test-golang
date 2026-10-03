// Package summary holds the lenient payout hold summary records of marketplace's payout hold work, and the
// rules, stores, and calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientPayoutHoldSummaryStatus where a lenient payout hold summary is in its life cycle.
type LenientPayoutHoldSummaryStatus string

const (
	LenientPayoutHoldSummaryStatusIdle     LenientPayoutHoldSummaryStatus = "idle"
	LenientPayoutHoldSummaryStatusWarming  LenientPayoutHoldSummaryStatus = "warming"
	LenientPayoutHoldSummaryStatusReady    LenientPayoutHoldSummaryStatus = "ready"
	LenientPayoutHoldSummaryStatusDraining LenientPayoutHoldSummaryStatus = "draining"
	LenientPayoutHoldSummaryStatusStopped  LenientPayoutHoldSummaryStatus = "stopped"
)

// LenientPayoutHoldSummary is the record of a lenient payout hold summary and its current status.
type LenientPayoutHoldSummary struct {
	Code     string
	Title    string
	StartsAt int
	Attempts int
	Checksum string
	Region   string
	Status   LenientPayoutHoldSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPayoutHoldSummary) IsTerminal() bool {
	switch l.Status {
	case LenientPayoutHoldSummaryStatusStopped:
		return true
	}
	return false
}

func (l *LenientPayoutHoldSummary) CanMoveTo(next LenientPayoutHoldSummaryStatus) bool {
	switch l.Status {
	case LenientPayoutHoldSummaryStatusIdle:
		switch next {
		case LenientPayoutHoldSummaryStatusWarming, LenientPayoutHoldSummaryStatusDraining:
			return true
		}
		return false
	case LenientPayoutHoldSummaryStatusWarming:
		switch next {
		case LenientPayoutHoldSummaryStatusReady, LenientPayoutHoldSummaryStatusDraining:
			return true
		}
		return false
	case LenientPayoutHoldSummaryStatusReady:
		switch next {
		case LenientPayoutHoldSummaryStatusStopped:
			return true
		}
		return false
	case LenientPayoutHoldSummaryStatusDraining:
		switch next {
		case LenientPayoutHoldSummaryStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LenientPayoutHoldSummary) MoveTo(next LenientPayoutHoldSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient payout hold summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientPayoutHoldSummary) Label() string {
	return fmt.Sprintf("%v %v", "lenient payout hold summary", l.Code)
}

func (l *LenientPayoutHoldSummary) AdjustedValue() float64 {
	return math.Round((float64(l.Attempts)-float64(l.StartsAt))*100) / 100
}

func (l *LenientPayoutHoldSummary) Copy() *LenientPayoutHoldSummary {
	return &LenientPayoutHoldSummary{
		Code:     l.Code,
		Title:    l.Title,
		StartsAt: l.StartsAt,
		Attempts: l.Attempts,
		Checksum: l.Checksum,
		Region:   l.Region,
		Status:   l.Status,
	}
}

func (l *LenientPayoutHoldSummary) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLenientPayoutHoldSummary starts a lenient payout hold summary in status idle.
func NewLenientPayoutHoldSummary(code string, title string) *LenientPayoutHoldSummary {
	return &LenientPayoutHoldSummary{
		Code:     code,
		Title:    title,
		StartsAt: 0,
		Attempts: 0,
		Checksum: "",
		Region:   "",
		Status:   LenientPayoutHoldSummaryStatusIdle,
	}
}

// LenientPayoutHoldSummaryStore keeps lenient payout hold summaries by code.
type LenientPayoutHoldSummaryStore interface {
	Find(code string) (*LenientPayoutHoldSummary, bool)
	Save(item *LenientPayoutHoldSummary)
	Remove(code string) bool
	List() []*LenientPayoutHoldSummary
}

// MemoryLenientPayoutHoldSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLenientPayoutHoldSummaryStore struct {
	Items map[string]*LenientPayoutHoldSummary
	Order []string
}

var _ LenientPayoutHoldSummaryStore = (*MemoryLenientPayoutHoldSummaryStore)(nil)

func (m *MemoryLenientPayoutHoldSummaryStore) Find(code string) (*LenientPayoutHoldSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPayoutHoldSummaryStore) Save(item *LenientPayoutHoldSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPayoutHoldSummaryStore) Remove(code string) bool {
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

func (m *MemoryLenientPayoutHoldSummaryStore) List() []*LenientPayoutHoldSummary {
	out := []*LenientPayoutHoldSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPayoutHoldSummaryStore() LenientPayoutHoldSummaryStore {
	return &MemoryLenientPayoutHoldSummaryStore{
		Items: map[string]*LenientPayoutHoldSummary{},
		Order: []string{},
	}
}

// CachedLenientPayoutHoldSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLenientPayoutHoldSummaryStore struct {
	Inner  LenientPayoutHoldSummaryStore
	Cache  *cache.TTLCache[*LenientPayoutHoldSummary]
	Hits   int
	Misses int
}

var _ LenientPayoutHoldSummaryStore = (*CachedLenientPayoutHoldSummaryStore)(nil)

func (c *CachedLenientPayoutHoldSummaryStore) Find(code string) (*LenientPayoutHoldSummary, bool) {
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

func (c *CachedLenientPayoutHoldSummaryStore) Save(item *LenientPayoutHoldSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPayoutHoldSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPayoutHoldSummaryStore) List() []*LenientPayoutHoldSummary {
	return c.Inner.List()
}

func NewCachedLenientPayoutHoldSummaryStore(inner LenientPayoutHoldSummaryStore, ttl int, clockValue clock.Clock) LenientPayoutHoldSummaryStore {
	return &CachedLenientPayoutHoldSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPayoutHoldSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPayoutHoldSummaryQuery selects lenient payout hold summaries. Empty fields match all.
type LenientPayoutHoldSummaryQuery struct {
	Region      string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (l *LenientPayoutHoldSummaryQuery) Matches(item *LenientPayoutHoldSummary) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.StartsAt < l.MinStartsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPayoutHoldSummaryQuery) Apply(items []*LenientPayoutHoldSummary) []*LenientPayoutHoldSummary {
	matched := collections.Filter(items, func(candidate *LenientPayoutHoldSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPayoutHoldSummaries(store LenientPayoutHoldSummaryStore, query *LenientPayoutHoldSummaryQuery) []*LenientPayoutHoldSummary {
	return query.Apply(store.List())
}

// LenientPayoutHoldSummaryStep is one step of the lenient payout hold summary calculation.
type LenientPayoutHoldSummaryStep interface {
	Describe() string
	Adjust(item *LenientPayoutHoldSummary, value float64) float64
}

type RegionLenientPayoutHoldSummaryAdjuster struct {
	Factors map[string]float64
}

var _ LenientPayoutHoldSummaryStep = (*RegionLenientPayoutHoldSummaryAdjuster)(nil)

func (r *RegionLenientPayoutHoldSummaryAdjuster) Describe() string {
	return "by region"
}

func (r *RegionLenientPayoutHoldSummaryAdjuster) Adjust(item *LenientPayoutHoldSummary, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type LenientPayoutHoldSummaryAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ LenientPayoutHoldSummaryStep = (*LenientPayoutHoldSummaryAttemptsOffsetAdjuster)(nil)

func (l *LenientPayoutHoldSummaryAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", l.Weight)
}

func (l *LenientPayoutHoldSummaryAttemptsOffsetAdjuster) Adjust(item *LenientPayoutHoldSummary, value float64) float64 {
	return value + float64(item.Attempts)*l.Weight
}

type RoundingLenientPayoutHoldSummaryAdjuster struct {
	Step float64
}

var _ LenientPayoutHoldSummaryStep = (*RoundingLenientPayoutHoldSummaryAdjuster)(nil)

func (r *RoundingLenientPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientPayoutHoldSummaryAdjuster) Adjust(item *LenientPayoutHoldSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLenientPayoutHoldSummaryAdjuster struct {
	Percent float64
}

var _ LenientPayoutHoldSummaryStep = (*PercentLenientPayoutHoldSummaryAdjuster)(nil)

func (p *PercentLenientPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientPayoutHoldSummaryAdjuster) Adjust(item *LenientPayoutHoldSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredLenientPayoutHoldSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientPayoutHoldSummaryStep = (*TieredLenientPayoutHoldSummaryAdjuster)(nil)

func (tlphsa *TieredLenientPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlphsa.Bounds))
}

func (tlphsa *TieredLenientPayoutHoldSummaryAdjuster) Adjust(item *LenientPayoutHoldSummary, value float64) float64 {
	for index := range len(tlphsa.Bounds) {
		if value <= tlphsa.Bounds[index] && index < len(tlphsa.Rates) {
			return value * tlphsa.Rates[index]
		}
	}
	return value
}

type FlaggedLenientPayoutHoldSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientPayoutHoldSummaryStep = (*FlaggedLenientPayoutHoldSummaryAdjuster)(nil)

func (f *FlaggedLenientPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientPayoutHoldSummaryAdjuster) Adjust(item *LenientPayoutHoldSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LenientPayoutHoldSummaryEngine runs the lenient payout hold summary steps in order and keeps a trace of
// each.
type LenientPayoutHoldSummaryEngine struct {
	Steps   []LenientPayoutHoldSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPayoutHoldSummaryEngine) Evaluate(item *LenientPayoutHoldSummary) float64 {
	current := item.AdjustedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientPayoutHoldSummaryEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPayoutHoldSummaryEngine) EvaluateAll(items []*LenientPayoutHoldSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLenientPayoutHoldSummaryEngine(flagsValue *flags.Registry) *LenientPayoutHoldSummaryEngine {
	return &LenientPayoutHoldSummaryEngine{
		Steps: []LenientPayoutHoldSummaryStep{
			&RegionLenientPayoutHoldSummaryAdjuster{Factors: map[string]float64{"north": 1.16, "online": 0.71}},
			&LenientPayoutHoldSummaryAttemptsOffsetAdjuster{Weight: 0.49},
			&RoundingLenientPayoutHoldSummaryAdjuster{Step: 0.5},
			&PercentLenientPayoutHoldSummaryAdjuster{Percent: 3.5},
			&TieredLenientPayoutHoldSummaryAdjuster{
				Bounds: []float64{438.0, 6647.0, 7907.0},
				Rates:  []float64{0.9, 1.08, 0.84},
			},
			&FlaggedLenientPayoutHoldSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-payout-hold-summary-fallback",
				Percent: -5.0,
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 36606.0,
	}
}

// LenientPayoutHoldSummaryView how screens and exports show a lenient payout hold summary.
type LenientPayoutHoldSummaryView struct {
	Code         string
	TitleText    string
	StartsAtText string
	AttemptsText string
	Checksum     string
	Region       string
	StatusLabel  string
}

func ToLenientPayoutHoldSummaryView(item *LenientPayoutHoldSummary) *LenientPayoutHoldSummaryView {
	return &LenientPayoutHoldSummaryView{
		Code:         text.Truncate(item.Code, 80),
		TitleText:    text.Truncate(item.Title, 80),
		StartsAtText: strconv.Itoa(item.StartsAt),
		AttemptsText: strconv.Itoa(item.Attempts),
		Checksum:     item.Checksum,
		Region:       item.Region,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPayoutHoldSummaryViews(items []*LenientPayoutHoldSummary) []*LenientPayoutHoldSummaryView {
	views := []*LenientPayoutHoldSummaryView{}
	for _, item := range items {
		views = append(views, ToLenientPayoutHoldSummaryView(item))
	}
	return views
}

func SumLenientPayoutHoldSummaryView(view *LenientPayoutHoldSummaryView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedAttempts), nil
}

func LenientPayoutHoldSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func MergeLenientPayoutHoldSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyLenientPayoutHoldSummary names the band a lenient payout hold summary score falls in.
func ClassifyLenientPayoutHoldSummary(score float64) string {
	if score < 6.8 {
		return "low"
	}
	if score < 57.3 {
		return "medium"
	}
	if score < 79.2 {
		return "watch"
	}
	if score < 99.8 {
		return "critical"
	}
	return "ok"
}

func LenientPayoutHoldSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
