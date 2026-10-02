package tier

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

// ScorecardMetricStatus where a scorecard metric is in its life cycle.
type ScorecardMetricStatus string

const (
	ScorecardMetricStatusProposed  ScorecardMetricStatus = "proposed"
	ScorecardMetricStatusApproved  ScorecardMetricStatus = "approved"
	ScorecardMetricStatusRejected  ScorecardMetricStatus = "rejected"
	ScorecardMetricStatusWithdrawn ScorecardMetricStatus = "withdrawn"
)

// ScorecardMetric is a scorecard metric as the scorecard team keeps it.
type ScorecardMetric struct {
	Code        string
	Name        string
	Budget      float64
	GraceDays   int
	Quantity    int
	OwnerID     string
	Rate        float64
	ExternalRef string
	Status      ScorecardMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardMetric) IsTerminal() bool {
	switch s.Status {
	case ScorecardMetricStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScorecardMetric) CanMoveTo(next ScorecardMetricStatus) bool {
	switch s.Status {
	case ScorecardMetricStatusProposed:
		switch next {
		case ScorecardMetricStatusRejected, ScorecardMetricStatusWithdrawn:
			return true
		}
		return false
	case ScorecardMetricStatusApproved:
		return next == ScorecardMetricStatusRejected || next == ScorecardMetricStatusWithdrawn
	case ScorecardMetricStatusRejected:
		switch next {
		case ScorecardMetricStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardMetric) MoveTo(next ScorecardMetricStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard metric %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardMetric) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ScorecardMetric) ProjectedExposure() float64 {
	return math.Round((s.Rate+s.Budget)*100) / 100
}

func (s *ScorecardMetric) Copy() *ScorecardMetric {
	return &ScorecardMetric{
		Code:        s.Code,
		Name:        s.Name,
		Budget:      s.Budget,
		GraceDays:   s.GraceDays,
		Quantity:    s.Quantity,
		OwnerID:     s.OwnerID,
		Rate:        s.Rate,
		ExternalRef: s.ExternalRef,
		Status:      s.Status,
	}
}

func (s *ScorecardMetric) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScorecardMetric starts a scorecard metric in status proposed.
func NewScorecardMetric(code string, name string) *ScorecardMetric {
	return &ScorecardMetric{
		Code:        code,
		Name:        name,
		Budget:      0.0,
		GraceDays:   0,
		Quantity:    0,
		OwnerID:     "",
		Rate:        0.0,
		ExternalRef: "",
		Status:      ScorecardMetricStatusProposed,
	}
}

// ScorecardMetricRule is a rule a scorecard metric must pass. Check returns its problems, or none.
type ScorecardMetricRule interface {
	Check(item *ScorecardMetric) []string
}

type ScorecardMetricCodePrefixRule struct {
	Prefix string
}

var _ ScorecardMetricRule = (*ScorecardMetricCodePrefixRule)(nil)

func (s *ScorecardMetricCodePrefixRule) Check(item *ScorecardMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScorecardMetricQuantityRangeRule struct {
	Min int
	Max int
}

var _ ScorecardMetricRule = (*ScorecardMetricQuantityRangeRule)(nil)

func (s *ScorecardMetricQuantityRangeRule) Check(item *ScorecardMetric) []string {
	value := item.Quantity
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardMetricRequiredOwnerIDRule struct {
	Message string
}

var _ ScorecardMetricRule = (*ScorecardMetricRequiredOwnerIDRule)(nil)

func (s *ScorecardMetricRequiredOwnerIDRule) Check(item *ScorecardMetric) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardMetricRequiredNameRule struct {
	Message string
}

var _ ScorecardMetricRule = (*ScorecardMetricRequiredNameRule)(nil)

func (s *ScorecardMetricRequiredNameRule) Check(item *ScorecardMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardMetricRateRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardMetricRule = (*ScorecardMetricRateRangeRule)(nil)

func (s *ScorecardMetricRateRangeRule) Check(item *ScorecardMetric) []string {
	value := item.Rate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardMetricGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ ScorecardMetricRule = (*ScorecardMetricGraceDaysRangeRule)(nil)

func (s *ScorecardMetricGraceDaysRangeRule) Check(item *ScorecardMetric) []string {
	value := item.GraceDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, s.Max))
	}
	return problems
}

// ScorecardMetricValidator runs every rule of a scorecard metric.
type ScorecardMetricValidator struct {
	Rules []ScorecardMetricRule
}

func (s *ScorecardMetricValidator) Validate(item *ScorecardMetric) []string {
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

func (s *ScorecardMetricValidator) RequireValid(item *ScorecardMetric) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardMetricValidator) ValidateAll(items []*ScorecardMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardMetricValidator() *ScorecardMetricValidator {
	return &ScorecardMetricValidator{
		Rules: []ScorecardMetricRule{
			&ScorecardMetricCodePrefixRule{Prefix: "ACM"},
			&ScorecardMetricQuantityRangeRule{Min: 16, Max: 1000},
			&ScorecardMetricRequiredOwnerIDRule{Message: "scorecard metric needs a value"},
			&ScorecardMetricRequiredNameRule{Message: "scorecard metric needs an entry"},
			&ScorecardMetricRateRangeRule{Min: 8.1, Max: 4701.5},
			&ScorecardMetricGraceDaysRangeRule{Min: 80, Max: 86400},
		},
	}
}

// ScorecardMetricStore keeps scorecard metrics by code.
type ScorecardMetricStore interface {
	Find(code string) (*ScorecardMetric, bool)
	Save(item *ScorecardMetric)
	Remove(code string) bool
	List() []*ScorecardMetric
}

// MemoryScorecardMetricStore keeps records in memory, in the order they were first saved.
type MemoryScorecardMetricStore struct {
	Items map[string]*ScorecardMetric
	Order []string
}

var _ ScorecardMetricStore = (*MemoryScorecardMetricStore)(nil)

func (m *MemoryScorecardMetricStore) Find(code string) (*ScorecardMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardMetricStore) Save(item *ScorecardMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardMetricStore) Remove(code string) bool {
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

func (m *MemoryScorecardMetricStore) List() []*ScorecardMetric {
	out := []*ScorecardMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardMetricStore() ScorecardMetricStore {
	return &MemoryScorecardMetricStore{Items: map[string]*ScorecardMetric{}, Order: []string{}}
}

// CachedScorecardMetricStore serves reads from a short-lived cache in front of another store.
type CachedScorecardMetricStore struct {
	Inner  ScorecardMetricStore
	Cache  *cache.TTLCache[*ScorecardMetric]
	Hits   int
	Misses int
}

var _ ScorecardMetricStore = (*CachedScorecardMetricStore)(nil)

func (c *CachedScorecardMetricStore) Find(code string) (*ScorecardMetric, bool) {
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

func (c *CachedScorecardMetricStore) Save(item *ScorecardMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardMetricStore) List() []*ScorecardMetric {
	return c.Inner.List()
}

func NewCachedScorecardMetricStore(inner ScorecardMetricStore, ttl int, clockValue clock.Clock) ScorecardMetricStore {
	return &CachedScorecardMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardMetric](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardMetricQuery selects scorecard metrics. Empty fields match all.
type ScorecardMetricQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (s *ScorecardMetricQuery) Matches(item *ScorecardMetric) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.GraceDays < s.MinGraceDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardMetricQuery) Apply(items []*ScorecardMetric) []*ScorecardMetric {
	matched := collections.Filter(items, func(candidate *ScorecardMetric) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardMetrics(store ScorecardMetricStore, query *ScorecardMetricQuery) []*ScorecardMetric {
	return query.Apply(store.List())
}

// ScorecardMetricFactor is one step of the scorecard metric calculation.
type ScorecardMetricFactor interface {
	Describe() string
	Adjust(item *ScorecardMetric, value float64) float64
}

type NameScorecardMetricAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardMetricFactor = (*NameScorecardMetricAdjuster)(nil)

func (n *NameScorecardMetricAdjuster) Describe() string {
	return "by name"
}

func (n *NameScorecardMetricAdjuster) Adjust(item *ScorecardMetric, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentScorecardMetricAdjuster struct {
	Percent float64
}

var _ ScorecardMetricFactor = (*PercentScorecardMetricAdjuster)(nil)

func (p *PercentScorecardMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardMetricAdjuster) Adjust(item *ScorecardMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumScorecardMetricAdjuster struct {
	Minimum float64
}

var _ ScorecardMetricFactor = (*MinimumScorecardMetricAdjuster)(nil)

func (m *MinimumScorecardMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardMetricAdjuster) Adjust(item *ScorecardMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapScorecardMetricAdjuster struct {
	Cap float64
}

var _ ScorecardMetricFactor = (*CapScorecardMetricAdjuster)(nil)

func (c *CapScorecardMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardMetricAdjuster) Adjust(item *ScorecardMetric, value float64) float64 {
	return min(value, c.Cap)
}

// ScorecardMetricEngine runs the scorecard metric steps in order and keeps a trace of each.
type ScorecardMetricEngine struct {
	Steps   []ScorecardMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardMetricEngine) Compute(item *ScorecardMetric) float64 {
	current := item.ProjectedExposure()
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

func (s *ScorecardMetricEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardMetricEngine) EvaluateAll(items []*ScorecardMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScorecardMetricEngine() *ScorecardMetricEngine {
	return &ScorecardMetricEngine{
		Steps: []ScorecardMetricFactor{
			&NameScorecardMetricAdjuster{Factors: map[string]float64{"online": 0.83, "central": 0.86}},
			&PercentScorecardMetricAdjuster{Percent: 14.7},
			&MinimumScorecardMetricAdjuster{Minimum: 12.6},
			&CapScorecardMetricAdjuster{Cap: 45970.0},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 54265.2,
	}
}

// ScorecardMetricReport totals of scorecard metrics by name.
type ScorecardMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardMetricReport) Render() string {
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

func BuildScorecardMetricReport(title string, items []*ScorecardMetric, clockValue clock.Clock) *ScorecardMetricReport {
	groups := collections.GroupBy(items, func(entry *ScorecardMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScorecardMetric) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ScorecardMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ScorecardMetricCoordinator moves scorecard metrics through their life cycle and keeps a journal of what it
// did.
type ScorecardMetricCoordinator struct {
	Store     ScorecardMetricStore
	Validator *ScorecardMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScorecardMetricEngine
}

func (s *ScorecardMetricCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardMetricCoordinator) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard metric %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardMetricStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *ScorecardMetricCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard metric %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardMetricStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *ScorecardMetricCoordinator) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scorecard metric %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScorecardMetricCoordinator) Sweep(cutoff int) int {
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

func NewScorecardMetricCoordinator(store ScorecardMetricStore, clockValue clock.Clock) *ScorecardMetricCoordinator {
	return &ScorecardMetricCoordinator{
		Store:     store,
		Validator: DefaultScorecardMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScorecardMetricEngine(),
	}
}

func ScorecardMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeScorecardMetric runs the default retry policy against a probe that succeeds late.
func ProbeScorecardMetric() int {
	policy := retry.DefaultPolicy("scorecard-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyScorecardMetric names the band a scorecard metric score falls in.
func ClassifyScorecardMetric(score float64) string {
	if score < 30.7 {
		return "watch"
	}
	if score < 54.3 {
		return "ok"
	}
	return "minimal"
}
