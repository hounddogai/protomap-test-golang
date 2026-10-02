package manifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistEntryStatus where a wishlist entry is in its life cycle.
type WishlistEntryStatus string

const (
	WishlistEntryStatusIdle     WishlistEntryStatus = "idle"
	WishlistEntryStatusWarming  WishlistEntryStatus = "warming"
	WishlistEntryStatusReady    WishlistEntryStatus = "ready"
	WishlistEntryStatusDraining WishlistEntryStatus = "draining"
	WishlistEntryStatusStopped  WishlistEntryStatus = "stopped"
)

// WishlistEntry is the record of a wishlist entry and its current status.
type WishlistEntry struct {
	Code         string
	Label        string
	Unit         string
	Ratio        float64
	DiscountRate float64
	Capacity     int
	Category     string
	Segment      string
	Threshold    float64
	Status       WishlistEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistEntry) IsTerminal() bool {
	switch w.Status {
	case WishlistEntryStatusStopped:
		return true
	}
	return false
}

func (w *WishlistEntry) CanMoveTo(next WishlistEntryStatus) bool {
	switch w.Status {
	case WishlistEntryStatusIdle:
		return next == WishlistEntryStatusDraining
	case WishlistEntryStatusWarming:
		return next == WishlistEntryStatusStopped
	case WishlistEntryStatusReady:
		switch next {
		case WishlistEntryStatusDraining, WishlistEntryStatusStopped:
			return true
		}
		return false
	case WishlistEntryStatusDraining:
		switch next {
		case WishlistEntryStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistEntry) MoveTo(next WishlistEntryStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist entry %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistEntry) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Label)
}

func (w *WishlistEntry) NetValue() float64 {
	return math.Round(w.Threshold*float64(w.Capacity)*100) / 100
}

func (w *WishlistEntry) Copy() *WishlistEntry {
	return &WishlistEntry{
		Code:         w.Code,
		Label:        w.Label,
		Unit:         w.Unit,
		Ratio:        w.Ratio,
		DiscountRate: w.DiscountRate,
		Capacity:     w.Capacity,
		Category:     w.Category,
		Segment:      w.Segment,
		Threshold:    w.Threshold,
		Status:       w.Status,
	}
}

func (w *WishlistEntry) GroupKey() string {
	return text.Normalize(w.Unit)
}

// NewWishlistEntry starts a wishlist entry in status idle.
func NewWishlistEntry(code string, label string) *WishlistEntry {
	return &WishlistEntry{
		Code:         code,
		Label:        label,
		Unit:         "",
		Ratio:        0.0,
		DiscountRate: 0.0,
		Capacity:     0,
		Category:     "",
		Segment:      "",
		Threshold:    0.0,
		Status:       WishlistEntryStatusIdle,
	}
}

// WishlistEntryRule is a rule a wishlist entry must pass. Check returns its problems, or none.
type WishlistEntryRule interface {
	Check(item *WishlistEntry) []string
}

type WishlistEntryRequiredLabelRule struct {
	Message string
}

var _ WishlistEntryRule = (*WishlistEntryRequiredLabelRule)(nil)

func (w *WishlistEntryRequiredLabelRule) Check(item *WishlistEntry) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistEntryRequiredUnitRule struct {
	Message string
}

var _ WishlistEntryRule = (*WishlistEntryRequiredUnitRule)(nil)

func (w *WishlistEntryRequiredUnitRule) Check(item *WishlistEntry) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistEntryRequiredCategoryRule struct {
	Message string
}

var _ WishlistEntryRule = (*WishlistEntryRequiredCategoryRule)(nil)

func (w *WishlistEntryRequiredCategoryRule) Check(item *WishlistEntry) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistEntryCategoryLengthRule struct {
	MaxLength int
}

var _ WishlistEntryRule = (*WishlistEntryCategoryLengthRule)(nil)

