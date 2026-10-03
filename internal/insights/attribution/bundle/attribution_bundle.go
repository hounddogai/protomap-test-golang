// Package bundle holds the attribution bundle records of insights's attribution work, and the rules, stores,
// and calculations around them.
package bundle

import (
	"fmt"
	"math"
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

// AttributionBundleStatus where a attribution bundle is in its life cycle.
type AttributionBundleStatus string

const (
	AttributionBundleStatusCreated   AttributionBundleStatus = "created"
	AttributionBundleStatusValidated AttributionBundleStatus = "validated"
	AttributionBundleStatusPublished AttributionBundleStatus = "published"
	AttributionBundleStatusRetired   AttributionBundleStatus = "retired"
)

// AttributionBundle is one attribution bundle, with what the planners need to act on it.
type AttributionBundle struct {
	Code        string
	Title       string
	Priority    int
	Timezone    string
	Country     string
	ExpiresAt   int
	Description string
	Status      AttributionBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionBundle) IsTerminal() bool {
	switch a.Status {
	case AttributionBundleStatusRetired:
		return true
	}
	return false
}

func (a *AttributionBundle) CanMoveTo(next AttributionBundleStatus) bool {
	switch a.Status {
	case AttributionBundleStatusCreated:
		return next == AttributionBundleStatusValidated
	case AttributionBundleStatusValidated:
		return next == AttributionBundleStatusPublished || next == AttributionBundleStatusRetired
	case AttributionBundleStatusPublished:
		return next == AttributionBundleStatusRetired
	}
	return false
}

func (a *AttributionBundle) MoveTo(next AttributionBundleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution bundle %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AttributionBundle) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AttributionBundle) WeightedVolume() float64 {
	return math.Round((float64(a.ExpiresAt)+float64(a.Priority))*100) / 100
}

func (a *AttributionBundle) Copy() *AttributionBundle {
	return &AttributionBundle{
		Code:        a.Code,
		Title:       a.Title,
		Priority:    a.Priority,
		Timezone:    a.Timezone,
		Country:     a.Country,
		ExpiresAt:   a.ExpiresAt,
		Description: a.Description,
		Status:      a.Status,
	}
}

func (a *AttributionBundle) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAttributionBundle starts a attribution bundle in status created.
func NewAttributionBundle(code string, title string) *AttributionBundle {
	return &AttributionBundle{
		Code:        code,
		Title:       title,
		Priority:    0,
		Timezone:    "",
		Country:     "",
		ExpiresAt:   0,
		Description: "",
		Status:      AttributionBundleStatusCreated,
	}
}

// AttributionBundleRule is a rule a attribution bundle must pass. Check returns its problems, or none.
type AttributionBundleRule interface {
	Check(item *AttributionBundle) []string
}

type AttributionBundleExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ AttributionBundleRule = (*AttributionBundleExpiresAtRangeRule)(nil)

func (a *AttributionBundleExpiresAtRangeRule) Check(item *AttributionBundle) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionBundleRequiredCountryRule struct {
	Message string
}

var _ AttributionBundleRule = (*AttributionBundleRequiredCountryRule)(nil)

func (a *AttributionBundleRequiredCountryRule) Check(item *AttributionBundle) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionBundleRequiredTitleRule struct {
	Message string
}

var _ AttributionBundleRule = (*AttributionBundleRequiredTitleRule)(nil)

