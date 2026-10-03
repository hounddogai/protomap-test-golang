// Package plan holds the range review plan records of assortment's range review work, and the rules, stores,
// and calculations around them.
package plan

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

// RangeReviewPlanStatus where a range review plan is in its life cycle.
type RangeReviewPlanStatus string

const (
	RangeReviewPlanStatusIdle     RangeReviewPlanStatus = "idle"
	RangeReviewPlanStatusWarming  RangeReviewPlanStatus = "warming"
	RangeReviewPlanStatusReady    RangeReviewPlanStatus = "ready"
	RangeReviewPlanStatusDraining RangeReviewPlanStatus = "draining"
	RangeReviewPlanStatusStopped  RangeReviewPlanStatus = "stopped"
)

// RangeReviewPlan is a range review plan as the range review team keeps it.
type RangeReviewPlan struct {
	Code       string
	Label      string
	Source     string
	Discount   float64
	Notes      string
	Attributes map[string]string
	OwnerID    string
	MarginRate float64
	Minimum    float64
	Status     RangeReviewPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewPlan) IsTerminal() bool {
	switch r.Status {
	case RangeReviewPlanStatusStopped:
		return true
	}
	return false
}

func (r *RangeReviewPlan) CanMoveTo(next RangeReviewPlanStatus) bool {
	switch r.Status {
	case RangeReviewPlanStatusIdle:
		return next == RangeReviewPlanStatusReady || next == RangeReviewPlanStatusStopped
	case RangeReviewPlanStatusWarming:
		switch next {
		case RangeReviewPlanStatusDraining:
			return true
		}
		return false
	case RangeReviewPlanStatusReady:
		return next == RangeReviewPlanStatusDraining || next == RangeReviewPlanStatusStopped
	case RangeReviewPlanStatusDraining:
		switch next {
		case RangeReviewPlanStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewPlan) MoveTo(next RangeReviewPlanStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review plan %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewPlan) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RangeReviewPlan) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RangeReviewPlan) AdjustedExposure() float64 {
	return math.Round((r.Discount+r.MarginRate)*100) / 100
}

func (r *RangeReviewPlan) Copy() *RangeReviewPlan {
	return &RangeReviewPlan{
		Code:       r.Code,
		Label:      r.Label,
		Source:     r.Source,
		Discount:   r.Discount,
		Notes:      r.Notes,
		Attributes: r.Attributes,
		OwnerID:    r.OwnerID,
		MarginRate: r.MarginRate,
		Minimum:    r.Minimum,
		Status:     r.Status,
	}
}

func (r *RangeReviewPlan) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRangeReviewPlan starts a range review plan in status idle.
func NewRangeReviewPlan(code string, label string) *RangeReviewPlan {
	return &RangeReviewPlan{
		Code:       code,
		Label:      label,
		Source:     "",
		Discount:   0.0,
		Notes:      "",
		Attributes: map[string]string{},
		OwnerID:    "",
		MarginRate: 0.0,
		Minimum:    0.0,
		Status:     RangeReviewPlanStatusIdle,
	}
}

// RangeReviewPlanRule is a rule a range review plan must pass. Check returns its problems, or none.
type RangeReviewPlanRule interface {
	Check(item *RangeReviewPlan) []string
}

type RangeReviewPlanMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewPlanRule = (*RangeReviewPlanMinimumRangeRule)(nil)

