package segment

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

// WishlistAdjustmentStatus where a wishlist adjustment is in its life cycle.
type WishlistAdjustmentStatus string

const (
	WishlistAdjustmentStatusRequested WishlistAdjustmentStatus = "requested"
	WishlistAdjustmentStatusGranted   WishlistAdjustmentStatus = "granted"
	WishlistAdjustmentStatusRevoked   WishlistAdjustmentStatus = "revoked"
	WishlistAdjustmentStatusExpired   WishlistAdjustmentStatus = "expired"
)

// WishlistAdjustment is the record of a wishlist adjustment and its current status.
type WishlistAdjustment struct {
	Code         string
	Title        string
	Description  string
	PromoCode    string
	Cost         float64
	ContactEmail string
	Revision     int
	ReorderPoint int
	Status       WishlistAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistAdjustment) IsTerminal() bool {
	switch w.Status {
	case WishlistAdjustmentStatusExpired:
		return true
	}
	return false
}

func (w *WishlistAdjustment) CanMoveTo(next WishlistAdjustmentStatus) bool {
	switch w.Status {
	case WishlistAdjustmentStatusRequested:
		switch next {
		case WishlistAdjustmentStatusExpired:
			return true
		}
		return false
	case WishlistAdjustmentStatusGranted:
		return next == WishlistAdjustmentStatusExpired
	case WishlistAdjustmentStatusRevoked:
		return next == WishlistAdjustmentStatusExpired
	}
	return false
}

func (w *WishlistAdjustment) MoveTo(next WishlistAdjustmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist adjustment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Revision += 1
	return nil
}

func (w *WishlistAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "wishlist adjustment", w.Code)
}

func (w *WishlistAdjustment) AdjustedVolume() float64 {
	return math.Round(float64(w.Revision)*w.Cost*100) / 100
}

func (w *WishlistAdjustment) Copy() *WishlistAdjustment {
	return &WishlistAdjustment{
		Code:         w.Code,
		Title:        w.Title,
		Description:  w.Description,
		PromoCode:    w.PromoCode,
		Cost:         w.Cost,
		ContactEmail: w.ContactEmail,
		Revision:     w.Revision,
		ReorderPoint: w.ReorderPoint,
		Status:       w.Status,
	}
}

func (w *WishlistAdjustment) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWishlistAdjustment starts a wishlist adjustment in status requested.
func NewWishlistAdjustment(code string, title string) *WishlistAdjustment {
	return &WishlistAdjustment{
		Code:         code,
		Title:        title,
		Description:  "",
		PromoCode:    "",
		Cost:         0.0,
		ContactEmail: "",
		Revision:     0,
		ReorderPoint: 0,
		Status:       WishlistAdjustmentStatusRequested,
	}
}

// WishlistAdjustmentRule is a rule a wishlist adjustment must pass. Check returns its problems, or none.
type WishlistAdjustmentRule interface {
	Check(item *WishlistAdjustment) []string
}

type WishlistAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ WishlistAdjustmentRule = (*WishlistAdjustmentCodeLengthRule)(nil)

func (w *WishlistAdjustmentCodeLengthRule) Check(item *WishlistAdjustment) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistAdjustmentRequiredDescriptionRule struct {
	Message string
}

var _ WishlistAdjustmentRule = (*WishlistAdjustmentRequiredDescriptionRule)(nil)

func (w *WishlistAdjustmentRequiredDescriptionRule) Check(item *WishlistAdjustment) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistAdjustmentAllowedCodeRule struct {
	Allowed []string
}

var _ WishlistAdjustmentRule = (*WishlistAdjustmentAllowedCodeRule)(nil)

func (w *WishlistAdjustmentAllowedCodeRule) Check(item *WishlistAdjustment) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type WishlistAdjustmentPromoCodeLengthRule struct {
	MaxLength int
}

var _ WishlistAdjustmentRule = (*WishlistAdjustmentPromoCodeLengthRule)(nil)

