package window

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

// ShiftDigestStatus where a shift digest is in its life cycle.
type ShiftDigestStatus string

const (
	ShiftDigestStatusCreated   ShiftDigestStatus = "created"
	ShiftDigestStatusValidated ShiftDigestStatus = "validated"
	ShiftDigestStatusPublished ShiftDigestStatus = "published"
	ShiftDigestStatusRetired   ShiftDigestStatus = "retired"
)

// ShiftDigest is the record of a shift digest and its current status.
type ShiftDigest struct {
	Code     string
	Name     string
	Brand    string
	Aisle    string
	VendorID string
	Minimum  float64
	Status   ShiftDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftDigest) IsTerminal() bool {
	switch s.Status {
	case ShiftDigestStatusRetired:
		return true
	}
	return false
}

func (s *ShiftDigest) CanMoveTo(next ShiftDigestStatus) bool {
	switch s.Status {
	case ShiftDigestStatusCreated:
		switch next {
		case ShiftDigestStatusRetired:
			return true
		}
		return false
	case ShiftDigestStatusValidated:
		return next == ShiftDigestStatusPublished
	case ShiftDigestStatusPublished:
		return next == ShiftDigestStatusRetired
	}
	return false
}

func (s *ShiftDigest) MoveTo(next ShiftDigestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift digest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftDigest) Label() string {
	return fmt.Sprintf("%v %v", "shift digest", s.Code)
}

func (s *ShiftDigest) MeasuredValue() float64 {
	return s.Minimum
}

func (s *ShiftDigest) Copy() *ShiftDigest {
	return &ShiftDigest{
		Code:     s.Code,
		Name:     s.Name,
		Brand:    s.Brand,
		Aisle:    s.Aisle,
		VendorID: s.VendorID,
		Minimum:  s.Minimum,
		Status:   s.Status,
	}
}

func (s *ShiftDigest) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftDigest starts a shift digest in status created.
func NewShiftDigest(code string, name string) *ShiftDigest {
	return &ShiftDigest{
		Code:     code,
		Name:     name,
		Brand:    "",
		Aisle:    "",
		VendorID: "",
		Minimum:  0.0,
		Status:   ShiftDigestStatusCreated,
	}
}

// ShiftDigestRule is a rule a shift digest must pass. Check returns its problems, or none.
type ShiftDigestRule interface {
	Check(item *ShiftDigest) []string
}

type ShiftDigestAllowedVendorIDRule struct {
	Allowed []string
}

var _ ShiftDigestRule = (*ShiftDigestAllowedVendorIDRule)(nil)

func (s *ShiftDigestAllowedVendorIDRule) Check(item *ShiftDigest) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is missing", item.VendorID)}
	}
	return []string{}
}

type ShiftDigestNameLengthRule struct {
	MaxLength int
}

var _ ShiftDigestRule = (*ShiftDigestNameLengthRule)(nil)

func (s *ShiftDigestNameLengthRule) Check(item *ShiftDigest) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftDigestMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftDigestRule = (*ShiftDigestMinimumRangeRule)(nil)

