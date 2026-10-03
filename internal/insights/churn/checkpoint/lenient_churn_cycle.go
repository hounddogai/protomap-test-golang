package checkpoint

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

// LenientChurnCycleStatus where a lenient churn cycle is in its life cycle.
type LenientChurnCycleStatus string

const (
	LenientChurnCycleStatusCreated   LenientChurnCycleStatus = "created"
	LenientChurnCycleStatusValidated LenientChurnCycleStatus = "validated"
	LenientChurnCycleStatusPublished LenientChurnCycleStatus = "published"
	LenientChurnCycleStatusRetired   LenientChurnCycleStatus = "retired"
)

// LenientChurnCycle is a lenient churn cycle. Its code is unique within a tenant.
type LenientChurnCycle struct {
	Code         string
	Label        string
	Revision     int
	BatchSize    int
	Retries      int
	Cost         float64
	DiscountRate float64
	Locale       string
	WindowDays   int
	Attempts     int
	GraceDays    int
	Status       LenientChurnCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientChurnCycle) IsTerminal() bool {
	switch l.Status {
	case LenientChurnCycleStatusRetired:
		return true
	}
	return false
}

func (l *LenientChurnCycle) CanMoveTo(next LenientChurnCycleStatus) bool {
	switch l.Status {
	case LenientChurnCycleStatusCreated:
		switch next {
		case LenientChurnCycleStatusPublished:
			return true
		}
		return false
	case LenientChurnCycleStatusValidated:
		return next == LenientChurnCycleStatusPublished
	case LenientChurnCycleStatusPublished:
		switch next {
		case LenientChurnCycleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LenientChurnCycle) MoveTo(next LenientChurnCycleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient churn cycle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LenientChurnCycle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LenientChurnCycle) WeightedVolume() float64 {
	return math.Round((l.DiscountRate+float64(l.Retries))*100) / 100
}

func (l *LenientChurnCycle) Copy() *LenientChurnCycle {
	return &LenientChurnCycle{
		Code:         l.Code,
		Label:        l.Label,
		Revision:     l.Revision,
		BatchSize:    l.BatchSize,
		Retries:      l.Retries,
		Cost:         l.Cost,
		DiscountRate: l.DiscountRate,
		Locale:       l.Locale,
		WindowDays:   l.WindowDays,
		Attempts:     l.Attempts,
		GraceDays:    l.GraceDays,
		Status:       l.Status,
	}
}

func (l *LenientChurnCycle) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewLenientChurnCycle starts a lenient churn cycle in status created.
func NewLenientChurnCycle(code string, label string) *LenientChurnCycle {
	return &LenientChurnCycle{
		Code:         code,
		Label:        label,
		Revision:     0,
		BatchSize:    0,
		Retries:      0,
		Cost:         0.0,
		DiscountRate: 0.0,
		Locale:       "",
		WindowDays:   0,
		Attempts:     0,
		GraceDays:    0,
		Status:       LenientChurnCycleStatusCreated,
	}
}

// LenientChurnCycleRule is a rule a lenient churn cycle must pass. Check returns its problems, or none.
type LenientChurnCycleRule interface {
	Check(item *LenientChurnCycle) []string
}

type LenientChurnCycleCodeLengthRule struct {
	MaxLength int
}

var _ LenientChurnCycleRule = (*LenientChurnCycleCodeLengthRule)(nil)

func (l *LenientChurnCycleCodeLengthRule) Check(item *LenientChurnCycle) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientChurnCycleAllowedLabelRule struct {
	Allowed []string
}

var _ LenientChurnCycleRule = (*LenientChurnCycleAllowedLabelRule)(nil)

func (l *LenientChurnCycleAllowedLabelRule) Check(item *LenientChurnCycle) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is inconsistent", item.Label)}
	}
	return []string{}
}

type LenientChurnCycleCostRangeRule struct {
	Min float64
	Max float64
}

var _ LenientChurnCycleRule = (*LenientChurnCycleCostRangeRule)(nil)

func (l *LenientChurnCycleCostRangeRule) Check(item *LenientChurnCycle) []string {
	value := item.Cost
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientChurnCycleRequiredCodeRule struct {
	Message string
}

var _ LenientChurnCycleRule = (*LenientChurnCycleRequiredCodeRule)(nil)

func (l *LenientChurnCycleRequiredCodeRule) Check(item *LenientChurnCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientChurnCycleRevisionRangeRule struct {
	Min int
	Max int
}

var _ LenientChurnCycleRule = (*LenientChurnCycleRevisionRangeRule)(nil)

func (l *LenientChurnCycleRevisionRangeRule) Check(item *LenientChurnCycle) []string {
	value := item.Revision
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, l.Max))
	}
	return problems
}

// LenientChurnCycleValidator runs every rule of a lenient churn cycle.
type LenientChurnCycleValidator struct {
	Rules []LenientChurnCycleRule
}

