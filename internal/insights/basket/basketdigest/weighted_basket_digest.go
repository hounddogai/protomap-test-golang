// Package basketdigest holds the weighted basket digest records of insights's basket work, and the rules,
// stores, and calculations around them.
package basketdigest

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

// WeightedBasketDigestStatus where a weighted basket digest is in its life cycle.
type WeightedBasketDigestStatus string

const (
	WeightedBasketDigestStatusOpen     WeightedBasketDigestStatus = "open"
	WeightedBasketDigestStatusInReview WeightedBasketDigestStatus = "in_review"
	WeightedBasketDigestStatusResolved WeightedBasketDigestStatus = "resolved"
	WeightedBasketDigestStatusReopened WeightedBasketDigestStatus = "reopened"
	WeightedBasketDigestStatusArchived WeightedBasketDigestStatus = "archived"
)

// WeightedBasketDigest is one weighted basket digest, with what the planners need to act on it.
type WeightedBasketDigest struct {
	Code     string
	Title    string
	VendorID string
	Attempts int
	Priority int
	Status   WeightedBasketDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedBasketDigest) IsTerminal() bool {
	switch w.Status {
	case WeightedBasketDigestStatusArchived:
		return true
	}
	return false
}

func (w *WeightedBasketDigest) CanMoveTo(next WeightedBasketDigestStatus) bool {
	switch w.Status {
	case WeightedBasketDigestStatusOpen:
		return next == WeightedBasketDigestStatusResolved || next == WeightedBasketDigestStatusArchived
	case WeightedBasketDigestStatusInReview:
		switch next {
		case WeightedBasketDigestStatusArchived:
			return true
		}
		return false
	case WeightedBasketDigestStatusResolved:
		switch next {
		case WeightedBasketDigestStatusArchived:
			return true
		}
		return false
	case WeightedBasketDigestStatusReopened:
		switch next {
		case WeightedBasketDigestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedBasketDigest) MoveTo(next WeightedBasketDigestStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted basket digest %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedBasketDigest) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Title)
}

func (w *WeightedBasketDigest) EffectiveValue() float64 {
	return math.Round((float64(w.Priority)+float64(w.Attempts))*100) / 100
}

func (w *WeightedBasketDigest) Copy() *WeightedBasketDigest {
	return &WeightedBasketDigest{
		Code:     w.Code,
		Title:    w.Title,
		VendorID: w.VendorID,
		Attempts: w.Attempts,
		Priority: w.Priority,
		Status:   w.Status,
	}
}

func (w *WeightedBasketDigest) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedBasketDigest starts a weighted basket digest in status open.
func NewWeightedBasketDigest(code string, title string) *WeightedBasketDigest {
	return &WeightedBasketDigest{
		Code:     code,
		Title:    title,
		VendorID: "",
		Attempts: 0,
		Priority: 0,
		Status:   WeightedBasketDigestStatusOpen,
	}
}

// WeightedBasketDigestRule is a rule a weighted basket digest must pass. Check returns its problems, or none.
type WeightedBasketDigestRule interface {
	Check(item *WeightedBasketDigest) []string
}

type WeightedBasketDigestRequiredTitleRule struct {
	Message string
}

var _ WeightedBasketDigestRule = (*WeightedBasketDigestRequiredTitleRule)(nil)

