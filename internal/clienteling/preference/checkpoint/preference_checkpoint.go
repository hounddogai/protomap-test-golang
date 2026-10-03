// Package checkpoint holds the preference checkpoint records of clienteling's preference work, and the rules,
// stores, and calculations around them.
package checkpoint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceCheckpointStatus where a preference checkpoint is in its life cycle.
type PreferenceCheckpointStatus string

const (
	PreferenceCheckpointStatusDraft     PreferenceCheckpointStatus = "draft"
	PreferenceCheckpointStatusPending   PreferenceCheckpointStatus = "pending"
	PreferenceCheckpointStatusActive    PreferenceCheckpointStatus = "active"
	PreferenceCheckpointStatusSuspended PreferenceCheckpointStatus = "suspended"
	PreferenceCheckpointStatusClosed    PreferenceCheckpointStatus = "closed"
)

// PreferenceCheckpoint is one preference checkpoint, with what the planners need to act on it.
type PreferenceCheckpoint struct {
	Code       string
	Label      string
	StoreID    string
	Brand      string
	Country    string
	WindowDays int
	VendorID   string
	Status     PreferenceCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceCheckpoint) IsTerminal() bool {
	switch p.Status {
	case PreferenceCheckpointStatusClosed:
		return true
	}
	return false
}

func (p *PreferenceCheckpoint) CanMoveTo(next PreferenceCheckpointStatus) bool {
	switch p.Status {
	case PreferenceCheckpointStatusDraft:
		return next == PreferenceCheckpointStatusClosed
	case PreferenceCheckpointStatusPending:
		return next == PreferenceCheckpointStatusClosed
	case PreferenceCheckpointStatusActive:
		switch next {
		case PreferenceCheckpointStatusClosed:
			return true
		}
		return false
	case PreferenceCheckpointStatusSuspended:
		return next == PreferenceCheckpointStatusClosed
	}
	return false
}

func (p *PreferenceCheckpoint) MoveTo(next PreferenceCheckpointStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference checkpoint %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PreferenceCheckpoint) MeasuredValue() float64 {
	return float64(p.WindowDays)
}

func (p *PreferenceCheckpoint) Copy() *PreferenceCheckpoint {
	return &PreferenceCheckpoint{
		Code:       p.Code,
		Label:      p.Label,
		StoreID:    p.StoreID,
		Brand:      p.Brand,
		Country:    p.Country,
		WindowDays: p.WindowDays,
		VendorID:   p.VendorID,
		Status:     p.Status,
	}
}

func (p *PreferenceCheckpoint) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPreferenceCheckpoint starts a preference checkpoint in status draft.
func NewPreferenceCheckpoint(code string, label string) *PreferenceCheckpoint {
	return &PreferenceCheckpoint{
		Code:       code,
		Label:      label,
		StoreID:    "",
		Brand:      "",
		Country:    "",
		WindowDays: 0,
		VendorID:   "",
		Status:     PreferenceCheckpointStatusDraft,
	}
}

// PreferenceCheckpointRule is a rule a preference checkpoint must pass. Check returns its problems, or none.
type PreferenceCheckpointRule interface {
	Check(item *PreferenceCheckpoint) []string
}

type PreferenceCheckpointStoreIDLengthRule struct {
	MaxLength int
}

var _ PreferenceCheckpointRule = (*PreferenceCheckpointStoreIDLengthRule)(nil)

func (p *PreferenceCheckpointStoreIDLengthRule) Check(item *PreferenceCheckpoint) []string {
	size := len(item.StoreID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceCheckpointCodePrefixRule struct {
	Prefix string
}

var _ PreferenceCheckpointRule = (*PreferenceCheckpointCodePrefixRule)(nil)

func (p *PreferenceCheckpointCodePrefixRule) Check(item *PreferenceCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PreferenceCheckpointLabelLengthRule struct {
	MaxLength int
}

var _ PreferenceCheckpointRule = (*PreferenceCheckpointLabelLengthRule)(nil)

func (p *PreferenceCheckpointLabelLengthRule) Check(item *PreferenceCheckpoint) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceCheckpointWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ PreferenceCheckpointRule = (*PreferenceCheckpointWindowDaysRangeRule)(nil)

func (p *PreferenceCheckpointWindowDaysRangeRule) Check(item *PreferenceCheckpoint) []string {
	value := item.WindowDays
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, p.Max))
	}
	return problems
}

