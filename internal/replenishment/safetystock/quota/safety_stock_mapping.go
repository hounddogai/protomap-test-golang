package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockMappingStatus where a safety stock mapping is in its life cycle.
type SafetyStockMappingStatus string

const (
	SafetyStockMappingStatusNew     SafetyStockMappingStatus = "new"
	SafetyStockMappingStatusQueued  SafetyStockMappingStatus = "queued"
	SafetyStockMappingStatusRunning SafetyStockMappingStatus = "running"
	SafetyStockMappingStatusDone    SafetyStockMappingStatus = "done"
	SafetyStockMappingStatusFailed  SafetyStockMappingStatus = "failed"
)

// SafetyStockMapping is the record of a safety stock mapping and its current status.
type SafetyStockMapping struct {
	Code         string
	Label        string
	Limit        int
	ContactEmail string
	DiscountRate float64
	ShelfCode    string
	Status       SafetyStockMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockMapping) IsTerminal() bool {
	switch s.Status {
	case SafetyStockMappingStatusFailed:
		return true
	}
	return false
}

func (s *SafetyStockMapping) CanMoveTo(next SafetyStockMappingStatus) bool {
	switch s.Status {
	case SafetyStockMappingStatusNew:
		return next == SafetyStockMappingStatusRunning
	case SafetyStockMappingStatusQueued:
		switch next {
		case SafetyStockMappingStatusDone, SafetyStockMappingStatusFailed:
			return true
		}
		return false
	case SafetyStockMappingStatusRunning:
		switch next {
		case SafetyStockMappingStatusDone, SafetyStockMappingStatusFailed:
			return true
		}
		return false
	case SafetyStockMappingStatusDone:
		return next == SafetyStockMappingStatusFailed
	}
	return false
}

func (s *SafetyStockMapping) MoveTo(next SafetyStockMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockMapping) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SafetyStockMapping) ProjectedVolume() float64 {
	return math.Round((s.DiscountRate+float64(s.Limit))*100) / 100
}

func (s *SafetyStockMapping) Copy() *SafetyStockMapping {
	return &SafetyStockMapping{
		Code:         s.Code,
		Label:        s.Label,
		Limit:        s.Limit,
		ContactEmail: s.ContactEmail,
		DiscountRate: s.DiscountRate,
		ShelfCode:    s.ShelfCode,
		Status:       s.Status,
	}
}

func (s *SafetyStockMapping) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSafetyStockMapping starts a safety stock mapping in status new.
func NewSafetyStockMapping(code string, label string) *SafetyStockMapping {
	return &SafetyStockMapping{
		Code:         code,
		Label:        label,
		Limit:        0,
		ContactEmail: "",
		DiscountRate: 0.0,
		ShelfCode:    "",
		Status:       SafetyStockMappingStatusNew,
	}
}

// SafetyStockMappingRule is a rule a safety stock mapping must pass. Check returns its problems, or none.
type SafetyStockMappingRule interface {
	Check(item *SafetyStockMapping) []string
}

type SafetyStockMappingAllowedShelfCodeRule struct {
	Allowed []string
}

var _ SafetyStockMappingRule = (*SafetyStockMappingAllowedShelfCodeRule)(nil)

func (s *SafetyStockMappingAllowedShelfCodeRule) Check(item *SafetyStockMapping) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is duplicated", item.ShelfCode)}
	}
	return []string{}
}

type SafetyStockMappingLabelLengthRule struct {
	MaxLength int
}

var _ SafetyStockMappingRule = (*SafetyStockMappingLabelLengthRule)(nil)

func (s *SafetyStockMappingLabelLengthRule) Check(item *SafetyStockMapping) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockMappingDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockMappingRule = (*SafetyStockMappingDiscountRateRangeRule)(nil)

func (s *SafetyStockMappingDiscountRateRangeRule) Check(item *SafetyStockMapping) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, s.Max))
	}
	return problems
}

// SafetyStockMappingValidator runs every rule of a safety stock mapping.
type SafetyStockMappingValidator struct {
	Rules []SafetyStockMappingRule
}

