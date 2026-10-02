package milestone

import (
	"fmt"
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

// WishlistAgreementStatus where a wishlist agreement is in its life cycle.
type WishlistAgreementStatus string

const (
	WishlistAgreementStatusNew     WishlistAgreementStatus = "new"
	WishlistAgreementStatusQueued  WishlistAgreementStatus = "queued"
	WishlistAgreementStatusRunning WishlistAgreementStatus = "running"
	WishlistAgreementStatusDone    WishlistAgreementStatus = "done"
	WishlistAgreementStatusFailed  WishlistAgreementStatus = "failed"
)

// WishlistAgreement is one wishlist agreement, with what the planners need to act on it.
type WishlistAgreement struct {
	Code       string
	Title      string
	Category   string
	PromoCode  string
	Source     string
	Name       string
	Brand      string
	Discount   float64
	Attributes map[string]string
	Status     WishlistAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistAgreement) IsTerminal() bool {
	switch w.Status {
	case WishlistAgreementStatusFailed:
		return true
	}
	return false
}

func (w *WishlistAgreement) CanMoveTo(next WishlistAgreementStatus) bool {
	switch w.Status {
	case WishlistAgreementStatusNew:
		switch next {
		case WishlistAgreementStatusDone:
			return true
		}
		return false
	case WishlistAgreementStatusQueued:
		return next == WishlistAgreementStatusDone
	case WishlistAgreementStatusRunning:
		switch next {
		case WishlistAgreementStatusDone:
			return true
		}
		return false
	case WishlistAgreementStatusDone:
		return next == WishlistAgreementStatusFailed
	}
	return false
}

func (w *WishlistAgreement) MoveTo(next WishlistAgreementStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist agreement %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistAgreement) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Title)
}

