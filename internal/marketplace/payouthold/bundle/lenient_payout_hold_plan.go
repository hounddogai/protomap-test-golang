package bundle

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

// LenientPayoutHoldPlanStatus where a lenient payout hold plan is in its life cycle.
type LenientPayoutHoldPlanStatus string

const (
	LenientPayoutHoldPlanStatusOpen     LenientPayoutHoldPlanStatus = "open"
	LenientPayoutHoldPlanStatusInReview LenientPayoutHoldPlanStatus = "in_review"
	LenientPayoutHoldPlanStatusResolved LenientPayoutHoldPlanStatus = "resolved"
	LenientPayoutHoldPlanStatusReopened LenientPayoutHoldPlanStatus = "reopened"
	LenientPayoutHoldPlanStatusArchived LenientPayoutHoldPlanStatus = "archived"
)

// LenientPayoutHoldPlan is one lenient payout hold plan, with what the planners need to act on it.
type LenientPayoutHoldPlan struct {
	Code         string
	Title        string
	ReorderPoint int
	Rate         float64
	UpdatedAt    int
	OwnerID      string
	Attempts     int
	Margin       float64
	Aisle        string
	Minimum      float64
	Status       LenientPayoutHoldPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPayoutHoldPlan) IsTerminal() bool {
	switch l.Status {
	case LenientPayoutHoldPlanStatusArchived:
		return true
	}
	return false
}

func (l *LenientPayoutHoldPlan) CanMoveTo(next LenientPayoutHoldPlanStatus) bool {
	switch l.Status {
	case LenientPayoutHoldPlanStatusOpen:
		switch next {
		case LenientPayoutHoldPlanStatusReopened, LenientPayoutHoldPlanStatusArchived:
			return true
		}
		return false
	case LenientPayoutHoldPlanStatusInReview:
		switch next {
		case LenientPayoutHoldPlanStatusResolved:
			return true
		}
		return false
	case LenientPayoutHoldPlanStatusResolved:
		return next == LenientPayoutHoldPlanStatusArchived
	case LenientPayoutHoldPlanStatusReopened:
		return next == LenientPayoutHoldPlanStatusArchived
	}
	return false
}

func (l *LenientPayoutHoldPlan) MoveTo(next LenientPayoutHoldPlanStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient payout hold plan %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LenientPayoutHoldPlan) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *LenientPayoutHoldPlan) NetExposure() float64 {
	return math.Round((float64(l.ReorderPoint)-float64(l.Attempts))*100) / 100
}

func (l *LenientPayoutHoldPlan) Copy() *LenientPayoutHoldPlan {
	return &LenientPayoutHoldPlan{
		Code:         l.Code,
		Title:        l.Title,
		ReorderPoint: l.ReorderPoint,
		Rate:         l.Rate,
		UpdatedAt:    l.UpdatedAt,
		OwnerID:      l.OwnerID,
		Attempts:     l.Attempts,
		Margin:       l.Margin,
		Aisle:        l.Aisle,
		Minimum:      l.Minimum,
		Status:       l.Status,
	}
}

func (l *LenientPayoutHoldPlan) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLenientPayoutHoldPlan starts a lenient payout hold plan in status open.
func NewLenientPayoutHoldPlan(code string, title string) *LenientPayoutHoldPlan {
	return &LenientPayoutHoldPlan{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Rate:         0.0,
		UpdatedAt:    0,
		OwnerID:      "",
		Attempts:     0,
		Margin:       0.0,
		Aisle:        "",
		Minimum:      0.0,
		Status:       LenientPayoutHoldPlanStatusOpen,
	}
}

// LenientPayoutHoldPlanRule is a rule a lenient payout hold plan must pass. Check returns its problems, or
// none.
type LenientPayoutHoldPlanRule interface {
	Check(item *LenientPayoutHoldPlan) []string
}

type LenientPayoutHoldPlanRequiredTitleRule struct {
	Message string
}

var _ LenientPayoutHoldPlanRule = (*LenientPayoutHoldPlanRequiredTitleRule)(nil)

func (l *LenientPayoutHoldPlanRequiredTitleRule) Check(item *LenientPayoutHoldPlan) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPayoutHoldPlanRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPayoutHoldPlanRule = (*LenientPayoutHoldPlanRateRangeRule)(nil)

func (l *LenientPayoutHoldPlanRateRangeRule) Check(item *LenientPayoutHoldPlan) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

type LenientPayoutHoldPlanRequiredCodeRule struct {
	Message string
}

var _ LenientPayoutHoldPlanRule = (*LenientPayoutHoldPlanRequiredCodeRule)(nil)

