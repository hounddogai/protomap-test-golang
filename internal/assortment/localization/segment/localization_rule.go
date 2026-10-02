package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationRuleStatus where a localization rule is in its life cycle.
type LocalizationRuleStatus string

const (
	LocalizationRuleStatusProposed  LocalizationRuleStatus = "proposed"
	LocalizationRuleStatusApproved  LocalizationRuleStatus = "approved"
	LocalizationRuleStatusRejected  LocalizationRuleStatus = "rejected"
	LocalizationRuleStatusWithdrawn LocalizationRuleStatus = "withdrawn"
)

// LocalizationRule is one localization rule, with what the planners need to act on it.
type LocalizationRule struct {
	Code       string
	Label      string
	Ratio      float64
	WindowDays int
	Budget     float64
	UpdatedAt  int
	UnitPrice  float64
	CreatedAt  int
	Retries    int
	Status     LocalizationRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationRule) IsTerminal() bool {
	switch l.Status {
	case LocalizationRuleStatusWithdrawn:
		return true
	}
	return false
}

func (l *LocalizationRule) CanMoveTo(next LocalizationRuleStatus) bool {
	switch l.Status {
	case LocalizationRuleStatusProposed:
		switch next {
		case LocalizationRuleStatusRejected:
			return true
		}
		return false
	case LocalizationRuleStatusApproved:
		return next == LocalizationRuleStatusRejected
	case LocalizationRuleStatusRejected:
		return next == LocalizationRuleStatusWithdrawn
	}
	return false
}

func (l *LocalizationRule) MoveTo(next LocalizationRuleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization rule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationRule) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *LocalizationRule) AdjustedTotal() float64 {
	return math.Round(l.Ratio*float64(l.UpdatedAt)*100) / 100
}

func (l *LocalizationRule) Copy() *LocalizationRule {
	return &LocalizationRule{
		Code:       l.Code,
		Label:      l.Label,
		Ratio:      l.Ratio,
		WindowDays: l.WindowDays,
		Budget:     l.Budget,
		UpdatedAt:  l.UpdatedAt,
		UnitPrice:  l.UnitPrice,
		CreatedAt:  l.CreatedAt,
		Retries:    l.Retries,
		Status:     l.Status,
	}
}

func (l *LocalizationRule) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLocalizationRule starts a localization rule in status proposed.
func NewLocalizationRule(code string, label string) *LocalizationRule {
	return &LocalizationRule{
		Code:       code,
		Label:      label,
		Ratio:      0.0,
		WindowDays: 0,
		Budget:     0.0,
		UpdatedAt:  0,
		UnitPrice:  0.0,
		CreatedAt:  0,
		Retries:    0,
		Status:     LocalizationRuleStatusProposed,
	}
}

// LocalizationRuleRule is a rule a localization rule must pass. Check returns its problems, or none.
type LocalizationRuleRule interface {
	Check(item *LocalizationRule) []string
}

type LocalizationRuleLabelLengthRule struct {
	MaxLength int
}

var _ LocalizationRuleRule = (*LocalizationRuleLabelLengthRule)(nil)

func (l *LocalizationRuleLabelLengthRule) Check(item *LocalizationRule) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationRuleUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ LocalizationRuleRule = (*LocalizationRuleUpdatedAtRangeRule)(nil)

func (l *LocalizationRuleUpdatedAtRangeRule) Check(item *LocalizationRule) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationRuleCodePrefixRule struct {
	Prefix string
}

var _ LocalizationRuleRule = (*LocalizationRuleCodePrefixRule)(nil)

func (l *LocalizationRuleCodePrefixRule) Check(item *LocalizationRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LocalizationRuleCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationRuleRule = (*LocalizationRuleCodeLengthRule)(nil)

func (l *LocalizationRuleCodeLengthRule) Check(item *LocalizationRule) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationRuleValidator runs every rule of a localization rule.
type LocalizationRuleValidator struct {
	Rules []LocalizationRuleRule
}

func (l *LocalizationRuleValidator) Validate(item *LocalizationRule) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationRuleValidator) RequireValid(item *LocalizationRule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationRuleValidator) ValidateAll(items []*LocalizationRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationRuleValidator() *LocalizationRuleValidator {
	return &LocalizationRuleValidator{
		Rules: []LocalizationRuleRule{
			&LocalizationRuleLabelLengthRule{MaxLength: 120},
			&LocalizationRuleUpdatedAtRangeRule{Min: 80, Max: 80},
			&LocalizationRuleCodePrefixRule{Prefix: "X"},
			&LocalizationRuleCodeLengthRule{MaxLength: 16},
		},
	}
}

// LocalizationRuleStore keeps localization rules by code.
type LocalizationRuleStore interface {
	Find(code string) (*LocalizationRule, bool)
	Save(item *LocalizationRule)
	Remove(code string) bool
	List() []*LocalizationRule
}

// MemoryLocalizationRuleStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationRuleStore struct {
	Items map[string]*LocalizationRule
	Order []string
}

var _ LocalizationRuleStore = (*MemoryLocalizationRuleStore)(nil)

