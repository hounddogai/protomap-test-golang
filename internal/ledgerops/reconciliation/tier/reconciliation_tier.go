// Package tier holds the reconciliation tier records of ledgerops's reconciliation work, and the rules,
// stores, and calculations around them.
package tier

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

// ReconciliationTierStatus where a reconciliation tier is in its life cycle.
type ReconciliationTierStatus string

const (
	ReconciliationTierStatusOpen     ReconciliationTierStatus = "open"
	ReconciliationTierStatusInReview ReconciliationTierStatus = "in_review"
	ReconciliationTierStatusResolved ReconciliationTierStatus = "resolved"
	ReconciliationTierStatusReopened ReconciliationTierStatus = "reopened"
	ReconciliationTierStatusArchived ReconciliationTierStatus = "archived"
)

// ReconciliationTier is a reconciliation tier as the reconciliation team keeps it.
type ReconciliationTier struct {
	Code         string
	Label        string
	Title        string
	Score        float64
	MarginRate   float64
	DiscountRate float64
	BasketSize   int
	Approved     bool
	Summary      string
	ExpiresAt    int
	FloorValue   float64
	Status       ReconciliationTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationTier) IsTerminal() bool {
	switch r.Status {
	case ReconciliationTierStatusArchived:
		return true
	}
	return false
}

func (r *ReconciliationTier) CanMoveTo(next ReconciliationTierStatus) bool {
	switch r.Status {
	case ReconciliationTierStatusOpen:
		switch next {
		case ReconciliationTierStatusResolved, ReconciliationTierStatusReopened:
			return true
		}
		return false
	case ReconciliationTierStatusInReview:
		return next == ReconciliationTierStatusReopened
	case ReconciliationTierStatusResolved:
		return next == ReconciliationTierStatusReopened || next == ReconciliationTierStatusArchived
	case ReconciliationTierStatusReopened:
		switch next {
		case ReconciliationTierStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationTier) MoveTo(next ReconciliationTierStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation tier %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "reconciliation tier", r.Code)
}

func (r *ReconciliationTier) WeightedVolume() float64 {
	return math.Round((float64(r.ExpiresAt)+r.MarginRate)*100) / 100
}

func (r *ReconciliationTier) Copy() *ReconciliationTier {
	return &ReconciliationTier{
		Code:         r.Code,
		Label:        r.Label,
		Title:        r.Title,
		Score:        r.Score,
		MarginRate:   r.MarginRate,
		DiscountRate: r.DiscountRate,
		BasketSize:   r.BasketSize,
		Approved:     r.Approved,
		Summary:      r.Summary,
		ExpiresAt:    r.ExpiresAt,
		FloorValue:   r.FloorValue,
		Status:       r.Status,
	}
}

func (r *ReconciliationTier) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewReconciliationTier starts a reconciliation tier in status open.
func NewReconciliationTier(code string, label string) *ReconciliationTier {
	return &ReconciliationTier{
		Code:         code,
		Label:        label,
		Title:        "",
		Score:        0.0,
		MarginRate:   0.0,
		DiscountRate: 0.0,
		BasketSize:   0,
		Approved:     false,
		Summary:      "",
		ExpiresAt:    0,
		FloorValue:   0.0,
		Status:       ReconciliationTierStatusOpen,
	}
}

// ReconciliationTierRule is a rule a reconciliation tier must pass. Check returns its problems, or none.
type ReconciliationTierRule interface {
	Check(item *ReconciliationTier) []string
}

type ReconciliationTierBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationTierRule = (*ReconciliationTierBasketSizeRangeRule)(nil)

func (r *ReconciliationTierBasketSizeRangeRule) Check(item *ReconciliationTier) []string {
	value := item.BasketSize
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationTierRequiredCodeRule struct {
	Message string
}

var _ ReconciliationTierRule = (*ReconciliationTierRequiredCodeRule)(nil)

func (r *ReconciliationTierRequiredCodeRule) Check(item *ReconciliationTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationTierApprovedGuardRule struct {
	Limit float64
}

var _ ReconciliationTierRule = (*ReconciliationTierApprovedGuardRule)(nil)

func (r *ReconciliationTierApprovedGuardRule) Check(item *ReconciliationTier) []string {
	if item.Approved && item.Score > r.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while approved", item.Score, r.Limit)}
	}
	return []string{}
}

type ReconciliationTierAllowedCodeRule struct {
	Allowed []string
}

var _ ReconciliationTierRule = (*ReconciliationTierAllowedCodeRule)(nil)

func (r *ReconciliationTierAllowedCodeRule) Check(item *ReconciliationTier) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

// ReconciliationTierValidator runs every rule of a reconciliation tier.
type ReconciliationTierValidator struct {
	Rules []ReconciliationTierRule
}

func (r *ReconciliationTierValidator) Validate(item *ReconciliationTier) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationTierValidator) RequireValid(item *ReconciliationTier) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationTierValidator) ValidateAll(items []*ReconciliationTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationTierValidator() *ReconciliationTierValidator {
	return &ReconciliationTierValidator{
		Rules: []ReconciliationTierRule{
			&ReconciliationTierBasketSizeRangeRule{Min: 16, Max: 255},
			&ReconciliationTierRequiredCodeRule{Message: "reconciliation tier needs an entry"},
			&ReconciliationTierApprovedGuardRule{Limit: 8.6},
			&ReconciliationTierAllowedCodeRule{Allowed: []string{"capped"}},
		},
	}
}

// ReconciliationTierStore keeps reconciliation tiers by code.
type ReconciliationTierStore interface {
	Find(code string) (*ReconciliationTier, bool)
	Save(item *ReconciliationTier)
	Remove(code string) bool
	List() []*ReconciliationTier
}

// MemoryReconciliationTierStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationTierStore struct {
	Items map[string]*ReconciliationTier
	Order []string
}

