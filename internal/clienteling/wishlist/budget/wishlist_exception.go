package budget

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

// WishlistExceptionStatus where a wishlist exception is in its life cycle.
type WishlistExceptionStatus string

const (
	WishlistExceptionStatusOpen     WishlistExceptionStatus = "open"
	WishlistExceptionStatusInReview WishlistExceptionStatus = "in_review"
	WishlistExceptionStatusResolved WishlistExceptionStatus = "resolved"
	WishlistExceptionStatusReopened WishlistExceptionStatus = "reopened"
	WishlistExceptionStatusArchived WishlistExceptionStatus = "archived"
)

// WishlistException is a wishlist exception as the wishlist team keeps it.
type WishlistException struct {
	Code         string
	Name         string
	Description  string
	Priority     int
	ReorderPoint int
	Attempts     int
	Region       string
	Visible      bool
	WindowDays   int
	ExpiresAt    int
	Status       WishlistExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistException) IsTerminal() bool {
	switch w.Status {
	case WishlistExceptionStatusArchived:
		return true
	}
	return false
}

func (w *WishlistException) CanMoveTo(next WishlistExceptionStatus) bool {
	switch w.Status {
	case WishlistExceptionStatusOpen:
		switch next {
		case WishlistExceptionStatusReopened, WishlistExceptionStatusArchived:
			return true
		}
		return false
	case WishlistExceptionStatusInReview:
		return next == WishlistExceptionStatusReopened
	case WishlistExceptionStatusResolved:
		return next == WishlistExceptionStatusReopened || next == WishlistExceptionStatusArchived
	case WishlistExceptionStatusReopened:
		return next == WishlistExceptionStatusArchived
	}
	return false
}

func (w *WishlistException) MoveTo(next WishlistExceptionStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist exception %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistException) Label() string {
	return fmt.Sprintf("%v %v", "wishlist exception", w.Code)
}

func (w *WishlistException) NetLoad() float64 {
	return math.Round((float64(w.ReorderPoint)-float64(w.Attempts))*100) / 100
}

func (w *WishlistException) Copy() *WishlistException {
	return &WishlistException{
		Code:         w.Code,
		Name:         w.Name,
		Description:  w.Description,
		Priority:     w.Priority,
		ReorderPoint: w.ReorderPoint,
		Attempts:     w.Attempts,
		Region:       w.Region,
		Visible:      w.Visible,
		WindowDays:   w.WindowDays,
		ExpiresAt:    w.ExpiresAt,
		Status:       w.Status,
	}
}

func (w *WishlistException) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWishlistException starts a wishlist exception in status open.
func NewWishlistException(code string, name string) *WishlistException {
	return &WishlistException{
		Code:         code,
		Name:         name,
		Description:  "",
		Priority:     0,
		ReorderPoint: 0,
		Attempts:     0,
		Region:       "",
		Visible:      false,
		WindowDays:   0,
		ExpiresAt:    0,
		Status:       WishlistExceptionStatusOpen,
	}
}

// WishlistExceptionRule is a rule a wishlist exception must pass. Check returns its problems, or none.
type WishlistExceptionRule interface {
	Check(item *WishlistException) []string
}

type WishlistExceptionPriorityRangeRule struct {
	Min int
	Max int
}

var _ WishlistExceptionRule = (*WishlistExceptionPriorityRangeRule)(nil)

