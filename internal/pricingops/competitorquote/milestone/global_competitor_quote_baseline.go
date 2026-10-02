package milestone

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

// GlobalCompetitorQuoteBaselineStatus where a global competitor quote baseline is in its life cycle.
type GlobalCompetitorQuoteBaselineStatus string

const (
	GlobalCompetitorQuoteBaselineStatusNew     GlobalCompetitorQuoteBaselineStatus = "new"
	GlobalCompetitorQuoteBaselineStatusQueued  GlobalCompetitorQuoteBaselineStatus = "queued"
	GlobalCompetitorQuoteBaselineStatusRunning GlobalCompetitorQuoteBaselineStatus = "running"
	GlobalCompetitorQuoteBaselineStatusDone    GlobalCompetitorQuoteBaselineStatus = "done"
	GlobalCompetitorQuoteBaselineStatusFailed  GlobalCompetitorQuoteBaselineStatus = "failed"
)

// GlobalCompetitorQuoteBaseline is one global competitor quote baseline, with what the planners need to act
// on it.
type GlobalCompetitorQuoteBaseline struct {
	Code    string
	Label   string
	Country string
	Rate    float64
	Notes   string
	Status  GlobalCompetitorQuoteBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCompetitorQuoteBaseline) IsTerminal() bool {
	switch g.Status {
	case GlobalCompetitorQuoteBaselineStatusFailed:
		return true
	}
	return false
}

func (g *GlobalCompetitorQuoteBaseline) CanMoveTo(next GlobalCompetitorQuoteBaselineStatus) bool {
	switch g.Status {
	case GlobalCompetitorQuoteBaselineStatusNew:
		switch next {
		case GlobalCompetitorQuoteBaselineStatusQueued, GlobalCompetitorQuoteBaselineStatusFailed:
			return true
		}
		return false
	case GlobalCompetitorQuoteBaselineStatusQueued:
		switch next {
		case GlobalCompetitorQuoteBaselineStatusDone:
			return true
		}
		return false
	case GlobalCompetitorQuoteBaselineStatusRunning:
		return next == GlobalCompetitorQuoteBaselineStatusDone
	case GlobalCompetitorQuoteBaselineStatusDone:
		return next == GlobalCompetitorQuoteBaselineStatusFailed
	}
	return false
}

func (g *GlobalCompetitorQuoteBaseline) MoveTo(next GlobalCompetitorQuoteBaselineStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global competitor quote baseline %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalCompetitorQuoteBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Label)
}

func (g *GlobalCompetitorQuoteBaseline) MeasuredValue() float64 {
	return g.Rate
}

func (g *GlobalCompetitorQuoteBaseline) Copy() *GlobalCompetitorQuoteBaseline {
	return &GlobalCompetitorQuoteBaseline{
		Code:    g.Code,
		Label:   g.Label,
		Country: g.Country,
		Rate:    g.Rate,
		Notes:   g.Notes,
		Status:  g.Status,
	}
}

func (g *GlobalCompetitorQuoteBaseline) GroupKey() string {
	return text.Normalize(g.Country)
}

// NewGlobalCompetitorQuoteBaseline starts a global competitor quote baseline in status new.
func NewGlobalCompetitorQuoteBaseline(code string, label string) *GlobalCompetitorQuoteBaseline {
	return &GlobalCompetitorQuoteBaseline{
		Code:    code,
		Label:   label,
		Country: "",
		Rate:    0.0,
		Notes:   "",
		Status:  GlobalCompetitorQuoteBaselineStatusNew,
	}
}

// GlobalCompetitorQuoteBaselineRule is a rule a global competitor quote baseline must pass. Check returns its
// problems, or none.
type GlobalCompetitorQuoteBaselineRule interface {
	Check(item *GlobalCompetitorQuoteBaseline) []string
}

type GlobalCompetitorQuoteBaselineAllowedNotesRule struct {
	Allowed []string
}

var _ GlobalCompetitorQuoteBaselineRule = (*GlobalCompetitorQuoteBaselineAllowedNotesRule)(nil)

