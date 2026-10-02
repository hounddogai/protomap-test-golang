// Package baseline holds the rebate baseline records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package baseline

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

// RebateBaselineStatus where a rebate baseline is in its life cycle.
type RebateBaselineStatus string

const (
	RebateBaselineStatusPlanned    RebateBaselineStatus = "planned"
	RebateBaselineStatusScheduled  RebateBaselineStatus = "scheduled"
	RebateBaselineStatusInProgress RebateBaselineStatus = "in_progress"
	RebateBaselineStatusCompleted  RebateBaselineStatus = "completed"
	RebateBaselineStatusCancelled  RebateBaselineStatus = "cancelled"
)

// RebateBaseline is a rebate baseline as the rebate team keeps it.
type RebateBaseline struct {
	Code        string
	Title       string
	Budget      float64
	Pinned      bool
	ExternalRef string
	ListPrice   float64
	Status      RebateBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateBaseline) IsTerminal() bool {
	switch r.Status {
	case RebateBaselineStatusCancelled:
		return true
	}
	return false
}

func (r *RebateBaseline) CanMoveTo(next RebateBaselineStatus) bool {
	switch r.Status {
	case RebateBaselineStatusPlanned:
		switch next {
		case RebateBaselineStatusScheduled:
			return true
		}
		return false
	case RebateBaselineStatusScheduled:
		return next == RebateBaselineStatusCancelled
	case RebateBaselineStatusInProgress:
		return next == RebateBaselineStatusCompleted || next == RebateBaselineStatusCancelled
	case RebateBaselineStatusCompleted:
		return next == RebateBaselineStatusCancelled
	}
	return false
}

func (r *RebateBaseline) MoveTo(next RebateBaselineStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate baseline %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateBaseline) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RebateBaseline) EffectiveValue() float64 {
	return math.Round((r.ListPrice-r.Budget)*100) / 100
}

func (r *RebateBaseline) Copy() *RebateBaseline {
	return &RebateBaseline{
		Code:        r.Code,
		Title:       r.Title,
		Budget:      r.Budget,
		Pinned:      r.Pinned,
		ExternalRef: r.ExternalRef,
		ListPrice:   r.ListPrice,
		Status:      r.Status,
	}
}

func (r *RebateBaseline) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateBaseline starts a rebate baseline in status planned.
func NewRebateBaseline(code string, title string) *RebateBaseline {
	return &RebateBaseline{
		Code:        code,
		Title:       title,
		Budget:      0.0,
		Pinned:      false,
		ExternalRef: "",
		ListPrice:   0.0,
		Status:      RebateBaselineStatusPlanned,
	}
}

// RebateBaselineRule is a rule a rebate baseline must pass. Check returns its problems, or none.
type RebateBaselineRule interface {
	Check(item *RebateBaseline) []string
}

type RebateBaselineRequiredExternalRefRule struct {
	Message string
}

var _ RebateBaselineRule = (*RebateBaselineRequiredExternalRefRule)(nil)

func (r *RebateBaselineRequiredExternalRefRule) Check(item *RebateBaseline) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateBaselineBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ RebateBaselineRule = (*RebateBaselineBudgetRangeRule)(nil)

func (r *RebateBaselineBudgetRangeRule) Check(item *RebateBaseline) []string {
	value := item.Budget
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, r.Max))
	}
	return problems
}

type RebateBaselineRequiredCodeRule struct {
	Message string
}

var _ RebateBaselineRule = (*RebateBaselineRequiredCodeRule)(nil)

