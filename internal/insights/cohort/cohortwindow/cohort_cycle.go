package cohortwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortCycleStatus where a cohort cycle is in its life cycle.
type CohortCycleStatus string

const (
	CohortCycleStatusPlanned    CohortCycleStatus = "planned"
	CohortCycleStatusScheduled  CohortCycleStatus = "scheduled"
	CohortCycleStatusInProgress CohortCycleStatus = "in_progress"
	CohortCycleStatusCompleted  CohortCycleStatus = "completed"
	CohortCycleStatusCancelled  CohortCycleStatus = "cancelled"
)

// CohortCycle is the record of a cohort cycle and its current status.
type CohortCycle struct {
	Code        string
	Label       string
	ExternalRef string
	Quantity    int
	Segment     string
	WindowDays  int
	StartsAt    int
	Active      bool
	Status      CohortCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortCycle) IsTerminal() bool {
	switch c.Status {
	case CohortCycleStatusCancelled:
		return true
	}
	return false
}

func (c *CohortCycle) CanMoveTo(next CohortCycleStatus) bool {
	switch c.Status {
	case CohortCycleStatusPlanned:
		return next == CohortCycleStatusInProgress || next == CohortCycleStatusCompleted
	case CohortCycleStatusScheduled:
		return next == CohortCycleStatusCompleted || next == CohortCycleStatusCancelled
	case CohortCycleStatusInProgress:
		switch next {
		case CohortCycleStatusCompleted:
			return true
		}
		return false
	case CohortCycleStatusCompleted:
		switch next {
		case CohortCycleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CohortCycle) MoveTo(next CohortCycleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort cycle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CohortCycle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CohortCycle) ProjectedValue() float64 {
	return math.Round((float64(c.WindowDays)-float64(c.Quantity))*100) / 100
}

func (c *CohortCycle) Copy() *CohortCycle {
	return &CohortCycle{
		Code:        c.Code,
		Label:       c.Label,
		ExternalRef: c.ExternalRef,
		Quantity:    c.Quantity,
		Segment:     c.Segment,
		WindowDays:  c.WindowDays,
		StartsAt:    c.StartsAt,
		Active:      c.Active,
		Status:      c.Status,
	}
}

func (c *CohortCycle) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCohortCycle starts a cohort cycle in status planned.
func NewCohortCycle(code string, label string) *CohortCycle {
	return &CohortCycle{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Quantity:    0,
		Segment:     "",
		WindowDays:  0,
		StartsAt:    0,
		Active:      false,
		Status:      CohortCycleStatusPlanned,
	}
}

// CohortCycleRule is a rule a cohort cycle must pass. Check returns its problems, or none.
type CohortCycleRule interface {
	Check(item *CohortCycle) []string
}

type CohortCycleLabelLengthRule struct {
	MaxLength int
}

var _ CohortCycleRule = (*CohortCycleLabelLengthRule)(nil)

func (c *CohortCycleLabelLengthRule) Check(item *CohortCycle) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortCycleCodePrefixRule struct {
	Prefix string
}

var _ CohortCycleRule = (*CohortCycleCodePrefixRule)(nil)

func (c *CohortCycleCodePrefixRule) Check(item *CohortCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortCycleRequiredLabelRule struct {
	Message string
}

var _ CohortCycleRule = (*CohortCycleRequiredLabelRule)(nil)

func (c *CohortCycleRequiredLabelRule) Check(item *CohortCycle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortCycleValidator runs every rule of a cohort cycle.
type CohortCycleValidator struct {
	Rules []CohortCycleRule
}

func (c *CohortCycleValidator) Validate(item *CohortCycle) []string {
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

func (c *CohortCycleValidator) RequireValid(item *CohortCycle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortCycleValidator) ValidateAll(items []*CohortCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortCycleValidator() *CohortCycleValidator {
	return &CohortCycleValidator{
		Rules: []CohortCycleRule{
			&CohortCycleLabelLengthRule{MaxLength: 32},
			&CohortCycleCodePrefixRule{Prefix: "OPS"},
			&CohortCycleRequiredLabelRule{Message: "cohort cycle needs a value"},
		},
	}
}

// CohortCycleStore keeps cohort cycles by code.
type CohortCycleStore interface {
	Find(code string) (*CohortCycle, bool)
	Save(item *CohortCycle)
	Remove(code string) bool
	List() []*CohortCycle
}

// MemoryCohortCycleStore keeps records in memory, in the order they were first saved.
type MemoryCohortCycleStore struct {
	Items map[string]*CohortCycle
	Order []string
}

var _ CohortCycleStore = (*MemoryCohortCycleStore)(nil)

func (m *MemoryCohortCycleStore) Find(code string) (*CohortCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortCycleStore) Save(item *CohortCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortCycleStore) Remove(code string) bool {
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

func (m *MemoryCohortCycleStore) List() []*CohortCycle {
	out := []*CohortCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortCycleStore() CohortCycleStore {
	return &MemoryCohortCycleStore{Items: map[string]*CohortCycle{}, Order: []string{}}
}

// CachedCohortCycleStore serves reads from a short-lived cache in front of another store.
type CachedCohortCycleStore struct {
	Inner  CohortCycleStore
	Cache  *cache.TTLCache[*CohortCycle]
	Hits   int
	Misses int
}

var _ CohortCycleStore = (*CachedCohortCycleStore)(nil)

func (c *CachedCohortCycleStore) Find(code string) (*CohortCycle, bool) {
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

func (c *CachedCohortCycleStore) Save(item *CohortCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortCycleStore) List() []*CohortCycle {
	return c.Inner.List()
}

func NewCachedCohortCycleStore(inner CohortCycleStore, ttl int, clockValue clock.Clock) CohortCycleStore {
	return &CachedCohortCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortCycleQuery selects cohort cycles. Empty fields match all.
type CohortCycleQuery struct {
	Segment     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *CohortCycleQuery) Matches(item *CohortCycle) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortCycleQuery) Apply(items []*CohortCycle) []*CohortCycle {
	matched := collections.Filter(items, func(candidate *CohortCycle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortCycles(store CohortCycleStore, query *CohortCycleQuery) []*CohortCycle {
	return query.Apply(store.List())
}

// CohortCycleFactor is one step of the cohort cycle calculation.
type CohortCycleFactor interface {
	Describe() string
	Adjust(item *CohortCycle, value float64) float64
}

type CapCohortCycleAdjuster struct {
	Cap float64
}

var _ CohortCycleFactor = (*CapCohortCycleAdjuster)(nil)

func (c *CapCohortCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortCycleAdjuster) Adjust(item *CohortCycle, value float64) float64 {
	return min(value, c.Cap)
}

type CohortCycleWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ CohortCycleFactor = (*CohortCycleWindowDaysOffsetAdjuster)(nil)

func (c *CohortCycleWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", c.Weight)
}

func (c *CohortCycleWindowDaysOffsetAdjuster) Adjust(item *CohortCycle, value float64) float64 {
	return value + float64(item.WindowDays)*c.Weight
}

type FlaggedCohortCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortCycleFactor = (*FlaggedCohortCycleAdjuster)(nil)

func (f *FlaggedCohortCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortCycleAdjuster) Adjust(item *CohortCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCohortCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortCycleFactor = (*TieredCohortCycleAdjuster)(nil)

func (tcca *TieredCohortCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcca.Bounds))
}

func (tcca *TieredCohortCycleAdjuster) Adjust(item *CohortCycle, value float64) float64 {
	for index := range len(tcca.Bounds) {
		if value <= tcca.Bounds[index] && index < len(tcca.Rates) {
			return value * tcca.Rates[index]
		}
	}
	return value
}

// CohortCycleEngine runs the cohort cycle steps in order and keeps a trace of each.
type CohortCycleEngine struct {
	Steps   []CohortCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortCycleEngine) Run(item *CohortCycle) float64 {
	current := item.ProjectedValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CohortCycleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortCycleEngine) EvaluateAll(items []*CohortCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCohortCycleEngine(flagsValue *flags.Registry) *CohortCycleEngine {
	return &CohortCycleEngine{
		Steps: []CohortCycleFactor{
			&CapCohortCycleAdjuster{Cap: 13803.0},
			&CohortCycleWindowDaysOffsetAdjuster{Weight: 1.31},
			&FlaggedCohortCycleAdjuster{Flags: flagsValue, Flag: "cohort-cycle-strict", Percent: 0.2},
			&TieredCohortCycleAdjuster{
				Bounds: []float64{3048.0, 3491.0, 8857.0},
				Rates:  []float64{0.94, 1.13, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 95068.4,
	}
}

func MergeCohortCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CohortCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyCohortCycle names the band a cohort cycle score falls in.
func ClassifyCohortCycle(score float64) string {
	if score < 27.5 {
		return "watch"
	}
	if score < 31.7 {
		return "high"
	}
	if score < 77.2 {
		return "medium"
	}
	return "critical"
}

func CohortCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
