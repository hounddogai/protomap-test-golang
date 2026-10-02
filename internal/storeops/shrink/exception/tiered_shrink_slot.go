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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredShrinkSlotStatus where a tiered shrink slot is in its life cycle.
type TieredShrinkSlotStatus string

const (
	TieredShrinkSlotStatusDraft     TieredShrinkSlotStatus = "draft"
	TieredShrinkSlotStatusPending   TieredShrinkSlotStatus = "pending"
	TieredShrinkSlotStatusActive    TieredShrinkSlotStatus = "active"
	TieredShrinkSlotStatusSuspended TieredShrinkSlotStatus = "suspended"
	TieredShrinkSlotStatusClosed    TieredShrinkSlotStatus = "closed"
)

// TieredShrinkSlot is the record of a tiered shrink slot and its current status.
type TieredShrinkSlot struct {
	Code         string
	Label        string
	Pinned       bool
	Notes        string
	ContactEmail string
	Summary      string
	Phone        string
	DiscountRate float64
	Status       TieredShrinkSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tss *TieredShrinkSlot) IsTerminal() bool {
	switch tss.Status {
	case TieredShrinkSlotStatusClosed:
		return true
	}
	return false
}

func (tss *TieredShrinkSlot) CanMoveTo(next TieredShrinkSlotStatus) bool {
	switch tss.Status {
	case TieredShrinkSlotStatusDraft:
		switch next {
		case TieredShrinkSlotStatusPending, TieredShrinkSlotStatusClosed:
			return true
		}
		return false
	case TieredShrinkSlotStatusPending:
		switch next {
		case TieredShrinkSlotStatusActive, TieredShrinkSlotStatusSuspended:
			return true
		}
		return false
	case TieredShrinkSlotStatusActive:
		return next == TieredShrinkSlotStatusClosed
	case TieredShrinkSlotStatusSuspended:
		return next == TieredShrinkSlotStatusClosed
	}
	return false
}

func (tss *TieredShrinkSlot) MoveTo(next TieredShrinkSlotStatus) error {
	if !tss.CanMoveTo(next) {
		return fmt.Errorf("tiered shrink slot %v cannot move from %v to %v", tss.Code, tss.Status, next)
	}
	tss.Status = next
	return nil
}

func (tss *TieredShrinkSlot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", tss.Code, tss.Label)
}

func (tss *TieredShrinkSlot) MeasuredValue() float64 {
	return tss.DiscountRate
}

func (tss *TieredShrinkSlot) Copy() *TieredShrinkSlot {
	return &TieredShrinkSlot{
		Code:         tss.Code,
		Label:        tss.Label,
		Pinned:       tss.Pinned,
		Notes:        tss.Notes,
		ContactEmail: tss.ContactEmail,
		Summary:      tss.Summary,
		Phone:        tss.Phone,
		DiscountRate: tss.DiscountRate,
		Status:       tss.Status,
	}
}

func (tss *TieredShrinkSlot) GroupKey() string {
	return text.Normalize(tss.Label)
}

// NewTieredShrinkSlot starts a tiered shrink slot in status draft.
func NewTieredShrinkSlot(code string, label string) *TieredShrinkSlot {
	return &TieredShrinkSlot{
		Code:         code,
		Label:        label,
		Pinned:       false,
		Notes:        "",
		ContactEmail: "",
		Summary:      "",
		Phone:        "",
		DiscountRate: 0.0,
		Status:       TieredShrinkSlotStatusDraft,
	}
}

// TieredShrinkSlotRule is a rule a tiered shrink slot must pass. Check returns its problems, or none.
type TieredShrinkSlotRule interface {
	Check(item *TieredShrinkSlot) []string
}

type TieredShrinkSlotPinnedGuardRule struct {
	Limit float64
}

var _ TieredShrinkSlotRule = (*TieredShrinkSlotPinnedGuardRule)(nil)

func (tsspgr *TieredShrinkSlotPinnedGuardRule) Check(item *TieredShrinkSlot) []string {
	if item.Pinned && item.DiscountRate > tsspgr.Limit {
		return []string{fmt.Sprintf("discount rate %v exceeds %v while pinned", item.DiscountRate, tsspgr.Limit)}
	}
	return []string{}
}