func (g *GlobalCompetitorQuoteBaselineAllowedNotesRule) Check(item *GlobalCompetitorQuoteBaseline) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is inconsistent", item.Notes)}
	}
	return []string{}
}

type GlobalCompetitorQuoteBaselineRequiredCodeRule struct {
	Message string
}

var _ GlobalCompetitorQuoteBaselineRule = (*GlobalCompetitorQuoteBaselineRequiredCodeRule)(nil)

func (g *GlobalCompetitorQuoteBaselineRequiredCodeRule) Check(item *GlobalCompetitorQuoteBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCompetitorQuoteBaselineRequiredLabelRule struct {
	Message string
}

var _ GlobalCompetitorQuoteBaselineRule = (*GlobalCompetitorQuoteBaselineRequiredLabelRule)(nil)

func (g *GlobalCompetitorQuoteBaselineRequiredLabelRule) Check(item *GlobalCompetitorQuoteBaseline) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCompetitorQuoteBaselineCodePrefixRule struct {
	Prefix string
}

var _ GlobalCompetitorQuoteBaselineRule = (*GlobalCompetitorQuoteBaselineCodePrefixRule)(nil)

func (g *GlobalCompetitorQuoteBaselineCodePrefixRule) Check(item *GlobalCompetitorQuoteBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalCompetitorQuoteBaselineLabelLengthRule struct {
	MaxLength int
}

var _ GlobalCompetitorQuoteBaselineRule = (*GlobalCompetitorQuoteBaselineLabelLengthRule)(nil)

func (g *GlobalCompetitorQuoteBaselineLabelLengthRule) Check(item *GlobalCompetitorQuoteBaseline) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalCompetitorQuoteBaselineValidator runs every rule of a global competitor quote baseline.
type GlobalCompetitorQuoteBaselineValidator struct {
	Rules []GlobalCompetitorQuoteBaselineRule
}

func (g *GlobalCompetitorQuoteBaselineValidator) Validate(item *GlobalCompetitorQuoteBaseline) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalCompetitorQuoteBaselineValidator) RequireValid(item *GlobalCompetitorQuoteBaseline) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCompetitorQuoteBaselineValidator) ValidateAll(items []*GlobalCompetitorQuoteBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCompetitorQuoteBaselineValidator() *GlobalCompetitorQuoteBaselineValidator {
	return &GlobalCompetitorQuoteBaselineValidator{
		Rules: []GlobalCompetitorQuoteBaselineRule{
			&GlobalCompetitorQuoteBaselineAllowedNotesRule{Allowed: []string{}},
			&GlobalCompetitorQuoteBaselineRequiredCodeRule{
				Message: "global competitor quote baseline needs this field",
			},
			&GlobalCompetitorQuoteBaselineRequiredLabelRule{
				Message: "global competitor quote baseline needs this field",
			},
			&GlobalCompetitorQuoteBaselineCodePrefixRule{Prefix: "OPS"},
			&GlobalCompetitorQuoteBaselineLabelLengthRule{MaxLength: 255},
		},
	}
}

// GlobalCompetitorQuoteBaselineStore keeps global competitor quote baselines by code.
type GlobalCompetitorQuoteBaselineStore interface {
	Find(code string) (*GlobalCompetitorQuoteBaseline, bool)
	Save(item *GlobalCompetitorQuoteBaseline)
	Remove(code string) bool
	List() []*GlobalCompetitorQuoteBaseline
}

// MemoryGlobalCompetitorQuoteBaselineStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCompetitorQuoteBaselineStore struct {
	Items map[string]*GlobalCompetitorQuoteBaseline
	Order []string
}

var _ GlobalCompetitorQuoteBaselineStore = (*MemoryGlobalCompetitorQuoteBaselineStore)(nil)