func (w *WishlistAgreement) Attribute(key string, fallback string) string {
	found, ok := w.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (w *WishlistAgreement) MeasuredValue() float64 {
	return w.Discount
}

func (w *WishlistAgreement) Copy() *WishlistAgreement {
	return &WishlistAgreement{
		Code:       w.Code,
		Title:      w.Title,
		Category:   w.Category,
		PromoCode:  w.PromoCode,
		Source:     w.Source,
		Name:       w.Name,
		Brand:      w.Brand,
		Discount:   w.Discount,
		Attributes: w.Attributes,
		Status:     w.Status,
	}
}

func (w *WishlistAgreement) GroupKey() string {
	return text.Normalize(w.Category)
}

// NewWishlistAgreement starts a wishlist agreement in status new.
func NewWishlistAgreement(code string, title string) *WishlistAgreement {
	return &WishlistAgreement{
		Code:       code,
		Title:      title,
		Category:   "",
		PromoCode:  "",
		Source:     "",
		Name:       "",
		Brand:      "",
		Discount:   0.0,
		Attributes: map[string]string{},
		Status:     WishlistAgreementStatusNew,
	}
}

// WishlistAgreementRule is a rule a wishlist agreement must pass. Check returns its problems, or none.
type WishlistAgreementRule interface {
	Check(item *WishlistAgreement) []string
}

type WishlistAgreementPromoCodeLengthRule struct {
	MaxLength int
}

var _ WishlistAgreementRule = (*WishlistAgreementPromoCodeLengthRule)(nil)

func (w *WishlistAgreementPromoCodeLengthRule) Check(item *WishlistAgreement) []string {
	size := len(item.PromoCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistAgreementDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistAgreementRule = (*WishlistAgreementDiscountRangeRule)(nil)

func (w *WishlistAgreementDiscountRangeRule) Check(item *WishlistAgreement) []string {
	value := item.Discount
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistAgreementCodeLengthRule struct {
	MaxLength int
}

var _ WishlistAgreementRule = (*WishlistAgreementCodeLengthRule)(nil)

func (w *WishlistAgreementCodeLengthRule) Check(item *WishlistAgreement) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistAgreementRequiredTitleRule struct {
	Message string
}

var _ WishlistAgreementRule = (*WishlistAgreementRequiredTitleRule)(nil)

func (w *WishlistAgreementRequiredTitleRule) Check(item *WishlistAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistAgreementTitleLengthRule struct {
	MaxLength int
}

var _ WishlistAgreementRule = (*WishlistAgreementTitleLengthRule)(nil)

func (w *WishlistAgreementTitleLengthRule) Check(item *WishlistAgreement) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistAgreementValidator runs every rule of a wishlist agreement.
type WishlistAgreementValidator struct {
	Rules []WishlistAgreementRule
}

func (w *WishlistAgreementValidator) Validate(item *WishlistAgreement) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistAgreementValidator) RequireValid(item *WishlistAgreement) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistAgreementValidator) ValidateAll(items []*WishlistAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistAgreementValidator() *WishlistAgreementValidator {
	return &WishlistAgreementValidator{
		Rules: []WishlistAgreementRule{
			&WishlistAgreementPromoCodeLengthRule{MaxLength: 255},
			&WishlistAgreementDiscountRangeRule{Min: 8.4, Max: 935.4},
			&WishlistAgreementCodeLengthRule{MaxLength: 86400},
			&WishlistAgreementRequiredTitleRule{Message: "wishlist agreement needs this field"},
			&WishlistAgreementTitleLengthRule{MaxLength: 120},
		},
	}
}

// WishlistAgreementStore keeps wishlist agreements by code.
type WishlistAgreementStore interface {
	Find(code string) (*WishlistAgreement, bool)
	Save(item *WishlistAgreement)
	Remove(code string) bool
	List() []*WishlistAgreement
}

// MemoryWishlistAgreementStore keeps records in memory, in the order they were first saved.
type MemoryWishlistAgreementStore struct {
	Items map[string]*WishlistAgreement
	Order []string
}

var _ WishlistAgreementStore = (*MemoryWishlistAgreementStore)(nil)

func (m *MemoryWishlistAgreementStore) Find(code string) (*WishlistAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistAgreementStore) Save(item *WishlistAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistAgreementStore) Remove(code string) bool {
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

func (m *MemoryWishlistAgreementStore) List() []*WishlistAgreement {
	out := []*WishlistAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistAgreementStore() WishlistAgreementStore {
	return &MemoryWishlistAgreementStore{Items: map[string]*WishlistAgreement{}, Order: []string{}}
}

// CachedWishlistAgreementStore serves reads from a short-lived cache in front of another store.
type CachedWishlistAgreementStore struct {
	Inner  WishlistAgreementStore
	Cache  *cache.TTLCache[*WishlistAgreement]
	Hits   int
	Misses int
}

var _ WishlistAgreementStore = (*CachedWishlistAgreementStore)(nil)

func (c *CachedWishlistAgreementStore) Find(code string) (*WishlistAgreement, bool) {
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

func (c *CachedWishlistAgreementStore) Save(item *WishlistAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistAgreementStore) List() []*WishlistAgreement {
	return c.Inner.List()
}

func NewCachedWishlistAgreementStore(inner WishlistAgreementStore, ttl int, clockValue clock.Clock) WishlistAgreementStore {
	return &CachedWishlistAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistAgreement](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistAgreementQuery selects wishlist agreements. Empty fields match all.
type WishlistAgreementQuery struct {
	Category    string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (w *WishlistAgreementQuery) Matches(item *WishlistAgreement) bool {
	if w.Category != "" && text.Normalize(item.Category) != text.Normalize(w.Category) {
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

func (w *WishlistAgreementQuery) Apply(items []*WishlistAgreement) []*WishlistAgreement {
	matched := collections.Filter(items, func(candidate *WishlistAgreement) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistAgreements(store WishlistAgreementStore, query *WishlistAgreementQuery) []*WishlistAgreement {
	return query.Apply(store.List())
}

// WishlistAgreementStep is one step of the wishlist agreement calculation.
type WishlistAgreementStep interface {
	Describe() string
	Adjust(item *WishlistAgreement, value float64) float64
}

type CategoryWishlistAgreementAdjuster struct {
	Factors map[string]float64
}

var _ WishlistAgreementStep = (*CategoryWishlistAgreementAdjuster)(nil)

func (c *CategoryWishlistAgreementAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryWishlistAgreementAdjuster) Adjust(item *WishlistAgreement, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedWishlistAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistAgreementStep = (*FlaggedWishlistAgreementAdjuster)(nil)

func (f *FlaggedWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistAgreementAdjuster) Adjust(item *WishlistAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingWishlistAgreementAdjuster struct {
	Step float64
}

var _ WishlistAgreementStep = (*RoundingWishlistAgreementAdjuster)(nil)

func (r *RoundingWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistAgreementAdjuster) Adjust(item *WishlistAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentWishlistAgreementAdjuster struct {
	Percent float64
}

var _ WishlistAgreementStep = (*PercentWishlistAgreementAdjuster)(nil)

func (p *PercentWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistAgreementAdjuster) Adjust(item *WishlistAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumWishlistAgreementAdjuster struct {
	Minimum float64
}

var _ WishlistAgreementStep = (*MinimumWishlistAgreementAdjuster)(nil)

func (m *MinimumWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistAgreementAdjuster) Adjust(item *WishlistAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredWishlistAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistAgreementStep = (*TieredWishlistAgreementAdjuster)(nil)

func (twaa *TieredWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twaa.Bounds))
}

func (twaa *TieredWishlistAgreementAdjuster) Adjust(item *WishlistAgreement, value float64) float64 {
	for index := range len(twaa.Bounds) {
		if value <= twaa.Bounds[index] && index < len(twaa.Rates) {
			return value * twaa.Rates[index]
		}
	}
	return value
}

// WishlistAgreementEngine runs the wishlist agreement steps in order and keeps a trace of each.
type WishlistAgreementEngine struct {
	Steps   []WishlistAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistAgreementEngine) Price(item *WishlistAgreement) float64 {
	current := item.MeasuredValue()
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

func (w *WishlistAgreementEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistAgreementEngine) EvaluateAll(items []*WishlistAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWishlistAgreementEngine(flagsValue *flags.Registry) *WishlistAgreementEngine {
	return &WishlistAgreementEngine{
		Steps: []WishlistAgreementStep{
			&CategoryWishlistAgreementAdjuster{
				Factors: map[string]float64{"west": 0.85, "north": 1.0, "central": 1.34},
			},
			&FlaggedWishlistAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "wishlist-agreement-adaptive",
				Percent: -2.7,
			},
			&RoundingWishlistAgreementAdjuster{Step: 0.05},
			&PercentWishlistAgreementAdjuster{Percent: 12.8},
			&MinimumWishlistAgreementAdjuster{Minimum: 12.9},
			&TieredWishlistAgreementAdjuster{
				Bounds: []float64{2136.0, 3547.0, 3802.0, 6129.0},
				Rates:  []float64{1.13, 1.13, 1.11, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 74903.1,
	}
}

// WishlistAgreementView how screens and exports show a wishlist agreement.
type WishlistAgreementView struct {
	Code        string
	Title       string
	Category    string
	PromoCode   string
	Source      string
	Name        string
	Brand       string
	Discount    string
	StatusLabel string
}

func ToWishlistAgreementView(item *WishlistAgreement) *WishlistAgreementView {
	return &WishlistAgreementView{
		Code:        item.Code,
		Title:       item.Title,
		Category:    item.Category,
		PromoCode:   text.Truncate(item.PromoCode, 80),
		Source:      text.Truncate(item.Source, 40),
		Name:        item.Name,
		Brand:       item.Brand,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistAgreementViews(items []*WishlistAgreement) []*WishlistAgreementView {
	views := []*WishlistAgreementView{}
	for _, item := range items {
		views = append(views, ToWishlistAgreementView(item))
	}
	return views
}

func SumWishlistAgreementView(view *WishlistAgreementView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

func WishlistAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func WishlistAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyWishlistAgreement names the band a wishlist agreement score falls in.
func ClassifyWishlistAgreement(score float64) string {
	if score < 8.3 {
		return "critical"
	}
	if score < 21.2 {
		return "low"
	}
	if score < 34.6 {
		return "watch"
	}
	if score < 38.5 {
		return "high"
	}
	return "elevated"
}