func (w *WishlistEntryCategoryLengthRule) Check(item *WishlistEntry) []string {
	size := len(item.Category)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistEntryLabelLengthRule struct {
	MaxLength int
}

var _ WishlistEntryRule = (*WishlistEntryLabelLengthRule)(nil)

func (w *WishlistEntryLabelLengthRule) Check(item *WishlistEntry) []string {
	size := len(item.Label)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistEntryValidator runs every rule of a wishlist entry.
type WishlistEntryValidator struct {
	Rules []WishlistEntryRule
}

func (w *WishlistEntryValidator) Validate(item *WishlistEntry) []string {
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

func (w *WishlistEntryValidator) RequireValid(item *WishlistEntry) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistEntryValidator) ValidateAll(items []*WishlistEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistEntryValidator() *WishlistEntryValidator {
	return &WishlistEntryValidator{
		Rules: []WishlistEntryRule{
			&WishlistEntryRequiredLabelRule{Message: "wishlist entry needs this field"},
			&WishlistEntryRequiredUnitRule{Message: "wishlist entry needs a value"},
			&WishlistEntryRequiredCategoryRule{Message: "wishlist entry needs a value"},
			&WishlistEntryCategoryLengthRule{MaxLength: 255},
			&WishlistEntryLabelLengthRule{MaxLength: 64},
		},
	}
}

// WishlistEntryStore keeps wishlist entries by code.
type WishlistEntryStore interface {
	Find(code string) (*WishlistEntry, bool)
	Save(item *WishlistEntry)
	Remove(code string) bool
	List() []*WishlistEntry
}

// MemoryWishlistEntryStore keeps records in memory, in the order they were first saved.
type MemoryWishlistEntryStore struct {
	Items map[string]*WishlistEntry
	Order []string
}

var _ WishlistEntryStore = (*MemoryWishlistEntryStore)(nil)

func (m *MemoryWishlistEntryStore) Find(code string) (*WishlistEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistEntryStore) Save(item *WishlistEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistEntryStore) Remove(code string) bool {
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

func (m *MemoryWishlistEntryStore) List() []*WishlistEntry {
	out := []*WishlistEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistEntryStore() WishlistEntryStore {
	return &MemoryWishlistEntryStore{Items: map[string]*WishlistEntry{}, Order: []string{}}
}

// CachedWishlistEntryStore serves reads from a short-lived cache in front of another store.
type CachedWishlistEntryStore struct {
	Inner  WishlistEntryStore
	Cache  *cache.TTLCache[*WishlistEntry]
	Hits   int
	Misses int
}

var _ WishlistEntryStore = (*CachedWishlistEntryStore)(nil)

func (c *CachedWishlistEntryStore) Find(code string) (*WishlistEntry, bool) {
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

func (c *CachedWishlistEntryStore) Save(item *WishlistEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistEntryStore) List() []*WishlistEntry {
	return c.Inner.List()
}

func NewCachedWishlistEntryStore(inner WishlistEntryStore, ttl int, clockValue clock.Clock) WishlistEntryStore {
	return &CachedWishlistEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistEntry](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistEntryQuery selects wishlist entries. Empty fields match all.
type WishlistEntryQuery struct {
	Unit     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (w *WishlistEntryQuery) Matches(item *WishlistEntry) bool {
	if w.Unit != "" && text.Normalize(item.Unit) != text.Normalize(w.Unit) {
		return false
	}
	if item.Ratio < w.MinRatio {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistEntryQuery) Apply(items []*WishlistEntry) []*WishlistEntry {
	matched := collections.Filter(items, func(candidate *WishlistEntry) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistEntries(store WishlistEntryStore, query *WishlistEntryQuery) []*WishlistEntry {
	return query.Apply(store.List())
}

// WishlistEntryFactor is one step of the wishlist entry calculation.
type WishlistEntryFactor interface {
	Describe() string
	Adjust(item *WishlistEntry, value float64) float64
}

type WishlistEntryRatioOffsetAdjuster struct {
	Weight float64
}

var _ WishlistEntryFactor = (*WishlistEntryRatioOffsetAdjuster)(nil)

func (w *WishlistEntryRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", w.Weight)
}

func (w *WishlistEntryRatioOffsetAdjuster) Adjust(item *WishlistEntry, value float64) float64 {
	return value + item.Ratio*w.Weight
}

type UnitWishlistEntryAdjuster struct {
	Factors map[string]float64
}

var _ WishlistEntryFactor = (*UnitWishlistEntryAdjuster)(nil)

func (u *UnitWishlistEntryAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitWishlistEntryAdjuster) Adjust(item *WishlistEntry, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentWishlistEntryAdjuster struct {
	Percent float64
}

var _ WishlistEntryFactor = (*PercentWishlistEntryAdjuster)(nil)

func (p *PercentWishlistEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistEntryAdjuster) Adjust(item *WishlistEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapWishlistEntryAdjuster struct {
	Cap float64
}

var _ WishlistEntryFactor = (*CapWishlistEntryAdjuster)(nil)

func (c *CapWishlistEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistEntryAdjuster) Adjust(item *WishlistEntry, value float64) float64 {
	return min(value, c.Cap)
}

// WishlistEntryEngine runs the wishlist entry steps in order and keeps a trace of each.
type WishlistEntryEngine struct {
	Steps   []WishlistEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistEntryEngine) Run(item *WishlistEntry) float64 {
	current := item.NetValue()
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

func (w *WishlistEntryEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistEntryEngine) EvaluateAll(items []*WishlistEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWishlistEntryEngine() *WishlistEntryEngine {
	return &WishlistEntryEngine{
		Steps: []WishlistEntryFactor{
			&WishlistEntryRatioOffsetAdjuster{Weight: 0.66},
			&UnitWishlistEntryAdjuster{
				Factors: map[string]float64{"retail": 0.73, "east": 0.87, "online": 1.02},
			},
			&PercentWishlistEntryAdjuster{Percent: -13.6},
			&CapWishlistEntryAdjuster{Cap: 32368.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 41869.3,
	}
}

// WishlistEntryView how screens and exports show a wishlist entry.
type WishlistEntryView struct {
	CodeText     string
	Label        string
	Unit         string
	Ratio        string
	DiscountRate string
	Capacity     string
	Category     string
	SegmentText  string
	Threshold    string
	StatusLabel  string
}

func ToWishlistEntryView(item *WishlistEntry) *WishlistEntryView {
	return &WishlistEntryView{
		CodeText:     item.Code,
		Label:        item.Label,
		Unit:         item.Unit,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Capacity:     strconv.Itoa(item.Capacity),
		Category:     item.Category,
		SegmentText:  item.Segment,
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistEntryViews(items []*WishlistEntry) []*WishlistEntryView {
	views := []*WishlistEntryView{}
	for _, item := range items {
		views = append(views, ToWishlistEntryView(item))
	}
	return views
}

func SumWishlistEntryView(view *WishlistEntryView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedRatio + parsedDiscountRate + float64(parsedCapacity), nil
}

// WishlistEntryManager moves wishlist entries through their life cycle and keeps a journal of what it did.
type WishlistEntryManager struct {
	Store     WishlistEntryStore
	Validator *WishlistEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistEntryEngine
}

func (w *WishlistEntryManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistEntryManager) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist entry %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistEntryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (w *WishlistEntryManager) Retire(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist entry %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistEntryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (w *WishlistEntryManager) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist entry %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistEntryManager) Scan(cutoff int) int {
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

func NewWishlistEntryManager(store WishlistEntryStore, clockValue clock.Clock) *WishlistEntryManager {
	return &WishlistEntryManager{
		Store:     store,
		Validator: DefaultWishlistEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistEntryEngine(),
	}
}

// WishlistEntryBudgetFit counts how many amounts fit in a budget of 33457.0, in order.
func WishlistEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33457.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyWishlistEntry names the band a wishlist entry score falls in.
func ClassifyWishlistEntry(score float64) string {
	if score < 21.2 {
		return "ok"
	}
	if score < 86.6 {
		return "watch"
	}
	return "medium"
}

// NormalizeWishlistEntryCode puts a wishlist entry code in its canonical WE- form.
func NormalizeWishlistEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WE-") {
		return clean
	}
	return fmt.Sprintf("WE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWishlistEntry runs the default retry policy against a probe that succeeds late.
func ProbeWishlistEntry() int {
	policy := retry.DefaultPolicy("wishlist-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