func (m *MemoryGlobalCompetitorQuoteBaselineStore) Find(code string) (*GlobalCompetitorQuoteBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCompetitorQuoteBaselineStore) Save(item *GlobalCompetitorQuoteBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCompetitorQuoteBaselineStore) Remove(code string) bool {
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

func (m *MemoryGlobalCompetitorQuoteBaselineStore) List() []*GlobalCompetitorQuoteBaseline {
	out := []*GlobalCompetitorQuoteBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCompetitorQuoteBaselineStore() GlobalCompetitorQuoteBaselineStore {
	return &MemoryGlobalCompetitorQuoteBaselineStore{
		Items: map[string]*GlobalCompetitorQuoteBaseline{},
		Order: []string{},
	}
}

// CachedGlobalCompetitorQuoteBaselineStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCompetitorQuoteBaselineStore struct {
	Inner  GlobalCompetitorQuoteBaselineStore
	Cache  *cache.TTLCache[*GlobalCompetitorQuoteBaseline]
	Hits   int
	Misses int
}

var _ GlobalCompetitorQuoteBaselineStore = (*CachedGlobalCompetitorQuoteBaselineStore)(nil)

func (c *CachedGlobalCompetitorQuoteBaselineStore) Find(code string) (*GlobalCompetitorQuoteBaseline, bool) {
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

func (c *CachedGlobalCompetitorQuoteBaselineStore) Save(item *GlobalCompetitorQuoteBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCompetitorQuoteBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCompetitorQuoteBaselineStore) List() []*GlobalCompetitorQuoteBaseline {
	return c.Inner.List()
}

func NewCachedGlobalCompetitorQuoteBaselineStore(inner GlobalCompetitorQuoteBaselineStore, ttl int, clockValue clock.Clock) GlobalCompetitorQuoteBaselineStore {
	return &CachedGlobalCompetitorQuoteBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCompetitorQuoteBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCompetitorQuoteBaselineQuery selects global competitor quote baselines. Empty fields match all.
type GlobalCompetitorQuoteBaselineQuery struct {
	Country  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (g *GlobalCompetitorQuoteBaselineQuery) Matches(item *GlobalCompetitorQuoteBaseline) bool {
	if g.Country != "" && text.Normalize(item.Country) != text.Normalize(g.Country) {
		return false
	}
	if item.Rate < g.MinRate {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCompetitorQuoteBaselineQuery) Apply(items []*GlobalCompetitorQuoteBaseline) []*GlobalCompetitorQuoteBaseline {
	matched := collections.Filter(items, func(candidate *GlobalCompetitorQuoteBaseline) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCompetitorQuoteBaselines(store GlobalCompetitorQuoteBaselineStore, query *GlobalCompetitorQuoteBaselineQuery) []*GlobalCompetitorQuoteBaseline {
	return query.Apply(store.List())
}

// GlobalCompetitorQuoteBaselineAdjuster is one step of the global competitor quote baseline calculation.
type GlobalCompetitorQuoteBaselineAdjuster interface {
	Describe() string
	Adjust(item *GlobalCompetitorQuoteBaseline, value float64) float64
}

type MinimumGlobalCompetitorQuoteBaselineAdjuster struct {
	Minimum float64
}

var _ GlobalCompetitorQuoteBaselineAdjuster = (*MinimumGlobalCompetitorQuoteBaselineAdjuster)(nil)

func (m *MinimumGlobalCompetitorQuoteBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalCompetitorQuoteBaselineAdjuster) Adjust(item *GlobalCompetitorQuoteBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CountryGlobalCompetitorQuoteBaselineAdjuster struct {
	Factors map[string]float64
}

var _ GlobalCompetitorQuoteBaselineAdjuster = (*CountryGlobalCompetitorQuoteBaselineAdjuster)(nil)

func (c *CountryGlobalCompetitorQuoteBaselineAdjuster) Describe() string {
	return "by country"
}

func (c *CountryGlobalCompetitorQuoteBaselineAdjuster) Adjust(item *GlobalCompetitorQuoteBaseline, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedGlobalCompetitorQuoteBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalCompetitorQuoteBaselineAdjuster = (*FlaggedGlobalCompetitorQuoteBaselineAdjuster)(nil)

func (f *FlaggedGlobalCompetitorQuoteBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalCompetitorQuoteBaselineAdjuster) Adjust(item *GlobalCompetitorQuoteBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalCompetitorQuoteBaselineEngine runs the global competitor quote baseline steps in order and keeps a
// trace of each.
type GlobalCompetitorQuoteBaselineEngine struct {
	Steps   []GlobalCompetitorQuoteBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalCompetitorQuoteBaselineEngine) Run(item *GlobalCompetitorQuoteBaseline) float64 {
	current := item.MeasuredValue()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalCompetitorQuoteBaselineEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalCompetitorQuoteBaselineEngine) EvaluateAll(items []*GlobalCompetitorQuoteBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalCompetitorQuoteBaselineEngine(flagsValue *flags.Registry) *GlobalCompetitorQuoteBaselineEngine {
	return &GlobalCompetitorQuoteBaselineEngine{
		Steps: []GlobalCompetitorQuoteBaselineAdjuster{
			&MinimumGlobalCompetitorQuoteBaselineAdjuster{Minimum: 47.2},
			&CountryGlobalCompetitorQuoteBaselineAdjuster{
				Factors: map[string]float64{"central": 0.94, "west": 1.25, "east": 1.38},
			},
			&FlaggedGlobalCompetitorQuoteBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "global-competitor-quote-baseline-pending",
				Percent: -9.2,
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 16633.4,
	}
}

// GlobalCompetitorQuoteBaselineView how screens and exports show a global competitor quote baseline.
type GlobalCompetitorQuoteBaselineView struct {
	Code        string
	Label       string
	Country     string
	Rate        string
	Notes       string
	StatusLabel string
}

func ToGlobalCompetitorQuoteBaselineView(item *GlobalCompetitorQuoteBaseline) *GlobalCompetitorQuoteBaselineView {
	return &GlobalCompetitorQuoteBaselineView{
		Code:        item.Code,
		Label:       item.Label,
		Country:     item.Country,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCompetitorQuoteBaselineViews(items []*GlobalCompetitorQuoteBaseline) []*GlobalCompetitorQuoteBaselineView {
	views := []*GlobalCompetitorQuoteBaselineView{}
	for _, item := range items {
		views = append(views, ToGlobalCompetitorQuoteBaselineView(item))
	}
	return views
}

func SumGlobalCompetitorQuoteBaselineView(view *GlobalCompetitorQuoteBaselineView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedRate, nil
}

// GlobalCompetitorQuoteBaselineReport totals of global competitor quote baselines by country.
type GlobalCompetitorQuoteBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalCompetitorQuoteBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalCompetitorQuoteBaselineReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalCompetitorQuoteBaselineReport(title string, items []*GlobalCompetitorQuoteBaseline, clockValue clock.Clock) *GlobalCompetitorQuoteBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &GlobalCompetitorQuoteBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalCompetitorQuoteBaselineManager moves global competitor quote baselines through their life cycle and
// keeps a journal of what it did.
type GlobalCompetitorQuoteBaselineManager struct {
	Store     GlobalCompetitorQuoteBaselineStore
	Validator *GlobalCompetitorQuoteBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalCompetitorQuoteBaselineEngine
}

func (g *GlobalCompetitorQuoteBaselineManager) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalCompetitorQuoteBaselineManager) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global competitor quote baseline %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalCompetitorQuoteBaselineStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (g *GlobalCompetitorQuoteBaselineManager) Retire(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global competitor quote baseline %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalCompetitorQuoteBaselineStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (g *GlobalCompetitorQuoteBaselineManager) Estimate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global competitor quote baseline %v not found", code)
	}
	result := g.Engine.Run(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalCompetitorQuoteBaselineManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalCompetitorQuoteBaselineManager(store GlobalCompetitorQuoteBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalCompetitorQuoteBaselineManager {
	return &GlobalCompetitorQuoteBaselineManager{
		Store:     store,
		Validator: DefaultGlobalCompetitorQuoteBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalCompetitorQuoteBaselineEngine(flagsValue),
	}
}

// NormalizeGlobalCompetitorQuoteBaselineCode puts a global competitor quote baseline code in its canonical
// GCQB- form.
func NormalizeGlobalCompetitorQuoteBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GCQB-") {
		return clean
	}
	return fmt.Sprintf("GCQB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalCompetitorQuoteBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func GlobalCompetitorQuoteBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
