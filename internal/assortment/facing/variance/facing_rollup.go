package variance

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingRollupStatus where a facing rollup is in its life cycle.
type FacingRollupStatus string

const (
	FacingRollupStatusRequested FacingRollupStatus = "requested"
	FacingRollupStatusGranted   FacingRollupStatus = "granted"
	FacingRollupStatusRevoked   FacingRollupStatus = "revoked"
	FacingRollupStatusExpired   FacingRollupStatus = "expired"
)

// FacingRollup is a facing rollup. Its code is unique within a tenant.
type FacingRollup struct {
	Code      string
	Name      string
	ExpiresAt int
	Aisle     string
	Category  string
	Status    FacingRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingRollup) IsTerminal() bool {
	switch f.Status {
	case FacingRollupStatusExpired:
		return true
	}
	return false
}

func (f *FacingRollup) CanMoveTo(next FacingRollupStatus) bool {
	switch f.Status {
	case FacingRollupStatusRequested:
		switch next {
		case FacingRollupStatusRevoked:
			return true
		}
		return false
	case FacingRollupStatusGranted:
		switch next {
		case FacingRollupStatusRevoked, FacingRollupStatusExpired:
			return true
		}
		return false
	case FacingRollupStatusRevoked:
		switch next {
		case FacingRollupStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FacingRollup) MoveTo(next FacingRollupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing rollup %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FacingRollup) Label() string {
	return fmt.Sprintf("%v %v", "facing rollup", f.Code)
}

func (f *FacingRollup) MeasuredValue() float64 {
	return float64(f.ExpiresAt)
}

func (f *FacingRollup) Copy() *FacingRollup {
	return &FacingRollup{
		Code:      f.Code,
		Name:      f.Name,
		ExpiresAt: f.ExpiresAt,
		Aisle:     f.Aisle,
		Category:  f.Category,
		Status:    f.Status,
	}
}

func (f *FacingRollup) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewFacingRollup starts a facing rollup in status requested.
func NewFacingRollup(code string, name string) *FacingRollup {
	return &FacingRollup{
		Code:      code,
		Name:      name,
		ExpiresAt: 0,
		Aisle:     "",
		Category:  "",
		Status:    FacingRollupStatusRequested,
	}
}

// FacingRollupRule is a rule a facing rollup must pass. Check returns its problems, or none.
type FacingRollupRule interface {
	Check(item *FacingRollup) []string
}

type FacingRollupExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ FacingRollupRule = (*FacingRollupExpiresAtRangeRule)(nil)

func (f *FacingRollupExpiresAtRangeRule) Check(item *FacingRollup) []string {
	value := item.ExpiresAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingRollupCodePrefixRule struct {
	Prefix string
}

var _ FacingRollupRule = (*FacingRollupCodePrefixRule)(nil)

func (f *FacingRollupCodePrefixRule) Check(item *FacingRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingRollupRequiredAisleRule struct {
	Message string
}

var _ FacingRollupRule = (*FacingRollupRequiredAisleRule)(nil)

func (f *FacingRollupRequiredAisleRule) Check(item *FacingRollup) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingRollupValidator runs every rule of a facing rollup.
type FacingRollupValidator struct {
	Rules []FacingRollupRule
}

func (f *FacingRollupValidator) Validate(item *FacingRollup) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingRollupValidator) RequireValid(item *FacingRollup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingRollupValidator) ValidateAll(items []*FacingRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingRollupValidator() *FacingRollupValidator {
	return &FacingRollupValidator{
		Rules: []FacingRollupRule{
			&FacingRollupExpiresAtRangeRule{Min: 64, Max: 86400},
			&FacingRollupCodePrefixRule{Prefix: "X"},
			&FacingRollupRequiredAisleRule{Message: "facing rollup needs this field"},
		},
	}
}

// FacingRollupStore keeps facing rollups by code.
type FacingRollupStore interface {
	Find(code string) (*FacingRollup, bool)
	Save(item *FacingRollup)
	Remove(code string) bool
	List() []*FacingRollup
}

// MemoryFacingRollupStore keeps records in memory, in the order they were first saved.
type MemoryFacingRollupStore struct {
	Items map[string]*FacingRollup
	Order []string
}

var _ FacingRollupStore = (*MemoryFacingRollupStore)(nil)

func (m *MemoryFacingRollupStore) Find(code string) (*FacingRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingRollupStore) Save(item *FacingRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingRollupStore) Remove(code string) bool {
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

func (m *MemoryFacingRollupStore) List() []*FacingRollup {
	out := []*FacingRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingRollupStore() FacingRollupStore {
	return &MemoryFacingRollupStore{Items: map[string]*FacingRollup{}, Order: []string{}}
}

// CachedFacingRollupStore serves reads from a short-lived cache in front of another store.
type CachedFacingRollupStore struct {
	Inner  FacingRollupStore
	Cache  *cache.TTLCache[*FacingRollup]
	Hits   int
	Misses int
}

var _ FacingRollupStore = (*CachedFacingRollupStore)(nil)

func (c *CachedFacingRollupStore) Find(code string) (*FacingRollup, bool) {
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

func (c *CachedFacingRollupStore) Save(item *FacingRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingRollupStore) List() []*FacingRollup {
	return c.Inner.List()
}

func NewCachedFacingRollupStore(inner FacingRollupStore, ttl int, clockValue clock.Clock) FacingRollupStore {
	return &CachedFacingRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingRollupQuery selects facing rollups. Empty fields match all.
type FacingRollupQuery struct {
	Category     string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (f *FacingRollupQuery) Matches(item *FacingRollup) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.ExpiresAt < f.MinExpiresAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingRollupQuery) Apply(items []*FacingRollup) []*FacingRollup {
	matched := collections.Filter(items, func(candidate *FacingRollup) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingRollups(store FacingRollupStore, query *FacingRollupQuery) []*FacingRollup {
	return query.Apply(store.List())
}

func FacingRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeFacingRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FacingRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeFacingRollup runs the default retry policy against a probe that succeeds late.
func ProbeFacingRollup() int {
	policy := retry.DefaultPolicy("facing-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
