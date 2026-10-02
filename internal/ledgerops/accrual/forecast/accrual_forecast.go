// Package forecast holds the accrual forecast records of ledgerops's accrual work, and the rules, stores, and
// calculations around them.
package forecast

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

// AccrualForecastStatus where a accrual forecast is in its life cycle.
type AccrualForecastStatus string

const (
	AccrualForecastStatusOpen     AccrualForecastStatus = "open"
	AccrualForecastStatusInReview AccrualForecastStatus = "in_review"
	AccrualForecastStatusResolved AccrualForecastStatus = "resolved"
	AccrualForecastStatusReopened AccrualForecastStatus = "reopened"
	AccrualForecastStatusArchived AccrualForecastStatus = "archived"
)

// AccrualForecast is a accrual forecast as the accrual team keeps it.
type AccrualForecast struct {
	Code      string
	Label     string
	Threshold float64
	Priority  int
	Quantity  int
	UpdatedAt int
	Budget    float64
	Status    AccrualForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualForecast) IsTerminal() bool {
	switch a.Status {
	case AccrualForecastStatusArchived:
		return true
	}
	return false
}

func (a *AccrualForecast) CanMoveTo(next AccrualForecastStatus) bool {
	switch a.Status {
	case AccrualForecastStatusOpen:
		return next == AccrualForecastStatusInReview || next == AccrualForecastStatusArchived
	case AccrualForecastStatusInReview:
		switch next {
		case AccrualForecastStatusArchived:
			return true
		}
		return false
	case AccrualForecastStatusResolved:
		switch next {
		case AccrualForecastStatusArchived:
			return true
		}
		return false
	case AccrualForecastStatusReopened:
		return next == AccrualForecastStatusArchived
	}
	return false
}

func (a *AccrualForecast) MoveTo(next AccrualForecastStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual forecast %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualForecast) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AccrualForecast) WeightedValue() float64 {
	return math.Round((a.Threshold-float64(a.UpdatedAt))*100) / 100
}

func (a *AccrualForecast) Copy() *AccrualForecast {
	return &AccrualForecast{
		Code:      a.Code,
		Label:     a.Label,
		Threshold: a.Threshold,
		Priority:  a.Priority,
		Quantity:  a.Quantity,
		UpdatedAt: a.UpdatedAt,
		Budget:    a.Budget,
		Status:    a.Status,
	}
}

func (a *AccrualForecast) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualForecast starts a accrual forecast in status open.
func NewAccrualForecast(code string, label string) *AccrualForecast {
	return &AccrualForecast{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		Priority:  0,
		Quantity:  0,
		UpdatedAt: 0,
		Budget:    0.0,
		Status:    AccrualForecastStatusOpen,
	}
}

// AccrualForecastRule is a rule a accrual forecast must pass. Check returns its problems, or none.
type AccrualForecastRule interface {
	Check(item *AccrualForecast) []string
}

type AccrualForecastRequiredCodeRule struct {
	Message string
}

var _ AccrualForecastRule = (*AccrualForecastRequiredCodeRule)(nil)

