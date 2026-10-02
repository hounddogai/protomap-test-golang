package bundle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingRuleStatus where a onboarding rule is in its life cycle.
type OnboardingRuleStatus string

const (
	OnboardingRuleStatusIdle     OnboardingRuleStatus = "idle"
	OnboardingRuleStatusWarming  OnboardingRuleStatus = "warming"
	OnboardingRuleStatusReady    OnboardingRuleStatus = "ready"
	OnboardingRuleStatusDraining OnboardingRuleStatus = "draining"
	OnboardingRuleStatusStopped  OnboardingRuleStatus = "stopped"
)

// OnboardingRule is the record of a onboarding rule and its current status.
type OnboardingRule struct {
	Code      string
	Label     string
	Threshold float64
	VendorID  string
	Reviewer  string
	Country   string
	Sequence  int
	Ceiling   float64
	Status    OnboardingRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingRule) IsTerminal() bool {
	switch o.Status {
	case OnboardingRuleStatusStopped:
		return true
	}
	return false
}

func (o *OnboardingRule) CanMoveTo(next OnboardingRuleStatus) bool {
	switch o.Status {
	case OnboardingRuleStatusIdle:
		return next == OnboardingRuleStatusReady || next == OnboardingRuleStatusStopped
	case OnboardingRuleStatusWarming:
		switch next {
		case OnboardingRuleStatusDraining, OnboardingRuleStatusStopped:
			return true
		}
		return false
	case OnboardingRuleStatusReady:
		switch next {
		case OnboardingRuleStatusDraining, OnboardingRuleStatusStopped:
			return true
		}
		return false
	case OnboardingRuleStatusDraining:
		switch next {
		case OnboardingRuleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingRule) MoveTo(next OnboardingRuleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding rule %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingRule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Label)
}

func (o *OnboardingRule) ProjectedLoad() float64 {
	return math.Round((float64(o.Sequence)+o.Ceiling)*100) / 100
}

func (o *OnboardingRule) Copy() *OnboardingRule {
	return &OnboardingRule{
		Code:      o.Code,
		Label:     o.Label,
		Threshold: o.Threshold,
		VendorID:  o.VendorID,
		Reviewer:  o.Reviewer,
		Country:   o.Country,
		Sequence:  o.Sequence,
		Ceiling:   o.Ceiling,
		Status:    o.Status,
	}
}

func (o *OnboardingRule) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOnboardingRule starts a onboarding rule in status idle.
func NewOnboardingRule(code string, label string) *OnboardingRule {
	return &OnboardingRule{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		VendorID:  "",
		Reviewer:  "",
		Country:   "",
		Sequence:  0,
		Ceiling:   0.0,
		Status:    OnboardingRuleStatusIdle,
	}
}

// OnboardingRuleRule is a rule a onboarding rule must pass. Check returns its problems, or none.
type OnboardingRuleRule interface {
	Check(item *OnboardingRule) []string
}

type OnboardingRuleRequiredVendorIDRule struct {
	Message string
}

var _ OnboardingRuleRule = (*OnboardingRuleRequiredVendorIDRule)(nil)

func (o *OnboardingRuleRequiredVendorIDRule) Check(item *OnboardingRule) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingRuleCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingRuleRule = (*OnboardingRuleCeilingRangeRule)(nil)

func (o *OnboardingRuleCeilingRangeRule) Check(item *OnboardingRule) []string {
	value := item.Ceiling
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingRuleVendorIDLengthRule struct {
	MaxLength int
}

var _ OnboardingRuleRule = (*OnboardingRuleVendorIDLengthRule)(nil)

func (o *OnboardingRuleVendorIDLengthRule) Check(item *OnboardingRule) []string {
	size := len(item.VendorID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingRuleRequiredReviewerRule struct {
	Message string
}

var _ OnboardingRuleRule = (*OnboardingRuleRequiredReviewerRule)(nil)

func (o *OnboardingRuleRequiredReviewerRule) Check(item *OnboardingRule) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingRuleCodePrefixRule struct {
	Prefix string
}

var _ OnboardingRuleRule = (*OnboardingRuleCodePrefixRule)(nil)

func (o *OnboardingRuleCodePrefixRule) Check(item *OnboardingRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingRuleLabelLengthRule struct {
	MaxLength int
}

var _ OnboardingRuleRule = (*OnboardingRuleLabelLengthRule)(nil)

func (o *OnboardingRuleLabelLengthRule) Check(item *OnboardingRule) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OnboardingRuleValidator runs every rule of a onboarding rule.
type OnboardingRuleValidator struct {
	Rules []OnboardingRuleRule
}

func (o *OnboardingRuleValidator) Validate(item *OnboardingRule) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingRuleValidator) RequireValid(item *OnboardingRule) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingRuleValidator) ValidateAll(items []*OnboardingRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingRuleValidator() *OnboardingRuleValidator {
	return &OnboardingRuleValidator{
		Rules: []OnboardingRuleRule{
			&OnboardingRuleRequiredVendorIDRule{Message: "onboarding rule needs this field"},
			&OnboardingRuleCeilingRangeRule{Min: 5.3, Max: 1974.6},
			&OnboardingRuleVendorIDLengthRule{MaxLength: 32},
			&OnboardingRuleRequiredReviewerRule{Message: "onboarding rule needs this field"},
			&OnboardingRuleCodePrefixRule{Prefix: "ACM"},
			&OnboardingRuleLabelLengthRule{MaxLength: 32},
		},
	}
}

// OnboardingRuleStore keeps onboarding rules by code.
type OnboardingRuleStore interface {
	Find(code string) (*OnboardingRule, bool)
	Save(item *OnboardingRule)
	Remove(code string) bool
	List() []*OnboardingRule
}

// MemoryOnboardingRuleStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingRuleStore struct {
	Items map[string]*OnboardingRule
	Order []string
}

var _ OnboardingRuleStore = (*MemoryOnboardingRuleStore)(nil)

func (m *MemoryOnboardingRuleStore) Find(code string) (*OnboardingRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingRuleStore) Save(item *OnboardingRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingRuleStore) Remove(code string) bool {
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

func (m *MemoryOnboardingRuleStore) List() []*OnboardingRule {
	out := []*OnboardingRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingRuleStore() OnboardingRuleStore {
	return &MemoryOnboardingRuleStore{Items: map[string]*OnboardingRule{}, Order: []string{}}
}

// CachedOnboardingRuleStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingRuleStore struct {
	Inner  OnboardingRuleStore
	Cache  *cache.TTLCache[*OnboardingRule]
	Hits   int
	Misses int
}

var _ OnboardingRuleStore = (*CachedOnboardingRuleStore)(nil)

func (c *CachedOnboardingRuleStore) Find(code string) (*OnboardingRule, bool) {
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

func (c *CachedOnboardingRuleStore) Save(item *OnboardingRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingRuleStore) List() []*OnboardingRule {
	return c.Inner.List()
}

func NewCachedOnboardingRuleStore(inner OnboardingRuleStore, ttl int, clockValue clock.Clock) OnboardingRuleStore {
	return &CachedOnboardingRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingRuleQuery selects onboarding rules. Empty fields match all.
type OnboardingRuleQuery struct {
	Country      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (o *OnboardingRuleQuery) Matches(item *OnboardingRule) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.Threshold < o.MinThreshold {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingRuleQuery) Apply(items []*OnboardingRule) []*OnboardingRule {
	matched := collections.Filter(items, func(candidate *OnboardingRule) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingRules(store OnboardingRuleStore, query *OnboardingRuleQuery) []*OnboardingRule {
	return query.Apply(store.List())
}

// OnboardingRuleModifier is one step of the onboarding rule calculation.
type OnboardingRuleModifier interface {
	Describe() string
	Adjust(item *OnboardingRule, value float64) float64
}

type CapOnboardingRuleAdjuster struct {
	Cap float64
}

var _ OnboardingRuleModifier = (*CapOnboardingRuleAdjuster)(nil)

func (c *CapOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingRuleAdjuster) Adjust(item *OnboardingRule, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumOnboardingRuleAdjuster struct {
	Minimum float64
}

var _ OnboardingRuleModifier = (*MinimumOnboardingRuleAdjuster)(nil)

func (m *MinimumOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingRuleAdjuster) Adjust(item *OnboardingRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OnboardingRuleCeilingOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingRuleModifier = (*OnboardingRuleCeilingOffsetAdjuster)(nil)

func (o *OnboardingRuleCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", o.Weight)
}

func (o *OnboardingRuleCeilingOffsetAdjuster) Adjust(item *OnboardingRule, value float64) float64 {
	return value + item.Ceiling*o.Weight
}

type PercentOnboardingRuleAdjuster struct {
	Percent float64
}

var _ OnboardingRuleModifier = (*PercentOnboardingRuleAdjuster)(nil)

func (p *PercentOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingRuleAdjuster) Adjust(item *OnboardingRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingOnboardingRuleAdjuster struct {
	Step float64
}

var _ OnboardingRuleModifier = (*RoundingOnboardingRuleAdjuster)(nil)

func (r *RoundingOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingRuleAdjuster) Adjust(item *OnboardingRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredOnboardingRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingRuleModifier = (*TieredOnboardingRuleAdjuster)(nil)

func (tora *TieredOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tora.Bounds))
}

func (tora *TieredOnboardingRuleAdjuster) Adjust(item *OnboardingRule, value float64) float64 {
	for index := range len(tora.Bounds) {
		if value <= tora.Bounds[index] && index < len(tora.Rates) {
			return value * tora.Rates[index]
		}
	}
	return value
}

// OnboardingRuleEngine runs the onboarding rule steps in order and keeps a trace of each.
type OnboardingRuleEngine struct {
	Steps   []OnboardingRuleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingRuleEngine) Run(item *OnboardingRule) float64 {
	current := item.ProjectedLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingRuleEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingRuleEngine) EvaluateAll(items []*OnboardingRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOnboardingRuleEngine() *OnboardingRuleEngine {
	return &OnboardingRuleEngine{
		Steps: []OnboardingRuleModifier{
			&CapOnboardingRuleAdjuster{Cap: 33716.0},
			&MinimumOnboardingRuleAdjuster{Minimum: 18.8},
			&OnboardingRuleCeilingOffsetAdjuster{Weight: 1.96},
			&PercentOnboardingRuleAdjuster{Percent: 1.9},
			&RoundingOnboardingRuleAdjuster{Step: 0.05},
			&TieredOnboardingRuleAdjuster{
				Bounds: []float64{3585.0, 4714.0, 9248.0},
				Rates:  []float64{0.86, 1.0, 1.0},
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 71130.0,
	}
}

// OnboardingRuleReport totals of onboarding rules by country.
type OnboardingRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingRuleReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingRuleReport(title string, items []*OnboardingRule, clockValue clock.Clock) *OnboardingRuleReport {
	groups := collections.GroupBy(items, func(entry *OnboardingRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingRule) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OnboardingRuleCoordinator moves onboarding rules through their life cycle and keeps a journal of what it
// did.
type OnboardingRuleCoordinator struct {
	Store     OnboardingRuleStore
	Validator *OnboardingRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingRuleEngine
}

func (o *OnboardingRuleCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingRuleCoordinator) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding rule %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingRuleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (o *OnboardingRuleCoordinator) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding rule %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingRuleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (o *OnboardingRuleCoordinator) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding rule %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingRuleCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingRuleCoordinator(store OnboardingRuleStore, clockValue clock.Clock) *OnboardingRuleCoordinator {
	return &OnboardingRuleCoordinator{
		Store:     store,
		Validator: DefaultOnboardingRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingRuleEngine(),
	}
}

// OnboardingRuleBudgetFit counts how many amounts fit in a budget of 92220.0, in order.
func OnboardingRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92220.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOnboardingRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
