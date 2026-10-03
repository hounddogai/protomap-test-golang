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

// StylistEntryStatus where a stylist entry is in its life cycle.
type StylistEntryStatus string

const (
	StylistEntryStatusPlanned    StylistEntryStatus = "planned"
	StylistEntryStatusScheduled  StylistEntryStatus = "scheduled"
	StylistEntryStatusInProgress StylistEntryStatus = "in_progress"
	StylistEntryStatusCompleted  StylistEntryStatus = "completed"
	StylistEntryStatusCancelled  StylistEntryStatus = "cancelled"
)

// StylistEntry is a stylist entry as the stylist team keeps it.
type StylistEntry struct {
	Code       string
	Name       string
	Region     string
	Source     string
	Attributes map[string]string
	ListPrice  float64
	Status     StylistEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistEntry) IsTerminal() bool {
	switch s.Status {
	case StylistEntryStatusCancelled:
		return true
	}
	return false
}

func (s *StylistEntry) CanMoveTo(next StylistEntryStatus) bool {
	switch s.Status {
	case StylistEntryStatusPlanned:
		switch next {
		case StylistEntryStatusInProgress, StylistEntryStatusCancelled:
			return true
		}
		return false
	case StylistEntryStatusScheduled:
		return next == StylistEntryStatusCompleted
	case StylistEntryStatusInProgress:
		return next == StylistEntryStatusCancelled
	case StylistEntryStatusCompleted:
		return next == StylistEntryStatusCancelled
	}
	return false
}

func (s *StylistEntry) MoveTo(next StylistEntryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist entry %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistEntry) Label() string {
	return fmt.Sprintf("%v %v", "stylist entry", s.Code)
}

func (s *StylistEntry) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StylistEntry) MeasuredValue() float64 {
	return s.ListPrice
}

func (s *StylistEntry) Copy() *StylistEntry {
	return &StylistEntry{
		Code:       s.Code,
		Name:       s.Name,
		Region:     s.Region,
		Source:     s.Source,
		Attributes: s.Attributes,
		ListPrice:  s.ListPrice,
		Status:     s.Status,
	}
}

func (s *StylistEntry) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewStylistEntry starts a stylist entry in status planned.
func NewStylistEntry(code string, name string) *StylistEntry {
	return &StylistEntry{
		Code:       code,
		Name:       name,
		Region:     "",
		Source:     "",
		Attributes: map[string]string{},
		ListPrice:  0.0,
		Status:     StylistEntryStatusPlanned,
	}
}

// StylistEntryRule is a rule a stylist entry must pass. Check returns its problems, or none.
type StylistEntryRule interface {
	Check(item *StylistEntry) []string
}

type StylistEntryListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ StylistEntryRule = (*StylistEntryListPriceRangeRule)(nil)

func (s *StylistEntryListPriceRangeRule) Check(item *StylistEntry) []string {
	value := item.ListPrice
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, s.Max))
	}
	return problems
}

type StylistEntryRequiredNameRule struct {
	Message string
}

var _ StylistEntryRule = (*StylistEntryRequiredNameRule)(nil)

func (s *StylistEntryRequiredNameRule) Check(item *StylistEntry) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistEntryCodePrefixRule struct {
	Prefix string
}

var _ StylistEntryRule = (*StylistEntryCodePrefixRule)(nil)

func (s *StylistEntryCodePrefixRule) Check(item *StylistEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistEntryAllowedRegionRule struct {
	Allowed []string
}

var _ StylistEntryRule = (*StylistEntryAllowedRegionRule)(nil)

func (s *StylistEntryAllowedRegionRule) Check(item *StylistEntry) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is unknown", item.Region)}
	}
	return []string{}
}

// StylistEntryValidator runs every rule of a stylist entry.
type StylistEntryValidator struct {
	Rules []StylistEntryRule
}

