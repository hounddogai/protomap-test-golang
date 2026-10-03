// Package rollup holds the weighted cohort rollup records of insights's cohort work, and the rules, stores,
// and calculations around them.
package rollup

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

// WeightedCohortRollupStatus where a weighted cohort rollup is in its life cycle.
type WeightedCohortRollupStatus string

const (
	WeightedCohortRollupStatusPlanned    WeightedCohortRollupStatus = "planned"
	WeightedCohortRollupStatusScheduled  WeightedCohortRollupStatus = "scheduled"
	WeightedCohortRollupStatusInProgress WeightedCohortRollupStatus = "in_progress"
	WeightedCohortRollupStatusCompleted  WeightedCohortRollupStatus = "completed"
	WeightedCohortRollupStatusCancelled  WeightedCohortRollupStatus = "cancelled"
)

// WeightedCohortRollup is one weighted cohort rollup, with what the planners need to act on it.
type WeightedCohortRollup struct {
	Code        string
	Label       string
	Margin      float64
	Segment     string
	Discount    float64
	BatchSize   int
	Phone       string
	Description string
	Active      bool
	Checksum    string
	Archived    bool
	Status      WeightedCohortRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedCohortRollup) IsTerminal() bool {
	switch w.Status {
	case WeightedCohortRollupStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedCohortRollup) CanMoveTo(next WeightedCohortRollupStatus) bool {
	switch w.Status {
	case WeightedCohortRollupStatusPlanned:
		switch next {
		case WeightedCohortRollupStatusCompleted:
			return true
		}
		return false
	case WeightedCohortRollupStatusScheduled:
		return next == WeightedCohortRollupStatusInProgress
	case WeightedCohortRollupStatusInProgress:
		return next == WeightedCohortRollupStatusCancelled
	case WeightedCohortRollupStatusCompleted:
		switch next {
		case WeightedCohortRollupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedCohortRollup) MoveTo(next WeightedCohortRollupStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted cohort rollup %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedCohortRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "weighted cohort rollup", w.Code)
}

func (w *WeightedCohortRollup) EffectiveLoad() float64 {
	return math.Round((w.Margin+float64(w.BatchSize))*100) / 100
}

func (w *WeightedCohortRollup) Copy() *WeightedCohortRollup {
	return &WeightedCohortRollup{
		Code:        w.Code,
		Label:       w.Label,
		Margin:      w.Margin,
		Segment:     w.Segment,
		Discount:    w.Discount,
		BatchSize:   w.BatchSize,
		Phone:       w.Phone,
		Description: w.Description,
		Active:      w.Active,
		Checksum:    w.Checksum,
		Archived:    w.Archived,
		Status:      w.Status,
	}
}

func (w *WeightedCohortRollup) GroupKey() string {
	return text.Normalize(w.Segment)
}

// NewWeightedCohortRollup starts a weighted cohort rollup in status planned.
func NewWeightedCohortRollup(code string, label string) *WeightedCohortRollup {
	return &WeightedCohortRollup{
		Code:        code,
		Label:       label,
		Margin:      0.0,
		Segment:     "",
		Discount:    0.0,
		BatchSize:   0,
		Phone:       "",
		Description: "",
		Active:      false,
		Checksum:    "",
		Archived:    false,
		Status:      WeightedCohortRollupStatusPlanned,
	}
}

// WeightedCohortRollupRule is a rule a weighted cohort rollup must pass. Check returns its problems, or none.
type WeightedCohortRollupRule interface {
	Check(item *WeightedCohortRollup) []string
}

type WeightedCohortRollupRequiredCodeRule struct {
	Message string
}

var _ WeightedCohortRollupRule = (*WeightedCohortRollupRequiredCodeRule)(nil)

func (w *WeightedCohortRollupRequiredCodeRule) Check(item *WeightedCohortRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedCohortRollupRequiredSegmentRule struct {
	Message string
}

var _ WeightedCohortRollupRule = (*WeightedCohortRollupRequiredSegmentRule)(nil)

func (w *WeightedCohortRollupRequiredSegmentRule) Check(item *WeightedCohortRollup) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedCohortRollupPhoneLengthRule struct {
	MaxLength int
}

var _ WeightedCohortRollupRule = (*WeightedCohortRollupPhoneLengthRule)(nil)

func (w *WeightedCohortRollupPhoneLengthRule) Check(item *WeightedCohortRollup) []string {
	size := len(item.Phone)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedCohortRollupRequiredLabelRule struct {
	Message string
}

var _ WeightedCohortRollupRule = (*WeightedCohortRollupRequiredLabelRule)(nil)

func (w *WeightedCohortRollupRequiredLabelRule) Check(item *WeightedCohortRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedCohortRollupAllowedPhoneRule struct {
	Allowed []string
}

var _ WeightedCohortRollupRule = (*WeightedCohortRollupAllowedPhoneRule)(nil)

func (w *WeightedCohortRollupAllowedPhoneRule) Check(item *WeightedCohortRollup) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is not allowed", item.Phone)}
	}
	return []string{}
}

// WeightedCohortRollupValidator runs every rule of a weighted cohort rollup.
type WeightedCohortRollupValidator struct {
	Rules []WeightedCohortRollupRule
}

func (w *WeightedCohortRollupValidator) Validate(item *WeightedCohortRollup) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedCohortRollupValidator) RequireValid(item *WeightedCohortRollup) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedCohortRollupValidator) ValidateAll(items []*WeightedCohortRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedCohortRollupValidator() *WeightedCohortRollupValidator {
	return &WeightedCohortRollupValidator{
		Rules: []WeightedCohortRollupRule{
			&WeightedCohortRollupRequiredCodeRule{Message: "weighted cohort rollup needs a value"},
			&WeightedCohortRollupRequiredSegmentRule{Message: "weighted cohort rollup needs an entry"},
			&WeightedCohortRollupPhoneLengthRule{MaxLength: 120},
			&WeightedCohortRollupRequiredLabelRule{Message: "weighted cohort rollup needs a value"},
			&WeightedCohortRollupAllowedPhoneRule{Allowed: []string{}},
		},
	}
}

// WeightedCohortRollupStore keeps weighted cohort rollups by code.
type WeightedCohortRollupStore interface {
	Find(code string) (*WeightedCohortRollup, bool)
	Save(item *WeightedCohortRollup)
	Remove(code string) bool
	List() []*WeightedCohortRollup
}

// MemoryWeightedCohortRollupStore keeps records in memory, in the order they were first saved.
type MemoryWeightedCohortRollupStore struct {
	Items map[string]*WeightedCohortRollup
	Order []string
}

var _ WeightedCohortRollupStore = (*MemoryWeightedCohortRollupStore)(nil)

func (m *MemoryWeightedCohortRollupStore) Find(code string) (*WeightedCohortRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedCohortRollupStore) Save(item *WeightedCohortRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedCohortRollupStore) Remove(code string) bool {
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

func (m *MemoryWeightedCohortRollupStore) List() []*WeightedCohortRollup {
	out := []*WeightedCohortRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedCohortRollupStore() WeightedCohortRollupStore {
	return &MemoryWeightedCohortRollupStore{Items: map[string]*WeightedCohortRollup{}, Order: []string{}}
}

// CachedWeightedCohortRollupStore serves reads from a short-lived cache in front of another store.
type CachedWeightedCohortRollupStore struct {
	Inner  WeightedCohortRollupStore
	Cache  *cache.TTLCache[*WeightedCohortRollup]
	Hits   int
	Misses int
}

var _ WeightedCohortRollupStore = (*CachedWeightedCohortRollupStore)(nil)

func (c *CachedWeightedCohortRollupStore) Find(code string) (*WeightedCohortRollup, bool) {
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

func (c *CachedWeightedCohortRollupStore) Save(item *WeightedCohortRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedCohortRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedCohortRollupStore) List() []*WeightedCohortRollup {
	return c.Inner.List()
}

func NewCachedWeightedCohortRollupStore(inner WeightedCohortRollupStore, ttl int, clockValue clock.Clock) WeightedCohortRollupStore {
	return &CachedWeightedCohortRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedCohortRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedCohortRollupQuery selects weighted cohort rollups. Empty fields match all.
type WeightedCohortRollupQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (w *WeightedCohortRollupQuery) Matches(item *WeightedCohortRollup) bool {
	if w.Segment != "" && text.Normalize(item.Segment) != text.Normalize(w.Segment) {
		return false
	}
	if item.Discount < w.MinDiscount {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedCohortRollupQuery) Apply(items []*WeightedCohortRollup) []*WeightedCohortRollup {
	matched := collections.Filter(items, func(candidate *WeightedCohortRollup) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedCohortRollups(store WeightedCohortRollupStore, query *WeightedCohortRollupQuery) []*WeightedCohortRollup {
	return query.Apply(store.List())
}

// WeightedCohortRollupAdjuster is one step of the weighted cohort rollup calculation.
type WeightedCohortRollupAdjuster interface {
	Describe() string
	Adjust(item *WeightedCohortRollup, value float64) float64
}

type WeightedCohortRollupDiscountOffsetAdjuster struct {
	Weight float64
}

var _ WeightedCohortRollupAdjuster = (*WeightedCohortRollupDiscountOffsetAdjuster)(nil)

func (w *WeightedCohortRollupDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", w.Weight)
}

func (w *WeightedCohortRollupDiscountOffsetAdjuster) Adjust(item *WeightedCohortRollup, value float64) float64 {
	return value + item.Discount*w.Weight
}

type FlaggedWeightedCohortRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedCohortRollupAdjuster = (*FlaggedWeightedCohortRollupAdjuster)(nil)

func (f *FlaggedWeightedCohortRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedCohortRollupAdjuster) Adjust(item *WeightedCohortRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredWeightedCohortRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedCohortRollupAdjuster = (*TieredWeightedCohortRollupAdjuster)(nil)

func (twcra *TieredWeightedCohortRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twcra.Bounds))
}

func (twcra *TieredWeightedCohortRollupAdjuster) Adjust(item *WeightedCohortRollup, value float64) float64 {
	for index := range len(twcra.Bounds) {
		if value <= twcra.Bounds[index] && index < len(twcra.Rates) {
			return value * twcra.Rates[index]
		}
	}
	return value
}

// WeightedCohortRollupEngine runs the weighted cohort rollup steps in order and keeps a trace of each.
type WeightedCohortRollupEngine struct {
	Steps   []WeightedCohortRollupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedCohortRollupEngine) Run(item *WeightedCohortRollup) float64 {
	current := item.EffectiveLoad()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedCohortRollupEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedCohortRollupEngine) EvaluateAll(items []*WeightedCohortRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWeightedCohortRollupEngine(flagsValue *flags.Registry) *WeightedCohortRollupEngine {
	return &WeightedCohortRollupEngine{
		Steps: []WeightedCohortRollupAdjuster{
			&WeightedCohortRollupDiscountOffsetAdjuster{Weight: 0.47},
			&FlaggedWeightedCohortRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-cohort-rollup-lenient",
				Percent: -9.0,
			},
			&TieredWeightedCohortRollupAdjuster{
				Bounds: []float64{5939.0, 7290.0, 9371.0},
				Rates:  []float64{1.04, 0.8, 0.98},
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 41426.6,
	}
}

// WeightedCohortRollupView how screens and exports show a weighted cohort rollup.
type WeightedCohortRollupView struct {
	Code          string
	Label         string
	MarginText    string
	Segment       string
	Discount      string
	BatchSizeText string
	Phone         string
	Description   string
	Active        string
	Checksum      string
	Archived      string
	StatusLabel   string
}

func ToWeightedCohortRollupView(item *WeightedCohortRollup) *WeightedCohortRollupView {
	return &WeightedCohortRollupView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 40),
		MarginText:    strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Segment:       text.Truncate(item.Segment, 40),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Phone:         item.Phone,
		Description:   item.Description,
		Active:        fmt.Sprintf("%v", item.Active),
		Checksum:      item.Checksum,
		Archived:      fmt.Sprintf("%v", item.Archived),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedCohortRollupViews(items []*WeightedCohortRollup) []*WeightedCohortRollupView {
	views := []*WeightedCohortRollupView{}
	for _, item := range items {
		views = append(views, ToWeightedCohortRollupView(item))
	}
	return views
}

func SumWeightedCohortRollupView(view *WeightedCohortRollupView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedMargin + parsedDiscount + float64(parsedBatchSize), nil
}

// WeightedCohortRollupReport totals of weighted cohort rollups by segment.
type WeightedCohortRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedCohortRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedCohortRollupReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"segment", "count", "total", "share"})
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

func BuildWeightedCohortRollupReport(title string, items []*WeightedCohortRollup, clockValue clock.Clock) *WeightedCohortRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &WeightedCohortRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedCohortRollupService moves weighted cohort rollups through their life cycle and keeps a journal of
// what it did.
type WeightedCohortRollupService struct {
	Store     WeightedCohortRollupStore
	Validator *WeightedCohortRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedCohortRollupEngine
}

func (w *WeightedCohortRollupService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedCohortRollupService) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted cohort rollup %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedCohortRollupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (w *WeightedCohortRollupService) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted cohort rollup %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedCohortRollupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (w *WeightedCohortRollupService) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted cohort rollup %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedCohortRollupService) Sweep(cutoff int) int {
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

func NewWeightedCohortRollupService(store WeightedCohortRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *WeightedCohortRollupService {
	return &WeightedCohortRollupService{
		Store:     store,
		Validator: DefaultWeightedCohortRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedCohortRollupEngine(flagsValue),
	}
}

// WeightedCohortRollupBudgetFit counts how many amounts fit in a budget of 15680.0, in order.
func WeightedCohortRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15680.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeWeightedCohortRollup runs the default retry policy against a probe that succeeds late.
func ProbeWeightedCohortRollup() int {
	policy := retry.DefaultPolicy("weighted-cohort-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