func (w *WishlistAdjustmentPromoCodeLengthRule) Check(item *WishlistAdjustment) []string {
	size := len(item.PromoCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistAdjustmentRequiredTitleRule struct {
	Message string
}

var _ WishlistAdjustmentRule = (*WishlistAdjustmentRequiredTitleRule)(nil)

func (w *WishlistAdjustmentRequiredTitleRule) Check(item *WishlistAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistAdjustmentValidator runs every rule of a wishlist adjustment.
type WishlistAdjustmentValidator struct {
	Rules []WishlistAdjustmentRule
}

func (w *WishlistAdjustmentValidator) Validate(item *WishlistAdjustment) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistAdjustmentValidator) RequireValid(item *WishlistAdjustment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistAdjustmentValidator) ValidateAll(items []*WishlistAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistAdjustmentValidator() *WishlistAdjustmentValidator {
	return &WishlistAdjustmentValidator{
		Rules: []WishlistAdjustmentRule{
			&WishlistAdjustmentCodeLengthRule{MaxLength: 80},
			&WishlistAdjustmentRequiredDescriptionRule{Message: "wishlist adjustment needs a value"},
			&WishlistAdjustmentAllowedCodeRule{Allowed: []string{"default", "regional", "adaptive"}},
			&WishlistAdjustmentPromoCodeLengthRule{MaxLength: 255},
			&WishlistAdjustmentRequiredTitleRule{Message: "wishlist adjustment needs this field"},
		},
	}
}

// WishlistAdjustmentStore keeps wishlist adjustments by code.
type WishlistAdjustmentStore interface {
	Find(code string) (*WishlistAdjustment, bool)
	Save(item *WishlistAdjustment)
	Remove(code string) bool
	List() []*WishlistAdjustment
}

// MemoryWishlistAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryWishlistAdjustmentStore struct {
	Items map[string]*WishlistAdjustment
	Order []string
}

var _ WishlistAdjustmentStore = (*MemoryWishlistAdjustmentStore)(nil)

func (m *MemoryWishlistAdjustmentStore) Find(code string) (*WishlistAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistAdjustmentStore) Save(item *WishlistAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryWishlistAdjustmentStore) List() []*WishlistAdjustment {
	out := []*WishlistAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistAdjustmentStore() WishlistAdjustmentStore {
	return &MemoryWishlistAdjustmentStore{Items: map[string]*WishlistAdjustment{}, Order: []string{}}
}

// CachedWishlistAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedWishlistAdjustmentStore struct {
	Inner  WishlistAdjustmentStore
	Cache  *cache.TTLCache[*WishlistAdjustment]
	Hits   int
	Misses int
}

var _ WishlistAdjustmentStore = (*CachedWishlistAdjustmentStore)(nil)

func (c *CachedWishlistAdjustmentStore) Find(code string) (*WishlistAdjustment, bool) {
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

func (c *CachedWishlistAdjustmentStore) Save(item *WishlistAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistAdjustmentStore) List() []*WishlistAdjustment {
	return c.Inner.List()
}

func NewCachedWishlistAdjustmentStore(inner WishlistAdjustmentStore, ttl int, clockValue clock.Clock) WishlistAdjustmentStore {
	return &CachedWishlistAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistAdjustmentQuery selects wishlist adjustments. Empty fields match all.
type WishlistAdjustmentQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (w *WishlistAdjustmentQuery) Matches(item *WishlistAdjustment) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.Revision < w.MinRevision {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistAdjustmentQuery) Apply(items []*WishlistAdjustment) []*WishlistAdjustment {
	matched := collections.Filter(items, func(candidate *WishlistAdjustment) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistAdjustments(store WishlistAdjustmentStore, query *WishlistAdjustmentQuery) []*WishlistAdjustment {
	return query.Apply(store.List())
}

// WishlistAdjustmentStep is one step of the wishlist adjustment calculation.
type WishlistAdjustmentStep interface {
	Describe() string
	Adjust(item *WishlistAdjustment, value float64) float64
}

type CapWishlistAdjustmentAdjuster struct {
	Cap float64
}

var _ WishlistAdjustmentStep = (*CapWishlistAdjustmentAdjuster)(nil)

func (c *CapWishlistAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistAdjustmentAdjuster) Adjust(item *WishlistAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredWishlistAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistAdjustmentStep = (*TieredWishlistAdjustmentAdjuster)(nil)

func (twaa *TieredWishlistAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twaa.Bounds))
}

func (twaa *TieredWishlistAdjustmentAdjuster) Adjust(item *WishlistAdjustment, value float64) float64 {
	for index := range len(twaa.Bounds) {
		if value <= twaa.Bounds[index] && index < len(twaa.Rates) {
			return value * twaa.Rates[index]
		}
	}
	return value
}

type FlaggedWishlistAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistAdjustmentStep = (*FlaggedWishlistAdjustmentAdjuster)(nil)

func (f *FlaggedWishlistAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistAdjustmentAdjuster) Adjust(item *WishlistAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingWishlistAdjustmentAdjuster struct {
	Step float64
}

var _ WishlistAdjustmentStep = (*RoundingWishlistAdjustmentAdjuster)(nil)

func (r *RoundingWishlistAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistAdjustmentAdjuster) Adjust(item *WishlistAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WishlistAdjustmentEngine runs the wishlist adjustment steps in order and keeps a trace of each.
type WishlistAdjustmentEngine struct {
	Steps   []WishlistAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistAdjustmentEngine) Evaluate(item *WishlistAdjustment) float64 {
	current := item.AdjustedVolume()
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

func (w *WishlistAdjustmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistAdjustmentEngine) EvaluateAll(items []*WishlistAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWishlistAdjustmentEngine(flagsValue *flags.Registry) *WishlistAdjustmentEngine {
	return &WishlistAdjustmentEngine{
		Steps: []WishlistAdjustmentStep{
			&CapWishlistAdjustmentAdjuster{Cap: 3998.0},
			&TieredWishlistAdjustmentAdjuster{
				Bounds: []float64{3586.0, 7076.0, 7973.0},
				Rates:  []float64{0.92, 0.89, 0.88},
			},
			&FlaggedWishlistAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "wishlist-adjustment-default",
				Percent: 8.7,
			},
			&RoundingWishlistAdjustmentAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 61240.4,
	}
}

// WishlistAdjustmentView how screens and exports show a wishlist adjustment.
type WishlistAdjustmentView struct {
	CodeText         string
	Title            string
	Description      string
	PromoCode        string
	Cost             string
	ContactEmail     string
	Revision         string
	ReorderPointText string
	StatusLabel      string
}

func ToWishlistAdjustmentView(item *WishlistAdjustment) *WishlistAdjustmentView {
	return &WishlistAdjustmentView{
		CodeText:         text.Truncate(item.Code, 80),
		Title:            item.Title,
		Description:      text.Truncate(item.Description, 64),
		PromoCode:        item.PromoCode,
		Cost:             strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ContactEmail:     item.ContactEmail,
		Revision:         strconv.Itoa(item.Revision),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistAdjustmentViews(items []*WishlistAdjustment) []*WishlistAdjustmentView {
	views := []*WishlistAdjustmentView{}
	for _, item := range items {
		views = append(views, ToWishlistAdjustmentView(item))
	}
	return views
}

func SumWishlistAdjustmentView(view *WishlistAdjustmentView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedCost + float64(parsedRevision) + float64(parsedReorderPoint), nil
}

// WishlistAdjustmentCoordinator moves wishlist adjustments through their life cycle and keeps a journal of
// what it did.
type WishlistAdjustmentCoordinator struct {
	Store     WishlistAdjustmentStore
	Validator *WishlistAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistAdjustmentEngine
}

func (w *WishlistAdjustmentCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistAdjustmentCoordinator) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist adjustment %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistAdjustmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WishlistAdjustmentCoordinator) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist adjustment %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistAdjustmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WishlistAdjustmentCoordinator) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist adjustment %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistAdjustmentCoordinator) Audit(cutoff int) int {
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

func NewWishlistAdjustmentCoordinator(store WishlistAdjustmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *WishlistAdjustmentCoordinator {
	return &WishlistAdjustmentCoordinator{
		Store:     store,
		Validator: DefaultWishlistAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistAdjustmentEngine(flagsValue),
	}
}

func WishlistAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ClassifyWishlistAdjustment names the band a wishlist adjustment score falls in.
func ClassifyWishlistAdjustment(score float64) string {
	if score < 54.8 {
		return "ok"
	}
	if score < 65.7 {
		return "watch"
	}
	if score < 76.7 {
		return "minimal"
	}
	if score < 87.2 {
		return "medium"
	}
	return "critical"
}
