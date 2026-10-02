// Package boxslot holds the weighted buy box slot records of marketplace's buy box work, and the rules,
// stores, and calculations around them.
package boxslot

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedBuyBoxSlotStatus where a weighted buy box slot is in its life cycle.
type WeightedBuyBoxSlotStatus string

const (
	WeightedBuyBoxSlotStatusCreated   WeightedBuyBoxSlotStatus = "created"
	WeightedBuyBoxSlotStatusValidated WeightedBuyBoxSlotStatus = "validated"
	WeightedBuyBoxSlotStatusPublished WeightedBuyBoxSlotStatus = "published"
	WeightedBuyBoxSlotStatusRetired   WeightedBuyBoxSlotStatus = "retired"
)

// WeightedBuyBoxSlot is a weighted buy box slot as the buy box team keeps it.
type WeightedBuyBoxSlot struct {
	Code      string
	Title     string
	Category  string
	CreatedAt int
	BatchSize int
	Amount    float64
	Timezone  string
	Limit     int
	TaxCode   string
	Locale    string
	Status    WeightedBuyBoxSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedBuyBoxSlot) IsTerminal() bool {
	switch w.Status {
	case WeightedBuyBoxSlotStatusRetired:
		return true
	}
	return false
}

func (w *WeightedBuyBoxSlot) CanMoveTo(next WeightedBuyBoxSlotStatus) bool {
	switch w.Status {
	case WeightedBuyBoxSlotStatusCreated:
		switch next {
		case WeightedBuyBoxSlotStatusValidated, WeightedBuyBoxSlotStatusRetired:
			return true
		}
		return false
	case WeightedBuyBoxSlotStatusValidated:
		return next == WeightedBuyBoxSlotStatusPublished
	case WeightedBuyBoxSlotStatusPublished:
		return next == WeightedBuyBoxSlotStatusRetired
	}
	return false
}

func (w *WeightedBuyBoxSlot) MoveTo(next WeightedBuyBoxSlotStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted buy box slot %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.CreatedAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedBuyBoxSlot) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Title)
}

func (w *WeightedBuyBoxSlot) EffectiveValue() float64 {
	return math.Round((w.Amount+float64(w.Limit))*100) / 100
}

func (w *WeightedBuyBoxSlot) Copy() *WeightedBuyBoxSlot {
	return &WeightedBuyBoxSlot{
		Code:      w.Code,
		Title:     w.Title,
		Category:  w.Category,
		CreatedAt: w.CreatedAt,
		BatchSize: w.BatchSize,
		Amount:    w.Amount,
		Timezone:  w.Timezone,
		Limit:     w.Limit,
		TaxCode:   w.TaxCode,
		Locale:    w.Locale,
		Status:    w.Status,
	}
}

func (w *WeightedBuyBoxSlot) GroupKey() string {
	return text.Normalize(w.Category)
}

// NewWeightedBuyBoxSlot starts a weighted buy box slot in status created.
func NewWeightedBuyBoxSlot(code string, title string) *WeightedBuyBoxSlot {
	return &WeightedBuyBoxSlot{
		Code:      code,
		Title:     title,
		Category:  "",
		CreatedAt: 0,
		BatchSize: 0,
		Amount:    0.0,
		Timezone:  "",
		Limit:     0,
		TaxCode:   "",
		Locale:    "",
		Status:    WeightedBuyBoxSlotStatusCreated,
	}
}

// WeightedBuyBoxSlotRule is a rule a weighted buy box slot must pass. Check returns its problems, or none.
type WeightedBuyBoxSlotRule interface {
	Check(item *WeightedBuyBoxSlot) []string
}

type WeightedBuyBoxSlotRequiredCodeRule struct {
	Message string
}

var _ WeightedBuyBoxSlotRule = (*WeightedBuyBoxSlotRequiredCodeRule)(nil)

