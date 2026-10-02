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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistSlotStatus where a stylist slot is in its life cycle.
type StylistSlotStatus string

const (
	StylistSlotStatusRequested StylistSlotStatus = "requested"
	StylistSlotStatusGranted   StylistSlotStatus = "granted"
	StylistSlotStatusRevoked   StylistSlotStatus = "revoked"
	StylistSlotStatusExpired   StylistSlotStatus = "expired"
)

// StylistSlot is a stylist slot as the stylist team keeps it.
type StylistSlot struct {
	Code      string
	Title     string
	Country   string
	Margin    float64
	UnitPrice float64
	ListPrice float64
	Source    string
	Region    string
	Currency  string
	Priority  int
	Capacity  int
	Status    StylistSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistSlot) IsTerminal() bool {
	switch s.Status {
	case StylistSlotStatusExpired:
		return true
	}
	return false
}

func (s *StylistSlot) CanMoveTo(next StylistSlotStatus) bool {
	switch s.Status {
	case StylistSlotStatusRequested:
		return next == StylistSlotStatusRevoked || next == StylistSlotStatusExpired
	case StylistSlotStatusGranted:
		switch next {
		case StylistSlotStatusRevoked:
			return true
		}
		return false
	case StylistSlotStatusRevoked:
		return next == StylistSlotStatusExpired
	}
	return false
}

func (s *StylistSlot) MoveTo(next StylistSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistSlot) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *StylistSlot) EffectiveLoad() float64 {
	return math.Round((s.ListPrice+s.Margin)*100) / 100
}

func (s *StylistSlot) Copy() *StylistSlot {
	return &StylistSlot{
		Code:      s.Code,
		Title:     s.Title,
		Country:   s.Country,
		Margin:    s.Margin,
		UnitPrice: s.UnitPrice,
		ListPrice: s.ListPrice,
		Source:    s.Source,
		Region:    s.Region,
		Currency:  s.Currency,
		Priority:  s.Priority,
		Capacity:  s.Capacity,
		Status:    s.Status,
	}
}

func (s *StylistSlot) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewStylistSlot starts a stylist slot in status requested.
func NewStylistSlot(code string, title string) *StylistSlot {
	return &StylistSlot{
		Code:      code,
		Title:     title,
		Country:   "",
		Margin:    0.0,
		UnitPrice: 0.0,
		ListPrice: 0.0,
		Source:    "",
		Region:    "",
		Currency:  "",
		Priority:  0,
		Capacity:  0,
		Status:    StylistSlotStatusRequested,
	}
}

// StylistSlotRule is a rule a stylist slot must pass. Check returns its problems, or none.
type StylistSlotRule interface {
	Check(item *StylistSlot) []string
}

type StylistSlotPriorityRangeRule struct {
	Min int
	Max int
}

var _ StylistSlotRule = (*StylistSlotPriorityRangeRule)(nil)

func (s *StylistSlotPriorityRangeRule) Check(item *StylistSlot) []string {
	value := item.Priority
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistSlotAllowedSourceRule struct {
	Allowed []string
}

var _ StylistSlotRule = (*StylistSlotAllowedSourceRule)(nil)

func (s *StylistSlotAllowedSourceRule) Check(item *StylistSlot) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is duplicated", item.Source)}
	}
	return []string{}
}

type StylistSlotRequiredCountryRule struct {
	Message string
}

var _ StylistSlotRule = (*StylistSlotRequiredCountryRule)(nil)

func (s *StylistSlotRequiredCountryRule) Check(item *StylistSlot) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistSlotValidator runs every rule of a stylist slot.
type StylistSlotValidator struct {
	Rules []StylistSlotRule
}

