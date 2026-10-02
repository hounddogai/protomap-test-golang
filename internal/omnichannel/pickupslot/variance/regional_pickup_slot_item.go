package variance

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

// RegionalPickupSlotItemStatus where a regional pickup slot item is in its life cycle.
type RegionalPickupSlotItemStatus string

const (
	RegionalPickupSlotItemStatusDraft     RegionalPickupSlotItemStatus = "draft"
	RegionalPickupSlotItemStatusPending   RegionalPickupSlotItemStatus = "pending"
	RegionalPickupSlotItemStatusActive    RegionalPickupSlotItemStatus = "active"
	RegionalPickupSlotItemStatusSuspended RegionalPickupSlotItemStatus = "suspended"
	RegionalPickupSlotItemStatusClosed    RegionalPickupSlotItemStatus = "closed"
)

// RegionalPickupSlotItem is one regional pickup slot item, with what the planners need to act on it.
type RegionalPickupSlotItem struct {
	Code         string
	Label        string
	Active       bool
	WindowDays   int
	DiscountRate float64
	Timezone     string
	FloorValue   float64
	Threshold    float64
	ContactEmail string
	Status       RegionalPickupSlotItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalPickupSlotItem) IsTerminal() bool {
	switch r.Status {
	case RegionalPickupSlotItemStatusClosed:
		return true
	}
	return false
}

func (r *RegionalPickupSlotItem) CanMoveTo(next RegionalPickupSlotItemStatus) bool {
	switch r.Status {
	case RegionalPickupSlotItemStatusDraft:
		switch next {
		case RegionalPickupSlotItemStatusPending, RegionalPickupSlotItemStatusSuspended:
			return true
		}
		return false
	case RegionalPickupSlotItemStatusPending:
		switch next {
		case RegionalPickupSlotItemStatusActive, RegionalPickupSlotItemStatusSuspended:
			return true
		}
		return false
	case RegionalPickupSlotItemStatusActive:
		return next == RegionalPickupSlotItemStatusSuspended || next == RegionalPickupSlotItemStatusClosed
	case RegionalPickupSlotItemStatusSuspended:
		switch next {
		case RegionalPickupSlotItemStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalPickupSlotItem) MoveTo(next RegionalPickupSlotItemStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional pickup slot item %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalPickupSlotItem) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RegionalPickupSlotItem) ProjectedValue() float64 {
	return math.Round((float64(r.WindowDays)+r.FloorValue)*100) / 100
}

func (r *RegionalPickupSlotItem) Copy() *RegionalPickupSlotItem {
	return &RegionalPickupSlotItem{
		Code:         r.Code,
		Label:        r.Label,
		Active:       r.Active,
		WindowDays:   r.WindowDays,
		DiscountRate: r.DiscountRate,
		Timezone:     r.Timezone,
		FloorValue:   r.FloorValue,
		Threshold:    r.Threshold,
		ContactEmail: r.ContactEmail,
		Status:       r.Status,
	}
}

func (r *RegionalPickupSlotItem) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalPickupSlotItem starts a regional pickup slot item in status draft.
func NewRegionalPickupSlotItem(code string, label string) *RegionalPickupSlotItem {
	return &RegionalPickupSlotItem{
		Code:         code,
		Label:        label,
		Active:       false,
		WindowDays:   0,
		DiscountRate: 0.0,
		Timezone:     "",
		FloorValue:   0.0,
		Threshold:    0.0,
		ContactEmail: "",
		Status:       RegionalPickupSlotItemStatusDraft,
	}
}

// RegionalPickupSlotItemRule is a rule a regional pickup slot item must pass. Check returns its problems, or
// none.
type RegionalPickupSlotItemRule interface {
	Check(item *RegionalPickupSlotItem) []string
}

type RegionalPickupSlotItemRequiredCodeRule struct {
	Message string
}

var _ RegionalPickupSlotItemRule = (*RegionalPickupSlotItemRequiredCodeRule)(nil)

func (r *RegionalPickupSlotItemRequiredCodeRule) Check(item *RegionalPickupSlotItem) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalPickupSlotItemLabelLengthRule struct {
	MaxLength int
}

var _ RegionalPickupSlotItemRule = (*RegionalPickupSlotItemLabelLengthRule)(nil)

func (r *RegionalPickupSlotItemLabelLengthRule) Check(item *RegionalPickupSlotItem) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalPickupSlotItemFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalPickupSlotItemRule = (*RegionalPickupSlotItemFloorValueRangeRule)(nil)

func (r *RegionalPickupSlotItemFloorValueRangeRule) Check(item *RegionalPickupSlotItem) []string {
	value := item.FloorValue
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalPickupSlotItemValidator runs every rule of a regional pickup slot item.
type RegionalPickupSlotItemValidator struct {
	Rules []RegionalPickupSlotItemRule
}

func (r *RegionalPickupSlotItemValidator) Validate(item *RegionalPickupSlotItem) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalPickupSlotItemValidator) RequireValid(item *RegionalPickupSlotItem) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalPickupSlotItemValidator) ValidateAll(items []*RegionalPickupSlotItem) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalPickupSlotItemValidator() *RegionalPickupSlotItemValidator {
	return &RegionalPickupSlotItemValidator{
		Rules: []RegionalPickupSlotItemRule{
			&RegionalPickupSlotItemRequiredCodeRule{Message: "regional pickup slot item needs an entry"},
			&RegionalPickupSlotItemLabelLengthRule{MaxLength: 3600},
			&RegionalPickupSlotItemFloorValueRangeRule{Min: 3.3, Max: 324.4},
		},
	}
}

