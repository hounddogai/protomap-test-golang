package journalsummary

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

// RollingJournalOverrideStatus where a rolling journal override is in its life cycle.
type RollingJournalOverrideStatus string

const (
	RollingJournalOverrideStatusCreated   RollingJournalOverrideStatus = "created"
	RollingJournalOverrideStatusValidated RollingJournalOverrideStatus = "validated"
	RollingJournalOverrideStatusPublished RollingJournalOverrideStatus = "published"
	RollingJournalOverrideStatusRetired   RollingJournalOverrideStatus = "retired"
)

// RollingJournalOverride is a rolling journal override as the journal team keeps it.
type RollingJournalOverride struct {
	Code     string
	Name     string
	Active   bool
	Priority int
	Archived bool
	Tags     []string
	Locale   string
	Status   RollingJournalOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingJournalOverride) IsTerminal() bool {
	switch r.Status {
	case RollingJournalOverrideStatusRetired:
		return true
	}
	return false
}

func (r *RollingJournalOverride) CanMoveTo(next RollingJournalOverrideStatus) bool {
	switch r.Status {
	case RollingJournalOverrideStatusCreated:
		switch next {
		case RollingJournalOverrideStatusPublished:
			return true
		}
		return false
	case RollingJournalOverrideStatusValidated:
		switch next {
		case RollingJournalOverrideStatusRetired:
			return true
		}
		return false
	case RollingJournalOverrideStatusPublished:
		switch next {
		case RollingJournalOverrideStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RollingJournalOverride) MoveTo(next RollingJournalOverrideStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling journal override %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingJournalOverride) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RollingJournalOverride) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RollingJournalOverride) MeasuredValue() float64 {
	return float64(r.Priority)
}

func (r *RollingJournalOverride) Copy() *RollingJournalOverride {
	return &RollingJournalOverride{
		Code:     r.Code,
		Name:     r.Name,
		Active:   r.Active,
		Priority: r.Priority,
		Archived: r.Archived,
		Tags:     r.Tags,
		Locale:   r.Locale,
		Status:   r.Status,
	}
}

func (r *RollingJournalOverride) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRollingJournalOverride starts a rolling journal override in status created.
func NewRollingJournalOverride(code string, name string) *RollingJournalOverride {
	return &RollingJournalOverride{
		Code:     code,
		Name:     name,
		Active:   false,
		Priority: 0,
		Archived: false,
		Tags:     []string{},
		Locale:   "",
		Status:   RollingJournalOverrideStatusCreated,
	}
}

// RollingJournalOverrideRule is a rule a rolling journal override must pass. Check returns its problems, or
// none.
type RollingJournalOverrideRule interface {
	Check(item *RollingJournalOverride) []string
}

type RollingJournalOverrideRequiredCodeRule struct {
	Message string
}

var _ RollingJournalOverrideRule = (*RollingJournalOverrideRequiredCodeRule)(nil)

func (r *RollingJournalOverrideRequiredCodeRule) Check(item *RollingJournalOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingJournalOverrideAllowedLocaleRule struct {
	Allowed []string
}

var _ RollingJournalOverrideRule = (*RollingJournalOverrideAllowedLocaleRule)(nil)

func (r *RollingJournalOverrideAllowedLocaleRule) Check(item *RollingJournalOverride) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is unknown", item.Locale)}
	}
	return []string{}
}

type RollingJournalOverrideTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ RollingJournalOverrideRule = (*RollingJournalOverrideTagsLimitRule)(nil)

