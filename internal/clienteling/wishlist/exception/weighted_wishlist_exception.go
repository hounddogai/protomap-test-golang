// Package exception holds the weighted wishlist exception records of clienteling's wishlist work, and the
// rules, stores, and calculations around them.
package exception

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

// WeightedWishlistExceptionStatus where a weighted wishlist exception is in its life cycle.
type WeightedWishlistExceptionStatus string

const (
	WeightedWishlistExceptionStatusCreated   WeightedWishlistExceptionStatus = "created"
	WeightedWishlistExceptionStatusValidated WeightedWishlistExceptionStatus = "validated"
	WeightedWishlistExceptionStatusPublished WeightedWishlistExceptionStatus = "published"
	WeightedWishlistExceptionStatusRetired   WeightedWishlistExceptionStatus = "retired"
)

// WeightedWishlistException is the record of a weighted wishlist exception and its current status.
type WeightedWishlistException struct {
	Code        string
	Label       string
	Attempts    int
	Timezone    string
	ExternalRef string
	Summary     string
	Status      WeightedWishlistExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedWishlistException) IsTerminal() bool {
	switch w.Status {
	case WeightedWishlistExceptionStatusRetired:
		return true
	}
	return false
}

func (w *WeightedWishlistException) CanMoveTo(next WeightedWishlistExceptionStatus) bool {
	switch w.Status {
	case WeightedWishlistExceptionStatusCreated:
		return next == WeightedWishlistExceptionStatusValidated || next == WeightedWishlistExceptionStatusRetired
	case WeightedWishlistExceptionStatusValidated:
		return next == WeightedWishlistExceptionStatusPublished
	case WeightedWishlistExceptionStatusPublished:
		return next == WeightedWishlistExceptionStatusRetired
	}
	return false
}

func (w *WeightedWishlistException) MoveTo(next WeightedWishlistExceptionStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted wishlist exception %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedWishlistException) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WeightedWishlistException) MeasuredValue() float64 {
	return float64(w.Attempts)
}

func (w *WeightedWishlistException) Copy() *WeightedWishlistException {
	return &WeightedWishlistException{
		Code:        w.Code,
		Label:       w.Label,
		Attempts:    w.Attempts,
		Timezone:    w.Timezone,
		ExternalRef: w.ExternalRef,
		Summary:     w.Summary,
		Status:      w.Status,
	}
}

func (w *WeightedWishlistException) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWeightedWishlistException starts a weighted wishlist exception in status created.
func NewWeightedWishlistException(code string, label string) *WeightedWishlistException {
	return &WeightedWishlistException{
		Code:        code,
		Label:       label,
		Attempts:    0,
		Timezone:    "",
		ExternalRef: "",
		Summary:     "",
		Status:      WeightedWishlistExceptionStatusCreated,
	}
}

// WeightedWishlistExceptionStore keeps weighted wishlist exceptions by code.
type WeightedWishlistExceptionStore interface {
	Find(code string) (*WeightedWishlistException, bool)
	Save(item *WeightedWishlistException)
	Remove(code string) bool
	List() []*WeightedWishlistException
}

// MemoryWeightedWishlistExceptionStore keeps records in memory, in the order they were first saved.
type MemoryWeightedWishlistExceptionStore struct {
	Items map[string]*WeightedWishlistException
	Order []string
}

var _ WeightedWishlistExceptionStore = (*MemoryWeightedWishlistExceptionStore)(nil)

