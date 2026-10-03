package policy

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

// ScheduledUpliftPolicyRule is a rule a scheduled uplift policy must pass. Check returns its problems, or
// none.
type ScheduledUpliftPolicyRule interface {
	Check(item *ScheduledUpliftPolicy) []string
}

type ScheduledUpliftPolicyRequiredTimezoneRule struct {
	Message string
}

var _ ScheduledUpliftPolicyRule = (*ScheduledUpliftPolicyRequiredTimezoneRule)(nil)

func (s *ScheduledUpliftPolicyRequiredTimezoneRule) Check(item *ScheduledUpliftPolicy) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledUpliftPolicyRequiredChecksumRule struct {
	Message string
}

var _ ScheduledUpliftPolicyRule = (*ScheduledUpliftPolicyRequiredChecksumRule)(nil)

func (s *ScheduledUpliftPolicyRequiredChecksumRule) Check(item *ScheduledUpliftPolicy) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledUpliftPolicyCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledUpliftPolicyRule = (*ScheduledUpliftPolicyCodeLengthRule)(nil)

func (s *ScheduledUpliftPolicyCodeLengthRule) Check(item *ScheduledUpliftPolicy) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledUpliftPolicyChecksumLengthRule struct {
	MaxLength int
}

var _ ScheduledUpliftPolicyRule = (*ScheduledUpliftPolicyChecksumLengthRule)(nil)

func (s *ScheduledUpliftPolicyChecksumLengthRule) Check(item *ScheduledUpliftPolicy) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledUpliftPolicyCodePrefixRule struct {
	Prefix string
}

var _ ScheduledUpliftPolicyRule = (*ScheduledUpliftPolicyCodePrefixRule)(nil)

