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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedDemandScheduleStatus where a weighted demand schedule is in its life cycle.
type WeightedDemandScheduleStatus string

const (
	WeightedDemandScheduleStatusRequested WeightedDemandScheduleStatus = "requested"
	WeightedDemandScheduleStatusGranted   WeightedDemandScheduleStatus = "granted"
	WeightedDemandScheduleStatusRevoked   WeightedDemandScheduleStatus = "revoked"
	WeightedDemandScheduleStatusExpired   WeightedDemandScheduleStatus = "expired"
)

// WeightedDemandSchedule is a weighted demand schedule as the demand team keeps it.
type WeightedDemandSchedule struct {
	Code     string
	Title    string
	Region   string
	Currency string
	SKU      string
	Country  string
	Amount   float64
	Status   WeightedDemandScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedDemandSchedule) IsTerminal() bool {
	switch w.Status {
	case WeightedDemandScheduleStatusExpired:
		return true
	}
	return false
}

func (w *WeightedDemandSchedule) CanMoveTo(next WeightedDemandScheduleStatus) bool {
	switch w.Status {
	case WeightedDemandScheduleStatusRequested:
		switch next {
		case WeightedDemandScheduleStatusGranted:
			return true
		}
		return false
	case WeightedDemandScheduleStatusGranted:
		return next == WeightedDemandScheduleStatusRevoked || next == WeightedDemandScheduleStatusExpired
	case WeightedDemandScheduleStatusRevoked:
		switch next {
		case WeightedDemandScheduleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedDemandSchedule) MoveTo(next WeightedDemandScheduleStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted demand schedule %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedDemandSchedule) Label() string {
	return fmt.Sprintf("%v %v", "weighted demand schedule", w.Code)
}

func (w *WeightedDemandSchedule) MeasuredValue() float64 {
	return w.Amount
}

func (w *WeightedDemandSchedule) Copy() *WeightedDemandSchedule {
	return &WeightedDemandSchedule{
		Code:     w.Code,
		Title:    w.Title,
		Region:   w.Region,
		Currency: w.Currency,
		SKU:      w.SKU,
		Country:  w.Country,
		Amount:   w.Amount,
		Status:   w.Status,
	}
}

func (w *WeightedDemandSchedule) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWeightedDemandSchedule starts a weighted demand schedule in status requested.
func NewWeightedDemandSchedule(code string, title string) *WeightedDemandSchedule {
	return &WeightedDemandSchedule{
		Code:     code,
		Title:    title,
		Region:   "",
		Currency: "",
		SKU:      "",
		Country:  "",
		Amount:   0.0,
		Status:   WeightedDemandScheduleStatusRequested,
	}
}

// WeightedDemandScheduleRule is a rule a weighted demand schedule must pass. Check returns its problems, or
// none.
type WeightedDemandScheduleRule interface {
	Check(item *WeightedDemandSchedule) []string
}

type WeightedDemandScheduleRequiredCurrencyRule struct {
	Message string
}

var _ WeightedDemandScheduleRule = (*WeightedDemandScheduleRequiredCurrencyRule)(nil)

func (w *WeightedDemandScheduleRequiredCurrencyRule) Check(item *WeightedDemandSchedule) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedDemandScheduleAllowedRegionRule struct {
	Allowed []string
}

var _ WeightedDemandScheduleRule = (*WeightedDemandScheduleAllowedRegionRule)(nil)

func (w *WeightedDemandScheduleAllowedRegionRule) Check(item *WeightedDemandSchedule) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is expired", item.Region)}
	}
	return []string{}
}

type WeightedDemandScheduleRequiredTitleRule struct {
	Message string
}

var _ WeightedDemandScheduleRule = (*WeightedDemandScheduleRequiredTitleRule)(nil)

