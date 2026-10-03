package drawerschedule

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

// RollingCashDrawerManifestStatus where a rolling cash drawer manifest is in its life cycle.
type RollingCashDrawerManifestStatus string

const (
	RollingCashDrawerManifestStatusNew     RollingCashDrawerManifestStatus = "new"
	RollingCashDrawerManifestStatusQueued  RollingCashDrawerManifestStatus = "queued"
	RollingCashDrawerManifestStatusRunning RollingCashDrawerManifestStatus = "running"
	RollingCashDrawerManifestStatusDone    RollingCashDrawerManifestStatus = "done"
	RollingCashDrawerManifestStatusFailed  RollingCashDrawerManifestStatus = "failed"
)

// RollingCashDrawerManifest is one rolling cash drawer manifest, with what the planners need to act on it.
type RollingCashDrawerManifest struct {
	Code      string
	Name      string
	Minimum   float64
	Region    string
	ShelfCode string
	Weight    float64
	Status    RollingCashDrawerManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingCashDrawerManifest) IsTerminal() bool {
	switch r.Status {
	case RollingCashDrawerManifestStatusFailed:
		return true
	}
	return false
}

func (r *RollingCashDrawerManifest) CanMoveTo(next RollingCashDrawerManifestStatus) bool {
	switch r.Status {
	case RollingCashDrawerManifestStatusNew:
		return next == RollingCashDrawerManifestStatusFailed
	case RollingCashDrawerManifestStatusQueued:
		return next == RollingCashDrawerManifestStatusRunning || next == RollingCashDrawerManifestStatusFailed
	case RollingCashDrawerManifestStatusRunning:
		switch next {
		case RollingCashDrawerManifestStatusDone, RollingCashDrawerManifestStatusFailed:
			return true
		}
		return false
	case RollingCashDrawerManifestStatusDone:
		switch next {
		case RollingCashDrawerManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingCashDrawerManifest) MoveTo(next RollingCashDrawerManifestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling cash drawer manifest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingCashDrawerManifest) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *RollingCashDrawerManifest) AdjustedLoad() float64 {
	return math.Round((r.Minimum-r.Weight)*100) / 100
}

func (r *RollingCashDrawerManifest) Copy() *RollingCashDrawerManifest {
	return &RollingCashDrawerManifest{
		Code:      r.Code,
		Name:      r.Name,
		Minimum:   r.Minimum,
		Region:    r.Region,
		ShelfCode: r.ShelfCode,
		Weight:    r.Weight,
		Status:    r.Status,
	}
}

func (r *RollingCashDrawerManifest) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRollingCashDrawerManifest starts a rolling cash drawer manifest in status new.
func NewRollingCashDrawerManifest(code string, name string) *RollingCashDrawerManifest {
	return &RollingCashDrawerManifest{
		Code:      code,
		Name:      name,
		Minimum:   0.0,
		Region:    "",
		ShelfCode: "",
		Weight:    0.0,
		Status:    RollingCashDrawerManifestStatusNew,
	}
}

// RollingCashDrawerManifestRule is a rule a rolling cash drawer manifest must pass. Check returns its
// problems, or none.
type RollingCashDrawerManifestRule interface {
	Check(item *RollingCashDrawerManifest) []string
}

type RollingCashDrawerManifestCodeLengthRule struct {
	MaxLength int
}

var _ RollingCashDrawerManifestRule = (*RollingCashDrawerManifestCodeLengthRule)(nil)

func (r *RollingCashDrawerManifestCodeLengthRule) Check(item *RollingCashDrawerManifest) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCashDrawerManifestShelfCodeLengthRule struct {
	MaxLength int
}

var _ RollingCashDrawerManifestRule = (*RollingCashDrawerManifestShelfCodeLengthRule)(nil)

func (r *RollingCashDrawerManifestShelfCodeLengthRule) Check(item *RollingCashDrawerManifest) []string {
	size := len(item.ShelfCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCashDrawerManifestCodePrefixRule struct {
	Prefix string
}

var _ RollingCashDrawerManifestRule = (*RollingCashDrawerManifestCodePrefixRule)(nil)

func (r *RollingCashDrawerManifestCodePrefixRule) Check(item *RollingCashDrawerManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingCashDrawerManifestAllowedShelfCodeRule struct {
	Allowed []string
}

var _ RollingCashDrawerManifestRule = (*RollingCashDrawerManifestAllowedShelfCodeRule)(nil)

func (r *RollingCashDrawerManifestAllowedShelfCodeRule) Check(item *RollingCashDrawerManifest) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is duplicated", item.ShelfCode)}
	}
	return []string{}
}

type RollingCashDrawerManifestRequiredCodeRule struct {
	Message string
}

var _ RollingCashDrawerManifestRule = (*RollingCashDrawerManifestRequiredCodeRule)(nil)

func (r *RollingCashDrawerManifestRequiredCodeRule) Check(item *RollingCashDrawerManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingCashDrawerManifestValidator runs every rule of a rolling cash drawer manifest.
type RollingCashDrawerManifestValidator struct {
	Rules []RollingCashDrawerManifestRule
}

func (r *RollingCashDrawerManifestValidator) Validate(item *RollingCashDrawerManifest) []string {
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

func (r *RollingCashDrawerManifestValidator) RequireValid(item *RollingCashDrawerManifest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingCashDrawerManifestValidator) ValidateAll(items []*RollingCashDrawerManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingCashDrawerManifestValidator() *RollingCashDrawerManifestValidator {
	return &RollingCashDrawerManifestValidator{
		Rules: []RollingCashDrawerManifestRule{
			&RollingCashDrawerManifestCodeLengthRule{MaxLength: 80},
			&RollingCashDrawerManifestShelfCodeLengthRule{MaxLength: 80},
			&RollingCashDrawerManifestCodePrefixRule{Prefix: "ACM"},
			&RollingCashDrawerManifestAllowedShelfCodeRule{Allowed: []string{"legacy", "pending", "batched"}},
			&RollingCashDrawerManifestRequiredCodeRule{Message: "rolling cash drawer manifest needs a value"},
		},
	}
}

// RollingCashDrawerManifestStore keeps rolling cash drawer manifests by code.
type RollingCashDrawerManifestStore interface {
	Find(code string) (*RollingCashDrawerManifest, bool)
	Save(item *RollingCashDrawerManifest)
	Remove(code string) bool
	List() []*RollingCashDrawerManifest
}

// MemoryRollingCashDrawerManifestStore keeps records in memory, in the order they were first saved.
type MemoryRollingCashDrawerManifestStore struct {
	Items map[string]*RollingCashDrawerManifest
	Order []string
}

var _ RollingCashDrawerManifestStore = (*MemoryRollingCashDrawerManifestStore)(nil)

func (m *MemoryRollingCashDrawerManifestStore) Find(code string) (*RollingCashDrawerManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingCashDrawerManifestStore) Save(item *RollingCashDrawerManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingCashDrawerManifestStore) Remove(code string) bool {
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

func (m *MemoryRollingCashDrawerManifestStore) List() []*RollingCashDrawerManifest {
	out := []*RollingCashDrawerManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingCashDrawerManifestStore() RollingCashDrawerManifestStore {
	return &MemoryRollingCashDrawerManifestStore{
		Items: map[string]*RollingCashDrawerManifest{},
		Order: []string{},
	}
}

// CachedRollingCashDrawerManifestStore serves reads from a short-lived cache in front of another store.
type CachedRollingCashDrawerManifestStore struct {
	Inner  RollingCashDrawerManifestStore
	Cache  *cache.TTLCache[*RollingCashDrawerManifest]
	Hits   int
	Misses int
}

var _ RollingCashDrawerManifestStore = (*CachedRollingCashDrawerManifestStore)(nil)

func (c *CachedRollingCashDrawerManifestStore) Find(code string) (*RollingCashDrawerManifest, bool) {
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

func (c *CachedRollingCashDrawerManifestStore) Save(item *RollingCashDrawerManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingCashDrawerManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingCashDrawerManifestStore) List() []*RollingCashDrawerManifest {
	return c.Inner.List()
}

func NewCachedRollingCashDrawerManifestStore(inner RollingCashDrawerManifestStore, ttl int, clockValue clock.Clock) RollingCashDrawerManifestStore {
	return &CachedRollingCashDrawerManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingCashDrawerManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingCashDrawerManifestQuery selects rolling cash drawer manifests. Empty fields match all.
type RollingCashDrawerManifestQuery struct {
	Region    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (r *RollingCashDrawerManifestQuery) Matches(item *RollingCashDrawerManifest) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.Weight < r.MinWeight {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingCashDrawerManifestQuery) Apply(items []*RollingCashDrawerManifest) []*RollingCashDrawerManifest {
	matched := collections.Filter(items, func(candidate *RollingCashDrawerManifest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingCashDrawerManifests(store RollingCashDrawerManifestStore, query *RollingCashDrawerManifestQuery) []*RollingCashDrawerManifest {
	return query.Apply(store.List())
}

func MergeRollingCashDrawerManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingCashDrawerManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeRollingCashDrawerManifest runs the default retry policy against a probe that succeeds late.
func ProbeRollingCashDrawerManifest() int {
	policy := retry.DefaultPolicy("rolling-cash-drawer-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RollingCashDrawerManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