func (s *ScheduledUpliftPolicyCodePrefixRule) Check(item *ScheduledUpliftPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ScheduledUpliftPolicyValidator runs every rule of a scheduled uplift policy.
type ScheduledUpliftPolicyValidator struct {
	Rules []ScheduledUpliftPolicyRule
}

func (s *ScheduledUpliftPolicyValidator) Validate(item *ScheduledUpliftPolicy) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledUpliftPolicyValidator) RequireValid(item *ScheduledUpliftPolicy) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledUpliftPolicyValidator) ValidateAll(items []*ScheduledUpliftPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledUpliftPolicyValidator() *ScheduledUpliftPolicyValidator {
	return &ScheduledUpliftPolicyValidator{
		Rules: []ScheduledUpliftPolicyRule{
			&ScheduledUpliftPolicyRequiredTimezoneRule{Message: "scheduled uplift policy needs an entry"},
			&ScheduledUpliftPolicyRequiredChecksumRule{Message: "scheduled uplift policy needs an entry"},
			&ScheduledUpliftPolicyCodeLengthRule{MaxLength: 16},
			&ScheduledUpliftPolicyChecksumLengthRule{MaxLength: 255},
			&ScheduledUpliftPolicyCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ScheduledUpliftPolicyStore keeps scheduled uplift policies by code.
type ScheduledUpliftPolicyStore interface {
	Find(code string) (*ScheduledUpliftPolicy, bool)
	Save(item *ScheduledUpliftPolicy)
	Remove(code string) bool
	List() []*ScheduledUpliftPolicy
}

// MemoryScheduledUpliftPolicyStore keeps records in memory, in the order they were first saved.
type MemoryScheduledUpliftPolicyStore struct {
	Items map[string]*ScheduledUpliftPolicy
	Order []string
}

var _ ScheduledUpliftPolicyStore = (*MemoryScheduledUpliftPolicyStore)(nil)

func (m *MemoryScheduledUpliftPolicyStore) Find(code string) (*ScheduledUpliftPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledUpliftPolicyStore) Save(item *ScheduledUpliftPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledUpliftPolicyStore) Remove(code string) bool {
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

func (m *MemoryScheduledUpliftPolicyStore) List() []*ScheduledUpliftPolicy {
	out := []*ScheduledUpliftPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledUpliftPolicyStore() ScheduledUpliftPolicyStore {
	return &MemoryScheduledUpliftPolicyStore{Items: map[string]*ScheduledUpliftPolicy{}, Order: []string{}}
}

// CachedScheduledUpliftPolicyStore serves reads from a short-lived cache in front of another store.
type CachedScheduledUpliftPolicyStore struct {
	Inner  ScheduledUpliftPolicyStore
	Cache  *cache.TTLCache[*ScheduledUpliftPolicy]
	Hits   int
	Misses int
}

var _ ScheduledUpliftPolicyStore = (*CachedScheduledUpliftPolicyStore)(nil)

func (c *CachedScheduledUpliftPolicyStore) Find(code string) (*ScheduledUpliftPolicy, bool) {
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

func (c *CachedScheduledUpliftPolicyStore) Save(item *ScheduledUpliftPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledUpliftPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledUpliftPolicyStore) List() []*ScheduledUpliftPolicy {
	return c.Inner.List()
}

func NewCachedScheduledUpliftPolicyStore(inner ScheduledUpliftPolicyStore, ttl int, clockValue clock.Clock) ScheduledUpliftPolicyStore {
	return &CachedScheduledUpliftPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledUpliftPolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledUpliftPolicyQuery selects scheduled uplift policies. Empty fields match all.
type ScheduledUpliftPolicyQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *ScheduledUpliftPolicyQuery) Matches(item *ScheduledUpliftPolicy) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledUpliftPolicyQuery) Apply(items []*ScheduledUpliftPolicy) []*ScheduledUpliftPolicy {
	matched := collections.Filter(items, func(candidate *ScheduledUpliftPolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledUpliftPolicies(store ScheduledUpliftPolicyStore, query *ScheduledUpliftPolicyQuery) []*ScheduledUpliftPolicy {
	return query.Apply(store.List())
}

// ScheduledUpliftPolicyStep is one step of the scheduled uplift policy calculation.
type ScheduledUpliftPolicyStep interface {
	Describe() string
	Adjust(item *ScheduledUpliftPolicy, value float64) float64
}

type FlaggedScheduledUpliftPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledUpliftPolicyStep = (*FlaggedScheduledUpliftPolicyAdjuster)(nil)

func (f *FlaggedScheduledUpliftPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledUpliftPolicyAdjuster) Adjust(item *ScheduledUpliftPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentScheduledUpliftPolicyAdjuster struct {
	Percent float64
}

var _ ScheduledUpliftPolicyStep = (*PercentScheduledUpliftPolicyAdjuster)(nil)

func (p *PercentScheduledUpliftPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledUpliftPolicyAdjuster) Adjust(item *ScheduledUpliftPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelScheduledUpliftPolicyAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledUpliftPolicyStep = (*LabelScheduledUpliftPolicyAdjuster)(nil)

func (l *LabelScheduledUpliftPolicyAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScheduledUpliftPolicyAdjuster) Adjust(item *ScheduledUpliftPolicy, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingScheduledUpliftPolicyAdjuster struct {
	Step float64
}

var _ ScheduledUpliftPolicyStep = (*RoundingScheduledUpliftPolicyAdjuster)(nil)

func (r *RoundingScheduledUpliftPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledUpliftPolicyAdjuster) Adjust(item *ScheduledUpliftPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScheduledUpliftPolicyEngine runs the scheduled uplift policy steps in order and keeps a trace of each.
type ScheduledUpliftPolicyEngine struct {
	Steps   []ScheduledUpliftPolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledUpliftPolicyEngine) Compute(item *ScheduledUpliftPolicy) float64 {
	current := item.NetVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledUpliftPolicyEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledUpliftPolicyEngine) EvaluateAll(items []*ScheduledUpliftPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledUpliftPolicyEngine(flagsValue *flags.Registry) *ScheduledUpliftPolicyEngine {
	return &ScheduledUpliftPolicyEngine{
		Steps: []ScheduledUpliftPolicyStep{
			&FlaggedScheduledUpliftPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-uplift-policy-scheduled",
				Percent: -8.7,
			},
			&PercentScheduledUpliftPolicyAdjuster{Percent: 9.4},
			&LabelScheduledUpliftPolicyAdjuster{
				Factors: map[string]float64{"west": 0.86, "central": 1.33, "south": 0.99},
			},
			&RoundingScheduledUpliftPolicyAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 99591.3,
	}
}

// ScheduledUpliftPolicyView how screens and exports show a scheduled uplift policy.
type ScheduledUpliftPolicyView struct {
	CodeText    string
	Label       string
	BasketSize  string
	GraceDays   string
	FloorValue  string
	Timezone    string
	Checksum    string
	UpdatedAt   string
	StatusLabel string
}

func ToScheduledUpliftPolicyView(item *ScheduledUpliftPolicy) *ScheduledUpliftPolicyView {
	return &ScheduledUpliftPolicyView{
		CodeText:    text.Truncate(item.Code, 120),
		Label:       item.Label,
		BasketSize:  strconv.Itoa(item.BasketSize),
		GraceDays:   strconv.Itoa(item.GraceDays),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Timezone:    text.Truncate(item.Timezone, 40),
		Checksum:    text.Truncate(item.Checksum, 120),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledUpliftPolicyViews(items []*ScheduledUpliftPolicy) []*ScheduledUpliftPolicyView {
	views := []*ScheduledUpliftPolicyView{}
	for _, item := range items {
		views = append(views, ToScheduledUpliftPolicyView(item))
	}
	return views
}

func SumScheduledUpliftPolicyView(view *ScheduledUpliftPolicyView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedGraceDays) + parsedFloorValue, nil
}

// ScheduledUpliftPolicyReport totals of scheduled uplift policies by label.
type ScheduledUpliftPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledUpliftPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledUpliftPolicyReport) Render() string {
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

func BuildScheduledUpliftPolicyReport(title string, items []*ScheduledUpliftPolicy, clockValue clock.Clock) *ScheduledUpliftPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &ScheduledUpliftPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledUpliftPolicyManager moves scheduled uplift policies through their life cycle and keeps a journal
// of what it did.
type ScheduledUpliftPolicyManager struct {
	Store     ScheduledUpliftPolicyStore
	Validator *ScheduledUpliftPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledUpliftPolicyEngine
}

func (s *ScheduledUpliftPolicyManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledUpliftPolicyManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled uplift policy %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledUpliftPolicyStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *ScheduledUpliftPolicyManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled uplift policy %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledUpliftPolicyStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *ScheduledUpliftPolicyManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled uplift policy %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledUpliftPolicyManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewScheduledUpliftPolicyManager(store ScheduledUpliftPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledUpliftPolicyManager {
	return &ScheduledUpliftPolicyManager{
		Store:     store,
		Validator: DefaultScheduledUpliftPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledUpliftPolicyEngine(flagsValue),
	}
}

// ProbeScheduledUpliftPolicy runs the default retry policy against a probe that succeeds late.
func ProbeScheduledUpliftPolicy() int {
	policyValue := retry.DefaultPolicy("scheduled-uplift-policy")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ScheduledUpliftPolicyBudgetFit counts how many amounts fit in a budget of 84562.0, in order.
func ScheduledUpliftPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84562.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
