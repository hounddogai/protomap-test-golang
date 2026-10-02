package rollup

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortManifestStatus where a cohort manifest is in its life cycle.
type CohortManifestStatus string

const (
	CohortManifestStatusPlanned    CohortManifestStatus = "planned"
	CohortManifestStatusScheduled  CohortManifestStatus = "scheduled"
	CohortManifestStatusInProgress CohortManifestStatus = "in_progress"
	CohortManifestStatusCompleted  CohortManifestStatus = "completed"
	CohortManifestStatusCancelled  CohortManifestStatus = "cancelled"
)

// CohortManifest is a cohort manifest as the cohort team keeps it.
type CohortManifest struct {
	Code      string
	Name      string
	GraceDays int
	Score     float64
	Channel   string
	Quantity  int
	Attempts  int
	ExpiresAt int
	Status    CohortManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortManifest) IsTerminal() bool {
	switch c.Status {
	case CohortManifestStatusCancelled:
		return true
	}
	return false
}

func (c *CohortManifest) CanMoveTo(next CohortManifestStatus) bool {
	switch c.Status {
	case CohortManifestStatusPlanned:
		switch next {
		case CohortManifestStatusScheduled:
			return true
		}
		return false
	case CohortManifestStatusScheduled:
		return next == CohortManifestStatusCompleted || next == CohortManifestStatusCancelled
	case CohortManifestStatusInProgress:
		switch next {
		case CohortManifestStatusCompleted, CohortManifestStatusCancelled:
			return true
		}
		return false
	case CohortManifestStatusCompleted:
		return next == CohortManifestStatusCancelled
	}
	return false
}

func (c *CohortManifest) MoveTo(next CohortManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CohortManifest) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CohortManifest) ProjectedLoad() float64 {
	return math.Round(float64(c.Attempts)*float64(c.Quantity)*100) / 100
}

func (c *CohortManifest) Copy() *CohortManifest {
	return &CohortManifest{
		Code:      c.Code,
		Name:      c.Name,
		GraceDays: c.GraceDays,
		Score:     c.Score,
		Channel:   c.Channel,
		Quantity:  c.Quantity,
		Attempts:  c.Attempts,
		ExpiresAt: c.ExpiresAt,
		Status:    c.Status,
	}
}

func (c *CohortManifest) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCohortManifest starts a cohort manifest in status planned.
func NewCohortManifest(code string, name string) *CohortManifest {
	return &CohortManifest{
		Code:      code,
		Name:      name,
		GraceDays: 0,
		Score:     0.0,
		Channel:   "",
		Quantity:  0,
		Attempts:  0,
		ExpiresAt: 0,
		Status:    CohortManifestStatusPlanned,
	}
}

// CohortManifestRule is a rule a cohort manifest must pass. Check returns its problems, or none.
type CohortManifestRule interface {
	Check(item *CohortManifest) []string
}

type CohortManifestGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ CohortManifestRule = (*CohortManifestGraceDaysRangeRule)(nil)

func (c *CohortManifestGraceDaysRangeRule) Check(item *CohortManifest) []string {
	value := item.GraceDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, c.Max))
	}
	return problems
}

type CohortManifestCodePrefixRule struct {
	Prefix string
}

var _ CohortManifestRule = (*CohortManifestCodePrefixRule)(nil)

