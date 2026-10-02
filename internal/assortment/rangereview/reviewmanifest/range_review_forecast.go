package reviewmanifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewForecastStatus where a range review forecast is in its life cycle.
type RangeReviewForecastStatus string

const (
	RangeReviewForecastStatusIdle     RangeReviewForecastStatus = "idle"
	RangeReviewForecastStatusWarming  RangeReviewForecastStatus = "warming"
	RangeReviewForecastStatusReady    RangeReviewForecastStatus = "ready"
	RangeReviewForecastStatusDraining RangeReviewForecastStatus = "draining"
	RangeReviewForecastStatusStopped  RangeReviewForecastStatus = "stopped"
)

// RangeReviewForecast is the record of a range review forecast and its current status.
type RangeReviewForecast struct {
	Code      string
	Label     string
	Threshold float64
	Tags      []string
	Checksum  string
	Priority  int
	PromoCode string
	Discount  float64
	ListPrice float64
	SKU       string
	Status    RangeReviewForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewForecast) IsTerminal() bool {
	switch r.Status {
	case RangeReviewForecastStatusStopped:
		return true
	}
	return false
}

func (r *RangeReviewForecast) CanMoveTo(next RangeReviewForecastStatus) bool {
	switch r.Status {
	case RangeReviewForecastStatusIdle:
		switch next {
		case RangeReviewForecastStatusReady, RangeReviewForecastStatusDraining:
			return true
		}
		return false
	case RangeReviewForecastStatusWarming:
		switch next {
		case RangeReviewForecastStatusReady, RangeReviewForecastStatusDraining:
			return true
		}
		return false
	case RangeReviewForecastStatusReady:
		switch next {
		case RangeReviewForecastStatusDraining:
			return true
		}
		return false
	case RangeReviewForecastStatusDraining:
		switch next {
		case RangeReviewForecastStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewForecast) MoveTo(next RangeReviewForecastStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review forecast %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewForecast) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RangeReviewForecast) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RangeReviewForecast) AdjustedTotal() float64 {
	return math.Round((r.Threshold+float64(r.Priority))*100) / 100
}

func (r *RangeReviewForecast) Copy() *RangeReviewForecast {
	return &RangeReviewForecast{
		Code:      r.Code,
		Label:     r.Label,
		Threshold: r.Threshold,
		Tags:      r.Tags,
		Checksum:  r.Checksum,
		Priority:  r.Priority,
		PromoCode: r.PromoCode,
		Discount:  r.Discount,
		ListPrice: r.ListPrice,
		SKU:       r.SKU,
		Status:    r.Status,
	}
}

func (r *RangeReviewForecast) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRangeReviewForecast starts a range review forecast in status idle.
func NewRangeReviewForecast(code string, label string) *RangeReviewForecast {
	return &RangeReviewForecast{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		Tags:      []string{},
		Checksum:  "",
		Priority:  0,
		PromoCode: "",
		Discount:  0.0,
		ListPrice: 0.0,
		SKU:       "",
		Status:    RangeReviewForecastStatusIdle,
	}
}

// RangeReviewForecastRule is a rule a range review forecast must pass. Check returns its problems, or none.
type RangeReviewForecastRule interface {
	Check(item *RangeReviewForecast) []string
}

type RangeReviewForecastCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewForecastRule = (*RangeReviewForecastCodePrefixRule)(nil)

func (r *RangeReviewForecastCodePrefixRule) Check(item *RangeReviewForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewForecastAllowedLabelRule struct {
	Allowed []string
}

var _ RangeReviewForecastRule = (*RangeReviewForecastAllowedLabelRule)(nil)

func (r *RangeReviewForecastAllowedLabelRule) Check(item *RangeReviewForecast) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type RangeReviewForecastDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewForecastRule = (*RangeReviewForecastDiscountRangeRule)(nil)

func (r *RangeReviewForecastDiscountRangeRule) Check(item *RangeReviewForecast) []string {
	value := item.Discount
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewForecastChecksumLengthRule struct {
	MaxLength int
}

var _ RangeReviewForecastRule = (*RangeReviewForecastChecksumLengthRule)(nil)

func (r *RangeReviewForecastChecksumLengthRule) Check(item *RangeReviewForecast) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewForecastPromoCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewForecastRule = (*RangeReviewForecastPromoCodeLengthRule)(nil)

func (r *RangeReviewForecastPromoCodeLengthRule) Check(item *RangeReviewForecast) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewForecastValidator runs every rule of a range review forecast.
type RangeReviewForecastValidator struct {
	Rules []RangeReviewForecastRule
}

func (r *RangeReviewForecastValidator) Validate(item *RangeReviewForecast) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RangeReviewForecastValidator) RequireValid(item *RangeReviewForecast) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewForecastValidator) ValidateAll(items []*RangeReviewForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewForecastValidator() *RangeReviewForecastValidator {
	return &RangeReviewForecastValidator{
		Rules: []RangeReviewForecastRule{
			&RangeReviewForecastCodePrefixRule{Prefix: "OPS"},
			&RangeReviewForecastAllowedLabelRule{Allowed: []string{"strict", "weighted"}},
			&RangeReviewForecastDiscountRangeRule{Min: 5.4, Max: 3406.2},
			&RangeReviewForecastChecksumLengthRule{MaxLength: 86400},
			&RangeReviewForecastPromoCodeLengthRule{MaxLength: 64},
		},
	}
}

// RangeReviewForecastStore keeps range review forecasts by code.
type RangeReviewForecastStore interface {
	Find(code string) (*RangeReviewForecast, bool)
	Save(item *RangeReviewForecast)
	Remove(code string) bool
	List() []*RangeReviewForecast
}

// MemoryRangeReviewForecastStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewForecastStore struct {
	Items map[string]*RangeReviewForecast
	Order []string
}

