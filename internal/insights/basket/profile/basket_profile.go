// Package profile holds the basket profile records of insights's basket work, and the rules, stores, and
// calculations around them.
package profile

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketProfileStatus where a basket profile is in its life cycle.
type BasketProfileStatus string

const (
	BasketProfileStatusCreated   BasketProfileStatus = "created"
	BasketProfileStatusValidated BasketProfileStatus = "validated"
	BasketProfileStatusPublished BasketProfileStatus = "published"
	BasketProfileStatusRetired   BasketProfileStatus = "retired"
)

// BasketProfile is a basket profile. Its code is unique within a tenant.
type BasketProfile struct {
	Code            string
	Name            string
	Visible         bool
	StartsAt        int
	DiscountRate    float64
	UnitPrice       float64
	UpdatedAt       int
	BatchSize       int
	SKU             string
	Margin          float64
	DurationMinutes int
	Status          BasketProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketProfile) IsTerminal() bool {
	switch b.Status {
	case BasketProfileStatusRetired:
		return true
	}
	return false
}

func (b *BasketProfile) CanMoveTo(next BasketProfileStatus) bool {
	switch b.Status {
	case BasketProfileStatusCreated:
		switch next {
		case BasketProfileStatusValidated:
			return true
		}
		return false
	case BasketProfileStatusValidated:
		return next == BasketProfileStatusPublished || next == BasketProfileStatusRetired
	case BasketProfileStatusPublished:
		switch next {
		case BasketProfileStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BasketProfile) MoveTo(next BasketProfileStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket profile %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BasketProfile) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Name)
}

func (b *BasketProfile) EffectiveValue() float64 {
	return math.Round((b.Margin-float64(b.UpdatedAt))*100) / 100
}

func (b *BasketProfile) Copy() *BasketProfile {
	return &BasketProfile{
		Code:            b.Code,
		Name:            b.Name,
		Visible:         b.Visible,
		StartsAt:        b.StartsAt,
		DiscountRate:    b.DiscountRate,
		UnitPrice:       b.UnitPrice,
		UpdatedAt:       b.UpdatedAt,
		BatchSize:       b.BatchSize,
		SKU:             b.SKU,
		Margin:          b.Margin,
		DurationMinutes: b.DurationMinutes,
		Status:          b.Status,
	}
}

func (b *BasketProfile) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketProfile starts a basket profile in status created.
func NewBasketProfile(code string, name string) *BasketProfile {
	return &BasketProfile{
		Code:            code,
		Name:            name,
		Visible:         false,
		StartsAt:        0,
		DiscountRate:    0.0,
		UnitPrice:       0.0,
		UpdatedAt:       0,
		BatchSize:       0,
		SKU:             "",
		Margin:          0.0,
		DurationMinutes: 0,
		Status:          BasketProfileStatusCreated,
	}
}

// BasketProfileRule is a rule a basket profile must pass. Check returns its problems, or none.
type BasketProfileRule interface {
	Check(item *BasketProfile) []string
}

type BasketProfileRequiredSKURule struct {
	Message string
}

var _ BasketProfileRule = (*BasketProfileRequiredSKURule)(nil)

func (b *BasketProfileRequiredSKURule) Check(item *BasketProfile) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketProfileAllowedCodeRule struct {
	Allowed []string
}

var _ BasketProfileRule = (*BasketProfileAllowedCodeRule)(nil)

func (b *BasketProfileAllowedCodeRule) Check(item *BasketProfile) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type BasketProfileRequiredCodeRule struct {
	Message string
}

var _ BasketProfileRule = (*BasketProfileRequiredCodeRule)(nil)