func (a *AttributionBundleRequiredTitleRule) Check(item *AttributionBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionBundleTitleLengthRule struct {
	MaxLength int
}

var _ AttributionBundleRule = (*AttributionBundleTitleLengthRule)(nil)

func (a *AttributionBundleTitleLengthRule) Check(item *AttributionBundle) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionBundleCodePrefixRule struct {
	Prefix string
}

var _ AttributionBundleRule = (*AttributionBundleCodePrefixRule)(nil)

func (a *AttributionBundleCodePrefixRule) Check(item *AttributionBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AttributionBundleValidator runs every rule of a attribution bundle.
type AttributionBundleValidator struct {
	Rules []AttributionBundleRule
}

func (a *AttributionBundleValidator) Validate(item *AttributionBundle) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionBundleValidator) RequireValid(item *AttributionBundle) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionBundleValidator) ValidateAll(items []*AttributionBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionBundleValidator() *AttributionBundleValidator {
	return &AttributionBundleValidator{
		Rules: []AttributionBundleRule{
			&AttributionBundleExpiresAtRangeRule{Min: 120, Max: 120},
			&AttributionBundleRequiredCountryRule{Message: "attribution bundle needs this field"},
			&AttributionBundleRequiredTitleRule{Message: "attribution bundle needs a value"},
			&AttributionBundleTitleLengthRule{MaxLength: 3600},
			&AttributionBundleCodePrefixRule{Prefix: "Q"},
		},
	}
}

// AttributionBundleStore keeps attribution bundles by code.
type AttributionBundleStore interface {
	Find(code string) (*AttributionBundle, bool)
	Save(item *AttributionBundle)
	Remove(code string) bool
	List() []*AttributionBundle
}

// MemoryAttributionBundleStore keeps records in memory, in the order they were first saved.
type MemoryAttributionBundleStore struct {
	Items map[string]*AttributionBundle
	Order []string
}

var _ AttributionBundleStore = (*MemoryAttributionBundleStore)(nil)

func (m *MemoryAttributionBundleStore) Find(code string) (*AttributionBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionBundleStore) Save(item *AttributionBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionBundleStore) Remove(code string) bool {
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

func (m *MemoryAttributionBundleStore) List() []*AttributionBundle {
	out := []*AttributionBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionBundleStore() AttributionBundleStore {
	return &MemoryAttributionBundleStore{Items: map[string]*AttributionBundle{}, Order: []string{}}
}

// CachedAttributionBundleStore serves reads from a short-lived cache in front of another store.
type CachedAttributionBundleStore struct {
	Inner  AttributionBundleStore
	Cache  *cache.TTLCache[*AttributionBundle]
	Hits   int
	Misses int
}

var _ AttributionBundleStore = (*CachedAttributionBundleStore)(nil)

func (c *CachedAttributionBundleStore) Find(code string) (*AttributionBundle, bool) {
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

func (c *CachedAttributionBundleStore) Save(item *AttributionBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionBundleStore) List() []*AttributionBundle {
	return c.Inner.List()
}

func NewCachedAttributionBundleStore(inner AttributionBundleStore, ttl int, clockValue clock.Clock) AttributionBundleStore {
	return &CachedAttributionBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionBundleQuery selects attribution bundles. Empty fields match all.
type AttributionBundleQuery struct {
	Country      string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (a *AttributionBundleQuery) Matches(item *AttributionBundle) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.ExpiresAt < a.MinExpiresAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionBundleQuery) Apply(items []*AttributionBundle) []*AttributionBundle {
	matched := collections.Filter(items, func(candidate *AttributionBundle) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionBundles(store AttributionBundleStore, query *AttributionBundleQuery) []*AttributionBundle {
	return query.Apply(store.List())
}

// AttributionBundleStep is one step of the attribution bundle calculation.
type AttributionBundleStep interface {
	Describe() string
	Adjust(item *AttributionBundle, value float64) float64
}

type PercentAttributionBundleAdjuster struct {
	Percent float64
}

var _ AttributionBundleStep = (*PercentAttributionBundleAdjuster)(nil)

func (p *PercentAttributionBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionBundleAdjuster) Adjust(item *AttributionBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumAttributionBundleAdjuster struct {
	Minimum float64
}

var _ AttributionBundleStep = (*MinimumAttributionBundleAdjuster)(nil)

func (m *MinimumAttributionBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionBundleAdjuster) Adjust(item *AttributionBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingAttributionBundleAdjuster struct {
	Step float64
}

var _ AttributionBundleStep = (*RoundingAttributionBundleAdjuster)(nil)

func (r *RoundingAttributionBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionBundleAdjuster) Adjust(item *AttributionBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AttributionBundleEngine runs the attribution bundle steps in order and keeps a trace of each.
type AttributionBundleEngine struct {
	Steps   []AttributionBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionBundleEngine) Run(item *AttributionBundle) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionBundleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionBundleEngine) EvaluateAll(items []*AttributionBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAttributionBundleEngine() *AttributionBundleEngine {
	return &AttributionBundleEngine{
		Steps: []AttributionBundleStep{
			&PercentAttributionBundleAdjuster{Percent: -19.0},
			&MinimumAttributionBundleAdjuster{Minimum: 40.1},
			&RoundingAttributionBundleAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 30272.8,
	}
}

// NormalizeAttributionBundleCode puts a attribution bundle code in its canonical AB- form.
func NormalizeAttributionBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AB-") {
		return clean
	}
	return fmt.Sprintf("AB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAttributionBundle runs the default retry policy against a probe that succeeds late.
func ProbeAttributionBundle() int {
	policy := retry.DefaultPolicy("attribution-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
