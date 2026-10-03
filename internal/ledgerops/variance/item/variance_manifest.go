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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceManifestStatus where a variance manifest is in its life cycle.
type VarianceManifestStatus string

const (
	VarianceManifestStatusIdle     VarianceManifestStatus = "idle"
	VarianceManifestStatusWarming  VarianceManifestStatus = "warming"
	VarianceManifestStatusReady    VarianceManifestStatus = "ready"
	VarianceManifestStatusDraining VarianceManifestStatus = "draining"
	VarianceManifestStatusStopped  VarianceManifestStatus = "stopped"
)

// VarianceManifest is one variance manifest, with what the planners need to act on it.
type VarianceManifest struct {
	Code     string
	Label    string
	VendorID string
	Maximum  float64
	Retries  int
	Attempts int
	Status   VarianceManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceManifest) IsTerminal() bool {
	switch v.Status {
	case VarianceManifestStatusStopped:
		return true
	}
	return false
}

func (v *VarianceManifest) CanMoveTo(next VarianceManifestStatus) bool {
	switch v.Status {
	case VarianceManifestStatusIdle:
		switch next {
		case VarianceManifestStatusDraining, VarianceManifestStatusStopped:
			return true
		}
		return false
	case VarianceManifestStatusWarming:
		switch next {
		case VarianceManifestStatusReady, VarianceManifestStatusStopped:
			return true
		}
		return false
	case VarianceManifestStatusReady:
		return next == VarianceManifestStatusDraining || next == VarianceManifestStatusStopped
	case VarianceManifestStatusDraining:
		switch next {
		case VarianceManifestStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceManifest) MoveTo(next VarianceManifestStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance manifest %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceManifest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", v.Code, v.Label)
}

func (v *VarianceManifest) ProjectedVolume() float64 {
	return math.Round((float64(v.Attempts)+float64(v.Retries))*100) / 100
}

func (v *VarianceManifest) Copy() *VarianceManifest {
	return &VarianceManifest{
		Code:     v.Code,
		Label:    v.Label,
		VendorID: v.VendorID,
		Maximum:  v.Maximum,
		Retries:  v.Retries,
		Attempts: v.Attempts,
		Status:   v.Status,
	}
}

func (v *VarianceManifest) GroupKey() string {
	return text.Normalize(v.Label)
}

// NewVarianceManifest starts a variance manifest in status idle.
func NewVarianceManifest(code string, label string) *VarianceManifest {
	return &VarianceManifest{
		Code:     code,
		Label:    label,
		VendorID: "",
		Maximum:  0.0,
		Retries:  0,
		Attempts: 0,
		Status:   VarianceManifestStatusIdle,
	}
}

// VarianceManifestRule is a rule a variance manifest must pass. Check returns its problems, or none.
type VarianceManifestRule interface {
	Check(itemValue *VarianceManifest) []string
}

type VarianceManifestCodePrefixRule struct {
	Prefix string
}

var _ VarianceManifestRule = (*VarianceManifestCodePrefixRule)(nil)

func (v *VarianceManifestCodePrefixRule) Check(itemValue *VarianceManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(itemValue.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceManifestMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceManifestRule = (*VarianceManifestMaximumRangeRule)(nil)

func (v *VarianceManifestMaximumRangeRule) Check(itemValue *VarianceManifest) []string {
	value := itemValue.Maximum
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceManifestRetriesRangeRule struct {
	Min int
	Max int
}

var _ VarianceManifestRule = (*VarianceManifestRetriesRangeRule)(nil)

func (v *VarianceManifestRetriesRangeRule) Check(itemValue *VarianceManifest) []string {
	value := itemValue.Retries
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceManifestVendorIDLengthRule struct {
	MaxLength int
}

var _ VarianceManifestRule = (*VarianceManifestVendorIDLengthRule)(nil)

func (v *VarianceManifestVendorIDLengthRule) Check(itemValue *VarianceManifest) []string {
	size := len(itemValue.VendorID)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceManifestRequiredCodeRule struct {
	Message string
}

var _ VarianceManifestRule = (*VarianceManifestRequiredCodeRule)(nil)

func (v *VarianceManifestRequiredCodeRule) Check(itemValue *VarianceManifest) []string {
	if strings.TrimSpace(itemValue.Code) == "" {
		return []string{v.Message}
	}
	return []string{}
}

// VarianceManifestValidator runs every rule of a variance manifest.
type VarianceManifestValidator struct {
	Rules []VarianceManifestRule
}

func (v *VarianceManifestValidator) Validate(itemValue *VarianceManifest) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(itemValue) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceManifestValidator) RequireValid(itemValue *VarianceManifest) error {
	problems := v.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceManifestValidator) ValidateAll(items []*VarianceManifest) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := v.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultVarianceManifestValidator() *VarianceManifestValidator {
	return &VarianceManifestValidator{
		Rules: []VarianceManifestRule{
			&VarianceManifestCodePrefixRule{Prefix: "REF"},
			&VarianceManifestMaximumRangeRule{Min: 2.2, Max: 4913.3},
			&VarianceManifestRetriesRangeRule{Min: 32, Max: 80},
			&VarianceManifestVendorIDLengthRule{MaxLength: 80},
			&VarianceManifestRequiredCodeRule{Message: "variance manifest needs this field"},
		},
	}
}

// VarianceManifestStore keeps variance manifests by code.
type VarianceManifestStore interface {
	Find(code string) (*VarianceManifest, bool)
	Save(itemValue *VarianceManifest)
	Remove(code string) bool
	List() []*VarianceManifest
}

// MemoryVarianceManifestStore keeps records in memory, in the order they were first saved.
type MemoryVarianceManifestStore struct {
	Items map[string]*VarianceManifest
	Order []string
}

var _ VarianceManifestStore = (*MemoryVarianceManifestStore)(nil)

func (m *MemoryVarianceManifestStore) Find(code string) (*VarianceManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceManifestStore) Save(itemValue *VarianceManifest) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryVarianceManifestStore) Remove(code string) bool {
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

func (m *MemoryVarianceManifestStore) List() []*VarianceManifest {
	out := []*VarianceManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceManifestStore() VarianceManifestStore {
	return &MemoryVarianceManifestStore{Items: map[string]*VarianceManifest{}, Order: []string{}}
}

// CachedVarianceManifestStore serves reads from a short-lived cache in front of another store.
type CachedVarianceManifestStore struct {
	Inner  VarianceManifestStore
	Cache  *cache.TTLCache[*VarianceManifest]
	Hits   int
	Misses int
}

var _ VarianceManifestStore = (*CachedVarianceManifestStore)(nil)

func (c *CachedVarianceManifestStore) Find(code string) (*VarianceManifest, bool) {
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

func (c *CachedVarianceManifestStore) Save(itemValue *VarianceManifest) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedVarianceManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceManifestStore) List() []*VarianceManifest {
	return c.Inner.List()
}

func NewCachedVarianceManifestStore(inner VarianceManifestStore, ttl int, clockValue clock.Clock) VarianceManifestStore {
	return &CachedVarianceManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceManifest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceManifestQuery selects variance manifests. Empty fields match all.
type VarianceManifestQuery struct {
	Label      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (v *VarianceManifestQuery) Matches(itemValue *VarianceManifest) bool {
	if v.Label != "" && text.Normalize(itemValue.Label) != text.Normalize(v.Label) {
		return false
	}
	if itemValue.Maximum < v.MinMaximum {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (v *VarianceManifestQuery) Apply(items []*VarianceManifest) []*VarianceManifest {
	matched := collections.Filter(items, func(candidate *VarianceManifest) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceManifests(store VarianceManifestStore, query *VarianceManifestQuery) []*VarianceManifest {
	return query.Apply(store.List())
}

// VarianceManifestDesk moves variance manifests through their life cycle and keeps a journal of what it did.
type VarianceManifestDesk struct {
	Store     VarianceManifestStore
	Validator *VarianceManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceManifestDesk) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceManifestDesk) Advance(code string) error {
	itemValue, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance manifest %v not found", code)
	}
	if err := v.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(VarianceManifestStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(itemValue)
	v.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (v *VarianceManifestDesk) Complete(code string, reason string) error {
	itemValue, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance manifest %v not found", code)
	}
	if itemValue.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(VarianceManifestStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(itemValue)
	v.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (v *VarianceManifestDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, itemValue := range v.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceManifestDesk(store VarianceManifestStore, clockValue clock.Clock) *VarianceManifestDesk {
	return &VarianceManifestDesk{
		Store:     store,
		Validator: DefaultVarianceManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func VarianceManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func VarianceManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// VarianceManifestBudgetFit counts how many amounts fit in a budget of 87524.0, in order.
func VarianceManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87524.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeVarianceManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