func (a *AccrualForecastRequiredCodeRule) Check(item *AccrualForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualForecastAllowedCodeRule struct {
	Allowed []string
}

var _ AccrualForecastRule = (*AccrualForecastAllowedCodeRule)(nil)

func (a *AccrualForecastAllowedCodeRule) Check(item *AccrualForecast) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type AccrualForecastRequiredLabelRule struct {
	Message string
}

var _ AccrualForecastRule = (*AccrualForecastRequiredLabelRule)(nil)

func (a *AccrualForecastRequiredLabelRule) Check(item *AccrualForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualForecastValidator runs every rule of a accrual forecast.
type AccrualForecastValidator struct {
	Rules []AccrualForecastRule
}

func (a *AccrualForecastValidator) Validate(item *AccrualForecast) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualForecastValidator) RequireValid(item *AccrualForecast) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualForecastValidator) ValidateAll(items []*AccrualForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualForecastValidator() *AccrualForecastValidator {
	return &AccrualForecastValidator{
		Rules: []AccrualForecastRule{
			&AccrualForecastRequiredCodeRule{Message: "accrual forecast needs this field"},
			&AccrualForecastAllowedCodeRule{Allowed: []string{}},
			&AccrualForecastRequiredLabelRule{Message: "accrual forecast needs an entry"},
		},
	}
}

// AccrualForecastStore keeps accrual forecasts by code.
type AccrualForecastStore interface {
	Find(code string) (*AccrualForecast, bool)
	Save(item *AccrualForecast)
	Remove(code string) bool
	List() []*AccrualForecast
}

// MemoryAccrualForecastStore keeps records in memory, in the order they were first saved.
type MemoryAccrualForecastStore struct {
	Items map[string]*AccrualForecast
	Order []string
}

var _ AccrualForecastStore = (*MemoryAccrualForecastStore)(nil)

func (m *MemoryAccrualForecastStore) Find(code string) (*AccrualForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualForecastStore) Save(item *AccrualForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualForecastStore) Remove(code string) bool {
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

func (m *MemoryAccrualForecastStore) List() []*AccrualForecast {
	out := []*AccrualForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualForecastStore() AccrualForecastStore {
	return &MemoryAccrualForecastStore{Items: map[string]*AccrualForecast{}, Order: []string{}}
}

// CachedAccrualForecastStore serves reads from a short-lived cache in front of another store.
type CachedAccrualForecastStore struct {
	Inner  AccrualForecastStore
	Cache  *cache.TTLCache[*AccrualForecast]
	Hits   int
	Misses int
}

var _ AccrualForecastStore = (*CachedAccrualForecastStore)(nil)

func (c *CachedAccrualForecastStore) Find(code string) (*AccrualForecast, bool) {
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

func (c *CachedAccrualForecastStore) Save(item *AccrualForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualForecastStore) List() []*AccrualForecast {
	return c.Inner.List()
}

func NewCachedAccrualForecastStore(inner AccrualForecastStore, ttl int, clockValue clock.Clock) AccrualForecastStore {
	return &CachedAccrualForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualForecast](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualForecastQuery selects accrual forecasts. Empty fields match all.
type AccrualForecastQuery struct {
	Label        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (a *AccrualForecastQuery) Matches(item *AccrualForecast) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Threshold < a.MinThreshold {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualForecastQuery) Apply(items []*AccrualForecast) []*AccrualForecast {
	matched := collections.Filter(items, func(candidate *AccrualForecast) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualForecasts(store AccrualForecastStore, query *AccrualForecastQuery) []*AccrualForecast {
	return query.Apply(store.List())
}

// AccrualForecastAdjuster is one step of the accrual forecast calculation.
type AccrualForecastAdjuster interface {
	Describe() string
	Adjust(item *AccrualForecast, value float64) float64
}

type RoundingAccrualForecastAdjuster struct {
	Step float64
}

var _ AccrualForecastAdjuster = (*RoundingAccrualForecastAdjuster)(nil)

func (r *RoundingAccrualForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualForecastAdjuster) Adjust(item *AccrualForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapAccrualForecastAdjuster struct {
	Cap float64
}

var _ AccrualForecastAdjuster = (*CapAccrualForecastAdjuster)(nil)

func (c *CapAccrualForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualForecastAdjuster) Adjust(item *AccrualForecast, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAccrualForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualForecastAdjuster = (*FlaggedAccrualForecastAdjuster)(nil)

func (f *FlaggedAccrualForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualForecastAdjuster) Adjust(item *AccrualForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AccrualForecastEngine runs the accrual forecast steps in order and keeps a trace of each.
type AccrualForecastEngine struct {
	Steps   []AccrualForecastAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualForecastEngine) Price(item *AccrualForecast) float64 {
	current := item.WeightedValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualForecastEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualForecastEngine) EvaluateAll(items []*AccrualForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAccrualForecastEngine(flagsValue *flags.Registry) *AccrualForecastEngine {
	return &AccrualForecastEngine{
		Steps: []AccrualForecastAdjuster{
			&RoundingAccrualForecastAdjuster{Step: 5.0},
			&CapAccrualForecastAdjuster{Cap: 45209.0},
			&FlaggedAccrualForecastAdjuster{Flags: flagsValue, Flag: "accrual-forecast-weighted", Percent: -1.4},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 18215.3,
	}
}

// AccrualForecastReport totals of accrual forecasts by label.
type AccrualForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualForecastReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualForecastReport(title string, items []*AccrualForecast, clockValue clock.Clock) *AccrualForecastReport {
	groups := collections.GroupBy(items, func(entry *AccrualForecast) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualForecast) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualForecastReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualForecastDesk moves accrual forecasts through their life cycle and keeps a journal of what it did.
type AccrualForecastDesk struct {
	Store     AccrualForecastStore
	Validator *AccrualForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualForecastEngine
}

func (a *AccrualForecastDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualForecastDesk) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual forecast %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualForecastStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AccrualForecastDesk) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual forecast %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualForecastStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AccrualForecastDesk) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual forecast %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualForecastDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAccrualForecastDesk(store AccrualForecastStore, clockValue clock.Clock, flagsValue *flags.Registry) *AccrualForecastDesk {
	return &AccrualForecastDesk{
		Store:     store,
		Validator: DefaultAccrualForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualForecastEngine(flagsValue),
	}
}

// NormalizeAccrualForecastCode puts a accrual forecast code in its canonical AF- form.
func NormalizeAccrualForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AF-") {
		return clean
	}
	return fmt.Sprintf("AF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyAccrualForecast names the band a accrual forecast score falls in.
func ClassifyAccrualForecast(score float64) string {
	if score < 50.9 {
		return "minimal"
	}
	if score < 84.7 {
		return "high"
	}
	return "critical"
}

// ProbeAccrualForecast runs the default retry policy against a probe that succeeds late.
func ProbeAccrualForecast() int {
	policy := retry.DefaultPolicy("accrual-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
