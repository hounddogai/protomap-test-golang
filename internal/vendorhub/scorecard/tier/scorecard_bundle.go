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

// ScorecardBundleStatus where a scorecard bundle is in its life cycle.
type ScorecardBundleStatus string

const (
	ScorecardBundleStatusIdle     ScorecardBundleStatus = "idle"
	ScorecardBundleStatusWarming  ScorecardBundleStatus = "warming"
	ScorecardBundleStatusReady    ScorecardBundleStatus = "ready"
	ScorecardBundleStatusDraining ScorecardBundleStatus = "draining"
	ScorecardBundleStatusStopped  ScorecardBundleStatus = "stopped"
)

// ScorecardBundle is one scorecard bundle, with what the planners need to act on it.
type ScorecardBundle struct {
	Code      string
	Name      string
	Aisle     string
	Locale    string
	TaxCode   string
	UnitPrice float64
	Budget    float64
	Status    ScorecardBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardBundle) IsTerminal() bool {
	switch s.Status {
	case ScorecardBundleStatusStopped:
		return true
	}
	return false
}

func (s *ScorecardBundle) CanMoveTo(next ScorecardBundleStatus) bool {
	switch s.Status {
	case ScorecardBundleStatusIdle:
		switch next {
		case ScorecardBundleStatusWarming, ScorecardBundleStatusReady:
			return true
		}
		return false
	case ScorecardBundleStatusWarming:
		switch next {
		case ScorecardBundleStatusReady, ScorecardBundleStatusDraining:
			return true
		}
		return false
	case ScorecardBundleStatusReady:
		return next == ScorecardBundleStatusDraining || next == ScorecardBundleStatusStopped
	case ScorecardBundleStatusDraining:
		switch next {
		case ScorecardBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardBundle) MoveTo(next ScorecardBundleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard bundle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardBundle) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScorecardBundle) NetTotal() float64 {
	return math.Round((s.UnitPrice+s.Budget)*100) / 100
}

func (s *ScorecardBundle) Copy() *ScorecardBundle {
	return &ScorecardBundle{
		Code:      s.Code,
		Name:      s.Name,
		Aisle:     s.Aisle,
		Locale:    s.Locale,
		TaxCode:   s.TaxCode,
		UnitPrice: s.UnitPrice,
		Budget:    s.Budget,
		Status:    s.Status,
	}
}

func (s *ScorecardBundle) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewScorecardBundle starts a scorecard bundle in status idle.
func NewScorecardBundle(code string, name string) *ScorecardBundle {
	return &ScorecardBundle{
		Code:      code,
		Name:      name,
		Aisle:     "",
		Locale:    "",
		TaxCode:   "",
		UnitPrice: 0.0,
		Budget:    0.0,
		Status:    ScorecardBundleStatusIdle,
	}
}

// ScorecardBundleRule is a rule a scorecard bundle must pass. Check returns its problems, or none.
type ScorecardBundleRule interface {
	Check(item *ScorecardBundle) []string
}

type ScorecardBundleRequiredLocaleRule struct {
	Message string
}

var _ ScorecardBundleRule = (*ScorecardBundleRequiredLocaleRule)(nil)

func (s *ScorecardBundleRequiredLocaleRule) Check(item *ScorecardBundle) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardBundleBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardBundleRule = (*ScorecardBundleBudgetRangeRule)(nil)

func (s *ScorecardBundleBudgetRangeRule) Check(item *ScorecardBundle) []string {
	value := item.Budget
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardBundleRequiredNameRule struct {
	Message string
}

var _ ScorecardBundleRule = (*ScorecardBundleRequiredNameRule)(nil)

func (s *ScorecardBundleRequiredNameRule) Check(item *ScorecardBundle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardBundleValidator runs every rule of a scorecard bundle.
type ScorecardBundleValidator struct {
	Rules []ScorecardBundleRule
}

func (s *ScorecardBundleValidator) Validate(item *ScorecardBundle) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardBundleValidator) RequireValid(item *ScorecardBundle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardBundleValidator) ValidateAll(items []*ScorecardBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardBundleValidator() *ScorecardBundleValidator {
	return &ScorecardBundleValidator{
		Rules: []ScorecardBundleRule{
			&ScorecardBundleRequiredLocaleRule{Message: "scorecard bundle needs an entry"},
			&ScorecardBundleBudgetRangeRule{Min: 3.3, Max: 1411.0},
			&ScorecardBundleRequiredNameRule{Message: "scorecard bundle needs an entry"},
		},
	}
}

// ScorecardBundleStore keeps scorecard bundles by code.
type ScorecardBundleStore interface {
	Find(code string) (*ScorecardBundle, bool)
	Save(item *ScorecardBundle)
	Remove(code string) bool
	List() []*ScorecardBundle
}

// MemoryScorecardBundleStore keeps records in memory, in the order they were first saved.
type MemoryScorecardBundleStore struct {
	Items map[string]*ScorecardBundle
	Order []string
}

var _ ScorecardBundleStore = (*MemoryScorecardBundleStore)(nil)

func (m *MemoryScorecardBundleStore) Find(code string) (*ScorecardBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardBundleStore) Save(item *ScorecardBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardBundleStore) Remove(code string) bool {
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

func (m *MemoryScorecardBundleStore) List() []*ScorecardBundle {
	out := []*ScorecardBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardBundleStore() ScorecardBundleStore {
	return &MemoryScorecardBundleStore{Items: map[string]*ScorecardBundle{}, Order: []string{}}
}

// CachedScorecardBundleStore serves reads from a short-lived cache in front of another store.
type CachedScorecardBundleStore struct {
	Inner  ScorecardBundleStore
	Cache  *cache.TTLCache[*ScorecardBundle]
	Hits   int
	Misses int
}

var _ ScorecardBundleStore = (*CachedScorecardBundleStore)(nil)

func (c *CachedScorecardBundleStore) Find(code string) (*ScorecardBundle, bool) {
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

func (c *CachedScorecardBundleStore) Save(item *ScorecardBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardBundleStore) List() []*ScorecardBundle {
	return c.Inner.List()
}

func NewCachedScorecardBundleStore(inner ScorecardBundleStore, ttl int, clockValue clock.Clock) ScorecardBundleStore {
	return &CachedScorecardBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardBundleQuery selects scorecard bundles. Empty fields match all.
type ScorecardBundleQuery struct {
	Locale    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *ScorecardBundleQuery) Matches(item *ScorecardBundle) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardBundleQuery) Apply(items []*ScorecardBundle) []*ScorecardBundle {
	matched := collections.Filter(items, func(candidate *ScorecardBundle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardBundles(store ScorecardBundleStore, query *ScorecardBundleQuery) []*ScorecardBundle {
	return query.Apply(store.List())
}

// ScorecardBundleModifier is one step of the scorecard bundle calculation.
type ScorecardBundleModifier interface {
	Describe() string
	Adjust(item *ScorecardBundle, value float64) float64
}

type CapScorecardBundleAdjuster struct {
	Cap float64
}

var _ ScorecardBundleModifier = (*CapScorecardBundleAdjuster)(nil)

func (c *CapScorecardBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardBundleAdjuster) Adjust(item *ScorecardBundle, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingScorecardBundleAdjuster struct {
	Step float64
}

var _ ScorecardBundleModifier = (*RoundingScorecardBundleAdjuster)(nil)

func (r *RoundingScorecardBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardBundleAdjuster) Adjust(item *ScorecardBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredScorecardBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardBundleModifier = (*TieredScorecardBundleAdjuster)(nil)

func (tsba *TieredScorecardBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsba.Bounds))
}

func (tsba *TieredScorecardBundleAdjuster) Adjust(item *ScorecardBundle, value float64) float64 {
	for index := range len(tsba.Bounds) {
		if value <= tsba.Bounds[index] && index < len(tsba.Rates) {
			return value * tsba.Rates[index]
		}
	}
	return value
}

type PercentScorecardBundleAdjuster struct {
	Percent float64
}

var _ ScorecardBundleModifier = (*PercentScorecardBundleAdjuster)(nil)

func (p *PercentScorecardBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardBundleAdjuster) Adjust(item *ScorecardBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ScorecardBundleEngine runs the scorecard bundle steps in order and keeps a trace of each.
type ScorecardBundleEngine struct {
	Steps   []ScorecardBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardBundleEngine) Price(item *ScorecardBundle) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardBundleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardBundleEngine) EvaluateAll(items []*ScorecardBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScorecardBundleEngine() *ScorecardBundleEngine {
	return &ScorecardBundleEngine{
		Steps: []ScorecardBundleModifier{
			&CapScorecardBundleAdjuster{Cap: 2700.0},
			&RoundingScorecardBundleAdjuster{Step: 0.05},
			&TieredScorecardBundleAdjuster{
				Bounds: []float64{476.0, 5008.0, 6890.0, 8887.0},
				Rates:  []float64{0.96, 0.98, 0.88, 1.03},
			},
			&PercentScorecardBundleAdjuster{Percent: -10.2},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 50448.4,
	}
}

// ScorecardBundleReport totals of scorecard bundles by locale.
type ScorecardBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardBundleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildScorecardBundleReport(title string, items []*ScorecardBundle, clockValue clock.Clock) *ScorecardBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ScorecardBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ScorecardBundleWorkflow moves scorecard bundles through their life cycle and keeps a journal of what it
// did.
type ScorecardBundleWorkflow struct {
	Store     ScorecardBundleStore
	Validator *ScorecardBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScorecardBundleEngine
}

func (s *ScorecardBundleWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardBundleWorkflow) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard bundle %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardBundleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ScorecardBundleWorkflow) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard bundle %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardBundleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ScorecardBundleWorkflow) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scorecard bundle %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScorecardBundleWorkflow) Audit(cutoff int) int {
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

func NewScorecardBundleWorkflow(store ScorecardBundleStore, clockValue clock.Clock) *ScorecardBundleWorkflow {
	return &ScorecardBundleWorkflow{
		Store:     store,
		Validator: DefaultScorecardBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScorecardBundleEngine(),
	}
}

// ProbeScorecardBundle runs the default retry policy against a probe that succeeds late.
func ProbeScorecardBundle() int {
	policy := retry.DefaultPolicy("scorecard-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScorecardBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
