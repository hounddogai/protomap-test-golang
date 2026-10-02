package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierSummaryStatus where a seller tier summary is in its life cycle.
type SellerTierSummaryStatus string

const (
	SellerTierSummaryStatusOpen     SellerTierSummaryStatus = "open"
	SellerTierSummaryStatusInReview SellerTierSummaryStatus = "in_review"
	SellerTierSummaryStatusResolved SellerTierSummaryStatus = "resolved"
	SellerTierSummaryStatusReopened SellerTierSummaryStatus = "reopened"
	SellerTierSummaryStatusArchived SellerTierSummaryStatus = "archived"
)

// SellerTierSummary is a seller tier summary as the seller tier team keeps it.
type SellerTierSummary struct {
	Code      string
	Title     string
	Minimum   float64
	Ratio     float64
	Segment   string
	Brand     string
	Rate      float64
	OwnerID   string
	CreatedAt int
	Approved  bool
	Status    SellerTierSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierSummary) IsTerminal() bool {
	switch s.Status {
	case SellerTierSummaryStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierSummary) CanMoveTo(next SellerTierSummaryStatus) bool {
	switch s.Status {
	case SellerTierSummaryStatusOpen:
		switch next {
		case SellerTierSummaryStatusResolved, SellerTierSummaryStatusReopened:
			return true
		}
		return false
	case SellerTierSummaryStatusInReview:
		switch next {
		case SellerTierSummaryStatusArchived:
			return true
		}
		return false
	case SellerTierSummaryStatusResolved:
		return next == SellerTierSummaryStatusReopened || next == SellerTierSummaryStatusArchived
	case SellerTierSummaryStatusReopened:
		return next == SellerTierSummaryStatusArchived
	}
	return false
}

func (s *SellerTierSummary) MoveTo(next SellerTierSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierSummary) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *SellerTierSummary) WeightedTotal() float64 {
	return math.Round((s.Minimum-s.Rate)*100) / 100
}

func (s *SellerTierSummary) Copy() *SellerTierSummary {
	return &SellerTierSummary{
		Code:      s.Code,
		Title:     s.Title,
		Minimum:   s.Minimum,
		Ratio:     s.Ratio,
		Segment:   s.Segment,
		Brand:     s.Brand,
		Rate:      s.Rate,
		OwnerID:   s.OwnerID,
		CreatedAt: s.CreatedAt,
		Approved:  s.Approved,
		Status:    s.Status,
	}
}

func (s *SellerTierSummary) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSellerTierSummary starts a seller tier summary in status open.
func NewSellerTierSummary(code string, title string) *SellerTierSummary {
	return &SellerTierSummary{
		Code:      code,
		Title:     title,
		Minimum:   0.0,
		Ratio:     0.0,
		Segment:   "",
		Brand:     "",
		Rate:      0.0,
		OwnerID:   "",
		CreatedAt: 0,
		Approved:  false,
		Status:    SellerTierSummaryStatusOpen,
	}
}

// SellerTierSummaryRule is a rule a seller tier summary must pass. Check returns its problems, or none.
type SellerTierSummaryRule interface {
	Check(item *SellerTierSummary) []string
}

type SellerTierSummaryCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierSummaryRule = (*SellerTierSummaryCodeLengthRule)(nil)

func (s *SellerTierSummaryCodeLengthRule) Check(item *SellerTierSummary) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierSummaryRequiredBrandRule struct {
	Message string
}

var _ SellerTierSummaryRule = (*SellerTierSummaryRequiredBrandRule)(nil)

func (s *SellerTierSummaryRequiredBrandRule) Check(item *SellerTierSummary) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierSummaryApprovedGuardRule struct {
	Limit float64
}

var _ SellerTierSummaryRule = (*SellerTierSummaryApprovedGuardRule)(nil)

func (s *SellerTierSummaryApprovedGuardRule) Check(item *SellerTierSummary) []string {
	if item.Approved && item.Minimum > s.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while approved", item.Minimum, s.Limit)}
	}
	return []string{}
}

