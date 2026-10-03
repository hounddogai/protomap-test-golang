package segment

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

// LookbookBaselineStatus where a lookbook baseline is in its life cycle.
type LookbookBaselineStatus string

const (
	LookbookBaselineStatusDraft     LookbookBaselineStatus = "draft"
	LookbookBaselineStatusPending   LookbookBaselineStatus = "pending"
	LookbookBaselineStatusActive    LookbookBaselineStatus = "active"
	LookbookBaselineStatusSuspended LookbookBaselineStatus = "suspended"
	LookbookBaselineStatusClosed    LookbookBaselineStatus = "closed"
)

// LookbookBaseline is a lookbook baseline. Its code is unique within a tenant.
type LookbookBaseline struct {
	Code    string
	Title   string
	Phone   string
	OwnerID string
	Version int
	Status  LookbookBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookBaseline) IsTerminal() bool {
	switch l.Status {
	case LookbookBaselineStatusClosed:
		return true
	}
	return false
}

func (l *LookbookBaseline) CanMoveTo(next LookbookBaselineStatus) bool {
	switch l.Status {
	case LookbookBaselineStatusDraft:
		return next == LookbookBaselineStatusSuspended || next == LookbookBaselineStatusClosed
	case LookbookBaselineStatusPending:
		return next == LookbookBaselineStatusActive
	case LookbookBaselineStatusActive:
		return next == LookbookBaselineStatusSuspended || next == LookbookBaselineStatusClosed
	case LookbookBaselineStatusSuspended:
		switch next {
		case LookbookBaselineStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookBaseline) MoveTo(next LookbookBaselineStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook baseline %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *LookbookBaseline) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *LookbookBaseline) MeasuredValue() float64 {
	return float64(l.Version)
}

func (l *LookbookBaseline) Copy() *LookbookBaseline {
	return &LookbookBaseline{
		Code:    l.Code,
		Title:   l.Title,
		Phone:   l.Phone,
		OwnerID: l.OwnerID,
		Version: l.Version,
		Status:  l.Status,
	}
}

func (l *LookbookBaseline) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLookbookBaseline starts a lookbook baseline in status draft.
func NewLookbookBaseline(code string, title string) *LookbookBaseline {
	return &LookbookBaseline{
		Code:    code,
		Title:   title,
		Phone:   "",
		OwnerID: "",
		Version: 0,
		Status:  LookbookBaselineStatusDraft,
	}
}

// LookbookBaselineRule is a rule a lookbook baseline must pass. Check returns its problems, or none.
type LookbookBaselineRule interface {
	Check(item *LookbookBaseline) []string
}

type LookbookBaselineVersionRangeRule struct {
	Min int
	Max int
}

var _ LookbookBaselineRule = (*LookbookBaselineVersionRangeRule)(nil)

func (l *LookbookBaselineVersionRangeRule) Check(item *LookbookBaseline) []string {
	value := item.Version
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookBaselinePhoneLengthRule struct {
	MaxLength int
}

var _ LookbookBaselineRule = (*LookbookBaselinePhoneLengthRule)(nil)

func (l *LookbookBaselinePhoneLengthRule) Check(item *LookbookBaseline) []string {
	size := len(item.Phone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookBaselineTitleLengthRule struct {
	MaxLength int
}

var _ LookbookBaselineRule = (*LookbookBaselineTitleLengthRule)(nil)

func (l *LookbookBaselineTitleLengthRule) Check(item *LookbookBaseline) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookBaselineRequiredOwnerIDRule struct {
	Message string
}

var _ LookbookBaselineRule = (*LookbookBaselineRequiredOwnerIDRule)(nil)

func (l *LookbookBaselineRequiredOwnerIDRule) Check(item *LookbookBaseline) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookBaselineCodeLengthRule struct {
	MaxLength int
}

var _ LookbookBaselineRule = (*LookbookBaselineCodeLengthRule)(nil)

func (l *LookbookBaselineCodeLengthRule) Check(item *LookbookBaseline) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LookbookBaselineValidator runs every rule of a lookbook baseline.
type LookbookBaselineValidator struct {
	Rules []LookbookBaselineRule
}

func (l *LookbookBaselineValidator) Validate(item *LookbookBaseline) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookBaselineValidator) RequireValid(item *LookbookBaseline) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookBaselineValidator) ValidateAll(items []*LookbookBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookBaselineValidator() *LookbookBaselineValidator {
	return &LookbookBaselineValidator{
		Rules: []LookbookBaselineRule{
			&LookbookBaselineVersionRangeRule{Min: 80, Max: 120},
			&LookbookBaselinePhoneLengthRule{MaxLength: 32},
			&LookbookBaselineTitleLengthRule{MaxLength: 1000},
			&LookbookBaselineRequiredOwnerIDRule{Message: "lookbook baseline needs an entry"},
			&LookbookBaselineCodeLengthRule{MaxLength: 1000},
		},
	}
}

// LookbookBaselineStore keeps lookbook baselines by code.
type LookbookBaselineStore interface {
	Find(code string) (*LookbookBaseline, bool)
	Save(item *LookbookBaseline)
	Remove(code string) bool
	List() []*LookbookBaseline
}

// MemoryLookbookBaselineStore keeps records in memory, in the order they were first saved.
type MemoryLookbookBaselineStore struct {
	Items map[string]*LookbookBaseline
	Order []string
}

var _ LookbookBaselineStore = (*MemoryLookbookBaselineStore)(nil)

func (m *MemoryLookbookBaselineStore) Find(code string) (*LookbookBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookBaselineStore) Save(item *LookbookBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookBaselineStore) Remove(code string) bool {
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

func (m *MemoryLookbookBaselineStore) List() []*LookbookBaseline {
	out := []*LookbookBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookBaselineStore() LookbookBaselineStore {
	return &MemoryLookbookBaselineStore{Items: map[string]*LookbookBaseline{}, Order: []string{}}
}

// CachedLookbookBaselineStore serves reads from a short-lived cache in front of another store.
type CachedLookbookBaselineStore struct {
	Inner  LookbookBaselineStore
	Cache  *cache.TTLCache[*LookbookBaseline]
	Hits   int
	Misses int
}

var _ LookbookBaselineStore = (*CachedLookbookBaselineStore)(nil)

func (c *CachedLookbookBaselineStore) Find(code string) (*LookbookBaseline, bool) {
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

func (c *CachedLookbookBaselineStore) Save(item *LookbookBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookBaselineStore) List() []*LookbookBaseline {
	return c.Inner.List()
}

func NewCachedLookbookBaselineStore(inner LookbookBaselineStore, ttl int, clockValue clock.Clock) LookbookBaselineStore {
	return &CachedLookbookBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookBaselineQuery selects lookbook baselines. Empty fields match all.
type LookbookBaselineQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (l *LookbookBaselineQuery) Matches(item *LookbookBaseline) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Version < l.MinVersion {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookBaselineQuery) Apply(items []*LookbookBaseline) []*LookbookBaseline {
	matched := collections.Filter(items, func(candidate *LookbookBaseline) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookBaselines(store LookbookBaselineStore, query *LookbookBaselineQuery) []*LookbookBaseline {
	return query.Apply(store.List())
}

// LookbookBaselineAdjuster is one step of the lookbook baseline calculation.
type LookbookBaselineAdjuster interface {
	Describe() string
	Adjust(item *LookbookBaseline, value float64) float64
}

type TieredLookbookBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookBaselineAdjuster = (*TieredLookbookBaselineAdjuster)(nil)

func (tlba *TieredLookbookBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlba.Bounds))
}

func (tlba *TieredLookbookBaselineAdjuster) Adjust(item *LookbookBaseline, value float64) float64 {
	for index := range len(tlba.Bounds) {
		if value <= tlba.Bounds[index] && index < len(tlba.Rates) {
			return value * tlba.Rates[index]
		}
	}
	return value
}

type PercentLookbookBaselineAdjuster struct {
	Percent float64
}

var _ LookbookBaselineAdjuster = (*PercentLookbookBaselineAdjuster)(nil)

func (p *PercentLookbookBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookBaselineAdjuster) Adjust(item *LookbookBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleLookbookBaselineAdjuster struct {
	Factors map[string]float64
}

var _ LookbookBaselineAdjuster = (*TitleLookbookBaselineAdjuster)(nil)

func (tlba *TitleLookbookBaselineAdjuster) Describe() string {
	return "by title"
}

func (tlba *TitleLookbookBaselineAdjuster) Adjust(item *LookbookBaseline, value float64) float64 {
	factor, ok := tlba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLookbookBaselineAdjuster struct {
	Cap float64
}

var _ LookbookBaselineAdjuster = (*CapLookbookBaselineAdjuster)(nil)

func (c *CapLookbookBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookBaselineAdjuster) Adjust(item *LookbookBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedLookbookBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookBaselineAdjuster = (*FlaggedLookbookBaselineAdjuster)(nil)

func (f *FlaggedLookbookBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookBaselineAdjuster) Adjust(item *LookbookBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LookbookBaselineVersionOffsetAdjuster struct {
	Weight float64
}

var _ LookbookBaselineAdjuster = (*LookbookBaselineVersionOffsetAdjuster)(nil)

func (l *LookbookBaselineVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", l.Weight)
}

func (l *LookbookBaselineVersionOffsetAdjuster) Adjust(item *LookbookBaseline, value float64) float64 {
	return value + float64(item.Version)*l.Weight
}

// LookbookBaselineEngine runs the lookbook baseline steps in order and keeps a trace of each.
type LookbookBaselineEngine struct {
	Steps   []LookbookBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookBaselineEngine) Compute(item *LookbookBaseline) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookBaselineEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookBaselineEngine) EvaluateAll(items []*LookbookBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLookbookBaselineEngine(flagsValue *flags.Registry) *LookbookBaselineEngine {
	return &LookbookBaselineEngine{
		Steps: []LookbookBaselineAdjuster{
			&TieredLookbookBaselineAdjuster{
				Bounds: []float64{2249.0, 6465.0, 7994.0},
				Rates:  []float64{0.93, 1.03, 0.94},
			},
			&PercentLookbookBaselineAdjuster{Percent: -0.8},
			&TitleLookbookBaselineAdjuster{
				Factors: map[string]float64{"online": 1.38, "south": 1.27, "central": 1.21},
			},
			&CapLookbookBaselineAdjuster{Cap: 19513.0},
			&FlaggedLookbookBaselineAdjuster{Flags: flagsValue, Flag: "lookbook-baseline-primary", Percent: 2.3},
			&LookbookBaselineVersionOffsetAdjuster{Weight: 0.75},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 44777.3,
	}
}

// LookbookBaselineView how screens and exports show a lookbook baseline.
type LookbookBaselineView struct {
	Code        string
	Title       string
	PhoneText   string
	OwnerID     string
	Version     string
	StatusLabel string
}

func ToLookbookBaselineView(item *LookbookBaseline) *LookbookBaselineView {
	return &LookbookBaselineView{
		Code:        text.Truncate(item.Code, 120),
		Title:       item.Title,
		PhoneText:   item.Phone,
		OwnerID:     item.OwnerID,
		Version:     strconv.Itoa(item.Version),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookBaselineViews(items []*LookbookBaseline) []*LookbookBaselineView {
	views := []*LookbookBaselineView{}
	for _, item := range items {
		views = append(views, ToLookbookBaselineView(item))
	}
	return views
}

func SumLookbookBaselineView(view *LookbookBaselineView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedVersion), nil
}

// LookbookBaselineReport totals of lookbook baselines by title.
type LookbookBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookBaselineReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildLookbookBaselineReport(title string, items []*LookbookBaseline, clockValue clock.Clock) *LookbookBaselineReport {
	groups := collections.GroupBy(items, func(entry *LookbookBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LookbookBaseline) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LookbookBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// LookbookBaselineCoordinator moves lookbook baselines through their life cycle and keeps a journal of what
// it did.
type LookbookBaselineCoordinator struct {
	Store     LookbookBaselineStore
	Validator *LookbookBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookBaselineEngine
}

func (l *LookbookBaselineCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookBaselineCoordinator) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook baseline %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookBaselineStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LookbookBaselineCoordinator) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook baseline %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookBaselineStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LookbookBaselineCoordinator) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook baseline %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookBaselineCoordinator) Scan(cutoff int) int {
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

func NewLookbookBaselineCoordinator(store LookbookBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *LookbookBaselineCoordinator {
	return &LookbookBaselineCoordinator{
		Store:     store,
		Validator: DefaultLookbookBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookBaselineEngine(flagsValue),
	}
}

// LookbookBaselineBudgetFit counts how many amounts fit in a budget of 78873.0, in order.
func LookbookBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78873.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLookbookBaseline runs the default retry policy against a probe that succeeds late.
func ProbeLookbookBaseline() int {
	policy := retry.DefaultPolicy("lookbook-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
