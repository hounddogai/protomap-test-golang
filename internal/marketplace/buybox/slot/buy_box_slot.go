// Package slot holds the buy box slot records of marketplace's buy box work, and the rules, stores, and
// calculations around them.
package slot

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

// BuyBoxSlotStatus where a buy box slot is in its life cycle.
type BuyBoxSlotStatus string

const (
	BuyBoxSlotStatusOpen     BuyBoxSlotStatus = "open"
	BuyBoxSlotStatusInReview BuyBoxSlotStatus = "in_review"
	BuyBoxSlotStatusResolved BuyBoxSlotStatus = "resolved"
	BuyBoxSlotStatusReopened BuyBoxSlotStatus = "reopened"
	BuyBoxSlotStatusArchived BuyBoxSlotStatus = "archived"
)

// BuyBoxSlot is a buy box slot. Its code is unique within a tenant.
type BuyBoxSlot struct {
	Code            string
	Title           string
	Visible         bool
	Margin          float64
	DiscountRate    float64
	WindowDays      int
	DurationMinutes int
	Archived        bool
	Status          BuyBoxSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxSlot) IsTerminal() bool {
	switch b.Status {
	case BuyBoxSlotStatusArchived:
		return true
	}
	return false
}

func (b *BuyBoxSlot) CanMoveTo(next BuyBoxSlotStatus) bool {
	switch b.Status {
	case BuyBoxSlotStatusOpen:
		switch next {
		case BuyBoxSlotStatusInReview:
			return true
		}
		return false
	case BuyBoxSlotStatusInReview:
		switch next {
		case BuyBoxSlotStatusArchived:
			return true
		}
		return false
	case BuyBoxSlotStatusResolved:
		return next == BuyBoxSlotStatusReopened || next == BuyBoxSlotStatusArchived
	case BuyBoxSlotStatusReopened:
		return next == BuyBoxSlotStatusArchived
	}
	return false
}

func (b *BuyBoxSlot) MoveTo(next BuyBoxSlotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box slot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxSlot) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BuyBoxSlot) EffectiveExposure() float64 {
	return math.Round((float64(b.WindowDays)+float64(b.DurationMinutes))*100) / 100
}

func (b *BuyBoxSlot) Copy() *BuyBoxSlot {
	return &BuyBoxSlot{
		Code:            b.Code,
		Title:           b.Title,
		Visible:         b.Visible,
		Margin:          b.Margin,
		DiscountRate:    b.DiscountRate,
		WindowDays:      b.WindowDays,
		DurationMinutes: b.DurationMinutes,
		Archived:        b.Archived,
		Status:          b.Status,
	}
}

func (b *BuyBoxSlot) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBuyBoxSlot starts a buy box slot in status open.
func NewBuyBoxSlot(code string, title string) *BuyBoxSlot {
	return &BuyBoxSlot{
		Code:            code,
		Title:           title,
		Visible:         false,
		Margin:          0.0,
		DiscountRate:    0.0,
		WindowDays:      0,
		DurationMinutes: 0,
		Archived:        false,
		Status:          BuyBoxSlotStatusOpen,
	}
}

// BuyBoxSlotRule is a rule a buy box slot must pass. Check returns its problems, or none.
type BuyBoxSlotRule interface {
	Check(item *BuyBoxSlot) []string
}

type BuyBoxSlotCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxSlotRule = (*BuyBoxSlotCodeLengthRule)(nil)

func (b *BuyBoxSlotCodeLengthRule) Check(item *BuyBoxSlot) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxSlotAllowedCodeRule struct {
	Allowed []string
}

var _ BuyBoxSlotRule = (*BuyBoxSlotAllowedCodeRule)(nil)

func (b *BuyBoxSlotAllowedCodeRule) Check(item *BuyBoxSlot) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type BuyBoxSlotDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxSlotRule = (*BuyBoxSlotDurationMinutesRangeRule)(nil)

