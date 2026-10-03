package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewBaselineStatus where a range review baseline is in its life cycle.
type RangeReviewBaselineStatus string

const (
	RangeReviewBaselineStatusRequested RangeReviewBaselineStatus = "requested"
	RangeReviewBaselineStatusGranted   RangeReviewBaselineStatus = "granted"
	RangeReviewBaselineStatusRevoked   RangeReviewBaselineStatus = "revoked"
	RangeReviewBaselineStatusExpired   RangeReviewBaselineStatus = "expired"
)

// RangeReviewBaseline is a range review baseline. Its code is unique within a tenant.
type RangeReviewBaseline struct {
	Code     string
	Title    string
	Limit    int
	Budget   float64
	Version  int
	Currency string
	Cost     float64
	Status   RangeReviewBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewBaseline) IsTerminal() bool {
	switch r.Status {
	case RangeReviewBaselineStatusExpired:
		return true
	}
	return false
}

func (r *RangeReviewBaseline) CanMoveTo(next RangeReviewBaselineStatus) bool {
	switch r.Status {
	case RangeReviewBaselineStatusRequested:
		switch next {
		case RangeReviewBaselineStatusGranted:
			return true
		}
		return false
	case RangeReviewBaselineStatusGranted:
		switch next {
		case RangeReviewBaselineStatusExpired:
			return true
		}
		return false
	case RangeReviewBaselineStatusRevoked:
		return next == RangeReviewBaselineStatusExpired
	}
	return false
}

func (r *RangeReviewBaseline) MoveTo(next RangeReviewBaselineStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review baseline %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RangeReviewBaseline) Label() string {
	return fmt.Sprintf("%v %v", "range review baseline", r.Code)
}

func (r *RangeReviewBaseline) ProjectedTotal() float64 {
	return math.Round(float64(r.Limit)*r.Cost*100) / 100
}

func (r *RangeReviewBaseline) Copy() *RangeReviewBaseline {
	return &RangeReviewBaseline{
		Code:     r.Code,
		Title:    r.Title,
		Limit:    r.Limit,
		Budget:   r.Budget,
		Version:  r.Version,
		Currency: r.Currency,
		Cost:     r.Cost,
		Status:   r.Status,
	}
}

func (r *RangeReviewBaseline) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewBaseline starts a range review baseline in status requested.
func NewRangeReviewBaseline(code string, title string) *RangeReviewBaseline {
	return &RangeReviewBaseline{
		Code:     code,
		Title:    title,
		Limit:    0,
		Budget:   0.0,
		Version:  0,
		Currency: "",
		Cost:     0.0,
		Status:   RangeReviewBaselineStatusRequested,
	}
}

// RangeReviewBaselineRule is a rule a range review baseline must pass. Check returns its problems, or none.
type RangeReviewBaselineRule interface {
	Check(item *RangeReviewBaseline) []string
}

type RangeReviewBaselineCurrencyLengthRule struct {
	MaxLength int
}

var _ RangeReviewBaselineRule = (*RangeReviewBaselineCurrencyLengthRule)(nil)

func (r *RangeReviewBaselineCurrencyLengthRule) Check(item *RangeReviewBaseline) []string {
	size := len(item.Currency)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewBaselineRequiredTitleRule struct {
	Message string
}

var _ RangeReviewBaselineRule = (*RangeReviewBaselineRequiredTitleRule)(nil)

func (r *RangeReviewBaselineRequiredTitleRule) Check(item *RangeReviewBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewBaselineTitleLengthRule struct {
	MaxLength int
}

var _ RangeReviewBaselineRule = (*RangeReviewBaselineTitleLengthRule)(nil)

func (r *RangeReviewBaselineTitleLengthRule) Check(item *RangeReviewBaseline) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewBaselineCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewBaselineRule = (*RangeReviewBaselineCodePrefixRule)(nil)

func (r *RangeReviewBaselineCodePrefixRule) Check(item *RangeReviewBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewBaselineLimitRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewBaselineRule = (*RangeReviewBaselineLimitRangeRule)(nil)

func (r *RangeReviewBaselineLimitRangeRule) Check(item *RangeReviewBaseline) []string {
	value := item.Limit
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, r.Max))
	}
	return problems
}