// PreferenceCheckpointValidator runs every rule of a preference checkpoint.
type PreferenceCheckpointValidator struct {
	Rules []PreferenceCheckpointRule
}

func (p *PreferenceCheckpointValidator) Validate(item *PreferenceCheckpoint) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PreferenceCheckpointValidator) RequireValid(item *PreferenceCheckpoint) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceCheckpointValidator) ValidateAll(items []*PreferenceCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceCheckpointValidator() *PreferenceCheckpointValidator {
	return &PreferenceCheckpointValidator{
		Rules: []PreferenceCheckpointRule{
			&PreferenceCheckpointStoreIDLengthRule{MaxLength: 86400},
			&PreferenceCheckpointCodePrefixRule{Prefix: "ACM"},
			&PreferenceCheckpointLabelLengthRule{MaxLength: 3600},
			&PreferenceCheckpointWindowDaysRangeRule{Min: 64, Max: 3600},
		},
	}
}

// PreferenceCheckpointStore keeps preference checkpoints by code.
type PreferenceCheckpointStore interface {
	Find(code string) (*PreferenceCheckpoint, bool)
	Save(item *PreferenceCheckpoint)
	Remove(code string) bool
	List() []*PreferenceCheckpoint
}

// MemoryPreferenceCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceCheckpointStore struct {
	Items map[string]*PreferenceCheckpoint
	Order []string
}

var _ PreferenceCheckpointStore = (*MemoryPreferenceCheckpointStore)(nil)

func (m *MemoryPreferenceCheckpointStore) Find(code string) (*PreferenceCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceCheckpointStore) Save(item *PreferenceCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceCheckpointStore) Remove(code string) bool {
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

func (m *MemoryPreferenceCheckpointStore) List() []*PreferenceCheckpoint {
	out := []*PreferenceCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceCheckpointStore() PreferenceCheckpointStore {
	return &MemoryPreferenceCheckpointStore{Items: map[string]*PreferenceCheckpoint{}, Order: []string{}}
}

// CachedPreferenceCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceCheckpointStore struct {
	Inner  PreferenceCheckpointStore
	Cache  *cache.TTLCache[*PreferenceCheckpoint]
	Hits   int
	Misses int
}

var _ PreferenceCheckpointStore = (*CachedPreferenceCheckpointStore)(nil)

func (c *CachedPreferenceCheckpointStore) Find(code string) (*PreferenceCheckpoint, bool) {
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

func (c *CachedPreferenceCheckpointStore) Save(item *PreferenceCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceCheckpointStore) List() []*PreferenceCheckpoint {
	return c.Inner.List()
}

func NewCachedPreferenceCheckpointStore(inner PreferenceCheckpointStore, ttl int, clockValue clock.Clock) PreferenceCheckpointStore {
	return &CachedPreferenceCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceCheckpointQuery selects preference checkpoints. Empty fields match all.
type PreferenceCheckpointQuery struct {
	Country       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (p *PreferenceCheckpointQuery) Matches(item *PreferenceCheckpoint) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.WindowDays < p.MinWindowDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceCheckpointQuery) Apply(items []*PreferenceCheckpoint) []*PreferenceCheckpoint {
	matched := collections.Filter(items, func(candidate *PreferenceCheckpoint) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceCheckpoints(store PreferenceCheckpointStore, query *PreferenceCheckpointQuery) []*PreferenceCheckpoint {
	return query.Apply(store.List())
}

// PreferenceCheckpointWorkflow moves preference checkpoints through their life cycle and keeps a journal of
// what it did.
type PreferenceCheckpointWorkflow struct {
	Store     PreferenceCheckpointStore
	Validator *PreferenceCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PreferenceCheckpointWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceCheckpointWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference checkpoint %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceCheckpointStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PreferenceCheckpointWorkflow) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceCheckpointStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PreferenceCheckpointWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPreferenceCheckpointWorkflow(store PreferenceCheckpointStore, clockValue clock.Clock) *PreferenceCheckpointWorkflow {
	return &PreferenceCheckpointWorkflow{
		Store:     store,
		Validator: DefaultPreferenceCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PreferenceCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyPreferenceCheckpoint names the band a preference checkpoint score falls in.
func ClassifyPreferenceCheckpoint(score float64) string {
	if score < 4.1 {
		return "watch"
	}
	if score < 30.2 {
		return "medium"
	}
	return "elevated"
}

// ProbePreferenceCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbePreferenceCheckpoint() int {
	policy := retry.DefaultPolicy("preference-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
