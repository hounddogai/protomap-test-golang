package group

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

// LenientDemandSummaryStatus where a lenient demand summary is in its life cycle.
type LenientDemandSummaryStatus string

const (
	LenientDemandSummaryStatusNew     LenientDemandSummaryStatus = "new"
	LenientDemandSummaryStatusQueued  LenientDemandSummaryStatus = "queued"
	LenientDemandSummaryStatusRunning LenientDemandSummaryStatus = "running"
	LenientDemandSummaryStatusDone    LenientDemandSummaryStatus = "done"
	LenientDemandSummaryStatusFailed  LenientDemandSummaryStatus = "failed"
)

// LenientDemandSummary is a lenient demand summary as the demand team keeps it.
type LenientDemandSummary struct {
	Code     string
	Title    string
	Archived bool
	Country  string
	Reviewer string
	Amount   float64
	Status   LenientDemandSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientDemandSummary) IsTerminal() bool {
	switch l.Status {
	case LenientDemandSummaryStatusFailed:
		return true
	}
	return false
}

func (l *LenientDemandSummary) CanMoveTo(next LenientDemandSummaryStatus) bool {
	switch l.Status {
	case LenientDemandSummaryStatusNew:
		return next == LenientDemandSummaryStatusQueued || next == LenientDemandSummaryStatusRunning
	case LenientDemandSummaryStatusQueued:
		switch next {
		case LenientDemandSummaryStatusRunning, LenientDemandSummaryStatusDone:
			return true
		}
		return false
	case LenientDemandSummaryStatusRunning:
		switch next {
		case LenientDemandSummaryStatusDone, LenientDemandSummaryStatusFailed:
			return true
		}
		return false
	case LenientDemandSummaryStatusDone:
		return next == LenientDemandSummaryStatusFailed
	}
	return false
}

func (l *LenientDemandSummary) MoveTo(next LenientDemandSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient demand summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientDemandSummary) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LenientDemandSummary) MeasuredValue() float64 {
	return l.Amount
}

func (l *LenientDemandSummary) Copy() *LenientDemandSummary {
	return &LenientDemandSummary{
		Code:     l.Code,
		Title:    l.Title,
		Archived: l.Archived,
		Country:  l.Country,
		Reviewer: l.Reviewer,
		Amount:   l.Amount,
		Status:   l.Status,
	}
}

func (l *LenientDemandSummary) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLenientDemandSummary starts a lenient demand summary in status new.
func NewLenientDemandSummary(code string, title string) *LenientDemandSummary {
	return &LenientDemandSummary{
		Code:     code,
		Title:    title,
		Archived: false,
		Country:  "",
		Reviewer: "",
		Amount:   0.0,
		Status:   LenientDemandSummaryStatusNew,
	}
}

// LenientDemandSummaryRule is a rule a lenient demand summary must pass. Check returns its problems, or none.
type LenientDemandSummaryRule interface {
	Check(item *LenientDemandSummary) []string
}

type LenientDemandSummaryRequiredCountryRule struct {
	Message string
}

var _ LenientDemandSummaryRule = (*LenientDemandSummaryRequiredCountryRule)(nil)

func (l *LenientDemandSummaryRequiredCountryRule) Check(item *LenientDemandSummary) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientDemandSummaryRequiredCodeRule struct {
	Message string
}

var _ LenientDemandSummaryRule = (*LenientDemandSummaryRequiredCodeRule)(nil)

