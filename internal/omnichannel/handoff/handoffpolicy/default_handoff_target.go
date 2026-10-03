package handoffpolicy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultHandoffTargetStatus where a default handoff target is in its life cycle.
type DefaultHandoffTargetStatus string

const (
	DefaultHandoffTargetStatusCreated   DefaultHandoffTargetStatus = "created"
	DefaultHandoffTargetStatusValidated DefaultHandoffTargetStatus = "validated"
	DefaultHandoffTargetStatusPublished DefaultHandoffTargetStatus = "published"
	DefaultHandoffTargetStatusRetired   DefaultHandoffTargetStatus = "retired"
)

// DefaultHandoffTarget is one default handoff target, with what the planners need to act on it.
type DefaultHandoffTarget struct {
	Code        string
	Title       string
	Maximum     float64
	Timezone    string
	StartsAt    int
	Description string
	Rate        float64
	Approved    bool
	Name        string
	Status      DefaultHandoffTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultHandoffTarget) IsTerminal() bool {
	switch d.Status {
	case DefaultHandoffTargetStatusRetired:
		return true
	}
	return false
}

func (d *DefaultHandoffTarget) CanMoveTo(next DefaultHandoffTargetStatus) bool {
	switch d.Status {
	case DefaultHandoffTargetStatusCreated:
		return next == DefaultHandoffTargetStatusValidated || next == DefaultHandoffTargetStatusPublished
	case DefaultHandoffTargetStatusValidated:
		switch next {
		case DefaultHandoffTargetStatusPublished:
			return true
		}
		return false
	case DefaultHandoffTargetStatusPublished:
		return next == DefaultHandoffTargetStatusRetired
	}
	return false
}

func (d *DefaultHandoffTarget) MoveTo(next DefaultHandoffTargetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default handoff target %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultHandoffTarget) Label() string {
	return fmt.Sprintf("%v %v", "default handoff target", d.Code)
}

func (d *DefaultHandoffTarget) WeightedVolume() float64 {
	return math.Round((float64(d.StartsAt)-d.Rate)*100) / 100
}

func (d *DefaultHandoffTarget) Copy() *DefaultHandoffTarget {
	return &DefaultHandoffTarget{
		Code:        d.Code,
		Title:       d.Title,
		Maximum:     d.Maximum,
		Timezone:    d.Timezone,
		StartsAt:    d.StartsAt,
		Description: d.Description,
		Rate:        d.Rate,
		Approved:    d.Approved,
		Name:        d.Name,
		Status:      d.Status,
	}
}

func (d *DefaultHandoffTarget) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultHandoffTarget starts a default handoff target in status created.
func NewDefaultHandoffTarget(code string, title string) *DefaultHandoffTarget {
	return &DefaultHandoffTarget{
		Code:        code,
		Title:       title,
		Maximum:     0.0,
		Timezone:    "",
		StartsAt:    0,
		Description: "",
		Rate:        0.0,
		Approved:    false,
		Name:        "",
		Status:      DefaultHandoffTargetStatusCreated,
	}
}

// DefaultHandoffTargetRule is a rule a default handoff target must pass. Check returns its problems, or none.
type DefaultHandoffTargetRule interface {
	Check(item *DefaultHandoffTarget) []string
}

type DefaultHandoffTargetCodeLengthRule struct {
	MaxLength int
}

var _ DefaultHandoffTargetRule = (*DefaultHandoffTargetCodeLengthRule)(nil)

func (d *DefaultHandoffTargetCodeLengthRule) Check(item *DefaultHandoffTarget) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultHandoffTargetRequiredDescriptionRule struct {
	Message string
}

var _ DefaultHandoffTargetRule = (*DefaultHandoffTargetRequiredDescriptionRule)(nil)

func (d *DefaultHandoffTargetRequiredDescriptionRule) Check(item *DefaultHandoffTarget) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultHandoffTargetStartsAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultHandoffTargetRule = (*DefaultHandoffTargetStartsAtRangeRule)(nil)