func (s *StylistSlotValidator) Validate(item *StylistSlot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistSlotValidator) RequireValid(item *StylistSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistSlotValidator) ValidateAll(items []*StylistSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistSlotValidator() *StylistSlotValidator {
	return &StylistSlotValidator{
		Rules: []StylistSlotRule{
			&StylistSlotPriorityRangeRule{Min: 16, Max: 32},
			&StylistSlotAllowedSourceRule{Allowed: []string{}},
			&StylistSlotRequiredCountryRule{Message: "stylist slot needs a value"},
		},
	}
}

// StylistSlotStore keeps stylist slots by code.
type StylistSlotStore interface {
	Find(code string) (*StylistSlot, bool)
	Save(item *StylistSlot)
	Remove(code string) bool
	List() []*StylistSlot
}

// MemoryStylistSlotStore keeps records in memory, in the order they were first saved.
type MemoryStylistSlotStore struct {
	Items map[string]*StylistSlot
	Order []string
}

var _ StylistSlotStore = (*MemoryStylistSlotStore)(nil)

func (m *MemoryStylistSlotStore) Find(code string) (*StylistSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistSlotStore) Save(item *StylistSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistSlotStore) Remove(code string) bool {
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

func (m *MemoryStylistSlotStore) List() []*StylistSlot {
	out := []*StylistSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistSlotStore() StylistSlotStore {
	return &MemoryStylistSlotStore{Items: map[string]*StylistSlot{}, Order: []string{}}
}

// CachedStylistSlotStore serves reads from a short-lived cache in front of another store.
type CachedStylistSlotStore struct {
	Inner  StylistSlotStore
	Cache  *cache.TTLCache[*StylistSlot]
	Hits   int
	Misses int
}

var _ StylistSlotStore = (*CachedStylistSlotStore)(nil)

func (c *CachedStylistSlotStore) Find(code string) (*StylistSlot, bool) {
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

func (c *CachedStylistSlotStore) Save(item *StylistSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistSlotStore) List() []*StylistSlot {
	return c.Inner.List()
}

func NewCachedStylistSlotStore(inner StylistSlotStore, ttl int, clockValue clock.Clock) StylistSlotStore {
	return &CachedStylistSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistSlotQuery selects stylist slots. Empty fields match all.
type StylistSlotQuery struct {
	Country      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *StylistSlotQuery) Matches(item *StylistSlot) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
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

func (s *StylistSlotQuery) Apply(items []*StylistSlot) []*StylistSlot {
	matched := collections.Filter(items, func(candidate *StylistSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistSlots(store StylistSlotStore, query *StylistSlotQuery) []*StylistSlot {
	return query.Apply(store.List())
}

// StylistSlotFactor is one step of the stylist slot calculation.
type StylistSlotFactor interface {
	Describe() string
	Adjust(item *StylistSlot, value float64) float64
}

type TieredStylistSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistSlotFactor = (*TieredStylistSlotAdjuster)(nil)

func (tssa *TieredStylistSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredStylistSlotAdjuster) Adjust(item *StylistSlot, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type CountryStylistSlotAdjuster struct {
	Factors map[string]float64
}

var _ StylistSlotFactor = (*CountryStylistSlotAdjuster)(nil)

func (c *CountryStylistSlotAdjuster) Describe() string {
	return "by country"
}

func (c *CountryStylistSlotAdjuster) Adjust(item *StylistSlot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStylistSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistSlotFactor = (*FlaggedStylistSlotAdjuster)(nil)

func (f *FlaggedStylistSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistSlotAdjuster) Adjust(item *StylistSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StylistSlotEngine runs the stylist slot steps in order and keeps a trace of each.
type StylistSlotEngine struct {
	Steps   []StylistSlotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistSlotEngine) Evaluate(item *StylistSlot) float64 {
	current := item.EffectiveLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistSlotEngine) EvaluateAll(items []*StylistSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistSlotEngine(flagsValue *flags.Registry) *StylistSlotEngine {
	return &StylistSlotEngine{
		Steps: []StylistSlotFactor{
			&TieredStylistSlotAdjuster{Bounds: []float64{7156.0, 8785.0}, Rates: []float64{0.84, 1.03}},
			&CountryStylistSlotAdjuster{
				Factors: map[string]float64{"central": 1.3, "south": 0.95, "north": 0.96},
			},
			&FlaggedStylistSlotAdjuster{Flags: flagsValue, Flag: "stylist-slot-rolling", Percent: -6.9},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 82715.4,
	}
}

// StylistSlotReport totals of stylist slots by country.
type StylistSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistSlotReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildStylistSlotReport(title string, items []*StylistSlot, clockValue clock.Clock) *StylistSlotReport {
	groups := collections.GroupBy(items, func(entry *StylistSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistSlot) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func StylistSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeStylistSlot runs the default retry policy against a probe that succeeds late.
func ProbeStylistSlot() int {
	policy := retry.DefaultPolicy("stylist-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
