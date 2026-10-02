package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedCohortAdjustmentStatus where a weighted cohort adjustment is in its life cycle.
type WeightedCohortAdjustmentStatus string

const (
	WeightedCohortAdjustmentStatusProposed  WeightedCohortAdjustmentStatus = "proposed"
	WeightedCohortAdjustmentStatusApproved  WeightedCohortAdjustmentStatus = "approved"
	WeightedCohortAdjustmentStatusRejected  WeightedCohortAdjustmentStatus = "rejected"
	WeightedCohortAdjustmentStatusWithdrawn WeightedCohortAdjustmentStatus = "withdrawn"
)

// WeightedCohortAdjustment is one weighted cohort adjustment, with what the planners need to act on it.
type WeightedCohortAdjustment struct {
	Code            string
	Title           string
	Archived        bool
	ExpiresAt       int
	ShelfCode       string
	DurationMinutes int
	Threshold       float64
	Maximum         float64
	Status          WeightedCohortAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedCohortAdjustment) IsTerminal() bool {
	switch w.Status {
	case WeightedCohortAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedCohortAdjustment) CanMoveTo(next WeightedCohortAdjustmentStatus) bool {
	switch w.Status {
	case WeightedCohortAdjustmentStatusProposed:
		return next == WeightedCohortAdjustmentStatusWithdrawn
	case WeightedCohortAdjustmentStatusApproved:
		switch next {
		case WeightedCohortAdjustmentStatusRejected, WeightedCohortAdjustmentStatusWithdrawn:
			return true
		}
		return false
	case WeightedCohortAdjustmentStatusRejected:
		switch next {
		case WeightedCohortAdjustmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedCohortAdjustment) MoveTo(next WeightedCohortAdjustmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted cohort adjustment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedCohortAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Title)
}

func (w *WeightedCohortAdjustment) ProjectedExposure() float64 {
	return math.Round(w.Threshold*float64(w.ExpiresAt)*100) / 100
}

func (w *WeightedCohortAdjustment) Copy() *WeightedCohortAdjustment {
	return &WeightedCohortAdjustment{
		Code:            w.Code,
		Title:           w.Title,
		Archived:        w.Archived,
		ExpiresAt:       w.ExpiresAt,
		ShelfCode:       w.ShelfCode,
		DurationMinutes: w.DurationMinutes,
		Threshold:       w.Threshold,
		Maximum:         w.Maximum,
		Status:          w.Status,
	}
}

func (w *WeightedCohortAdjustment) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedCohortAdjustment starts a weighted cohort adjustment in status proposed.
func NewWeightedCohortAdjustment(code string, title string) *WeightedCohortAdjustment {
	return &WeightedCohortAdjustment{
		Code:            code,
		Title:           title,
		Archived:        false,
		ExpiresAt:       0,
		ShelfCode:       "",
		DurationMinutes: 0,
		Threshold:       0.0,
		Maximum:         0.0,
		Status:          WeightedCohortAdjustmentStatusProposed,
	}
}

// WeightedCohortAdjustmentRule is a rule a weighted cohort adjustment must pass. Check returns its problems,
// or none.
type WeightedCohortAdjustmentRule interface {
	Check(item *WeightedCohortAdjustment) []string
}

type WeightedCohortAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ WeightedCohortAdjustmentRule = (*WeightedCohortAdjustmentCodePrefixRule)(nil)

func (w *WeightedCohortAdjustmentCodePrefixRule) Check(item *WeightedCohortAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedCohortAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ WeightedCohortAdjustmentRule = (*WeightedCohortAdjustmentCodeLengthRule)(nil)

func (w *WeightedCohortAdjustmentCodeLengthRule) Check(item *WeightedCohortAdjustment) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedCohortAdjustmentShelfCodeLengthRule struct {
	MaxLength int
}

var _ WeightedCohortAdjustmentRule = (*WeightedCohortAdjustmentShelfCodeLengthRule)(nil)

func (w *WeightedCohortAdjustmentShelfCodeLengthRule) Check(item *WeightedCohortAdjustment) []string {
	size := len(item.ShelfCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedCohortAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ WeightedCohortAdjustmentRule = (*WeightedCohortAdjustmentTitleLengthRule)(nil)

func (w *WeightedCohortAdjustmentTitleLengthRule) Check(item *WeightedCohortAdjustment) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedCohortAdjustmentValidator runs every rule of a weighted cohort adjustment.
type WeightedCohortAdjustmentValidator struct {
	Rules []WeightedCohortAdjustmentRule
}

func (w *WeightedCohortAdjustmentValidator) Validate(item *WeightedCohortAdjustment) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedCohortAdjustmentValidator) RequireValid(item *WeightedCohortAdjustment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedCohortAdjustmentValidator) ValidateAll(items []*WeightedCohortAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedCohortAdjustmentValidator() *WeightedCohortAdjustmentValidator {
	return &WeightedCohortAdjustmentValidator{
		Rules: []WeightedCohortAdjustmentRule{
			&WeightedCohortAdjustmentCodePrefixRule{Prefix: "Q"},
			&WeightedCohortAdjustmentCodeLengthRule{MaxLength: 3600},
			&WeightedCohortAdjustmentShelfCodeLengthRule{MaxLength: 86400},
			&WeightedCohortAdjustmentTitleLengthRule{MaxLength: 3600},
		},
	}
}

// WeightedCohortAdjustmentStore keeps weighted cohort adjustments by code.
type WeightedCohortAdjustmentStore interface {
	Find(code string) (*WeightedCohortAdjustment, bool)
	Save(item *WeightedCohortAdjustment)
	Remove(code string) bool
	List() []*WeightedCohortAdjustment
}

// MemoryWeightedCohortAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryWeightedCohortAdjustmentStore struct {
	Items map[string]*WeightedCohortAdjustment
	Order []string
}

var _ WeightedCohortAdjustmentStore = (*MemoryWeightedCohortAdjustmentStore)(nil)

func (m *MemoryWeightedCohortAdjustmentStore) Find(code string) (*WeightedCohortAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedCohortAdjustmentStore) Save(item *WeightedCohortAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedCohortAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryWeightedCohortAdjustmentStore) List() []*WeightedCohortAdjustment {
	out := []*WeightedCohortAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedCohortAdjustmentStore() WeightedCohortAdjustmentStore {
	return &MemoryWeightedCohortAdjustmentStore{
		Items: map[string]*WeightedCohortAdjustment{},
		Order: []string{},
	}
}

// CachedWeightedCohortAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedWeightedCohortAdjustmentStore struct {
	Inner  WeightedCohortAdjustmentStore
	Cache  *cache.TTLCache[*WeightedCohortAdjustment]
	Hits   int
	Misses int
}

var _ WeightedCohortAdjustmentStore = (*CachedWeightedCohortAdjustmentStore)(nil)

func (c *CachedWeightedCohortAdjustmentStore) Find(code string) (*WeightedCohortAdjustment, bool) {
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

func (c *CachedWeightedCohortAdjustmentStore) Save(item *WeightedCohortAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedCohortAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedCohortAdjustmentStore) List() []*WeightedCohortAdjustment {
	return c.Inner.List()
}

func NewCachedWeightedCohortAdjustmentStore(inner WeightedCohortAdjustmentStore, ttl int, clockValue clock.Clock) WeightedCohortAdjustmentStore {
	return &CachedWeightedCohortAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedCohortAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedCohortAdjustmentQuery selects weighted cohort adjustments. Empty fields match all.
type WeightedCohortAdjustmentQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (w *WeightedCohortAdjustmentQuery) Matches(item *WeightedCohortAdjustment) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.Maximum < w.MinMaximum {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedCohortAdjustmentQuery) Apply(items []*WeightedCohortAdjustment) []*WeightedCohortAdjustment {
	matched := collections.Filter(items, func(candidate *WeightedCohortAdjustment) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedCohortAdjustments(store WeightedCohortAdjustmentStore, query *WeightedCohortAdjustmentQuery) []*WeightedCohortAdjustment {
	return query.Apply(store.List())
}

// WeightedCohortAdjustmentAdjuster is one step of the weighted cohort adjustment calculation.
type WeightedCohortAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *WeightedCohortAdjustment, value float64) float64
}

type MinimumWeightedCohortAdjustmentAdjuster struct {
	Minimum float64
}

var _ WeightedCohortAdjustmentAdjuster = (*MinimumWeightedCohortAdjustmentAdjuster)(nil)

func (m *MinimumWeightedCohortAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedCohortAdjustmentAdjuster) Adjust(item *WeightedCohortAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredWeightedCohortAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedCohortAdjustmentAdjuster = (*TieredWeightedCohortAdjustmentAdjuster)(nil)

func (twcaa *TieredWeightedCohortAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twcaa.Bounds))
}

func (twcaa *TieredWeightedCohortAdjustmentAdjuster) Adjust(item *WeightedCohortAdjustment, value float64) float64 {
	for index := range len(twcaa.Bounds) {
		if value <= twcaa.Bounds[index] && index < len(twcaa.Rates) {
			return value * twcaa.Rates[index]
		}
	}
	return value
}

type RoundingWeightedCohortAdjustmentAdjuster struct {
	Step float64
}

var _ WeightedCohortAdjustmentAdjuster = (*RoundingWeightedCohortAdjustmentAdjuster)(nil)

func (r *RoundingWeightedCohortAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedCohortAdjustmentAdjuster) Adjust(item *WeightedCohortAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WeightedCohortAdjustmentEngine runs the weighted cohort adjustment steps in order and keeps a trace of
// each.
type WeightedCohortAdjustmentEngine struct {
	Steps   []WeightedCohortAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedCohortAdjustmentEngine) Price(item *WeightedCohortAdjustment) float64 {
	current := item.ProjectedExposure()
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

func (w *WeightedCohortAdjustmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedCohortAdjustmentEngine) EvaluateAll(items []*WeightedCohortAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedCohortAdjustmentEngine() *WeightedCohortAdjustmentEngine {
	return &WeightedCohortAdjustmentEngine{
		Steps: []WeightedCohortAdjustmentAdjuster{
			&MinimumWeightedCohortAdjustmentAdjuster{Minimum: 33.0},
			&TieredWeightedCohortAdjustmentAdjuster{
				Bounds: []float64{1975.0, 8268.0, 9356.0, 9827.0},
				Rates:  []float64{1.07, 0.85, 0.89, 1.16},
			},
			&RoundingWeightedCohortAdjustmentAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 68281.3,
	}
}

// WeightedCohortAdjustmentReport totals of weighted cohort adjustments by title.
type WeightedCohortAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedCohortAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedCohortAdjustmentReport) Render() string {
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

func BuildWeightedCohortAdjustmentReport(title string, items []*WeightedCohortAdjustment, clockValue clock.Clock) *WeightedCohortAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &WeightedCohortAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedCohortAdjustmentManager moves weighted cohort adjustments through their life cycle and keeps a
// journal of what it did.
type WeightedCohortAdjustmentManager struct {
	Store     WeightedCohortAdjustmentStore
	Validator *WeightedCohortAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedCohortAdjustmentEngine
}

func (w *WeightedCohortAdjustmentManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedCohortAdjustmentManager) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted cohort adjustment %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedCohortAdjustmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedCohortAdjustmentManager) Retire(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted cohort adjustment %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedCohortAdjustmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedCohortAdjustmentManager) Score(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted cohort adjustment %v not found", code)
	}
	result := w.Engine.Price(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedCohortAdjustmentManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewWeightedCohortAdjustmentManager(store WeightedCohortAdjustmentStore, clockValue clock.Clock) *WeightedCohortAdjustmentManager {
	return &WeightedCohortAdjustmentManager{
		Store:     store,
		Validator: DefaultWeightedCohortAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedCohortAdjustmentEngine(),
	}
}

// ProbeWeightedCohortAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeWeightedCohortAdjustment() int {
	policy := retry.DefaultPolicy("weighted-cohort-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedCohortAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// NormalizeWeightedCohortAdjustmentCode puts a weighted cohort adjustment code in its canonical WCA- form.
func NormalizeWeightedCohortAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WCA-") {
		return clean
	}
	return fmt.Sprintf("WCA-%v", strings.ReplaceAll(clean, " ", "-"))
}
