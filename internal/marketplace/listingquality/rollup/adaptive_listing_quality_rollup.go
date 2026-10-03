// Package rollup holds the adaptive listing quality rollup records of marketplace's listing quality work, and
// the rules, stores, and calculations around them.
package rollup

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

// AdaptiveListingQualityRollupStatus where a adaptive listing quality rollup is in its life cycle.
type AdaptiveListingQualityRollupStatus string

const (
	AdaptiveListingQualityRollupStatusRequested AdaptiveListingQualityRollupStatus = "requested"
	AdaptiveListingQualityRollupStatusGranted   AdaptiveListingQualityRollupStatus = "granted"
	AdaptiveListingQualityRollupStatusRevoked   AdaptiveListingQualityRollupStatus = "revoked"
	AdaptiveListingQualityRollupStatusExpired   AdaptiveListingQualityRollupStatus = "expired"
)

// AdaptiveListingQualityRollup is the record of a adaptive listing quality rollup and its current status.
type AdaptiveListingQualityRollup struct {
	Code      string
	Name      string
	Checksum  string
	UnitPrice float64
	Budget    float64
	Score     float64
	Approved  bool
	Status    AdaptiveListingQualityRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveListingQualityRollup) IsTerminal() bool {
	switch a.Status {
	case AdaptiveListingQualityRollupStatusExpired:
		return true
	}
	return false
}

func (a *AdaptiveListingQualityRollup) CanMoveTo(next AdaptiveListingQualityRollupStatus) bool {
	switch a.Status {
	case AdaptiveListingQualityRollupStatusRequested:
		switch next {
		case AdaptiveListingQualityRollupStatusRevoked:
			return true
		}
		return false
	case AdaptiveListingQualityRollupStatusGranted:
		return next == AdaptiveListingQualityRollupStatusExpired
	case AdaptiveListingQualityRollupStatusRevoked:
		return next == AdaptiveListingQualityRollupStatusExpired
	}
	return false
}

func (a *AdaptiveListingQualityRollup) MoveTo(next AdaptiveListingQualityRollupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive listing quality rollup %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveListingQualityRollup) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AdaptiveListingQualityRollup) AdjustedVolume() float64 {
	return math.Round((a.UnitPrice+a.Budget)*100) / 100
}

func (a *AdaptiveListingQualityRollup) Copy() *AdaptiveListingQualityRollup {
	return &AdaptiveListingQualityRollup{
		Code:      a.Code,
		Name:      a.Name,
		Checksum:  a.Checksum,
		UnitPrice: a.UnitPrice,
		Budget:    a.Budget,
		Score:     a.Score,
		Approved:  a.Approved,
		Status:    a.Status,
	}
}

func (a *AdaptiveListingQualityRollup) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptiveListingQualityRollup starts a adaptive listing quality rollup in status requested.
func NewAdaptiveListingQualityRollup(code string, name string) *AdaptiveListingQualityRollup {
	return &AdaptiveListingQualityRollup{
		Code:      code,
		Name:      name,
		Checksum:  "",
		UnitPrice: 0.0,
		Budget:    0.0,
		Score:     0.0,
		Approved:  false,
		Status:    AdaptiveListingQualityRollupStatusRequested,
	}
}

// AdaptiveListingQualityRollupRule is a rule a adaptive listing quality rollup must pass. Check returns its
// problems, or none.
type AdaptiveListingQualityRollupRule interface {
	Check(item *AdaptiveListingQualityRollup) []string
}

type AdaptiveListingQualityRollupApprovedGuardRule struct {
	Limit float64
}

var _ AdaptiveListingQualityRollupRule = (*AdaptiveListingQualityRollupApprovedGuardRule)(nil)

func (a *AdaptiveListingQualityRollupApprovedGuardRule) Check(item *AdaptiveListingQualityRollup) []string {
	if item.Approved && item.UnitPrice > a.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while approved", item.UnitPrice, a.Limit)}
	}
	return []string{}
}

type AdaptiveListingQualityRollupRequiredNameRule struct {
	Message string
}

var _ AdaptiveListingQualityRollupRule = (*AdaptiveListingQualityRollupRequiredNameRule)(nil)

