package draft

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

// PendingJournalMetricStatus where a pending journal metric is in its life cycle.
type PendingJournalMetricStatus string

const (
	PendingJournalMetricStatusNew     PendingJournalMetricStatus = "new"
	PendingJournalMetricStatusQueued  PendingJournalMetricStatus = "queued"
	PendingJournalMetricStatusRunning PendingJournalMetricStatus = "running"
	PendingJournalMetricStatusDone    PendingJournalMetricStatus = "done"
	PendingJournalMetricStatusFailed  PendingJournalMetricStatus = "failed"
)

// PendingJournalMetric is a pending journal metric as the journal team keeps it.
type PendingJournalMetric struct {
	Code       string
	Title      string
	Tags       []string
	MarginRate float64
	Archived   bool
	PackSize   int
	Threshold  float64
	Pinned     bool
	Notes      string
	Rate       float64
	ListPrice  float64
	Status     PendingJournalMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingJournalMetric) IsTerminal() bool {
	switch p.Status {
	case PendingJournalMetricStatusFailed:
		return true
	}
	return false
}

func (p *PendingJournalMetric) CanMoveTo(next PendingJournalMetricStatus) bool {
	switch p.Status {
	case PendingJournalMetricStatusNew:
		return next == PendingJournalMetricStatusRunning || next == PendingJournalMetricStatusFailed
	case PendingJournalMetricStatusQueued:
		return next == PendingJournalMetricStatusFailed
	case PendingJournalMetricStatusRunning:
		switch next {
		case PendingJournalMetricStatusDone, PendingJournalMetricStatusFailed:
			return true
		}
		return false
	case PendingJournalMetricStatusDone:
		switch next {
		case PendingJournalMetricStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingJournalMetric) MoveTo(next PendingJournalMetricStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending journal metric %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingJournalMetric) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PendingJournalMetric) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PendingJournalMetric) EffectiveValue() float64 {
	return math.Round(p.Threshold*p.MarginRate*100) / 100
}

func (p *PendingJournalMetric) Copy() *PendingJournalMetric {
	return &PendingJournalMetric{
		Code:       p.Code,
		Title:      p.Title,
		Tags:       p.Tags,
		MarginRate: p.MarginRate,
		Archived:   p.Archived,
		PackSize:   p.PackSize,
		Threshold:  p.Threshold,
		Pinned:     p.Pinned,
		Notes:      p.Notes,
		Rate:       p.Rate,
		ListPrice:  p.ListPrice,
		Status:     p.Status,
	}
}

func (p *PendingJournalMetric) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingJournalMetric starts a pending journal metric in status new.
func NewPendingJournalMetric(code string, title string) *PendingJournalMetric {
	return &PendingJournalMetric{
		Code:       code,
		Title:      title,
		Tags:       []string{},
		MarginRate: 0.0,
		Archived:   false,
		PackSize:   0,
		Threshold:  0.0,
		Pinned:     false,
		Notes:      "",
		Rate:       0.0,
		ListPrice:  0.0,
		Status:     PendingJournalMetricStatusNew,
	}
}

// PendingJournalMetricRule is a rule a pending journal metric must pass. Check returns its problems, or none.
type PendingJournalMetricRule interface {
	Check(item *PendingJournalMetric) []string
}

type PendingJournalMetricCodeLengthRule struct {
	MaxLength int
}

var _ PendingJournalMetricRule = (*PendingJournalMetricCodeLengthRule)(nil)

func (p *PendingJournalMetricCodeLengthRule) Check(item *PendingJournalMetric) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingJournalMetricThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ PendingJournalMetricRule = (*PendingJournalMetricThresholdRangeRule)(nil)

func (p *PendingJournalMetricThresholdRangeRule) Check(item *PendingJournalMetric) []string {
	value := item.Threshold
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingJournalMetricAllowedNotesRule struct {
	Allowed []string
}

var _ PendingJournalMetricRule = (*PendingJournalMetricAllowedNotesRule)(nil)

func (p *PendingJournalMetricAllowedNotesRule) Check(item *PendingJournalMetric) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is inconsistent", item.Notes)}
	}
	return []string{}
}

