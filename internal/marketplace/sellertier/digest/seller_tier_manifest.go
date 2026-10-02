package digest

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

// SellerTierManifestStatus where a seller tier manifest is in its life cycle.
type SellerTierManifestStatus string

const (
	SellerTierManifestStatusOpen     SellerTierManifestStatus = "open"
	SellerTierManifestStatusInReview SellerTierManifestStatus = "in_review"
	SellerTierManifestStatusResolved SellerTierManifestStatus = "resolved"
	SellerTierManifestStatusReopened SellerTierManifestStatus = "reopened"
	SellerTierManifestStatusArchived SellerTierManifestStatus = "archived"
)

// SellerTierManifest is one seller tier manifest, with what the planners need to act on it.
type SellerTierManifest struct {
	Code     string
	Title    string
	Country  string
	Attempts int
	Brand    string
	Status   SellerTierManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierManifest) IsTerminal() bool {
	switch s.Status {
	case SellerTierManifestStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierManifest) CanMoveTo(next SellerTierManifestStatus) bool {
	switch s.Status {
	case SellerTierManifestStatusOpen:
		return next == SellerTierManifestStatusInReview || next == SellerTierManifestStatusArchived
	case SellerTierManifestStatusInReview:
		return next == SellerTierManifestStatusResolved || next == SellerTierManifestStatusArchived
	case SellerTierManifestStatusResolved:
		switch next {
		case SellerTierManifestStatusReopened:
			return true
		}
		return false
	case SellerTierManifestStatusReopened:
		switch next {
		case SellerTierManifestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierManifest) MoveTo(next SellerTierManifestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier manifest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierManifest) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SellerTierManifest) MeasuredValue() float64 {
	return float64(s.Attempts)
}

func (s *SellerTierManifest) Copy() *SellerTierManifest {
	return &SellerTierManifest{
		Code:     s.Code,
		Title:    s.Title,
		Country:  s.Country,
		Attempts: s.Attempts,
		Brand:    s.Brand,
		Status:   s.Status,
	}
}

func (s *SellerTierManifest) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSellerTierManifest starts a seller tier manifest in status open.
func NewSellerTierManifest(code string, title string) *SellerTierManifest {
	return &SellerTierManifest{
		Code:     code,
		Title:    title,
		Country:  "",
		Attempts: 0,
		Brand:    "",
		Status:   SellerTierManifestStatusOpen,
	}
}

// SellerTierManifestRule is a rule a seller tier manifest must pass. Check returns its problems, or none.
type SellerTierManifestRule interface {
	Check(item *SellerTierManifest) []string
}

type SellerTierManifestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ SellerTierManifestRule = (*SellerTierManifestAttemptsRangeRule)(nil)

func (s *SellerTierManifestAttemptsRangeRule) Check(item *SellerTierManifest) []string {
	value := item.Attempts
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierManifestAllowedBrandRule struct {
	Allowed []string
}

var _ SellerTierManifestRule = (*SellerTierManifestAllowedBrandRule)(nil)

func (s *SellerTierManifestAllowedBrandRule) Check(item *SellerTierManifest) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is above maximum", item.Brand)}
	}
	return []string{}
}

type SellerTierManifestRequiredTitleRule struct {
	Message string
}

var _ SellerTierManifestRule = (*SellerTierManifestRequiredTitleRule)(nil)

func (s *SellerTierManifestRequiredTitleRule) Check(item *SellerTierManifest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierManifestCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierManifestRule = (*SellerTierManifestCodeLengthRule)(nil)

func (s *SellerTierManifestCodeLengthRule) Check(item *SellerTierManifest) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierManifestCountryLengthRule struct {
	MaxLength int
}

var _ SellerTierManifestRule = (*SellerTierManifestCountryLengthRule)(nil)

func (s *SellerTierManifestCountryLengthRule) Check(item *SellerTierManifest) []string {
	size := len(item.Country)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierManifestValidator runs every rule of a seller tier manifest.
type SellerTierManifestValidator struct {
	Rules []SellerTierManifestRule
}

func (s *SellerTierManifestValidator) Validate(item *SellerTierManifest) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierManifestValidator) RequireValid(item *SellerTierManifest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierManifestValidator) ValidateAll(items []*SellerTierManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierManifestValidator() *SellerTierManifestValidator {
	return &SellerTierManifestValidator{
		Rules: []SellerTierManifestRule{
			&SellerTierManifestAttemptsRangeRule{Min: 32, Max: 80},
			&SellerTierManifestAllowedBrandRule{Allowed: []string{"primary"}},
			&SellerTierManifestRequiredTitleRule{Message: "seller tier manifest needs this field"},
			&SellerTierManifestCodeLengthRule{MaxLength: 80},
			&SellerTierManifestCountryLengthRule{MaxLength: 16},
		},
	}
}

// SellerTierManifestStore keeps seller tier manifests by code.
type SellerTierManifestStore interface {
	Find(code string) (*SellerTierManifest, bool)
	Save(item *SellerTierManifest)
	Remove(code string) bool
	List() []*SellerTierManifest
}

// MemorySellerTierManifestStore keeps records in memory, in the order they were first saved.
type MemorySellerTierManifestStore struct {
	Items map[string]*SellerTierManifest
	Order []string
}

var _ SellerTierManifestStore = (*MemorySellerTierManifestStore)(nil)

func (m *MemorySellerTierManifestStore) Find(code string) (*SellerTierManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierManifestStore) Save(item *SellerTierManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierManifestStore) Remove(code string) bool {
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

func (m *MemorySellerTierManifestStore) List() []*SellerTierManifest {
	out := []*SellerTierManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierManifestStore() SellerTierManifestStore {
	return &MemorySellerTierManifestStore{Items: map[string]*SellerTierManifest{}, Order: []string{}}
}

// CachedSellerTierManifestStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierManifestStore struct {
	Inner  SellerTierManifestStore
	Cache  *cache.TTLCache[*SellerTierManifest]
	Hits   int
	Misses int
}

var _ SellerTierManifestStore = (*CachedSellerTierManifestStore)(nil)

func (c *CachedSellerTierManifestStore) Find(code string) (*SellerTierManifest, bool) {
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

func (c *CachedSellerTierManifestStore) Save(item *SellerTierManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierManifestStore) List() []*SellerTierManifest {
	return c.Inner.List()
}

func NewCachedSellerTierManifestStore(inner SellerTierManifestStore, ttl int, clockValue clock.Clock) SellerTierManifestStore {
	return &CachedSellerTierManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierManifestQuery selects seller tier manifests. Empty fields match all.
type SellerTierManifestQuery struct {
	Country     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (s *SellerTierManifestQuery) Matches(item *SellerTierManifest) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Attempts < s.MinAttempts {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierManifestQuery) Apply(items []*SellerTierManifest) []*SellerTierManifest {
	matched := collections.Filter(items, func(candidate *SellerTierManifest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierManifests(store SellerTierManifestStore, query *SellerTierManifestQuery) []*SellerTierManifest {
	return query.Apply(store.List())
}

// SellerTierManifestStep is one step of the seller tier manifest calculation.
type SellerTierManifestStep interface {
	Describe() string
	Adjust(item *SellerTierManifest, value float64) float64
}

type CountrySellerTierManifestAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierManifestStep = (*CountrySellerTierManifestAdjuster)(nil)

func (c *CountrySellerTierManifestAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySellerTierManifestAdjuster) Adjust(item *SellerTierManifest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedSellerTierManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierManifestStep = (*FlaggedSellerTierManifestAdjuster)(nil)

func (f *FlaggedSellerTierManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierManifestAdjuster) Adjust(item *SellerTierManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentSellerTierManifestAdjuster struct {
	Percent float64
}

var _ SellerTierManifestStep = (*PercentSellerTierManifestAdjuster)(nil)

func (p *PercentSellerTierManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierManifestAdjuster) Adjust(item *SellerTierManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingSellerTierManifestAdjuster struct {
	Step float64
}

var _ SellerTierManifestStep = (*RoundingSellerTierManifestAdjuster)(nil)

func (r *RoundingSellerTierManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierManifestAdjuster) Adjust(item *SellerTierManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumSellerTierManifestAdjuster struct {
	Minimum float64
}

var _ SellerTierManifestStep = (*MinimumSellerTierManifestAdjuster)(nil)

func (m *MinimumSellerTierManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierManifestAdjuster) Adjust(item *SellerTierManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapSellerTierManifestAdjuster struct {
	Cap float64
}

var _ SellerTierManifestStep = (*CapSellerTierManifestAdjuster)(nil)

func (c *CapSellerTierManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierManifestAdjuster) Adjust(item *SellerTierManifest, value float64) float64 {
	return min(value, c.Cap)
}

// SellerTierManifestEngine runs the seller tier manifest steps in order and keeps a trace of each.
type SellerTierManifestEngine struct {
	Steps   []SellerTierManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierManifestEngine) Evaluate(item *SellerTierManifest) float64 {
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

func (s *SellerTierManifestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierManifestEngine) EvaluateAll(items []*SellerTierManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierManifestEngine(flagsValue *flags.Registry) *SellerTierManifestEngine {
	return &SellerTierManifestEngine{
		Steps: []SellerTierManifestStep{
			&CountrySellerTierManifestAdjuster{Factors: map[string]float64{"west": 0.76, "north": 1.14}},
			&FlaggedSellerTierManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-manifest-adaptive",
				Percent: 5.8,
			},
			&PercentSellerTierManifestAdjuster{Percent: -8.7},
			&RoundingSellerTierManifestAdjuster{Step: 0.25},
			&MinimumSellerTierManifestAdjuster{Minimum: 3.0},
			&CapSellerTierManifestAdjuster{Cap: 20428.0},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 51267.3,
	}
}

// SellerTierManifestReport totals of seller tier manifests by country.
type SellerTierManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierManifestReport) Render() string {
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

func BuildSellerTierManifestReport(title string, items []*SellerTierManifest, clockValue clock.Clock) *SellerTierManifestReport {
	groups := collections.GroupBy(items, func(entry *SellerTierManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SellerTierManifest) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SellerTierManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSellerTierManifest runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierManifest() int {
	policy := retry.DefaultPolicy("seller-tier-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySellerTierManifest names the band a seller tier manifest score falls in.
func ClassifySellerTierManifest(score float64) string {
	if score < 67.2 {
		return "ok"
	}
	if score < 89.8 {
		return "medium"
	}
	return "critical"
}

// SellerTierManifestBudgetFit counts how many amounts fit in a budget of 31648.0, in order.
func SellerTierManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31648.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