type TieredShrinkSlotCodeLengthRule struct {
	MaxLength int
}

var _ TieredShrinkSlotRule = (*TieredShrinkSlotCodeLengthRule)(nil)

func (tssclr *TieredShrinkSlotCodeLengthRule) Check(item *TieredShrinkSlot) []string {
	size := len(item.Code)
	if size > tssclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tssclr.MaxLength)}
	}
	return []string{}
}

type TieredShrinkSlotRequiredNotesRule struct {
	Message string
}

var _ TieredShrinkSlotRule = (*TieredShrinkSlotRequiredNotesRule)(nil)

func (tssrnr *TieredShrinkSlotRequiredNotesRule) Check(item *TieredShrinkSlot) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{tssrnr.Message}
	}
	return []string{}
}

type TieredShrinkSlotCodePrefixRule struct {
	Prefix string
}

var _ TieredShrinkSlotRule = (*TieredShrinkSlotCodePrefixRule)(nil)

func (tsscpr *TieredShrinkSlotCodePrefixRule) Check(item *TieredShrinkSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tsscpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tsscpr.Prefix)}
	}
	return []string{}
}

type TieredShrinkSlotRequiredContactEmailRule struct {
	Message string
}

var _ TieredShrinkSlotRule = (*TieredShrinkSlotRequiredContactEmailRule)(nil)

func (tssrcer *TieredShrinkSlotRequiredContactEmailRule) Check(item *TieredShrinkSlot) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{tssrcer.Message}
	}
	return []string{}
}

// TieredShrinkSlotValidator runs every rule of a tiered shrink slot.
type TieredShrinkSlotValidator struct {
	Rules []TieredShrinkSlotRule
}

