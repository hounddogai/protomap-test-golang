package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferencePolicyRule is a rule a preference policy must pass. Check returns its problems, or none.
type PreferencePolicyRule interface {
	Check(item *PreferencePolicy) []string
}

type PreferencePolicyRequiredLabelRule struct {
	Message string
}

var _ PreferencePolicyRule = (*PreferencePolicyRequiredLabelRule)(nil)

func (p *PreferencePolicyRequiredLabelRule) Check(item *PreferencePolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferencePolicyLabelLengthRule struct {
	MaxLength int
}

var _ PreferencePolicyRule = (*PreferencePolicyLabelLengthRule)(nil)

func (p *PreferencePolicyLabelLengthRule) Check(item *PreferencePolicy) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferencePolicyRequiredUnitRule struct {
	Message string
}

var _ PreferencePolicyRule = (*PreferencePolicyRequiredUnitRule)(nil)

func (p *PreferencePolicyRequiredUnitRule) Check(item *PreferencePolicy) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PreferencePolicyValidator runs every rule of a preference policy.
type PreferencePolicyValidator struct {
	Rules []PreferencePolicyRule
}

func (p *PreferencePolicyValidator) Validate(item *PreferencePolicy) []string {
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

func (p *PreferencePolicyValidator) RequireValid(item *PreferencePolicy) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferencePolicyValidator) ValidateAll(items []*PreferencePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferencePolicyValidator() *PreferencePolicyValidator {
	return &PreferencePolicyValidator{
		Rules: []PreferencePolicyRule{
			&PreferencePolicyRequiredLabelRule{Message: "preference policy needs a value"},
			&PreferencePolicyLabelLengthRule{MaxLength: 16},
			&PreferencePolicyRequiredUnitRule{Message: "preference policy needs this field"},
		},
	}
}

// PreferencePolicyStore keeps preference policies by code.
type PreferencePolicyStore interface {
	Find(code string) (*PreferencePolicy, bool)
	Save(item *PreferencePolicy)
	Remove(code string) bool
	List() []*PreferencePolicy
}

// MemoryPreferencePolicyStore keeps records in memory, in the order they were first saved.
type MemoryPreferencePolicyStore struct {
	Items map[string]*PreferencePolicy
	Order []string
}

var _ PreferencePolicyStore = (*MemoryPreferencePolicyStore)(nil)

func (m *MemoryPreferencePolicyStore) Find(code string) (*PreferencePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferencePolicyStore) Save(item *PreferencePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferencePolicyStore) Remove(code string) bool {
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

func (m *MemoryPreferencePolicyStore) List() []*PreferencePolicy {
	out := []*PreferencePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferencePolicyStore() PreferencePolicyStore {
	return &MemoryPreferencePolicyStore{Items: map[string]*PreferencePolicy{}, Order: []string{}}
}

// CachedPreferencePolicyStore serves reads from a short-lived cache in front of another store.
type CachedPreferencePolicyStore struct {
	Inner  PreferencePolicyStore
	Cache  *cache.TTLCache[*PreferencePolicy]
	Hits   int
	Misses int
}

var _ PreferencePolicyStore = (*CachedPreferencePolicyStore)(nil)

func (c *CachedPreferencePolicyStore) Find(code string) (*PreferencePolicy, bool) {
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

func (c *CachedPreferencePolicyStore) Save(item *PreferencePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferencePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferencePolicyStore) List() []*PreferencePolicy {
	return c.Inner.List()
}

func NewCachedPreferencePolicyStore(inner PreferencePolicyStore, ttl int, clockValue clock.Clock) PreferencePolicyStore {
	return &CachedPreferencePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferencePolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferencePolicyQuery selects preference policies. Empty fields match all.
type PreferencePolicyQuery struct {
	Unit       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (p *PreferencePolicyQuery) Matches(item *PreferencePolicy) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.Version < p.MinVersion {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferencePolicyQuery) Apply(items []*PreferencePolicy) []*PreferencePolicy {
	matched := collections.Filter(items, func(candidate *PreferencePolicy) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferencePolicies(store PreferencePolicyStore, query *PreferencePolicyQuery) []*PreferencePolicy {
	return query.Apply(store.List())
}

// PreferencePolicyAdjuster is one step of the preference policy calculation.
type PreferencePolicyAdjuster interface {
	Describe() string
	Adjust(item *PreferencePolicy, value float64) float64
}

type FlaggedPreferencePolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferencePolicyAdjuster = (*FlaggedPreferencePolicyAdjuster)(nil)

func (f *FlaggedPreferencePolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferencePolicyAdjuster) Adjust(item *PreferencePolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPreferencePolicyAdjuster struct {
	Cap float64
}

var _ PreferencePolicyAdjuster = (*CapPreferencePolicyAdjuster)(nil)

func (c *CapPreferencePolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferencePolicyAdjuster) Adjust(item *PreferencePolicy, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPreferencePolicyAdjuster struct {
	Minimum float64
}

var _ PreferencePolicyAdjuster = (*MinimumPreferencePolicyAdjuster)(nil)

func (m *MinimumPreferencePolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPreferencePolicyAdjuster) Adjust(item *PreferencePolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PreferencePolicyEngine runs the preference policy steps in order and keeps a trace of each.
type PreferencePolicyEngine struct {
	Steps   []PreferencePolicyAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferencePolicyEngine) Compute(item *PreferencePolicy) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PreferencePolicyEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferencePolicyEngine) EvaluateAll(items []*PreferencePolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPreferencePolicyEngine(flagsValue *flags.Registry) *PreferencePolicyEngine {
	return &PreferencePolicyEngine{
		Steps: []PreferencePolicyAdjuster{
			&FlaggedPreferencePolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-policy-scheduled",
				Percent: -3.2,
			},
			&CapPreferencePolicyAdjuster{Cap: 15054.0},
			&MinimumPreferencePolicyAdjuster{Minimum: 36.1},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 11352.5,
	}
}

// PreferencePolicyView how screens and exports show a preference policy.
type PreferencePolicyView struct {
	CodeText    string
	Label       string
	Version     string
	StoreID     string
	Visible     string
	UnitText    string
	Source      string
	TitleText   string
	StatusLabel string
}

func ToPreferencePolicyView(item *PreferencePolicy) *PreferencePolicyView {
	return &PreferencePolicyView{
		CodeText:    item.Code,
		Label:       item.Label,
		Version:     strconv.Itoa(item.Version),
		StoreID:     text.Truncate(item.StoreID, 80),
		Visible:     fmt.Sprintf("%v", item.Visible),
		UnitText:    item.Unit,
		Source:      text.Truncate(item.Source, 120),
		TitleText:   item.Title,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPreferencePolicyViews(items []*PreferencePolicy) []*PreferencePolicyView {
	views := []*PreferencePolicyView{}
	for _, item := range items {
		views = append(views, ToPreferencePolicyView(item))
	}
	return views
}

func SumPreferencePolicyView(view *PreferencePolicyView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedVersion), nil
}

// PreferencePolicyDesk moves preference policies through their life cycle and keeps a journal of what it did.
type PreferencePolicyDesk struct {
	Store     PreferencePolicyStore
	Validator *PreferencePolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PreferencePolicyEngine
}

func (p *PreferencePolicyDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferencePolicyDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference policy %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferencePolicyStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PreferencePolicyDesk) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference policy %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferencePolicyStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PreferencePolicyDesk) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("preference policy %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PreferencePolicyDesk) Sweep(cutoff int) int {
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

func NewPreferencePolicyDesk(store PreferencePolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *PreferencePolicyDesk {
	return &PreferencePolicyDesk{
		Store:     store,
		Validator: DefaultPreferencePolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPreferencePolicyEngine(flagsValue),
	}
}

func PreferencePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func PreferencePolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.61
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PreferencePolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