var _ ReconciliationTierStore = (*MemoryReconciliationTierStore)(nil)

func (m *MemoryReconciliationTierStore) Find(code string) (*ReconciliationTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationTierStore) Save(item *ReconciliationTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationTierStore) Remove(code string) bool {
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

func (m *MemoryReconciliationTierStore) List() []*ReconciliationTier {
	out := []*ReconciliationTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationTierStore() ReconciliationTierStore {
	return &MemoryReconciliationTierStore{Items: map[string]*ReconciliationTier{}, Order: []string{}}
}

// CachedReconciliationTierStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationTierStore struct {
	Inner  ReconciliationTierStore
	Cache  *cache.TTLCache[*ReconciliationTier]
	Hits   int
	Misses int
}

var _ ReconciliationTierStore = (*CachedReconciliationTierStore)(nil)

func (c *CachedReconciliationTierStore) Find(code string) (*ReconciliationTier, bool) {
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

func (c *CachedReconciliationTierStore) Save(item *ReconciliationTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationTierStore) List() []*ReconciliationTier {
	return c.Inner.List()
}

func NewCachedReconciliationTierStore(inner ReconciliationTierStore, ttl int, clockValue clock.Clock) ReconciliationTierStore {
	return &CachedReconciliationTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationTierQuery selects reconciliation tiers. Empty fields match all.
type ReconciliationTierQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (r *ReconciliationTierQuery) Matches(item *ReconciliationTier) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.ExpiresAt < r.MinExpiresAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationTierQuery) Apply(items []*ReconciliationTier) []*ReconciliationTier {
	matched := collections.Filter(items, func(candidate *ReconciliationTier) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationTiers(store ReconciliationTierStore, query *ReconciliationTierQuery) []*ReconciliationTier {
	return query.Apply(store.List())
}

// ReconciliationTierFactor is one step of the reconciliation tier calculation.
type ReconciliationTierFactor interface {
	Describe() string
	Adjust(item *ReconciliationTier, value float64) float64
}

type TieredReconciliationTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationTierFactor = (*TieredReconciliationTierAdjuster)(nil)

func (trta *TieredReconciliationTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trta.Bounds))
}

func (trta *TieredReconciliationTierAdjuster) Adjust(item *ReconciliationTier, value float64) float64 {
	for index := range len(trta.Bounds) {
		if value <= trta.Bounds[index] && index < len(trta.Rates) {
			return value * trta.Rates[index]
		}
	}
	return value
}

type RoundingReconciliationTierAdjuster struct {
	Step float64
}

var _ ReconciliationTierFactor = (*RoundingReconciliationTierAdjuster)(nil)

func (r *RoundingReconciliationTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationTierAdjuster) Adjust(item *ReconciliationTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ReconciliationTierBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationTierFactor = (*ReconciliationTierBasketSizeOffsetAdjuster)(nil)

func (r *ReconciliationTierBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", r.Weight)
}

func (r *ReconciliationTierBasketSizeOffsetAdjuster) Adjust(item *ReconciliationTier, value float64) float64 {
	return value + float64(item.BasketSize)*r.Weight
}

type FlaggedReconciliationTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationTierFactor = (*FlaggedReconciliationTierAdjuster)(nil)

func (f *FlaggedReconciliationTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationTierAdjuster) Adjust(item *ReconciliationTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ReconciliationTierEngine runs the reconciliation tier steps in order and keeps a trace of each.
type ReconciliationTierEngine struct {
	Steps   []ReconciliationTierFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationTierEngine) Price(item *ReconciliationTier) float64 {
	current := item.WeightedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *ReconciliationTierEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationTierEngine) EvaluateAll(items []*ReconciliationTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultReconciliationTierEngine(flagsValue *flags.Registry) *ReconciliationTierEngine {
	return &ReconciliationTierEngine{
		Steps: []ReconciliationTierFactor{
			&TieredReconciliationTierAdjuster{
				Bounds: []float64{1557.0, 4777.0, 5366.0, 5383.0},
				Rates:  []float64{1.04, 0.94, 0.99, 0.9},
			},
			&RoundingReconciliationTierAdjuster{Step: 0.05},
			&ReconciliationTierBasketSizeOffsetAdjuster{Weight: 0.22},
			&FlaggedReconciliationTierAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-tier-adaptive",
				Percent: 8.7,
			},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 98429.3,
	}
}

// ReconciliationTierView how screens and exports show a reconciliation tier.
type ReconciliationTierView struct {
	CodeText       string
	LabelText      string
	Title          string
	ScoreText      string
	MarginRateText string
	DiscountRate   string
	BasketSize     string
	Approved       string
	Summary        string
	ExpiresAt      string
	FloorValueText string
	StatusLabel    string
}

func ToReconciliationTierView(item *ReconciliationTier) *ReconciliationTierView {
	return &ReconciliationTierView{
		CodeText:       item.Code,
		LabelText:      item.Label,
		Title:          item.Title,
		ScoreText:      strconv.FormatFloat(item.Score, 'f', 2, 64),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		DiscountRate:   strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		BasketSize:     strconv.Itoa(item.BasketSize),
		Approved:       fmt.Sprintf("%v", item.Approved),
		Summary:        text.Truncate(item.Summary, 120),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationTierViews(items []*ReconciliationTier) []*ReconciliationTierView {
	views := []*ReconciliationTierView{}
	for _, item := range items {
		views = append(views, ToReconciliationTierView(item))
	}
	return views
}

func SumReconciliationTierView(view *ReconciliationTierView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedScore + parsedMarginRate + parsedDiscountRate, nil
}

// ReconciliationTierReport totals of reconciliation tiers by label.
type ReconciliationTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationTierReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationTierReport(title string, items []*ReconciliationTier, clockValue clock.Clock) *ReconciliationTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &ReconciliationTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ReconciliationTierService moves reconciliation tiers through their life cycle and keeps a journal of what
// it did.
type ReconciliationTierService struct {
	Store     ReconciliationTierStore
	Validator *ReconciliationTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationTierEngine
}

func (r *ReconciliationTierService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationTierService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation tier %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationTierStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *ReconciliationTierService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation tier %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationTierStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *ReconciliationTierService) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation tier %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationTierService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationTierService(store ReconciliationTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *ReconciliationTierService {
	return &ReconciliationTierService{
		Store:     store,
		Validator: DefaultReconciliationTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationTierEngine(flagsValue),
	}
}

// NormalizeReconciliationTierCode puts a reconciliation tier code in its canonical RT- form.
func NormalizeReconciliationTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RT-") {
		return clean
	}
	return fmt.Sprintf("RT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeReconciliationTier runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationTier() int {
	policy := retry.DefaultPolicy("reconciliation-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ReconciliationTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
