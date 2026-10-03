// Package adjustment holds the payout hold adjustment records of marketplace's payout hold work, and the
// rules, stores, and calculations around them.
package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldAdjustmentStatus where a payout hold adjustment is in its life cycle.
type PayoutHoldAdjustmentStatus string

const (
	PayoutHoldAdjustmentStatusIdle     PayoutHoldAdjustmentStatus = "idle"
	PayoutHoldAdjustmentStatusWarming  PayoutHoldAdjustmentStatus = "warming"
	PayoutHoldAdjustmentStatusReady    PayoutHoldAdjustmentStatus = "ready"
	PayoutHoldAdjustmentStatusDraining PayoutHoldAdjustmentStatus = "draining"
	PayoutHoldAdjustmentStatusStopped  PayoutHoldAdjustmentStatus = "stopped"
)

// PayoutHoldAdjustment is one payout hold adjustment, with what the planners need to act on it.
type PayoutHoldAdjustment struct {
	Code     string
	Name     string
	Locale   string
	Rate     float64
	Capacity int
	Status   PayoutHoldAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldAdjustment) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldAdjustmentStatusStopped:
		return true
	}
	return false
}

func (p *PayoutHoldAdjustment) CanMoveTo(next PayoutHoldAdjustmentStatus) bool {
	switch p.Status {
	case PayoutHoldAdjustmentStatusIdle:
		switch next {
		case PayoutHoldAdjustmentStatusWarming, PayoutHoldAdjustmentStatusReady:
			return true
		}
		return false
	case PayoutHoldAdjustmentStatusWarming:
		switch next {
		case PayoutHoldAdjustmentStatusReady:
			return true
		}
		return false
	case PayoutHoldAdjustmentStatusReady:
		switch next {
		case PayoutHoldAdjustmentStatusDraining:
			return true
		}
		return false
	case PayoutHoldAdjustmentStatusDraining:
		switch next {
		case PayoutHoldAdjustmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldAdjustment) MoveTo(next PayoutHoldAdjustmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold adjustment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldAdjustment) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PayoutHoldAdjustment) ProjectedVolume() float64 {
	return math.Round((float64(p.Capacity)-p.Rate)*100) / 100
}

func (p *PayoutHoldAdjustment) Copy() *PayoutHoldAdjustment {
	return &PayoutHoldAdjustment{
		Code:     p.Code,
		Name:     p.Name,
		Locale:   p.Locale,
		Rate:     p.Rate,
		Capacity: p.Capacity,
		Status:   p.Status,
	}
}

func (p *PayoutHoldAdjustment) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPayoutHoldAdjustment starts a payout hold adjustment in status idle.
func NewPayoutHoldAdjustment(code string, name string) *PayoutHoldAdjustment {
	return &PayoutHoldAdjustment{
		Code:     code,
		Name:     name,
		Locale:   "",
		Rate:     0.0,
		Capacity: 0,
		Status:   PayoutHoldAdjustmentStatusIdle,
	}
}

// PayoutHoldAdjustmentStore keeps payout hold adjustments by code.
type PayoutHoldAdjustmentStore interface {
	Find(code string) (*PayoutHoldAdjustment, bool)
	Save(item *PayoutHoldAdjustment)
	Remove(code string) bool
	List() []*PayoutHoldAdjustment
}

// MemoryPayoutHoldAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldAdjustmentStore struct {
	Items map[string]*PayoutHoldAdjustment
	Order []string
}

var _ PayoutHoldAdjustmentStore = (*MemoryPayoutHoldAdjustmentStore)(nil)

func (m *MemoryPayoutHoldAdjustmentStore) Find(code string) (*PayoutHoldAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldAdjustmentStore) Save(item *PayoutHoldAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldAdjustmentStore) List() []*PayoutHoldAdjustment {
	out := []*PayoutHoldAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldAdjustmentStore() PayoutHoldAdjustmentStore {
	return &MemoryPayoutHoldAdjustmentStore{Items: map[string]*PayoutHoldAdjustment{}, Order: []string{}}
}

// CachedPayoutHoldAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldAdjustmentStore struct {
	Inner  PayoutHoldAdjustmentStore
	Cache  *cache.TTLCache[*PayoutHoldAdjustment]
	Hits   int
	Misses int
}

var _ PayoutHoldAdjustmentStore = (*CachedPayoutHoldAdjustmentStore)(nil)