type SellerTierSummarySegmentLengthRule struct {
	MaxLength int
}

var _ SellerTierSummaryRule = (*SellerTierSummarySegmentLengthRule)(nil)

func (s *SellerTierSummarySegmentLengthRule) Check(item *SellerTierSummary) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierSummaryValidator runs every rule of a seller tier summary.
type SellerTierSummaryValidator struct {
	Rules []SellerTierSummaryRule
}

func (s *SellerTierSummaryValidator) Validate(item *SellerTierSummary) []string {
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

func (s *SellerTierSummaryValidator) RequireValid(item *SellerTierSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierSummaryValidator) ValidateAll(items []*SellerTierSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierSummaryValidator() *SellerTierSummaryValidator {
	return &SellerTierSummaryValidator{
		Rules: []SellerTierSummaryRule{
			&SellerTierSummaryCodeLengthRule{MaxLength: 32},
			&SellerTierSummaryRequiredBrandRule{Message: "seller tier summary needs a value"},
			&SellerTierSummaryApprovedGuardRule{Limit: 5.3},
			&SellerTierSummarySegmentLengthRule{MaxLength: 255},
		},
	}
}

// SellerTierSummaryStore keeps seller tier summaries by code.
type SellerTierSummaryStore interface {
	Find(code string) (*SellerTierSummary, bool)
	Save(item *SellerTierSummary)
	Remove(code string) bool
	List() []*SellerTierSummary
}

// MemorySellerTierSummaryStore keeps records in memory, in the order they were first saved.
type MemorySellerTierSummaryStore struct {
	Items map[string]*SellerTierSummary
	Order []string
}

var _ SellerTierSummaryStore = (*MemorySellerTierSummaryStore)(nil)

func (m *MemorySellerTierSummaryStore) Find(code string) (*SellerTierSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierSummaryStore) Save(item *SellerTierSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierSummaryStore) Remove(code string) bool {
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

func (m *MemorySellerTierSummaryStore) List() []*SellerTierSummary {
	out := []*SellerTierSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierSummaryStore() SellerTierSummaryStore {
	return &MemorySellerTierSummaryStore{Items: map[string]*SellerTierSummary{}, Order: []string{}}
}

// CachedSellerTierSummaryStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierSummaryStore struct {
	Inner  SellerTierSummaryStore
	Cache  *cache.TTLCache[*SellerTierSummary]
	Hits   int
	Misses int
}

var _ SellerTierSummaryStore = (*CachedSellerTierSummaryStore)(nil)

func (c *CachedSellerTierSummaryStore) Find(code string) (*SellerTierSummary, bool) {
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

func (c *CachedSellerTierSummaryStore) Save(item *SellerTierSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierSummaryStore) List() []*SellerTierSummary {
	return c.Inner.List()
}

func NewCachedSellerTierSummaryStore(inner SellerTierSummaryStore, ttl int, clockValue clock.Clock) SellerTierSummaryStore {
	return &CachedSellerTierSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierSummaryQuery selects seller tier summaries. Empty fields match all.
type SellerTierSummaryQuery struct {
	Segment  string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (s *SellerTierSummaryQuery) Matches(item *SellerTierSummary) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Ratio < s.MinRatio {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierSummaryQuery) Apply(items []*SellerTierSummary) []*SellerTierSummary {
	matched := collections.Filter(items, func(candidate *SellerTierSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierSummaries(store SellerTierSummaryStore, query *SellerTierSummaryQuery) []*SellerTierSummary {
	return query.Apply(store.List())
}

// SellerTierSummaryAdjuster is one step of the seller tier summary calculation.
type SellerTierSummaryAdjuster interface {
	Describe() string
	Adjust(item *SellerTierSummary, value float64) float64
}

type MinimumSellerTierSummaryAdjuster struct {
	Minimum float64
}

var _ SellerTierSummaryAdjuster = (*MinimumSellerTierSummaryAdjuster)(nil)

func (m *MinimumSellerTierSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierSummaryAdjuster) Adjust(item *SellerTierSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSellerTierSummaryAdjuster struct {
	Percent float64
}

var _ SellerTierSummaryAdjuster = (*PercentSellerTierSummaryAdjuster)(nil)

func (p *PercentSellerTierSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierSummaryAdjuster) Adjust(item *SellerTierSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SellerTierSummaryRateOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierSummaryAdjuster = (*SellerTierSummaryRateOffsetAdjuster)(nil)

func (s *SellerTierSummaryRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", s.Weight)
}

func (s *SellerTierSummaryRateOffsetAdjuster) Adjust(item *SellerTierSummary, value float64) float64 {
	return value + item.Rate*s.Weight
}

type SegmentSellerTierSummaryAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierSummaryAdjuster = (*SegmentSellerTierSummaryAdjuster)(nil)

func (s *SegmentSellerTierSummaryAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentSellerTierSummaryAdjuster) Adjust(item *SellerTierSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapSellerTierSummaryAdjuster struct {
	Cap float64
}

var _ SellerTierSummaryAdjuster = (*CapSellerTierSummaryAdjuster)(nil)

func (c *CapSellerTierSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierSummaryAdjuster) Adjust(item *SellerTierSummary, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSellerTierSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierSummaryAdjuster = (*FlaggedSellerTierSummaryAdjuster)(nil)

func (f *FlaggedSellerTierSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierSummaryAdjuster) Adjust(item *SellerTierSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SellerTierSummaryEngine runs the seller tier summary steps in order and keeps a trace of each.
type SellerTierSummaryEngine struct {
	Steps   []SellerTierSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierSummaryEngine) Run(item *SellerTierSummary) float64 {
	current := item.WeightedTotal()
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

func (s *SellerTierSummaryEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierSummaryEngine) EvaluateAll(items []*SellerTierSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSellerTierSummaryEngine(flagsValue *flags.Registry) *SellerTierSummaryEngine {
	return &SellerTierSummaryEngine{
		Steps: []SellerTierSummaryAdjuster{
			&MinimumSellerTierSummaryAdjuster{Minimum: 41.7},
			&PercentSellerTierSummaryAdjuster{Percent: 7.4},
			&SellerTierSummaryRateOffsetAdjuster{Weight: 1.51},
			&SegmentSellerTierSummaryAdjuster{
				Factors: map[string]float64{"online": 0.87, "central": 0.96, "south": 1.31},
			},
			&CapSellerTierSummaryAdjuster{Cap: 28959.0},
			&FlaggedSellerTierSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-summary-weighted",
				Percent: 9.0,
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 98279.3,
	}
}

// SellerTierSummaryReport totals of seller tier summaries by segment.
type SellerTierSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierSummaryReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"segment", "count", "total", "share"})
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

func BuildSellerTierSummaryReport(title string, items []*SellerTierSummary, clockValue clock.Clock) *SellerTierSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &SellerTierSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SellerTierSummaryDesk moves seller tier summaries through their life cycle and keeps a journal of what it
// did.
type SellerTierSummaryDesk struct {
	Store     SellerTierSummaryStore
	Validator *SellerTierSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierSummaryEngine
}

func (s *SellerTierSummaryDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierSummaryDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier summary %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierSummaryStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *SellerTierSummaryDesk) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier summary %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierSummaryStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *SellerTierSummaryDesk) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier summary %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierSummaryDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewSellerTierSummaryDesk(store SellerTierSummaryStore, clockValue clock.Clock, flagsValue *flags.Registry) *SellerTierSummaryDesk {
	return &SellerTierSummaryDesk{
		Store:     store,
		Validator: DefaultSellerTierSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierSummaryEngine(flagsValue),
	}
}

// ProbeSellerTierSummary runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierSummary() int {
	policy := retry.DefaultPolicy("seller-tier-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SellerTierSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