func (m *MemoryWeightedWishlistExceptionStore) Find(code string) (*WeightedWishlistException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedWishlistExceptionStore) Save(item *WeightedWishlistException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedWishlistExceptionStore) Remove(code string) bool {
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

func (m *MemoryWeightedWishlistExceptionStore) List() []*WeightedWishlistException {
	out := []*WeightedWishlistException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedWishlistExceptionStore() WeightedWishlistExceptionStore {
	return &MemoryWeightedWishlistExceptionStore{
		Items: map[string]*WeightedWishlistException{},
		Order: []string{},
	}
}

// CachedWeightedWishlistExceptionStore serves reads from a short-lived cache in front of another store.
type CachedWeightedWishlistExceptionStore struct {
	Inner  WeightedWishlistExceptionStore
	Cache  *cache.TTLCache[*WeightedWishlistException]
	Hits   int
	Misses int
}

var _ WeightedWishlistExceptionStore = (*CachedWeightedWishlistExceptionStore)(nil)

func (c *CachedWeightedWishlistExceptionStore) Find(code string) (*WeightedWishlistException, bool) {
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

func (c *CachedWeightedWishlistExceptionStore) Save(item *WeightedWishlistException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedWishlistExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedWishlistExceptionStore) List() []*WeightedWishlistException {
	return c.Inner.List()
}

func NewCachedWeightedWishlistExceptionStore(inner WeightedWishlistExceptionStore, ttl int, clockValue clock.Clock) WeightedWishlistExceptionStore {
	return &CachedWeightedWishlistExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedWishlistException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedWishlistExceptionQuery selects weighted wishlist exceptions. Empty fields match all.
type WeightedWishlistExceptionQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (w *WeightedWishlistExceptionQuery) Matches(item *WeightedWishlistException) bool {
	if w.Label != "" && text.Normalize(item.Label) != text.Normalize(w.Label) {
		return false
	}
	if item.Attempts < w.MinAttempts {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedWishlistExceptionQuery) Apply(items []*WeightedWishlistException) []*WeightedWishlistException {
	matched := collections.Filter(items, func(candidate *WeightedWishlistException) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedWishlistExceptions(store WeightedWishlistExceptionStore, query *WeightedWishlistExceptionQuery) []*WeightedWishlistException {
	return query.Apply(store.List())
}

// WeightedWishlistExceptionAdjuster is one step of the weighted wishlist exception calculation.
type WeightedWishlistExceptionAdjuster interface {
	Describe() string
	Adjust(item *WeightedWishlistException, value float64) float64
}

type MinimumWeightedWishlistExceptionAdjuster struct {
	Minimum float64
}

var _ WeightedWishlistExceptionAdjuster = (*MinimumWeightedWishlistExceptionAdjuster)(nil)

func (m *MinimumWeightedWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedWishlistExceptionAdjuster) Adjust(item *WeightedWishlistException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapWeightedWishlistExceptionAdjuster struct {
	Cap float64
}

var _ WeightedWishlistExceptionAdjuster = (*CapWeightedWishlistExceptionAdjuster)(nil)

func (c *CapWeightedWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedWishlistExceptionAdjuster) Adjust(item *WeightedWishlistException, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedWeightedWishlistExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedWishlistExceptionAdjuster = (*FlaggedWeightedWishlistExceptionAdjuster)(nil)

func (f *FlaggedWeightedWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedWishlistExceptionAdjuster) Adjust(item *WeightedWishlistException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// WeightedWishlistExceptionEngine runs the weighted wishlist exception steps in order and keeps a trace of
// each.
type WeightedWishlistExceptionEngine struct {
	Steps   []WeightedWishlistExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedWishlistExceptionEngine) Run(item *WeightedWishlistException) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedWishlistExceptionEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedWishlistExceptionEngine) EvaluateAll(items []*WeightedWishlistException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWeightedWishlistExceptionEngine(flagsValue *flags.Registry) *WeightedWishlistExceptionEngine {
	return &WeightedWishlistExceptionEngine{
		Steps: []WeightedWishlistExceptionAdjuster{
			&MinimumWeightedWishlistExceptionAdjuster{Minimum: 17.9},
			&CapWeightedWishlistExceptionAdjuster{Cap: 35007.0},
			&FlaggedWeightedWishlistExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-wishlist-exception-batched",
				Percent: 7.8,
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 79122.8,
	}
}

// WeightedWishlistExceptionView how screens and exports show a weighted wishlist exception.
type WeightedWishlistExceptionView struct {
	CodeText        string
	Label           string
	Attempts        string
	Timezone        string
	ExternalRefText string
	Summary         string
	StatusLabel     string
}

func ToWeightedWishlistExceptionView(item *WeightedWishlistException) *WeightedWishlistExceptionView {
	return &WeightedWishlistExceptionView{
		CodeText:        text.Truncate(item.Code, 40),
		Label:           item.Label,
		Attempts:        strconv.Itoa(item.Attempts),
		Timezone:        item.Timezone,
		ExternalRefText: item.ExternalRef,
		Summary:         item.Summary,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedWishlistExceptionViews(items []*WeightedWishlistException) []*WeightedWishlistExceptionView {
	views := []*WeightedWishlistExceptionView{}
	for _, item := range items {
		views = append(views, ToWeightedWishlistExceptionView(item))
	}
	return views
}

func SumWeightedWishlistExceptionView(view *WeightedWishlistExceptionView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedAttempts), nil
}

// WeightedWishlistExceptionReport totals of weighted wishlist exceptions by label.
type WeightedWishlistExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedWishlistExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedWishlistExceptionReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedWishlistExceptionReport(title string, items []*WeightedWishlistException, clockValue clock.Clock) *WeightedWishlistExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &WeightedWishlistExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedWishlistExceptionBudgetFit counts how many amounts fit in a budget of 60924.0, in order.
func WeightedWishlistExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60924.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func WeightedWishlistExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func WeightedWishlistExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
