package cycle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewSlotStatus where a range review slot is in its life cycle.
type RangeReviewSlotStatus string

const (
	RangeReviewSlotStatusOpen     RangeReviewSlotStatus = "open"
	RangeReviewSlotStatusInReview RangeReviewSlotStatus = "in_review"
	RangeReviewSlotStatusResolved RangeReviewSlotStatus = "resolved"
	RangeReviewSlotStatusReopened RangeReviewSlotStatus = "reopened"
	RangeReviewSlotStatusArchived RangeReviewSlotStatus = "archived"
)

// RangeReviewSlot is the record of a range review slot and its current status.
type RangeReviewSlot struct {
	Code     string
	Name     string
	Discount float64
	TaxCode  string
	Budget   float64
	Status   RangeReviewSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewSlot) IsTerminal() bool {
	switch r.Status {
	case RangeReviewSlotStatusArchived:
		return true
	}
	return false
}

func (r *RangeReviewSlot) CanMoveTo(next RangeReviewSlotStatus) bool {
	switch r.Status {
	case RangeReviewSlotStatusOpen:
		switch next {
		case RangeReviewSlotStatusInReview, RangeReviewSlotStatusReopened:
			return true
		}
		return false
	case RangeReviewSlotStatusInReview:
		return next == RangeReviewSlotStatusReopened || next == RangeReviewSlotStatusArchived
	case RangeReviewSlotStatusResolved:
		return next == RangeReviewSlotStatusReopened || next == RangeReviewSlotStatusArchived
	case RangeReviewSlotStatusReopened:
		switch next {
		case RangeReviewSlotStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewSlot) MoveTo(next RangeReviewSlotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review slot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewSlot) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RangeReviewSlot) WeightedLoad() float64 {
	return math.Round((r.Discount-r.Budget)*100) / 100
}

func (r *RangeReviewSlot) Copy() *RangeReviewSlot {
	return &RangeReviewSlot{
		Code:     r.Code,
		Name:     r.Name,
		Discount: r.Discount,
		TaxCode:  r.TaxCode,
		Budget:   r.Budget,
		Status:   r.Status,
	}
}

func (r *RangeReviewSlot) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRangeReviewSlot starts a range review slot in status open.
func NewRangeReviewSlot(code string, name string) *RangeReviewSlot {
	return &RangeReviewSlot{
		Code:     code,
		Name:     name,
		Discount: 0.0,
		TaxCode:  "",
		Budget:   0.0,
		Status:   RangeReviewSlotStatusOpen,
	}
}

// RangeReviewSlotRule is a rule a range review slot must pass. Check returns its problems, or none.
type RangeReviewSlotRule interface {
	Check(item *RangeReviewSlot) []string
}

type RangeReviewSlotTaxCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewSlotRule = (*RangeReviewSlotTaxCodeLengthRule)(nil)

func (r *RangeReviewSlotTaxCodeLengthRule) Check(item *RangeReviewSlot) []string {
	size := len(item.TaxCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewSlotBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewSlotRule = (*RangeReviewSlotBudgetRangeRule)(nil)

func (r *RangeReviewSlotBudgetRangeRule) Check(item *RangeReviewSlot) []string {
	value := item.Budget
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewSlotRequiredTaxCodeRule struct {
	Message string
}

var _ RangeReviewSlotRule = (*RangeReviewSlotRequiredTaxCodeRule)(nil)

func (r *RangeReviewSlotRequiredTaxCodeRule) Check(item *RangeReviewSlot) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewSlotRequiredNameRule struct {
	Message string
}

var _ RangeReviewSlotRule = (*RangeReviewSlotRequiredNameRule)(nil)

func (r *RangeReviewSlotRequiredNameRule) Check(item *RangeReviewSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewSlotValidator runs every rule of a range review slot.
type RangeReviewSlotValidator struct {
	Rules []RangeReviewSlotRule
}

func (r *RangeReviewSlotValidator) Validate(item *RangeReviewSlot) []string {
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

func (r *RangeReviewSlotValidator) RequireValid(item *RangeReviewSlot) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewSlotValidator) ValidateAll(items []*RangeReviewSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewSlotValidator() *RangeReviewSlotValidator {
	return &RangeReviewSlotValidator{
		Rules: []RangeReviewSlotRule{
			&RangeReviewSlotTaxCodeLengthRule{MaxLength: 120},
			&RangeReviewSlotBudgetRangeRule{Min: 2.8, Max: 5000.8},
			&RangeReviewSlotRequiredTaxCodeRule{Message: "range review slot needs an entry"},
			&RangeReviewSlotRequiredNameRule{Message: "range review slot needs an entry"},
		},
	}
}

// RangeReviewSlotStore keeps range review slots by code.
type RangeReviewSlotStore interface {
	Find(code string) (*RangeReviewSlot, bool)
	Save(item *RangeReviewSlot)
	Remove(code string) bool
	List() []*RangeReviewSlot
}

// MemoryRangeReviewSlotStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewSlotStore struct {
	Items map[string]*RangeReviewSlot
	Order []string
}

var _ RangeReviewSlotStore = (*MemoryRangeReviewSlotStore)(nil)

func (m *MemoryRangeReviewSlotStore) Find(code string) (*RangeReviewSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewSlotStore) Save(item *RangeReviewSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewSlotStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewSlotStore) List() []*RangeReviewSlot {
	out := []*RangeReviewSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewSlotStore() RangeReviewSlotStore {
	return &MemoryRangeReviewSlotStore{Items: map[string]*RangeReviewSlot{}, Order: []string{}}
}

// CachedRangeReviewSlotStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewSlotStore struct {
	Inner  RangeReviewSlotStore
	Cache  *cache.TTLCache[*RangeReviewSlot]
	Hits   int
	Misses int
}

var _ RangeReviewSlotStore = (*CachedRangeReviewSlotStore)(nil)

func (c *CachedRangeReviewSlotStore) Find(code string) (*RangeReviewSlot, bool) {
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

func (c *CachedRangeReviewSlotStore) Save(item *RangeReviewSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewSlotStore) List() []*RangeReviewSlot {
	return c.Inner.List()
}

func NewCachedRangeReviewSlotStore(inner RangeReviewSlotStore, ttl int, clockValue clock.Clock) RangeReviewSlotStore {
	return &CachedRangeReviewSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewSlot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewSlotQuery selects range review slots. Empty fields match all.
type RangeReviewSlotQuery struct {
	Name        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (r *RangeReviewSlotQuery) Matches(item *RangeReviewSlot) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Discount < r.MinDiscount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewSlotQuery) Apply(items []*RangeReviewSlot) []*RangeReviewSlot {
	matched := collections.Filter(items, func(candidate *RangeReviewSlot) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewSlots(store RangeReviewSlotStore, query *RangeReviewSlotQuery) []*RangeReviewSlot {
	return query.Apply(store.List())
}

// RangeReviewSlotView how screens and exports show a range review slot.
type RangeReviewSlotView struct {
	Code        string
	NameText    string
	Discount    string
	TaxCode     string
	Budget      string
	StatusLabel string
}

func ToRangeReviewSlotView(item *RangeReviewSlot) *RangeReviewSlotView {
	return &RangeReviewSlotView{
		Code:        item.Code,
		NameText:    item.Name,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		TaxCode:     item.TaxCode,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewSlotViews(items []*RangeReviewSlot) []*RangeReviewSlotView {
	views := []*RangeReviewSlotView{}
	for _, item := range items {
		views = append(views, ToRangeReviewSlotView(item))
	}
	return views
}

func SumRangeReviewSlotView(view *RangeReviewSlotView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedDiscount + parsedBudget, nil
}

// ClassifyRangeReviewSlot names the band a range review slot score falls in.
func ClassifyRangeReviewSlot(score float64) string {
	if score < 12.4 {
		return "minimal"
	}
	if score < 18.5 {
		return "medium"
	}
	if score < 58.0 {
		return "ok"
	}
	if score < 71.2 {
		return "high"
	}
	return "elevated"
}

func MergeRangeReviewSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRangeReviewSlot runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewSlot() int {
	policy := retry.DefaultPolicy("range-review-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RangeReviewSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