// RangeReviewBaselineValidator runs every rule of a range review baseline.
type RangeReviewBaselineValidator struct {
	Rules []RangeReviewBaselineRule
}

func (r *RangeReviewBaselineValidator) Validate(item *RangeReviewBaseline) []string {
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

func (r *RangeReviewBaselineValidator) RequireValid(item *RangeReviewBaseline) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewBaselineValidator) ValidateAll(items []*RangeReviewBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewBaselineValidator() *RangeReviewBaselineValidator {
	return &RangeReviewBaselineValidator{
		Rules: []RangeReviewBaselineRule{
			&RangeReviewBaselineCurrencyLengthRule{MaxLength: 64},
			&RangeReviewBaselineRequiredTitleRule{Message: "range review baseline needs an entry"},
			&RangeReviewBaselineTitleLengthRule{MaxLength: 1000},
			&RangeReviewBaselineCodePrefixRule{Prefix: "Q"},
			&RangeReviewBaselineLimitRangeRule{Min: 64, Max: 86400},
		},
	}
}

// RangeReviewBaselineStore keeps range review baselines by code.
type RangeReviewBaselineStore interface {
	Find(code string) (*RangeReviewBaseline, bool)
	Save(item *RangeReviewBaseline)
	Remove(code string) bool
	List() []*RangeReviewBaseline
}

// MemoryRangeReviewBaselineStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewBaselineStore struct {
	Items map[string]*RangeReviewBaseline
	Order []string
}

var _ RangeReviewBaselineStore = (*MemoryRangeReviewBaselineStore)(nil)

func (m *MemoryRangeReviewBaselineStore) Find(code string) (*RangeReviewBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewBaselineStore) Save(item *RangeReviewBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewBaselineStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewBaselineStore) List() []*RangeReviewBaseline {
	out := []*RangeReviewBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewBaselineStore() RangeReviewBaselineStore {
	return &MemoryRangeReviewBaselineStore{Items: map[string]*RangeReviewBaseline{}, Order: []string{}}
}

// CachedRangeReviewBaselineStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewBaselineStore struct {
	Inner  RangeReviewBaselineStore
	Cache  *cache.TTLCache[*RangeReviewBaseline]
	Hits   int
	Misses int
}

var _ RangeReviewBaselineStore = (*CachedRangeReviewBaselineStore)(nil)

func (c *CachedRangeReviewBaselineStore) Find(code string) (*RangeReviewBaseline, bool) {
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

func (c *CachedRangeReviewBaselineStore) Save(item *RangeReviewBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewBaselineStore) List() []*RangeReviewBaseline {
	return c.Inner.List()
}

func NewCachedRangeReviewBaselineStore(inner RangeReviewBaselineStore, ttl int, clockValue clock.Clock) RangeReviewBaselineStore {
	return &CachedRangeReviewBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewBaselineQuery selects range review baselines. Empty fields match all.
type RangeReviewBaselineQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (r *RangeReviewBaselineQuery) Matches(item *RangeReviewBaseline) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Budget < r.MinBudget {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewBaselineQuery) Apply(items []*RangeReviewBaseline) []*RangeReviewBaseline {
	matched := collections.Filter(items, func(candidate *RangeReviewBaseline) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewBaselines(store RangeReviewBaselineStore, query *RangeReviewBaselineQuery) []*RangeReviewBaseline {
	return query.Apply(store.List())
}

func RangeReviewBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// RangeReviewBaselineBudgetFit counts how many amounts fit in a budget of 64681.0, in order.
func RangeReviewBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64681.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyRangeReviewBaseline names the band a range review baseline score falls in.
func ClassifyRangeReviewBaseline(score float64) string {
	if score < 43.3 {
		return "medium"
	}
	if score < 53.5 {
		return "elevated"
	}
	if score < 74.3 {
		return "low"
	}
	return "high"
}
