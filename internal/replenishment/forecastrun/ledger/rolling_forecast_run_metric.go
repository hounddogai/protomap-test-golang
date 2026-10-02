package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingForecastRunMetricStatus where a rolling forecast run metric is in its life cycle.
type RollingForecastRunMetricStatus string

const (
	RollingForecastRunMetricStatusRequested RollingForecastRunMetricStatus = "requested"
	RollingForecastRunMetricStatusGranted   RollingForecastRunMetricStatus = "granted"
	RollingForecastRunMetricStatusRevoked   RollingForecastRunMetricStatus = "revoked"
	RollingForecastRunMetricStatusExpired   RollingForecastRunMetricStatus = "expired"
)

// RollingForecastRunMetric is the record of a rolling forecast run metric and its current status.
type RollingForecastRunMetric struct {
	Code         string
	Label        string
	PromoCode    string
	WindowDays   int
	ExpiresAt    int
	Approved     bool
	DiscountRate float64
	Status       RollingForecastRunMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingForecastRunMetric) IsTerminal() bool {
	switch r.Status {
	case RollingForecastRunMetricStatusExpired:
		return true
	}
	return false
}

func (r *RollingForecastRunMetric) CanMoveTo(next RollingForecastRunMetricStatus) bool {
	switch r.Status {
	case RollingForecastRunMetricStatusRequested:
		switch next {
		case RollingForecastRunMetricStatusRevoked:
			return true
		}
		return false
	case RollingForecastRunMetricStatusGranted:
		return next == RollingForecastRunMetricStatusRevoked || next == RollingForecastRunMetricStatusExpired
	case RollingForecastRunMetricStatusRevoked:
		switch next {
		case RollingForecastRunMetricStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RollingForecastRunMetric) MoveTo(next RollingForecastRunMetricStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling forecast run metric %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RollingForecastRunMetric) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RollingForecastRunMetric) ProjectedTotal() float64 {
	return math.Round((float64(r.ExpiresAt)+r.DiscountRate)*100) / 100
}

func (r *RollingForecastRunMetric) Copy() *RollingForecastRunMetric {
	return &RollingForecastRunMetric{
		Code:         r.Code,
		Label:        r.Label,
		PromoCode:    r.PromoCode,
		WindowDays:   r.WindowDays,
		ExpiresAt:    r.ExpiresAt,
		Approved:     r.Approved,
		DiscountRate: r.DiscountRate,
		Status:       r.Status,
	}
}

func (r *RollingForecastRunMetric) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRollingForecastRunMetric starts a rolling forecast run metric in status requested.
func NewRollingForecastRunMetric(code string, label string) *RollingForecastRunMetric {
	return &RollingForecastRunMetric{
		Code:         code,
		Label:        label,
		PromoCode:    "",
		WindowDays:   0,
		ExpiresAt:    0,
		Approved:     false,
		DiscountRate: 0.0,
		Status:       RollingForecastRunMetricStatusRequested,
	}
}

// RollingForecastRunMetricStore keeps rolling forecast run metrics by code.
type RollingForecastRunMetricStore interface {
	Find(code string) (*RollingForecastRunMetric, bool)
	Save(item *RollingForecastRunMetric)
	Remove(code string) bool
	List() []*RollingForecastRunMetric
}

// MemoryRollingForecastRunMetricStore keeps records in memory, in the order they were first saved.
type MemoryRollingForecastRunMetricStore struct {
	Items map[string]*RollingForecastRunMetric
	Order []string
}

var _ RollingForecastRunMetricStore = (*MemoryRollingForecastRunMetricStore)(nil)

func (m *MemoryRollingForecastRunMetricStore) Find(code string) (*RollingForecastRunMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingForecastRunMetricStore) Save(item *RollingForecastRunMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingForecastRunMetricStore) Remove(code string) bool {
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

func (m *MemoryRollingForecastRunMetricStore) List() []*RollingForecastRunMetric {
	out := []*RollingForecastRunMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingForecastRunMetricStore() RollingForecastRunMetricStore {
	return &MemoryRollingForecastRunMetricStore{
		Items: map[string]*RollingForecastRunMetric{},
		Order: []string{},
	}
}

// CachedRollingForecastRunMetricStore serves reads from a short-lived cache in front of another store.
type CachedRollingForecastRunMetricStore struct {
	Inner  RollingForecastRunMetricStore
	Cache  *cache.TTLCache[*RollingForecastRunMetric]
	Hits   int
	Misses int
}

var _ RollingForecastRunMetricStore = (*CachedRollingForecastRunMetricStore)(nil)

func (c *CachedRollingForecastRunMetricStore) Find(code string) (*RollingForecastRunMetric, bool) {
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

func (c *CachedRollingForecastRunMetricStore) Save(item *RollingForecastRunMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingForecastRunMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingForecastRunMetricStore) List() []*RollingForecastRunMetric {
	return c.Inner.List()
}

func NewCachedRollingForecastRunMetricStore(inner RollingForecastRunMetricStore, ttl int, clockValue clock.Clock) RollingForecastRunMetricStore {
	return &CachedRollingForecastRunMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingForecastRunMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingForecastRunMetricQuery selects rolling forecast run metrics. Empty fields match all.
type RollingForecastRunMetricQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (r *RollingForecastRunMetricQuery) Matches(item *RollingForecastRunMetric) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.DiscountRate < r.MinDiscountRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingForecastRunMetricQuery) Apply(items []*RollingForecastRunMetric) []*RollingForecastRunMetric {
	matched := collections.Filter(items, func(candidate *RollingForecastRunMetric) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingForecastRunMetrics(store RollingForecastRunMetricStore, query *RollingForecastRunMetricQuery) []*RollingForecastRunMetric {
	return query.Apply(store.List())
}

// RollingForecastRunMetricFactor is one step of the rolling forecast run metric calculation.
type RollingForecastRunMetricFactor interface {
	Describe() string
	Adjust(item *RollingForecastRunMetric, value float64) float64
}

type MinimumRollingForecastRunMetricAdjuster struct {
	Minimum float64
}

var _ RollingForecastRunMetricFactor = (*MinimumRollingForecastRunMetricAdjuster)(nil)

func (m *MinimumRollingForecastRunMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingForecastRunMetricAdjuster) Adjust(item *RollingForecastRunMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentRollingForecastRunMetricAdjuster struct {
	Percent float64
}

var _ RollingForecastRunMetricFactor = (*PercentRollingForecastRunMetricAdjuster)(nil)

func (p *PercentRollingForecastRunMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingForecastRunMetricAdjuster) Adjust(item *RollingForecastRunMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRollingForecastRunMetricAdjuster struct {
	Step float64
}

var _ RollingForecastRunMetricFactor = (*RoundingRollingForecastRunMetricAdjuster)(nil)

func (r *RoundingRollingForecastRunMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingForecastRunMetricAdjuster) Adjust(item *RollingForecastRunMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredRollingForecastRunMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingForecastRunMetricFactor = (*TieredRollingForecastRunMetricAdjuster)(nil)

func (trfrma *TieredRollingForecastRunMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trfrma.Bounds))
}

func (trfrma *TieredRollingForecastRunMetricAdjuster) Adjust(item *RollingForecastRunMetric, value float64) float64 {
	for index := range len(trfrma.Bounds) {
		if value <= trfrma.Bounds[index] && index < len(trfrma.Rates) {
			return value * trfrma.Rates[index]
		}
	}
	return value
}

type LabelRollingForecastRunMetricAdjuster struct {
	Factors map[string]float64
}

var _ RollingForecastRunMetricFactor = (*LabelRollingForecastRunMetricAdjuster)(nil)

func (l *LabelRollingForecastRunMetricAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRollingForecastRunMetricAdjuster) Adjust(item *RollingForecastRunMetric, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRollingForecastRunMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingForecastRunMetricFactor = (*FlaggedRollingForecastRunMetricAdjuster)(nil)

func (f *FlaggedRollingForecastRunMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingForecastRunMetricAdjuster) Adjust(item *RollingForecastRunMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RollingForecastRunMetricEngine runs the rolling forecast run metric steps in order and keeps a trace of
// each.
type RollingForecastRunMetricEngine struct {
	Steps   []RollingForecastRunMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingForecastRunMetricEngine) Compute(item *RollingForecastRunMetric) float64 {
	current := item.ProjectedTotal()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingForecastRunMetricEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingForecastRunMetricEngine) EvaluateAll(items []*RollingForecastRunMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRollingForecastRunMetricEngine(flagsValue *flags.Registry) *RollingForecastRunMetricEngine {
	return &RollingForecastRunMetricEngine{
		Steps: []RollingForecastRunMetricFactor{
			&MinimumRollingForecastRunMetricAdjuster{Minimum: 8.3},
			&PercentRollingForecastRunMetricAdjuster{Percent: 21.2},
			&RoundingRollingForecastRunMetricAdjuster{Step: 0.1},
			&TieredRollingForecastRunMetricAdjuster{
				Bounds: []float64{502.0, 1125.0, 7910.0},
				Rates:  []float64{1.15, 1.02, 1.11},
			},
			&LabelRollingForecastRunMetricAdjuster{
				Factors: map[string]float64{"south": 1.15, "east": 0.73, "north": 0.97},
			},
			&FlaggedRollingForecastRunMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-forecast-run-metric-strict",
				Percent: 2.1,
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 8640.2,
	}
}

// RollingForecastRunMetricView how screens and exports show a rolling forecast run metric.
type RollingForecastRunMetricView struct {
	CodeText      string
	Label         string
	PromoCode     string
	WindowDays    string
	ExpiresAtText string
	Approved      string
	DiscountRate  string
	StatusLabel   string
}

func ToRollingForecastRunMetricView(item *RollingForecastRunMetric) *RollingForecastRunMetricView {
	return &RollingForecastRunMetricView{
		CodeText:      item.Code,
		Label:         text.Truncate(item.Label, 120),
		PromoCode:     item.PromoCode,
		WindowDays:    strconv.Itoa(item.WindowDays),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Approved:      fmt.Sprintf("%v", item.Approved),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRollingForecastRunMetricViews(items []*RollingForecastRunMetric) []*RollingForecastRunMetricView {
	views := []*RollingForecastRunMetricView{}
	for _, item := range items {
		views = append(views, ToRollingForecastRunMetricView(item))
	}
	return views
}

func SumRollingForecastRunMetricView(view *RollingForecastRunMetricView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedExpiresAt) + parsedDiscountRate, nil
}

// ProbeRollingForecastRunMetric runs the default retry policy against a probe that succeeds late.
func ProbeRollingForecastRunMetric() int {
	policy := retry.DefaultPolicy("rolling-forecast-run-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RollingForecastRunMetricBudgetFit counts how many amounts fit in a budget of 89513.0, in order.
func RollingForecastRunMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89513.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyRollingForecastRunMetric names the band a rolling forecast run metric score falls in.
func ClassifyRollingForecastRunMetric(score float64) string {
	if score < 10.9 {
		return "high"
	}
	if score < 23.8 {
		return "minimal"
	}
	if score < 87.6 {
		return "elevated"
	}
	return "low"
}

// NormalizeRollingForecastRunMetricCode puts a rolling forecast run metric code in its canonical RFRM- form.
func NormalizeRollingForecastRunMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RFRM-") {
		return clean
	}
	return fmt.Sprintf("RFRM-%v", strings.ReplaceAll(clean, " ", "-"))
}
