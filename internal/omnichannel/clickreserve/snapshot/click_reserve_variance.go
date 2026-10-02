package snapshot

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

// ClickReserveVarianceStatus where a click reserve variance is in its life cycle.
type ClickReserveVarianceStatus string

const (
	ClickReserveVarianceStatusRequested ClickReserveVarianceStatus = "requested"
	ClickReserveVarianceStatusGranted   ClickReserveVarianceStatus = "granted"
	ClickReserveVarianceStatusRevoked   ClickReserveVarianceStatus = "revoked"
	ClickReserveVarianceStatusExpired   ClickReserveVarianceStatus = "expired"
)

// ClickReserveVariance is a click reserve variance. Its code is unique within a tenant.
type ClickReserveVariance struct {
	Code       string
	Title      string
	WindowDays int
	UnitPrice  float64
	Visible    bool
	BatchSize  int
	Status     ClickReserveVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveVariance) IsTerminal() bool {
	switch c.Status {
	case ClickReserveVarianceStatusExpired:
		return true
	}
	return false
}

func (c *ClickReserveVariance) CanMoveTo(next ClickReserveVarianceStatus) bool {
	switch c.Status {
	case ClickReserveVarianceStatusRequested:
		switch next {
		case ClickReserveVarianceStatusGranted, ClickReserveVarianceStatusRevoked:
			return true
		}
		return false
	case ClickReserveVarianceStatusGranted:
		switch next {
		case ClickReserveVarianceStatusExpired:
			return true
		}
		return false
	case ClickReserveVarianceStatusRevoked:
		return next == ClickReserveVarianceStatusExpired
	}
	return false
}

func (c *ClickReserveVariance) MoveTo(next ClickReserveVarianceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve variance %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveVariance) Label() string {
	return fmt.Sprintf("%v %v", "click reserve variance", c.Code)
}

func (c *ClickReserveVariance) NetValue() float64 {
	return math.Round(float64(c.BatchSize)*float64(c.WindowDays)*100) / 100
}

func (c *ClickReserveVariance) Copy() *ClickReserveVariance {
	return &ClickReserveVariance{
		Code:       c.Code,
		Title:      c.Title,
		WindowDays: c.WindowDays,
		UnitPrice:  c.UnitPrice,
		Visible:    c.Visible,
		BatchSize:  c.BatchSize,
		Status:     c.Status,
	}
}

func (c *ClickReserveVariance) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClickReserveVariance starts a click reserve variance in status requested.
func NewClickReserveVariance(code string, title string) *ClickReserveVariance {
	return &ClickReserveVariance{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		UnitPrice:  0.0,
		Visible:    false,
		BatchSize:  0,
		Status:     ClickReserveVarianceStatusRequested,
	}
}

// ClickReserveVarianceRule is a rule a click reserve variance must pass. Check returns its problems, or none.
type ClickReserveVarianceRule interface {
	Check(item *ClickReserveVariance) []string
}

type ClickReserveVarianceCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveVarianceRule = (*ClickReserveVarianceCodeLengthRule)(nil)

func (c *ClickReserveVarianceCodeLengthRule) Check(item *ClickReserveVariance) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveVarianceVisibleGuardRule struct {
	Limit int
}

var _ ClickReserveVarianceRule = (*ClickReserveVarianceVisibleGuardRule)(nil)

func (c *ClickReserveVarianceVisibleGuardRule) Check(item *ClickReserveVariance) []string {
	if item.Visible && item.WindowDays > c.Limit {
		return []string{fmt.Sprintf("window days %v exceeds %v while visible", item.WindowDays, c.Limit)}
	}
	return []string{}
}

type ClickReserveVarianceTitleLengthRule struct {
	MaxLength int
}

var _ ClickReserveVarianceRule = (*ClickReserveVarianceTitleLengthRule)(nil)

func (c *ClickReserveVarianceTitleLengthRule) Check(item *ClickReserveVariance) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveVarianceValidator runs every rule of a click reserve variance.
type ClickReserveVarianceValidator struct {
	Rules []ClickReserveVarianceRule
}

func (c *ClickReserveVarianceValidator) Validate(item *ClickReserveVariance) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveVarianceValidator) RequireValid(item *ClickReserveVariance) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveVarianceValidator) ValidateAll(items []*ClickReserveVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveVarianceValidator() *ClickReserveVarianceValidator {
	return &ClickReserveVarianceValidator{
		Rules: []ClickReserveVarianceRule{
			&ClickReserveVarianceCodeLengthRule{MaxLength: 64},
			&ClickReserveVarianceVisibleGuardRule{Limit: 3600},
			&ClickReserveVarianceTitleLengthRule{MaxLength: 16},
		},
	}
}

// ClickReserveVarianceStore keeps click reserve variances by code.
type ClickReserveVarianceStore interface {
	Find(code string) (*ClickReserveVariance, bool)
	Save(item *ClickReserveVariance)
	Remove(code string) bool
	List() []*ClickReserveVariance
}

// MemoryClickReserveVarianceStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveVarianceStore struct {
	Items map[string]*ClickReserveVariance
	Order []string
}

var _ ClickReserveVarianceStore = (*MemoryClickReserveVarianceStore)(nil)

func (m *MemoryClickReserveVarianceStore) Find(code string) (*ClickReserveVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveVarianceStore) Save(item *ClickReserveVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveVarianceStore) Remove(code string) bool {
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

func (m *MemoryClickReserveVarianceStore) List() []*ClickReserveVariance {
	out := []*ClickReserveVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveVarianceStore() ClickReserveVarianceStore {
	return &MemoryClickReserveVarianceStore{Items: map[string]*ClickReserveVariance{}, Order: []string{}}
}

// CachedClickReserveVarianceStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveVarianceStore struct {
	Inner  ClickReserveVarianceStore
	Cache  *cache.TTLCache[*ClickReserveVariance]
	Hits   int
	Misses int
}

var _ ClickReserveVarianceStore = (*CachedClickReserveVarianceStore)(nil)

func (c *CachedClickReserveVarianceStore) Find(code string) (*ClickReserveVariance, bool) {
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

func (c *CachedClickReserveVarianceStore) Save(item *ClickReserveVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveVarianceStore) List() []*ClickReserveVariance {
	return c.Inner.List()
}

func NewCachedClickReserveVarianceStore(inner ClickReserveVarianceStore, ttl int, clockValue clock.Clock) ClickReserveVarianceStore {
	return &CachedClickReserveVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveVariance](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveVarianceQuery selects click reserve variances. Empty fields match all.
type ClickReserveVarianceQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (c *ClickReserveVarianceQuery) Matches(item *ClickReserveVariance) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.WindowDays < c.MinWindowDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveVarianceQuery) Apply(items []*ClickReserveVariance) []*ClickReserveVariance {
	matched := collections.Filter(items, func(candidate *ClickReserveVariance) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveVariances(store ClickReserveVarianceStore, query *ClickReserveVarianceQuery) []*ClickReserveVariance {
	return query.Apply(store.List())
}

// NormalizeClickReserveVarianceCode puts a click reserve variance code in its canonical CRV- form.
func NormalizeClickReserveVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRV-") {
		return clean
	}
	return fmt.Sprintf("CRV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ClickReserveVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeClickReserveVariance runs the default retry policy against a probe that succeeds late.
func ProbeClickReserveVariance() int {
	policy := retry.DefaultPolicy("click-reserve-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ClickReserveVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
