package baseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceExceptionStatus where a variance exception is in its life cycle.
type VarianceExceptionStatus string

const (
	VarianceExceptionStatusProposed  VarianceExceptionStatus = "proposed"
	VarianceExceptionStatusApproved  VarianceExceptionStatus = "approved"
	VarianceExceptionStatusRejected  VarianceExceptionStatus = "rejected"
	VarianceExceptionStatusWithdrawn VarianceExceptionStatus = "withdrawn"
)

// VarianceException is the record of a variance exception and its current status.
type VarianceException struct {
	Code      string
	Title     string
	Margin    float64
	Ceiling   float64
	PromoCode string
	Reviewer  string
	Region    string
	Status    VarianceExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceException) IsTerminal() bool {
	switch v.Status {
	case VarianceExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (v *VarianceException) CanMoveTo(next VarianceExceptionStatus) bool {
	switch v.Status {
	case VarianceExceptionStatusProposed:
		return next == VarianceExceptionStatusWithdrawn
	case VarianceExceptionStatusApproved:
		return next == VarianceExceptionStatusWithdrawn
	case VarianceExceptionStatusRejected:
		return next == VarianceExceptionStatusWithdrawn
	}
	return false
}

func (v *VarianceException) MoveTo(next VarianceExceptionStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance exception %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceException) Label() string {
	return fmt.Sprintf("%v / %v", v.Code, v.Title)
}

func (v *VarianceException) WeightedValue() float64 {
	return math.Round((v.Margin-v.Ceiling)*100) / 100
}

func (v *VarianceException) Copy() *VarianceException {
	return &VarianceException{
		Code:      v.Code,
		Title:     v.Title,
		Margin:    v.Margin,
		Ceiling:   v.Ceiling,
		PromoCode: v.PromoCode,
		Reviewer:  v.Reviewer,
		Region:    v.Region,
		Status:    v.Status,
	}
}

func (v *VarianceException) GroupKey() string {
	return text.Normalize(v.Region)
}

// NewVarianceException starts a variance exception in status proposed.
func NewVarianceException(code string, title string) *VarianceException {
	return &VarianceException{
		Code:      code,
		Title:     title,
		Margin:    0.0,
		Ceiling:   0.0,
		PromoCode: "",
		Reviewer:  "",
		Region:    "",
		Status:    VarianceExceptionStatusProposed,
	}
}

// VarianceExceptionRule is a rule a variance exception must pass. Check returns its problems, or none.
type VarianceExceptionRule interface {
	Check(item *VarianceException) []string
}

type VarianceExceptionRequiredReviewerRule struct {
	Message string
}

var _ VarianceExceptionRule = (*VarianceExceptionRequiredReviewerRule)(nil)

func (v *VarianceExceptionRequiredReviewerRule) Check(item *VarianceException) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceExceptionRequiredTitleRule struct {
	Message string
}

var _ VarianceExceptionRule = (*VarianceExceptionRequiredTitleRule)(nil)

func (v *VarianceExceptionRequiredTitleRule) Check(item *VarianceException) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceExceptionTitleLengthRule struct {
	MaxLength int
}

var _ VarianceExceptionRule = (*VarianceExceptionTitleLengthRule)(nil)

func (v *VarianceExceptionTitleLengthRule) Check(item *VarianceException) []string {
	size := len(item.Title)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceExceptionCodePrefixRule struct {
	Prefix string
}

var _ VarianceExceptionRule = (*VarianceExceptionCodePrefixRule)(nil)

func (v *VarianceExceptionCodePrefixRule) Check(item *VarianceException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceExceptionCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceExceptionRule = (*VarianceExceptionCeilingRangeRule)(nil)

func (v *VarianceExceptionCeilingRangeRule) Check(item *VarianceException) []string {
	value := item.Ceiling
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

// VarianceExceptionValidator runs every rule of a variance exception.
type VarianceExceptionValidator struct {
	Rules []VarianceExceptionRule
}

func (v *VarianceExceptionValidator) Validate(item *VarianceException) []string {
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

func (v *VarianceExceptionValidator) RequireValid(item *VarianceException) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceExceptionValidator) ValidateAll(items []*VarianceException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceExceptionValidator() *VarianceExceptionValidator {
	return &VarianceExceptionValidator{
		Rules: []VarianceExceptionRule{
			&VarianceExceptionRequiredReviewerRule{Message: "variance exception needs this field"},
			&VarianceExceptionRequiredTitleRule{Message: "variance exception needs an entry"},
			&VarianceExceptionTitleLengthRule{MaxLength: 80},
			&VarianceExceptionCodePrefixRule{Prefix: "OPS"},
			&VarianceExceptionCeilingRangeRule{Min: 2.4, Max: 1560.5},
		},
	}
}

// VarianceExceptionStore keeps variance exceptions by code.
type VarianceExceptionStore interface {
	Find(code string) (*VarianceException, bool)
	Save(item *VarianceException)
	Remove(code string) bool
	List() []*VarianceException
}

// MemoryVarianceExceptionStore keeps records in memory, in the order they were first saved.
type MemoryVarianceExceptionStore struct {
	Items map[string]*VarianceException
	Order []string
}

var _ VarianceExceptionStore = (*MemoryVarianceExceptionStore)(nil)

func (m *MemoryVarianceExceptionStore) Find(code string) (*VarianceException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceExceptionStore) Save(item *VarianceException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceExceptionStore) Remove(code string) bool {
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

func (m *MemoryVarianceExceptionStore) List() []*VarianceException {
	out := []*VarianceException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceExceptionStore() VarianceExceptionStore {
	return &MemoryVarianceExceptionStore{Items: map[string]*VarianceException{}, Order: []string{}}
}

// CachedVarianceExceptionStore serves reads from a short-lived cache in front of another store.
type CachedVarianceExceptionStore struct {
	Inner  VarianceExceptionStore
	Cache  *cache.TTLCache[*VarianceException]
	Hits   int
	Misses int
}

var _ VarianceExceptionStore = (*CachedVarianceExceptionStore)(nil)

func (c *CachedVarianceExceptionStore) Find(code string) (*VarianceException, bool) {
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

func (c *CachedVarianceExceptionStore) Save(item *VarianceException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceExceptionStore) List() []*VarianceException {
	return c.Inner.List()
}

func NewCachedVarianceExceptionStore(inner VarianceExceptionStore, ttl int, clockValue clock.Clock) VarianceExceptionStore {
	return &CachedVarianceExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceExceptionQuery selects variance exceptions. Empty fields match all.
type VarianceExceptionQuery struct {
	Region     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (v *VarianceExceptionQuery) Matches(item *VarianceException) bool {
	if v.Region != "" && text.Normalize(item.Region) != text.Normalize(v.Region) {
		return false
	}
	if item.Ceiling < v.MinCeiling {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceExceptionQuery) Apply(items []*VarianceException) []*VarianceException {
	matched := collections.Filter(items, func(candidate *VarianceException) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceExceptions(store VarianceExceptionStore, query *VarianceExceptionQuery) []*VarianceException {
	return query.Apply(store.List())
}

func MergeVarianceExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// VarianceExceptionBudgetFit counts how many amounts fit in a budget of 22371.0, in order.
func VarianceExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22371.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func VarianceExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyVarianceException names the band a variance exception score falls in.
func ClassifyVarianceException(score float64) string {
	if score < 62.0 {
		return "ok"
	}
	if score < 81.7 {
		return "watch"
	}
	if score < 95.5 {
		return "elevated"
	}
	return "minimal"
}
