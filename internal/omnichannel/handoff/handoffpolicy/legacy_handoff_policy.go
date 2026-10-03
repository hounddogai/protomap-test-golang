package handoffpolicy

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

// LegacyHandoffPolicyRule is a rule a legacy handoff policy must pass. Check returns its problems, or none.
type LegacyHandoffPolicyRule interface {
	Check(item *LegacyHandoffPolicy) []string
}

type LegacyHandoffPolicyLimitRangeRule struct {
	Min int
	Max int
}

var _ LegacyHandoffPolicyRule = (*LegacyHandoffPolicyLimitRangeRule)(nil)

func (l *LegacyHandoffPolicyLimitRangeRule) Check(item *LegacyHandoffPolicy) []string {
	value := item.Limit
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyHandoffPolicyDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyHandoffPolicyRule = (*LegacyHandoffPolicyDiscountRangeRule)(nil)

func (l *LegacyHandoffPolicyDiscountRangeRule) Check(item *LegacyHandoffPolicy) []string {
	value := item.Discount
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyHandoffPolicyRequiredTimezoneRule struct {
	Message string
}

var _ LegacyHandoffPolicyRule = (*LegacyHandoffPolicyRequiredTimezoneRule)(nil)

func (l *LegacyHandoffPolicyRequiredTimezoneRule) Check(item *LegacyHandoffPolicy) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyHandoffPolicyChannelLengthRule struct {
	MaxLength int
}

var _ LegacyHandoffPolicyRule = (*LegacyHandoffPolicyChannelLengthRule)(nil)

func (l *LegacyHandoffPolicyChannelLengthRule) Check(item *LegacyHandoffPolicy) []string {
	size := len(item.Channel)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyHandoffPolicyGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ LegacyHandoffPolicyRule = (*LegacyHandoffPolicyGraceDaysRangeRule)(nil)

func (l *LegacyHandoffPolicyGraceDaysRangeRule) Check(item *LegacyHandoffPolicy) []string {
	value := item.GraceDays
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyHandoffPolicyLabelLengthRule struct {
	MaxLength int
}

var _ LegacyHandoffPolicyRule = (*LegacyHandoffPolicyLabelLengthRule)(nil)

func (l *LegacyHandoffPolicyLabelLengthRule) Check(item *LegacyHandoffPolicy) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyHandoffPolicyValidator runs every rule of a legacy handoff policy.
type LegacyHandoffPolicyValidator struct {
	Rules []LegacyHandoffPolicyRule
}

func (l *LegacyHandoffPolicyValidator) Validate(item *LegacyHandoffPolicy) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyHandoffPolicyValidator) RequireValid(item *LegacyHandoffPolicy) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyHandoffPolicyValidator) ValidateAll(items []*LegacyHandoffPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyHandoffPolicyValidator() *LegacyHandoffPolicyValidator {
	return &LegacyHandoffPolicyValidator{
		Rules: []LegacyHandoffPolicyRule{
			&LegacyHandoffPolicyLimitRangeRule{Min: 80, Max: 1000},
			&LegacyHandoffPolicyDiscountRangeRule{Min: 9.7, Max: 1236.9},
			&LegacyHandoffPolicyRequiredTimezoneRule{Message: "legacy handoff policy needs this field"},
			&LegacyHandoffPolicyChannelLengthRule{MaxLength: 32},
			&LegacyHandoffPolicyGraceDaysRangeRule{Min: 16, Max: 3600},
			&LegacyHandoffPolicyLabelLengthRule{MaxLength: 80},
		},
	}
}

// LegacyHandoffPolicyStore keeps legacy handoff policies by code.
type LegacyHandoffPolicyStore interface {
	Find(code string) (*LegacyHandoffPolicy, bool)
	Save(item *LegacyHandoffPolicy)
	Remove(code string) bool
	List() []*LegacyHandoffPolicy
}

// MemoryLegacyHandoffPolicyStore keeps records in memory, in the order they were first saved.
type MemoryLegacyHandoffPolicyStore struct {
	Items map[string]*LegacyHandoffPolicy
	Order []string
}

var _ LegacyHandoffPolicyStore = (*MemoryLegacyHandoffPolicyStore)(nil)

func (m *MemoryLegacyHandoffPolicyStore) Find(code string) (*LegacyHandoffPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyHandoffPolicyStore) Save(item *LegacyHandoffPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyHandoffPolicyStore) Remove(code string) bool {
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

func (m *MemoryLegacyHandoffPolicyStore) List() []*LegacyHandoffPolicy {
	out := []*LegacyHandoffPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyHandoffPolicyStore() LegacyHandoffPolicyStore {
	return &MemoryLegacyHandoffPolicyStore{Items: map[string]*LegacyHandoffPolicy{}, Order: []string{}}
}

// CachedLegacyHandoffPolicyStore serves reads from a short-lived cache in front of another store.
type CachedLegacyHandoffPolicyStore struct {
	Inner  LegacyHandoffPolicyStore
	Cache  *cache.TTLCache[*LegacyHandoffPolicy]
	Hits   int
	Misses int
}

var _ LegacyHandoffPolicyStore = (*CachedLegacyHandoffPolicyStore)(nil)

func (c *CachedLegacyHandoffPolicyStore) Find(code string) (*LegacyHandoffPolicy, bool) {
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

func (c *CachedLegacyHandoffPolicyStore) Save(item *LegacyHandoffPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyHandoffPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyHandoffPolicyStore) List() []*LegacyHandoffPolicy {
	return c.Inner.List()
}

func NewCachedLegacyHandoffPolicyStore(inner LegacyHandoffPolicyStore, ttl int, clockValue clock.Clock) LegacyHandoffPolicyStore {
	return &CachedLegacyHandoffPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyHandoffPolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyHandoffPolicyQuery selects legacy handoff policies. Empty fields match all.
type LegacyHandoffPolicyQuery struct {
	Channel     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (l *LegacyHandoffPolicyQuery) Matches(item *LegacyHandoffPolicy) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Discount < l.MinDiscount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyHandoffPolicyQuery) Apply(items []*LegacyHandoffPolicy) []*LegacyHandoffPolicy {
	matched := collections.Filter(items, func(candidate *LegacyHandoffPolicy) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyHandoffPolicies(store LegacyHandoffPolicyStore, query *LegacyHandoffPolicyQuery) []*LegacyHandoffPolicy {
	return query.Apply(store.List())
}

// LegacyHandoffPolicyModifier is one step of the legacy handoff policy calculation.
type LegacyHandoffPolicyModifier interface {
	Describe() string
	Adjust(item *LegacyHandoffPolicy, value float64) float64
}

type TieredLegacyHandoffPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyHandoffPolicyModifier = (*TieredLegacyHandoffPolicyAdjuster)(nil)

func (tlhpa *TieredLegacyHandoffPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlhpa.Bounds))
}

func (tlhpa *TieredLegacyHandoffPolicyAdjuster) Adjust(item *LegacyHandoffPolicy, value float64) float64 {
	for index := range len(tlhpa.Bounds) {
		if value <= tlhpa.Bounds[index] && index < len(tlhpa.Rates) {
			return value * tlhpa.Rates[index]
		}
	}
	return value
}

type MinimumLegacyHandoffPolicyAdjuster struct {
	Minimum float64
}

var _ LegacyHandoffPolicyModifier = (*MinimumLegacyHandoffPolicyAdjuster)(nil)

func (m *MinimumLegacyHandoffPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyHandoffPolicyAdjuster) Adjust(item *LegacyHandoffPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChannelLegacyHandoffPolicyAdjuster struct {
	Factors map[string]float64
}

var _ LegacyHandoffPolicyModifier = (*ChannelLegacyHandoffPolicyAdjuster)(nil)

func (c *ChannelLegacyHandoffPolicyAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelLegacyHandoffPolicyAdjuster) Adjust(item *LegacyHandoffPolicy, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLegacyHandoffPolicyAdjuster struct {
	Percent float64
}

var _ LegacyHandoffPolicyModifier = (*PercentLegacyHandoffPolicyAdjuster)(nil)

func (p *PercentLegacyHandoffPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyHandoffPolicyAdjuster) Adjust(item *LegacyHandoffPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapLegacyHandoffPolicyAdjuster struct {
	Cap float64
}

var _ LegacyHandoffPolicyModifier = (*CapLegacyHandoffPolicyAdjuster)(nil)

func (c *CapLegacyHandoffPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyHandoffPolicyAdjuster) Adjust(item *LegacyHandoffPolicy, value float64) float64 {
	return min(value, c.Cap)
}

// LegacyHandoffPolicyEngine runs the legacy handoff policy steps in order and keeps a trace of each.
type LegacyHandoffPolicyEngine struct {
	Steps   []LegacyHandoffPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyHandoffPolicyEngine) Run(item *LegacyHandoffPolicy) float64 {
	current := item.WeightedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyHandoffPolicyEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyHandoffPolicyEngine) EvaluateAll(items []*LegacyHandoffPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyHandoffPolicyEngine() *LegacyHandoffPolicyEngine {
	return &LegacyHandoffPolicyEngine{
		Steps: []LegacyHandoffPolicyModifier{
			&TieredLegacyHandoffPolicyAdjuster{
				Bounds: []float64{430.0, 6734.0, 8406.0},
				Rates:  []float64{0.82, 0.9, 0.86},
			},
			&MinimumLegacyHandoffPolicyAdjuster{Minimum: 33.2},
			&ChannelLegacyHandoffPolicyAdjuster{
				Factors: map[string]float64{"east": 0.92, "north": 0.71, "retail": 0.94},
			},
			&PercentLegacyHandoffPolicyAdjuster{Percent: 12.4},
			&CapLegacyHandoffPolicyAdjuster{Cap: 7435.0},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 3579.4,
	}
}

// LegacyHandoffPolicyView how screens and exports show a legacy handoff policy.
type LegacyHandoffPolicyView struct {
	Code             string
	LabelText        string
	Approved         string
	Discount         string
	Limit            string
	GraceDays        string
	Channel          string
	Timezone         string
	Region           string
	LeadTimeDaysText string
	StatusLabel      string
}

func ToLegacyHandoffPolicyView(item *LegacyHandoffPolicy) *LegacyHandoffPolicyView {
	return &LegacyHandoffPolicyView{
		Code:             item.Code,
		LabelText:        item.Label,
		Approved:         fmt.Sprintf("%v", item.Approved),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Limit:            strconv.Itoa(item.Limit),
		GraceDays:        strconv.Itoa(item.GraceDays),
		Channel:          item.Channel,
		Timezone:         item.Timezone,
		Region:           item.Region,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyHandoffPolicyViews(items []*LegacyHandoffPolicy) []*LegacyHandoffPolicyView {
	views := []*LegacyHandoffPolicyView{}
	for _, item := range items {
		views = append(views, ToLegacyHandoffPolicyView(item))
	}
	return views
}

func SumLegacyHandoffPolicyView(view *LegacyHandoffPolicyView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedDiscount + float64(parsedLimit) + float64(parsedGraceDays), nil
}

// LegacyHandoffPolicyReport totals of legacy handoff policies by channel.
type LegacyHandoffPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyHandoffPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyHandoffPolicyReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyHandoffPolicyReport(title string, items []*LegacyHandoffPolicy, clockValue clock.Clock) *LegacyHandoffPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &LegacyHandoffPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyHandoffPolicyCoordinator moves legacy handoff policies through their life cycle and keeps a journal
// of what it did.
type LegacyHandoffPolicyCoordinator struct {
	Store     LegacyHandoffPolicyStore
	Validator *LegacyHandoffPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyHandoffPolicyEngine
}

func (l *LegacyHandoffPolicyCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyHandoffPolicyCoordinator) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy handoff policy %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyHandoffPolicyStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LegacyHandoffPolicyCoordinator) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy handoff policy %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyHandoffPolicyStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LegacyHandoffPolicyCoordinator) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy handoff policy %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyHandoffPolicyCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLegacyHandoffPolicyCoordinator(store LegacyHandoffPolicyStore, clockValue clock.Clock) *LegacyHandoffPolicyCoordinator {
	return &LegacyHandoffPolicyCoordinator{
		Store:     store,
		Validator: DefaultLegacyHandoffPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyHandoffPolicyEngine(),
	}
}

// LegacyHandoffPolicyBudgetFit counts how many amounts fit in a budget of 9612.0, in order.
func LegacyHandoffPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9612.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LegacyHandoffPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func LegacyHandoffPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LegacyHandoffPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