func (s *SafetyStockMappingValidator) Validate(item *SafetyStockMapping) []string {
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

func (s *SafetyStockMappingValidator) RequireValid(item *SafetyStockMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockMappingValidator) ValidateAll(items []*SafetyStockMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockMappingValidator() *SafetyStockMappingValidator {
	return &SafetyStockMappingValidator{
		Rules: []SafetyStockMappingRule{
			&SafetyStockMappingAllowedShelfCodeRule{Allowed: []string{}},
			&SafetyStockMappingLabelLengthRule{MaxLength: 3600},
			&SafetyStockMappingDiscountRateRangeRule{Min: 6.2, Max: 398.6},
		},
	}
}

// SafetyStockMappingStore keeps safety stock mappings by code.
type SafetyStockMappingStore interface {
	Find(code string) (*SafetyStockMapping, bool)
	Save(item *SafetyStockMapping)
	Remove(code string) bool
	List() []*SafetyStockMapping
}

// MemorySafetyStockMappingStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockMappingStore struct {
	Items map[string]*SafetyStockMapping
	Order []string
}

var _ SafetyStockMappingStore = (*MemorySafetyStockMappingStore)(nil)

func (m *MemorySafetyStockMappingStore) Find(code string) (*SafetyStockMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockMappingStore) Save(item *SafetyStockMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockMappingStore) Remove(code string) bool {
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

func (m *MemorySafetyStockMappingStore) List() []*SafetyStockMapping {
	out := []*SafetyStockMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockMappingStore() SafetyStockMappingStore {
	return &MemorySafetyStockMappingStore{Items: map[string]*SafetyStockMapping{}, Order: []string{}}
}

// CachedSafetyStockMappingStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockMappingStore struct {
	Inner  SafetyStockMappingStore
	Cache  *cache.TTLCache[*SafetyStockMapping]
	Hits   int
	Misses int
}

var _ SafetyStockMappingStore = (*CachedSafetyStockMappingStore)(nil)

func (c *CachedSafetyStockMappingStore) Find(code string) (*SafetyStockMapping, bool) {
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

func (c *CachedSafetyStockMappingStore) Save(item *SafetyStockMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockMappingStore) List() []*SafetyStockMapping {
	return c.Inner.List()
}

func NewCachedSafetyStockMappingStore(inner SafetyStockMappingStore, ttl int, clockValue clock.Clock) SafetyStockMappingStore {
	return &CachedSafetyStockMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockMappingQuery selects safety stock mappings. Empty fields match all.
type SafetyStockMappingQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (s *SafetyStockMappingQuery) Matches(item *SafetyStockMapping) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.DiscountRate < s.MinDiscountRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockMappingQuery) Apply(items []*SafetyStockMapping) []*SafetyStockMapping {
	matched := collections.Filter(items, func(candidate *SafetyStockMapping) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockMappings(store SafetyStockMappingStore, query *SafetyStockMappingQuery) []*SafetyStockMapping {
	return query.Apply(store.List())
}

// SafetyStockMappingAdjuster is one step of the safety stock mapping calculation.
type SafetyStockMappingAdjuster interface {
	Describe() string
	Adjust(item *SafetyStockMapping, value float64) float64
}

type TieredSafetyStockMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockMappingAdjuster = (*TieredSafetyStockMappingAdjuster)(nil)

func (tssma *TieredSafetyStockMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssma.Bounds))
}

func (tssma *TieredSafetyStockMappingAdjuster) Adjust(item *SafetyStockMapping, value float64) float64 {
	for index := range len(tssma.Bounds) {
		if value <= tssma.Bounds[index] && index < len(tssma.Rates) {
			return value * tssma.Rates[index]
		}
	}
	return value
}

type MinimumSafetyStockMappingAdjuster struct {
	Minimum float64
}

var _ SafetyStockMappingAdjuster = (*MinimumSafetyStockMappingAdjuster)(nil)

func (m *MinimumSafetyStockMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockMappingAdjuster) Adjust(item *SafetyStockMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSafetyStockMappingAdjuster struct {
	Percent float64
}

var _ SafetyStockMappingAdjuster = (*PercentSafetyStockMappingAdjuster)(nil)

func (p *PercentSafetyStockMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockMappingAdjuster) Adjust(item *SafetyStockMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SafetyStockMappingLimitOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockMappingAdjuster = (*SafetyStockMappingLimitOffsetAdjuster)(nil)

func (s *SafetyStockMappingLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", s.Weight)
}

func (s *SafetyStockMappingLimitOffsetAdjuster) Adjust(item *SafetyStockMapping, value float64) float64 {
	return value + float64(item.Limit)*s.Weight
}

type CapSafetyStockMappingAdjuster struct {
	Cap float64
}

var _ SafetyStockMappingAdjuster = (*CapSafetyStockMappingAdjuster)(nil)

func (c *CapSafetyStockMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockMappingAdjuster) Adjust(item *SafetyStockMapping, value float64) float64 {
	return min(value, c.Cap)
}

// SafetyStockMappingEngine runs the safety stock mapping steps in order and keeps a trace of each.
type SafetyStockMappingEngine struct {
	Steps   []SafetyStockMappingAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockMappingEngine) Price(item *SafetyStockMapping) float64 {
	current := item.ProjectedVolume()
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

func (s *SafetyStockMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockMappingEngine) EvaluateAll(items []*SafetyStockMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSafetyStockMappingEngine() *SafetyStockMappingEngine {
	return &SafetyStockMappingEngine{
		Steps: []SafetyStockMappingAdjuster{
			&TieredSafetyStockMappingAdjuster{
				Bounds: []float64{1135.0, 2592.0, 7459.0, 7600.0},
				Rates:  []float64{1.16, 1.18, 0.81, 0.81},
			},
			&MinimumSafetyStockMappingAdjuster{Minimum: 18.6},
			&PercentSafetyStockMappingAdjuster{Percent: 8.2},
			&SafetyStockMappingLimitOffsetAdjuster{Weight: 0.19},
			&CapSafetyStockMappingAdjuster{Cap: 46194.0},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 72399.1,
	}
}

// SafetyStockMappingView how screens and exports show a safety stock mapping.
type SafetyStockMappingView struct {
	Code         string
	Label        string
	Limit        string
	ContactEmail string
	DiscountRate string
	ShelfCode    string
	StatusLabel  string
}

func ToSafetyStockMappingView(item *SafetyStockMapping) *SafetyStockMappingView {
	return &SafetyStockMappingView{
		Code:         item.Code,
		Label:        item.Label,
		Limit:        strconv.Itoa(item.Limit),
		ContactEmail: item.ContactEmail,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ShelfCode:    item.ShelfCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockMappingViews(items []*SafetyStockMapping) []*SafetyStockMappingView {
	views := []*SafetyStockMappingView{}
	for _, item := range items {
		views = append(views, ToSafetyStockMappingView(item))
	}
	return views
}

func SumSafetyStockMappingView(view *SafetyStockMappingView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedLimit) + parsedDiscountRate, nil
}

// SafetyStockMappingReport totals of safety stock mappings by label.
type SafetyStockMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockMappingReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildSafetyStockMappingReport(title string, items []*SafetyStockMapping, clockValue clock.Clock) *SafetyStockMappingReport {
	groups := collections.GroupBy(items, func(entry *SafetyStockMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SafetyStockMapping) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &SafetyStockMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockMappingCoordinator moves safety stock mappings through their life cycle and keeps a journal of
// what it did.
type SafetyStockMappingCoordinator struct {
	Store     SafetyStockMappingStore
	Validator *SafetyStockMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SafetyStockMappingEngine
}

func (s *SafetyStockMappingCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockMappingCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock mapping %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockMappingStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *SafetyStockMappingCoordinator) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock mapping %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockMappingStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *SafetyStockMappingCoordinator) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("safety stock mapping %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SafetyStockMappingCoordinator) ReviewStale(cutoff int) int {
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

func NewSafetyStockMappingCoordinator(store SafetyStockMappingStore, clockValue clock.Clock) *SafetyStockMappingCoordinator {
	return &SafetyStockMappingCoordinator{
		Store:     store,
		Validator: DefaultSafetyStockMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSafetyStockMappingEngine(),
	}
}

func SafetyStockMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeSafetyStockMapping runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockMapping() int {
	policy := retry.DefaultPolicy("safety-stock-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySafetyStockMapping names the band a safety stock mapping score falls in.
func ClassifySafetyStockMapping(score float64) string {
	if score < 5.4 {
		return "elevated"
	}
	if score < 46.6 {
		return "ok"
	}
	if score < 60.1 {
		return "low"
	}
	return "minimal"
}

// NormalizeSafetyStockMappingCode puts a safety stock mapping code in its canonical SSM- form.
func NormalizeSafetyStockMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSM-") {
		return clean
	}
	return fmt.Sprintf("SSM-%v", strings.ReplaceAll(clean, " ", "-"))
}
