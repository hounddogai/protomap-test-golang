package wishlistvariance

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistSlotStatus where a wishlist slot is in its life cycle.
type WishlistSlotStatus string

const (
	WishlistSlotStatusCreated   WishlistSlotStatus = "created"
	WishlistSlotStatusValidated WishlistSlotStatus = "validated"
	WishlistSlotStatusPublished WishlistSlotStatus = "published"
	WishlistSlotStatusRetired   WishlistSlotStatus = "retired"
)

// WishlistSlot is one wishlist slot, with what the planners need to act on it.
type WishlistSlot struct {
	Code     string
	Label    string
	SKU      string
	Sequence int
	Minimum  float64
	Ceiling  float64
	Status   WishlistSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistSlot) IsTerminal() bool {
	switch w.Status {
	case WishlistSlotStatusRetired:
		return true
	}
	return false
}

func (w *WishlistSlot) CanMoveTo(next WishlistSlotStatus) bool {
	switch w.Status {
	case WishlistSlotStatusCreated:
		switch next {
		case WishlistSlotStatusRetired:
			return true
		}
		return false
	case WishlistSlotStatusValidated:
		return next == WishlistSlotStatusPublished || next == WishlistSlotStatusRetired
	case WishlistSlotStatusPublished:
		switch next {
		case WishlistSlotStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistSlot) MoveTo(next WishlistSlotStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist slot %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistSlot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WishlistSlot) ProjectedExposure() float64 {
	return math.Round(w.Ceiling*float64(w.Sequence)*100) / 100
}

func (w *WishlistSlot) Copy() *WishlistSlot {
	return &WishlistSlot{
		Code:     w.Code,
		Label:    w.Label,
		SKU:      w.SKU,
		Sequence: w.Sequence,
		Minimum:  w.Minimum,
		Ceiling:  w.Ceiling,
		Status:   w.Status,
	}
}

func (w *WishlistSlot) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWishlistSlot starts a wishlist slot in status created.
func NewWishlistSlot(code string, label string) *WishlistSlot {
	return &WishlistSlot{
		Code:     code,
		Label:    label,
		SKU:      "",
		Sequence: 0,
		Minimum:  0.0,
		Ceiling:  0.0,
		Status:   WishlistSlotStatusCreated,
	}
}

// WishlistSlotRule is a rule a wishlist slot must pass. Check returns its problems, or none.
type WishlistSlotRule interface {
	Check(item *WishlistSlot) []string
}

type WishlistSlotRequiredSKURule struct {
	Message string
}

var _ WishlistSlotRule = (*WishlistSlotRequiredSKURule)(nil)

func (w *WishlistSlotRequiredSKURule) Check(item *WishlistSlot) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistSlotRequiredCodeRule struct {
	Message string
}

var _ WishlistSlotRule = (*WishlistSlotRequiredCodeRule)(nil)

func (w *WishlistSlotRequiredCodeRule) Check(item *WishlistSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistSlotCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistSlotRule = (*WishlistSlotCeilingRangeRule)(nil)

func (w *WishlistSlotCeilingRangeRule) Check(item *WishlistSlot) []string {
	value := item.Ceiling
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistSlotMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistSlotRule = (*WishlistSlotMinimumRangeRule)(nil)

func (w *WishlistSlotMinimumRangeRule) Check(item *WishlistSlot) []string {
	value := item.Minimum
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistSlotCodeLengthRule struct {
	MaxLength int
}

var _ WishlistSlotRule = (*WishlistSlotCodeLengthRule)(nil)

func (w *WishlistSlotCodeLengthRule) Check(item *WishlistSlot) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistSlotValidator runs every rule of a wishlist slot.
type WishlistSlotValidator struct {
	Rules []WishlistSlotRule
}

func (w *WishlistSlotValidator) Validate(item *WishlistSlot) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistSlotValidator) RequireValid(item *WishlistSlot) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistSlotValidator) ValidateAll(items []*WishlistSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistSlotValidator() *WishlistSlotValidator {
	return &WishlistSlotValidator{
		Rules: []WishlistSlotRule{
			&WishlistSlotRequiredSKURule{Message: "wishlist slot needs an entry"},
			&WishlistSlotRequiredCodeRule{Message: "wishlist slot needs a value"},
			&WishlistSlotCeilingRangeRule{Min: 1.1, Max: 394.6},
			&WishlistSlotMinimumRangeRule{Min: 3.1, Max: 587.2},
			&WishlistSlotCodeLengthRule{MaxLength: 86400},
		},
	}
}

// WishlistSlotStore keeps wishlist slots by code.
type WishlistSlotStore interface {
	Find(code string) (*WishlistSlot, bool)
	Save(item *WishlistSlot)
	Remove(code string) bool
	List() []*WishlistSlot
}

// MemoryWishlistSlotStore keeps records in memory, in the order they were first saved.
type MemoryWishlistSlotStore struct {
	Items map[string]*WishlistSlot
	Order []string
}

var _ WishlistSlotStore = (*MemoryWishlistSlotStore)(nil)

func (m *MemoryWishlistSlotStore) Find(code string) (*WishlistSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistSlotStore) Save(item *WishlistSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistSlotStore) Remove(code string) bool {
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

func (m *MemoryWishlistSlotStore) List() []*WishlistSlot {
	out := []*WishlistSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistSlotStore() WishlistSlotStore {
	return &MemoryWishlistSlotStore{Items: map[string]*WishlistSlot{}, Order: []string{}}
}

// CachedWishlistSlotStore serves reads from a short-lived cache in front of another store.
type CachedWishlistSlotStore struct {
	Inner  WishlistSlotStore
	Cache  *cache.TTLCache[*WishlistSlot]
	Hits   int
	Misses int
}

var _ WishlistSlotStore = (*CachedWishlistSlotStore)(nil)

func (c *CachedWishlistSlotStore) Find(code string) (*WishlistSlot, bool) {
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

func (c *CachedWishlistSlotStore) Save(item *WishlistSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistSlotStore) List() []*WishlistSlot {
	return c.Inner.List()
}

func NewCachedWishlistSlotStore(inner WishlistSlotStore, ttl int, clockValue clock.Clock) WishlistSlotStore {
	return &CachedWishlistSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistSlotQuery selects wishlist slots. Empty fields match all.
type WishlistSlotQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (w *WishlistSlotQuery) Matches(item *WishlistSlot) bool {
	if w.Label != "" && text.Normalize(item.Label) != text.Normalize(w.Label) {
		return false
	}
	if item.Minimum < w.MinMinimum {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistSlotQuery) Apply(items []*WishlistSlot) []*WishlistSlot {
	matched := collections.Filter(items, func(candidate *WishlistSlot) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistSlots(store WishlistSlotStore, query *WishlistSlotQuery) []*WishlistSlot {
	return query.Apply(store.List())
}

// WishlistSlotFactor is one step of the wishlist slot calculation.
type WishlistSlotFactor interface {
	Describe() string
	Adjust(item *WishlistSlot, value float64) float64
}

type MinimumWishlistSlotAdjuster struct {
	Minimum float64
}

var _ WishlistSlotFactor = (*MinimumWishlistSlotAdjuster)(nil)

func (m *MinimumWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistSlotAdjuster) Adjust(item *WishlistSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedWishlistSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistSlotFactor = (*FlaggedWishlistSlotAdjuster)(nil)

func (f *FlaggedWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistSlotAdjuster) Adjust(item *WishlistSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type WishlistSlotMinimumOffsetAdjuster struct {
	Weight float64
}

var _ WishlistSlotFactor = (*WishlistSlotMinimumOffsetAdjuster)(nil)

func (w *WishlistSlotMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", w.Weight)
}

func (w *WishlistSlotMinimumOffsetAdjuster) Adjust(item *WishlistSlot, value float64) float64 {
	return value + item.Minimum*w.Weight
}

type CapWishlistSlotAdjuster struct {
	Cap float64
}

var _ WishlistSlotFactor = (*CapWishlistSlotAdjuster)(nil)

func (c *CapWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistSlotAdjuster) Adjust(item *WishlistSlot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredWishlistSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistSlotFactor = (*TieredWishlistSlotAdjuster)(nil)

func (twsa *TieredWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twsa.Bounds))
}

func (twsa *TieredWishlistSlotAdjuster) Adjust(item *WishlistSlot, value float64) float64 {
	for index := range len(twsa.Bounds) {
		if value <= twsa.Bounds[index] && index < len(twsa.Rates) {
			return value * twsa.Rates[index]
		}
	}
	return value
}

type PercentWishlistSlotAdjuster struct {
	Percent float64
}

var _ WishlistSlotFactor = (*PercentWishlistSlotAdjuster)(nil)

func (p *PercentWishlistSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistSlotAdjuster) Adjust(item *WishlistSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// WishlistSlotEngine runs the wishlist slot steps in order and keeps a trace of each.
type WishlistSlotEngine struct {
	Steps   []WishlistSlotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistSlotEngine) Evaluate(item *WishlistSlot) float64 {
	current := item.ProjectedExposure()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WishlistSlotEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistSlotEngine) EvaluateAll(items []*WishlistSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWishlistSlotEngine(flagsValue *flags.Registry) *WishlistSlotEngine {
	return &WishlistSlotEngine{
		Steps: []WishlistSlotFactor{
			&MinimumWishlistSlotAdjuster{Minimum: 13.2},
			&FlaggedWishlistSlotAdjuster{Flags: flagsValue, Flag: "wishlist-slot-pending", Percent: -4.1},
			&WishlistSlotMinimumOffsetAdjuster{Weight: 1.56},
			&CapWishlistSlotAdjuster{Cap: 7403.0},
			&TieredWishlistSlotAdjuster{
				Bounds: []float64{530.0, 3776.0, 3863.0, 4649.0},
				Rates:  []float64{1.14, 0.95, 1.14, 1.13},
			},
			&PercentWishlistSlotAdjuster{Percent: -9.6},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 48984.0,
	}
}

// WishlistSlotView how screens and exports show a wishlist slot.
type WishlistSlotView struct {
	Code        string
	Label       string
	SKU         string
	Sequence    string
	MinimumText string
	Ceiling     string
	StatusLabel string
}

func ToWishlistSlotView(item *WishlistSlot) *WishlistSlotView {
	return &WishlistSlotView{
		Code:        item.Code,
		Label:       item.Label,
		SKU:         text.Truncate(item.SKU, 120),
		Sequence:    strconv.Itoa(item.Sequence),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistSlotViews(items []*WishlistSlot) []*WishlistSlotView {
	views := []*WishlistSlotView{}
	for _, item := range items {
		views = append(views, ToWishlistSlotView(item))
	}
	return views
}

func SumWishlistSlotView(view *WishlistSlotView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedSequence) + parsedMinimum + parsedCeiling, nil
}

// WishlistSlotManager moves wishlist slots through their life cycle and keeps a journal of what it did.
type WishlistSlotManager struct {
	Store     WishlistSlotStore
	Validator *WishlistSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistSlotEngine
}

func (w *WishlistSlotManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistSlotManager) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist slot %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistSlotStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (w *WishlistSlotManager) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist slot %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistSlotStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (w *WishlistSlotManager) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist slot %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistSlotManager) Sweep(cutoff int) int {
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

func NewWishlistSlotManager(store WishlistSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *WishlistSlotManager {
	return &WishlistSlotManager{
		Store:     store,
		Validator: DefaultWishlistSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistSlotEngine(flagsValue),
	}
}

// ClassifyWishlistSlot names the band a wishlist slot score falls in.
func ClassifyWishlistSlot(score float64) string {
	if score < 27.6 {
		return "watch"
	}
	if score < 46.0 {
		return "critical"
	}
	return "ok"
}

// WishlistSlotBudgetFit counts how many amounts fit in a budget of 25355.0, in order.
func WishlistSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25355.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeWishlistSlotCode puts a wishlist slot code in its canonical WS- form.
func NormalizeWishlistSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WS-") {
		return clean
	}
	return fmt.Sprintf("WS-%v", strings.ReplaceAll(clean, " ", "-"))
}
