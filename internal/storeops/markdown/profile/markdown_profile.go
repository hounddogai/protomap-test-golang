// Package profile holds the markdown profile records of storeops's markdown work, and the rules, stores, and
// calculations around them.
package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownProfileStatus where a markdown profile is in its life cycle.
type MarkdownProfileStatus string

const (
	MarkdownProfileStatusIdle     MarkdownProfileStatus = "idle"
	MarkdownProfileStatusWarming  MarkdownProfileStatus = "warming"
	MarkdownProfileStatusReady    MarkdownProfileStatus = "ready"
	MarkdownProfileStatusDraining MarkdownProfileStatus = "draining"
	MarkdownProfileStatusStopped  MarkdownProfileStatus = "stopped"
)

// MarkdownProfile is a markdown profile. Its code is unique within a tenant.
type MarkdownProfile struct {
	Code      string
	Label     string
	UnitPrice float64
	Locale    string
	Revision  int
	Attempts  int
	OwnerID   string
	Notes     string
	Approved  bool
	TaxCode   string
	Status    MarkdownProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownProfile) IsTerminal() bool {
	switch m.Status {
	case MarkdownProfileStatusStopped:
		return true
	}
	return false
}

func (m *MarkdownProfile) CanMoveTo(next MarkdownProfileStatus) bool {
	switch m.Status {
	case MarkdownProfileStatusIdle:
		return next == MarkdownProfileStatusReady || next == MarkdownProfileStatusStopped
	case MarkdownProfileStatusWarming:
		switch next {
		case MarkdownProfileStatusStopped:
			return true
		}
		return false
	case MarkdownProfileStatusReady:
		switch next {
		case MarkdownProfileStatusDraining, MarkdownProfileStatusStopped:
			return true
		}
		return false
	case MarkdownProfileStatusDraining:
		return next == MarkdownProfileStatusStopped
	}
	return false
}

func (m *MarkdownProfile) MoveTo(next MarkdownProfileStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown profile %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Revision += 1
	return nil
}

func (m *MarkdownProfile) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Label)
}

func (m *MarkdownProfile) ProjectedLoad() float64 {
	return math.Round((float64(m.Revision)+m.UnitPrice)*100) / 100
}

func (m *MarkdownProfile) Copy() *MarkdownProfile {
	return &MarkdownProfile{
		Code:      m.Code,
		Label:     m.Label,
		UnitPrice: m.UnitPrice,
		Locale:    m.Locale,
		Revision:  m.Revision,
		Attempts:  m.Attempts,
		OwnerID:   m.OwnerID,
		Notes:     m.Notes,
		Approved:  m.Approved,
		TaxCode:   m.TaxCode,
		Status:    m.Status,
	}
}

func (m *MarkdownProfile) GroupKey() string {
	return text.Normalize(m.Locale)
}

// NewMarkdownProfile starts a markdown profile in status idle.
func NewMarkdownProfile(code string, label string) *MarkdownProfile {
	return &MarkdownProfile{
		Code:      code,
		Label:     label,
		UnitPrice: 0.0,
		Locale:    "",
		Revision:  0,
		Attempts:  0,
		OwnerID:   "",
		Notes:     "",
		Approved:  false,
		TaxCode:   "",
		Status:    MarkdownProfileStatusIdle,
	}
}

// MarkdownProfileRule is a rule a markdown profile must pass. Check returns its problems, or none.
type MarkdownProfileRule interface {
	Check(item *MarkdownProfile) []string
}

type MarkdownProfileRequiredCodeRule struct {
	Message string
}

var _ MarkdownProfileRule = (*MarkdownProfileRequiredCodeRule)(nil)

func (m *MarkdownProfileRequiredCodeRule) Check(item *MarkdownProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownProfileApprovedGuardRule struct {
	Limit float64
}

var _ MarkdownProfileRule = (*MarkdownProfileApprovedGuardRule)(nil)

func (m *MarkdownProfileApprovedGuardRule) Check(item *MarkdownProfile) []string {
	if item.Approved && item.UnitPrice > m.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while approved", item.UnitPrice, m.Limit)}
	}
	return []string{}
}