func (l *LenientDemandSummaryRequiredCodeRule) Check(item *LenientDemandSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientDemandSummaryCodePrefixRule struct {
	Prefix string
}

var _ LenientDemandSummaryRule = (*LenientDemandSummaryCodePrefixRule)(nil)

func (l *LenientDemandSummaryCodePrefixRule) Check(item *LenientDemandSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientDemandSummaryCodeLengthRule struct {
	MaxLength int
}

var _ LenientDemandSummaryRule = (*LenientDemandSummaryCodeLengthRule)(nil)

func (l *LenientDemandSummaryCodeLengthRule) Check(item *LenientDemandSummary) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientDemandSummaryCountryLengthRule struct {
	MaxLength int
}

var _ LenientDemandSummaryRule = (*LenientDemandSummaryCountryLengthRule)(nil)

func (l *LenientDemandSummaryCountryLengthRule) Check(item *LenientDemandSummary) []string {
	size := len(item.Country)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientDemandSummaryTitleLengthRule struct {
	MaxLength int
}

var _ LenientDemandSummaryRule = (*LenientDemandSummaryTitleLengthRule)(nil)

func (l *LenientDemandSummaryTitleLengthRule) Check(item *LenientDemandSummary) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LenientDemandSummaryValidator runs every rule of a lenient demand summary.
type LenientDemandSummaryValidator struct {
	Rules []LenientDemandSummaryRule
}

func (l *LenientDemandSummaryValidator) Validate(item *LenientDemandSummary) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientDemandSummaryValidator) RequireValid(item *LenientDemandSummary) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientDemandSummaryValidator) ValidateAll(items []*LenientDemandSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientDemandSummaryValidator() *LenientDemandSummaryValidator {
	return &LenientDemandSummaryValidator{
		Rules: []LenientDemandSummaryRule{
			&LenientDemandSummaryRequiredCountryRule{Message: "lenient demand summary needs an entry"},
			&LenientDemandSummaryRequiredCodeRule{Message: "lenient demand summary needs this field"},
			&LenientDemandSummaryCodePrefixRule{Prefix: "OPS"},
			&LenientDemandSummaryCodeLengthRule{MaxLength: 120},
			&LenientDemandSummaryCountryLengthRule{MaxLength: 64},
			&LenientDemandSummaryTitleLengthRule{MaxLength: 120},
		},
	}
}

// LenientDemandSummaryStore keeps lenient demand summaries by code.
type LenientDemandSummaryStore interface {
	Find(code string) (*LenientDemandSummary, bool)
	Save(item *LenientDemandSummary)
	Remove(code string) bool
	List() []*LenientDemandSummary
}

// MemoryLenientDemandSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLenientDemandSummaryStore struct {
	Items map[string]*LenientDemandSummary
	Order []string
}

var _ LenientDemandSummaryStore = (*MemoryLenientDemandSummaryStore)(nil)

func (m *MemoryLenientDemandSummaryStore) Find(code string) (*LenientDemandSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientDemandSummaryStore) Save(item *LenientDemandSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientDemandSummaryStore) Remove(code string) bool {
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

func (m *MemoryLenientDemandSummaryStore) List() []*LenientDemandSummary {
	out := []*LenientDemandSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientDemandSummaryStore() LenientDemandSummaryStore {
	return &MemoryLenientDemandSummaryStore{Items: map[string]*LenientDemandSummary{}, Order: []string{}}
}

// CachedLenientDemandSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLenientDemandSummaryStore struct {
	Inner  LenientDemandSummaryStore
	Cache  *cache.TTLCache[*LenientDemandSummary]
	Hits   int
	Misses int
}

var _ LenientDemandSummaryStore = (*CachedLenientDemandSummaryStore)(nil)

func (c *CachedLenientDemandSummaryStore) Find(code string) (*LenientDemandSummary, bool) {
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

func (c *CachedLenientDemandSummaryStore) Save(item *LenientDemandSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientDemandSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientDemandSummaryStore) List() []*LenientDemandSummary {
	return c.Inner.List()
}

func NewCachedLenientDemandSummaryStore(inner LenientDemandSummaryStore, ttl int, clockValue clock.Clock) LenientDemandSummaryStore {
	return &CachedLenientDemandSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientDemandSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientDemandSummaryQuery selects lenient demand summaries. Empty fields match all.
type LenientDemandSummaryQuery struct {
	Country   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (l *LenientDemandSummaryQuery) Matches(item *LenientDemandSummary) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Amount < l.MinAmount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientDemandSummaryQuery) Apply(items []*LenientDemandSummary) []*LenientDemandSummary {
	matched := collections.Filter(items, func(candidate *LenientDemandSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientDemandSummaries(store LenientDemandSummaryStore, query *LenientDemandSummaryQuery) []*LenientDemandSummary {
	return query.Apply(store.List())
}

// LenientDemandSummaryModifier is one step of the lenient demand summary calculation.
type LenientDemandSummaryModifier interface {
	Describe() string
	Adjust(item *LenientDemandSummary, value float64) float64
}

type RoundingLenientDemandSummaryAdjuster struct {
	Step float64
}

var _ LenientDemandSummaryModifier = (*RoundingLenientDemandSummaryAdjuster)(nil)

func (r *RoundingLenientDemandSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientDemandSummaryAdjuster) Adjust(item *LenientDemandSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryLenientDemandSummaryAdjuster struct {
	Factors map[string]float64
}

var _ LenientDemandSummaryModifier = (*CountryLenientDemandSummaryAdjuster)(nil)

func (c *CountryLenientDemandSummaryAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLenientDemandSummaryAdjuster) Adjust(item *LenientDemandSummary, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLenientDemandSummaryAdjuster struct {
	Cap float64
}

var _ LenientDemandSummaryModifier = (*CapLenientDemandSummaryAdjuster)(nil)

func (c *CapLenientDemandSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientDemandSummaryAdjuster) Adjust(item *LenientDemandSummary, value float64) float64 {
	return min(value, c.Cap)
}

// LenientDemandSummaryEngine runs the lenient demand summary steps in order and keeps a trace of each.
type LenientDemandSummaryEngine struct {
	Steps   []LenientDemandSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientDemandSummaryEngine) Run(item *LenientDemandSummary) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientDemandSummaryEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientDemandSummaryEngine) EvaluateAll(items []*LenientDemandSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientDemandSummaryEngine() *LenientDemandSummaryEngine {
	return &LenientDemandSummaryEngine{
		Steps: []LenientDemandSummaryModifier{
			&RoundingLenientDemandSummaryAdjuster{Step: 0.25},
			&CountryLenientDemandSummaryAdjuster{
				Factors: map[string]float64{"north": 0.72, "east": 1.3, "central": 0.9},
			},
			&CapLenientDemandSummaryAdjuster{Cap: 44707.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 63851.5,
	}
}

// LenientDemandSummaryView how screens and exports show a lenient demand summary.
type LenientDemandSummaryView struct {
	Code         string
	Title        string
	ArchivedText string
	Country      string
	ReviewerText string
	AmountText   string
	StatusLabel  string
}

func ToLenientDemandSummaryView(item *LenientDemandSummary) *LenientDemandSummaryView {
	return &LenientDemandSummaryView{
		Code:         item.Code,
		Title:        item.Title,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Country:      item.Country,
		ReviewerText: text.Truncate(item.Reviewer, 40),
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientDemandSummaryViews(items []*LenientDemandSummary) []*LenientDemandSummaryView {
	views := []*LenientDemandSummaryView{}
	for _, item := range items {
		views = append(views, ToLenientDemandSummaryView(item))
	}
	return views
}

func SumLenientDemandSummaryView(view *LenientDemandSummaryView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// LenientDemandSummaryReport totals of lenient demand summaries by country.
type LenientDemandSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientDemandSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientDemandSummaryReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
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

func BuildLenientDemandSummaryReport(title string, items []*LenientDemandSummary, clockValue clock.Clock) *LenientDemandSummaryReport {
	groups := collections.GroupBy(items, func(entry *LenientDemandSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientDemandSummary) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientDemandSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientDemandSummaryWorkflow moves lenient demand summaries through their life cycle and keeps a journal of
// what it did.
type LenientDemandSummaryWorkflow struct {
	Store     LenientDemandSummaryStore
	Validator *LenientDemandSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientDemandSummaryEngine
}

func (l *LenientDemandSummaryWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientDemandSummaryWorkflow) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient demand summary %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientDemandSummaryStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LenientDemandSummaryWorkflow) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient demand summary %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientDemandSummaryStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LenientDemandSummaryWorkflow) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient demand summary %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientDemandSummaryWorkflow) Sweep(cutoff int) int {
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

func NewLenientDemandSummaryWorkflow(store LenientDemandSummaryStore, clockValue clock.Clock) *LenientDemandSummaryWorkflow {
	return &LenientDemandSummaryWorkflow{
		Store:     store,
		Validator: DefaultLenientDemandSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientDemandSummaryEngine(),
	}
}

// ProbeLenientDemandSummary runs the default retry policy against a probe that succeeds late.
func ProbeLenientDemandSummary() int {
	policy := retry.DefaultPolicy("lenient-demand-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyLenientDemandSummary names the band a lenient demand summary score falls in.
func ClassifyLenientDemandSummary(score float64) string {
	if score < 59.0 {
		return "ok"
	}
	if score < 77.8 {
		return "high"
	}
	if score < 82.0 {
		return "watch"
	}
	return "low"
}

func LenientDemandSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// LenientDemandSummaryBudgetFit counts how many amounts fit in a budget of 60336.0, in order.
func LenientDemandSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60336.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
