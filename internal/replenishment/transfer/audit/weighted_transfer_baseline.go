package audit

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedTransferBaselineStatus where a weighted transfer baseline is in its life cycle.
type WeightedTransferBaselineStatus string

const (
	WeightedTransferBaselineStatusProposed  WeightedTransferBaselineStatus = "proposed"
	WeightedTransferBaselineStatusApproved  WeightedTransferBaselineStatus = "approved"
	WeightedTransferBaselineStatusRejected  WeightedTransferBaselineStatus = "rejected"
	WeightedTransferBaselineStatusWithdrawn WeightedTransferBaselineStatus = "withdrawn"
)

// WeightedTransferBaseline is a weighted transfer baseline. Its code is unique within a tenant.
type WeightedTransferBaseline struct {
	Code            string
	Name            string
	Discount        float64
	StartsAt        int
	Summary         string
	DurationMinutes int
	VendorID        string
	Timezone        string
	ListPrice       float64
	StoreID         string
	Status          WeightedTransferBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedTransferBaseline) IsTerminal() bool {
	switch w.Status {
	case WeightedTransferBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedTransferBaseline) CanMoveTo(next WeightedTransferBaselineStatus) bool {
	switch w.Status {
	case WeightedTransferBaselineStatusProposed:
		return next == WeightedTransferBaselineStatusWithdrawn
	case WeightedTransferBaselineStatusApproved:
		return next == WeightedTransferBaselineStatusRejected
	case WeightedTransferBaselineStatusRejected:
		return next == WeightedTransferBaselineStatusWithdrawn
	}
	return false
}

func (w *WeightedTransferBaseline) MoveTo(next WeightedTransferBaselineStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted transfer baseline %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.StartsAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedTransferBaseline) Label() string {
	return fmt.Sprintf("%v %v", "weighted transfer baseline", w.Code)
}

func (w *WeightedTransferBaseline) NetTotal() float64 {
	return math.Round((w.Discount-float64(w.DurationMinutes))*100) / 100
}

func (w *WeightedTransferBaseline) Copy() *WeightedTransferBaseline {
	return &WeightedTransferBaseline{
		Code:            w.Code,
		Name:            w.Name,
		Discount:        w.Discount,
		StartsAt:        w.StartsAt,
		Summary:         w.Summary,
		DurationMinutes: w.DurationMinutes,
		VendorID:        w.VendorID,
		Timezone:        w.Timezone,
		ListPrice:       w.ListPrice,
		StoreID:         w.StoreID,
		Status:          w.Status,
	}
}

func (w *WeightedTransferBaseline) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedTransferBaseline starts a weighted transfer baseline in status proposed.
func NewWeightedTransferBaseline(code string, name string) *WeightedTransferBaseline {
	return &WeightedTransferBaseline{
		Code:            code,
		Name:            name,
		Discount:        0.0,
		StartsAt:        0,
		Summary:         "",
		DurationMinutes: 0,
		VendorID:        "",
		Timezone:        "",
		ListPrice:       0.0,
		StoreID:         "",
		Status:          WeightedTransferBaselineStatusProposed,
	}
}

// WeightedTransferBaselineRule is a rule a weighted transfer baseline must pass. Check returns its problems,
// or none.
type WeightedTransferBaselineRule interface {
	Check(item *WeightedTransferBaseline) []string
}

type WeightedTransferBaselineDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedTransferBaselineRule = (*WeightedTransferBaselineDiscountRangeRule)(nil)

func (w *WeightedTransferBaselineDiscountRangeRule) Check(item *WeightedTransferBaseline) []string {
	value := item.Discount
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedTransferBaselineRequiredNameRule struct {
	Message string
}

var _ WeightedTransferBaselineRule = (*WeightedTransferBaselineRequiredNameRule)(nil)

func (w *WeightedTransferBaselineRequiredNameRule) Check(item *WeightedTransferBaseline) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedTransferBaselineRequiredSummaryRule struct {
	Message string
}

var _ WeightedTransferBaselineRule = (*WeightedTransferBaselineRequiredSummaryRule)(nil)

func (w *WeightedTransferBaselineRequiredSummaryRule) Check(item *WeightedTransferBaseline) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedTransferBaselineStartsAtRangeRule struct {
	Min int
	Max int
}

var _ WeightedTransferBaselineRule = (*WeightedTransferBaselineStartsAtRangeRule)(nil)

func (w *WeightedTransferBaselineStartsAtRangeRule) Check(item *WeightedTransferBaseline) []string {
	value := item.StartsAt
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedTransferBaselineValidator runs every rule of a weighted transfer baseline.
type WeightedTransferBaselineValidator struct {
	Rules []WeightedTransferBaselineRule
}

func (w *WeightedTransferBaselineValidator) Validate(item *WeightedTransferBaseline) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedTransferBaselineValidator) RequireValid(item *WeightedTransferBaseline) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedTransferBaselineValidator) ValidateAll(items []*WeightedTransferBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedTransferBaselineValidator() *WeightedTransferBaselineValidator {
	return &WeightedTransferBaselineValidator{
		Rules: []WeightedTransferBaselineRule{
			&WeightedTransferBaselineDiscountRangeRule{Min: 4.8, Max: 4378.2},
			&WeightedTransferBaselineRequiredNameRule{Message: "weighted transfer baseline needs an entry"},
			&WeightedTransferBaselineRequiredSummaryRule{Message: "weighted transfer baseline needs this field"},
			&WeightedTransferBaselineStartsAtRangeRule{Min: 64, Max: 64},
		},
	}
}

// WeightedTransferBaselineStore keeps weighted transfer baselines by code.
type WeightedTransferBaselineStore interface {
	Find(code string) (*WeightedTransferBaseline, bool)
	Save(item *WeightedTransferBaseline)
	Remove(code string) bool
	List() []*WeightedTransferBaseline
}

// MemoryWeightedTransferBaselineStore keeps records in memory, in the order they were first saved.
type MemoryWeightedTransferBaselineStore struct {
	Items map[string]*WeightedTransferBaseline
	Order []string
}

var _ WeightedTransferBaselineStore = (*MemoryWeightedTransferBaselineStore)(nil)

func (m *MemoryWeightedTransferBaselineStore) Find(code string) (*WeightedTransferBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedTransferBaselineStore) Save(item *WeightedTransferBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedTransferBaselineStore) Remove(code string) bool {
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

func (m *MemoryWeightedTransferBaselineStore) List() []*WeightedTransferBaseline {
	out := []*WeightedTransferBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedTransferBaselineStore() WeightedTransferBaselineStore {
	return &MemoryWeightedTransferBaselineStore{
		Items: map[string]*WeightedTransferBaseline{},
		Order: []string{},
	}
}

// CachedWeightedTransferBaselineStore serves reads from a short-lived cache in front of another store.
type CachedWeightedTransferBaselineStore struct {
	Inner  WeightedTransferBaselineStore
	Cache  *cache.TTLCache[*WeightedTransferBaseline]
	Hits   int
	Misses int
}

var _ WeightedTransferBaselineStore = (*CachedWeightedTransferBaselineStore)(nil)

func (c *CachedWeightedTransferBaselineStore) Find(code string) (*WeightedTransferBaseline, bool) {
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

func (c *CachedWeightedTransferBaselineStore) Save(item *WeightedTransferBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedTransferBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedTransferBaselineStore) List() []*WeightedTransferBaseline {
	return c.Inner.List()
}

func NewCachedWeightedTransferBaselineStore(inner WeightedTransferBaselineStore, ttl int, clockValue clock.Clock) WeightedTransferBaselineStore {
	return &CachedWeightedTransferBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedTransferBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedTransferBaselineQuery selects weighted transfer baselines. Empty fields match all.
type WeightedTransferBaselineQuery struct {
	Name         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (w *WeightedTransferBaselineQuery) Matches(item *WeightedTransferBaseline) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.ListPrice < w.MinListPrice {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedTransferBaselineQuery) Apply(items []*WeightedTransferBaseline) []*WeightedTransferBaseline {
	matched := collections.Filter(items, func(candidate *WeightedTransferBaseline) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedTransferBaselines(store WeightedTransferBaselineStore, query *WeightedTransferBaselineQuery) []*WeightedTransferBaseline {
	return query.Apply(store.List())
}

// WeightedTransferBaselineStep is one step of the weighted transfer baseline calculation.
type WeightedTransferBaselineStep interface {
	Describe() string
	Adjust(item *WeightedTransferBaseline, value float64) float64
}

type MinimumWeightedTransferBaselineAdjuster struct {
	Minimum float64
}

var _ WeightedTransferBaselineStep = (*MinimumWeightedTransferBaselineAdjuster)(nil)

func (m *MinimumWeightedTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedTransferBaselineAdjuster) Adjust(item *WeightedTransferBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingWeightedTransferBaselineAdjuster struct {
	Step float64
}

var _ WeightedTransferBaselineStep = (*RoundingWeightedTransferBaselineAdjuster)(nil)

func (r *RoundingWeightedTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedTransferBaselineAdjuster) Adjust(item *WeightedTransferBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredWeightedTransferBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedTransferBaselineStep = (*TieredWeightedTransferBaselineAdjuster)(nil)

func (twtba *TieredWeightedTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twtba.Bounds))
}

func (twtba *TieredWeightedTransferBaselineAdjuster) Adjust(item *WeightedTransferBaseline, value float64) float64 {
	for index := range len(twtba.Bounds) {
		if value <= twtba.Bounds[index] && index < len(twtba.Rates) {
			return value * twtba.Rates[index]
		}
	}
	return value
}

// WeightedTransferBaselineEngine runs the weighted transfer baseline steps in order and keeps a trace of
// each.
type WeightedTransferBaselineEngine struct {
	Steps   []WeightedTransferBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedTransferBaselineEngine) Evaluate(item *WeightedTransferBaseline) float64 {
	current := item.NetTotal()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedTransferBaselineEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedTransferBaselineEngine) EvaluateAll(items []*WeightedTransferBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedTransferBaselineEngine() *WeightedTransferBaselineEngine {
	return &WeightedTransferBaselineEngine{
		Steps: []WeightedTransferBaselineStep{
			&MinimumWeightedTransferBaselineAdjuster{Minimum: 0.1},
			&RoundingWeightedTransferBaselineAdjuster{Step: 0.5},
			&TieredWeightedTransferBaselineAdjuster{
				Bounds: []float64{5046.0, 6779.0},
				Rates:  []float64{1.14, 0.94},
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 73228.8,
	}
}

// WeightedTransferBaselineView how screens and exports show a weighted transfer baseline.
type WeightedTransferBaselineView struct {
	Code            string
	Name            string
	Discount        string
	StartsAt        string
	Summary         string
	DurationMinutes string
	VendorID        string
	Timezone        string
	ListPrice       string
	StoreID         string
	StatusLabel     string
}

func ToWeightedTransferBaselineView(item *WeightedTransferBaseline) *WeightedTransferBaselineView {
	return &WeightedTransferBaselineView{
		Code:            text.Truncate(item.Code, 80),
		Name:            item.Name,
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StartsAt:        strconv.Itoa(item.StartsAt),
		Summary:         text.Truncate(item.Summary, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		VendorID:        item.VendorID,
		Timezone:        item.Timezone,
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StoreID:         item.StoreID,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedTransferBaselineViews(items []*WeightedTransferBaseline) []*WeightedTransferBaselineView {
	views := []*WeightedTransferBaselineView{}
	for _, item := range items {
		views = append(views, ToWeightedTransferBaselineView(item))
	}
	return views
}

func SumWeightedTransferBaselineView(view *WeightedTransferBaselineView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedDiscount + float64(parsedStartsAt) + float64(parsedDurationMinutes), nil
}

// WeightedTransferBaselineReport totals of weighted transfer baselines by name.
type WeightedTransferBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedTransferBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedTransferBaselineReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"name", "count", "total", "share"})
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

func BuildWeightedTransferBaselineReport(title string, items []*WeightedTransferBaseline, clockValue clock.Clock) *WeightedTransferBaselineReport {
	groups := collections.GroupBy(items, func(entry *WeightedTransferBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedTransferBaseline) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedTransferBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedTransferBaselineService moves weighted transfer baselines through their life cycle and keeps a
// journal of what it did.
type WeightedTransferBaselineService struct {
	Store     WeightedTransferBaselineStore
	Validator *WeightedTransferBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedTransferBaselineEngine
}

func (w *WeightedTransferBaselineService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedTransferBaselineService) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted transfer baseline %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedTransferBaselineStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedTransferBaselineService) Close(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted transfer baseline %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedTransferBaselineStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedTransferBaselineService) Quote(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted transfer baseline %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedTransferBaselineService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewWeightedTransferBaselineService(store WeightedTransferBaselineStore, clockValue clock.Clock) *WeightedTransferBaselineService {
	return &WeightedTransferBaselineService{
		Store:     store,
		Validator: DefaultWeightedTransferBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedTransferBaselineEngine(),
	}
}

func MergeWeightedTransferBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyWeightedTransferBaseline names the band a weighted transfer baseline score falls in.
func ClassifyWeightedTransferBaseline(score float64) string {
	if score < 56.0 {
		return "critical"
	}
	if score < 57.6 {
		return "minimal"
	}
	if score < 86.5 {
		return "medium"
	}
	return "low"
}
