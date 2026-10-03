package budget

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistBundleStatus where a wishlist bundle is in its life cycle.
type WishlistBundleStatus string

const (
	WishlistBundleStatusOpen     WishlistBundleStatus = "open"
	WishlistBundleStatusInReview WishlistBundleStatus = "in_review"
	WishlistBundleStatusResolved WishlistBundleStatus = "resolved"
	WishlistBundleStatusReopened WishlistBundleStatus = "reopened"
	WishlistBundleStatusArchived WishlistBundleStatus = "archived"
)

// WishlistBundle is a wishlist bundle. Its code is unique within a tenant.
type WishlistBundle struct {
	Code         string
	Label        string
	Phone        string
	Notes        string
	ReorderPoint int
	Pinned       bool
	MarginRate   float64
	WindowDays   int
	Region       string
	Status       WishlistBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistBundle) IsTerminal() bool {
	switch w.Status {
	case WishlistBundleStatusArchived:
		return true
	}
	return false
}

func (w *WishlistBundle) CanMoveTo(next WishlistBundleStatus) bool {
	switch w.Status {
	case WishlistBundleStatusOpen:
		switch next {
		case WishlistBundleStatusResolved, WishlistBundleStatusArchived:
			return true
		}
		return false
	case WishlistBundleStatusInReview:
		switch next {
		case WishlistBundleStatusArchived:
			return true
		}
		return false
	case WishlistBundleStatusResolved:
		switch next {
		case WishlistBundleStatusReopened, WishlistBundleStatusArchived:
			return true
		}
		return false
	case WishlistBundleStatusReopened:
		return next == WishlistBundleStatusArchived
	}
	return false
}

func (w *WishlistBundle) MoveTo(next WishlistBundleStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist bundle %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Label)
}

func (w *WishlistBundle) EffectiveTotal() float64 {
	return math.Round(w.MarginRate*float64(w.WindowDays)*100) / 100
}

func (w *WishlistBundle) Copy() *WishlistBundle {
	return &WishlistBundle{
		Code:         w.Code,
		Label:        w.Label,
		Phone:        w.Phone,
		Notes:        w.Notes,
		ReorderPoint: w.ReorderPoint,
		Pinned:       w.Pinned,
		MarginRate:   w.MarginRate,
		WindowDays:   w.WindowDays,
		Region:       w.Region,
		Status:       w.Status,
	}
}

func (w *WishlistBundle) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWishlistBundle starts a wishlist bundle in status open.
func NewWishlistBundle(code string, label string) *WishlistBundle {
	return &WishlistBundle{
		Code:         code,
		Label:        label,
		Phone:        "",
		Notes:        "",
		ReorderPoint: 0,
		Pinned:       false,
		MarginRate:   0.0,
		WindowDays:   0,
		Region:       "",
		Status:       WishlistBundleStatusOpen,
	}
}

// WishlistBundleRule is a rule a wishlist bundle must pass. Check returns its problems, or none.
type WishlistBundleRule interface {
	Check(item *WishlistBundle) []string
}

type WishlistBundleRequiredNotesRule struct {
	Message string
}

var _ WishlistBundleRule = (*WishlistBundleRequiredNotesRule)(nil)

func (w *WishlistBundleRequiredNotesRule) Check(item *WishlistBundle) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistBundlePhoneLengthRule struct {
	MaxLength int
}

var _ WishlistBundleRule = (*WishlistBundlePhoneLengthRule)(nil)

