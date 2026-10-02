package agreement

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingCycleStatus where a facing cycle is in its life cycle.
type FacingCycleStatus string

const (
	FacingCycleStatusNew     FacingCycleStatus = "new"
	FacingCycleStatusQueued  FacingCycleStatus = "queued"
	FacingCycleStatusRunning FacingCycleStatus = "running"
	FacingCycleStatusDone    FacingCycleStatus = "done"
	FacingCycleStatusFailed  FacingCycleStatus = "failed"
)

// FacingCycle is one facing cycle, with what the planners need to act on it.
type FacingCycle struct {
	Code        string
	Name        string
	Description string
	FloorValue  float64
	Archived    bool
	Limit       int
	Segment     string
	Status      FacingCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingCycle) IsTerminal() bool {
	switch f.Status {
	case FacingCycleStatusFailed:
		return true
	}
	return false
}

func (f *FacingCycle) CanMoveTo(next FacingCycleStatus) bool {
	switch f.Status {
	case FacingCycleStatusNew:
		return next == FacingCycleStatusQueued || next == FacingCycleStatusDone
	case FacingCycleStatusQueued:
		switch next {
		case FacingCycleStatusRunning, FacingCycleStatusFailed:
			return true
		}
		return false
	case FacingCycleStatusRunning:
		switch next {
		case FacingCycleStatusDone:
			return true
		}
		return false
	case FacingCycleStatusDone:
		switch next {
		case FacingCycleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *FacingCycle) MoveTo(next FacingCycleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing cycle %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingCycle) Label() string {
	return fmt.Sprintf("%v %v", "facing cycle", f.Code)
}

func (f *FacingCycle) WeightedTotal() float64 {
	return math.Round(float64(f.Limit)*f.FloorValue*100) / 100
}

func (f *FacingCycle) Copy() *FacingCycle {
	return &FacingCycle{
		Code:        f.Code,
		Name:        f.Name,
		Description: f.Description,
		FloorValue:  f.FloorValue,
		Archived:    f.Archived,
		Limit:       f.Limit,
		Segment:     f.Segment,
		Status:      f.Status,
	}
}

func (f *FacingCycle) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFacingCycle starts a facing cycle in status new.
func NewFacingCycle(code string, name string) *FacingCycle {
	return &FacingCycle{
		Code:        code,
		Name:        name,
		Description: "",
		FloorValue:  0.0,
		Archived:    false,
		Limit:       0,
		Segment:     "",
		Status:      FacingCycleStatusNew,
	}
}

// FacingCycleRule is a rule a facing cycle must pass. Check returns its problems, or none.
type FacingCycleRule interface {
	Check(item *FacingCycle) []string
}

type FacingCycleCodePrefixRule struct {
	Prefix string
}

var _ FacingCycleRule = (*FacingCycleCodePrefixRule)(nil)

func (f *FacingCycleCodePrefixRule) Check(item *FacingCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingCycleRequiredDescriptionRule struct {
	Message string
}

var _ FacingCycleRule = (*FacingCycleRequiredDescriptionRule)(nil)

func (f *FacingCycleRequiredDescriptionRule) Check(item *FacingCycle) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingCycleLimitRangeRule struct {
	Min int
	Max int
}

var _ FacingCycleRule = (*FacingCycleLimitRangeRule)(nil)

func (f *FacingCycleLimitRangeRule) Check(item *FacingCycle) []string {
	value := item.Limit
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, f.Max))
	}
	return problems
}

type FacingCycleRequiredSegmentRule struct {
	Message string
}

var _ FacingCycleRule = (*FacingCycleRequiredSegmentRule)(nil)

func (f *FacingCycleRequiredSegmentRule) Check(item *FacingCycle) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingCycleNameLengthRule struct {
	MaxLength int
}

var _ FacingCycleRule = (*FacingCycleNameLengthRule)(nil)

func (f *FacingCycleNameLengthRule) Check(item *FacingCycle) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingCycleCodeLengthRule struct {
	MaxLength int
}

var _ FacingCycleRule = (*FacingCycleCodeLengthRule)(nil)

func (f *FacingCycleCodeLengthRule) Check(item *FacingCycle) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FacingCycleValidator runs every rule of a facing cycle.
type FacingCycleValidator struct {
	Rules []FacingCycleRule
}