func (s *StylistEntryValidator) Validate(item *StylistEntry) []string {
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

func (s *StylistEntryValidator) RequireValid(item *StylistEntry) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistEntryValidator) ValidateAll(items []*StylistEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistEntryValidator() *StylistEntryValidator {
	return &StylistEntryValidator{
		Rules: []StylistEntryRule{
			&StylistEntryListPriceRangeRule{Min: 3.4, Max: 2738.1},
			&StylistEntryRequiredNameRule{Message: "stylist entry needs an entry"},
			&StylistEntryCodePrefixRule{Prefix: "REF"},
			&StylistEntryAllowedRegionRule{Allowed: []string{}},
		},
	}
}

// StylistEntryStore keeps stylist entries by code.
type StylistEntryStore interface {
	Find(code string) (*StylistEntry, bool)
	Save(item *StylistEntry)
	Remove(code string) bool
	List() []*StylistEntry
}

// MemoryStylistEntryStore keeps records in memory, in the order they were first saved.
type MemoryStylistEntryStore struct {
	Items map[string]*StylistEntry
	Order []string
}

var _ StylistEntryStore = (*MemoryStylistEntryStore)(nil)

func (m *MemoryStylistEntryStore) Find(code string) (*StylistEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistEntryStore) Save(item *StylistEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistEntryStore) Remove(code string) bool {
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

func (m *MemoryStylistEntryStore) List() []*StylistEntry {
	out := []*StylistEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistEntryStore() StylistEntryStore {
	return &MemoryStylistEntryStore{Items: map[string]*StylistEntry{}, Order: []string{}}
}

// CachedStylistEntryStore serves reads from a short-lived cache in front of another store.
type CachedStylistEntryStore struct {
	Inner  StylistEntryStore
	Cache  *cache.TTLCache[*StylistEntry]
	Hits   int
	Misses int
}

var _ StylistEntryStore = (*CachedStylistEntryStore)(nil)

func (c *CachedStylistEntryStore) Find(code string) (*StylistEntry, bool) {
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

func (c *CachedStylistEntryStore) Save(item *StylistEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistEntryStore) List() []*StylistEntry {
	return c.Inner.List()
}

func NewCachedStylistEntryStore(inner StylistEntryStore, ttl int, clockValue clock.Clock) StylistEntryStore {
	return &CachedStylistEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistEntryQuery selects stylist entries. Empty fields match all.
type StylistEntryQuery struct {
	Region       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *StylistEntryQuery) Matches(item *StylistEntry) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistEntryQuery) Apply(items []*StylistEntry) []*StylistEntry {
	matched := collections.Filter(items, func(candidate *StylistEntry) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistEntries(store StylistEntryStore, query *StylistEntryQuery) []*StylistEntry {
	return query.Apply(store.List())
}

// StylistEntryFactor is one step of the stylist entry calculation.
type StylistEntryFactor interface {
	Describe() string
	Adjust(item *StylistEntry, value float64) float64
}

type PercentStylistEntryAdjuster struct {
	Percent float64
}

var _ StylistEntryFactor = (*PercentStylistEntryAdjuster)(nil)

func (p *PercentStylistEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistEntryAdjuster) Adjust(item *StylistEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedStylistEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistEntryFactor = (*FlaggedStylistEntryAdjuster)(nil)

func (f *FlaggedStylistEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistEntryAdjuster) Adjust(item *StylistEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type StylistEntryListPriceOffsetAdjuster struct {
	Weight float64
}

var _ StylistEntryFactor = (*StylistEntryListPriceOffsetAdjuster)(nil)

func (s *StylistEntryListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", s.Weight)
}

func (s *StylistEntryListPriceOffsetAdjuster) Adjust(item *StylistEntry, value float64) float64 {
	return value + item.ListPrice*s.Weight
}

type RoundingStylistEntryAdjuster struct {
	Step float64
}

var _ StylistEntryFactor = (*RoundingStylistEntryAdjuster)(nil)

func (r *RoundingStylistEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistEntryAdjuster) Adjust(item *StylistEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RegionStylistEntryAdjuster struct {
	Factors map[string]float64
}

var _ StylistEntryFactor = (*RegionStylistEntryAdjuster)(nil)

func (r *RegionStylistEntryAdjuster) Describe() string {
	return "by region"
}

func (r *RegionStylistEntryAdjuster) Adjust(item *StylistEntry, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// StylistEntryEngine runs the stylist entry steps in order and keeps a trace of each.
type StylistEntryEngine struct {
	Steps   []StylistEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistEntryEngine) Price(item *StylistEntry) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StylistEntryEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistEntryEngine) EvaluateAll(items []*StylistEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStylistEntryEngine(flagsValue *flags.Registry) *StylistEntryEngine {
	return &StylistEntryEngine{
		Steps: []StylistEntryFactor{
			&PercentStylistEntryAdjuster{Percent: -23.8},
			&FlaggedStylistEntryAdjuster{Flags: flagsValue, Flag: "stylist-entry-adaptive", Percent: -0.9},
			&StylistEntryListPriceOffsetAdjuster{Weight: 1.93},
			&RoundingStylistEntryAdjuster{Step: 0.1},
			&RegionStylistEntryAdjuster{Factors: map[string]float64{"online": 0.94, "north": 0.83}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 34785.8,
	}
}

// StylistEntryReport totals of stylist entries by region.
type StylistEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistEntryReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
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

func BuildStylistEntryReport(title string, items []*StylistEntry, clockValue clock.Clock) *StylistEntryReport {
	groups := collections.GroupBy(items, func(entry *StylistEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistEntry) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistEntryManager moves stylist entries through their life cycle and keeps a journal of what it did.
type StylistEntryManager struct {
	Store     StylistEntryStore
	Validator *StylistEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistEntryEngine
}

func (s *StylistEntryManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistEntryManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist entry %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistEntryStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *StylistEntryManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist entry %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistEntryStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *StylistEntryManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist entry %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistEntryManager) ReviewStale(cutoff int) int {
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

func NewStylistEntryManager(store StylistEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *StylistEntryManager {
	return &StylistEntryManager{
		Store:     store,
		Validator: DefaultStylistEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistEntryEngine(flagsValue),
	}
}

func StylistEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyStylistEntry names the band a stylist entry score falls in.
func ClassifyStylistEntry(score float64) string {
	if score < 19.4 {
		return "high"
	}
	if score < 76.8 {
		return "medium"
	}
	if score < 77.3 {
		return "watch"
	}
	return "minimal"
}

func StylistEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// StylistEntryBudgetFit counts how many amounts fit in a budget of 42164.0, in order.
func StylistEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42164.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