func (m *MemoryLocalizationRuleStore) Find(code string) (*LocalizationRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationRuleStore) Save(item *LocalizationRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationRuleStore) Remove(code string) bool {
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

func (m *MemoryLocalizationRuleStore) List() []*LocalizationRule {
	out := []*LocalizationRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationRuleStore() LocalizationRuleStore {
	return &MemoryLocalizationRuleStore{Items: map[string]*LocalizationRule{}, Order: []string{}}
}

// CachedLocalizationRuleStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationRuleStore struct {
	Inner  LocalizationRuleStore
	Cache  *cache.TTLCache[*LocalizationRule]
	Hits   int
	Misses int
}

var _ LocalizationRuleStore = (*CachedLocalizationRuleStore)(nil)

func (c *CachedLocalizationRuleStore) Find(code string) (*LocalizationRule, bool) {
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

func (c *CachedLocalizationRuleStore) Save(item *LocalizationRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationRuleStore) List() []*LocalizationRule {
	return c.Inner.List()
}

func NewCachedLocalizationRuleStore(inner LocalizationRuleStore, ttl int, clockValue clock.Clock) LocalizationRuleStore {
	return &CachedLocalizationRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationRuleQuery selects localization rules. Empty fields match all.
type LocalizationRuleQuery struct {
	Label         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (l *LocalizationRuleQuery) Matches(item *LocalizationRule) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.WindowDays < l.MinWindowDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationRuleQuery) Apply(items []*LocalizationRule) []*LocalizationRule {
	matched := collections.Filter(items, func(candidate *LocalizationRule) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationRules(store LocalizationRuleStore, query *LocalizationRuleQuery) []*LocalizationRule {
	return query.Apply(store.List())
}

// LocalizationRuleStep is one step of the localization rule calculation.
type LocalizationRuleStep interface {
	Describe() string
	Adjust(item *LocalizationRule, value float64) float64
}

type TieredLocalizationRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationRuleStep = (*TieredLocalizationRuleAdjuster)(nil)

func (tlra *TieredLocalizationRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlra.Bounds))
}

func (tlra *TieredLocalizationRuleAdjuster) Adjust(item *LocalizationRule, value float64) float64 {
	for index := range len(tlra.Bounds) {
		if value <= tlra.Bounds[index] && index < len(tlra.Rates) {
			return value * tlra.Rates[index]
		}
	}
	return value
}

type MinimumLocalizationRuleAdjuster struct {
	Minimum float64
}

var _ LocalizationRuleStep = (*MinimumLocalizationRuleAdjuster)(nil)

func (m *MinimumLocalizationRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationRuleAdjuster) Adjust(item *LocalizationRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelLocalizationRuleAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationRuleStep = (*LabelLocalizationRuleAdjuster)(nil)

func (l *LabelLocalizationRuleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLocalizationRuleAdjuster) Adjust(item *LocalizationRule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LocalizationRuleEngine runs the localization rule steps in order and keeps a trace of each.
type LocalizationRuleEngine struct {
	Steps   []LocalizationRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationRuleEngine) Run(item *LocalizationRule) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationRuleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationRuleEngine) EvaluateAll(items []*LocalizationRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLocalizationRuleEngine() *LocalizationRuleEngine {
	return &LocalizationRuleEngine{
		Steps: []LocalizationRuleStep{
			&TieredLocalizationRuleAdjuster{
				Bounds: []float64{1464.0, 5337.0, 7707.0, 9593.0},
				Rates:  []float64{0.88, 1.0, 0.83, 0.96},
			},
			&MinimumLocalizationRuleAdjuster{Minimum: 11.3},
			&LabelLocalizationRuleAdjuster{
				Factors: map[string]float64{"east": 0.7, "online": 1.28, "south": 1.0},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 57728.9,
	}
}

// LocalizationRuleView how screens and exports show a localization rule.
type LocalizationRuleView struct {
	CodeText       string
	Label          string
	RatioText      string
	WindowDaysText string
	Budget         string
	UpdatedAtText  string
	UnitPriceText  string
	CreatedAt      string
	Retries        string
	StatusLabel    string
}

func ToLocalizationRuleView(item *LocalizationRule) *LocalizationRuleView {
	return &LocalizationRuleView{
		CodeText:       text.Truncate(item.Code, 80),
		Label:          text.Truncate(item.Label, 120),
		RatioText:      strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Budget:         strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UpdatedAtText:  strconv.Itoa(item.UpdatedAt),
		UnitPriceText:  strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		Retries:        strconv.Itoa(item.Retries),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationRuleViews(items []*LocalizationRule) []*LocalizationRuleView {
	views := []*LocalizationRuleView{}
	for _, item := range items {
		views = append(views, ToLocalizationRuleView(item))
	}
	return views
}

func SumLocalizationRuleView(view *LocalizationRuleView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedRatio + float64(parsedWindowDays) + parsedBudget, nil
}

// LocalizationRuleReport totals of localization rules by label.
type LocalizationRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationRuleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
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

func BuildLocalizationRuleReport(title string, items []*LocalizationRule, clockValue clock.Clock) *LocalizationRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &LocalizationRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// LocalizationRuleCoordinator moves localization rules through their life cycle and keeps a journal of what
// it did.
type LocalizationRuleCoordinator struct {
	Store     LocalizationRuleStore
	Validator *LocalizationRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationRuleEngine
}

func (l *LocalizationRuleCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationRuleCoordinator) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization rule %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationRuleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LocalizationRuleCoordinator) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization rule %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationRuleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LocalizationRuleCoordinator) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization rule %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationRuleCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewLocalizationRuleCoordinator(store LocalizationRuleStore, clockValue clock.Clock) *LocalizationRuleCoordinator {
	return &LocalizationRuleCoordinator{
		Store:     store,
		Validator: DefaultLocalizationRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationRuleEngine(),
	}
}

func LocalizationRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LocalizationRuleBudgetFit counts how many amounts fit in a budget of 61223.0, in order.
func LocalizationRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61223.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLocalizationRule runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationRule() int {
	policy := retry.DefaultPolicy("localization-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
