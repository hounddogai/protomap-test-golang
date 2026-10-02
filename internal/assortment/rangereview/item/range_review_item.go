// Package item holds the range review item records of assortment's range review work, and the rules, stores,
// and calculations around them.
package item

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewItemStatus where a range review item is in its life cycle.
type RangeReviewItemStatus string

const (
	RangeReviewItemStatusNew     RangeReviewItemStatus = "new"
	RangeReviewItemStatusQueued  RangeReviewItemStatus = "queued"
	RangeReviewItemStatusRunning RangeReviewItemStatus = "running"
	RangeReviewItemStatusDone    RangeReviewItemStatus = "done"
	RangeReviewItemStatusFailed  RangeReviewItemStatus = "failed"
)

// RangeReviewItem is the record of a range review item and its current status.
type RangeReviewItem struct {
	Code        string
	Title       string
	Weight      float64
	Checksum    string
	Name        string
	Description string
	Aisle       string
	Unit        string
	GraceDays   int
	Status      RangeReviewItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewItem) IsTerminal() bool {
	switch r.Status {
	case RangeReviewItemStatusFailed:
		return true
	}
	return false
}

func (r *RangeReviewItem) CanMoveTo(next RangeReviewItemStatus) bool {
	switch r.Status {
	case RangeReviewItemStatusNew:
		switch next {
		case RangeReviewItemStatusQueued:
			return true
		}
		return false
	case RangeReviewItemStatusQueued:
		return next == RangeReviewItemStatusRunning || next == RangeReviewItemStatusFailed
	case RangeReviewItemStatusRunning:
		return next == RangeReviewItemStatusDone || next == RangeReviewItemStatusFailed
	case RangeReviewItemStatusDone:
		switch next {
		case RangeReviewItemStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewItem) MoveTo(next RangeReviewItemStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review item %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewItem) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RangeReviewItem) WeightedLoad() float64 {
	return math.Round((float64(r.GraceDays)-r.Weight)*100) / 100
}

func (r *RangeReviewItem) Copy() *RangeReviewItem {
	return &RangeReviewItem{
		Code:        r.Code,
		Title:       r.Title,
		Weight:      r.Weight,
		Checksum:    r.Checksum,
		Name:        r.Name,
		Description: r.Description,
		Aisle:       r.Aisle,
		Unit:        r.Unit,
		GraceDays:   r.GraceDays,
		Status:      r.Status,
	}
}

func (r *RangeReviewItem) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRangeReviewItem starts a range review item in status new.
func NewRangeReviewItem(code string, title string) *RangeReviewItem {
	return &RangeReviewItem{
		Code:        code,
		Title:       title,
		Weight:      0.0,
		Checksum:    "",
		Name:        "",
		Description: "",
		Aisle:       "",
		Unit:        "",
		GraceDays:   0,
		Status:      RangeReviewItemStatusNew,
	}
}

// RangeReviewItemRule is a rule a range review item must pass. Check returns its problems, or none.
type RangeReviewItemRule interface {
	Check(itemValue *RangeReviewItem) []string
}

type RangeReviewItemWeightRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewItemRule = (*RangeReviewItemWeightRangeRule)(nil)

func (r *RangeReviewItemWeightRangeRule) Check(itemValue *RangeReviewItem) []string {
	value := itemValue.Weight
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewItemGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewItemRule = (*RangeReviewItemGraceDaysRangeRule)(nil)

func (r *RangeReviewItemGraceDaysRangeRule) Check(itemValue *RangeReviewItem) []string {
	value := itemValue.GraceDays
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewItemCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewItemRule = (*RangeReviewItemCodeLengthRule)(nil)

func (r *RangeReviewItemCodeLengthRule) Check(itemValue *RangeReviewItem) []string {
	size := len(itemValue.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewItemRequiredCodeRule struct {
	Message string
}

var _ RangeReviewItemRule = (*RangeReviewItemRequiredCodeRule)(nil)

func (r *RangeReviewItemRequiredCodeRule) Check(itemValue *RangeReviewItem) []string {
	if strings.TrimSpace(itemValue.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewItemValidator runs every rule of a range review item.
type RangeReviewItemValidator struct {
	Rules []RangeReviewItemRule
}

func (r *RangeReviewItemValidator) Validate(itemValue *RangeReviewItem) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		found := rule.Check(itemValue)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", itemValue.Code, problem))
		}
	}
	return problems
}

func (r *RangeReviewItemValidator) RequireValid(itemValue *RangeReviewItem) error {
	problems := r.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewItemValidator) ValidateAll(items []*RangeReviewItem) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := r.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewItemValidator() *RangeReviewItemValidator {
	return &RangeReviewItemValidator{
		Rules: []RangeReviewItemRule{
			&RangeReviewItemWeightRangeRule{Min: 4.9, Max: 3035.0},
			&RangeReviewItemGraceDaysRangeRule{Min: 1000, Max: 3600},
			&RangeReviewItemCodeLengthRule{MaxLength: 120},
			&RangeReviewItemRequiredCodeRule{Message: "range review item needs a value"},
		},
	}
}

// RangeReviewItemStore keeps range review items by code.
type RangeReviewItemStore interface {
	Find(code string) (*RangeReviewItem, bool)
	Save(itemValue *RangeReviewItem)
	Remove(code string) bool
	List() []*RangeReviewItem
}

// MemoryRangeReviewItemStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewItemStore struct {
	Items map[string]*RangeReviewItem
	Order []string
}

var _ RangeReviewItemStore = (*MemoryRangeReviewItemStore)(nil)

func (m *MemoryRangeReviewItemStore) Find(code string) (*RangeReviewItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewItemStore) Save(itemValue *RangeReviewItem) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryRangeReviewItemStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewItemStore) List() []*RangeReviewItem {
	out := []*RangeReviewItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewItemStore() RangeReviewItemStore {
	return &MemoryRangeReviewItemStore{Items: map[string]*RangeReviewItem{}, Order: []string{}}
}

// CachedRangeReviewItemStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewItemStore struct {
	Inner  RangeReviewItemStore
	Cache  *cache.TTLCache[*RangeReviewItem]
	Hits   int
	Misses int
}

var _ RangeReviewItemStore = (*CachedRangeReviewItemStore)(nil)

func (c *CachedRangeReviewItemStore) Find(code string) (*RangeReviewItem, bool) {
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

func (c *CachedRangeReviewItemStore) Save(itemValue *RangeReviewItem) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedRangeReviewItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewItemStore) List() []*RangeReviewItem {
	return c.Inner.List()
}

func NewCachedRangeReviewItemStore(inner RangeReviewItemStore, ttl int, clockValue clock.Clock) RangeReviewItemStore {
	return &CachedRangeReviewItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewItem](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewItemQuery selects range review items. Empty fields match all.
type RangeReviewItemQuery struct {
	Unit         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (r *RangeReviewItemQuery) Matches(itemValue *RangeReviewItem) bool {
	if r.Unit != "" && text.Normalize(itemValue.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if itemValue.GraceDays < r.MinGraceDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewItemQuery) Apply(items []*RangeReviewItem) []*RangeReviewItem {
	matched := collections.Filter(items, func(candidate *RangeReviewItem) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewItems(store RangeReviewItemStore, query *RangeReviewItemQuery) []*RangeReviewItem {
	return query.Apply(store.List())
}

func RangeReviewItemBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeRangeReviewItem runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewItem() int {
	policy := retry.DefaultPolicy("range-review-item")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