// PendingJournalMetricValidator runs every rule of a pending journal metric.
type PendingJournalMetricValidator struct {
	Rules []PendingJournalMetricRule
}

func (p *PendingJournalMetricValidator) Validate(item *PendingJournalMetric) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PendingJournalMetricValidator) RequireValid(item *PendingJournalMetric) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingJournalMetricValidator) ValidateAll(items []*PendingJournalMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingJournalMetricValidator() *PendingJournalMetricValidator {
	return &PendingJournalMetricValidator{
		Rules: []PendingJournalMetricRule{
			&PendingJournalMetricCodeLengthRule{MaxLength: 86400},
			&PendingJournalMetricThresholdRangeRule{Min: 4.6, Max: 4829.9},
			&PendingJournalMetricAllowedNotesRule{Allowed: []string{"primary"}},
		},
	}
}

// PendingJournalMetricStore keeps pending journal metrics by code.
type PendingJournalMetricStore interface {
	Find(code string) (*PendingJournalMetric, bool)
	Save(item *PendingJournalMetric)
	Remove(code string) bool
	List() []*PendingJournalMetric
}

// MemoryPendingJournalMetricStore keeps records in memory, in the order they were first saved.
type MemoryPendingJournalMetricStore struct {
	Items map[string]*PendingJournalMetric
	Order []string
}

var _ PendingJournalMetricStore = (*MemoryPendingJournalMetricStore)(nil)

func (m *MemoryPendingJournalMetricStore) Find(code string) (*PendingJournalMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingJournalMetricStore) Save(item *PendingJournalMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingJournalMetricStore) Remove(code string) bool {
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

func (m *MemoryPendingJournalMetricStore) List() []*PendingJournalMetric {
	out := []*PendingJournalMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingJournalMetricStore() PendingJournalMetricStore {
	return &MemoryPendingJournalMetricStore{Items: map[string]*PendingJournalMetric{}, Order: []string{}}
}

// CachedPendingJournalMetricStore serves reads from a short-lived cache in front of another store.
type CachedPendingJournalMetricStore struct {
	Inner  PendingJournalMetricStore
	Cache  *cache.TTLCache[*PendingJournalMetric]
	Hits   int
	Misses int
}

var _ PendingJournalMetricStore = (*CachedPendingJournalMetricStore)(nil)

func (c *CachedPendingJournalMetricStore) Find(code string) (*PendingJournalMetric, bool) {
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

func (c *CachedPendingJournalMetricStore) Save(item *PendingJournalMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingJournalMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingJournalMetricStore) List() []*PendingJournalMetric {
	return c.Inner.List()
}

func NewCachedPendingJournalMetricStore(inner PendingJournalMetricStore, ttl int, clockValue clock.Clock) PendingJournalMetricStore {
	return &CachedPendingJournalMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingJournalMetric](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingJournalMetricQuery selects pending journal metrics. Empty fields match all.
type PendingJournalMetricQuery struct {
	Title         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PendingJournalMetricQuery) Matches(item *PendingJournalMetric) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingJournalMetricQuery) Apply(items []*PendingJournalMetric) []*PendingJournalMetric {
	matched := collections.Filter(items, func(candidate *PendingJournalMetric) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingJournalMetrics(store PendingJournalMetricStore, query *PendingJournalMetricQuery) []*PendingJournalMetric {
	return query.Apply(store.List())
}

// PendingJournalMetricStep is one step of the pending journal metric calculation.
type PendingJournalMetricStep interface {
	Describe() string
	Adjust(item *PendingJournalMetric, value float64) float64
}

type TieredPendingJournalMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingJournalMetricStep = (*TieredPendingJournalMetricAdjuster)(nil)

func (tpjma *TieredPendingJournalMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpjma.Bounds))
}

func (tpjma *TieredPendingJournalMetricAdjuster) Adjust(item *PendingJournalMetric, value float64) float64 {
	for index := range len(tpjma.Bounds) {
		if value <= tpjma.Bounds[index] && index < len(tpjma.Rates) {
			return value * tpjma.Rates[index]
		}
	}
	return value
}

type FlaggedPendingJournalMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingJournalMetricStep = (*FlaggedPendingJournalMetricAdjuster)(nil)

func (f *FlaggedPendingJournalMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingJournalMetricAdjuster) Adjust(item *PendingJournalMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitlePendingJournalMetricAdjuster struct {
	Factors map[string]float64
}

var _ PendingJournalMetricStep = (*TitlePendingJournalMetricAdjuster)(nil)

func (tpjma *TitlePendingJournalMetricAdjuster) Describe() string {
	return "by title"
}

func (tpjma *TitlePendingJournalMetricAdjuster) Adjust(item *PendingJournalMetric, value float64) float64 {
	factor, ok := tpjma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PendingJournalMetricEngine runs the pending journal metric steps in order and keeps a trace of each.
type PendingJournalMetricEngine struct {
	Steps   []PendingJournalMetricStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingJournalMetricEngine) Compute(item *PendingJournalMetric) float64 {
	current := item.EffectiveValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PendingJournalMetricEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingJournalMetricEngine) EvaluateAll(items []*PendingJournalMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingJournalMetricEngine(flagsValue *flags.Registry) *PendingJournalMetricEngine {
	return &PendingJournalMetricEngine{
		Steps: []PendingJournalMetricStep{
			&TieredPendingJournalMetricAdjuster{
				Bounds: []float64{555.0, 3640.0, 6603.0, 8780.0},
				Rates:  []float64{0.88, 0.8, 1.09, 1.04},
			},
			&FlaggedPendingJournalMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-journal-metric-adaptive",
				Percent: -7.2,
			},
			&TitlePendingJournalMetricAdjuster{Factors: map[string]float64{"central": 0.79}},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 70022.7,
	}
}

// PendingJournalMetricView how screens and exports show a pending journal metric.
type PendingJournalMetricView struct {
	Code         string
	TitleText    string
	MarginRate   string
	Archived     string
	PackSizeText string
	Threshold    string
	Pinned       string
	Notes        string
	RateText     string
	ListPrice    string
	StatusLabel  string
}

func ToPendingJournalMetricView(item *PendingJournalMetric) *PendingJournalMetricView {
	return &PendingJournalMetricView{
		Code:         item.Code,
		TitleText:    item.Title,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Archived:     fmt.Sprintf("%v", item.Archived),
		PackSizeText: strconv.Itoa(item.PackSize),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Notes:        text.Truncate(item.Notes, 80),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingJournalMetricViews(items []*PendingJournalMetric) []*PendingJournalMetricView {
	views := []*PendingJournalMetricView{}
	for _, item := range items {
		views = append(views, ToPendingJournalMetricView(item))
	}
	return views
}

func SumPendingJournalMetricView(view *PendingJournalMetricView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedMarginRate + float64(parsedPackSize) + parsedThreshold, nil
}

// PendingJournalMetricReport totals of pending journal metrics by title.
type PendingJournalMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingJournalMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingJournalMetricReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPendingJournalMetricReport(title string, items []*PendingJournalMetric, clockValue clock.Clock) *PendingJournalMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &PendingJournalMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingJournalMetricDesk moves pending journal metrics through their life cycle and keeps a journal of what
// it did.
type PendingJournalMetricDesk struct {
	Store     PendingJournalMetricStore
	Validator *PendingJournalMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingJournalMetricEngine
}

func (p *PendingJournalMetricDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingJournalMetricDesk) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending journal metric %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingJournalMetricStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PendingJournalMetricDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending journal metric %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingJournalMetricStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PendingJournalMetricDesk) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending journal metric %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingJournalMetricDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingJournalMetricDesk(store PendingJournalMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingJournalMetricDesk {
	return &PendingJournalMetricDesk{
		Store:     store,
		Validator: DefaultPendingJournalMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingJournalMetricEngine(flagsValue),
	}
}

func PendingJournalMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func PendingJournalMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// PendingJournalMetricBudgetFit counts how many amounts fit in a budget of 71363.0, in order.
func PendingJournalMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71363.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
