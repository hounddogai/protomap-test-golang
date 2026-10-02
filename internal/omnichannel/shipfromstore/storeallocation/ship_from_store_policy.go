package storeallocation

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

// ShipFromStorePolicyRule is a rule a ship from store policy must pass. Check returns its problems, or none.
type ShipFromStorePolicyRule interface {
	Check(item *ShipFromStorePolicy) []string
}

type ShipFromStorePolicyRequiredCodeRule struct {
	Message string
}

var _ ShipFromStorePolicyRule = (*ShipFromStorePolicyRequiredCodeRule)(nil)

func (s *ShipFromStorePolicyRequiredCodeRule) Check(item *ShipFromStorePolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStorePolicyUnitLengthRule struct {
	MaxLength int
}

var _ ShipFromStorePolicyRule = (*ShipFromStorePolicyUnitLengthRule)(nil)

func (s *ShipFromStorePolicyUnitLengthRule) Check(item *ShipFromStorePolicy) []string {
	size := len(item.Unit)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStorePolicyRevisionRangeRule struct {
	Min int
	Max int
}

var _ ShipFromStorePolicyRule = (*ShipFromStorePolicyRevisionRangeRule)(nil)

func (s *ShipFromStorePolicyRevisionRangeRule) Check(item *ShipFromStorePolicy) []string {
	value := item.Revision
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, s.Max))
	}
	return problems
}

type ShipFromStorePolicyRegionLengthRule struct {
	MaxLength int
}

var _ ShipFromStorePolicyRule = (*ShipFromStorePolicyRegionLengthRule)(nil)

func (s *ShipFromStorePolicyRegionLengthRule) Check(item *ShipFromStorePolicy) []string {
	size := len(item.Region)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStorePolicyRequiredTitleRule struct {
	Message string
}

var _ ShipFromStorePolicyRule = (*ShipFromStorePolicyRequiredTitleRule)(nil)

func (s *ShipFromStorePolicyRequiredTitleRule) Check(item *ShipFromStorePolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStorePolicyAllowedUnitRule struct {
	Allowed []string
}

var _ ShipFromStorePolicyRule = (*ShipFromStorePolicyAllowedUnitRule)(nil)

func (s *ShipFromStorePolicyAllowedUnitRule) Check(item *ShipFromStorePolicy) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is missing", item.Unit)}
	}
	return []string{}
}

// ShipFromStorePolicyValidator runs every rule of a ship from store policy.
type ShipFromStorePolicyValidator struct {
	Rules []ShipFromStorePolicyRule
}

func (s *ShipFromStorePolicyValidator) Validate(item *ShipFromStorePolicy) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStorePolicyValidator) RequireValid(item *ShipFromStorePolicy) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStorePolicyValidator) ValidateAll(items []*ShipFromStorePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStorePolicyValidator() *ShipFromStorePolicyValidator {
	return &ShipFromStorePolicyValidator{
		Rules: []ShipFromStorePolicyRule{
			&ShipFromStorePolicyRequiredCodeRule{Message: "ship from store policy needs a value"},
			&ShipFromStorePolicyUnitLengthRule{MaxLength: 64},
			&ShipFromStorePolicyRevisionRangeRule{Min: 32, Max: 3600},
			&ShipFromStorePolicyRegionLengthRule{MaxLength: 32},
			&ShipFromStorePolicyRequiredTitleRule{Message: "ship from store policy needs a value"},
			&ShipFromStorePolicyAllowedUnitRule{Allowed: []string{}},
		},
	}
}

// ShipFromStorePolicyStore keeps ship from store policies by code.
type ShipFromStorePolicyStore interface {
	Find(code string) (*ShipFromStorePolicy, bool)
	Save(item *ShipFromStorePolicy)
	Remove(code string) bool
	List() []*ShipFromStorePolicy
}

// MemoryShipFromStorePolicyStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStorePolicyStore struct {
	Items map[string]*ShipFromStorePolicy
	Order []string
}

var _ ShipFromStorePolicyStore = (*MemoryShipFromStorePolicyStore)(nil)

