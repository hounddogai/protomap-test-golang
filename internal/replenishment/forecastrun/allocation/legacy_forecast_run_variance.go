package allocation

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

// LegacyForecastRunVarianceStatus where a legacy forecast run variance is in its life cycle.
type LegacyForecastRunVarianceStatus string

const (
	LegacyForecastRunVarianceStatusDraft     LegacyForecastRunVarianceStatus = "draft"
	LegacyForecastRunVarianceStatusPending   LegacyForecastRunVarianceStatus = "pending"
	LegacyForecastRunVarianceStatusActive    LegacyForecastRunVarianceStatus = "active"
	LegacyForecastRunVarianceStatusSuspended LegacyForecastRunVarianceStatus = "suspended"
	LegacyForecastRunVarianceStatusClosed    LegacyForecastRunVarianceStatus = "closed"
)

// LegacyForecastRunVariance is one legacy forecast run variance, with what the planners need to act on it.
type LegacyForecastRunVariance struct {
	Code     string
	Name     string
	StartsAt int
	Tags     []string
	Cost     float64
	TaxCode  string
	Sequence int
	Status   LegacyForecastRunVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyForecastRunVariance) IsTerminal() bool {
	switch l.Status {
	case LegacyForecastRunVarianceStatusClosed:
		return true
	}
	return false
}

func (l *LegacyForecastRunVariance) CanMoveTo(next LegacyForecastRunVarianceStatus) bool {
	switch l.Status {
	case LegacyForecastRunVarianceStatusDraft:
		return next == LegacyForecastRunVarianceStatusPending || next == LegacyForecastRunVarianceStatusSuspended
	case LegacyForecastRunVarianceStatusPending:
		switch next {
		case LegacyForecastRunVarianceStatusActive, LegacyForecastRunVarianceStatusSuspended:
			return true
		}
		return false
	case LegacyForecastRunVarianceStatusActive:
		switch next {
		case LegacyForecastRunVarianceStatusSuspended, LegacyForecastRunVarianceStatusClosed:
			return true
		}
		return false
	case LegacyForecastRunVarianceStatusSuspended:
		return next == LegacyForecastRunVarianceStatusClosed
	}
	return false
}

func (l *LegacyForecastRunVariance) MoveTo(next LegacyForecastRunVarianceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy forecast run variance %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyForecastRunVariance) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LegacyForecastRunVariance) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LegacyForecastRunVariance) ProjectedVolume() float64 {
	return math.Round((float64(l.Sequence)+float64(l.StartsAt))*100) / 100
}

func (l *LegacyForecastRunVariance) Copy() *LegacyForecastRunVariance {
	return &LegacyForecastRunVariance{
		Code:     l.Code,
		Name:     l.Name,
		StartsAt: l.StartsAt,
		Tags:     l.Tags,
		Cost:     l.Cost,
		TaxCode:  l.TaxCode,
		Sequence: l.Sequence,
		Status:   l.Status,
	}
}

func (l *LegacyForecastRunVariance) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyForecastRunVariance starts a legacy forecast run variance in status draft.
func NewLegacyForecastRunVariance(code string, name string) *LegacyForecastRunVariance {
	return &LegacyForecastRunVariance{
		Code:     code,
		Name:     name,
		StartsAt: 0,
		Tags:     []string{},
		Cost:     0.0,
		TaxCode:  "",
		Sequence: 0,
		Status:   LegacyForecastRunVarianceStatusDraft,
	}
}

// LegacyForecastRunVarianceRule is a rule a legacy forecast run variance must pass. Check returns its
// problems, or none.
type LegacyForecastRunVarianceRule interface {
	Check(item *LegacyForecastRunVariance) []string
}

type LegacyForecastRunVarianceRequiredNameRule struct {
	Message string
}

var _ LegacyForecastRunVarianceRule = (*LegacyForecastRunVarianceRequiredNameRule)(nil)

func (l *LegacyForecastRunVarianceRequiredNameRule) Check(item *LegacyForecastRunVariance) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyForecastRunVarianceCostRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyForecastRunVarianceRule = (*LegacyForecastRunVarianceCostRangeRule)(nil)