func (d *DefaultHandoffTargetStartsAtRangeRule) Check(item *DefaultHandoffTarget) []string {
	value := item.StartsAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultHandoffTargetValidator runs every rule of a default handoff target.
type DefaultHandoffTargetValidator struct {
	Rules []DefaultHandoffTargetRule
}

func (d *DefaultHandoffTargetValidator) Validate(item *DefaultHandoffTarget) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultHandoffTargetValidator) RequireValid(item *DefaultHandoffTarget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultHandoffTargetValidator) ValidateAll(items []*DefaultHandoffTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultHandoffTargetValidator() *DefaultHandoffTargetValidator {
	return &DefaultHandoffTargetValidator{
		Rules: []DefaultHandoffTargetRule{
			&DefaultHandoffTargetCodeLengthRule{MaxLength: 86400},
			&DefaultHandoffTargetRequiredDescriptionRule{Message: "default handoff target needs a value"},
			&DefaultHandoffTargetStartsAtRangeRule{Min: 64, Max: 86400},
		},
	}
}

// DefaultHandoffTargetStore keeps default handoff targets by code.
type DefaultHandoffTargetStore interface {
	Find(code string) (*DefaultHandoffTarget, bool)
	Save(item *DefaultHandoffTarget)
	Remove(code string) bool
	List() []*DefaultHandoffTarget
}

// MemoryDefaultHandoffTargetStore keeps records in memory, in the order they were first saved.
type MemoryDefaultHandoffTargetStore struct {
	Items map[string]*DefaultHandoffTarget
	Order []string
}

var _ DefaultHandoffTargetStore = (*MemoryDefaultHandoffTargetStore)(nil)

func (m *MemoryDefaultHandoffTargetStore) Find(code string) (*DefaultHandoffTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultHandoffTargetStore) Save(item *DefaultHandoffTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultHandoffTargetStore) Remove(code string) bool {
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

func (m *MemoryDefaultHandoffTargetStore) List() []*DefaultHandoffTarget {
	out := []*DefaultHandoffTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultHandoffTargetStore() DefaultHandoffTargetStore {
	return &MemoryDefaultHandoffTargetStore{Items: map[string]*DefaultHandoffTarget{}, Order: []string{}}
}

// CachedDefaultHandoffTargetStore serves reads from a short-lived cache in front of another store.
type CachedDefaultHandoffTargetStore struct {
	Inner  DefaultHandoffTargetStore
	Cache  *cache.TTLCache[*DefaultHandoffTarget]
	Hits   int
	Misses int
}

var _ DefaultHandoffTargetStore = (*CachedDefaultHandoffTargetStore)(nil)

func (c *CachedDefaultHandoffTargetStore) Find(code string) (*DefaultHandoffTarget, bool) {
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

func (c *CachedDefaultHandoffTargetStore) Save(item *DefaultHandoffTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultHandoffTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultHandoffTargetStore) List() []*DefaultHandoffTarget {
	return c.Inner.List()
}

func NewCachedDefaultHandoffTargetStore(inner DefaultHandoffTargetStore, ttl int, clockValue clock.Clock) DefaultHandoffTargetStore {
	return &CachedDefaultHandoffTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultHandoffTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultHandoffTargetQuery selects default handoff targets. Empty fields match all.
type DefaultHandoffTargetQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (d *DefaultHandoffTargetQuery) Matches(item *DefaultHandoffTarget) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Maximum < d.MinMaximum {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultHandoffTargetQuery) Apply(items []*DefaultHandoffTarget) []*DefaultHandoffTarget {
	matched := collections.Filter(items, func(candidate *DefaultHandoffTarget) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultHandoffTargets(store DefaultHandoffTargetStore, query *DefaultHandoffTargetQuery) []*DefaultHandoffTarget {
	return query.Apply(store.List())
}

// DefaultHandoffTargetStep is one step of the default handoff target calculation.
type DefaultHandoffTargetStep interface {
	Describe() string
	Adjust(item *DefaultHandoffTarget, value float64) float64
}

type RoundingDefaultHandoffTargetAdjuster struct {
	Step float64
}

var _ DefaultHandoffTargetStep = (*RoundingDefaultHandoffTargetAdjuster)(nil)

func (r *RoundingDefaultHandoffTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultHandoffTargetAdjuster) Adjust(item *DefaultHandoffTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDefaultHandoffTargetAdjuster struct {
	Percent float64
}

var _ DefaultHandoffTargetStep = (*PercentDefaultHandoffTargetAdjuster)(nil)

func (p *PercentDefaultHandoffTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultHandoffTargetAdjuster) Adjust(item *DefaultHandoffTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDefaultHandoffTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultHandoffTargetStep = (*TieredDefaultHandoffTargetAdjuster)(nil)

func (tdhta *TieredDefaultHandoffTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdhta.Bounds))
}

func (tdhta *TieredDefaultHandoffTargetAdjuster) Adjust(item *DefaultHandoffTarget, value float64) float64 {
	for index := range len(tdhta.Bounds) {
		if value <= tdhta.Bounds[index] && index < len(tdhta.Rates) {
			return value * tdhta.Rates[index]
		}
	}
	return value
}

type FlaggedDefaultHandoffTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultHandoffTargetStep = (*FlaggedDefaultHandoffTargetAdjuster)(nil)

func (f *FlaggedDefaultHandoffTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultHandoffTargetAdjuster) Adjust(item *DefaultHandoffTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumDefaultHandoffTargetAdjuster struct {
	Minimum float64
}

var _ DefaultHandoffTargetStep = (*MinimumDefaultHandoffTargetAdjuster)(nil)

func (m *MinimumDefaultHandoffTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultHandoffTargetAdjuster) Adjust(item *DefaultHandoffTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DefaultHandoffTargetEngine runs the default handoff target steps in order and keeps a trace of each.
type DefaultHandoffTargetEngine struct {
	Steps   []DefaultHandoffTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultHandoffTargetEngine) Run(item *DefaultHandoffTarget) float64 {
	current := item.WeightedVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultHandoffTargetEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultHandoffTargetEngine) EvaluateAll(items []*DefaultHandoffTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultHandoffTargetEngine(flagsValue *flags.Registry) *DefaultHandoffTargetEngine {
	return &DefaultHandoffTargetEngine{
		Steps: []DefaultHandoffTargetStep{
			&RoundingDefaultHandoffTargetAdjuster{Step: 1.0},
			&PercentDefaultHandoffTargetAdjuster{Percent: -15.8},
			&TieredDefaultHandoffTargetAdjuster{
				Bounds: []float64{2135.0, 4548.0, 5129.0},
				Rates:  []float64{1.08, 0.85, 0.8},
			},
			&FlaggedDefaultHandoffTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "default-handoff-target-legacy",
				Percent: 6.9,
			},
			&MinimumDefaultHandoffTargetAdjuster{Minimum: 34.3},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 30824.4,
	}
}

// DefaultHandoffTargetView how screens and exports show a default handoff target.
type DefaultHandoffTargetView struct {
	Code         string
	TitleText    string
	MaximumText  string
	Timezone     string
	StartsAtText string
	Description  string
	Rate         string
	Approved     string
	Name         string
	StatusLabel  string
}

func ToDefaultHandoffTargetView(item *DefaultHandoffTarget) *DefaultHandoffTargetView {
	return &DefaultHandoffTargetView{
		Code:         item.Code,
		TitleText:    item.Title,
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Timezone:     item.Timezone,
		StartsAtText: strconv.Itoa(item.StartsAt),
		Description:  item.Description,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		Name:         text.Truncate(item.Name, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultHandoffTargetViews(items []*DefaultHandoffTarget) []*DefaultHandoffTargetView {
	views := []*DefaultHandoffTargetView{}
	for _, item := range items {
		views = append(views, ToDefaultHandoffTargetView(item))
	}
	return views
}

func SumDefaultHandoffTargetView(view *DefaultHandoffTargetView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedMaximum + float64(parsedStartsAt) + parsedRate, nil
}

// DefaultHandoffTargetReport totals of default handoff targets by title.
type DefaultHandoffTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultHandoffTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultHandoffTargetReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultHandoffTargetReport(title string, items []*DefaultHandoffTarget, clockValue clock.Clock) *DefaultHandoffTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &DefaultHandoffTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultHandoffTargetService moves default handoff targets through their life cycle and keeps a journal of
// what it did.
type DefaultHandoffTargetService struct {
	Store     DefaultHandoffTargetStore
	Validator *DefaultHandoffTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultHandoffTargetEngine
}

func (d *DefaultHandoffTargetService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultHandoffTargetService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default handoff target %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultHandoffTargetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DefaultHandoffTargetService) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default handoff target %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultHandoffTargetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DefaultHandoffTargetService) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default handoff target %v not found", code)
	}
	result := d.Engine.Run(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultHandoffTargetService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultHandoffTargetService(store DefaultHandoffTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultHandoffTargetService {
	return &DefaultHandoffTargetService{
		Store:     store,
		Validator: DefaultDefaultHandoffTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultHandoffTargetEngine(flagsValue),
	}
}

func DefaultHandoffTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func DefaultHandoffTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// DefaultHandoffTargetBudgetFit counts how many amounts fit in a budget of 75729.0, in order.
func DefaultHandoffTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75729.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyDefaultHandoffTarget names the band a default handoff target score falls in.
func ClassifyDefaultHandoffTarget(score float64) string {
	if score < 80.5 {
		return "minimal"
	}
	if score < 87.0 {
		return "elevated"
	}
	return "medium"
}