// RegionalPickupSlotItemStore keeps regional pickup slot items by code.
type RegionalPickupSlotItemStore interface {
	Find(code string) (*RegionalPickupSlotItem, bool)
	Save(item *RegionalPickupSlotItem)
	Remove(code string) bool
	List() []*RegionalPickupSlotItem
}

// MemoryRegionalPickupSlotItemStore keeps records in memory, in the order they were first saved.
type MemoryRegionalPickupSlotItemStore struct {
	Items map[string]*RegionalPickupSlotItem
	Order []string
}

var _ RegionalPickupSlotItemStore = (*MemoryRegionalPickupSlotItemStore)(nil)

func (m *MemoryRegionalPickupSlotItemStore) Find(code string) (*RegionalPickupSlotItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalPickupSlotItemStore) Save(item *RegionalPickupSlotItem) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalPickupSlotItemStore) Remove(code string) bool {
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

func (m *MemoryRegionalPickupSlotItemStore) List() []*RegionalPickupSlotItem {
	out := []*RegionalPickupSlotItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalPickupSlotItemStore() RegionalPickupSlotItemStore {
	return &MemoryRegionalPickupSlotItemStore{Items: map[string]*RegionalPickupSlotItem{}, Order: []string{}}
}

// CachedRegionalPickupSlotItemStore serves reads from a short-lived cache in front of another store.
type CachedRegionalPickupSlotItemStore struct {
	Inner  RegionalPickupSlotItemStore
	Cache  *cache.TTLCache[*RegionalPickupSlotItem]
	Hits   int
	Misses int
}

var _ RegionalPickupSlotItemStore = (*CachedRegionalPickupSlotItemStore)(nil)

func (c *CachedRegionalPickupSlotItemStore) Find(code string) (*RegionalPickupSlotItem, bool) {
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

func (c *CachedRegionalPickupSlotItemStore) Save(item *RegionalPickupSlotItem) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalPickupSlotItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalPickupSlotItemStore) List() []*RegionalPickupSlotItem {
	return c.Inner.List()
}

func NewCachedRegionalPickupSlotItemStore(inner RegionalPickupSlotItemStore, ttl int, clockValue clock.Clock) RegionalPickupSlotItemStore {
	return &CachedRegionalPickupSlotItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalPickupSlotItem](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalPickupSlotItemQuery selects regional pickup slot items. Empty fields match all.
type RegionalPickupSlotItemQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (r *RegionalPickupSlotItemQuery) Matches(item *RegionalPickupSlotItem) bool {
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

func (r *RegionalPickupSlotItemQuery) Apply(items []*RegionalPickupSlotItem) []*RegionalPickupSlotItem {
	matched := collections.Filter(items, func(candidate *RegionalPickupSlotItem) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalPickupSlotItems(store RegionalPickupSlotItemStore, query *RegionalPickupSlotItemQuery) []*RegionalPickupSlotItem {
	return query.Apply(store.List())
}

// RegionalPickupSlotItemStep is one step of the regional pickup slot item calculation.
type RegionalPickupSlotItemStep interface {
	Describe() string
	Adjust(item *RegionalPickupSlotItem, value float64) float64
}

type RoundingRegionalPickupSlotItemAdjuster struct {
	Step float64
}

var _ RegionalPickupSlotItemStep = (*RoundingRegionalPickupSlotItemAdjuster)(nil)

func (r *RoundingRegionalPickupSlotItemAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalPickupSlotItemAdjuster) Adjust(item *RegionalPickupSlotItem, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedRegionalPickupSlotItemAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalPickupSlotItemStep = (*FlaggedRegionalPickupSlotItemAdjuster)(nil)

func (f *FlaggedRegionalPickupSlotItemAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalPickupSlotItemAdjuster) Adjust(item *RegionalPickupSlotItem, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionalPickupSlotItemThresholdOffsetAdjuster struct {
	Weight float64
}

var _ RegionalPickupSlotItemStep = (*RegionalPickupSlotItemThresholdOffsetAdjuster)(nil)

func (r *RegionalPickupSlotItemThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", r.Weight)
}

func (r *RegionalPickupSlotItemThresholdOffsetAdjuster) Adjust(item *RegionalPickupSlotItem, value float64) float64 {
	return value + item.Threshold*r.Weight
}

// RegionalPickupSlotItemEngine runs the regional pickup slot item steps in order and keeps a trace of each.
type RegionalPickupSlotItemEngine struct {
	Steps   []RegionalPickupSlotItemStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalPickupSlotItemEngine) Compute(item *RegionalPickupSlotItem) float64 {
	current := item.ProjectedValue()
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

func (r *RegionalPickupSlotItemEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalPickupSlotItemEngine) EvaluateAll(items []*RegionalPickupSlotItem) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalPickupSlotItemEngine(flagsValue *flags.Registry) *RegionalPickupSlotItemEngine {
	return &RegionalPickupSlotItemEngine{
		Steps: []RegionalPickupSlotItemStep{
			&RoundingRegionalPickupSlotItemAdjuster{Step: 0.25},
			&FlaggedRegionalPickupSlotItemAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-pickup-slot-item-pending",
				Percent: 2.0,
			},
			&RegionalPickupSlotItemThresholdOffsetAdjuster{Weight: 1.23},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 14655.1,
	}
}

// RegionalPickupSlotItemReport totals of regional pickup slot items by label.
type RegionalPickupSlotItemReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalPickupSlotItemReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalPickupSlotItemReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalPickupSlotItemReport(title string, items []*RegionalPickupSlotItem, clockValue clock.Clock) *RegionalPickupSlotItemReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &RegionalPickupSlotItemReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalPickupSlotItemManager moves regional pickup slot items through their life cycle and keeps a journal
// of what it did.
type RegionalPickupSlotItemManager struct {
	Store     RegionalPickupSlotItemStore
	Validator *RegionalPickupSlotItemValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalPickupSlotItemEngine
}

func (r *RegionalPickupSlotItemManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalPickupSlotItemManager) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional pickup slot item %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalPickupSlotItemStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RegionalPickupSlotItemManager) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional pickup slot item %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalPickupSlotItemStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RegionalPickupSlotItemManager) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional pickup slot item %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalPickupSlotItemManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRegionalPickupSlotItemManager(store RegionalPickupSlotItemStore, clockValue clock.Clock, flagsValue *flags.Registry) *RegionalPickupSlotItemManager {
	return &RegionalPickupSlotItemManager{
		Store:     store,
		Validator: DefaultRegionalPickupSlotItemValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalPickupSlotItemEngine(flagsValue),
	}
}

func RegionalPickupSlotItemSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// RegionalPickupSlotItemBudgetFit counts how many amounts fit in a budget of 99975.0, in order.
func RegionalPickupSlotItemBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99975.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalPickupSlotItemBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeRegionalPickupSlotItemLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