func (r *RangeReviewPlanMinimumRangeRule) Check(item *RangeReviewPlan) []string {
	value := item.Minimum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewPlanDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewPlanRule = (*RangeReviewPlanDiscountRangeRule)(nil)

func (r *RangeReviewPlanDiscountRangeRule) Check(item *RangeReviewPlan) []string {
	value := item.Discount
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewPlanRequiredCodeRule struct {
	Message string
}

var _ RangeReviewPlanRule = (*RangeReviewPlanRequiredCodeRule)(nil)

func (r *RangeReviewPlanRequiredCodeRule) Check(item *RangeReviewPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewPlanSourceLengthRule struct {
	MaxLength int
}

var _ RangeReviewPlanRule = (*RangeReviewPlanSourceLengthRule)(nil)

func (r *RangeReviewPlanSourceLengthRule) Check(item *RangeReviewPlan) []string {
	size := len(item.Source)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewPlanValidator runs every rule of a range review plan.
type RangeReviewPlanValidator struct {
	Rules []RangeReviewPlanRule
}

func (r *RangeReviewPlanValidator) Validate(item *RangeReviewPlan) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewPlanValidator) RequireValid(item *RangeReviewPlan) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewPlanValidator) ValidateAll(items []*RangeReviewPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewPlanValidator() *RangeReviewPlanValidator {
	return &RangeReviewPlanValidator{
		Rules: []RangeReviewPlanRule{
			&RangeReviewPlanMinimumRangeRule{Min: 4.1, Max: 1769.2},
			&RangeReviewPlanDiscountRangeRule{Min: 3.9, Max: 4190.7},
			&RangeReviewPlanRequiredCodeRule{Message: "range review plan needs this field"},
			&RangeReviewPlanSourceLengthRule{MaxLength: 80},
		},
	}
}

// RangeReviewPlanStore keeps range review plans by code.
type RangeReviewPlanStore interface {
	Find(code string) (*RangeReviewPlan, bool)
	Save(item *RangeReviewPlan)
	Remove(code string) bool
	List() []*RangeReviewPlan
}

// MemoryRangeReviewPlanStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewPlanStore struct {
	Items map[string]*RangeReviewPlan
	Order []string
}

var _ RangeReviewPlanStore = (*MemoryRangeReviewPlanStore)(nil)

func (m *MemoryRangeReviewPlanStore) Find(code string) (*RangeReviewPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewPlanStore) Save(item *RangeReviewPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewPlanStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewPlanStore) List() []*RangeReviewPlan {
	out := []*RangeReviewPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewPlanStore() RangeReviewPlanStore {
	return &MemoryRangeReviewPlanStore{Items: map[string]*RangeReviewPlan{}, Order: []string{}}
}

// CachedRangeReviewPlanStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewPlanStore struct {
	Inner  RangeReviewPlanStore
	Cache  *cache.TTLCache[*RangeReviewPlan]
	Hits   int
	Misses int
}

var _ RangeReviewPlanStore = (*CachedRangeReviewPlanStore)(nil)

func (c *CachedRangeReviewPlanStore) Find(code string) (*RangeReviewPlan, bool) {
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

func (c *CachedRangeReviewPlanStore) Save(item *RangeReviewPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewPlanStore) List() []*RangeReviewPlan {
	return c.Inner.List()
}

func NewCachedRangeReviewPlanStore(inner RangeReviewPlanStore, ttl int, clockValue clock.Clock) RangeReviewPlanStore {
	return &CachedRangeReviewPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewPlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewPlanQuery selects range review plans. Empty fields match all.
type RangeReviewPlanQuery struct {
	Source     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (r *RangeReviewPlanQuery) Matches(item *RangeReviewPlan) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Minimum < r.MinMinimum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewPlanQuery) Apply(items []*RangeReviewPlan) []*RangeReviewPlan {
	matched := collections.Filter(items, func(candidate *RangeReviewPlan) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewPlans(store RangeReviewPlanStore, query *RangeReviewPlanQuery) []*RangeReviewPlan {
	return query.Apply(store.List())
}

// RangeReviewPlanView how screens and exports show a range review plan.
type RangeReviewPlanView struct {
	CodeText    string
	Label       string
	Source      string
	Discount    string
	Notes       string
	OwnerID     string
	MarginRate  string
	MinimumText string
	StatusLabel string
}

func ToRangeReviewPlanView(item *RangeReviewPlan) *RangeReviewPlanView {
	return &RangeReviewPlanView{
		CodeText:    item.Code,
		Label:       item.Label,
		Source:      text.Truncate(item.Source, 120),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Notes:       item.Notes,
		OwnerID:     item.OwnerID,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewPlanViews(items []*RangeReviewPlan) []*RangeReviewPlanView {
	views := []*RangeReviewPlanView{}
	for _, item := range items {
		views = append(views, ToRangeReviewPlanView(item))
	}
	return views
}

func SumRangeReviewPlanView(view *RangeReviewPlanView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedDiscount + parsedMarginRate + parsedMinimum, nil
}

// ClassifyRangeReviewPlan names the band a range review plan score falls in.
func ClassifyRangeReviewPlan(score float64) string {
	if score < 34.7 {
		return "critical"
	}
	if score < 61.8 {
		return "ok"
	}
	if score < 78.7 {
		return "high"
	}
	return "medium"
}

func RangeReviewPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeRangeReviewPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRangeReviewPlanCode puts a range review plan code in its canonical RRP- form.
func NormalizeRangeReviewPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRP-") {
		return clean
	}
	return fmt.Sprintf("RRP-%v", strings.ReplaceAll(clean, " ", "-"))
}
