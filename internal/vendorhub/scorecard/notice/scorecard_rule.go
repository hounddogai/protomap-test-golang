package notice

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

// ScorecardRuleStatus where a scorecard rule is in its life cycle.
type ScorecardRuleStatus string

const (
	ScorecardRuleStatusCreated   ScorecardRuleStatus = "created"
	ScorecardRuleStatusValidated ScorecardRuleStatus = "validated"
	ScorecardRuleStatusPublished ScorecardRuleStatus = "published"
	ScorecardRuleStatusRetired   ScorecardRuleStatus = "retired"
)

// ScorecardRule is the record of a scorecard rule and its current status.
type ScorecardRule struct {
	Code     string
	Title    string
	Attempts int
	Score    float64
	Phone    string
	StoreID  string
	Margin   float64
	Priority int
	Channel  string
	Status   ScorecardRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardRule) IsTerminal() bool {
	switch s.Status {
	case ScorecardRuleStatusRetired:
		return true
	}
	return false
}

func (s *ScorecardRule) CanMoveTo(next ScorecardRuleStatus) bool {
	switch s.Status {
	case ScorecardRuleStatusCreated:
		switch next {
		case ScorecardRuleStatusPublished:
			return true
		}
		return false
	case ScorecardRuleStatusValidated:
		switch next {
		case ScorecardRuleStatusPublished, ScorecardRuleStatusRetired:
			return true
		}
		return false
	case ScorecardRuleStatusPublished:
		switch next {
		case ScorecardRuleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardRule) MoveTo(next ScorecardRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardRule) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScorecardRule) ProjectedValue() float64 {
	return math.Round((float64(s.Priority)+s.Margin)*100) / 100
}

func (s *ScorecardRule) Copy() *ScorecardRule {
	return &ScorecardRule{
		Code:     s.Code,
		Title:    s.Title,
		Attempts: s.Attempts,
		Score:    s.Score,
		Phone:    s.Phone,
		StoreID:  s.StoreID,
		Margin:   s.Margin,
		Priority: s.Priority,
		Channel:  s.Channel,
		Status:   s.Status,
	}
}

func (s *ScorecardRule) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewScorecardRule starts a scorecard rule in status created.
func NewScorecardRule(code string, title string) *ScorecardRule {
	return &ScorecardRule{
		Code:     code,
		Title:    title,
		Attempts: 0,
		Score:    0.0,
		Phone:    "",
		StoreID:  "",
		Margin:   0.0,
		Priority: 0,
		Channel:  "",
		Status:   ScorecardRuleStatusCreated,
	}
}

// ScorecardRuleRule is a rule a scorecard rule must pass. Check returns its problems, or none.
type ScorecardRuleRule interface {
	Check(item *ScorecardRule) []string
}

type ScorecardRuleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardRuleRule = (*ScorecardRuleMarginRangeRule)(nil)

func (s *ScorecardRuleMarginRangeRule) Check(item *ScorecardRule) []string {
	value := item.Margin
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardRuleTitleLengthRule struct {
	MaxLength int
}

var _ ScorecardRuleRule = (*ScorecardRuleTitleLengthRule)(nil)

func (s *ScorecardRuleTitleLengthRule) Check(item *ScorecardRule) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardRuleCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardRuleRule = (*ScorecardRuleCodeLengthRule)(nil)

func (s *ScorecardRuleCodeLengthRule) Check(item *ScorecardRule) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardRuleCodePrefixRule struct {
	Prefix string
}

var _ ScorecardRuleRule = (*ScorecardRuleCodePrefixRule)(nil)

func (s *ScorecardRuleCodePrefixRule) Check(item *ScorecardRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScorecardRuleRequiredStoreIDRule struct {
	Message string
}

var _ ScorecardRuleRule = (*ScorecardRuleRequiredStoreIDRule)(nil)

func (s *ScorecardRuleRequiredStoreIDRule) Check(item *ScorecardRule) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardRuleValidator runs every rule of a scorecard rule.
type ScorecardRuleValidator struct {
	Rules []ScorecardRuleRule
}

func (s *ScorecardRuleValidator) Validate(item *ScorecardRule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardRuleValidator) RequireValid(item *ScorecardRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardRuleValidator) ValidateAll(items []*ScorecardRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardRuleValidator() *ScorecardRuleValidator {
	return &ScorecardRuleValidator{
		Rules: []ScorecardRuleRule{
			&ScorecardRuleMarginRangeRule{Min: 4.7, Max: 1351.4},
			&ScorecardRuleTitleLengthRule{MaxLength: 16},
			&ScorecardRuleCodeLengthRule{MaxLength: 120},
			&ScorecardRuleCodePrefixRule{Prefix: "ACM"},
			&ScorecardRuleRequiredStoreIDRule{Message: "scorecard rule needs this field"},
		},
	}
}

// ScorecardRuleStore keeps scorecard rules by code.
type ScorecardRuleStore interface {
	Find(code string) (*ScorecardRule, bool)
	Save(item *ScorecardRule)
	Remove(code string) bool
	List() []*ScorecardRule
}

// MemoryScorecardRuleStore keeps records in memory, in the order they were first saved.
type MemoryScorecardRuleStore struct {
	Items map[string]*ScorecardRule
	Order []string
}

var _ ScorecardRuleStore = (*MemoryScorecardRuleStore)(nil)

func (m *MemoryScorecardRuleStore) Find(code string) (*ScorecardRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardRuleStore) Save(item *ScorecardRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardRuleStore) Remove(code string) bool {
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

func (m *MemoryScorecardRuleStore) List() []*ScorecardRule {
	out := []*ScorecardRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardRuleStore() ScorecardRuleStore {
	return &MemoryScorecardRuleStore{Items: map[string]*ScorecardRule{}, Order: []string{}}
}

// CachedScorecardRuleStore serves reads from a short-lived cache in front of another store.
type CachedScorecardRuleStore struct {
	Inner  ScorecardRuleStore
	Cache  *cache.TTLCache[*ScorecardRule]
	Hits   int
	Misses int
}

var _ ScorecardRuleStore = (*CachedScorecardRuleStore)(nil)

func (c *CachedScorecardRuleStore) Find(code string) (*ScorecardRule, bool) {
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

func (c *CachedScorecardRuleStore) Save(item *ScorecardRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardRuleStore) List() []*ScorecardRule {
	return c.Inner.List()
}

func NewCachedScorecardRuleStore(inner ScorecardRuleStore, ttl int, clockValue clock.Clock) ScorecardRuleStore {
	return &CachedScorecardRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardRule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardRuleQuery selects scorecard rules. Empty fields match all.
type ScorecardRuleQuery struct {
	Channel   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (s *ScorecardRuleQuery) Matches(item *ScorecardRule) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.Margin < s.MinMargin {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardRuleQuery) Apply(items []*ScorecardRule) []*ScorecardRule {
	matched := collections.Filter(items, func(candidate *ScorecardRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardRules(store ScorecardRuleStore, query *ScorecardRuleQuery) []*ScorecardRule {
	return query.Apply(store.List())
}

// ScorecardRuleModifier is one step of the scorecard rule calculation.
type ScorecardRuleModifier interface {
	Describe() string
	Adjust(item *ScorecardRule, value float64) float64
}

type PercentScorecardRuleAdjuster struct {
	Percent float64
}

var _ ScorecardRuleModifier = (*PercentScorecardRuleAdjuster)(nil)

func (p *PercentScorecardRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardRuleAdjuster) Adjust(item *ScorecardRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingScorecardRuleAdjuster struct {
	Step float64
}

var _ ScorecardRuleModifier = (*RoundingScorecardRuleAdjuster)(nil)

func (r *RoundingScorecardRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardRuleAdjuster) Adjust(item *ScorecardRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredScorecardRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardRuleModifier = (*TieredScorecardRuleAdjuster)(nil)

func (tsra *TieredScorecardRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsra.Bounds))
}

func (tsra *TieredScorecardRuleAdjuster) Adjust(item *ScorecardRule, value float64) float64 {
	for index := range len(tsra.Bounds) {
		if value <= tsra.Bounds[index] && index < len(tsra.Rates) {
			return value * tsra.Rates[index]
		}
	}
	return value
}

type ChannelScorecardRuleAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardRuleModifier = (*ChannelScorecardRuleAdjuster)(nil)

func (c *ChannelScorecardRuleAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelScorecardRuleAdjuster) Adjust(item *ScorecardRule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ScorecardRuleEngine runs the scorecard rule steps in order and keeps a trace of each.
type ScorecardRuleEngine struct {
	Steps   []ScorecardRuleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardRuleEngine) Evaluate(item *ScorecardRule) float64 {
	current := item.ProjectedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardRuleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardRuleEngine) EvaluateAll(items []*ScorecardRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScorecardRuleEngine() *ScorecardRuleEngine {
	return &ScorecardRuleEngine{
		Steps: []ScorecardRuleModifier{
			&PercentScorecardRuleAdjuster{Percent: -5.9},
			&RoundingScorecardRuleAdjuster{Step: 0.05},
			&TieredScorecardRuleAdjuster{
				Bounds: []float64{4135.0, 5100.0, 5198.0, 6364.0},
				Rates:  []float64{0.9, 1.2, 1.12, 0.82},
			},
			&ChannelScorecardRuleAdjuster{Factors: map[string]float64{"central": 0.98, "north": 0.82}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 10297.8,
	}
}

// ScorecardRuleReport totals of scorecard rules by channel.
type ScorecardRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardRuleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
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

func BuildScorecardRuleReport(title string, items []*ScorecardRule, clockValue clock.Clock) *ScorecardRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &ScorecardRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ScorecardRuleWorkflow moves scorecard rules through their life cycle and keeps a journal of what it did.
type ScorecardRuleWorkflow struct {
	Store     ScorecardRuleStore
	Validator *ScorecardRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScorecardRuleEngine
}

func (s *ScorecardRuleWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardRuleWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard rule %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardRuleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ScorecardRuleWorkflow) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard rule %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardRuleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ScorecardRuleWorkflow) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scorecard rule %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScorecardRuleWorkflow) Scan(cutoff int) int {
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

func NewScorecardRuleWorkflow(store ScorecardRuleStore, clockValue clock.Clock) *ScorecardRuleWorkflow {
	return &ScorecardRuleWorkflow{
		Store:     store,
		Validator: DefaultScorecardRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScorecardRuleEngine(),
	}
}

// NormalizeScorecardRuleCode puts a scorecard rule code in its canonical SR- form.
func NormalizeScorecardRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScorecardRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeScorecardRule runs the default retry policy against a probe that succeeds late.
func ProbeScorecardRule() int {
	policy := retry.DefaultPolicy("scorecard-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ScorecardRuleBudgetFit counts how many amounts fit in a budget of 7459.0, in order.
func ScorecardRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7459.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
