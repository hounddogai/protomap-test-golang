package estimate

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

// WeightedPreferenceEstimateStatus where a weighted preference estimate is in its life cycle.
type WeightedPreferenceEstimateStatus string

const (
	WeightedPreferenceEstimateStatusPlanned    WeightedPreferenceEstimateStatus = "planned"
	WeightedPreferenceEstimateStatusScheduled  WeightedPreferenceEstimateStatus = "scheduled"
	WeightedPreferenceEstimateStatusInProgress WeightedPreferenceEstimateStatus = "in_progress"
	WeightedPreferenceEstimateStatusCompleted  WeightedPreferenceEstimateStatus = "completed"
	WeightedPreferenceEstimateStatusCancelled  WeightedPreferenceEstimateStatus = "cancelled"
)

// WeightedPreferenceEstimate is a weighted preference estimate as the preference team keeps it.
type WeightedPreferenceEstimate struct {
	Code       string
	Name       string
	Threshold  float64
	Weight     float64
	UpdatedAt  int
	BasketSize int
	BatchSize  int
	EndsAt     int
	Revision   int
	Currency   string
	Title      string
	Status     WeightedPreferenceEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPreferenceEstimate) IsTerminal() bool {
	switch w.Status {
	case WeightedPreferenceEstimateStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedPreferenceEstimate) CanMoveTo(next WeightedPreferenceEstimateStatus) bool {
	switch w.Status {
	case WeightedPreferenceEstimateStatusPlanned:
		switch next {
		case WeightedPreferenceEstimateStatusInProgress:
			return true
		}
		return false
	case WeightedPreferenceEstimateStatusScheduled:
		switch next {
		case WeightedPreferenceEstimateStatusInProgress:
			return true
		}
		return false
	case WeightedPreferenceEstimateStatusInProgress:
		return next == WeightedPreferenceEstimateStatusCompleted || next == WeightedPreferenceEstimateStatusCancelled
	case WeightedPreferenceEstimateStatusCompleted:
		return next == WeightedPreferenceEstimateStatusCancelled
	}
	return false
}

func (w *WeightedPreferenceEstimate) MoveTo(next WeightedPreferenceEstimateStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted preference estimate %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.UpdatedAt = int(time.Now().Unix())
	w.Revision += 1
	return nil
}

func (w *WeightedPreferenceEstimate) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Name)
}

func (w *WeightedPreferenceEstimate) WeightedExposure() float64 {
	return math.Round(float64(w.BasketSize)*w.Threshold*100) / 100
}

func (w *WeightedPreferenceEstimate) Copy() *WeightedPreferenceEstimate {
	return &WeightedPreferenceEstimate{
		Code:       w.Code,
		Name:       w.Name,
		Threshold:  w.Threshold,
		Weight:     w.Weight,
		UpdatedAt:  w.UpdatedAt,
		BasketSize: w.BasketSize,
		BatchSize:  w.BatchSize,
		EndsAt:     w.EndsAt,
		Revision:   w.Revision,
		Currency:   w.Currency,
		Title:      w.Title,
		Status:     w.Status,
	}
}

func (w *WeightedPreferenceEstimate) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedPreferenceEstimate starts a weighted preference estimate in status planned.
func NewWeightedPreferenceEstimate(code string, name string) *WeightedPreferenceEstimate {
	return &WeightedPreferenceEstimate{
		Code:       code,
		Name:       name,
		Threshold:  0.0,
		Weight:     0.0,
		UpdatedAt:  0,
		BasketSize: 0,
		BatchSize:  0,
		EndsAt:     0,
		Revision:   0,
		Currency:   "",
		Title:      "",
		Status:     WeightedPreferenceEstimateStatusPlanned,
	}
}

// WeightedPreferenceEstimateStore keeps weighted preference estimates by code.
type WeightedPreferenceEstimateStore interface {
	Find(code string) (*WeightedPreferenceEstimate, bool)
	Save(item *WeightedPreferenceEstimate)
	Remove(code string) bool
	List() []*WeightedPreferenceEstimate
}

// MemoryWeightedPreferenceEstimateStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPreferenceEstimateStore struct {
	Items map[string]*WeightedPreferenceEstimate
	Order []string
}