func (w *WeightedDemandScheduleRequiredTitleRule) Check(item *WeightedDemandSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedDemandScheduleValidator runs every rule of a weighted demand schedule.
type WeightedDemandScheduleValidator struct {
	Rules []WeightedDemandScheduleRule
}

func (w *WeightedDemandScheduleValidator) Validate(item *WeightedDemandSchedule) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedDemandScheduleValidator) RequireValid(item *WeightedDemandSchedule) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedDemandScheduleValidator) ValidateAll(items []*WeightedDemandSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedDemandScheduleValidator() *WeightedDemandScheduleValidator {
	return &WeightedDemandScheduleValidator{
		Rules: []WeightedDemandScheduleRule{
			&WeightedDemandScheduleRequiredCurrencyRule{Message: "weighted demand schedule needs this field"},
			&WeightedDemandScheduleAllowedRegionRule{Allowed: []string{"lenient", "global", "scheduled"}},
			&WeightedDemandScheduleRequiredTitleRule{Message: "weighted demand schedule needs this field"},
		},
	}
}

// WeightedDemandScheduleStore keeps weighted demand schedules by code.
type WeightedDemandScheduleStore interface {
	Find(code string) (*WeightedDemandSchedule, bool)
	Save(item *WeightedDemandSchedule)
	Remove(code string) bool
	List() []*WeightedDemandSchedule
}

// MemoryWeightedDemandScheduleStore keeps records in memory, in the order they were first saved.
type MemoryWeightedDemandScheduleStore struct {
	Items map[string]*WeightedDemandSchedule
	Order []string
}

var _ WeightedDemandScheduleStore = (*MemoryWeightedDemandScheduleStore)(nil)

func (m *MemoryWeightedDemandScheduleStore) Find(code string) (*WeightedDemandSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedDemandScheduleStore) Save(item *WeightedDemandSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedDemandScheduleStore) Remove(code string) bool {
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

func (m *MemoryWeightedDemandScheduleStore) List() []*WeightedDemandSchedule {
	out := []*WeightedDemandSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedDemandScheduleStore() WeightedDemandScheduleStore {
	return &MemoryWeightedDemandScheduleStore{Items: map[string]*WeightedDemandSchedule{}, Order: []string{}}
}

// CachedWeightedDemandScheduleStore serves reads from a short-lived cache in front of another store.
type CachedWeightedDemandScheduleStore struct {
	Inner  WeightedDemandScheduleStore
	Cache  *cache.TTLCache[*WeightedDemandSchedule]
	Hits   int
	Misses int
}

var _ WeightedDemandScheduleStore = (*CachedWeightedDemandScheduleStore)(nil)

func (c *CachedWeightedDemandScheduleStore) Find(code string) (*WeightedDemandSchedule, bool) {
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

func (c *CachedWeightedDemandScheduleStore) Save(item *WeightedDemandSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedDemandScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedDemandScheduleStore) List() []*WeightedDemandSchedule {
	return c.Inner.List()
}

func NewCachedWeightedDemandScheduleStore(inner WeightedDemandScheduleStore, ttl int, clockValue clock.Clock) WeightedDemandScheduleStore {
	return &CachedWeightedDemandScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedDemandSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedDemandScheduleQuery selects weighted demand schedules. Empty fields match all.
type WeightedDemandScheduleQuery struct {
	Region    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (w *WeightedDemandScheduleQuery) Matches(item *WeightedDemandSchedule) bool {
	if w.Region != "" && text.Normalize(item.Region) != text.Normalize(w.Region) {
		return false
	}
	if item.Amount < w.MinAmount {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedDemandScheduleQuery) Apply(items []*WeightedDemandSchedule) []*WeightedDemandSchedule {
	matched := collections.Filter(items, func(candidate *WeightedDemandSchedule) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedDemandSchedules(store WeightedDemandScheduleStore, query *WeightedDemandScheduleQuery) []*WeightedDemandSchedule {
	return query.Apply(store.List())
}

// WeightedDemandScheduleModifier is one step of the weighted demand schedule calculation.
type WeightedDemandScheduleModifier interface {
	Describe() string
	Adjust(item *WeightedDemandSchedule, value float64) float64
}

type RegionWeightedDemandScheduleAdjuster struct {
	Factors map[string]float64
}

var _ WeightedDemandScheduleModifier = (*RegionWeightedDemandScheduleAdjuster)(nil)

func (r *RegionWeightedDemandScheduleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionWeightedDemandScheduleAdjuster) Adjust(item *WeightedDemandSchedule, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentWeightedDemandScheduleAdjuster struct {
	Percent float64
}

var _ WeightedDemandScheduleModifier = (*PercentWeightedDemandScheduleAdjuster)(nil)

func (p *PercentWeightedDemandScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedDemandScheduleAdjuster) Adjust(item *WeightedDemandSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedDemandScheduleAdjuster struct {
	Step float64
}

var _ WeightedDemandScheduleModifier = (*RoundingWeightedDemandScheduleAdjuster)(nil)

func (r *RoundingWeightedDemandScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedDemandScheduleAdjuster) Adjust(item *WeightedDemandSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WeightedDemandScheduleEngine runs the weighted demand schedule steps in order and keeps a trace of each.
type WeightedDemandScheduleEngine struct {
	Steps   []WeightedDemandScheduleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedDemandScheduleEngine) Run(item *WeightedDemandSchedule) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedDemandScheduleEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedDemandScheduleEngine) EvaluateAll(items []*WeightedDemandSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWeightedDemandScheduleEngine() *WeightedDemandScheduleEngine {
	return &WeightedDemandScheduleEngine{
		Steps: []WeightedDemandScheduleModifier{
			&RegionWeightedDemandScheduleAdjuster{
				Factors: map[string]float64{"central": 1.14, "retail": 1.18, "online": 1.14},
			},
			&PercentWeightedDemandScheduleAdjuster{Percent: 2.2},
			&RoundingWeightedDemandScheduleAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 73037.0,
	}
}

// WeightedDemandScheduleView how screens and exports show a weighted demand schedule.
type WeightedDemandScheduleView struct {
	Code        string
	Title       string
	RegionText  string
	Currency    string
	SKU         string
	CountryText string
	Amount      string
	StatusLabel string
}

func ToWeightedDemandScheduleView(item *WeightedDemandSchedule) *WeightedDemandScheduleView {
	return &WeightedDemandScheduleView{
		Code:        item.Code,
		Title:       item.Title,
		RegionText:  item.Region,
		Currency:    text.Truncate(item.Currency, 120),
		SKU:         text.Truncate(item.SKU, 40),
		CountryText: item.Country,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedDemandScheduleViews(items []*WeightedDemandSchedule) []*WeightedDemandScheduleView {
	views := []*WeightedDemandScheduleView{}
	for _, item := range items {
		views = append(views, ToWeightedDemandScheduleView(item))
	}
	return views
}

func SumWeightedDemandScheduleView(view *WeightedDemandScheduleView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// WeightedDemandScheduleReport totals of weighted demand schedules by region.
type WeightedDemandScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedDemandScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedDemandScheduleReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedDemandScheduleReport(title string, items []*WeightedDemandSchedule, clockValue clock.Clock) *WeightedDemandScheduleReport {
	groups := collections.GroupBy(items, func(entry *WeightedDemandSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedDemandSchedule) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedDemandScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedDemandScheduleWorkflow moves weighted demand schedules through their life cycle and keeps a journal
// of what it did.
type WeightedDemandScheduleWorkflow struct {
	Store     WeightedDemandScheduleStore
	Validator *WeightedDemandScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedDemandScheduleEngine
}

func (w *WeightedDemandScheduleWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedDemandScheduleWorkflow) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted demand schedule %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedDemandScheduleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WeightedDemandScheduleWorkflow) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted demand schedule %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedDemandScheduleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WeightedDemandScheduleWorkflow) Quote(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted demand schedule %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedDemandScheduleWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedDemandScheduleWorkflow(store WeightedDemandScheduleStore, clockValue clock.Clock) *WeightedDemandScheduleWorkflow {
	return &WeightedDemandScheduleWorkflow{
		Store:     store,
		Validator: DefaultWeightedDemandScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedDemandScheduleEngine(),
	}
}

func WeightedDemandScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergeWeightedDemandScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyWeightedDemandSchedule names the band a weighted demand schedule score falls in.
func ClassifyWeightedDemandSchedule(score float64) string {
	if score < 9.6 {
		return "medium"
	}
	if score < 38.3 {
		return "elevated"
	}
	if score < 95.1 {
		return "minimal"
	}
	return "watch"
}

// ProbeWeightedDemandSchedule runs the default retry policy against a probe that succeeds late.
func ProbeWeightedDemandSchedule() int {
	policy := retry.DefaultPolicy("weighted-demand-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
