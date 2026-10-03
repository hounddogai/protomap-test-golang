// Package slot holds the scheduled funnel slot records of insights's funnel work, and the rules, stores, and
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

// ScheduledFunnelSlotStatus where a scheduled funnel slot is in its life cycle.
type ScheduledFunnelSlotStatus string

const (
	ScheduledFunnelSlotStatusIdle     ScheduledFunnelSlotStatus = "idle"
	ScheduledFunnelSlotStatusWarming  ScheduledFunnelSlotStatus = "warming"
	ScheduledFunnelSlotStatusReady    ScheduledFunnelSlotStatus = "ready"
	ScheduledFunnelSlotStatusDraining ScheduledFunnelSlotStatus = "draining"
	ScheduledFunnelSlotStatusStopped  ScheduledFunnelSlotStatus = "stopped"
)

// ScheduledFunnelSlot is a scheduled funnel slot. Its code is unique within a tenant.
type ScheduledFunnelSlot struct {
	Code      string
	Title     string
	Archived  bool
	TaxCode   string
	Cost      float64
	Label     string
	ListPrice float64
	Status    ScheduledFunnelSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledFunnelSlot) IsTerminal() bool {
	switch s.Status {
	case ScheduledFunnelSlotStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledFunnelSlot) CanMoveTo(next ScheduledFunnelSlotStatus) bool {
	switch s.Status {
	case ScheduledFunnelSlotStatusIdle:
		return next == ScheduledFunnelSlotStatusReady
	case ScheduledFunnelSlotStatusWarming:
		return next == ScheduledFunnelSlotStatusStopped
	case ScheduledFunnelSlotStatusReady:
		return next == ScheduledFunnelSlotStatusDraining
	case ScheduledFunnelSlotStatusDraining:
		switch next {
		case ScheduledFunnelSlotStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledFunnelSlot) MoveTo(next ScheduledFunnelSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled funnel slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledFunnelSlot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ScheduledFunnelSlot) AdjustedTotal() float64 {
	return math.Round(s.ListPrice*s.Cost*100) / 100
}

func (s *ScheduledFunnelSlot) Copy() *ScheduledFunnelSlot {
	return &ScheduledFunnelSlot{
		Code:      s.Code,
		Title:     s.Title,
		Archived:  s.Archived,
		TaxCode:   s.TaxCode,
		Cost:      s.Cost,
		Label:     s.Label,
		ListPrice: s.ListPrice,
		Status:    s.Status,
	}
}

func (s *ScheduledFunnelSlot) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScheduledFunnelSlot starts a scheduled funnel slot in status idle.
func NewScheduledFunnelSlot(code string, title string) *ScheduledFunnelSlot {
	return &ScheduledFunnelSlot{
		Code:      code,
		Title:     title,
		Archived:  false,
		TaxCode:   "",
		Cost:      0.0,
		Label:     "",
		ListPrice: 0.0,
		Status:    ScheduledFunnelSlotStatusIdle,
	}
}

// ScheduledFunnelSlotRule is a rule a scheduled funnel slot must pass. Check returns its problems, or none.
type ScheduledFunnelSlotRule interface {
	Check(item *ScheduledFunnelSlot) []string
}

type ScheduledFunnelSlotCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledFunnelSlotRule = (*ScheduledFunnelSlotCodeLengthRule)(nil)

func (s *ScheduledFunnelSlotCodeLengthRule) Check(item *ScheduledFunnelSlot) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledFunnelSlotTaxCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledFunnelSlotRule = (*ScheduledFunnelSlotTaxCodeLengthRule)(nil)

func (s *ScheduledFunnelSlotTaxCodeLengthRule) Check(item *ScheduledFunnelSlot) []string {
	size := len(item.TaxCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledFunnelSlotRequiredTitleRule struct {
	Message string
}

var _ ScheduledFunnelSlotRule = (*ScheduledFunnelSlotRequiredTitleRule)(nil)

func (s *ScheduledFunnelSlotRequiredTitleRule) Check(item *ScheduledFunnelSlot) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledFunnelSlotCostRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledFunnelSlotRule = (*ScheduledFunnelSlotCostRangeRule)(nil)

func (s *ScheduledFunnelSlotCostRangeRule) Check(item *ScheduledFunnelSlot) []string {
	value := item.Cost
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledFunnelSlotCodePrefixRule struct {
	Prefix string
}

var _ ScheduledFunnelSlotRule = (*ScheduledFunnelSlotCodePrefixRule)(nil)

func (s *ScheduledFunnelSlotCodePrefixRule) Check(item *ScheduledFunnelSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ScheduledFunnelSlotValidator runs every rule of a scheduled funnel slot.
type ScheduledFunnelSlotValidator struct {
	Rules []ScheduledFunnelSlotRule
}

func (s *ScheduledFunnelSlotValidator) Validate(item *ScheduledFunnelSlot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScheduledFunnelSlotValidator) RequireValid(item *ScheduledFunnelSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledFunnelSlotValidator) ValidateAll(items []*ScheduledFunnelSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledFunnelSlotValidator() *ScheduledFunnelSlotValidator {
	return &ScheduledFunnelSlotValidator{
		Rules: []ScheduledFunnelSlotRule{
			&ScheduledFunnelSlotCodeLengthRule{MaxLength: 64},
			&ScheduledFunnelSlotTaxCodeLengthRule{MaxLength: 1000},
			&ScheduledFunnelSlotRequiredTitleRule{Message: "scheduled funnel slot needs an entry"},
			&ScheduledFunnelSlotCostRangeRule{Min: 1.4, Max: 4270.3},
			&ScheduledFunnelSlotCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ScheduledFunnelSlotStore keeps scheduled funnel slots by code.
type ScheduledFunnelSlotStore interface {
	Find(code string) (*ScheduledFunnelSlot, bool)
	Save(item *ScheduledFunnelSlot)
	Remove(code string) bool
	List() []*ScheduledFunnelSlot
}

// MemoryScheduledFunnelSlotStore keeps records in memory, in the order they were first saved.
type MemoryScheduledFunnelSlotStore struct {
	Items map[string]*ScheduledFunnelSlot
	Order []string
}

var _ ScheduledFunnelSlotStore = (*MemoryScheduledFunnelSlotStore)(nil)

func (m *MemoryScheduledFunnelSlotStore) Find(code string) (*ScheduledFunnelSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledFunnelSlotStore) Save(item *ScheduledFunnelSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledFunnelSlotStore) Remove(code string) bool {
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

func (m *MemoryScheduledFunnelSlotStore) List() []*ScheduledFunnelSlot {
	out := []*ScheduledFunnelSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledFunnelSlotStore() ScheduledFunnelSlotStore {
	return &MemoryScheduledFunnelSlotStore{Items: map[string]*ScheduledFunnelSlot{}, Order: []string{}}
}

// CachedScheduledFunnelSlotStore serves reads from a short-lived cache in front of another store.
type CachedScheduledFunnelSlotStore struct {
	Inner  ScheduledFunnelSlotStore
	Cache  *cache.TTLCache[*ScheduledFunnelSlot]
	Hits   int
	Misses int
}

var _ ScheduledFunnelSlotStore = (*CachedScheduledFunnelSlotStore)(nil)

func (c *CachedScheduledFunnelSlotStore) Find(code string) (*ScheduledFunnelSlot, bool) {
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

func (c *CachedScheduledFunnelSlotStore) Save(item *ScheduledFunnelSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledFunnelSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledFunnelSlotStore) List() []*ScheduledFunnelSlot {
	return c.Inner.List()
}

func NewCachedScheduledFunnelSlotStore(inner ScheduledFunnelSlotStore, ttl int, clockValue clock.Clock) ScheduledFunnelSlotStore {
	return &CachedScheduledFunnelSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledFunnelSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledFunnelSlotQuery selects scheduled funnel slots. Empty fields match all.
type ScheduledFunnelSlotQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *ScheduledFunnelSlotQuery) Matches(item *ScheduledFunnelSlot) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledFunnelSlotQuery) Apply(items []*ScheduledFunnelSlot) []*ScheduledFunnelSlot {
	matched := collections.Filter(items, func(candidate *ScheduledFunnelSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledFunnelSlots(store ScheduledFunnelSlotStore, query *ScheduledFunnelSlotQuery) []*ScheduledFunnelSlot {
	return query.Apply(store.List())
}

// ScheduledFunnelSlotAdjuster is one step of the scheduled funnel slot calculation.
type ScheduledFunnelSlotAdjuster interface {
	Describe() string
	Adjust(item *ScheduledFunnelSlot, value float64) float64
}

type CapScheduledFunnelSlotAdjuster struct {
	Cap float64
}

var _ ScheduledFunnelSlotAdjuster = (*CapScheduledFunnelSlotAdjuster)(nil)

func (c *CapScheduledFunnelSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledFunnelSlotAdjuster) Adjust(item *ScheduledFunnelSlot, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumScheduledFunnelSlotAdjuster struct {
	Minimum float64
}

var _ ScheduledFunnelSlotAdjuster = (*MinimumScheduledFunnelSlotAdjuster)(nil)

func (m *MinimumScheduledFunnelSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledFunnelSlotAdjuster) Adjust(item *ScheduledFunnelSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingScheduledFunnelSlotAdjuster struct {
	Step float64
}

var _ ScheduledFunnelSlotAdjuster = (*RoundingScheduledFunnelSlotAdjuster)(nil)

func (r *RoundingScheduledFunnelSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledFunnelSlotAdjuster) Adjust(item *ScheduledFunnelSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScheduledFunnelSlotEngine runs the scheduled funnel slot steps in order and keeps a trace of each.
type ScheduledFunnelSlotEngine struct {
	Steps   []ScheduledFunnelSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledFunnelSlotEngine) Evaluate(item *ScheduledFunnelSlot) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledFunnelSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledFunnelSlotEngine) EvaluateAll(items []*ScheduledFunnelSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScheduledFunnelSlotEngine() *ScheduledFunnelSlotEngine {
	return &ScheduledFunnelSlotEngine{
		Steps: []ScheduledFunnelSlotAdjuster{
			&CapScheduledFunnelSlotAdjuster{Cap: 48920.0},
			&MinimumScheduledFunnelSlotAdjuster{Minimum: 29.7},
			&RoundingScheduledFunnelSlotAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 68755.7,
	}
}

// ScheduledFunnelSlotView how screens and exports show a scheduled funnel slot.
type ScheduledFunnelSlotView struct {
	Code         string
	TitleText    string
	ArchivedText string
	TaxCode      string
	Cost         string
	Label        string
	ListPrice    string
	StatusLabel  string
}

func ToScheduledFunnelSlotView(item *ScheduledFunnelSlot) *ScheduledFunnelSlotView {
	return &ScheduledFunnelSlotView{
		Code:         text.Truncate(item.Code, 64),
		TitleText:    item.Title,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		TaxCode:      item.TaxCode,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Label:        item.Label,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledFunnelSlotViews(items []*ScheduledFunnelSlot) []*ScheduledFunnelSlotView {
	views := []*ScheduledFunnelSlotView{}
	for _, item := range items {
		views = append(views, ToScheduledFunnelSlotView(item))
	}
	return views
}

func SumScheduledFunnelSlotView(view *ScheduledFunnelSlotView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedCost + parsedListPrice, nil
}

// ScheduledFunnelSlotReport totals of scheduled funnel slots by title.
type ScheduledFunnelSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledFunnelSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledFunnelSlotReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScheduledFunnelSlotReport(title string, items []*ScheduledFunnelSlot, clockValue clock.Clock) *ScheduledFunnelSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &ScheduledFunnelSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledFunnelSlotService moves scheduled funnel slots through their life cycle and keeps a journal of
// what it did.
type ScheduledFunnelSlotService struct {
	Store     ScheduledFunnelSlotStore
	Validator *ScheduledFunnelSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledFunnelSlotEngine
}

func (s *ScheduledFunnelSlotService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledFunnelSlotService) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled funnel slot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledFunnelSlotStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ScheduledFunnelSlotService) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled funnel slot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledFunnelSlotStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ScheduledFunnelSlotService) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled funnel slot %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledFunnelSlotService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScheduledFunnelSlotService(store ScheduledFunnelSlotStore, clockValue clock.Clock) *ScheduledFunnelSlotService {
	return &ScheduledFunnelSlotService{
		Store:     store,
		Validator: DefaultScheduledFunnelSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledFunnelSlotEngine(),
	}
}

func MergeScheduledFunnelSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScheduledFunnelSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// NormalizeScheduledFunnelSlotCode puts a scheduled funnel slot code in its canonical SFS- form.
func NormalizeScheduledFunnelSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFS-") {
		return clean
	}
	return fmt.Sprintf("SFS-%v", strings.ReplaceAll(clean, " ", "-"))
}