func (w *WeightedBuyBoxSlotRequiredCodeRule) Check(item *WeightedBuyBoxSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedBuyBoxSlotTimezoneLengthRule struct {
	MaxLength int
}

var _ WeightedBuyBoxSlotRule = (*WeightedBuyBoxSlotTimezoneLengthRule)(nil)

func (w *WeightedBuyBoxSlotTimezoneLengthRule) Check(item *WeightedBuyBoxSlot) []string {
	size := len(item.Timezone)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedBuyBoxSlotCodePrefixRule struct {
	Prefix string
}

var _ WeightedBuyBoxSlotRule = (*WeightedBuyBoxSlotCodePrefixRule)(nil)

func (w *WeightedBuyBoxSlotCodePrefixRule) Check(item *WeightedBuyBoxSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

// WeightedBuyBoxSlotValidator runs every rule of a weighted buy box slot.
type WeightedBuyBoxSlotValidator struct {
	Rules []WeightedBuyBoxSlotRule
}

func (w *WeightedBuyBoxSlotValidator) Validate(item *WeightedBuyBoxSlot) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (w *WeightedBuyBoxSlotValidator) RequireValid(item *WeightedBuyBoxSlot) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedBuyBoxSlotValidator) ValidateAll(items []*WeightedBuyBoxSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedBuyBoxSlotValidator() *WeightedBuyBoxSlotValidator {
	return &WeightedBuyBoxSlotValidator{
		Rules: []WeightedBuyBoxSlotRule{
			&WeightedBuyBoxSlotRequiredCodeRule{Message: "weighted buy box slot needs this field"},
			&WeightedBuyBoxSlotTimezoneLengthRule{MaxLength: 32},
			&WeightedBuyBoxSlotCodePrefixRule{Prefix: "Q"},
		},
	}
}

// WeightedBuyBoxSlotStore keeps weighted buy box slots by code.
type WeightedBuyBoxSlotStore interface {
	Find(code string) (*WeightedBuyBoxSlot, bool)
	Save(item *WeightedBuyBoxSlot)
	Remove(code string) bool
	List() []*WeightedBuyBoxSlot
}

// MemoryWeightedBuyBoxSlotStore keeps records in memory, in the order they were first saved.
type MemoryWeightedBuyBoxSlotStore struct {
	Items map[string]*WeightedBuyBoxSlot
	Order []string
}

var _ WeightedBuyBoxSlotStore = (*MemoryWeightedBuyBoxSlotStore)(nil)

func (m *MemoryWeightedBuyBoxSlotStore) Find(code string) (*WeightedBuyBoxSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedBuyBoxSlotStore) Save(item *WeightedBuyBoxSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedBuyBoxSlotStore) Remove(code string) bool {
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

func (m *MemoryWeightedBuyBoxSlotStore) List() []*WeightedBuyBoxSlot {
	out := []*WeightedBuyBoxSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedBuyBoxSlotStore() WeightedBuyBoxSlotStore {
	return &MemoryWeightedBuyBoxSlotStore{Items: map[string]*WeightedBuyBoxSlot{}, Order: []string{}}
}

// CachedWeightedBuyBoxSlotStore serves reads from a short-lived cache in front of another store.
type CachedWeightedBuyBoxSlotStore struct {
	Inner  WeightedBuyBoxSlotStore
	Cache  *cache.TTLCache[*WeightedBuyBoxSlot]
	Hits   int
	Misses int
}

var _ WeightedBuyBoxSlotStore = (*CachedWeightedBuyBoxSlotStore)(nil)

func (c *CachedWeightedBuyBoxSlotStore) Find(code string) (*WeightedBuyBoxSlot, bool) {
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

func (c *CachedWeightedBuyBoxSlotStore) Save(item *WeightedBuyBoxSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedBuyBoxSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedBuyBoxSlotStore) List() []*WeightedBuyBoxSlot {
	return c.Inner.List()
}

func NewCachedWeightedBuyBoxSlotStore(inner WeightedBuyBoxSlotStore, ttl int, clockValue clock.Clock) WeightedBuyBoxSlotStore {
	return &CachedWeightedBuyBoxSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedBuyBoxSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedBuyBoxSlotQuery selects weighted buy box slots. Empty fields match all.
type WeightedBuyBoxSlotQuery struct {
	Category  string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (w *WeightedBuyBoxSlotQuery) Matches(item *WeightedBuyBoxSlot) bool {
	if w.Category != "" && text.Normalize(item.Category) != text.Normalize(w.Category) {
		return false
	}
	if item.Amount < w.MinAmount {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedBuyBoxSlotQuery) Apply(items []*WeightedBuyBoxSlot) []*WeightedBuyBoxSlot {
	matched := collections.Filter(items, func(candidate *WeightedBuyBoxSlot) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedBuyBoxSlots(store WeightedBuyBoxSlotStore, query *WeightedBuyBoxSlotQuery) []*WeightedBuyBoxSlot {
	return query.Apply(store.List())
}

// WeightedBuyBoxSlotReport totals of weighted buy box slots by category.
type WeightedBuyBoxSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedBuyBoxSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedBuyBoxSlotReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"category", "count", "total", "share"})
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

func BuildWeightedBuyBoxSlotReport(title string, items []*WeightedBuyBoxSlot, clockValue clock.Clock) *WeightedBuyBoxSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &WeightedBuyBoxSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func WeightedBuyBoxSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func WeightedBuyBoxSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