func (l *LenientChurnCycleValidator) Validate(item *LenientChurnCycle) []string {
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

func (l *LenientChurnCycleValidator) RequireValid(item *LenientChurnCycle) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientChurnCycleValidator) ValidateAll(items []*LenientChurnCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientChurnCycleValidator() *LenientChurnCycleValidator {
	return &LenientChurnCycleValidator{
		Rules: []LenientChurnCycleRule{
			&LenientChurnCycleCodeLengthRule{MaxLength: 80},
			&LenientChurnCycleAllowedLabelRule{Allowed: []string{"batched", "pending"}},
			&LenientChurnCycleCostRangeRule{Min: 4.5, Max: 1453.1},
			&LenientChurnCycleRequiredCodeRule{Message: "lenient churn cycle needs this field"},
			&LenientChurnCycleRevisionRangeRule{Min: 32, Max: 86400},
		},
	}
}

// LenientChurnCycleStore keeps lenient churn cycles by code.
type LenientChurnCycleStore interface {
	Find(code string) (*LenientChurnCycle, bool)
	Save(item *LenientChurnCycle)
	Remove(code string) bool
	List() []*LenientChurnCycle
}

// MemoryLenientChurnCycleStore keeps records in memory, in the order they were first saved.
type MemoryLenientChurnCycleStore struct {
	Items map[string]*LenientChurnCycle
	Order []string
}

var _ LenientChurnCycleStore = (*MemoryLenientChurnCycleStore)(nil)

func (m *MemoryLenientChurnCycleStore) Find(code string) (*LenientChurnCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientChurnCycleStore) Save(item *LenientChurnCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientChurnCycleStore) Remove(code string) bool {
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

func (m *MemoryLenientChurnCycleStore) List() []*LenientChurnCycle {
	out := []*LenientChurnCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientChurnCycleStore() LenientChurnCycleStore {
	return &MemoryLenientChurnCycleStore{Items: map[string]*LenientChurnCycle{}, Order: []string{}}
}

// CachedLenientChurnCycleStore serves reads from a short-lived cache in front of another store.
type CachedLenientChurnCycleStore struct {
	Inner  LenientChurnCycleStore
	Cache  *cache.TTLCache[*LenientChurnCycle]
	Hits   int
	Misses int
}

var _ LenientChurnCycleStore = (*CachedLenientChurnCycleStore)(nil)

func (c *CachedLenientChurnCycleStore) Find(code string) (*LenientChurnCycle, bool) {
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

func (c *CachedLenientChurnCycleStore) Save(item *LenientChurnCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientChurnCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientChurnCycleStore) List() []*LenientChurnCycle {
	return c.Inner.List()
}

func NewCachedLenientChurnCycleStore(inner LenientChurnCycleStore, ttl int, clockValue clock.Clock) LenientChurnCycleStore {
	return &CachedLenientChurnCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientChurnCycle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientChurnCycleQuery selects lenient churn cycles. Empty fields match all.
type LenientChurnCycleQuery struct {
	Locale        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (l *LenientChurnCycleQuery) Matches(item *LenientChurnCycle) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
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

func (l *LenientChurnCycleQuery) Apply(items []*LenientChurnCycle) []*LenientChurnCycle {
	matched := collections.Filter(items, func(candidate *LenientChurnCycle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientChurnCycles(store LenientChurnCycleStore, query *LenientChurnCycleQuery) []*LenientChurnCycle {
	return query.Apply(store.List())
}

// LenientChurnCycleStep is one step of the lenient churn cycle calculation.
type LenientChurnCycleStep interface {
	Describe() string
	Adjust(item *LenientChurnCycle, value float64) float64
}

type FlaggedLenientChurnCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientChurnCycleStep = (*FlaggedLenientChurnCycleAdjuster)(nil)

func (f *FlaggedLenientChurnCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientChurnCycleAdjuster) Adjust(item *LenientChurnCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredLenientChurnCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientChurnCycleStep = (*TieredLenientChurnCycleAdjuster)(nil)

func (tlcca *TieredLenientChurnCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcca.Bounds))
}

func (tlcca *TieredLenientChurnCycleAdjuster) Adjust(item *LenientChurnCycle, value float64) float64 {
	for index := range len(tlcca.Bounds) {
		if value <= tlcca.Bounds[index] && index < len(tlcca.Rates) {
			return value * tlcca.Rates[index]
		}
	}
	return value
}

type RoundingLenientChurnCycleAdjuster struct {
	Step float64
}

var _ LenientChurnCycleStep = (*RoundingLenientChurnCycleAdjuster)(nil)

func (r *RoundingLenientChurnCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientChurnCycleAdjuster) Adjust(item *LenientChurnCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLenientChurnCycleAdjuster struct {
	Minimum float64
}

var _ LenientChurnCycleStep = (*MinimumLenientChurnCycleAdjuster)(nil)

func (m *MinimumLenientChurnCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientChurnCycleAdjuster) Adjust(item *LenientChurnCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LocaleLenientChurnCycleAdjuster struct {
	Factors map[string]float64
}

var _ LenientChurnCycleStep = (*LocaleLenientChurnCycleAdjuster)(nil)

func (l *LocaleLenientChurnCycleAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleLenientChurnCycleAdjuster) Adjust(item *LenientChurnCycle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LenientChurnCycleEngine runs the lenient churn cycle steps in order and keeps a trace of each.
type LenientChurnCycleEngine struct {
	Steps   []LenientChurnCycleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientChurnCycleEngine) Run(item *LenientChurnCycle) float64 {
	current := item.WeightedVolume()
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

func (l *LenientChurnCycleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientChurnCycleEngine) EvaluateAll(items []*LenientChurnCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientChurnCycleEngine(flagsValue *flags.Registry) *LenientChurnCycleEngine {
	return &LenientChurnCycleEngine{
		Steps: []LenientChurnCycleStep{
			&FlaggedLenientChurnCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-churn-cycle-global",
				Percent: -3.6,
			},
			&TieredLenientChurnCycleAdjuster{
				Bounds: []float64{2655.0, 4694.0, 7236.0},
				Rates:  []float64{0.95, 0.98, 1.0},
			},
			&RoundingLenientChurnCycleAdjuster{Step: 0.1},
			&MinimumLenientChurnCycleAdjuster{Minimum: 44.9},
			&LocaleLenientChurnCycleAdjuster{
				Factors: map[string]float64{"north": 1.14, "central": 1.12, "retail": 1.14},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 89311.6,
	}
}

// LenientChurnCycleView how screens and exports show a lenient churn cycle.
type LenientChurnCycleView struct {
	CodeText     string
	Label        string
	Revision     string
	BatchSize    string
	RetriesText  string
	Cost         string
	DiscountRate string
	Locale       string
	WindowDays   string
	AttemptsText string
	GraceDays    string
	StatusLabel  string
}

func ToLenientChurnCycleView(item *LenientChurnCycle) *LenientChurnCycleView {
	return &LenientChurnCycleView{
		CodeText:     item.Code,
		Label:        item.Label,
		Revision:     strconv.Itoa(item.Revision),
		BatchSize:    strconv.Itoa(item.BatchSize),
		RetriesText:  strconv.Itoa(item.Retries),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Locale:       item.Locale,
		WindowDays:   strconv.Itoa(item.WindowDays),
		AttemptsText: strconv.Itoa(item.Attempts),
		GraceDays:    strconv.Itoa(item.GraceDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientChurnCycleViews(items []*LenientChurnCycle) []*LenientChurnCycleView {
	views := []*LenientChurnCycleView{}
	for _, item := range items {
		views = append(views, ToLenientChurnCycleView(item))
	}
	return views
}

func SumLenientChurnCycleView(view *LenientChurnCycleView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedRevision) + float64(parsedBatchSize) + float64(parsedRetries), nil
}

// LenientChurnCycleReport totals of lenient churn cycles by locale.
type LenientChurnCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientChurnCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientChurnCycleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"locale", "count", "total", "share"})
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

func BuildLenientChurnCycleReport(title string, items []*LenientChurnCycle, clockValue clock.Clock) *LenientChurnCycleReport {
	groups := collections.GroupBy(items, func(entry *LenientChurnCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientChurnCycle) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientChurnCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientChurnCycleDesk moves lenient churn cycles through their life cycle and keeps a journal of what it
// did.
type LenientChurnCycleDesk struct {
	Store     LenientChurnCycleStore
	Validator *LenientChurnCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientChurnCycleEngine
}

func (l *LenientChurnCycleDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientChurnCycleDesk) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient churn cycle %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientChurnCycleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LenientChurnCycleDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient churn cycle %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientChurnCycleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LenientChurnCycleDesk) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient churn cycle %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientChurnCycleDesk) Sweep(cutoff int) int {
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

func NewLenientChurnCycleDesk(store LenientChurnCycleStore, clockValue clock.Clock, flagsValue *flags.Registry) *LenientChurnCycleDesk {
	return &LenientChurnCycleDesk{
		Store:     store,
		Validator: DefaultLenientChurnCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientChurnCycleEngine(flagsValue),
	}
}

// ClassifyLenientChurnCycle names the band a lenient churn cycle score falls in.
func ClassifyLenientChurnCycle(score float64) string {
	if score < 19.7 {
		return "critical"
	}
	if score < 87.4 {
		return "low"
	}
	return "watch"
}

func LenientChurnCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func LenientChurnCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
