package baseline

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

// AdaptiveScorecardSummaryStatus where a adaptive scorecard summary is in its life cycle.
type AdaptiveScorecardSummaryStatus string

const (
	AdaptiveScorecardSummaryStatusDraft     AdaptiveScorecardSummaryStatus = "draft"
	AdaptiveScorecardSummaryStatusPending   AdaptiveScorecardSummaryStatus = "pending"
	AdaptiveScorecardSummaryStatusActive    AdaptiveScorecardSummaryStatus = "active"
	AdaptiveScorecardSummaryStatusSuspended AdaptiveScorecardSummaryStatus = "suspended"
	AdaptiveScorecardSummaryStatusClosed    AdaptiveScorecardSummaryStatus = "closed"
)

// AdaptiveScorecardSummary is a adaptive scorecard summary. Its code is unique within a tenant.
type AdaptiveScorecardSummary struct {
	Code        string
	Name        string
	CreatedAt   int
	Retries     int
	Attempts    int
	Description string
	Version     int
	Ratio       float64
	Category    string
	Status      AdaptiveScorecardSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveScorecardSummary) IsTerminal() bool {
	switch a.Status {
	case AdaptiveScorecardSummaryStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveScorecardSummary) CanMoveTo(next AdaptiveScorecardSummaryStatus) bool {
	switch a.Status {
	case AdaptiveScorecardSummaryStatusDraft:
		switch next {
		case AdaptiveScorecardSummaryStatusActive, AdaptiveScorecardSummaryStatusSuspended:
			return true
		}
		return false
	case AdaptiveScorecardSummaryStatusPending:
		return next == AdaptiveScorecardSummaryStatusSuspended
	case AdaptiveScorecardSummaryStatusActive:
		return next == AdaptiveScorecardSummaryStatusSuspended || next == AdaptiveScorecardSummaryStatusClosed
	case AdaptiveScorecardSummaryStatusSuspended:
		return next == AdaptiveScorecardSummaryStatusClosed
	}
	return false
}

func (a *AdaptiveScorecardSummary) MoveTo(next AdaptiveScorecardSummaryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive scorecard summary %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	a.Version += 1
	return nil
}

func (a *AdaptiveScorecardSummary) Label() string {
	return fmt.Sprintf("%v %v", "adaptive scorecard summary", a.Code)
}

func (a *AdaptiveScorecardSummary) WeightedVolume() float64 {
	return math.Round((float64(a.Retries)+float64(a.Version))*100) / 100
}

func (a *AdaptiveScorecardSummary) Copy() *AdaptiveScorecardSummary {
	return &AdaptiveScorecardSummary{
		Code:        a.Code,
		Name:        a.Name,
		CreatedAt:   a.CreatedAt,
		Retries:     a.Retries,
		Attempts:    a.Attempts,
		Description: a.Description,
		Version:     a.Version,
		Ratio:       a.Ratio,
		Category:    a.Category,
		Status:      a.Status,
	}
}

func (a *AdaptiveScorecardSummary) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAdaptiveScorecardSummary starts a adaptive scorecard summary in status draft.
func NewAdaptiveScorecardSummary(code string, name string) *AdaptiveScorecardSummary {
	return &AdaptiveScorecardSummary{
		Code:        code,
		Name:        name,
		CreatedAt:   0,
		Retries:     0,
		Attempts:    0,
		Description: "",
		Version:     0,
		Ratio:       0.0,
		Category:    "",
		Status:      AdaptiveScorecardSummaryStatusDraft,
	}
}

// AdaptiveScorecardSummaryRule is a rule a adaptive scorecard summary must pass. Check returns its problems,
// or none.
type AdaptiveScorecardSummaryRule interface {
	Check(item *AdaptiveScorecardSummary) []string
}

type AdaptiveScorecardSummaryRequiredCategoryRule struct {
	Message string
}

var _ AdaptiveScorecardSummaryRule = (*AdaptiveScorecardSummaryRequiredCategoryRule)(nil)

func (a *AdaptiveScorecardSummaryRequiredCategoryRule) Check(item *AdaptiveScorecardSummary) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveScorecardSummaryRequiredCodeRule struct {
	Message string
}

var _ AdaptiveScorecardSummaryRule = (*AdaptiveScorecardSummaryRequiredCodeRule)(nil)

func (a *AdaptiveScorecardSummaryRequiredCodeRule) Check(item *AdaptiveScorecardSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveScorecardSummaryAttemptsRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveScorecardSummaryRule = (*AdaptiveScorecardSummaryAttemptsRangeRule)(nil)

func (a *AdaptiveScorecardSummaryAttemptsRangeRule) Check(item *AdaptiveScorecardSummary) []string {
	value := item.Attempts
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveScorecardSummaryCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveScorecardSummaryRule = (*AdaptiveScorecardSummaryCodeLengthRule)(nil)

func (a *AdaptiveScorecardSummaryCodeLengthRule) Check(item *AdaptiveScorecardSummary) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveScorecardSummaryCategoryLengthRule struct {
	MaxLength int
}

var _ AdaptiveScorecardSummaryRule = (*AdaptiveScorecardSummaryCategoryLengthRule)(nil)

func (a *AdaptiveScorecardSummaryCategoryLengthRule) Check(item *AdaptiveScorecardSummary) []string {
	size := len(item.Category)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveScorecardSummaryValidator runs every rule of a adaptive scorecard summary.
type AdaptiveScorecardSummaryValidator struct {
	Rules []AdaptiveScorecardSummaryRule
}

func (a *AdaptiveScorecardSummaryValidator) Validate(item *AdaptiveScorecardSummary) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveScorecardSummaryValidator) RequireValid(item *AdaptiveScorecardSummary) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveScorecardSummaryValidator) ValidateAll(items []*AdaptiveScorecardSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveScorecardSummaryValidator() *AdaptiveScorecardSummaryValidator {
	return &AdaptiveScorecardSummaryValidator{
		Rules: []AdaptiveScorecardSummaryRule{
			&AdaptiveScorecardSummaryRequiredCategoryRule{
				Message: "adaptive scorecard summary needs this field",
			},
			&AdaptiveScorecardSummaryRequiredCodeRule{Message: "adaptive scorecard summary needs a value"},
			&AdaptiveScorecardSummaryAttemptsRangeRule{Min: 64, Max: 86400},
			&AdaptiveScorecardSummaryCodeLengthRule{MaxLength: 255},
			&AdaptiveScorecardSummaryCategoryLengthRule{MaxLength: 16},
		},
	}
}

// AdaptiveScorecardSummaryStore keeps adaptive scorecard summaries by code.
type AdaptiveScorecardSummaryStore interface {
	Find(code string) (*AdaptiveScorecardSummary, bool)
	Save(item *AdaptiveScorecardSummary)
	Remove(code string) bool
	List() []*AdaptiveScorecardSummary
}

// MemoryAdaptiveScorecardSummaryStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveScorecardSummaryStore struct {
	Items map[string]*AdaptiveScorecardSummary
	Order []string
}

var _ AdaptiveScorecardSummaryStore = (*MemoryAdaptiveScorecardSummaryStore)(nil)

func (m *MemoryAdaptiveScorecardSummaryStore) Find(code string) (*AdaptiveScorecardSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveScorecardSummaryStore) Save(item *AdaptiveScorecardSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveScorecardSummaryStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveScorecardSummaryStore) List() []*AdaptiveScorecardSummary {
	out := []*AdaptiveScorecardSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveScorecardSummaryStore() AdaptiveScorecardSummaryStore {
	return &MemoryAdaptiveScorecardSummaryStore{
		Items: map[string]*AdaptiveScorecardSummary{},
		Order: []string{},
	}
}

// CachedAdaptiveScorecardSummaryStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveScorecardSummaryStore struct {
	Inner  AdaptiveScorecardSummaryStore
	Cache  *cache.TTLCache[*AdaptiveScorecardSummary]
	Hits   int
	Misses int
}

var _ AdaptiveScorecardSummaryStore = (*CachedAdaptiveScorecardSummaryStore)(nil)

func (c *CachedAdaptiveScorecardSummaryStore) Find(code string) (*AdaptiveScorecardSummary, bool) {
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

func (c *CachedAdaptiveScorecardSummaryStore) Save(item *AdaptiveScorecardSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveScorecardSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveScorecardSummaryStore) List() []*AdaptiveScorecardSummary {
	return c.Inner.List()
}

func NewCachedAdaptiveScorecardSummaryStore(inner AdaptiveScorecardSummaryStore, ttl int, clockValue clock.Clock) AdaptiveScorecardSummaryStore {
	return &CachedAdaptiveScorecardSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveScorecardSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveScorecardSummaryQuery selects adaptive scorecard summaries. Empty fields match all.
type AdaptiveScorecardSummaryQuery struct {
	Category string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (a *AdaptiveScorecardSummaryQuery) Matches(item *AdaptiveScorecardSummary) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Ratio < a.MinRatio {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveScorecardSummaryQuery) Apply(items []*AdaptiveScorecardSummary) []*AdaptiveScorecardSummary {
	matched := collections.Filter(items, func(candidate *AdaptiveScorecardSummary) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveScorecardSummaries(store AdaptiveScorecardSummaryStore, query *AdaptiveScorecardSummaryQuery) []*AdaptiveScorecardSummary {
	return query.Apply(store.List())
}

// AdaptiveScorecardSummaryModifier is one step of the adaptive scorecard summary calculation.
type AdaptiveScorecardSummaryModifier interface {
	Describe() string
	Adjust(item *AdaptiveScorecardSummary, value float64) float64
}

type MinimumAdaptiveScorecardSummaryAdjuster struct {
	Minimum float64
}

var _ AdaptiveScorecardSummaryModifier = (*MinimumAdaptiveScorecardSummaryAdjuster)(nil)

func (m *MinimumAdaptiveScorecardSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveScorecardSummaryAdjuster) Adjust(item *AdaptiveScorecardSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingAdaptiveScorecardSummaryAdjuster struct {
	Step float64
}

var _ AdaptiveScorecardSummaryModifier = (*RoundingAdaptiveScorecardSummaryAdjuster)(nil)

func (r *RoundingAdaptiveScorecardSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveScorecardSummaryAdjuster) Adjust(item *AdaptiveScorecardSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentAdaptiveScorecardSummaryAdjuster struct {
	Percent float64
}

var _ AdaptiveScorecardSummaryModifier = (*PercentAdaptiveScorecardSummaryAdjuster)(nil)

func (p *PercentAdaptiveScorecardSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveScorecardSummaryAdjuster) Adjust(item *AdaptiveScorecardSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptiveScorecardSummaryEngine runs the adaptive scorecard summary steps in order and keeps a trace of
// each.
type AdaptiveScorecardSummaryEngine struct {
	Steps   []AdaptiveScorecardSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveScorecardSummaryEngine) Compute(item *AdaptiveScorecardSummary) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveScorecardSummaryEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveScorecardSummaryEngine) EvaluateAll(items []*AdaptiveScorecardSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAdaptiveScorecardSummaryEngine() *AdaptiveScorecardSummaryEngine {
	return &AdaptiveScorecardSummaryEngine{
		Steps: []AdaptiveScorecardSummaryModifier{
			&MinimumAdaptiveScorecardSummaryAdjuster{Minimum: 42.9},
			&RoundingAdaptiveScorecardSummaryAdjuster{Step: 5.0},
			&PercentAdaptiveScorecardSummaryAdjuster{Percent: -4.2},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 91823.2,
	}
}

// AdaptiveScorecardSummaryView how screens and exports show a adaptive scorecard summary.
type AdaptiveScorecardSummaryView struct {
	Code          string
	Name          string
	CreatedAtText string
	Retries       string
	Attempts      string
	Description   string
	VersionText   string
	Ratio         string
	CategoryText  string
	StatusLabel   string
}

func ToAdaptiveScorecardSummaryView(item *AdaptiveScorecardSummary) *AdaptiveScorecardSummaryView {
	return &AdaptiveScorecardSummaryView{
		Code:          text.Truncate(item.Code, 40),
		Name:          text.Truncate(item.Name, 40),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Retries:       strconv.Itoa(item.Retries),
		Attempts:      strconv.Itoa(item.Attempts),
		Description:   item.Description,
		VersionText:   strconv.Itoa(item.Version),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		CategoryText:  item.Category,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveScorecardSummaryViews(items []*AdaptiveScorecardSummary) []*AdaptiveScorecardSummaryView {
	views := []*AdaptiveScorecardSummaryView{}
	for _, item := range items {
		views = append(views, ToAdaptiveScorecardSummaryView(item))
	}
	return views
}

func SumAdaptiveScorecardSummaryView(view *AdaptiveScorecardSummaryView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedRetries) + float64(parsedAttempts), nil
}

// AdaptiveScorecardSummaryReport totals of adaptive scorecard summaries by category.
type AdaptiveScorecardSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveScorecardSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveScorecardSummaryReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"category", "count", "total", "share"})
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

func BuildAdaptiveScorecardSummaryReport(title string, items []*AdaptiveScorecardSummary, clockValue clock.Clock) *AdaptiveScorecardSummaryReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveScorecardSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveScorecardSummary) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveScorecardSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveScorecardSummaryWorkflow moves adaptive scorecard summaries through their life cycle and keeps a
// journal of what it did.
type AdaptiveScorecardSummaryWorkflow struct {
	Store     AdaptiveScorecardSummaryStore
	Validator *AdaptiveScorecardSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveScorecardSummaryEngine
}

func (a *AdaptiveScorecardSummaryWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveScorecardSummaryWorkflow) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive scorecard summary %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveScorecardSummaryStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AdaptiveScorecardSummaryWorkflow) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive scorecard summary %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveScorecardSummaryStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AdaptiveScorecardSummaryWorkflow) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive scorecard summary %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveScorecardSummaryWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewAdaptiveScorecardSummaryWorkflow(store AdaptiveScorecardSummaryStore, clockValue clock.Clock) *AdaptiveScorecardSummaryWorkflow {
	return &AdaptiveScorecardSummaryWorkflow{
		Store:     store,
		Validator: DefaultAdaptiveScorecardSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveScorecardSummaryEngine(),
	}
}

func AdaptiveScorecardSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeAdaptiveScorecardSummary runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveScorecardSummary() int {
	policy := retry.DefaultPolicy("adaptive-scorecard-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// AdaptiveScorecardSummaryBudgetFit counts how many amounts fit in a budget of 29799.0, in order.
func AdaptiveScorecardSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29799.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