func (r *RebateBaselineRequiredCodeRule) Check(item *RebateBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateBaselineRequiredTitleRule struct {
	Message string
}

var _ RebateBaselineRule = (*RebateBaselineRequiredTitleRule)(nil)

func (r *RebateBaselineRequiredTitleRule) Check(item *RebateBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateBaselineTitleLengthRule struct {
	MaxLength int
}

var _ RebateBaselineRule = (*RebateBaselineTitleLengthRule)(nil)

func (r *RebateBaselineTitleLengthRule) Check(item *RebateBaseline) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateBaselineAllowedCodeRule struct {
	Allowed []string
}

var _ RebateBaselineRule = (*RebateBaselineAllowedCodeRule)(nil)

func (r *RebateBaselineAllowedCodeRule) Check(item *RebateBaseline) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// RebateBaselineValidator runs every rule of a rebate baseline.
type RebateBaselineValidator struct {
	Rules []RebateBaselineRule
}

func (r *RebateBaselineValidator) Validate(item *RebateBaseline) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateBaselineValidator) RequireValid(item *RebateBaseline) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateBaselineValidator) ValidateAll(items []*RebateBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateBaselineValidator() *RebateBaselineValidator {
	return &RebateBaselineValidator{
		Rules: []RebateBaselineRule{
			&RebateBaselineRequiredExternalRefRule{Message: "rebate baseline needs a value"},
			&RebateBaselineBudgetRangeRule{Min: 3.1, Max: 2962.9},
			&RebateBaselineRequiredCodeRule{Message: "rebate baseline needs a value"},
			&RebateBaselineRequiredTitleRule{Message: "rebate baseline needs this field"},
			&RebateBaselineTitleLengthRule{MaxLength: 16},
			&RebateBaselineAllowedCodeRule{Allowed: []string{"strict"}},
		},
	}
}

// RebateBaselineStore keeps rebate baselines by code.
type RebateBaselineStore interface {
	Find(code string) (*RebateBaseline, bool)
	Save(item *RebateBaseline)
	Remove(code string) bool
	List() []*RebateBaseline
}

// MemoryRebateBaselineStore keeps records in memory, in the order they were first saved.
type MemoryRebateBaselineStore struct {
	Items map[string]*RebateBaseline
	Order []string
}

var _ RebateBaselineStore = (*MemoryRebateBaselineStore)(nil)

func (m *MemoryRebateBaselineStore) Find(code string) (*RebateBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateBaselineStore) Save(item *RebateBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateBaselineStore) Remove(code string) bool {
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

func (m *MemoryRebateBaselineStore) List() []*RebateBaseline {
	out := []*RebateBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateBaselineStore() RebateBaselineStore {
	return &MemoryRebateBaselineStore{Items: map[string]*RebateBaseline{}, Order: []string{}}
}

// CachedRebateBaselineStore serves reads from a short-lived cache in front of another store.
type CachedRebateBaselineStore struct {
	Inner  RebateBaselineStore
	Cache  *cache.TTLCache[*RebateBaseline]
	Hits   int
	Misses int
}

var _ RebateBaselineStore = (*CachedRebateBaselineStore)(nil)

func (c *CachedRebateBaselineStore) Find(code string) (*RebateBaseline, bool) {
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

func (c *CachedRebateBaselineStore) Save(item *RebateBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateBaselineStore) List() []*RebateBaseline {
	return c.Inner.List()
}

func NewCachedRebateBaselineStore(inner RebateBaselineStore, ttl int, clockValue clock.Clock) RebateBaselineStore {
	return &CachedRebateBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateBaseline](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateBaselineQuery selects rebate baselines. Empty fields match all.
type RebateBaselineQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (r *RebateBaselineQuery) Matches(item *RebateBaseline) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.ListPrice < r.MinListPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateBaselineQuery) Apply(items []*RebateBaseline) []*RebateBaseline {
	matched := collections.Filter(items, func(candidate *RebateBaseline) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateBaselines(store RebateBaselineStore, query *RebateBaselineQuery) []*RebateBaseline {
	return query.Apply(store.List())
}

// RebateBaselineStep is one step of the rebate baseline calculation.
type RebateBaselineStep interface {
	Describe() string
	Adjust(item *RebateBaseline, value float64) float64
}

type PercentRebateBaselineAdjuster struct {
	Percent float64
}

var _ RebateBaselineStep = (*PercentRebateBaselineAdjuster)(nil)

func (p *PercentRebateBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateBaselineAdjuster) Adjust(item *RebateBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRebateBaselineAdjuster struct {
	Step float64
}

var _ RebateBaselineStep = (*RoundingRebateBaselineAdjuster)(nil)

func (r *RoundingRebateBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateBaselineAdjuster) Adjust(item *RebateBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredRebateBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateBaselineStep = (*TieredRebateBaselineAdjuster)(nil)

func (trba *TieredRebateBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trba.Bounds))
}

func (trba *TieredRebateBaselineAdjuster) Adjust(item *RebateBaseline, value float64) float64 {
	for index := range len(trba.Bounds) {
		if value <= trba.Bounds[index] && index < len(trba.Rates) {
			return value * trba.Rates[index]
		}
	}
	return value
}

type CapRebateBaselineAdjuster struct {
	Cap float64
}

var _ RebateBaselineStep = (*CapRebateBaselineAdjuster)(nil)

func (c *CapRebateBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateBaselineAdjuster) Adjust(item *RebateBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRebateBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateBaselineStep = (*FlaggedRebateBaselineAdjuster)(nil)

func (f *FlaggedRebateBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateBaselineAdjuster) Adjust(item *RebateBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RebateBaselineEngine runs the rebate baseline steps in order and keeps a trace of each.
type RebateBaselineEngine struct {
	Steps   []RebateBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateBaselineEngine) Evaluate(item *RebateBaseline) float64 {
	current := item.EffectiveValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateBaselineEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateBaselineEngine) EvaluateAll(items []*RebateBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateBaselineEngine(flagsValue *flags.Registry) *RebateBaselineEngine {
	return &RebateBaselineEngine{
		Steps: []RebateBaselineStep{
			&PercentRebateBaselineAdjuster{Percent: -12.5},
			&RoundingRebateBaselineAdjuster{Step: 1.0},
			&TieredRebateBaselineAdjuster{
				Bounds: []float64{3299.0, 3475.0, 5646.0, 9574.0},
				Rates:  []float64{0.82, 0.9, 0.98, 0.99},
			},
			&CapRebateBaselineAdjuster{Cap: 34048.0},
			&FlaggedRebateBaselineAdjuster{Flags: flagsValue, Flag: "rebate-baseline-weighted", Percent: 5.3},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 84597.7,
	}
}

// RebateBaselineView how screens and exports show a rebate baseline.
type RebateBaselineView struct {
	Code          string
	TitleText     string
	BudgetText    string
	Pinned        string
	ExternalRef   string
	ListPriceText string
	StatusLabel   string
}

func ToRebateBaselineView(item *RebateBaseline) *RebateBaselineView {
	return &RebateBaselineView{
		Code:          item.Code,
		TitleText:     item.Title,
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		ExternalRef:   text.Truncate(item.ExternalRef, 120),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRebateBaselineViews(items []*RebateBaseline) []*RebateBaselineView {
	views := []*RebateBaselineView{}
	for _, item := range items {
		views = append(views, ToRebateBaselineView(item))
	}
	return views
}

func SumRebateBaselineView(view *RebateBaselineView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedBudget + parsedListPrice, nil
}

// RebateBaselineReport totals of rebate baselines by title.
type RebateBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateBaselineReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateBaselineReport(title string, items []*RebateBaseline, clockValue clock.Clock) *RebateBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &RebateBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateBaselineService moves rebate baselines through their life cycle and keeps a journal of what it did.
type RebateBaselineService struct {
	Store     RebateBaselineStore
	Validator *RebateBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateBaselineEngine
}

func (r *RebateBaselineService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateBaselineService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate baseline %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateBaselineStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RebateBaselineService) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate baseline %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateBaselineStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RebateBaselineService) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate baseline %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateBaselineService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRebateBaselineService(store RebateBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateBaselineService {
	return &RebateBaselineService{
		Store:     store,
		Validator: DefaultRebateBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateBaselineEngine(flagsValue),
	}
}

// ProbeRebateBaseline runs the default retry policy against a probe that succeeds late.
func ProbeRebateBaseline() int {
	policy := retry.DefaultPolicy("rebate-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RebateBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RebateBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeRebateBaselineCode puts a rebate baseline code in its canonical RB- form.
func NormalizeRebateBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RB-") {
		return clean
	}
	return fmt.Sprintf("RB-%v", strings.ReplaceAll(clean, " ", "-"))
}