func (b *BuyBoxSlotDurationMinutesRangeRule) Check(item *BuyBoxSlot) []string {
	value := item.DurationMinutes
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BuyBoxSlotCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxSlotRule = (*BuyBoxSlotCodePrefixRule)(nil)

func (b *BuyBoxSlotCodePrefixRule) Check(item *BuyBoxSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BuyBoxSlotValidator runs every rule of a buy box slot.
type BuyBoxSlotValidator struct {
	Rules []BuyBoxSlotRule
}

func (b *BuyBoxSlotValidator) Validate(item *BuyBoxSlot) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxSlotValidator) RequireValid(item *BuyBoxSlot) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxSlotValidator) ValidateAll(items []*BuyBoxSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxSlotValidator() *BuyBoxSlotValidator {
	return &BuyBoxSlotValidator{
		Rules: []BuyBoxSlotRule{
			&BuyBoxSlotCodeLengthRule{MaxLength: 16},
			&BuyBoxSlotAllowedCodeRule{Allowed: []string{"strict", "rolling", "default"}},
			&BuyBoxSlotDurationMinutesRangeRule{Min: 64, Max: 120},
			&BuyBoxSlotCodePrefixRule{Prefix: "REF"},
		},
	}
}

// BuyBoxSlotStore keeps buy box slots by code.
type BuyBoxSlotStore interface {
	Find(code string) (*BuyBoxSlot, bool)
	Save(item *BuyBoxSlot)
	Remove(code string) bool
	List() []*BuyBoxSlot
}

// MemoryBuyBoxSlotStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxSlotStore struct {
	Items map[string]*BuyBoxSlot
	Order []string
}

var _ BuyBoxSlotStore = (*MemoryBuyBoxSlotStore)(nil)

func (m *MemoryBuyBoxSlotStore) Find(code string) (*BuyBoxSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxSlotStore) Save(item *BuyBoxSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxSlotStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxSlotStore) List() []*BuyBoxSlot {
	out := []*BuyBoxSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxSlotStore() BuyBoxSlotStore {
	return &MemoryBuyBoxSlotStore{Items: map[string]*BuyBoxSlot{}, Order: []string{}}
}

// CachedBuyBoxSlotStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxSlotStore struct {
	Inner  BuyBoxSlotStore
	Cache  *cache.TTLCache[*BuyBoxSlot]
	Hits   int
	Misses int
}

var _ BuyBoxSlotStore = (*CachedBuyBoxSlotStore)(nil)

func (c *CachedBuyBoxSlotStore) Find(code string) (*BuyBoxSlot, bool) {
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

func (c *CachedBuyBoxSlotStore) Save(item *BuyBoxSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxSlotStore) List() []*BuyBoxSlot {
	return c.Inner.List()
}

func NewCachedBuyBoxSlotStore(inner BuyBoxSlotStore, ttl int, clockValue clock.Clock) BuyBoxSlotStore {
	return &CachedBuyBoxSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxSlotQuery selects buy box slots. Empty fields match all.
type BuyBoxSlotQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (b *BuyBoxSlotQuery) Matches(item *BuyBoxSlot) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.WindowDays < b.MinWindowDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxSlotQuery) Apply(items []*BuyBoxSlot) []*BuyBoxSlot {
	matched := collections.Filter(items, func(candidate *BuyBoxSlot) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxSlots(store BuyBoxSlotStore, query *BuyBoxSlotQuery) []*BuyBoxSlot {
	return query.Apply(store.List())
}

// BuyBoxSlotView how screens and exports show a buy box slot.
type BuyBoxSlotView struct {
	Code            string
	TitleText       string
	VisibleText     string
	Margin          string
	DiscountRate    string
	WindowDays      string
	DurationMinutes string
	ArchivedText    string
	StatusLabel     string
}

func ToBuyBoxSlotView(item *BuyBoxSlot) *BuyBoxSlotView {
	return &BuyBoxSlotView{
		Code:            item.Code,
		TitleText:       item.Title,
		VisibleText:     fmt.Sprintf("%v", item.Visible),
		Margin:          strconv.FormatFloat(item.Margin, 'f', 2, 64),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		WindowDays:      strconv.Itoa(item.WindowDays),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		ArchivedText:    fmt.Sprintf("%v", item.Archived),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxSlotViews(items []*BuyBoxSlot) []*BuyBoxSlotView {
	views := []*BuyBoxSlotView{}
	for _, item := range items {
		views = append(views, ToBuyBoxSlotView(item))
	}
	return views
}

func SumBuyBoxSlotView(view *BuyBoxSlotView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedMargin + parsedDiscountRate + float64(parsedWindowDays), nil
}

// BuyBoxSlotReport totals of buy box slots by title.
type BuyBoxSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxSlotReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxSlotReport(title string, items []*BuyBoxSlot, clockValue clock.Clock) *BuyBoxSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &BuyBoxSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyBuyBoxSlot names the band a buy box slot score falls in.
func ClassifyBuyBoxSlot(score float64) string {
	if score < 4.3 {
		return "minimal"
	}
	if score < 44.3 {
		return "medium"
	}
	if score < 68.8 {
		return "low"
	}
	return "high"
}

func BuyBoxSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
