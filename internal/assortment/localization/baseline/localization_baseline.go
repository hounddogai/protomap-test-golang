// Package baseline holds the localization baseline records of assortment's localization work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationBaselineStatus where a localization baseline is in its life cycle.
type LocalizationBaselineStatus string

const (
	LocalizationBaselineStatusProposed  LocalizationBaselineStatus = "proposed"
	LocalizationBaselineStatusApproved  LocalizationBaselineStatus = "approved"
	LocalizationBaselineStatusRejected  LocalizationBaselineStatus = "rejected"
	LocalizationBaselineStatusWithdrawn LocalizationBaselineStatus = "withdrawn"
)

// LocalizationBaseline is the record of a localization baseline and its current status.
type LocalizationBaseline struct {
	Code         string
	Label        string
	Sequence     int
	GraceDays    int
	Archived     bool
	Priority     int
	Country      string
	ReorderPoint int
	Status       LocalizationBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationBaseline) IsTerminal() bool {
	switch l.Status {
	case LocalizationBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (l *LocalizationBaseline) CanMoveTo(next LocalizationBaselineStatus) bool {
	switch l.Status {
	case LocalizationBaselineStatusProposed:
		return next == LocalizationBaselineStatusWithdrawn
	case LocalizationBaselineStatusApproved:
		return next == LocalizationBaselineStatusRejected || next == LocalizationBaselineStatusWithdrawn
	case LocalizationBaselineStatusRejected:
		switch next {
		case LocalizationBaselineStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationBaseline) MoveTo(next LocalizationBaselineStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization baseline %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LocalizationBaseline) WeightedValue() float64 {
	return math.Round((float64(l.Sequence)-float64(l.ReorderPoint))*100) / 100
}

func (l *LocalizationBaseline) Copy() *LocalizationBaseline {
	return &LocalizationBaseline{
		Code:         l.Code,
		Label:        l.Label,
		Sequence:     l.Sequence,
		GraceDays:    l.GraceDays,
		Archived:     l.Archived,
		Priority:     l.Priority,
		Country:      l.Country,
		ReorderPoint: l.ReorderPoint,
		Status:       l.Status,
	}
}

func (l *LocalizationBaseline) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLocalizationBaseline starts a localization baseline in status proposed.
func NewLocalizationBaseline(code string, label string) *LocalizationBaseline {
	return &LocalizationBaseline{
		Code:         code,
		Label:        label,
		Sequence:     0,
		GraceDays:    0,
		Archived:     false,
		Priority:     0,
		Country:      "",
		ReorderPoint: 0,
		Status:       LocalizationBaselineStatusProposed,
	}
}

// LocalizationBaselineRule is a rule a localization baseline must pass. Check returns its problems, or none.
type LocalizationBaselineRule interface {
	Check(item *LocalizationBaseline) []string
}

type LocalizationBaselineArchivedGuardRule struct {
	Limit int
}

var _ LocalizationBaselineRule = (*LocalizationBaselineArchivedGuardRule)(nil)

func (l *LocalizationBaselineArchivedGuardRule) Check(item *LocalizationBaseline) []string {
	if item.Archived && item.Sequence > l.Limit {
		return []string{fmt.Sprintf("sequence %v exceeds %v while archived", item.Sequence, l.Limit)}
	}
	return []string{}
}

type LocalizationBaselineRequiredCountryRule struct {
	Message string
}

var _ LocalizationBaselineRule = (*LocalizationBaselineRequiredCountryRule)(nil)

func (l *LocalizationBaselineRequiredCountryRule) Check(item *LocalizationBaseline) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationBaselineSequenceRangeRule struct {
	Min int
	Max int
}

var _ LocalizationBaselineRule = (*LocalizationBaselineSequenceRangeRule)(nil)

func (l *LocalizationBaselineSequenceRangeRule) Check(item *LocalizationBaseline) []string {
	value := item.Sequence
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationBaselineLabelLengthRule struct {
	MaxLength int
}

var _ LocalizationBaselineRule = (*LocalizationBaselineLabelLengthRule)(nil)

func (l *LocalizationBaselineLabelLengthRule) Check(item *LocalizationBaseline) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationBaselineCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationBaselineRule = (*LocalizationBaselineCodeLengthRule)(nil)

func (l *LocalizationBaselineCodeLengthRule) Check(item *LocalizationBaseline) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationBaselineValidator runs every rule of a localization baseline.
type LocalizationBaselineValidator struct {
	Rules []LocalizationBaselineRule
}

func (l *LocalizationBaselineValidator) Validate(item *LocalizationBaseline) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationBaselineValidator) RequireValid(item *LocalizationBaseline) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationBaselineValidator) ValidateAll(items []*LocalizationBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationBaselineValidator() *LocalizationBaselineValidator {
	return &LocalizationBaselineValidator{
		Rules: []LocalizationBaselineRule{
			&LocalizationBaselineArchivedGuardRule{Limit: 64},
			&LocalizationBaselineRequiredCountryRule{Message: "localization baseline needs a value"},
			&LocalizationBaselineSequenceRangeRule{Min: 80, Max: 120},
			&LocalizationBaselineLabelLengthRule{MaxLength: 80},
			&LocalizationBaselineCodeLengthRule{MaxLength: 3600},
		},
	}
}

// LocalizationBaselineStore keeps localization baselines by code.
type LocalizationBaselineStore interface {
	Find(code string) (*LocalizationBaseline, bool)
	Save(item *LocalizationBaseline)
	Remove(code string) bool
	List() []*LocalizationBaseline
}

// MemoryLocalizationBaselineStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationBaselineStore struct {
	Items map[string]*LocalizationBaseline
	Order []string
}

var _ LocalizationBaselineStore = (*MemoryLocalizationBaselineStore)(nil)

func (m *MemoryLocalizationBaselineStore) Find(code string) (*LocalizationBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationBaselineStore) Save(item *LocalizationBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationBaselineStore) Remove(code string) bool {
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

func (m *MemoryLocalizationBaselineStore) List() []*LocalizationBaseline {
	out := []*LocalizationBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationBaselineStore() LocalizationBaselineStore {
	return &MemoryLocalizationBaselineStore{Items: map[string]*LocalizationBaseline{}, Order: []string{}}
}

// CachedLocalizationBaselineStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationBaselineStore struct {
	Inner  LocalizationBaselineStore
	Cache  *cache.TTLCache[*LocalizationBaseline]
	Hits   int
	Misses int
}

var _ LocalizationBaselineStore = (*CachedLocalizationBaselineStore)(nil)

func (c *CachedLocalizationBaselineStore) Find(code string) (*LocalizationBaseline, bool) {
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

func (c *CachedLocalizationBaselineStore) Save(item *LocalizationBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationBaselineStore) List() []*LocalizationBaseline {
	return c.Inner.List()
}

func NewCachedLocalizationBaselineStore(inner LocalizationBaselineStore, ttl int, clockValue clock.Clock) LocalizationBaselineStore {
	return &CachedLocalizationBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationBaselineQuery selects localization baselines. Empty fields match all.
type LocalizationBaselineQuery struct {
	Country     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (l *LocalizationBaselineQuery) Matches(item *LocalizationBaseline) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Priority < l.MinPriority {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationBaselineQuery) Apply(items []*LocalizationBaseline) []*LocalizationBaseline {
	matched := collections.Filter(items, func(candidate *LocalizationBaseline) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationBaselines(store LocalizationBaselineStore, query *LocalizationBaselineQuery) []*LocalizationBaseline {
	return query.Apply(store.List())
}

// LocalizationBaselineFactor is one step of the localization baseline calculation.
type LocalizationBaselineFactor interface {
	Describe() string
	Adjust(item *LocalizationBaseline, value float64) float64
}

type PercentLocalizationBaselineAdjuster struct {
	Percent float64
}

var _ LocalizationBaselineFactor = (*PercentLocalizationBaselineAdjuster)(nil)

func (p *PercentLocalizationBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationBaselineAdjuster) Adjust(item *LocalizationBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CountryLocalizationBaselineAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationBaselineFactor = (*CountryLocalizationBaselineAdjuster)(nil)

func (c *CountryLocalizationBaselineAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLocalizationBaselineAdjuster) Adjust(item *LocalizationBaseline, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedLocalizationBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationBaselineFactor = (*FlaggedLocalizationBaselineAdjuster)(nil)

func (f *FlaggedLocalizationBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationBaselineAdjuster) Adjust(item *LocalizationBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LocalizationBaselineReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationBaselineFactor = (*LocalizationBaselineReorderPointOffsetAdjuster)(nil)

func (l *LocalizationBaselineReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", l.Weight)
}

func (l *LocalizationBaselineReorderPointOffsetAdjuster) Adjust(item *LocalizationBaseline, value float64) float64 {
	return value + float64(item.ReorderPoint)*l.Weight
}

// LocalizationBaselineEngine runs the localization baseline steps in order and keeps a trace of each.
type LocalizationBaselineEngine struct {
	Steps   []LocalizationBaselineFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationBaselineEngine) Evaluate(item *LocalizationBaseline) float64 {
	current := item.WeightedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationBaselineEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationBaselineEngine) EvaluateAll(items []*LocalizationBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLocalizationBaselineEngine(flagsValue *flags.Registry) *LocalizationBaselineEngine {
	return &LocalizationBaselineEngine{
		Steps: []LocalizationBaselineFactor{
			&PercentLocalizationBaselineAdjuster{Percent: 1.2},
			&CountryLocalizationBaselineAdjuster{Factors: map[string]float64{"north": 1.18}},
			&FlaggedLocalizationBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-baseline-primary",
				Percent: -3.4,
			},
			&LocalizationBaselineReorderPointOffsetAdjuster{Weight: 1.28},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 91891.9,
	}
}

// LocalizationBaselineView how screens and exports show a localization baseline.
type LocalizationBaselineView struct {
	Code         string
	LabelText    string
	SequenceText string
	GraceDays    string
	Archived     string
	Priority     string
	Country      string
	ReorderPoint string
	StatusLabel  string
}

func ToLocalizationBaselineView(item *LocalizationBaseline) *LocalizationBaselineView {
	return &LocalizationBaselineView{
		Code:         item.Code,
		LabelText:    item.Label,
		SequenceText: strconv.Itoa(item.Sequence),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Archived:     fmt.Sprintf("%v", item.Archived),
		Priority:     strconv.Itoa(item.Priority),
		Country:      item.Country,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationBaselineViews(items []*LocalizationBaseline) []*LocalizationBaselineView {
	views := []*LocalizationBaselineView{}
	for _, item := range items {
		views = append(views, ToLocalizationBaselineView(item))
	}
	return views
}

func SumLocalizationBaselineView(view *LocalizationBaselineView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedSequence) + float64(parsedGraceDays) + float64(parsedPriority), nil
}

// LocalizationBaselineReport totals of localization baselines by country.
type LocalizationBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationBaselineReport) Render() string {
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

func BuildLocalizationBaselineReport(title string, items []*LocalizationBaseline, clockValue clock.Clock) *LocalizationBaselineReport {
	groups := collections.GroupBy(items, func(entry *LocalizationBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LocalizationBaseline) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LocalizationBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LocalizationBaselineManager moves localization baselines through their life cycle and keeps a journal of
// what it did.
type LocalizationBaselineManager struct {
	Store     LocalizationBaselineStore
	Validator *LocalizationBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationBaselineEngine
}

func (l *LocalizationBaselineManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationBaselineManager) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization baseline %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationBaselineStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LocalizationBaselineManager) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization baseline %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationBaselineStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LocalizationBaselineManager) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization baseline %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationBaselineManager) Audit(cutoff int) int {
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

func NewLocalizationBaselineManager(store LocalizationBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *LocalizationBaselineManager {
	return &LocalizationBaselineManager{
		Store:     store,
		Validator: DefaultLocalizationBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationBaselineEngine(flagsValue),
	}
}

func LocalizationBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func LocalizationBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeLocalizationBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyLocalizationBaseline names the band a localization baseline score falls in.
func ClassifyLocalizationBaseline(score float64) string {
	if score < 20.1 {
		return "critical"
	}
	if score < 89.1 {
		return "low"
	}
	return "medium"
}