func (c *CohortManifestCodePrefixRule) Check(item *CohortManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortManifestAllowedNameRule struct {
	Allowed []string
}

var _ CohortManifestRule = (*CohortManifestAllowedNameRule)(nil)

func (c *CohortManifestAllowedNameRule) Check(item *CohortManifest) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

type CohortManifestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CohortManifestRule = (*CohortManifestAttemptsRangeRule)(nil)

func (c *CohortManifestAttemptsRangeRule) Check(item *CohortManifest) []string {
	value := item.Attempts
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortManifestNameLengthRule struct {
	MaxLength int
}

var _ CohortManifestRule = (*CohortManifestNameLengthRule)(nil)

func (c *CohortManifestNameLengthRule) Check(item *CohortManifest) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortManifestRequiredChannelRule struct {
	Message string
}

var _ CohortManifestRule = (*CohortManifestRequiredChannelRule)(nil)

func (c *CohortManifestRequiredChannelRule) Check(item *CohortManifest) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortManifestValidator runs every rule of a cohort manifest.
type CohortManifestValidator struct {
	Rules []CohortManifestRule
}

func (c *CohortManifestValidator) Validate(item *CohortManifest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CohortManifestValidator) RequireValid(item *CohortManifest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortManifestValidator) ValidateAll(items []*CohortManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortManifestValidator() *CohortManifestValidator {
	return &CohortManifestValidator{
		Rules: []CohortManifestRule{
			&CohortManifestGraceDaysRangeRule{Min: 1000, Max: 86400},
			&CohortManifestCodePrefixRule{Prefix: "ACM"},
			&CohortManifestAllowedNameRule{Allowed: []string{"primary"}},
			&CohortManifestAttemptsRangeRule{Min: 16, Max: 32},
			&CohortManifestNameLengthRule{MaxLength: 120},
			&CohortManifestRequiredChannelRule{Message: "cohort manifest needs this field"},
		},
	}
}

// CohortManifestStore keeps cohort manifests by code.
type CohortManifestStore interface {
	Find(code string) (*CohortManifest, bool)
	Save(item *CohortManifest)
	Remove(code string) bool
	List() []*CohortManifest
}

// MemoryCohortManifestStore keeps records in memory, in the order they were first saved.
type MemoryCohortManifestStore struct {
	Items map[string]*CohortManifest
	Order []string
}

var _ CohortManifestStore = (*MemoryCohortManifestStore)(nil)

func (m *MemoryCohortManifestStore) Find(code string) (*CohortManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortManifestStore) Save(item *CohortManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortManifestStore) Remove(code string) bool {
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

func (m *MemoryCohortManifestStore) List() []*CohortManifest {
	out := []*CohortManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortManifestStore() CohortManifestStore {
	return &MemoryCohortManifestStore{Items: map[string]*CohortManifest{}, Order: []string{}}
}

// CachedCohortManifestStore serves reads from a short-lived cache in front of another store.
type CachedCohortManifestStore struct {
	Inner  CohortManifestStore
	Cache  *cache.TTLCache[*CohortManifest]
	Hits   int
	Misses int
}

var _ CohortManifestStore = (*CachedCohortManifestStore)(nil)

func (c *CachedCohortManifestStore) Find(code string) (*CohortManifest, bool) {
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

func (c *CachedCohortManifestStore) Save(item *CohortManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortManifestStore) List() []*CohortManifest {
	return c.Inner.List()
}

func NewCachedCohortManifestStore(inner CohortManifestStore, ttl int, clockValue clock.Clock) CohortManifestStore {
	return &CachedCohortManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortManifest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortManifestQuery selects cohort manifests. Empty fields match all.
type CohortManifestQuery struct {
	Channel      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *CohortManifestQuery) Matches(item *CohortManifest) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortManifestQuery) Apply(items []*CohortManifest) []*CohortManifest {
	matched := collections.Filter(items, func(candidate *CohortManifest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortManifests(store CohortManifestStore, query *CohortManifestQuery) []*CohortManifest {
	return query.Apply(store.List())
}

// CohortManifestAdjuster is one step of the cohort manifest calculation.
type CohortManifestAdjuster interface {
	Describe() string
	Adjust(item *CohortManifest, value float64) float64
}

type TieredCohortManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortManifestAdjuster = (*TieredCohortManifestAdjuster)(nil)

func (tcma *TieredCohortManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredCohortManifestAdjuster) Adjust(item *CohortManifest, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

type FlaggedCohortManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortManifestAdjuster = (*FlaggedCohortManifestAdjuster)(nil)

func (f *FlaggedCohortManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortManifestAdjuster) Adjust(item *CohortManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCohortManifestAdjuster struct {
	Step float64
}

var _ CohortManifestAdjuster = (*RoundingCohortManifestAdjuster)(nil)

func (r *RoundingCohortManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortManifestAdjuster) Adjust(item *CohortManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CohortManifestEngine runs the cohort manifest steps in order and keeps a trace of each.
type CohortManifestEngine struct {
	Steps   []CohortManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortManifestEngine) Run(item *CohortManifest) float64 {
	current := item.ProjectedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortManifestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortManifestEngine) EvaluateAll(items []*CohortManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCohortManifestEngine(flagsValue *flags.Registry) *CohortManifestEngine {
	return &CohortManifestEngine{
		Steps: []CohortManifestAdjuster{
			&TieredCohortManifestAdjuster{
				Bounds: []float64{2147.0, 3352.0, 4333.0, 7010.0},
				Rates:  []float64{0.92, 0.96, 0.99, 0.88},
			},
			&FlaggedCohortManifestAdjuster{Flags: flagsValue, Flag: "cohort-manifest-regional", Percent: 4.5},
			&RoundingCohortManifestAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 41894.8,
	}
}

// CohortManifestWorkflow moves cohort manifests through their life cycle and keeps a journal of what it did.
type CohortManifestWorkflow struct {
	Store     CohortManifestStore
	Validator *CohortManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortManifestEngine
}

func (c *CohortManifestWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortManifestWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort manifest %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortManifestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CohortManifestWorkflow) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort manifest %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortManifestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CohortManifestWorkflow) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort manifest %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortManifestWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCohortManifestWorkflow(store CohortManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortManifestWorkflow {
	return &CohortManifestWorkflow{
		Store:     store,
		Validator: DefaultCohortManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortManifestEngine(flagsValue),
	}
}

// NormalizeCohortManifestCode puts a cohort manifest code in its canonical CM- form.
func NormalizeCohortManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CohortManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func CohortManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeCohortManifest runs the default retry policy against a probe that succeeds late.
func ProbeCohortManifest() int {
	policy := retry.DefaultPolicy("cohort-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