var _ RangeReviewForecastStore = (*MemoryRangeReviewForecastStore)(nil)

func (m *MemoryRangeReviewForecastStore) Find(code string) (*RangeReviewForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewForecastStore) Save(item *RangeReviewForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewForecastStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewForecastStore) List() []*RangeReviewForecast {
	out := []*RangeReviewForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewForecastStore() RangeReviewForecastStore {
	return &MemoryRangeReviewForecastStore{Items: map[string]*RangeReviewForecast{}, Order: []string{}}
}

// CachedRangeReviewForecastStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewForecastStore struct {
	Inner  RangeReviewForecastStore
	Cache  *cache.TTLCache[*RangeReviewForecast]
	Hits   int
	Misses int
}

var _ RangeReviewForecastStore = (*CachedRangeReviewForecastStore)(nil)

func (c *CachedRangeReviewForecastStore) Find(code string) (*RangeReviewForecast, bool) {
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

func (c *CachedRangeReviewForecastStore) Save(item *RangeReviewForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewForecastStore) List() []*RangeReviewForecast {
	return c.Inner.List()
}

func NewCachedRangeReviewForecastStore(inner RangeReviewForecastStore, ttl int, clockValue clock.Clock) RangeReviewForecastStore {
	return &CachedRangeReviewForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewForecast](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewForecastQuery selects range review forecasts. Empty fields match all.
type RangeReviewForecastQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewForecastQuery) Matches(item *RangeReviewForecast) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Priority < r.MinPriority {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewForecastQuery) Apply(items []*RangeReviewForecast) []*RangeReviewForecast {
	matched := collections.Filter(items, func(candidate *RangeReviewForecast) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewForecasts(store RangeReviewForecastStore, query *RangeReviewForecastQuery) []*RangeReviewForecast {
	return query.Apply(store.List())
}

// RangeReviewForecastView how screens and exports show a range review forecast.
type RangeReviewForecastView struct {
	CodeText     string
	Label        string
	Threshold    string
	Checksum     string
	Priority     string
	PromoCode    string
	DiscountText string
	ListPrice    string
	SKUText      string
	StatusLabel  string
}

func ToRangeReviewForecastView(item *RangeReviewForecast) *RangeReviewForecastView {
	return &RangeReviewForecastView{
		CodeText:     item.Code,
		Label:        item.Label,
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Checksum:     text.Truncate(item.Checksum, 80),
		Priority:     strconv.Itoa(item.Priority),
		PromoCode:    item.PromoCode,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		SKUText:      item.SKU,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewForecastViews(items []*RangeReviewForecast) []*RangeReviewForecastView {
	views := []*RangeReviewForecastView{}
	for _, item := range items {
		views = append(views, ToRangeReviewForecastView(item))
	}
	return views
}

func SumRangeReviewForecastView(view *RangeReviewForecastView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedThreshold + float64(parsedPriority) + parsedDiscount, nil
}

// RangeReviewForecastDesk moves range review forecasts through their life cycle and keeps a journal of what
// it did.
type RangeReviewForecastDesk struct {
	Store     RangeReviewForecastStore
	Validator *RangeReviewForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewForecastDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewForecastDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review forecast %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewForecastStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RangeReviewForecastDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review forecast %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewForecastStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RangeReviewForecastDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRangeReviewForecastDesk(store RangeReviewForecastStore, clockValue clock.Clock) *RangeReviewForecastDesk {
	return &RangeReviewForecastDesk{
		Store:     store,
		Validator: DefaultRangeReviewForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRangeReviewForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// RangeReviewForecastBudgetFit counts how many amounts fit in a budget of 43894.0, in order.
func RangeReviewForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43894.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RangeReviewForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