func (f *FacingCycleValidator) Validate(item *FacingCycle) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingCycleValidator) RequireValid(item *FacingCycle) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingCycleValidator) ValidateAll(items []*FacingCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingCycleValidator() *FacingCycleValidator {
	return &FacingCycleValidator{
		Rules: []FacingCycleRule{
			&FacingCycleCodePrefixRule{Prefix: "Q"},
			&FacingCycleRequiredDescriptionRule{Message: "facing cycle needs a value"},
			&FacingCycleLimitRangeRule{Min: 255, Max: 1000},
			&FacingCycleRequiredSegmentRule{Message: "facing cycle needs an entry"},
			&FacingCycleNameLengthRule{MaxLength: 64},
			&FacingCycleCodeLengthRule{MaxLength: 80},
		},
	}
}

// FacingCycleStore keeps facing cycles by code.
type FacingCycleStore interface {
	Find(code string) (*FacingCycle, bool)
	Save(item *FacingCycle)
	Remove(code string) bool
	List() []*FacingCycle
}

// MemoryFacingCycleStore keeps records in memory, in the order they were first saved.
type MemoryFacingCycleStore struct {
	Items map[string]*FacingCycle
	Order []string
}

var _ FacingCycleStore = (*MemoryFacingCycleStore)(nil)

func (m *MemoryFacingCycleStore) Find(code string) (*FacingCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingCycleStore) Save(item *FacingCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingCycleStore) Remove(code string) bool {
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

func (m *MemoryFacingCycleStore) List() []*FacingCycle {
	out := []*FacingCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingCycleStore() FacingCycleStore {
	return &MemoryFacingCycleStore{Items: map[string]*FacingCycle{}, Order: []string{}}
}

// CachedFacingCycleStore serves reads from a short-lived cache in front of another store.
type CachedFacingCycleStore struct {
	Inner  FacingCycleStore
	Cache  *cache.TTLCache[*FacingCycle]
	Hits   int
	Misses int
}

var _ FacingCycleStore = (*CachedFacingCycleStore)(nil)

func (c *CachedFacingCycleStore) Find(code string) (*FacingCycle, bool) {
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

func (c *CachedFacingCycleStore) Save(item *FacingCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingCycleStore) List() []*FacingCycle {
	return c.Inner.List()
}

func NewCachedFacingCycleStore(inner FacingCycleStore, ttl int, clockValue clock.Clock) FacingCycleStore {
	return &CachedFacingCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingCycleQuery selects facing cycles. Empty fields match all.
type FacingCycleQuery struct {
	Segment       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (f *FacingCycleQuery) Matches(item *FacingCycle) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.FloorValue < f.MinFloorValue {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingCycleQuery) Apply(items []*FacingCycle) []*FacingCycle {
	matched := collections.Filter(items, func(candidate *FacingCycle) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingCycles(store FacingCycleStore, query *FacingCycleQuery) []*FacingCycle {
	return query.Apply(store.List())
}

// FacingCycleFactor is one step of the facing cycle calculation.
type FacingCycleFactor interface {
	Describe() string
	Adjust(item *FacingCycle, value float64) float64
}

type TieredFacingCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingCycleFactor = (*TieredFacingCycleAdjuster)(nil)

func (tfca *TieredFacingCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfca.Bounds))
}

func (tfca *TieredFacingCycleAdjuster) Adjust(item *FacingCycle, value float64) float64 {
	for index := range len(tfca.Bounds) {
		if value <= tfca.Bounds[index] && index < len(tfca.Rates) {
			return value * tfca.Rates[index]
		}
	}
	return value
}

type PercentFacingCycleAdjuster struct {
	Percent float64
}

var _ FacingCycleFactor = (*PercentFacingCycleAdjuster)(nil)

func (p *PercentFacingCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingCycleAdjuster) Adjust(item *FacingCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFacingCycleAdjuster struct {
	Minimum float64
}

var _ FacingCycleFactor = (*MinimumFacingCycleAdjuster)(nil)

func (m *MinimumFacingCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingCycleAdjuster) Adjust(item *FacingCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// FacingCycleEngine runs the facing cycle steps in order and keeps a trace of each.
type FacingCycleEngine struct {
	Steps   []FacingCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingCycleEngine) Compute(item *FacingCycle) float64 {
	current := item.WeightedTotal()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FacingCycleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingCycleEngine) EvaluateAll(items []*FacingCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFacingCycleEngine() *FacingCycleEngine {
	return &FacingCycleEngine{
		Steps: []FacingCycleFactor{
			&TieredFacingCycleAdjuster{Bounds: []float64{4727.0, 7356.0}, Rates: []float64{0.92, 0.96}},
			&PercentFacingCycleAdjuster{Percent: -10.0},
			&MinimumFacingCycleAdjuster{Minimum: 36.6},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 43642.0,
	}
}

// FacingCycleView how screens and exports show a facing cycle.
type FacingCycleView struct {
	Code         string
	Name         string
	Description  string
	FloorValue   string
	ArchivedText string
	Limit        string
	Segment      string
	StatusLabel  string
}

func ToFacingCycleView(item *FacingCycle) *FacingCycleView {
	return &FacingCycleView{
		Code:         text.Truncate(item.Code, 120),
		Name:         text.Truncate(item.Name, 80),
		Description:  item.Description,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Limit:        strconv.Itoa(item.Limit),
		Segment:      text.Truncate(item.Segment, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingCycleViews(items []*FacingCycle) []*FacingCycleView {
	views := []*FacingCycleView{}
	for _, item := range items {
		views = append(views, ToFacingCycleView(item))
	}
	return views
}

func SumFacingCycleView(view *FacingCycleView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedFloorValue + float64(parsedLimit), nil
}

// FacingCycleDesk moves facing cycles through their life cycle and keeps a journal of what it did.
type FacingCycleDesk struct {
	Store     FacingCycleStore
	Validator *FacingCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingCycleEngine
}

func (f *FacingCycleDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingCycleDesk) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing cycle %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingCycleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FacingCycleDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing cycle %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingCycleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FacingCycleDesk) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing cycle %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingCycleDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingCycleDesk(store FacingCycleStore, clockValue clock.Clock) *FacingCycleDesk {
	return &FacingCycleDesk{
		Store:     store,
		Validator: DefaultFacingCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingCycleEngine(),
	}
}

func FacingCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFacingCycle runs the default retry policy against a probe that succeeds late.
func ProbeFacingCycle() int {
	policy := retry.DefaultPolicy("facing-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