func (a *AdaptiveListingQualityRollupRequiredNameRule) Check(item *AdaptiveListingQualityRollup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveListingQualityRollupBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveListingQualityRollupRule = (*AdaptiveListingQualityRollupBudgetRangeRule)(nil)

func (a *AdaptiveListingQualityRollupBudgetRangeRule) Check(item *AdaptiveListingQualityRollup) []string {
	value := item.Budget
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveListingQualityRollupScoreRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveListingQualityRollupRule = (*AdaptiveListingQualityRollupScoreRangeRule)(nil)

func (a *AdaptiveListingQualityRollupScoreRangeRule) Check(item *AdaptiveListingQualityRollup) []string {
	value := item.Score
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveListingQualityRollupChecksumLengthRule struct {
	MaxLength int
}

var _ AdaptiveListingQualityRollupRule = (*AdaptiveListingQualityRollupChecksumLengthRule)(nil)

func (a *AdaptiveListingQualityRollupChecksumLengthRule) Check(item *AdaptiveListingQualityRollup) []string {
	size := len(item.Checksum)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveListingQualityRollupNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveListingQualityRollupRule = (*AdaptiveListingQualityRollupNameLengthRule)(nil)

func (a *AdaptiveListingQualityRollupNameLengthRule) Check(item *AdaptiveListingQualityRollup) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveListingQualityRollupValidator runs every rule of a adaptive listing quality rollup.
type AdaptiveListingQualityRollupValidator struct {
	Rules []AdaptiveListingQualityRollupRule
}

func (a *AdaptiveListingQualityRollupValidator) Validate(item *AdaptiveListingQualityRollup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveListingQualityRollupValidator) RequireValid(item *AdaptiveListingQualityRollup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveListingQualityRollupValidator) ValidateAll(items []*AdaptiveListingQualityRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveListingQualityRollupValidator() *AdaptiveListingQualityRollupValidator {
	return &AdaptiveListingQualityRollupValidator{
		Rules: []AdaptiveListingQualityRollupRule{
			&AdaptiveListingQualityRollupApprovedGuardRule{Limit: 2.9},
			&AdaptiveListingQualityRollupRequiredNameRule{
				Message: "adaptive listing quality rollup needs a value",
			},
			&AdaptiveListingQualityRollupBudgetRangeRule{Min: 0.0, Max: 3518.4},
			&AdaptiveListingQualityRollupScoreRangeRule{Min: 7.9, Max: 1305.0},
			&AdaptiveListingQualityRollupChecksumLengthRule{MaxLength: 3600},
			&AdaptiveListingQualityRollupNameLengthRule{MaxLength: 64},
		},
	}
}

// AdaptiveListingQualityRollupStore keeps adaptive listing quality rollups by code.
type AdaptiveListingQualityRollupStore interface {
	Find(code string) (*AdaptiveListingQualityRollup, bool)
	Save(item *AdaptiveListingQualityRollup)
	Remove(code string) bool
	List() []*AdaptiveListingQualityRollup
}

// MemoryAdaptiveListingQualityRollupStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveListingQualityRollupStore struct {
	Items map[string]*AdaptiveListingQualityRollup
	Order []string
}

var _ AdaptiveListingQualityRollupStore = (*MemoryAdaptiveListingQualityRollupStore)(nil)

func (m *MemoryAdaptiveListingQualityRollupStore) Find(code string) (*AdaptiveListingQualityRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveListingQualityRollupStore) Save(item *AdaptiveListingQualityRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveListingQualityRollupStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveListingQualityRollupStore) List() []*AdaptiveListingQualityRollup {
	out := []*AdaptiveListingQualityRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveListingQualityRollupStore() AdaptiveListingQualityRollupStore {
	return &MemoryAdaptiveListingQualityRollupStore{
		Items: map[string]*AdaptiveListingQualityRollup{},
		Order: []string{},
	}
}

// CachedAdaptiveListingQualityRollupStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveListingQualityRollupStore struct {
	Inner  AdaptiveListingQualityRollupStore
	Cache  *cache.TTLCache[*AdaptiveListingQualityRollup]
	Hits   int
	Misses int
}

var _ AdaptiveListingQualityRollupStore = (*CachedAdaptiveListingQualityRollupStore)(nil)

func (c *CachedAdaptiveListingQualityRollupStore) Find(code string) (*AdaptiveListingQualityRollup, bool) {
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

func (c *CachedAdaptiveListingQualityRollupStore) Save(item *AdaptiveListingQualityRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveListingQualityRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveListingQualityRollupStore) List() []*AdaptiveListingQualityRollup {
	return c.Inner.List()
}

func NewCachedAdaptiveListingQualityRollupStore(inner AdaptiveListingQualityRollupStore, ttl int, clockValue clock.Clock) AdaptiveListingQualityRollupStore {
	return &CachedAdaptiveListingQualityRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveListingQualityRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveListingQualityRollupQuery selects adaptive listing quality rollups. Empty fields match all.
type AdaptiveListingQualityRollupQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (a *AdaptiveListingQualityRollupQuery) Matches(item *AdaptiveListingQualityRollup) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.UnitPrice < a.MinUnitPrice {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveListingQualityRollupQuery) Apply(items []*AdaptiveListingQualityRollup) []*AdaptiveListingQualityRollup {
	matched := collections.Filter(items, func(candidate *AdaptiveListingQualityRollup) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveListingQualityRollups(store AdaptiveListingQualityRollupStore, query *AdaptiveListingQualityRollupQuery) []*AdaptiveListingQualityRollup {
	return query.Apply(store.List())
}

// AdaptiveListingQualityRollupStep is one step of the adaptive listing quality rollup calculation.
type AdaptiveListingQualityRollupStep interface {
	Describe() string
	Adjust(item *AdaptiveListingQualityRollup, value float64) float64
}

type CapAdaptiveListingQualityRollupAdjuster struct {
	Cap float64
}

var _ AdaptiveListingQualityRollupStep = (*CapAdaptiveListingQualityRollupAdjuster)(nil)

func (c *CapAdaptiveListingQualityRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveListingQualityRollupAdjuster) Adjust(item *AdaptiveListingQualityRollup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAdaptiveListingQualityRollupAdjuster struct {
	Step float64
}

var _ AdaptiveListingQualityRollupStep = (*RoundingAdaptiveListingQualityRollupAdjuster)(nil)

func (r *RoundingAdaptiveListingQualityRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveListingQualityRollupAdjuster) Adjust(item *AdaptiveListingQualityRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameAdaptiveListingQualityRollupAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveListingQualityRollupStep = (*NameAdaptiveListingQualityRollupAdjuster)(nil)

func (n *NameAdaptiveListingQualityRollupAdjuster) Describe() string {
	return "by name"
}

func (n *NameAdaptiveListingQualityRollupAdjuster) Adjust(item *AdaptiveListingQualityRollup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AdaptiveListingQualityRollupEngine runs the adaptive listing quality rollup steps in order and keeps a
// trace of each.
type AdaptiveListingQualityRollupEngine struct {
	Steps   []AdaptiveListingQualityRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveListingQualityRollupEngine) Run(item *AdaptiveListingQualityRollup) float64 {
	current := item.AdjustedVolume()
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

func (a *AdaptiveListingQualityRollupEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveListingQualityRollupEngine) EvaluateAll(items []*AdaptiveListingQualityRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptiveListingQualityRollupEngine() *AdaptiveListingQualityRollupEngine {
	return &AdaptiveListingQualityRollupEngine{
		Steps: []AdaptiveListingQualityRollupStep{
			&CapAdaptiveListingQualityRollupAdjuster{Cap: 49327.0},
			&RoundingAdaptiveListingQualityRollupAdjuster{Step: 0.5},
			&NameAdaptiveListingQualityRollupAdjuster{Factors: map[string]float64{"north": 1.2, "east": 1.13}},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 17845.7,
	}
}

// AdaptiveListingQualityRollupCoordinator moves adaptive listing quality rollups through their life cycle and
// keeps a journal of what it did.
type AdaptiveListingQualityRollupCoordinator struct {
	Store     AdaptiveListingQualityRollupStore
	Validator *AdaptiveListingQualityRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveListingQualityRollupEngine
}

func (a *AdaptiveListingQualityRollupCoordinator) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveListingQualityRollupCoordinator) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive listing quality rollup %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveListingQualityRollupStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AdaptiveListingQualityRollupCoordinator) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive listing quality rollup %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveListingQualityRollupStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AdaptiveListingQualityRollupCoordinator) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive listing quality rollup %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveListingQualityRollupCoordinator) Audit(cutoff int) int {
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

func NewAdaptiveListingQualityRollupCoordinator(store AdaptiveListingQualityRollupStore, clockValue clock.Clock) *AdaptiveListingQualityRollupCoordinator {
	return &AdaptiveListingQualityRollupCoordinator{
		Store:     store,
		Validator: DefaultAdaptiveListingQualityRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveListingQualityRollupEngine(),
	}
}

func MergeAdaptiveListingQualityRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAdaptiveListingQualityRollup names the band a adaptive listing quality rollup score falls in.
func ClassifyAdaptiveListingQualityRollup(score float64) string {
	if score < 8.2 {
		return "watch"
	}
	if score < 67.7 {
		return "critical"
	}
	if score < 68.2 {
		return "minimal"
	}
	if score < 71.1 {
		return "high"
	}
	return "ok"
}

func AdaptiveListingQualityRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