func (c *CachedPayoutHoldAdjustmentStore) Find(code string) (*PayoutHoldAdjustment, bool) {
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

func (c *CachedPayoutHoldAdjustmentStore) Save(item *PayoutHoldAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldAdjustmentStore) List() []*PayoutHoldAdjustment {
	return c.Inner.List()
}

func NewCachedPayoutHoldAdjustmentStore(inner PayoutHoldAdjustmentStore, ttl int, clockValue clock.Clock) PayoutHoldAdjustmentStore {
	return &CachedPayoutHoldAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldAdjustment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldAdjustmentQuery selects payout hold adjustments. Empty fields match all.
type PayoutHoldAdjustmentQuery struct {
	Locale   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldAdjustmentQuery) Matches(item *PayoutHoldAdjustment) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldAdjustmentQuery) Apply(items []*PayoutHoldAdjustment) []*PayoutHoldAdjustment {
	matched := collections.Filter(items, func(candidate *PayoutHoldAdjustment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldAdjustments(store PayoutHoldAdjustmentStore, query *PayoutHoldAdjustmentQuery) []*PayoutHoldAdjustment {
	return query.Apply(store.List())
}

// PayoutHoldAdjustmentStep is one step of the payout hold adjustment calculation.
type PayoutHoldAdjustmentStep interface {
	Describe() string
	Adjust(item *PayoutHoldAdjustment, value float64) float64
}

type CapPayoutHoldAdjustmentAdjuster struct {
	Cap float64
}

var _ PayoutHoldAdjustmentStep = (*CapPayoutHoldAdjustmentAdjuster)(nil)

func (c *CapPayoutHoldAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPayoutHoldAdjustmentAdjuster) Adjust(item *PayoutHoldAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPayoutHoldAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldAdjustmentStep = (*TieredPayoutHoldAdjustmentAdjuster)(nil)

func (tphaa *TieredPayoutHoldAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphaa.Bounds))
}

func (tphaa *TieredPayoutHoldAdjustmentAdjuster) Adjust(item *PayoutHoldAdjustment, value float64) float64 {
	for index := range len(tphaa.Bounds) {
		if value <= tphaa.Bounds[index] && index < len(tphaa.Rates) {
			return value * tphaa.Rates[index]
		}
	}
	return value
}

type FlaggedPayoutHoldAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldAdjustmentStep = (*FlaggedPayoutHoldAdjustmentAdjuster)(nil)

func (f *FlaggedPayoutHoldAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldAdjustmentAdjuster) Adjust(item *PayoutHoldAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPayoutHoldAdjustmentAdjuster struct {
	Minimum float64
}

var _ PayoutHoldAdjustmentStep = (*MinimumPayoutHoldAdjustmentAdjuster)(nil)

func (m *MinimumPayoutHoldAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldAdjustmentAdjuster) Adjust(item *PayoutHoldAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PayoutHoldAdjustmentEngine runs the payout hold adjustment steps in order and keeps a trace of each.
type PayoutHoldAdjustmentEngine struct {
	Steps   []PayoutHoldAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldAdjustmentEngine) Run(item *PayoutHoldAdjustment) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldAdjustmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldAdjustmentEngine) EvaluateAll(items []*PayoutHoldAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPayoutHoldAdjustmentEngine(flagsValue *flags.Registry) *PayoutHoldAdjustmentEngine {
	return &PayoutHoldAdjustmentEngine{
		Steps: []PayoutHoldAdjustmentStep{
			&CapPayoutHoldAdjustmentAdjuster{Cap: 26019.0},
			&TieredPayoutHoldAdjustmentAdjuster{Bounds: []float64{761.0, 7138.0}, Rates: []float64{1.01, 0.96}},
			&FlaggedPayoutHoldAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "payout-hold-adjustment-tiered",
				Percent: -2.1,
			},
			&MinimumPayoutHoldAdjustmentAdjuster{Minimum: 2.6},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 97824.6,
	}
}

// PayoutHoldAdjustmentView how screens and exports show a payout hold adjustment.
type PayoutHoldAdjustmentView struct {
	Code        string
	Name        string
	Locale      string
	RateText    string
	Capacity    string
	StatusLabel string
}

func ToPayoutHoldAdjustmentView(item *PayoutHoldAdjustment) *PayoutHoldAdjustmentView {
	return &PayoutHoldAdjustmentView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 40),
		Locale:      item.Locale,
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Capacity:    strconv.Itoa(item.Capacity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldAdjustmentViews(items []*PayoutHoldAdjustment) []*PayoutHoldAdjustmentView {
	views := []*PayoutHoldAdjustmentView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldAdjustmentView(item))
	}
	return views
}

func SumPayoutHoldAdjustmentView(view *PayoutHoldAdjustmentView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedRate + float64(parsedCapacity), nil
}

// ClassifyPayoutHoldAdjustment names the band a payout hold adjustment score falls in.
func ClassifyPayoutHoldAdjustment(score float64) string {
	if score < 28.5 {
		return "high"
	}
	if score < 41.3 {
		return "critical"
	}
	if score < 83.5 {
		return "watch"
	}
	return "low"
}

// PayoutHoldAdjustmentBudgetFit counts how many amounts fit in a budget of 80559.0, in order.
func PayoutHoldAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80559.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePayoutHoldAdjustmentCode puts a payout hold adjustment code in its canonical PHA- form.
func NormalizePayoutHoldAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHA-") {
		return clean
	}
	return fmt.Sprintf("PHA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PayoutHoldAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