func (w *WishlistBundlePhoneLengthRule) Check(item *WishlistBundle) []string {
	size := len(item.Phone)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistBundleReorderPointRangeRule struct {
	Min int
	Max int
}

var _ WishlistBundleRule = (*WishlistBundleReorderPointRangeRule)(nil)

func (w *WishlistBundleReorderPointRangeRule) Check(item *WishlistBundle) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistBundleRequiredCodeRule struct {
	Message string
}

var _ WishlistBundleRule = (*WishlistBundleRequiredCodeRule)(nil)

func (w *WishlistBundleRequiredCodeRule) Check(item *WishlistBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistBundleValidator runs every rule of a wishlist bundle.
type WishlistBundleValidator struct {
	Rules []WishlistBundleRule
}

func (w *WishlistBundleValidator) Validate(item *WishlistBundle) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistBundleValidator) RequireValid(item *WishlistBundle) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistBundleValidator) ValidateAll(items []*WishlistBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistBundleValidator() *WishlistBundleValidator {
	return &WishlistBundleValidator{
		Rules: []WishlistBundleRule{
			&WishlistBundleRequiredNotesRule{Message: "wishlist bundle needs a value"},
			&WishlistBundlePhoneLengthRule{MaxLength: 32},
			&WishlistBundleReorderPointRangeRule{Min: 16, Max: 64},
			&WishlistBundleRequiredCodeRule{Message: "wishlist bundle needs this field"},
		},
	}
}

// WishlistBundleStore keeps wishlist bundles by code.
type WishlistBundleStore interface {
	Find(code string) (*WishlistBundle, bool)
	Save(item *WishlistBundle)
	Remove(code string) bool
	List() []*WishlistBundle
}

// MemoryWishlistBundleStore keeps records in memory, in the order they were first saved.
type MemoryWishlistBundleStore struct {
	Items map[string]*WishlistBundle
	Order []string
}

var _ WishlistBundleStore = (*MemoryWishlistBundleStore)(nil)

func (m *MemoryWishlistBundleStore) Find(code string) (*WishlistBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistBundleStore) Save(item *WishlistBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistBundleStore) Remove(code string) bool {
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

func (m *MemoryWishlistBundleStore) List() []*WishlistBundle {
	out := []*WishlistBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistBundleStore() WishlistBundleStore {
	return &MemoryWishlistBundleStore{Items: map[string]*WishlistBundle{}, Order: []string{}}
}

// CachedWishlistBundleStore serves reads from a short-lived cache in front of another store.
type CachedWishlistBundleStore struct {
	Inner  WishlistBundleStore
	Cache  *cache.TTLCache[*WishlistBundle]
	Hits   int
	Misses int
}

var _ WishlistBundleStore = (*CachedWishlistBundleStore)(nil)

func (c *CachedWishlistBundleStore) Find(code string) (*WishlistBundle, bool) {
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

func (c *CachedWishlistBundleStore) Save(item *WishlistBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistBundleStore) List() []*WishlistBundle {
	return c.Inner.List()
}

func NewCachedWishlistBundleStore(inner WishlistBundleStore, ttl int, clockValue clock.Clock) WishlistBundleStore {
	return &CachedWishlistBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistBundleQuery selects wishlist bundles. Empty fields match all.
type WishlistBundleQuery struct {
	Region          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (w *WishlistBundleQuery) Matches(item *WishlistBundle) bool {
	if w.Region != "" && text.Normalize(item.Region) != text.Normalize(w.Region) {
		return false
	}
	if item.ReorderPoint < w.MinReorderPoint {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistBundleQuery) Apply(items []*WishlistBundle) []*WishlistBundle {
	matched := collections.Filter(items, func(candidate *WishlistBundle) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistBundles(store WishlistBundleStore, query *WishlistBundleQuery) []*WishlistBundle {
	return query.Apply(store.List())
}

// WishlistBundleModifier is one step of the wishlist bundle calculation.
type WishlistBundleModifier interface {
	Describe() string
	Adjust(item *WishlistBundle, value float64) float64
}

type WishlistBundleWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ WishlistBundleModifier = (*WishlistBundleWindowDaysOffsetAdjuster)(nil)

func (w *WishlistBundleWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", w.Weight)
}

func (w *WishlistBundleWindowDaysOffsetAdjuster) Adjust(item *WishlistBundle, value float64) float64 {
	return value + float64(item.WindowDays)*w.Weight
}

type MinimumWishlistBundleAdjuster struct {
	Minimum float64
}

var _ WishlistBundleModifier = (*MinimumWishlistBundleAdjuster)(nil)

func (m *MinimumWishlistBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistBundleAdjuster) Adjust(item *WishlistBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentWishlistBundleAdjuster struct {
	Percent float64
}

var _ WishlistBundleModifier = (*PercentWishlistBundleAdjuster)(nil)

func (p *PercentWishlistBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistBundleAdjuster) Adjust(item *WishlistBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedWishlistBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistBundleModifier = (*FlaggedWishlistBundleAdjuster)(nil)

func (f *FlaggedWishlistBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistBundleAdjuster) Adjust(item *WishlistBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// WishlistBundleEngine runs the wishlist bundle steps in order and keeps a trace of each.
type WishlistBundleEngine struct {
	Steps   []WishlistBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistBundleEngine) Compute(item *WishlistBundle) float64 {
	current := item.EffectiveTotal()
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

func (w *WishlistBundleEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistBundleEngine) EvaluateAll(items []*WishlistBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWishlistBundleEngine(flagsValue *flags.Registry) *WishlistBundleEngine {
	return &WishlistBundleEngine{
		Steps: []WishlistBundleModifier{
			&WishlistBundleWindowDaysOffsetAdjuster{Weight: 0.37},
			&MinimumWishlistBundleAdjuster{Minimum: 13.0},
			&PercentWishlistBundleAdjuster{Percent: 16.7},
			&FlaggedWishlistBundleAdjuster{Flags: flagsValue, Flag: "wishlist-bundle-legacy", Percent: -6.5},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 41042.6,
	}
}

// WishlistBundleView how screens and exports show a wishlist bundle.
type WishlistBundleView struct {
	Code         string
	Label        string
	Phone        string
	NotesText    string
	ReorderPoint string
	Pinned       string
	MarginRate   string
	WindowDays   string
	RegionText   string
	StatusLabel  string
}

func ToWishlistBundleView(item *WishlistBundle) *WishlistBundleView {
	return &WishlistBundleView{
		Code:         item.Code,
		Label:        item.Label,
		Phone:        item.Phone,
		NotesText:    text.Truncate(item.Notes, 40),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		WindowDays:   strconv.Itoa(item.WindowDays),
		RegionText:   item.Region,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistBundleViews(items []*WishlistBundle) []*WishlistBundleView {
	views := []*WishlistBundleView{}
	for _, item := range items {
		views = append(views, ToWishlistBundleView(item))
	}
	return views
}

func SumWishlistBundleView(view *WishlistBundleView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedReorderPoint) + parsedMarginRate + float64(parsedWindowDays), nil
}

// WishlistBundleCoordinator moves wishlist bundles through their life cycle and keeps a journal of what it
// did.
type WishlistBundleCoordinator struct {
	Store     WishlistBundleStore
	Validator *WishlistBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistBundleEngine
}

func (w *WishlistBundleCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistBundleCoordinator) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist bundle %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistBundleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (w *WishlistBundleCoordinator) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist bundle %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistBundleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (w *WishlistBundleCoordinator) Quote(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist bundle %v not found", code)
	}
	result := w.Engine.Compute(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistBundleCoordinator) Scan(cutoff int) int {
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

func NewWishlistBundleCoordinator(store WishlistBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *WishlistBundleCoordinator {
	return &WishlistBundleCoordinator{
		Store:     store,
		Validator: DefaultWishlistBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistBundleEngine(flagsValue),
	}
}

func WishlistBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MergeWishlistBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWishlistBundle runs the default retry policy against a probe that succeeds late.
func ProbeWishlistBundle() int {
	policy := retry.DefaultPolicy("wishlist-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
