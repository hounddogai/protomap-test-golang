package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceSegmentStatus where a variance segment is in its life cycle.
type VarianceSegmentStatus string

const (
	VarianceSegmentStatusProposed  VarianceSegmentStatus = "proposed"
	VarianceSegmentStatusApproved  VarianceSegmentStatus = "approved"
	VarianceSegmentStatusRejected  VarianceSegmentStatus = "rejected"
	VarianceSegmentStatusWithdrawn VarianceSegmentStatus = "withdrawn"
)

// VarianceSegment is one variance segment, with what the planners need to act on it.
type VarianceSegment struct {
	Code         string
	Title        string
	PromoCode    string
	EndsAt       int
	Maximum      float64
	Budget       float64
	Discount     float64
	SKU          string
	DiscountRate float64
	Status       VarianceSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceSegment) IsTerminal() bool {
	switch v.Status {
	case VarianceSegmentStatusWithdrawn:
		return true
	}
	return false
}

func (v *VarianceSegment) CanMoveTo(next VarianceSegmentStatus) bool {
	switch v.Status {
	case VarianceSegmentStatusProposed:
		switch next {
		case VarianceSegmentStatusApproved, VarianceSegmentStatusWithdrawn:
			return true
		}
		return false
	case VarianceSegmentStatusApproved:
		return next == VarianceSegmentStatusRejected || next == VarianceSegmentStatusWithdrawn
	case VarianceSegmentStatusRejected:
		switch next {
		case VarianceSegmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceSegment) MoveTo(next VarianceSegmentStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance segment %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.EndsAt = int(time.Now().Unix())
	return nil
}

func (v *VarianceSegment) Label() string {
	return fmt.Sprintf("%v %v", "variance segment", v.Code)
}

func (v *VarianceSegment) NetValue() float64 {
	return math.Round(v.Budget*v.Discount*100) / 100
}

func (v *VarianceSegment) Copy() *VarianceSegment {
	return &VarianceSegment{
		Code:         v.Code,
		Title:        v.Title,
		PromoCode:    v.PromoCode,
		EndsAt:       v.EndsAt,
		Maximum:      v.Maximum,
		Budget:       v.Budget,
		Discount:     v.Discount,
		SKU:          v.SKU,
		DiscountRate: v.DiscountRate,
		Status:       v.Status,
	}
}

func (v *VarianceSegment) GroupKey() string {
	return text.Normalize(v.Title)
}

// NewVarianceSegment starts a variance segment in status proposed.
func NewVarianceSegment(code string, title string) *VarianceSegment {
	return &VarianceSegment{
		Code:         code,
		Title:        title,
		PromoCode:    "",
		EndsAt:       0,
		Maximum:      0.0,
		Budget:       0.0,
		Discount:     0.0,
		SKU:          "",
		DiscountRate: 0.0,
		Status:       VarianceSegmentStatusProposed,
	}
}

// VarianceSegmentRule is a rule a variance segment must pass. Check returns its problems, or none.
type VarianceSegmentRule interface {
	Check(item *VarianceSegment) []string
}

type VarianceSegmentMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceSegmentRule = (*VarianceSegmentMaximumRangeRule)(nil)

func (v *VarianceSegmentMaximumRangeRule) Check(item *VarianceSegment) []string {
	value := item.Maximum
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceSegmentPromoCodeLengthRule struct {
	MaxLength int
}

var _ VarianceSegmentRule = (*VarianceSegmentPromoCodeLengthRule)(nil)

func (v *VarianceSegmentPromoCodeLengthRule) Check(item *VarianceSegment) []string {
	size := len(item.PromoCode)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceSegmentDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceSegmentRule = (*VarianceSegmentDiscountRangeRule)(nil)

func (v *VarianceSegmentDiscountRangeRule) Check(item *VarianceSegment) []string {
	value := item.Discount
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, v.Max))
	}
	return problems
}

// VarianceSegmentValidator runs every rule of a variance segment.
type VarianceSegmentValidator struct {
	Rules []VarianceSegmentRule
}

func (v *VarianceSegmentValidator) Validate(item *VarianceSegment) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceSegmentValidator) RequireValid(item *VarianceSegment) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceSegmentValidator) ValidateAll(items []*VarianceSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceSegmentValidator() *VarianceSegmentValidator {
	return &VarianceSegmentValidator{
		Rules: []VarianceSegmentRule{
			&VarianceSegmentMaximumRangeRule{Min: 5.2, Max: 838.9},
			&VarianceSegmentPromoCodeLengthRule{MaxLength: 255},
			&VarianceSegmentDiscountRangeRule{Min: 9.8, Max: 2139.1},
		},
	}
}

// VarianceSegmentStore keeps variance segments by code.
type VarianceSegmentStore interface {
	Find(code string) (*VarianceSegment, bool)
	Save(item *VarianceSegment)
	Remove(code string) bool
	List() []*VarianceSegment
}

// MemoryVarianceSegmentStore keeps records in memory, in the order they were first saved.
type MemoryVarianceSegmentStore struct {
	Items map[string]*VarianceSegment
	Order []string
}

var _ VarianceSegmentStore = (*MemoryVarianceSegmentStore)(nil)

func (m *MemoryVarianceSegmentStore) Find(code string) (*VarianceSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceSegmentStore) Save(item *VarianceSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceSegmentStore) Remove(code string) bool {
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

func (m *MemoryVarianceSegmentStore) List() []*VarianceSegment {
	out := []*VarianceSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceSegmentStore() VarianceSegmentStore {
	return &MemoryVarianceSegmentStore{Items: map[string]*VarianceSegment{}, Order: []string{}}
}

// CachedVarianceSegmentStore serves reads from a short-lived cache in front of another store.
type CachedVarianceSegmentStore struct {
	Inner  VarianceSegmentStore
	Cache  *cache.TTLCache[*VarianceSegment]
	Hits   int
	Misses int
}

var _ VarianceSegmentStore = (*CachedVarianceSegmentStore)(nil)

func (c *CachedVarianceSegmentStore) Find(code string) (*VarianceSegment, bool) {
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

func (c *CachedVarianceSegmentStore) Save(item *VarianceSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceSegmentStore) List() []*VarianceSegment {
	return c.Inner.List()
}

func NewCachedVarianceSegmentStore(inner VarianceSegmentStore, ttl int, clockValue clock.Clock) VarianceSegmentStore {
	return &CachedVarianceSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceSegmentQuery selects variance segments. Empty fields match all.
type VarianceSegmentQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (v *VarianceSegmentQuery) Matches(item *VarianceSegment) bool {
	if v.Title != "" && text.Normalize(item.Title) != text.Normalize(v.Title) {
		return false
	}
	if item.DiscountRate < v.MinDiscountRate {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceSegmentQuery) Apply(items []*VarianceSegment) []*VarianceSegment {
	matched := collections.Filter(items, func(candidate *VarianceSegment) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceSegments(store VarianceSegmentStore, query *VarianceSegmentQuery) []*VarianceSegment {
	return query.Apply(store.List())
}

// VarianceSegmentView how screens and exports show a variance segment.
type VarianceSegmentView struct {
	Code          string
	Title         string
	PromoCodeText string
	EndsAtText    string
	Maximum       string
	BudgetText    string
	Discount      string
	SKU           string
	DiscountRate  string
	StatusLabel   string
}

func ToVarianceSegmentView(item *VarianceSegment) *VarianceSegmentView {
	return &VarianceSegmentView{
		Code:          text.Truncate(item.Code, 64),
		Title:         text.Truncate(item.Title, 40),
		PromoCodeText: item.PromoCode,
		EndsAtText:    strconv.Itoa(item.EndsAt),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		SKU:           text.Truncate(item.SKU, 120),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceSegmentViews(items []*VarianceSegment) []*VarianceSegmentView {
	views := []*VarianceSegmentView{}
	for _, item := range items {
		views = append(views, ToVarianceSegmentView(item))
	}
	return views
}

func SumVarianceSegmentView(view *VarianceSegmentView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedEndsAt) + parsedMaximum + parsedBudget, nil
}

// VarianceSegmentBudgetFit counts how many amounts fit in a budget of 71891.0, in order.
func VarianceSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71891.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func VarianceSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func VarianceSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeVarianceSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
