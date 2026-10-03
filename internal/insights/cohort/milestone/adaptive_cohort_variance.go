package milestone

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveCohortVarianceStatus where a adaptive cohort variance is in its life cycle.
type AdaptiveCohortVarianceStatus string

const (
	AdaptiveCohortVarianceStatusCreated   AdaptiveCohortVarianceStatus = "created"
	AdaptiveCohortVarianceStatusValidated AdaptiveCohortVarianceStatus = "validated"
	AdaptiveCohortVarianceStatusPublished AdaptiveCohortVarianceStatus = "published"
	AdaptiveCohortVarianceStatusRetired   AdaptiveCohortVarianceStatus = "retired"
)

// AdaptiveCohortVariance is a adaptive cohort variance. Its code is unique within a tenant.
type AdaptiveCohortVariance struct {
	Code        string
	Label       string
	Maximum     float64
	ExternalRef string
	Unit        string
	MarginRate  float64
	Status      AdaptiveCohortVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveCohortVariance) IsTerminal() bool {
	switch a.Status {
	case AdaptiveCohortVarianceStatusRetired:
		return true
	}
	return false
}

func (a *AdaptiveCohortVariance) CanMoveTo(next AdaptiveCohortVarianceStatus) bool {
	switch a.Status {
	case AdaptiveCohortVarianceStatusCreated:
		switch next {
		case AdaptiveCohortVarianceStatusPublished, AdaptiveCohortVarianceStatusRetired:
			return true
		}
		return false
	case AdaptiveCohortVarianceStatusValidated:
		return next == AdaptiveCohortVarianceStatusPublished || next == AdaptiveCohortVarianceStatusRetired
	case AdaptiveCohortVarianceStatusPublished:
		return next == AdaptiveCohortVarianceStatusRetired
	}
	return false
}

func (a *AdaptiveCohortVariance) MoveTo(next AdaptiveCohortVarianceStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive cohort variance %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveCohortVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "adaptive cohort variance", a.Code)
}

func (a *AdaptiveCohortVariance) NetLoad() float64 {
	return math.Round((a.Maximum-a.MarginRate)*100) / 100
}

func (a *AdaptiveCohortVariance) Copy() *AdaptiveCohortVariance {
	return &AdaptiveCohortVariance{
		Code:        a.Code,
		Label:       a.Label,
		Maximum:     a.Maximum,
		ExternalRef: a.ExternalRef,
		Unit:        a.Unit,
		MarginRate:  a.MarginRate,
		Status:      a.Status,
	}
}

func (a *AdaptiveCohortVariance) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAdaptiveCohortVariance starts a adaptive cohort variance in status created.
func NewAdaptiveCohortVariance(code string, label string) *AdaptiveCohortVariance {
	return &AdaptiveCohortVariance{
		Code:        code,
		Label:       label,
		Maximum:     0.0,
		ExternalRef: "",
		Unit:        "",
		MarginRate:  0.0,
		Status:      AdaptiveCohortVarianceStatusCreated,
	}
}

// AdaptiveCohortVarianceRule is a rule a adaptive cohort variance must pass. Check returns its problems, or
// none.
type AdaptiveCohortVarianceRule interface {
	Check(item *AdaptiveCohortVariance) []string
}

type AdaptiveCohortVarianceAllowedLabelRule struct {
	Allowed []string
}

var _ AdaptiveCohortVarianceRule = (*AdaptiveCohortVarianceAllowedLabelRule)(nil)

func (a *AdaptiveCohortVarianceAllowedLabelRule) Check(item *AdaptiveCohortVariance) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type AdaptiveCohortVarianceExternalRefLengthRule struct {
	MaxLength int
}

var _ AdaptiveCohortVarianceRule = (*AdaptiveCohortVarianceExternalRefLengthRule)(nil)