type MarkdownProfileCodePrefixRule struct {
	Prefix string
}

var _ MarkdownProfileRule = (*MarkdownProfileCodePrefixRule)(nil)

func (m *MarkdownProfileCodePrefixRule) Check(item *MarkdownProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownProfileRequiredLabelRule struct {
	Message string
}

var _ MarkdownProfileRule = (*MarkdownProfileRequiredLabelRule)(nil)

func (m *MarkdownProfileRequiredLabelRule) Check(item *MarkdownProfile) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownProfileValidator runs every rule of a markdown profile.
type MarkdownProfileValidator struct {
	Rules []MarkdownProfileRule
}

func (m *MarkdownProfileValidator) Validate(item *MarkdownProfile) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownProfileValidator) RequireValid(item *MarkdownProfile) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownProfileValidator) ValidateAll(items []*MarkdownProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownProfileValidator() *MarkdownProfileValidator {
	return &MarkdownProfileValidator{
		Rules: []MarkdownProfileRule{
			&MarkdownProfileRequiredCodeRule{Message: "markdown profile needs this field"},
			&MarkdownProfileApprovedGuardRule{Limit: 3.9},
			&MarkdownProfileCodePrefixRule{Prefix: "ACM"},
			&MarkdownProfileRequiredLabelRule{Message: "markdown profile needs an entry"},
		},
	}
}

// MarkdownProfileStore keeps markdown profiles by code.
type MarkdownProfileStore interface {
	Find(code string) (*MarkdownProfile, bool)
	Save(item *MarkdownProfile)
	Remove(code string) bool
	List() []*MarkdownProfile
}

// MemoryMarkdownProfileStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownProfileStore struct {
	Items map[string]*MarkdownProfile
	Order []string
}

var _ MarkdownProfileStore = (*MemoryMarkdownProfileStore)(nil)