var _ WeightedPreferenceEstimateStore = (*MemoryWeightedPreferenceEstimateStore)(nil)

func (m *MemoryWeightedPreferenceEstimateStore) Find(code string) (*WeightedPreferenceEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPreferenceEstimateStore) Save(item *WeightedPreferenceEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPreferenceEstimateStore) Remove(code string) bool {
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

func (m *MemoryWeightedPreferenceEstimateStore) List() []*WeightedPreferenceEstimate {
	out := []*WeightedPreferenceEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPreferenceEstimateStore() WeightedPreferenceEstimateStore {
	return &MemoryWeightedPreferenceEstimateStore{
		Items: map[string]*WeightedPreferenceEstimate{},
		Order: []string{},
	}
}

// CachedWeightedPreferenceEstimateStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPreferenceEstimateStore struct {
	Inner  WeightedPreferenceEstimateStore
	Cache  *cache.TTLCache[*WeightedPreferenceEstimate]
	Hits   int
	Misses int
}

var _ WeightedPreferenceEstimateStore = (*CachedWeightedPreferenceEstimateStore)(nil)

func (c *CachedWeightedPreferenceEstimateStore) Find(code string) (*WeightedPreferenceEstimate, bool) {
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

func (c *CachedWeightedPreferenceEstimateStore) Save(item *WeightedPreferenceEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPreferenceEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPreferenceEstimateStore) List() []*WeightedPreferenceEstimate {
	return c.Inner.List()
}

func NewCachedWeightedPreferenceEstimateStore(inner WeightedPreferenceEstimateStore, ttl int, clockValue clock.Clock) WeightedPreferenceEstimateStore {
	return &CachedWeightedPreferenceEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPreferenceEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPreferenceEstimateQuery selects weighted preference estimates. Empty fields match all.
type WeightedPreferenceEstimateQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (w *WeightedPreferenceEstimateQuery) Matches(item *WeightedPreferenceEstimate) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.UpdatedAt < w.MinUpdatedAt {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPreferenceEstimateQuery) Apply(items []*WeightedPreferenceEstimate) []*WeightedPreferenceEstimate {
	matched := collections.Filter(items, func(candidate *WeightedPreferenceEstimate) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPreferenceEstimates(store WeightedPreferenceEstimateStore, query *WeightedPreferenceEstimateQuery) []*WeightedPreferenceEstimate {
	return query.Apply(store.List())
}

// WeightedPreferenceEstimateFactor is one step of the weighted preference estimate calculation.
type WeightedPreferenceEstimateFactor interface {
	Describe() string
	Adjust(item *WeightedPreferenceEstimate, value float64) float64
}

type FlaggedWeightedPreferenceEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedPreferenceEstimateFactor = (*FlaggedWeightedPreferenceEstimateAdjuster)(nil)

func (f *FlaggedWeightedPreferenceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedPreferenceEstimateAdjuster) Adjust(item *WeightedPreferenceEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingWeightedPreferenceEstimateAdjuster struct {
	Step float64
}

var _ WeightedPreferenceEstimateFactor = (*RoundingWeightedPreferenceEstimateAdjuster)(nil)

func (r *RoundingWeightedPreferenceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedPreferenceEstimateAdjuster) Adjust(item *WeightedPreferenceEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentWeightedPreferenceEstimateAdjuster struct {
	Percent float64
}

var _ WeightedPreferenceEstimateFactor = (*PercentWeightedPreferenceEstimateAdjuster)(nil)

func (p *PercentWeightedPreferenceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedPreferenceEstimateAdjuster) Adjust(item *WeightedPreferenceEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumWeightedPreferenceEstimateAdjuster struct {
	Minimum float64
}

var _ WeightedPreferenceEstimateFactor = (*MinimumWeightedPreferenceEstimateAdjuster)(nil)

func (m *MinimumWeightedPreferenceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedPreferenceEstimateAdjuster) Adjust(item *WeightedPreferenceEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameWeightedPreferenceEstimateAdjuster struct {
	Factors map[string]float64
}

var _ WeightedPreferenceEstimateFactor = (*NameWeightedPreferenceEstimateAdjuster)(nil)

func (n *NameWeightedPreferenceEstimateAdjuster) Describe() string {
	return "by name"
}

func (n *NameWeightedPreferenceEstimateAdjuster) Adjust(item *WeightedPreferenceEstimate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type WeightedPreferenceEstimateBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ WeightedPreferenceEstimateFactor = (*WeightedPreferenceEstimateBasketSizeOffsetAdjuster)(nil)

func (w *WeightedPreferenceEstimateBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", w.Weight)
}

func (w *WeightedPreferenceEstimateBasketSizeOffsetAdjuster) Adjust(item *WeightedPreferenceEstimate, value float64) float64 {
	return value + float64(item.BasketSize)*w.Weight
}

// WeightedPreferenceEstimateEngine runs the weighted preference estimate steps in order and keeps a trace of
// each.
type WeightedPreferenceEstimateEngine struct {
	Steps   []WeightedPreferenceEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedPreferenceEstimateEngine) Price(item *WeightedPreferenceEstimate) float64 {
	current := item.WeightedExposure()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedPreferenceEstimateEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedPreferenceEstimateEngine) EvaluateAll(items []*WeightedPreferenceEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedPreferenceEstimateEngine(flagsValue *flags.Registry) *WeightedPreferenceEstimateEngine {
	return &WeightedPreferenceEstimateEngine{
		Steps: []WeightedPreferenceEstimateFactor{
			&FlaggedWeightedPreferenceEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-preference-estimate-strict",
				Percent: -7.2,
			},
			&RoundingWeightedPreferenceEstimateAdjuster{Step: 5.0},
			&PercentWeightedPreferenceEstimateAdjuster{Percent: -21.3},
			&MinimumWeightedPreferenceEstimateAdjuster{Minimum: 34.3},
			&NameWeightedPreferenceEstimateAdjuster{
				Factors: map[string]float64{"north": 0.86, "east": 1.27, "retail": 0.85},
			},
			&WeightedPreferenceEstimateBasketSizeOffsetAdjuster{Weight: 0.71},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 44540.7,
	}
}

// WeightedPreferenceEstimateView how screens and exports show a weighted preference estimate.
type WeightedPreferenceEstimateView struct {
	Code           string
	Name           string
	ThresholdText  string
	Weight         string
	UpdatedAt      string
	BasketSizeText string
	BatchSize      string
	EndsAt         string
	Revision       string
	CurrencyText   string
	TitleText      string
	StatusLabel    string
}

func ToWeightedPreferenceEstimateView(item *WeightedPreferenceEstimate) *WeightedPreferenceEstimateView {
	return &WeightedPreferenceEstimateView{
		Code:           item.Code,
		Name:           text.Truncate(item.Name, 80),
		ThresholdText:  strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		UpdatedAt:      strconv.Itoa(item.UpdatedAt),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		BatchSize:      strconv.Itoa(item.BatchSize),
		EndsAt:         strconv.Itoa(item.EndsAt),
		Revision:       strconv.Itoa(item.Revision),
		CurrencyText:   item.Currency,
		TitleText:      item.Title,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedPreferenceEstimateViews(items []*WeightedPreferenceEstimate) []*WeightedPreferenceEstimateView {
	views := []*WeightedPreferenceEstimateView{}
	for _, item := range items {
		views = append(views, ToWeightedPreferenceEstimateView(item))
	}
	return views
}

func SumWeightedPreferenceEstimateView(view *WeightedPreferenceEstimateView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedThreshold + parsedWeight + float64(parsedUpdatedAt), nil
}

// ClassifyWeightedPreferenceEstimate names the band a weighted preference estimate score falls in.
func ClassifyWeightedPreferenceEstimate(score float64) string {
	if score < 17.4 {
		return "medium"
	}
	if score < 54.1 {
		return "watch"
	}
	if score < 63.0 {
		return "low"
	}
	if score < 73.2 {
		return "high"
	}
	return "critical"
}

func MergeWeightedPreferenceEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWeightedPreferenceEstimate runs the default retry policy against a probe that succeeds late.
func ProbeWeightedPreferenceEstimate() int {
	policy := retry.DefaultPolicy("weighted-preference-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