func (a *AdaptiveCohortVarianceExternalRefLengthRule) Check(item *AdaptiveCohortVariance) []string {
	size := len(item.ExternalRef)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveCohortVarianceRequiredUnitRule struct {
	Message string
}

var _ AdaptiveCohortVarianceRule = (*AdaptiveCohortVarianceRequiredUnitRule)(nil)

func (a *AdaptiveCohortVarianceRequiredUnitRule) Check(item *AdaptiveCohortVariance) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveCohortVarianceRequiredExternalRefRule struct {
	Message string
}

var _ AdaptiveCohortVarianceRule = (*AdaptiveCohortVarianceRequiredExternalRefRule)(nil)

func (a *AdaptiveCohortVarianceRequiredExternalRefRule) Check(item *AdaptiveCohortVariance) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveCohortVarianceCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveCohortVarianceRule = (*AdaptiveCohortVarianceCodePrefixRule)(nil)

func (a *AdaptiveCohortVarianceCodePrefixRule) Check(item *AdaptiveCohortVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AdaptiveCohortVarianceValidator runs every rule of a adaptive cohort variance.
type AdaptiveCohortVarianceValidator struct {
	Rules []AdaptiveCohortVarianceRule
}

func (a *AdaptiveCohortVarianceValidator) Validate(item *AdaptiveCohortVariance) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveCohortVarianceValidator) RequireValid(item *AdaptiveCohortVariance) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveCohortVarianceValidator) ValidateAll(items []*AdaptiveCohortVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveCohortVarianceValidator() *AdaptiveCohortVarianceValidator {
	return &AdaptiveCohortVarianceValidator{
		Rules: []AdaptiveCohortVarianceRule{
			&AdaptiveCohortVarianceAllowedLabelRule{Allowed: []string{}},
			&AdaptiveCohortVarianceExternalRefLengthRule{MaxLength: 64},
			&AdaptiveCohortVarianceRequiredUnitRule{Message: "adaptive cohort variance needs this field"},
			&AdaptiveCohortVarianceRequiredExternalRefRule{Message: "adaptive cohort variance needs an entry"},
			&AdaptiveCohortVarianceCodePrefixRule{Prefix: "Q"},
		},
	}
}

// AdaptiveCohortVarianceStore keeps adaptive cohort variances by code.
type AdaptiveCohortVarianceStore interface {
	Find(code string) (*AdaptiveCohortVariance, bool)
	Save(item *AdaptiveCohortVariance)
	Remove(code string) bool
	List() []*AdaptiveCohortVariance
}

// MemoryAdaptiveCohortVarianceStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveCohortVarianceStore struct {
	Items map[string]*AdaptiveCohortVariance
	Order []string
}

var _ AdaptiveCohortVarianceStore = (*MemoryAdaptiveCohortVarianceStore)(nil)

func (m *MemoryAdaptiveCohortVarianceStore) Find(code string) (*AdaptiveCohortVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveCohortVarianceStore) Save(item *AdaptiveCohortVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveCohortVarianceStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveCohortVarianceStore) List() []*AdaptiveCohortVariance {
	out := []*AdaptiveCohortVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveCohortVarianceStore() AdaptiveCohortVarianceStore {
	return &MemoryAdaptiveCohortVarianceStore{Items: map[string]*AdaptiveCohortVariance{}, Order: []string{}}
}

// CachedAdaptiveCohortVarianceStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveCohortVarianceStore struct {
	Inner  AdaptiveCohortVarianceStore
	Cache  *cache.TTLCache[*AdaptiveCohortVariance]
	Hits   int
	Misses int
}

var _ AdaptiveCohortVarianceStore = (*CachedAdaptiveCohortVarianceStore)(nil)

func (c *CachedAdaptiveCohortVarianceStore) Find(code string) (*AdaptiveCohortVariance, bool) {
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

func (c *CachedAdaptiveCohortVarianceStore) Save(item *AdaptiveCohortVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveCohortVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveCohortVarianceStore) List() []*AdaptiveCohortVariance {
	return c.Inner.List()
}

func NewCachedAdaptiveCohortVarianceStore(inner AdaptiveCohortVarianceStore, ttl int, clockValue clock.Clock) AdaptiveCohortVarianceStore {
	return &CachedAdaptiveCohortVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveCohortVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveCohortVarianceQuery selects adaptive cohort variances. Empty fields match all.
type AdaptiveCohortVarianceQuery struct {
	Unit       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (a *AdaptiveCohortVarianceQuery) Matches(item *AdaptiveCohortVariance) bool {
	if a.Unit != "" && text.Normalize(item.Unit) != text.Normalize(a.Unit) {
		return false
	}
	if item.Maximum < a.MinMaximum {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveCohortVarianceQuery) Apply(items []*AdaptiveCohortVariance) []*AdaptiveCohortVariance {
	matched := collections.Filter(items, func(candidate *AdaptiveCohortVariance) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveCohortVariances(store AdaptiveCohortVarianceStore, query *AdaptiveCohortVarianceQuery) []*AdaptiveCohortVariance {
	return query.Apply(store.List())
}

// AdaptiveCohortVarianceDesk moves adaptive cohort variances through their life cycle and keeps a journal of
// what it did.
type AdaptiveCohortVarianceDesk struct {
	Store     AdaptiveCohortVarianceStore
	Validator *AdaptiveCohortVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveCohortVarianceDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveCohortVarianceDesk) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive cohort variance %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveCohortVarianceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (a *AdaptiveCohortVarianceDesk) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive cohort variance %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveCohortVarianceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (a *AdaptiveCohortVarianceDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveCohortVarianceDesk(store AdaptiveCohortVarianceStore, clockValue clock.Clock) *AdaptiveCohortVarianceDesk {
	return &AdaptiveCohortVarianceDesk{
		Store:     store,
		Validator: DefaultAdaptiveCohortVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeAdaptiveCohortVarianceCode puts a adaptive cohort variance code in its canonical ACV- form.
func NormalizeAdaptiveCohortVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ACV-") {
		return clean
	}
	return fmt.Sprintf("ACV-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAdaptiveCohortVariance runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveCohortVariance() int {
	policy := retry.DefaultPolicy("adaptive-cohort-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