func (tssv *TieredShrinkSlotValidator) Validate(item *TieredShrinkSlot) []string {
	problems := []string{}
	for _, rule := range tssv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tssv *TieredShrinkSlotValidator) RequireValid(item *TieredShrinkSlot) error {
	problems := tssv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tssv *TieredShrinkSlotValidator) ValidateAll(items []*TieredShrinkSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tssv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredShrinkSlotValidator() *TieredShrinkSlotValidator {
	return &TieredShrinkSlotValidator{
		Rules: []TieredShrinkSlotRule{
			&TieredShrinkSlotPinnedGuardRule{Limit: 1.7},
			&TieredShrinkSlotCodeLengthRule{MaxLength: 3600},
			&TieredShrinkSlotRequiredNotesRule{Message: "tiered shrink slot needs this field"},
			&TieredShrinkSlotCodePrefixRule{Prefix: "ACM"},
			&TieredShrinkSlotRequiredContactEmailRule{Message: "tiered shrink slot needs this field"},
		},
	}
}

// TieredShrinkSlotStore keeps tiered shrink slots by code.
type TieredShrinkSlotStore interface {
	Find(code string) (*TieredShrinkSlot, bool)
	Save(item *TieredShrinkSlot)
	Remove(code string) bool
	List() []*TieredShrinkSlot
}

// MemoryTieredShrinkSlotStore keeps records in memory, in the order they were first saved.
type MemoryTieredShrinkSlotStore struct {
	Items map[string]*TieredShrinkSlot
	Order []string
}

var _ TieredShrinkSlotStore = (*MemoryTieredShrinkSlotStore)(nil)

func (m *MemoryTieredShrinkSlotStore) Find(code string) (*TieredShrinkSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredShrinkSlotStore) Save(item *TieredShrinkSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredShrinkSlotStore) Remove(code string) bool {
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

func (m *MemoryTieredShrinkSlotStore) List() []*TieredShrinkSlot {
	out := []*TieredShrinkSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredShrinkSlotStore() TieredShrinkSlotStore {
	return &MemoryTieredShrinkSlotStore{Items: map[string]*TieredShrinkSlot{}, Order: []string{}}
}

// CachedTieredShrinkSlotStore serves reads from a short-lived cache in front of another store.
type CachedTieredShrinkSlotStore struct {
	Inner  TieredShrinkSlotStore
	Cache  *cache.TTLCache[*TieredShrinkSlot]
	Hits   int
	Misses int
}

var _ TieredShrinkSlotStore = (*CachedTieredShrinkSlotStore)(nil)

func (c *CachedTieredShrinkSlotStore) Find(code string) (*TieredShrinkSlot, bool) {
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

func (c *CachedTieredShrinkSlotStore) Save(item *TieredShrinkSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredShrinkSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredShrinkSlotStore) List() []*TieredShrinkSlot {
	return c.Inner.List()
}

func NewCachedTieredShrinkSlotStore(inner TieredShrinkSlotStore, ttl int, clockValue clock.Clock) TieredShrinkSlotStore {
	return &CachedTieredShrinkSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredShrinkSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredShrinkSlotQuery selects tiered shrink slots. Empty fields match all.
type TieredShrinkSlotQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (tssq *TieredShrinkSlotQuery) Matches(item *TieredShrinkSlot) bool {
	if tssq.Label != "" && text.Normalize(item.Label) != text.Normalize(tssq.Label) {
		return false
	}
	if item.DiscountRate < tssq.MinDiscountRate {
		return false
	}
	if len(tssq.Statuses) > 0 && !slices.Contains(tssq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tssq *TieredShrinkSlotQuery) Apply(items []*TieredShrinkSlot) []*TieredShrinkSlot {
	matched := collections.Filter(items, func(candidate *TieredShrinkSlot) bool { return tssq.Matches(candidate) })
	if tssq.Limit > 0 && len(matched) > tssq.Limit {
		return collections.Take(matched, tssq.Limit)
	}
	return matched
}

func FindTieredShrinkSlots(store TieredShrinkSlotStore, query *TieredShrinkSlotQuery) []*TieredShrinkSlot {
	return query.Apply(store.List())
}

// TieredShrinkSlotReport totals of tiered shrink slots by label.
type TieredShrinkSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tssr *TieredShrinkSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tssr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tssr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tssr *TieredShrinkSlotReport) Render() string {
	tableValue := table.NewTable(tssr.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tssr.Totals)) {
		total := tssr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tssr.Totals)) {
		total := tssr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tssr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredShrinkSlotReport(title string, items []*TieredShrinkSlot, clockValue clock.Clock) *TieredShrinkSlotReport {
	groups := collections.GroupBy(items, func(entry *TieredShrinkSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredShrinkSlot) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredShrinkSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TieredShrinkSlotWorkflow moves tiered shrink slots through their life cycle and keeps a journal of what it
// did.
type TieredShrinkSlotWorkflow struct {
	Store     TieredShrinkSlotStore
	Validator *TieredShrinkSlotValidator
	Clock     clock.Clock
	Journal   []string
}

func (tssw *TieredShrinkSlotWorkflow) note(message string) {
	tssw.Journal = append(tssw.Journal, fmt.Sprintf("%v %v", tssw.Clock.Now(), message))
}

func (tssw *TieredShrinkSlotWorkflow) Start(code string) error {
	item, ok := tssw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered shrink slot %v not found", code)
	}
	if err := tssw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredShrinkSlotStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tssw.Store.Save(item)
	tssw.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (tssw *TieredShrinkSlotWorkflow) Complete(code string, reason string) error {
	item, ok := tssw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered shrink slot %v not found", code)
	}
	if item.IsTerminal() {
		tssw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredShrinkSlotStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tssw.Store.Save(item)
	tssw.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (tssw *TieredShrinkSlotWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tssw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tssw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tssw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredShrinkSlotWorkflow(store TieredShrinkSlotStore, clockValue clock.Clock) *TieredShrinkSlotWorkflow {
	return &TieredShrinkSlotWorkflow{
		Store:     store,
		Validator: DefaultTieredShrinkSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeTieredShrinkSlotCode puts a tiered shrink slot code in its canonical TSS- form.
func NormalizeTieredShrinkSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TSS-") {
		return clean
	}
	return fmt.Sprintf("TSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TieredShrinkSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