func (b *BasketProfileRequiredCodeRule) Check(item *BasketProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketProfileUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ BasketProfileRule = (*BasketProfileUpdatedAtRangeRule)(nil)

func (b *BasketProfileUpdatedAtRangeRule) Check(item *BasketProfile) []string {
	value := item.UpdatedAt
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketProfileSKULengthRule struct {
	MaxLength int
}

var _ BasketProfileRule = (*BasketProfileSKULengthRule)(nil)

func (b *BasketProfileSKULengthRule) Check(item *BasketProfile) []string {
	size := len(item.SKU)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BasketProfileValidator runs every rule of a basket profile.
type BasketProfileValidator struct {
	Rules []BasketProfileRule
}

func (b *BasketProfileValidator) Validate(item *BasketProfile) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketProfileValidator) RequireValid(item *BasketProfile) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketProfileValidator) ValidateAll(items []*BasketProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketProfileValidator() *BasketProfileValidator {
	return &BasketProfileValidator{
		Rules: []BasketProfileRule{
			&BasketProfileRequiredSKURule{Message: "basket profile needs this field"},
			&BasketProfileAllowedCodeRule{Allowed: []string{}},
			&BasketProfileRequiredCodeRule{Message: "basket profile needs a value"},
			&BasketProfileUpdatedAtRangeRule{Min: 32, Max: 86400},
			&BasketProfileSKULengthRule{MaxLength: 64},
		},
	}
}

// BasketProfileStore keeps basket profiles by code.
type BasketProfileStore interface {
	Find(code string) (*BasketProfile, bool)
	Save(item *BasketProfile)
	Remove(code string) bool
	List() []*BasketProfile
}

// MemoryBasketProfileStore keeps records in memory, in the order they were first saved.
type MemoryBasketProfileStore struct {
	Items map[string]*BasketProfile
	Order []string
}

var _ BasketProfileStore = (*MemoryBasketProfileStore)(nil)

func (m *MemoryBasketProfileStore) Find(code string) (*BasketProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketProfileStore) Save(item *BasketProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketProfileStore) Remove(code string) bool {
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

func (m *MemoryBasketProfileStore) List() []*BasketProfile {
	out := []*BasketProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketProfileStore() BasketProfileStore {
	return &MemoryBasketProfileStore{Items: map[string]*BasketProfile{}, Order: []string{}}
}

// CachedBasketProfileStore serves reads from a short-lived cache in front of another store.
type CachedBasketProfileStore struct {
	Inner  BasketProfileStore
	Cache  *cache.TTLCache[*BasketProfile]
	Hits   int
	Misses int
}

var _ BasketProfileStore = (*CachedBasketProfileStore)(nil)

func (c *CachedBasketProfileStore) Find(code string) (*BasketProfile, bool) {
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

func (c *CachedBasketProfileStore) Save(item *BasketProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketProfileStore) List() []*BasketProfile {
	return c.Inner.List()
}

func NewCachedBasketProfileStore(inner BasketProfileStore, ttl int, clockValue clock.Clock) BasketProfileStore {
	return &CachedBasketProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketProfileQuery selects basket profiles. Empty fields match all.
type BasketProfileQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (b *BasketProfileQuery) Matches(item *BasketProfile) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Margin < b.MinMargin {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketProfileQuery) Apply(items []*BasketProfile) []*BasketProfile {
	matched := collections.Filter(items, func(candidate *BasketProfile) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketProfiles(store BasketProfileStore, query *BasketProfileQuery) []*BasketProfile {
	return query.Apply(store.List())
}

// BasketProfileAdjuster is one step of the basket profile calculation.
type BasketProfileAdjuster interface {
	Describe() string
	Adjust(item *BasketProfile, value float64) float64
}

type FlaggedBasketProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketProfileAdjuster = (*FlaggedBasketProfileAdjuster)(nil)

func (f *FlaggedBasketProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketProfileAdjuster) Adjust(item *BasketProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredBasketProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketProfileAdjuster = (*TieredBasketProfileAdjuster)(nil)

func (tbpa *TieredBasketProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbpa.Bounds))
}

func (tbpa *TieredBasketProfileAdjuster) Adjust(item *BasketProfile, value float64) float64 {
	for index := range len(tbpa.Bounds) {
		if value <= tbpa.Bounds[index] && index < len(tbpa.Rates) {
			return value * tbpa.Rates[index]
		}
	}
	return value
}

type RoundingBasketProfileAdjuster struct {
	Step float64
}

var _ BasketProfileAdjuster = (*RoundingBasketProfileAdjuster)(nil)

func (r *RoundingBasketProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketProfileAdjuster) Adjust(item *BasketProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentBasketProfileAdjuster struct {
	Percent float64
}

var _ BasketProfileAdjuster = (*PercentBasketProfileAdjuster)(nil)

func (p *PercentBasketProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketProfileAdjuster) Adjust(item *BasketProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// BasketProfileEngine runs the basket profile steps in order and keeps a trace of each.
type BasketProfileEngine struct {
	Steps   []BasketProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketProfileEngine) Price(item *BasketProfile) float64 {
	current := item.EffectiveValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketProfileEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketProfileEngine) EvaluateAll(items []*BasketProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBasketProfileEngine(flagsValue *flags.Registry) *BasketProfileEngine {
	return &BasketProfileEngine{
		Steps: []BasketProfileAdjuster{
			&FlaggedBasketProfileAdjuster{Flags: flagsValue, Flag: "basket-profile-seasonal", Percent: -3.6},
			&TieredBasketProfileAdjuster{Bounds: []float64{467.0, 1890.0}, Rates: []float64{1.06, 0.92}},
			&RoundingBasketProfileAdjuster{Step: 0.5},
			&PercentBasketProfileAdjuster{Percent: 21.4},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 62167.0,
	}
}

// BasketProfileView how screens and exports show a basket profile.
type BasketProfileView struct {
	Code            string
	Name            string
	Visible         string
	StartsAt        string
	DiscountRate    string
	UnitPrice       string
	UpdatedAt       string
	BatchSize       string
	SKU             string
	Margin          string
	DurationMinutes string
	StatusLabel     string
}

func ToBasketProfileView(item *BasketProfile) *BasketProfileView {
	return &BasketProfileView{
		Code:            item.Code,
		Name:            item.Name,
		Visible:         fmt.Sprintf("%v", item.Visible),
		StartsAt:        strconv.Itoa(item.StartsAt),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		UnitPrice:       strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		BatchSize:       strconv.Itoa(item.BatchSize),
		SKU:             text.Truncate(item.SKU, 80),
		Margin:          strconv.FormatFloat(item.Margin, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToBasketProfileViews(items []*BasketProfile) []*BasketProfileView {
	views := []*BasketProfileView{}
	for _, item := range items {
		views = append(views, ToBasketProfileView(item))
	}
	return views
}

func SumBasketProfileView(view *BasketProfileView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedStartsAt) + parsedDiscountRate + parsedUnitPrice, nil
}

// BasketProfileCoordinator moves basket profiles through their life cycle and keeps a journal of what it did.
type BasketProfileCoordinator struct {
	Store     BasketProfileStore
	Validator *BasketProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketProfileEngine
}

func (b *BasketProfileCoordinator) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketProfileCoordinator) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket profile %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketProfileStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (b *BasketProfileCoordinator) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket profile %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketProfileStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (b *BasketProfileCoordinator) Quote(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket profile %v not found", code)
	}
	result := b.Engine.Price(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketProfileCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketProfileCoordinator(store BasketProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *BasketProfileCoordinator {
	return &BasketProfileCoordinator{
		Store:     store,
		Validator: DefaultBasketProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketProfileEngine(flagsValue),
	}
}

// BasketProfileBudgetFit counts how many amounts fit in a budget of 60811.0, in order.
func BasketProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60811.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BasketProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ClassifyBasketProfile names the band a basket profile score falls in.
func ClassifyBasketProfile(score float64) string {
	if score < 23.0 {
		return "elevated"
	}
	if score < 30.7 {
		return "ok"
	}
	if score < 50.0 {
		return "high"
	}
	return "watch"
}