func (w *WishlistExceptionPriorityRangeRule) Check(item *WishlistException) []string {
	value := item.Priority
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistExceptionDescriptionLengthRule struct {
	MaxLength int
}

var _ WishlistExceptionRule = (*WishlistExceptionDescriptionLengthRule)(nil)

func (w *WishlistExceptionDescriptionLengthRule) Check(item *WishlistException) []string {
	size := len(item.Description)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistExceptionVisibleGuardRule struct {
	Limit int
}

var _ WishlistExceptionRule = (*WishlistExceptionVisibleGuardRule)(nil)

func (w *WishlistExceptionVisibleGuardRule) Check(item *WishlistException) []string {
	if item.Visible && item.Priority > w.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while visible", item.Priority, w.Limit)}
	}
	return []string{}
}

type WishlistExceptionRequiredRegionRule struct {
	Message string
}

var _ WishlistExceptionRule = (*WishlistExceptionRequiredRegionRule)(nil)

func (w *WishlistExceptionRequiredRegionRule) Check(item *WishlistException) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistExceptionRequiredDescriptionRule struct {
	Message string
}

var _ WishlistExceptionRule = (*WishlistExceptionRequiredDescriptionRule)(nil)

func (w *WishlistExceptionRequiredDescriptionRule) Check(item *WishlistException) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistExceptionRequiredNameRule struct {
	Message string
}

var _ WishlistExceptionRule = (*WishlistExceptionRequiredNameRule)(nil)

func (w *WishlistExceptionRequiredNameRule) Check(item *WishlistException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistExceptionValidator runs every rule of a wishlist exception.
type WishlistExceptionValidator struct {
	Rules []WishlistExceptionRule
}

func (w *WishlistExceptionValidator) Validate(item *WishlistException) []string {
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

func (w *WishlistExceptionValidator) RequireValid(item *WishlistException) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistExceptionValidator) ValidateAll(items []*WishlistException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistExceptionValidator() *WishlistExceptionValidator {
	return &WishlistExceptionValidator{
		Rules: []WishlistExceptionRule{
			&WishlistExceptionPriorityRangeRule{Min: 16, Max: 86400},
			&WishlistExceptionDescriptionLengthRule{MaxLength: 120},
			&WishlistExceptionVisibleGuardRule{Limit: 80},
			&WishlistExceptionRequiredRegionRule{Message: "wishlist exception needs a value"},
			&WishlistExceptionRequiredDescriptionRule{Message: "wishlist exception needs a value"},
			&WishlistExceptionRequiredNameRule{Message: "wishlist exception needs a value"},
		},
	}
}

// WishlistExceptionStore keeps wishlist exceptions by code.
type WishlistExceptionStore interface {
	Find(code string) (*WishlistException, bool)
	Save(item *WishlistException)
	Remove(code string) bool
	List() []*WishlistException
}

// MemoryWishlistExceptionStore keeps records in memory, in the order they were first saved.
type MemoryWishlistExceptionStore struct {
	Items map[string]*WishlistException
	Order []string
}

var _ WishlistExceptionStore = (*MemoryWishlistExceptionStore)(nil)

func (m *MemoryWishlistExceptionStore) Find(code string) (*WishlistException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistExceptionStore) Save(item *WishlistException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistExceptionStore) Remove(code string) bool {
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

func (m *MemoryWishlistExceptionStore) List() []*WishlistException {
	out := []*WishlistException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistExceptionStore() WishlistExceptionStore {
	return &MemoryWishlistExceptionStore{Items: map[string]*WishlistException{}, Order: []string{}}
}

// CachedWishlistExceptionStore serves reads from a short-lived cache in front of another store.
type CachedWishlistExceptionStore struct {
	Inner  WishlistExceptionStore
	Cache  *cache.TTLCache[*WishlistException]
	Hits   int
	Misses int
}

var _ WishlistExceptionStore = (*CachedWishlistExceptionStore)(nil)

func (c *CachedWishlistExceptionStore) Find(code string) (*WishlistException, bool) {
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

func (c *CachedWishlistExceptionStore) Save(item *WishlistException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistExceptionStore) List() []*WishlistException {
	return c.Inner.List()
}

func NewCachedWishlistExceptionStore(inner WishlistExceptionStore, ttl int, clockValue clock.Clock) WishlistExceptionStore {
	return &CachedWishlistExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistExceptionQuery selects wishlist exceptions. Empty fields match all.
type WishlistExceptionQuery struct {
	Region          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (w *WishlistExceptionQuery) Matches(item *WishlistException) bool {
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

func (w *WishlistExceptionQuery) Apply(items []*WishlistException) []*WishlistException {
	matched := collections.Filter(items, func(candidate *WishlistException) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistExceptions(store WishlistExceptionStore, query *WishlistExceptionQuery) []*WishlistException {
	return query.Apply(store.List())
}

// WishlistExceptionModifier is one step of the wishlist exception calculation.
type WishlistExceptionModifier interface {
	Describe() string
	Adjust(item *WishlistException, value float64) float64
}

type TieredWishlistExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistExceptionModifier = (*TieredWishlistExceptionAdjuster)(nil)

func (twea *TieredWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twea.Bounds))
}

func (twea *TieredWishlistExceptionAdjuster) Adjust(item *WishlistException, value float64) float64 {
	for index := range len(twea.Bounds) {
		if value <= twea.Bounds[index] && index < len(twea.Rates) {
			return value * twea.Rates[index]
		}
	}
	return value
}

type CapWishlistExceptionAdjuster struct {
	Cap float64
}

var _ WishlistExceptionModifier = (*CapWishlistExceptionAdjuster)(nil)

func (c *CapWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistExceptionAdjuster) Adjust(item *WishlistException, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedWishlistExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistExceptionModifier = (*FlaggedWishlistExceptionAdjuster)(nil)

func (f *FlaggedWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistExceptionAdjuster) Adjust(item *WishlistException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingWishlistExceptionAdjuster struct {
	Step float64
}

var _ WishlistExceptionModifier = (*RoundingWishlistExceptionAdjuster)(nil)

func (r *RoundingWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistExceptionAdjuster) Adjust(item *WishlistException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumWishlistExceptionAdjuster struct {
	Minimum float64
}

var _ WishlistExceptionModifier = (*MinimumWishlistExceptionAdjuster)(nil)

func (m *MinimumWishlistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistExceptionAdjuster) Adjust(item *WishlistException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type WishlistExceptionWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ WishlistExceptionModifier = (*WishlistExceptionWindowDaysOffsetAdjuster)(nil)

func (w *WishlistExceptionWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", w.Weight)
}

func (w *WishlistExceptionWindowDaysOffsetAdjuster) Adjust(item *WishlistException, value float64) float64 {
	return value + float64(item.WindowDays)*w.Weight
}

// WishlistExceptionEngine runs the wishlist exception steps in order and keeps a trace of each.
type WishlistExceptionEngine struct {
	Steps   []WishlistExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistExceptionEngine) Run(item *WishlistException) float64 {
	current := item.NetLoad()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WishlistExceptionEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistExceptionEngine) EvaluateAll(items []*WishlistException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWishlistExceptionEngine(flagsValue *flags.Registry) *WishlistExceptionEngine {
	return &WishlistExceptionEngine{
		Steps: []WishlistExceptionModifier{
			&TieredWishlistExceptionAdjuster{
				Bounds: []float64{1137.0, 4346.0, 6968.0},
				Rates:  []float64{1.01, 1.0, 0.85},
			},
			&CapWishlistExceptionAdjuster{Cap: 29078.0},
			&FlaggedWishlistExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "wishlist-exception-strict",
				Percent: -7.3,
			},
			&RoundingWishlistExceptionAdjuster{Step: 0.25},
			&MinimumWishlistExceptionAdjuster{Minimum: 3.1},
			&WishlistExceptionWindowDaysOffsetAdjuster{Weight: 0.28},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 14070.9,
	}
}

// WishlistExceptionView how screens and exports show a wishlist exception.
type WishlistExceptionView struct {
	Code            string
	Name            string
	DescriptionText string
	Priority        string
	ReorderPoint    string
	Attempts        string
	Region          string
	Visible         string
	WindowDays      string
	ExpiresAt       string
	StatusLabel     string
}

func ToWishlistExceptionView(item *WishlistException) *WishlistExceptionView {
	return &WishlistExceptionView{
		Code:            item.Code,
		Name:            item.Name,
		DescriptionText: item.Description,
		Priority:        strconv.Itoa(item.Priority),
		ReorderPoint:    strconv.Itoa(item.ReorderPoint),
		Attempts:        strconv.Itoa(item.Attempts),
		Region:          text.Truncate(item.Region, 40),
		Visible:         fmt.Sprintf("%v", item.Visible),
		WindowDays:      strconv.Itoa(item.WindowDays),
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistExceptionViews(items []*WishlistException) []*WishlistExceptionView {
	views := []*WishlistExceptionView{}
	for _, item := range items {
		views = append(views, ToWishlistExceptionView(item))
	}
	return views
}

func SumWishlistExceptionView(view *WishlistExceptionView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedPriority) + float64(parsedReorderPoint) + float64(parsedAttempts), nil
}

// WishlistExceptionReport totals of wishlist exceptions by region.
type WishlistExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistExceptionReport) Render() string {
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

func BuildWishlistExceptionReport(title string, items []*WishlistException, clockValue clock.Clock) *WishlistExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &WishlistExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WishlistExceptionManager moves wishlist exceptions through their life cycle and keeps a journal of what it
// did.
type WishlistExceptionManager struct {
	Store     WishlistExceptionStore
	Validator *WishlistExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistExceptionEngine
}

func (w *WishlistExceptionManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistExceptionManager) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist exception %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistExceptionStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (w *WishlistExceptionManager) Retire(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist exception %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistExceptionStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (w *WishlistExceptionManager) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist exception %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistExceptionManager) ReviewStale(cutoff int) int {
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

func NewWishlistExceptionManager(store WishlistExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *WishlistExceptionManager {
	return &WishlistExceptionManager{
		Store:     store,
		Validator: DefaultWishlistExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistExceptionEngine(flagsValue),
	}
}

// NormalizeWishlistExceptionCode puts a wishlist exception code in its canonical WE- form.
func NormalizeWishlistExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WE-") {
		return clean
	}
	return fmt.Sprintf("WE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// WishlistExceptionBudgetFit counts how many amounts fit in a budget of 25218.0, in order.
func WishlistExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25218.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