func (l *LenientPayoutHoldPlanRequiredCodeRule) Check(item *LenientPayoutHoldPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientPayoutHoldPlanValidator runs every rule of a lenient payout hold plan.
type LenientPayoutHoldPlanValidator struct {
	Rules []LenientPayoutHoldPlanRule
}

func (l *LenientPayoutHoldPlanValidator) Validate(item *LenientPayoutHoldPlan) []string {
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

func (l *LenientPayoutHoldPlanValidator) RequireValid(item *LenientPayoutHoldPlan) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPayoutHoldPlanValidator) ValidateAll(items []*LenientPayoutHoldPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPayoutHoldPlanValidator() *LenientPayoutHoldPlanValidator {
	return &LenientPayoutHoldPlanValidator{
		Rules: []LenientPayoutHoldPlanRule{
			&LenientPayoutHoldPlanRequiredTitleRule{Message: "lenient payout hold plan needs a value"},
			&LenientPayoutHoldPlanRateRangeRule{Min: 4.1, Max: 89.8},
			&LenientPayoutHoldPlanRequiredCodeRule{Message: "lenient payout hold plan needs this field"},
		},
	}
}

// LenientPayoutHoldPlanStore keeps lenient payout hold plans by code.
type LenientPayoutHoldPlanStore interface {
	Find(code string) (*LenientPayoutHoldPlan, bool)
	Save(item *LenientPayoutHoldPlan)
	Remove(code string) bool
	List() []*LenientPayoutHoldPlan
}

// MemoryLenientPayoutHoldPlanStore keeps records in memory, in the order they were first saved.
type MemoryLenientPayoutHoldPlanStore struct {
	Items map[string]*LenientPayoutHoldPlan
	Order []string
}

var _ LenientPayoutHoldPlanStore = (*MemoryLenientPayoutHoldPlanStore)(nil)

func (m *MemoryLenientPayoutHoldPlanStore) Find(code string) (*LenientPayoutHoldPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPayoutHoldPlanStore) Save(item *LenientPayoutHoldPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPayoutHoldPlanStore) Remove(code string) bool {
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

func (m *MemoryLenientPayoutHoldPlanStore) List() []*LenientPayoutHoldPlan {
	out := []*LenientPayoutHoldPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPayoutHoldPlanStore() LenientPayoutHoldPlanStore {
	return &MemoryLenientPayoutHoldPlanStore{Items: map[string]*LenientPayoutHoldPlan{}, Order: []string{}}
}

// CachedLenientPayoutHoldPlanStore serves reads from a short-lived cache in front of another store.
type CachedLenientPayoutHoldPlanStore struct {
	Inner  LenientPayoutHoldPlanStore
	Cache  *cache.TTLCache[*LenientPayoutHoldPlan]
	Hits   int
	Misses int
}

var _ LenientPayoutHoldPlanStore = (*CachedLenientPayoutHoldPlanStore)(nil)

func (c *CachedLenientPayoutHoldPlanStore) Find(code string) (*LenientPayoutHoldPlan, bool) {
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

func (c *CachedLenientPayoutHoldPlanStore) Save(item *LenientPayoutHoldPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPayoutHoldPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPayoutHoldPlanStore) List() []*LenientPayoutHoldPlan {
	return c.Inner.List()
}

func NewCachedLenientPayoutHoldPlanStore(inner LenientPayoutHoldPlanStore, ttl int, clockValue clock.Clock) LenientPayoutHoldPlanStore {
	return &CachedLenientPayoutHoldPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPayoutHoldPlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPayoutHoldPlanQuery selects lenient payout hold plans. Empty fields match all.
type LenientPayoutHoldPlanQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (l *LenientPayoutHoldPlanQuery) Matches(item *LenientPayoutHoldPlan) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Rate < l.MinRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPayoutHoldPlanQuery) Apply(items []*LenientPayoutHoldPlan) []*LenientPayoutHoldPlan {
	matched := collections.Filter(items, func(candidate *LenientPayoutHoldPlan) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPayoutHoldPlans(store LenientPayoutHoldPlanStore, query *LenientPayoutHoldPlanQuery) []*LenientPayoutHoldPlan {
	return query.Apply(store.List())
}

// LenientPayoutHoldPlanAdjuster is one step of the lenient payout hold plan calculation.
type LenientPayoutHoldPlanAdjuster interface {
	Describe() string
	Adjust(item *LenientPayoutHoldPlan, value float64) float64
}

type PercentLenientPayoutHoldPlanAdjuster struct {
	Percent float64
}

var _ LenientPayoutHoldPlanAdjuster = (*PercentLenientPayoutHoldPlanAdjuster)(nil)

func (p *PercentLenientPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientPayoutHoldPlanAdjuster) Adjust(item *LenientPayoutHoldPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLenientPayoutHoldPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientPayoutHoldPlanAdjuster = (*FlaggedLenientPayoutHoldPlanAdjuster)(nil)

func (f *FlaggedLenientPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientPayoutHoldPlanAdjuster) Adjust(item *LenientPayoutHoldPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLenientPayoutHoldPlanAdjuster struct {
	Cap float64
}

var _ LenientPayoutHoldPlanAdjuster = (*CapLenientPayoutHoldPlanAdjuster)(nil)

func (c *CapLenientPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientPayoutHoldPlanAdjuster) Adjust(item *LenientPayoutHoldPlan, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLenientPayoutHoldPlanAdjuster struct {
	Minimum float64
}

var _ LenientPayoutHoldPlanAdjuster = (*MinimumLenientPayoutHoldPlanAdjuster)(nil)

func (m *MinimumLenientPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientPayoutHoldPlanAdjuster) Adjust(item *LenientPayoutHoldPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredLenientPayoutHoldPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientPayoutHoldPlanAdjuster = (*TieredLenientPayoutHoldPlanAdjuster)(nil)

func (tlphpa *TieredLenientPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlphpa.Bounds))
}

func (tlphpa *TieredLenientPayoutHoldPlanAdjuster) Adjust(item *LenientPayoutHoldPlan, value float64) float64 {
	for index := range len(tlphpa.Bounds) {
		if value <= tlphpa.Bounds[index] && index < len(tlphpa.Rates) {
			return value * tlphpa.Rates[index]
		}
	}
	return value
}

// LenientPayoutHoldPlanEngine runs the lenient payout hold plan steps in order and keeps a trace of each.
type LenientPayoutHoldPlanEngine struct {
	Steps   []LenientPayoutHoldPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPayoutHoldPlanEngine) Run(item *LenientPayoutHoldPlan) float64 {
	current := item.NetExposure()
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

func (l *LenientPayoutHoldPlanEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPayoutHoldPlanEngine) EvaluateAll(items []*LenientPayoutHoldPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientPayoutHoldPlanEngine(flagsValue *flags.Registry) *LenientPayoutHoldPlanEngine {
	return &LenientPayoutHoldPlanEngine{
		Steps: []LenientPayoutHoldPlanAdjuster{
			&PercentLenientPayoutHoldPlanAdjuster{Percent: -8.4},
			&FlaggedLenientPayoutHoldPlanAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-payout-hold-plan-seasonal",
				Percent: 7.0,
			},
			&CapLenientPayoutHoldPlanAdjuster{Cap: 37614.0},
			&MinimumLenientPayoutHoldPlanAdjuster{Minimum: 46.7},
			&TieredLenientPayoutHoldPlanAdjuster{
				Bounds: []float64{2622.0, 4443.0},
				Rates:  []float64{0.83, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 26089.1,
	}
}

// LenientPayoutHoldPlanView how screens and exports show a lenient payout hold plan.
type LenientPayoutHoldPlanView struct {
	Code          string
	Title         string
	ReorderPoint  string
	Rate          string
	UpdatedAtText string
	OwnerID       string
	Attempts      string
	MarginText    string
	Aisle         string
	Minimum       string
	StatusLabel   string
}

func ToLenientPayoutHoldPlanView(item *LenientPayoutHoldPlan) *LenientPayoutHoldPlanView {
	return &LenientPayoutHoldPlanView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 40),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		OwnerID:       text.Truncate(item.OwnerID, 80),
		Attempts:      strconv.Itoa(item.Attempts),
		MarginText:    strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Aisle:         item.Aisle,
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPayoutHoldPlanViews(items []*LenientPayoutHoldPlan) []*LenientPayoutHoldPlanView {
	views := []*LenientPayoutHoldPlanView{}
	for _, item := range items {
		views = append(views, ToLenientPayoutHoldPlanView(item))
	}
	return views
}

func SumLenientPayoutHoldPlanView(view *LenientPayoutHoldPlanView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedReorderPoint) + parsedRate + float64(parsedUpdatedAt), nil
}

// LenientPayoutHoldPlanReport totals of lenient payout hold plans by title.
type LenientPayoutHoldPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientPayoutHoldPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientPayoutHoldPlanReport) Render() string {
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

func BuildLenientPayoutHoldPlanReport(title string, items []*LenientPayoutHoldPlan, clockValue clock.Clock) *LenientPayoutHoldPlanReport {
	groups := collections.GroupBy(items, func(entry *LenientPayoutHoldPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientPayoutHoldPlan) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientPayoutHoldPlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientPayoutHoldPlanService moves lenient payout hold plans through their life cycle and keeps a journal
// of what it did.
type LenientPayoutHoldPlanService struct {
	Store     LenientPayoutHoldPlanStore
	Validator *LenientPayoutHoldPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientPayoutHoldPlanEngine
}

func (l *LenientPayoutHoldPlanService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientPayoutHoldPlanService) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient payout hold plan %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientPayoutHoldPlanStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LenientPayoutHoldPlanService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient payout hold plan %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientPayoutHoldPlanStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LenientPayoutHoldPlanService) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient payout hold plan %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientPayoutHoldPlanService) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewLenientPayoutHoldPlanService(store LenientPayoutHoldPlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *LenientPayoutHoldPlanService {
	return &LenientPayoutHoldPlanService{
		Store:     store,
		Validator: DefaultLenientPayoutHoldPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientPayoutHoldPlanEngine(flagsValue),
	}
}

// ClassifyLenientPayoutHoldPlan names the band a lenient payout hold plan score falls in.
func ClassifyLenientPayoutHoldPlan(score float64) string {
	if score < 34.6 {
		return "watch"
	}
	if score < 45.7 {
		return "elevated"
	}
	if score < 80.3 {
		return "low"
	}
	return "minimal"
}

func LenientPayoutHoldPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeLenientPayoutHoldPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
