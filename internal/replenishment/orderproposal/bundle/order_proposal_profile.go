package bundle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalProfileStatus where a order proposal profile is in its life cycle.
type OrderProposalProfileStatus string

const (
	OrderProposalProfileStatusRequested OrderProposalProfileStatus = "requested"
	OrderProposalProfileStatusGranted   OrderProposalProfileStatus = "granted"
	OrderProposalProfileStatusRevoked   OrderProposalProfileStatus = "revoked"
	OrderProposalProfileStatusExpired   OrderProposalProfileStatus = "expired"
)

// OrderProposalProfile is a order proposal profile as the order proposal team keeps it.
type OrderProposalProfile struct {
	Code       string
	Name       string
	BasketSize int
	ListPrice  float64
	StartsAt   int
	Maximum    float64
	OwnerID    string
	Notes      string
	Status     OrderProposalProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalProfile) IsTerminal() bool {
	switch o.Status {
	case OrderProposalProfileStatusExpired:
		return true
	}
	return false
}

func (o *OrderProposalProfile) CanMoveTo(next OrderProposalProfileStatus) bool {
	switch o.Status {
	case OrderProposalProfileStatusRequested:
		switch next {
		case OrderProposalProfileStatusGranted, OrderProposalProfileStatusExpired:
			return true
		}
		return false
	case OrderProposalProfileStatusGranted:
		return next == OrderProposalProfileStatusRevoked || next == OrderProposalProfileStatusExpired
	case OrderProposalProfileStatusRevoked:
		switch next {
		case OrderProposalProfileStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalProfile) MoveTo(next OrderProposalProfileStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal profile %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.StartsAt = int(time.Now().Unix())
	return nil
}

func (o *OrderProposalProfile) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Name)
}

func (o *OrderProposalProfile) ProjectedValue() float64 {
	return math.Round(float64(o.BasketSize)*o.ListPrice*100) / 100
}

func (o *OrderProposalProfile) Copy() *OrderProposalProfile {
	return &OrderProposalProfile{
		Code:       o.Code,
		Name:       o.Name,
		BasketSize: o.BasketSize,
		ListPrice:  o.ListPrice,
		StartsAt:   o.StartsAt,
		Maximum:    o.Maximum,
		OwnerID:    o.OwnerID,
		Notes:      o.Notes,
		Status:     o.Status,
	}
}

func (o *OrderProposalProfile) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOrderProposalProfile starts a order proposal profile in status requested.
func NewOrderProposalProfile(code string, name string) *OrderProposalProfile {
	return &OrderProposalProfile{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		ListPrice:  0.0,
		StartsAt:   0,
		Maximum:    0.0,
		OwnerID:    "",
		Notes:      "",
		Status:     OrderProposalProfileStatusRequested,
	}
}

// OrderProposalProfileRule is a rule a order proposal profile must pass. Check returns its problems, or none.
type OrderProposalProfileRule interface {
	Check(item *OrderProposalProfile) []string
}

type OrderProposalProfileOwnerIDLengthRule struct {
	MaxLength int
}

var _ OrderProposalProfileRule = (*OrderProposalProfileOwnerIDLengthRule)(nil)

func (o *OrderProposalProfileOwnerIDLengthRule) Check(item *OrderProposalProfile) []string {
	size := len(item.OwnerID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalProfileNameLengthRule struct {
	MaxLength int
}

var _ OrderProposalProfileRule = (*OrderProposalProfileNameLengthRule)(nil)

func (o *OrderProposalProfileNameLengthRule) Check(item *OrderProposalProfile) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalProfileRequiredNotesRule struct {
	Message string
}

var _ OrderProposalProfileRule = (*OrderProposalProfileRequiredNotesRule)(nil)

func (o *OrderProposalProfileRequiredNotesRule) Check(item *OrderProposalProfile) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalProfileValidator runs every rule of a order proposal profile.
type OrderProposalProfileValidator struct {
	Rules []OrderProposalProfileRule
}

func (o *OrderProposalProfileValidator) Validate(item *OrderProposalProfile) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OrderProposalProfileValidator) RequireValid(item *OrderProposalProfile) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalProfileValidator) ValidateAll(items []*OrderProposalProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalProfileValidator() *OrderProposalProfileValidator {
	return &OrderProposalProfileValidator{
		Rules: []OrderProposalProfileRule{
			&OrderProposalProfileOwnerIDLengthRule{MaxLength: 64},
			&OrderProposalProfileNameLengthRule{MaxLength: 255},
			&OrderProposalProfileRequiredNotesRule{Message: "order proposal profile needs a value"},
		},
	}
}

// OrderProposalProfileStore keeps order proposal profiles by code.
type OrderProposalProfileStore interface {
	Find(code string) (*OrderProposalProfile, bool)
	Save(item *OrderProposalProfile)
	Remove(code string) bool
	List() []*OrderProposalProfile
}

// MemoryOrderProposalProfileStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalProfileStore struct {
	Items map[string]*OrderProposalProfile
	Order []string
}

var _ OrderProposalProfileStore = (*MemoryOrderProposalProfileStore)(nil)

func (m *MemoryOrderProposalProfileStore) Find(code string) (*OrderProposalProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalProfileStore) Save(item *OrderProposalProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalProfileStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalProfileStore) List() []*OrderProposalProfile {
	out := []*OrderProposalProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalProfileStore() OrderProposalProfileStore {
	return &MemoryOrderProposalProfileStore{Items: map[string]*OrderProposalProfile{}, Order: []string{}}
}

// CachedOrderProposalProfileStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalProfileStore struct {
	Inner  OrderProposalProfileStore
	Cache  *cache.TTLCache[*OrderProposalProfile]
	Hits   int
	Misses int
}