func (s *ShiftDigestMinimumRangeRule) Check(item *ShiftDigest) []string {
	value := item.Minimum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftDigestAisleLengthRule struct {
	MaxLength int
}

var _ ShiftDigestRule = (*ShiftDigestAisleLengthRule)(nil)

func (s *ShiftDigestAisleLengthRule) Check(item *ShiftDigest) []string {
	size := len(item.Aisle)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftDigestRequiredBrandRule struct {
	Message string
}

var _ ShiftDigestRule = (*ShiftDigestRequiredBrandRule)(nil)

func (s *ShiftDigestRequiredBrandRule) Check(item *ShiftDigest) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftDigestValidator runs every rule of a shift digest.
type ShiftDigestValidator struct {
	Rules []ShiftDigestRule
}

func (s *ShiftDigestValidator) Validate(item *ShiftDigest) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftDigestValidator) RequireValid(item *ShiftDigest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftDigestValidator) ValidateAll(items []*ShiftDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftDigestValidator() *ShiftDigestValidator {
	return &ShiftDigestValidator{
		Rules: []ShiftDigestRule{
			&ShiftDigestAllowedVendorIDRule{Allowed: []string{}},
			&ShiftDigestNameLengthRule{MaxLength: 16},
			&ShiftDigestMinimumRangeRule{Min: 8.9, Max: 4535.6},
			&ShiftDigestAisleLengthRule{MaxLength: 1000},
			&ShiftDigestRequiredBrandRule{Message: "shift digest needs an entry"},
		},
	}
}

// ShiftDigestStore keeps shift digests by code.
type ShiftDigestStore interface {
	Find(code string) (*ShiftDigest, bool)
	Save(item *ShiftDigest)
	Remove(code string) bool
	List() []*ShiftDigest
}

// MemoryShiftDigestStore keeps records in memory, in the order they were first saved.
type MemoryShiftDigestStore struct {
	Items map[string]*ShiftDigest
	Order []string
}

var _ ShiftDigestStore = (*MemoryShiftDigestStore)(nil)

func (m *MemoryShiftDigestStore) Find(code string) (*ShiftDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftDigestStore) Save(item *ShiftDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftDigestStore) Remove(code string) bool {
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

func (m *MemoryShiftDigestStore) List() []*ShiftDigest {
	out := []*ShiftDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftDigestStore() ShiftDigestStore {
	return &MemoryShiftDigestStore{Items: map[string]*ShiftDigest{}, Order: []string{}}
}

// CachedShiftDigestStore serves reads from a short-lived cache in front of another store.
type CachedShiftDigestStore struct {
	Inner  ShiftDigestStore
	Cache  *cache.TTLCache[*ShiftDigest]
	Hits   int
	Misses int
}

var _ ShiftDigestStore = (*CachedShiftDigestStore)(nil)

func (c *CachedShiftDigestStore) Find(code string) (*ShiftDigest, bool) {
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

func (c *CachedShiftDigestStore) Save(item *ShiftDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftDigestStore) List() []*ShiftDigest {
	return c.Inner.List()
}

func NewCachedShiftDigestStore(inner ShiftDigestStore, ttl int, clockValue clock.Clock) ShiftDigestStore {
	return &CachedShiftDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftDigest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftDigestQuery selects shift digests. Empty fields match all.
type ShiftDigestQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *ShiftDigestQuery) Matches(item *ShiftDigest) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftDigestQuery) Apply(items []*ShiftDigest) []*ShiftDigest {
	matched := collections.Filter(items, func(candidate *ShiftDigest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftDigests(store ShiftDigestStore, query *ShiftDigestQuery) []*ShiftDigest {
	return query.Apply(store.List())
}

// ShiftDigestStep is one step of the shift digest calculation.
type ShiftDigestStep interface {
	Describe() string
	Adjust(item *ShiftDigest, value float64) float64
}

type NameShiftDigestAdjuster struct {
	Factors map[string]float64
}

var _ ShiftDigestStep = (*NameShiftDigestAdjuster)(nil)

func (n *NameShiftDigestAdjuster) Describe() string {
	return "by name"
}

func (n *NameShiftDigestAdjuster) Adjust(item *ShiftDigest, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapShiftDigestAdjuster struct {
	Cap float64
}

var _ ShiftDigestStep = (*CapShiftDigestAdjuster)(nil)

func (c *CapShiftDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftDigestAdjuster) Adjust(item *ShiftDigest, value float64) float64 {
	return min(value, c.Cap)
}

type PercentShiftDigestAdjuster struct {
	Percent float64
}

var _ ShiftDigestStep = (*PercentShiftDigestAdjuster)(nil)

func (p *PercentShiftDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftDigestAdjuster) Adjust(item *ShiftDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumShiftDigestAdjuster struct {
	Minimum float64
}

var _ ShiftDigestStep = (*MinimumShiftDigestAdjuster)(nil)

func (m *MinimumShiftDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftDigestAdjuster) Adjust(item *ShiftDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingShiftDigestAdjuster struct {
	Step float64
}

var _ ShiftDigestStep = (*RoundingShiftDigestAdjuster)(nil)

func (r *RoundingShiftDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftDigestAdjuster) Adjust(item *ShiftDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredShiftDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftDigestStep = (*TieredShiftDigestAdjuster)(nil)

func (tsda *TieredShiftDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsda.Bounds))
}

func (tsda *TieredShiftDigestAdjuster) Adjust(item *ShiftDigest, value float64) float64 {
	for index := range len(tsda.Bounds) {
		if value <= tsda.Bounds[index] && index < len(tsda.Rates) {
			return value * tsda.Rates[index]
		}
	}
	return value
}

// ShiftDigestEngine runs the shift digest steps in order and keeps a trace of each.
type ShiftDigestEngine struct {
	Steps   []ShiftDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftDigestEngine) Price(item *ShiftDigest) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftDigestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftDigestEngine) EvaluateAll(items []*ShiftDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShiftDigestEngine() *ShiftDigestEngine {
	return &ShiftDigestEngine{
		Steps: []ShiftDigestStep{
			&NameShiftDigestAdjuster{Factors: map[string]float64{"south": 0.98, "east": 1.01}},
			&CapShiftDigestAdjuster{Cap: 40413.0},
			&PercentShiftDigestAdjuster{Percent: -4.4},
			&MinimumShiftDigestAdjuster{Minimum: 30.9},
			&RoundingShiftDigestAdjuster{Step: 0.1},
			&TieredShiftDigestAdjuster{
				Bounds: []float64{113.0, 3060.0, 4989.0, 5752.0},
				Rates:  []float64{1.17, 1.09, 0.96, 1.17},
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 13446.5,
	}
}

// ShiftDigestReport totals of shift digests by name.
type ShiftDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftDigestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildShiftDigestReport(title string, items []*ShiftDigest, clockValue clock.Clock) *ShiftDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ShiftDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftDigestDesk moves shift digests through their life cycle and keeps a journal of what it did.
type ShiftDigestDesk struct {
	Store     ShiftDigestStore
	Validator *ShiftDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftDigestEngine
}

func (s *ShiftDigestDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftDigestDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift digest %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftDigestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ShiftDigestDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift digest %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftDigestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ShiftDigestDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift digest %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftDigestDesk) ReviewStale(cutoff int) int {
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

func NewShiftDigestDesk(store ShiftDigestStore, clockValue clock.Clock) *ShiftDigestDesk {
	return &ShiftDigestDesk{
		Store:     store,
		Validator: DefaultShiftDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftDigestEngine(),
	}
}

// ShiftDigestBudgetFit counts how many amounts fit in a budget of 4836.0, in order.
func ShiftDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4836.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeShiftDigest runs the default retry policy against a probe that succeeds late.
func ProbeShiftDigest() int {
	policy := retry.DefaultPolicy("shift-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ShiftDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ShiftDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