func (r *RollingJournalOverrideTagsLimitRule) Check(item *RollingJournalOverride) []string {
	problems := []string{}
	if len(item.Tags) > r.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), r.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(r.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// RollingJournalOverrideValidator runs every rule of a rolling journal override.
type RollingJournalOverrideValidator struct {
	Rules []RollingJournalOverrideRule
}

func (r *RollingJournalOverrideValidator) Validate(item *RollingJournalOverride) []string {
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

func (r *RollingJournalOverrideValidator) RequireValid(item *RollingJournalOverride) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingJournalOverrideValidator) ValidateAll(items []*RollingJournalOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingJournalOverrideValidator() *RollingJournalOverrideValidator {
	return &RollingJournalOverrideValidator{
		Rules: []RollingJournalOverrideRule{
			&RollingJournalOverrideRequiredCodeRule{Message: "rolling journal override needs a value"},
			&RollingJournalOverrideAllowedLocaleRule{Allowed: []string{}},
			&RollingJournalOverrideTagsLimitRule{MaxCount: 80, Banned: []string{"tiered", "primary"}},
		},
	}
}

// RollingJournalOverrideStore keeps rolling journal overrides by code.
type RollingJournalOverrideStore interface {
	Find(code string) (*RollingJournalOverride, bool)
	Save(item *RollingJournalOverride)
	Remove(code string) bool
	List() []*RollingJournalOverride
}

// MemoryRollingJournalOverrideStore keeps records in memory, in the order they were first saved.
type MemoryRollingJournalOverrideStore struct {
	Items map[string]*RollingJournalOverride
	Order []string
}

var _ RollingJournalOverrideStore = (*MemoryRollingJournalOverrideStore)(nil)

func (m *MemoryRollingJournalOverrideStore) Find(code string) (*RollingJournalOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingJournalOverrideStore) Save(item *RollingJournalOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingJournalOverrideStore) Remove(code string) bool {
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

func (m *MemoryRollingJournalOverrideStore) List() []*RollingJournalOverride {
	out := []*RollingJournalOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingJournalOverrideStore() RollingJournalOverrideStore {
	return &MemoryRollingJournalOverrideStore{Items: map[string]*RollingJournalOverride{}, Order: []string{}}
}

// CachedRollingJournalOverrideStore serves reads from a short-lived cache in front of another store.
type CachedRollingJournalOverrideStore struct {
	Inner  RollingJournalOverrideStore
	Cache  *cache.TTLCache[*RollingJournalOverride]
	Hits   int
	Misses int
}

var _ RollingJournalOverrideStore = (*CachedRollingJournalOverrideStore)(nil)

func (c *CachedRollingJournalOverrideStore) Find(code string) (*RollingJournalOverride, bool) {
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

func (c *CachedRollingJournalOverrideStore) Save(item *RollingJournalOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingJournalOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingJournalOverrideStore) List() []*RollingJournalOverride {
	return c.Inner.List()
}

func NewCachedRollingJournalOverrideStore(inner RollingJournalOverrideStore, ttl int, clockValue clock.Clock) RollingJournalOverrideStore {
	return &CachedRollingJournalOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingJournalOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingJournalOverrideQuery selects rolling journal overrides. Empty fields match all.
type RollingJournalOverrideQuery struct {
	Locale      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (r *RollingJournalOverrideQuery) Matches(item *RollingJournalOverride) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.Priority < r.MinPriority {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingJournalOverrideQuery) Apply(items []*RollingJournalOverride) []*RollingJournalOverride {
	matched := collections.Filter(items, func(candidate *RollingJournalOverride) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingJournalOverrides(store RollingJournalOverrideStore, query *RollingJournalOverrideQuery) []*RollingJournalOverride {
	return query.Apply(store.List())
}

// RollingJournalOverrideFactor is one step of the rolling journal override calculation.
type RollingJournalOverrideFactor interface {
	Describe() string
	Adjust(item *RollingJournalOverride, value float64) float64
}

type CapRollingJournalOverrideAdjuster struct {
	Cap float64
}

var _ RollingJournalOverrideFactor = (*CapRollingJournalOverrideAdjuster)(nil)

func (c *CapRollingJournalOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingJournalOverrideAdjuster) Adjust(item *RollingJournalOverride, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRollingJournalOverrideAdjuster struct {
	Percent float64
}

var _ RollingJournalOverrideFactor = (*PercentRollingJournalOverrideAdjuster)(nil)

func (p *PercentRollingJournalOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingJournalOverrideAdjuster) Adjust(item *RollingJournalOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RollingJournalOverridePriorityOffsetAdjuster struct {
	Weight float64
}

var _ RollingJournalOverrideFactor = (*RollingJournalOverridePriorityOffsetAdjuster)(nil)

func (r *RollingJournalOverridePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", r.Weight)
}

func (r *RollingJournalOverridePriorityOffsetAdjuster) Adjust(item *RollingJournalOverride, value float64) float64 {
	return value + float64(item.Priority)*r.Weight
}

// RollingJournalOverrideEngine runs the rolling journal override steps in order and keeps a trace of each.
type RollingJournalOverrideEngine struct {
	Steps   []RollingJournalOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingJournalOverrideEngine) Evaluate(item *RollingJournalOverride) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingJournalOverrideEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingJournalOverrideEngine) EvaluateAll(items []*RollingJournalOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRollingJournalOverrideEngine() *RollingJournalOverrideEngine {
	return &RollingJournalOverrideEngine{
		Steps: []RollingJournalOverrideFactor{
			&CapRollingJournalOverrideAdjuster{Cap: 14805.0},
			&PercentRollingJournalOverrideAdjuster{Percent: 24.6},
			&RollingJournalOverridePriorityOffsetAdjuster{Weight: 1.52},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 7650.5,
	}
}

// RollingJournalOverrideDesk moves rolling journal overrides through their life cycle and keeps a journal of
// what it did.
type RollingJournalOverrideDesk struct {
	Store     RollingJournalOverrideStore
	Validator *RollingJournalOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingJournalOverrideEngine
}

func (r *RollingJournalOverrideDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingJournalOverrideDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling journal override %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingJournalOverrideStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RollingJournalOverrideDesk) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling journal override %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingJournalOverrideStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RollingJournalOverrideDesk) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling journal override %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingJournalOverrideDesk) ReviewStale(cutoff int) int {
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

func NewRollingJournalOverrideDesk(store RollingJournalOverrideStore, clockValue clock.Clock) *RollingJournalOverrideDesk {
	return &RollingJournalOverrideDesk{
		Store:     store,
		Validator: DefaultRollingJournalOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingJournalOverrideEngine(),
	}
}

func RollingJournalOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func RollingJournalOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