func (m *MemoryMarkdownProfileStore) Find(code string) (*MarkdownProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownProfileStore) Save(item *MarkdownProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownProfileStore) Remove(code string) bool {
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

func (m *MemoryMarkdownProfileStore) List() []*MarkdownProfile {
	out := []*MarkdownProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownProfileStore() MarkdownProfileStore {
	return &MemoryMarkdownProfileStore{Items: map[string]*MarkdownProfile{}, Order: []string{}}
}

// CachedMarkdownProfileStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownProfileStore struct {
	Inner  MarkdownProfileStore
	Cache  *cache.TTLCache[*MarkdownProfile]
	Hits   int
	Misses int
}

var _ MarkdownProfileStore = (*CachedMarkdownProfileStore)(nil)

func (c *CachedMarkdownProfileStore) Find(code string) (*MarkdownProfile, bool) {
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

func (c *CachedMarkdownProfileStore) Save(item *MarkdownProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownProfileStore) List() []*MarkdownProfile {
	return c.Inner.List()
}

func NewCachedMarkdownProfileStore(inner MarkdownProfileStore, ttl int, clockValue clock.Clock) MarkdownProfileStore {
	return &CachedMarkdownProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownProfileQuery selects markdown profiles. Empty fields match all.
type MarkdownProfileQuery struct {
	Locale      string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (m *MarkdownProfileQuery) Matches(item *MarkdownProfile) bool {
	if m.Locale != "" && text.Normalize(item.Locale) != text.Normalize(m.Locale) {
		return false
	}
	if item.Revision < m.MinRevision {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownProfileQuery) Apply(items []*MarkdownProfile) []*MarkdownProfile {
	matched := collections.Filter(items, func(candidate *MarkdownProfile) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownProfiles(store MarkdownProfileStore, query *MarkdownProfileQuery) []*MarkdownProfile {
	return query.Apply(store.List())
}

// MarkdownProfileModifier is one step of the markdown profile calculation.
type MarkdownProfileModifier interface {
	Describe() string
	Adjust(item *MarkdownProfile, value float64) float64
}

type PercentMarkdownProfileAdjuster struct {
	Percent float64
}

var _ MarkdownProfileModifier = (*PercentMarkdownProfileAdjuster)(nil)

func (p *PercentMarkdownProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownProfileAdjuster) Adjust(item *MarkdownProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedMarkdownProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownProfileModifier = (*FlaggedMarkdownProfileAdjuster)(nil)

func (f *FlaggedMarkdownProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownProfileAdjuster) Adjust(item *MarkdownProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MarkdownProfileAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownProfileModifier = (*MarkdownProfileAttemptsOffsetAdjuster)(nil)

func (m *MarkdownProfileAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", m.Weight)
}

func (m *MarkdownProfileAttemptsOffsetAdjuster) Adjust(item *MarkdownProfile, value float64) float64 {
	return value + float64(item.Attempts)*m.Weight
}

type RoundingMarkdownProfileAdjuster struct {
	Step float64
}

var _ MarkdownProfileModifier = (*RoundingMarkdownProfileAdjuster)(nil)

func (r *RoundingMarkdownProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownProfileAdjuster) Adjust(item *MarkdownProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapMarkdownProfileAdjuster struct {
	Cap float64
}

var _ MarkdownProfileModifier = (*CapMarkdownProfileAdjuster)(nil)

func (c *CapMarkdownProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownProfileAdjuster) Adjust(item *MarkdownProfile, value float64) float64 {
	return min(value, c.Cap)
}

// MarkdownProfileEngine runs the markdown profile steps in order and keeps a trace of each.
type MarkdownProfileEngine struct {
	Steps   []MarkdownProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownProfileEngine) Price(item *MarkdownProfile) float64 {
	current := item.ProjectedLoad()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *MarkdownProfileEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownProfileEngine) EvaluateAll(items []*MarkdownProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultMarkdownProfileEngine(flagsValue *flags.Registry) *MarkdownProfileEngine {
	return &MarkdownProfileEngine{
		Steps: []MarkdownProfileModifier{
			&PercentMarkdownProfileAdjuster{Percent: 11.2},
			&FlaggedMarkdownProfileAdjuster{Flags: flagsValue, Flag: "markdown-profile-adaptive", Percent: -9.1},
			&MarkdownProfileAttemptsOffsetAdjuster{Weight: 0.08},
			&RoundingMarkdownProfileAdjuster{Step: 0.05},
			&CapMarkdownProfileAdjuster{Cap: 22345.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 23725.1,
	}
}

// MarkdownProfileService moves markdown profiles through their life cycle and keeps a journal of what it did.
type MarkdownProfileService struct {
	Store     MarkdownProfileStore
	Validator *MarkdownProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownProfileEngine
}

func (m *MarkdownProfileService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownProfileService) Open(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown profile %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownProfileStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (m *MarkdownProfileService) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown profile %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownProfileStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (m *MarkdownProfileService) Evaluate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown profile %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownProfileService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownProfileService(store MarkdownProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownProfileService {
	return &MarkdownProfileService{
		Store:     store,
		Validator: DefaultMarkdownProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownProfileEngine(flagsValue),
	}
}

// ProbeMarkdownProfile runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownProfile() int {
	policy := retry.DefaultPolicy("markdown-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// MarkdownProfileBudgetFit counts how many amounts fit in a budget of 50373.0, in order.
func MarkdownProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50373.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyMarkdownProfile names the band a markdown profile score falls in.
func ClassifyMarkdownProfile(score float64) string {
	if score < 57.6 {
		return "low"
	}
	if score < 85.0 {
		return "ok"
	}
	if score < 99.3 {
		return "medium"
	}
	return "critical"
}