func (l *LegacyForecastRunVarianceCostRangeRule) Check(item *LegacyForecastRunVariance) []string {
	value := item.Cost
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyForecastRunVarianceNameLengthRule struct {
	MaxLength int
}

var _ LegacyForecastRunVarianceRule = (*LegacyForecastRunVarianceNameLengthRule)(nil)

func (l *LegacyForecastRunVarianceNameLengthRule) Check(item *LegacyForecastRunVariance) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyForecastRunVarianceValidator runs every rule of a legacy forecast run variance.
type LegacyForecastRunVarianceValidator struct {
	Rules []LegacyForecastRunVarianceRule
}

func (l *LegacyForecastRunVarianceValidator) Validate(item *LegacyForecastRunVariance) []string {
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

func (l *LegacyForecastRunVarianceValidator) RequireValid(item *LegacyForecastRunVariance) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyForecastRunVarianceValidator) ValidateAll(items []*LegacyForecastRunVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyForecastRunVarianceValidator() *LegacyForecastRunVarianceValidator {
	return &LegacyForecastRunVarianceValidator{
		Rules: []LegacyForecastRunVarianceRule{
			&LegacyForecastRunVarianceRequiredNameRule{Message: "legacy forecast run variance needs this field"},
			&LegacyForecastRunVarianceCostRangeRule{Min: 1.1, Max: 4980.6},
			&LegacyForecastRunVarianceNameLengthRule{MaxLength: 32},
		},
	}
}

// LegacyForecastRunVarianceStore keeps legacy forecast run variances by code.
type LegacyForecastRunVarianceStore interface {
	Find(code string) (*LegacyForecastRunVariance, bool)
	Save(item *LegacyForecastRunVariance)
	Remove(code string) bool
	List() []*LegacyForecastRunVariance
}

// MemoryLegacyForecastRunVarianceStore keeps records in memory, in the order they were first saved.
type MemoryLegacyForecastRunVarianceStore struct {
	Items map[string]*LegacyForecastRunVariance
	Order []string
}

var _ LegacyForecastRunVarianceStore = (*MemoryLegacyForecastRunVarianceStore)(nil)

func (m *MemoryLegacyForecastRunVarianceStore) Find(code string) (*LegacyForecastRunVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyForecastRunVarianceStore) Save(item *LegacyForecastRunVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyForecastRunVarianceStore) Remove(code string) bool {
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

func (m *MemoryLegacyForecastRunVarianceStore) List() []*LegacyForecastRunVariance {
	out := []*LegacyForecastRunVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyForecastRunVarianceStore() LegacyForecastRunVarianceStore {
	return &MemoryLegacyForecastRunVarianceStore{
		Items: map[string]*LegacyForecastRunVariance{},
		Order: []string{},
	}
}

// CachedLegacyForecastRunVarianceStore serves reads from a short-lived cache in front of another store.
type CachedLegacyForecastRunVarianceStore struct {
	Inner  LegacyForecastRunVarianceStore
	Cache  *cache.TTLCache[*LegacyForecastRunVariance]
	Hits   int
	Misses int
}

var _ LegacyForecastRunVarianceStore = (*CachedLegacyForecastRunVarianceStore)(nil)

func (c *CachedLegacyForecastRunVarianceStore) Find(code string) (*LegacyForecastRunVariance, bool) {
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

func (c *CachedLegacyForecastRunVarianceStore) Save(item *LegacyForecastRunVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyForecastRunVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyForecastRunVarianceStore) List() []*LegacyForecastRunVariance {
	return c.Inner.List()
}

func NewCachedLegacyForecastRunVarianceStore(inner LegacyForecastRunVarianceStore, ttl int, clockValue clock.Clock) LegacyForecastRunVarianceStore {
	return &CachedLegacyForecastRunVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyForecastRunVariance](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyForecastRunVarianceQuery selects legacy forecast run variances. Empty fields match all.
type LegacyForecastRunVarianceQuery struct {
	Name        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (l *LegacyForecastRunVarianceQuery) Matches(item *LegacyForecastRunVariance) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Sequence < l.MinSequence {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyForecastRunVarianceQuery) Apply(items []*LegacyForecastRunVariance) []*LegacyForecastRunVariance {
	matched := collections.Filter(items, func(candidate *LegacyForecastRunVariance) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyForecastRunVariances(store LegacyForecastRunVarianceStore, query *LegacyForecastRunVarianceQuery) []*LegacyForecastRunVariance {
	return query.Apply(store.List())
}

// LegacyForecastRunVarianceAdjuster is one step of the legacy forecast run variance calculation.
type LegacyForecastRunVarianceAdjuster interface {
	Describe() string
	Adjust(item *LegacyForecastRunVariance, value float64) float64
}

type RoundingLegacyForecastRunVarianceAdjuster struct {
	Step float64
}

var _ LegacyForecastRunVarianceAdjuster = (*RoundingLegacyForecastRunVarianceAdjuster)(nil)

func (r *RoundingLegacyForecastRunVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyForecastRunVarianceAdjuster) Adjust(item *LegacyForecastRunVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedLegacyForecastRunVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyForecastRunVarianceAdjuster = (*FlaggedLegacyForecastRunVarianceAdjuster)(nil)

func (f *FlaggedLegacyForecastRunVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyForecastRunVarianceAdjuster) Adjust(item *LegacyForecastRunVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LegacyForecastRunVarianceStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ LegacyForecastRunVarianceAdjuster = (*LegacyForecastRunVarianceStartsAtOffsetAdjuster)(nil)

func (l *LegacyForecastRunVarianceStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", l.Weight)
}

func (l *LegacyForecastRunVarianceStartsAtOffsetAdjuster) Adjust(item *LegacyForecastRunVariance, value float64) float64 {
	return value + float64(item.StartsAt)*l.Weight
}

type TieredLegacyForecastRunVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyForecastRunVarianceAdjuster = (*TieredLegacyForecastRunVarianceAdjuster)(nil)

func (tlfrva *TieredLegacyForecastRunVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlfrva.Bounds))
}

func (tlfrva *TieredLegacyForecastRunVarianceAdjuster) Adjust(item *LegacyForecastRunVariance, value float64) float64 {
	for index := range len(tlfrva.Bounds) {
		if value <= tlfrva.Bounds[index] && index < len(tlfrva.Rates) {
			return value * tlfrva.Rates[index]
		}
	}
	return value
}

type CapLegacyForecastRunVarianceAdjuster struct {
	Cap float64
}

var _ LegacyForecastRunVarianceAdjuster = (*CapLegacyForecastRunVarianceAdjuster)(nil)

func (c *CapLegacyForecastRunVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyForecastRunVarianceAdjuster) Adjust(item *LegacyForecastRunVariance, value float64) float64 {
	return min(value, c.Cap)
}

// LegacyForecastRunVarianceEngine runs the legacy forecast run variance steps in order and keeps a trace of
// each.
type LegacyForecastRunVarianceEngine struct {
	Steps   []LegacyForecastRunVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyForecastRunVarianceEngine) Evaluate(item *LegacyForecastRunVariance) float64 {
	current := item.ProjectedVolume()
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

func (l *LegacyForecastRunVarianceEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyForecastRunVarianceEngine) EvaluateAll(items []*LegacyForecastRunVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLegacyForecastRunVarianceEngine(flagsValue *flags.Registry) *LegacyForecastRunVarianceEngine {
	return &LegacyForecastRunVarianceEngine{
		Steps: []LegacyForecastRunVarianceAdjuster{
			&RoundingLegacyForecastRunVarianceAdjuster{Step: 0.25},
			&FlaggedLegacyForecastRunVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-forecast-run-variance-adaptive",
				Percent: -7.0,
			},
			&LegacyForecastRunVarianceStartsAtOffsetAdjuster{Weight: 1.41},
			&TieredLegacyForecastRunVarianceAdjuster{
				Bounds: []float64{69.0, 3193.0, 7023.0, 7774.0},
				Rates:  []float64{0.94, 1.03, 0.81, 1.06},
			},
			&CapLegacyForecastRunVarianceAdjuster{Cap: 35349.0},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 32805.0,
	}
}

// LegacyForecastRunVarianceView how screens and exports show a legacy forecast run variance.
type LegacyForecastRunVarianceView struct {
	CodeText    string
	NameText    string
	StartsAt    string
	Cost        string
	TaxCode     string
	Sequence    string
	StatusLabel string
}

func ToLegacyForecastRunVarianceView(item *LegacyForecastRunVariance) *LegacyForecastRunVarianceView {
	return &LegacyForecastRunVarianceView{
		CodeText:    item.Code,
		NameText:    item.Name,
		StartsAt:    strconv.Itoa(item.StartsAt),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		TaxCode:     text.Truncate(item.TaxCode, 80),
		Sequence:    strconv.Itoa(item.Sequence),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyForecastRunVarianceViews(items []*LegacyForecastRunVariance) []*LegacyForecastRunVarianceView {
	views := []*LegacyForecastRunVarianceView{}
	for _, item := range items {
		views = append(views, ToLegacyForecastRunVarianceView(item))
	}
	return views
}

func SumLegacyForecastRunVarianceView(view *LegacyForecastRunVarianceView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedStartsAt) + parsedCost + float64(parsedSequence), nil
}

// LegacyForecastRunVarianceReport totals of legacy forecast run variances by name.
type LegacyForecastRunVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyForecastRunVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyForecastRunVarianceReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildLegacyForecastRunVarianceReport(title string, items []*LegacyForecastRunVariance, clockValue clock.Clock) *LegacyForecastRunVarianceReport {
	groups := collections.GroupBy(items, func(entry *LegacyForecastRunVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyForecastRunVariance) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyForecastRunVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyForecastRunVarianceService moves legacy forecast run variances through their life cycle and keeps a
// journal of what it did.
type LegacyForecastRunVarianceService struct {
	Store     LegacyForecastRunVarianceStore
	Validator *LegacyForecastRunVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyForecastRunVarianceEngine
}

func (l *LegacyForecastRunVarianceService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyForecastRunVarianceService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy forecast run variance %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyForecastRunVarianceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LegacyForecastRunVarianceService) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy forecast run variance %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyForecastRunVarianceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LegacyForecastRunVarianceService) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy forecast run variance %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyForecastRunVarianceService) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewLegacyForecastRunVarianceService(store LegacyForecastRunVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyForecastRunVarianceService {
	return &LegacyForecastRunVarianceService{
		Store:     store,
		Validator: DefaultLegacyForecastRunVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyForecastRunVarianceEngine(flagsValue),
	}
}

// ProbeLegacyForecastRunVariance runs the default retry policy against a probe that succeeds late.
func ProbeLegacyForecastRunVariance() int {
	policy := retry.DefaultPolicy("legacy-forecast-run-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LegacyForecastRunVarianceBudgetFit counts how many amounts fit in a budget of 43269.0, in order.
func LegacyForecastRunVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43269.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