func (m *MemoryShipFromStorePolicyStore) Find(code string) (*ShipFromStorePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStorePolicyStore) Save(item *ShipFromStorePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStorePolicyStore) Remove(code string) bool {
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

func (m *MemoryShipFromStorePolicyStore) List() []*ShipFromStorePolicy {
	out := []*ShipFromStorePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStorePolicyStore() ShipFromStorePolicyStore {
	return &MemoryShipFromStorePolicyStore{Items: map[string]*ShipFromStorePolicy{}, Order: []string{}}
}

// CachedShipFromStorePolicyStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStorePolicyStore struct {
	Inner  ShipFromStorePolicyStore
	Cache  *cache.TTLCache[*ShipFromStorePolicy]
	Hits   int
	Misses int
}

var _ ShipFromStorePolicyStore = (*CachedShipFromStorePolicyStore)(nil)

func (c *CachedShipFromStorePolicyStore) Find(code string) (*ShipFromStorePolicy, bool) {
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

func (c *CachedShipFromStorePolicyStore) Save(item *ShipFromStorePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStorePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStorePolicyStore) List() []*ShipFromStorePolicy {
	return c.Inner.List()
}

func NewCachedShipFromStorePolicyStore(inner ShipFromStorePolicyStore, ttl int, clockValue clock.Clock) ShipFromStorePolicyStore {
	return &CachedShipFromStorePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStorePolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStorePolicyQuery selects ship from store policies. Empty fields match all.
type ShipFromStorePolicyQuery struct {
	Region        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (s *ShipFromStorePolicyQuery) Matches(item *ShipFromStorePolicy) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.FloorValue < s.MinFloorValue {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStorePolicyQuery) Apply(items []*ShipFromStorePolicy) []*ShipFromStorePolicy {
	matched := collections.Filter(items, func(candidate *ShipFromStorePolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStorePolicies(store ShipFromStorePolicyStore, query *ShipFromStorePolicyQuery) []*ShipFromStorePolicy {
	return query.Apply(store.List())
}

// ShipFromStorePolicyAdjuster is one step of the ship from store policy calculation.
type ShipFromStorePolicyAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStorePolicy, value float64) float64
}

type MinimumShipFromStorePolicyAdjuster struct {
	Minimum float64
}

var _ ShipFromStorePolicyAdjuster = (*MinimumShipFromStorePolicyAdjuster)(nil)

func (m *MinimumShipFromStorePolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStorePolicyAdjuster) Adjust(item *ShipFromStorePolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingShipFromStorePolicyAdjuster struct {
	Step float64
}

var _ ShipFromStorePolicyAdjuster = (*RoundingShipFromStorePolicyAdjuster)(nil)

func (r *RoundingShipFromStorePolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStorePolicyAdjuster) Adjust(item *ShipFromStorePolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ShipFromStorePolicyFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStorePolicyAdjuster = (*ShipFromStorePolicyFloorValueOffsetAdjuster)(nil)

func (s *ShipFromStorePolicyFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", s.Weight)
}

func (s *ShipFromStorePolicyFloorValueOffsetAdjuster) Adjust(item *ShipFromStorePolicy, value float64) float64 {
	return value + item.FloorValue*s.Weight
}

type FlaggedShipFromStorePolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShipFromStorePolicyAdjuster = (*FlaggedShipFromStorePolicyAdjuster)(nil)

func (f *FlaggedShipFromStorePolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShipFromStorePolicyAdjuster) Adjust(item *ShipFromStorePolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ShipFromStorePolicyEngine runs the ship from store policy steps in order and keeps a trace of each.
type ShipFromStorePolicyEngine struct {
	Steps   []ShipFromStorePolicyAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStorePolicyEngine) Price(item *ShipFromStorePolicy) float64 {
	current := item.NetExposure()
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

func (s *ShipFromStorePolicyEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStorePolicyEngine) EvaluateAll(items []*ShipFromStorePolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShipFromStorePolicyEngine(flagsValue *flags.Registry) *ShipFromStorePolicyEngine {
	return &ShipFromStorePolicyEngine{
		Steps: []ShipFromStorePolicyAdjuster{
			&MinimumShipFromStorePolicyAdjuster{Minimum: 8.7},
			&RoundingShipFromStorePolicyAdjuster{Step: 0.1},
			&ShipFromStorePolicyFloorValueOffsetAdjuster{Weight: 1.29},
			&FlaggedShipFromStorePolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "ship-from-store-policy-strict",
				Percent: -3.8,
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 58628.6,
	}
}

// ShipFromStorePolicyView how screens and exports show a ship from store policy.
type ShipFromStorePolicyView struct {
	Code        string
	TitleText   string
	FloorValue  string
	Region      string
	Revision    string
	Unit        string
	StatusLabel string
}

func ToShipFromStorePolicyView(item *ShipFromStorePolicy) *ShipFromStorePolicyView {
	return &ShipFromStorePolicyView{
		Code:        text.Truncate(item.Code, 64),
		TitleText:   item.Title,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Region:      item.Region,
		Revision:    strconv.Itoa(item.Revision),
		Unit:        item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStorePolicyViews(items []*ShipFromStorePolicy) []*ShipFromStorePolicyView {
	views := []*ShipFromStorePolicyView{}
	for _, item := range items {
		views = append(views, ToShipFromStorePolicyView(item))
	}
	return views
}

func SumShipFromStorePolicyView(view *ShipFromStorePolicyView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedFloorValue + float64(parsedRevision), nil
}

// ShipFromStorePolicyReport totals of ship from store policies by region.
type ShipFromStorePolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStorePolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStorePolicyReport) Render() string {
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

func BuildShipFromStorePolicyReport(title string, items []*ShipFromStorePolicy, clockValue clock.Clock) *ShipFromStorePolicyReport {
	groups := collections.GroupBy(items, func(entry *ShipFromStorePolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShipFromStorePolicy) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ShipFromStorePolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ShipFromStorePolicyDesk moves ship from store policies through their life cycle and keeps a journal of what
// it did.
type ShipFromStorePolicyDesk struct {
	Store     ShipFromStorePolicyStore
	Validator *ShipFromStorePolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStorePolicyEngine
}

func (s *ShipFromStorePolicyDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStorePolicyDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store policy %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStorePolicyStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ShipFromStorePolicyDesk) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store policy %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStorePolicyStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ShipFromStorePolicyDesk) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store policy %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStorePolicyDesk) ReviewStale(cutoff int) int {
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

func NewShipFromStorePolicyDesk(store ShipFromStorePolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShipFromStorePolicyDesk {
	return &ShipFromStorePolicyDesk{
		Store:     store,
		Validator: DefaultShipFromStorePolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStorePolicyEngine(flagsValue),
	}
}

func ShipFromStorePolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeShipFromStorePolicyCode puts a ship from store policy code in its canonical SFSP- form.
func NormalizeShipFromStorePolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFSP-") {
		return clean
	}
	return fmt.Sprintf("SFSP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyShipFromStorePolicy names the band a ship from store policy score falls in.
func ClassifyShipFromStorePolicy(score float64) string {
	if score < 3.2 {
		return "high"
	}
	if score < 10.6 {
		return "watch"
	}
	return "medium"
}

func ShipFromStorePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