var _ OrderProposalProfileStore = (*CachedOrderProposalProfileStore)(nil)

func (c *CachedOrderProposalProfileStore) Find(code string) (*OrderProposalProfile, bool) {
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

func (c *CachedOrderProposalProfileStore) Save(item *OrderProposalProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalProfileStore) List() []*OrderProposalProfile {
	return c.Inner.List()
}

func NewCachedOrderProposalProfileStore(inner OrderProposalProfileStore, ttl int, clockValue clock.Clock) OrderProposalProfileStore {
	return &CachedOrderProposalProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalProfileQuery selects order proposal profiles. Empty fields match all.
type OrderProposalProfileQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (o *OrderProposalProfileQuery) Matches(item *OrderProposalProfile) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.Maximum < o.MinMaximum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalProfileQuery) Apply(items []*OrderProposalProfile) []*OrderProposalProfile {
	matched := collections.Filter(items, func(candidate *OrderProposalProfile) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalProfiles(store OrderProposalProfileStore, query *OrderProposalProfileQuery) []*OrderProposalProfile {
	return query.Apply(store.List())
}

// OrderProposalProfileFactor is one step of the order proposal profile calculation.
type OrderProposalProfileFactor interface {
	Describe() string
	Adjust(item *OrderProposalProfile, value float64) float64
}

type OrderProposalProfileBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalProfileFactor = (*OrderProposalProfileBasketSizeOffsetAdjuster)(nil)

func (o *OrderProposalProfileBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", o.Weight)
}

func (o *OrderProposalProfileBasketSizeOffsetAdjuster) Adjust(item *OrderProposalProfile, value float64) float64 {
	return value + float64(item.BasketSize)*o.Weight
}

type PercentOrderProposalProfileAdjuster struct {
	Percent float64
}

var _ OrderProposalProfileFactor = (*PercentOrderProposalProfileAdjuster)(nil)

func (p *PercentOrderProposalProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalProfileAdjuster) Adjust(item *OrderProposalProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameOrderProposalProfileAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalProfileFactor = (*NameOrderProposalProfileAdjuster)(nil)

func (n *NameOrderProposalProfileAdjuster) Describe() string {
	return "by name"
}

func (n *NameOrderProposalProfileAdjuster) Adjust(item *OrderProposalProfile, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OrderProposalProfileEngine runs the order proposal profile steps in order and keeps a trace of each.
type OrderProposalProfileEngine struct {
	Steps   []OrderProposalProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalProfileEngine) Price(item *OrderProposalProfile) float64 {
	current := item.ProjectedValue()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OrderProposalProfileEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalProfileEngine) EvaluateAll(items []*OrderProposalProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOrderProposalProfileEngine() *OrderProposalProfileEngine {
	return &OrderProposalProfileEngine{
		Steps: []OrderProposalProfileFactor{
			&OrderProposalProfileBasketSizeOffsetAdjuster{Weight: 1.22},
			&PercentOrderProposalProfileAdjuster{Percent: 5.3},
			&NameOrderProposalProfileAdjuster{Factors: map[string]float64{"south": 1.26, "retail": 0.89}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 12431.6,
	}
}

// OrderProposalProfileView how screens and exports show a order proposal profile.
type OrderProposalProfileView struct {
	CodeText    string
	Name        string
	BasketSize  string
	ListPrice   string
	StartsAt    string
	Maximum     string
	OwnerID     string
	Notes       string
	StatusLabel string
}

func ToOrderProposalProfileView(item *OrderProposalProfile) *OrderProposalProfileView {
	return &OrderProposalProfileView{
		CodeText:    item.Code,
		Name:        item.Name,
		BasketSize:  strconv.Itoa(item.BasketSize),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StartsAt:    strconv.Itoa(item.StartsAt),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		OwnerID:     text.Truncate(item.OwnerID, 64),
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalProfileViews(items []*OrderProposalProfile) []*OrderProposalProfileView {
	views := []*OrderProposalProfileView{}
	for _, item := range items {
		views = append(views, ToOrderProposalProfileView(item))
	}
	return views
}

func SumOrderProposalProfileView(view *OrderProposalProfileView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedBasketSize) + parsedListPrice + float64(parsedStartsAt), nil
}

// OrderProposalProfileDesk moves order proposal profiles through their life cycle and keeps a journal of what
// it did.
type OrderProposalProfileDesk struct {
	Store     OrderProposalProfileStore
	Validator *OrderProposalProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalProfileEngine
}

func (o *OrderProposalProfileDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalProfileDesk) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal profile %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalProfileStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OrderProposalProfileDesk) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal profile %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalProfileStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OrderProposalProfileDesk) Quote(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal profile %v not found", code)
	}
	result := o.Engine.Price(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalProfileDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOrderProposalProfileDesk(store OrderProposalProfileStore, clockValue clock.Clock) *OrderProposalProfileDesk {
	return &OrderProposalProfileDesk{
		Store:     store,
		Validator: DefaultOrderProposalProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalProfileEngine(),
	}
}

// OrderProposalProfileBudgetFit counts how many amounts fit in a budget of 31104.0, in order.
func OrderProposalProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31104.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OrderProposalProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeOrderProposalProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyOrderProposalProfile names the band a order proposal profile score falls in.
func ClassifyOrderProposalProfile(score float64) string {
	if score < 9.8 {
		return "high"
	}
	if score < 14.4 {
		return "minimal"
	}
	if score < 38.6 {
		return "critical"
	}
	if score < 81.1 {
		return "elevated"
	}
	return "watch"
}
