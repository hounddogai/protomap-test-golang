package metric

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

// RegionalCurbsideRollupStatus where a regional curbside rollup is in its life cycle.
type RegionalCurbsideRollupStatus string

const (
	RegionalCurbsideRollupStatusPlanned    RegionalCurbsideRollupStatus = "planned"
	RegionalCurbsideRollupStatusScheduled  RegionalCurbsideRollupStatus = "scheduled"
	RegionalCurbsideRollupStatusInProgress RegionalCurbsideRollupStatus = "in_progress"
	RegionalCurbsideRollupStatusCompleted  RegionalCurbsideRollupStatus = "completed"
	RegionalCurbsideRollupStatusCancelled  RegionalCurbsideRollupStatus = "cancelled"
)

// RegionalCurbsideRollup is one regional curbside rollup, with what the planners need to act on it.
type RegionalCurbsideRollup struct {
	Code     string
	Label    string
	OwnerID  string
	Limit    int
	Country  string
	Summary  string
	Capacity int
	Status   RegionalCurbsideRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCurbsideRollup) IsTerminal() bool {
	switch r.Status {
	case RegionalCurbsideRollupStatusCancelled:
		return true
	}
	return false
}

func (r *RegionalCurbsideRollup) CanMoveTo(next RegionalCurbsideRollupStatus) bool {
	switch r.Status {
	case RegionalCurbsideRollupStatusPlanned:
		return next == RegionalCurbsideRollupStatusInProgress
	case RegionalCurbsideRollupStatusScheduled:
		switch next {
		case RegionalCurbsideRollupStatusCompleted, RegionalCurbsideRollupStatusCancelled:
			return true
		}
		return false
	case RegionalCurbsideRollupStatusInProgress:
		return next == RegionalCurbsideRollupStatusCompleted || next == RegionalCurbsideRollupStatusCancelled
	case RegionalCurbsideRollupStatusCompleted:
		switch next {
		case RegionalCurbsideRollupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCurbsideRollup) MoveTo(next RegionalCurbsideRollupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional curbside rollup %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalCurbsideRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional curbside rollup", r.Code)
}

func (r *RegionalCurbsideRollup) ProjectedTotal() float64 {
	return math.Round(float64(r.Capacity)*float64(r.Limit)*100) / 100
}

func (r *RegionalCurbsideRollup) Copy() *RegionalCurbsideRollup {
	return &RegionalCurbsideRollup{
		Code:     r.Code,
		Label:    r.Label,
		OwnerID:  r.OwnerID,
		Limit:    r.Limit,
		Country:  r.Country,
		Summary:  r.Summary,
		Capacity: r.Capacity,
		Status:   r.Status,
	}
}

func (r *RegionalCurbsideRollup) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRegionalCurbsideRollup starts a regional curbside rollup in status planned.
func NewRegionalCurbsideRollup(code string, label string) *RegionalCurbsideRollup {
	return &RegionalCurbsideRollup{
		Code:     code,
		Label:    label,
		OwnerID:  "",
		Limit:    0,
		Country:  "",
		Summary:  "",
		Capacity: 0,
		Status:   RegionalCurbsideRollupStatusPlanned,
	}
}

// RegionalCurbsideRollupRule is a rule a regional curbside rollup must pass. Check returns its problems, or
// none.
type RegionalCurbsideRollupRule interface {
	Check(item *RegionalCurbsideRollup) []string
}

type RegionalCurbsideRollupRequiredLabelRule struct {
	Message string
}

var _ RegionalCurbsideRollupRule = (*RegionalCurbsideRollupRequiredLabelRule)(nil)

func (r *RegionalCurbsideRollupRequiredLabelRule) Check(item *RegionalCurbsideRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCurbsideRollupRequiredCountryRule struct {
	Message string
}

var _ RegionalCurbsideRollupRule = (*RegionalCurbsideRollupRequiredCountryRule)(nil)

func (r *RegionalCurbsideRollupRequiredCountryRule) Check(item *RegionalCurbsideRollup) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCurbsideRollupLabelLengthRule struct {
	MaxLength int
}

var _ RegionalCurbsideRollupRule = (*RegionalCurbsideRollupLabelLengthRule)(nil)

func (r *RegionalCurbsideRollupLabelLengthRule) Check(item *RegionalCurbsideRollup) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCurbsideRollupOwnerIDLengthRule struct {
	MaxLength int
}

var _ RegionalCurbsideRollupRule = (*RegionalCurbsideRollupOwnerIDLengthRule)(nil)

func (r *RegionalCurbsideRollupOwnerIDLengthRule) Check(item *RegionalCurbsideRollup) []string {
	size := len(item.OwnerID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalCurbsideRollupValidator runs every rule of a regional curbside rollup.
type RegionalCurbsideRollupValidator struct {
	Rules []RegionalCurbsideRollupRule
}

func (r *RegionalCurbsideRollupValidator) Validate(item *RegionalCurbsideRollup) []string {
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

func (r *RegionalCurbsideRollupValidator) RequireValid(item *RegionalCurbsideRollup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCurbsideRollupValidator) ValidateAll(items []*RegionalCurbsideRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCurbsideRollupValidator() *RegionalCurbsideRollupValidator {
	return &RegionalCurbsideRollupValidator{
		Rules: []RegionalCurbsideRollupRule{
			&RegionalCurbsideRollupRequiredLabelRule{Message: "regional curbside rollup needs a value"},
			&RegionalCurbsideRollupRequiredCountryRule{Message: "regional curbside rollup needs an entry"},
			&RegionalCurbsideRollupLabelLengthRule{MaxLength: 255},
			&RegionalCurbsideRollupOwnerIDLengthRule{MaxLength: 16},
		},
	}
}

// RegionalCurbsideRollupStore keeps regional curbside rollups by code.
type RegionalCurbsideRollupStore interface {
	Find(code string) (*RegionalCurbsideRollup, bool)
	Save(item *RegionalCurbsideRollup)
	Remove(code string) bool
	List() []*RegionalCurbsideRollup
}

// MemoryRegionalCurbsideRollupStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCurbsideRollupStore struct {
	Items map[string]*RegionalCurbsideRollup
	Order []string
}

var _ RegionalCurbsideRollupStore = (*MemoryRegionalCurbsideRollupStore)(nil)

func (m *MemoryRegionalCurbsideRollupStore) Find(code string) (*RegionalCurbsideRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCurbsideRollupStore) Save(item *RegionalCurbsideRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCurbsideRollupStore) Remove(code string) bool {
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

func (m *MemoryRegionalCurbsideRollupStore) List() []*RegionalCurbsideRollup {
	out := []*RegionalCurbsideRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCurbsideRollupStore() RegionalCurbsideRollupStore {
	return &MemoryRegionalCurbsideRollupStore{Items: map[string]*RegionalCurbsideRollup{}, Order: []string{}}
}

// CachedRegionalCurbsideRollupStore serves reads from a short-lived cache in front of another store.
type CachedRegionalCurbsideRollupStore struct {
	Inner  RegionalCurbsideRollupStore
	Cache  *cache.TTLCache[*RegionalCurbsideRollup]
	Hits   int
	Misses int
}

var _ RegionalCurbsideRollupStore = (*CachedRegionalCurbsideRollupStore)(nil)

func (c *CachedRegionalCurbsideRollupStore) Find(code string) (*RegionalCurbsideRollup, bool) {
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

func (c *CachedRegionalCurbsideRollupStore) Save(item *RegionalCurbsideRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCurbsideRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCurbsideRollupStore) List() []*RegionalCurbsideRollup {
	return c.Inner.List()
}

func NewCachedRegionalCurbsideRollupStore(inner RegionalCurbsideRollupStore, ttl int, clockValue clock.Clock) RegionalCurbsideRollupStore {
	return &CachedRegionalCurbsideRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCurbsideRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCurbsideRollupQuery selects regional curbside rollups. Empty fields match all.
type RegionalCurbsideRollupQuery struct {
	Country     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (r *RegionalCurbsideRollupQuery) Matches(item *RegionalCurbsideRollup) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.Capacity < r.MinCapacity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCurbsideRollupQuery) Apply(items []*RegionalCurbsideRollup) []*RegionalCurbsideRollup {
	matched := collections.Filter(items, func(candidate *RegionalCurbsideRollup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCurbsideRollups(store RegionalCurbsideRollupStore, query *RegionalCurbsideRollupQuery) []*RegionalCurbsideRollup {
	return query.Apply(store.List())
}

// RegionalCurbsideRollupCoordinator moves regional curbside rollups through their life cycle and keeps a
// journal of what it did.
type RegionalCurbsideRollupCoordinator struct {
	Store     RegionalCurbsideRollupStore
	Validator *RegionalCurbsideRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalCurbsideRollupCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalCurbsideRollupCoordinator) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional curbside rollup %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalCurbsideRollupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RegionalCurbsideRollupCoordinator) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional curbside rollup %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalCurbsideRollupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RegionalCurbsideRollupCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRegionalCurbsideRollupCoordinator(store RegionalCurbsideRollupStore, clockValue clock.Clock) *RegionalCurbsideRollupCoordinator {
	return &RegionalCurbsideRollupCoordinator{
		Store:     store,
		Validator: DefaultRegionalCurbsideRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRegionalCurbsideRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RegionalCurbsideRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