func (w *WeightedBasketDigestRequiredTitleRule) Check(item *WeightedBasketDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedBasketDigestPriorityRangeRule struct {
	Min int
	Max int
}

var _ WeightedBasketDigestRule = (*WeightedBasketDigestPriorityRangeRule)(nil)

func (w *WeightedBasketDigestPriorityRangeRule) Check(item *WeightedBasketDigest) []string {
	value := item.Priority
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedBasketDigestTitleLengthRule struct {
	MaxLength int
}

var _ WeightedBasketDigestRule = (*WeightedBasketDigestTitleLengthRule)(nil)

func (w *WeightedBasketDigestTitleLengthRule) Check(item *WeightedBasketDigest) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedBasketDigestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ WeightedBasketDigestRule = (*WeightedBasketDigestAttemptsRangeRule)(nil)

func (w *WeightedBasketDigestAttemptsRangeRule) Check(item *WeightedBasketDigest) []string {
	value := item.Attempts
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedBasketDigestRequiredVendorIDRule struct {
	Message string
}

var _ WeightedBasketDigestRule = (*WeightedBasketDigestRequiredVendorIDRule)(nil)

func (w *WeightedBasketDigestRequiredVendorIDRule) Check(item *WeightedBasketDigest) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedBasketDigestCodeLengthRule struct {
	MaxLength int
}

var _ WeightedBasketDigestRule = (*WeightedBasketDigestCodeLengthRule)(nil)

func (w *WeightedBasketDigestCodeLengthRule) Check(item *WeightedBasketDigest) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedBasketDigestValidator runs every rule of a weighted basket digest.
type WeightedBasketDigestValidator struct {
	Rules []WeightedBasketDigestRule
}

func (w *WeightedBasketDigestValidator) Validate(item *WeightedBasketDigest) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedBasketDigestValidator) RequireValid(item *WeightedBasketDigest) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedBasketDigestValidator) ValidateAll(items []*WeightedBasketDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedBasketDigestValidator() *WeightedBasketDigestValidator {
	return &WeightedBasketDigestValidator{
		Rules: []WeightedBasketDigestRule{
			&WeightedBasketDigestRequiredTitleRule{Message: "weighted basket digest needs an entry"},
			&WeightedBasketDigestPriorityRangeRule{Min: 120, Max: 1000},
			&WeightedBasketDigestTitleLengthRule{MaxLength: 255},
			&WeightedBasketDigestAttemptsRangeRule{Min: 32, Max: 64},
			&WeightedBasketDigestRequiredVendorIDRule{Message: "weighted basket digest needs a value"},
			&WeightedBasketDigestCodeLengthRule{MaxLength: 120},
		},
	}
}

// WeightedBasketDigestStore keeps weighted basket digests by code.
type WeightedBasketDigestStore interface {
	Find(code string) (*WeightedBasketDigest, bool)
	Save(item *WeightedBasketDigest)
	Remove(code string) bool
	List() []*WeightedBasketDigest
}

// MemoryWeightedBasketDigestStore keeps records in memory, in the order they were first saved.
type MemoryWeightedBasketDigestStore struct {
	Items map[string]*WeightedBasketDigest
	Order []string
}

var _ WeightedBasketDigestStore = (*MemoryWeightedBasketDigestStore)(nil)

func (m *MemoryWeightedBasketDigestStore) Find(code string) (*WeightedBasketDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedBasketDigestStore) Save(item *WeightedBasketDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedBasketDigestStore) Remove(code string) bool {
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

func (m *MemoryWeightedBasketDigestStore) List() []*WeightedBasketDigest {
	out := []*WeightedBasketDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedBasketDigestStore() WeightedBasketDigestStore {
	return &MemoryWeightedBasketDigestStore{Items: map[string]*WeightedBasketDigest{}, Order: []string{}}
}

// CachedWeightedBasketDigestStore serves reads from a short-lived cache in front of another store.
type CachedWeightedBasketDigestStore struct {
	Inner  WeightedBasketDigestStore
	Cache  *cache.TTLCache[*WeightedBasketDigest]
	Hits   int
	Misses int
}

var _ WeightedBasketDigestStore = (*CachedWeightedBasketDigestStore)(nil)

func (c *CachedWeightedBasketDigestStore) Find(code string) (*WeightedBasketDigest, bool) {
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

func (c *CachedWeightedBasketDigestStore) Save(item *WeightedBasketDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedBasketDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedBasketDigestStore) List() []*WeightedBasketDigest {
	return c.Inner.List()
}

func NewCachedWeightedBasketDigestStore(inner WeightedBasketDigestStore, ttl int, clockValue clock.Clock) WeightedBasketDigestStore {
	return &CachedWeightedBasketDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedBasketDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedBasketDigestQuery selects weighted basket digests. Empty fields match all.
type WeightedBasketDigestQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (w *WeightedBasketDigestQuery) Matches(item *WeightedBasketDigest) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.Attempts < w.MinAttempts {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedBasketDigestQuery) Apply(items []*WeightedBasketDigest) []*WeightedBasketDigest {
	matched := collections.Filter(items, func(candidate *WeightedBasketDigest) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedBasketDigests(store WeightedBasketDigestStore, query *WeightedBasketDigestQuery) []*WeightedBasketDigest {
	return query.Apply(store.List())
}

// WeightedBasketDigestFactor is one step of the weighted basket digest calculation.
type WeightedBasketDigestFactor interface {
	Describe() string
	Adjust(item *WeightedBasketDigest, value float64) float64
}

type RoundingWeightedBasketDigestAdjuster struct {
	Step float64
}

var _ WeightedBasketDigestFactor = (*RoundingWeightedBasketDigestAdjuster)(nil)

func (r *RoundingWeightedBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedBasketDigestAdjuster) Adjust(item *WeightedBasketDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredWeightedBasketDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedBasketDigestFactor = (*TieredWeightedBasketDigestAdjuster)(nil)

func (twbda *TieredWeightedBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twbda.Bounds))
}

func (twbda *TieredWeightedBasketDigestAdjuster) Adjust(item *WeightedBasketDigest, value float64) float64 {
	for index := range len(twbda.Bounds) {
		if value <= twbda.Bounds[index] && index < len(twbda.Rates) {
			return value * twbda.Rates[index]
		}
	}
	return value
}

type CapWeightedBasketDigestAdjuster struct {
	Cap float64
}

var _ WeightedBasketDigestFactor = (*CapWeightedBasketDigestAdjuster)(nil)

func (c *CapWeightedBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedBasketDigestAdjuster) Adjust(item *WeightedBasketDigest, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedWeightedBasketDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedBasketDigestFactor = (*FlaggedWeightedBasketDigestAdjuster)(nil)

func (f *FlaggedWeightedBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedBasketDigestAdjuster) Adjust(item *WeightedBasketDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumWeightedBasketDigestAdjuster struct {
	Minimum float64
}

var _ WeightedBasketDigestFactor = (*MinimumWeightedBasketDigestAdjuster)(nil)

func (m *MinimumWeightedBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedBasketDigestAdjuster) Adjust(item *WeightedBasketDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleWeightedBasketDigestAdjuster struct {
	Factors map[string]float64
}

var _ WeightedBasketDigestFactor = (*TitleWeightedBasketDigestAdjuster)(nil)

func (twbda *TitleWeightedBasketDigestAdjuster) Describe() string {
	return "by title"
}

func (twbda *TitleWeightedBasketDigestAdjuster) Adjust(item *WeightedBasketDigest, value float64) float64 {
	factor, ok := twbda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedBasketDigestEngine runs the weighted basket digest steps in order and keeps a trace of each.
type WeightedBasketDigestEngine struct {
	Steps   []WeightedBasketDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedBasketDigestEngine) Compute(item *WeightedBasketDigest) float64 {
	current := item.EffectiveValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedBasketDigestEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedBasketDigestEngine) EvaluateAll(items []*WeightedBasketDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedBasketDigestEngine(flagsValue *flags.Registry) *WeightedBasketDigestEngine {
	return &WeightedBasketDigestEngine{
		Steps: []WeightedBasketDigestFactor{
			&RoundingWeightedBasketDigestAdjuster{Step: 0.25},
			&TieredWeightedBasketDigestAdjuster{Bounds: []float64{889.0, 5505.0}, Rates: []float64{1.15, 0.88}},
			&CapWeightedBasketDigestAdjuster{Cap: 1981.0},
			&FlaggedWeightedBasketDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-basket-digest-seasonal",
				Percent: 9.6,
			},
			&MinimumWeightedBasketDigestAdjuster{Minimum: 32.8},
			&TitleWeightedBasketDigestAdjuster{
				Factors: map[string]float64{"north": 0.89, "west": 1.39, "east": 0.84},
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 35923.4,
	}
}

// WeightedBasketDigestView how screens and exports show a weighted basket digest.
type WeightedBasketDigestView struct {
	Code         string
	Title        string
	VendorIDText string
	Attempts     string
	Priority     string
	StatusLabel  string
}

func ToWeightedBasketDigestView(item *WeightedBasketDigest) *WeightedBasketDigestView {
	return &WeightedBasketDigestView{
		Code:         item.Code,
		Title:        item.Title,
		VendorIDText: text.Truncate(item.VendorID, 80),
		Attempts:     strconv.Itoa(item.Attempts),
		Priority:     strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedBasketDigestViews(items []*WeightedBasketDigest) []*WeightedBasketDigestView {
	views := []*WeightedBasketDigestView{}
	for _, item := range items {
		views = append(views, ToWeightedBasketDigestView(item))
	}
	return views
}

func SumWeightedBasketDigestView(view *WeightedBasketDigestView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedPriority), nil
}

// WeightedBasketDigestReport totals of weighted basket digests by title.
type WeightedBasketDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedBasketDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedBasketDigestReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"title", "count", "total", "share"})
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

func BuildWeightedBasketDigestReport(title string, items []*WeightedBasketDigest, clockValue clock.Clock) *WeightedBasketDigestReport {
	groups := collections.GroupBy(items, func(entry *WeightedBasketDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedBasketDigest) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedBasketDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedBasketDigestService moves weighted basket digests through their life cycle and keeps a journal of
// what it did.
type WeightedBasketDigestService struct {
	Store     WeightedBasketDigestStore
	Validator *WeightedBasketDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedBasketDigestEngine
}

func (w *WeightedBasketDigestService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedBasketDigestService) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted basket digest %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedBasketDigestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (w *WeightedBasketDigestService) Close(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted basket digest %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedBasketDigestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (w *WeightedBasketDigestService) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted basket digest %v not found", code)
	}
	result := w.Engine.Compute(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedBasketDigestService) Scan(cutoff int) int {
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

func NewWeightedBasketDigestService(store WeightedBasketDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *WeightedBasketDigestService {
	return &WeightedBasketDigestService{
		Store:     store,
		Validator: DefaultWeightedBasketDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedBasketDigestEngine(flagsValue),
	}
}

func MergeWeightedBasketDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWeightedBasketDigest runs the default retry policy against a probe that succeeds late.
func ProbeWeightedBasketDigest() int {
	policy := retry.DefaultPolicy("weighted-basket-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWeightedBasketDigestCode puts a weighted basket digest code in its canonical WBD- form.
func NormalizeWeightedBasketDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WBD-") {
		return clean
	}
	return fmt.Sprintf("WBD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// WeightedBasketDigestBudgetFit counts how many amounts fit in a budget of 73744.0, in order.
func WeightedBasketDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 73744.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
