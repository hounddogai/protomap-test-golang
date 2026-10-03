package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceWindowStatus where a preference window is in its life cycle.
type PreferenceWindowStatus string

const (
	PreferenceWindowStatusNew     PreferenceWindowStatus = "new"
	PreferenceWindowStatusQueued  PreferenceWindowStatus = "queued"
	PreferenceWindowStatusRunning PreferenceWindowStatus = "running"
	PreferenceWindowStatusDone    PreferenceWindowStatus = "done"
	PreferenceWindowStatusFailed  PreferenceWindowStatus = "failed"
)

// PreferenceWindow is a preference window as the preference team keeps it.
type PreferenceWindow struct {
	Code     string
	Name     string
	Revision int
	Timezone string
	Active   bool
	Summary  string
	Status   PreferenceWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceWindow) IsTerminal() bool {
	switch p.Status {
	case PreferenceWindowStatusFailed:
		return true
	}
	return false
}

func (p *PreferenceWindow) CanMoveTo(next PreferenceWindowStatus) bool {
	switch p.Status {
	case PreferenceWindowStatusNew:
		return next == PreferenceWindowStatusQueued || next == PreferenceWindowStatusDone
	case PreferenceWindowStatusQueued:
		switch next {
		case PreferenceWindowStatusDone:
			return true
		}
		return false
	case PreferenceWindowStatusRunning:
		switch next {
		case PreferenceWindowStatusDone:
			return true
		}
		return false
	case PreferenceWindowStatusDone:
		return next == PreferenceWindowStatusFailed
	}
	return false
}

func (p *PreferenceWindow) MoveTo(next PreferenceWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PreferenceWindow) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PreferenceWindow) MeasuredValue() float64 {
	return float64(p.Revision)
}

func (p *PreferenceWindow) Copy() *PreferenceWindow {
	return &PreferenceWindow{
		Code:     p.Code,
		Name:     p.Name,
		Revision: p.Revision,
		Timezone: p.Timezone,
		Active:   p.Active,
		Summary:  p.Summary,
		Status:   p.Status,
	}
}

func (p *PreferenceWindow) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPreferenceWindow starts a preference window in status new.
func NewPreferenceWindow(code string, name string) *PreferenceWindow {
	return &PreferenceWindow{
		Code:     code,
		Name:     name,
		Revision: 0,
		Timezone: "",
		Active:   false,
		Summary:  "",
		Status:   PreferenceWindowStatusNew,
	}
}

// PreferenceWindowRule is a rule a preference window must pass. Check returns its problems, or none.
type PreferenceWindowRule interface {
	Check(item *PreferenceWindow) []string
}

type PreferenceWindowRequiredCodeRule struct {
	Message string
}

var _ PreferenceWindowRule = (*PreferenceWindowRequiredCodeRule)(nil)

func (p *PreferenceWindowRequiredCodeRule) Check(item *PreferenceWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceWindowCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceWindowRule = (*PreferenceWindowCodeLengthRule)(nil)

func (p *PreferenceWindowCodeLengthRule) Check(item *PreferenceWindow) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceWindowRevisionRangeRule struct {
	Min int
	Max int
}

var _ PreferenceWindowRule = (*PreferenceWindowRevisionRangeRule)(nil)

func (p *PreferenceWindowRevisionRangeRule) Check(item *PreferenceWindow) []string {
	value := item.Revision
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, p.Max))
	}
	return problems
}

// PreferenceWindowValidator runs every rule of a preference window.
type PreferenceWindowValidator struct {
	Rules []PreferenceWindowRule
}

func (p *PreferenceWindowValidator) Validate(item *PreferenceWindow) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceWindowValidator) RequireValid(item *PreferenceWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceWindowValidator) ValidateAll(items []*PreferenceWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceWindowValidator() *PreferenceWindowValidator {
	return &PreferenceWindowValidator{
		Rules: []PreferenceWindowRule{
			&PreferenceWindowRequiredCodeRule{Message: "preference window needs an entry"},
			&PreferenceWindowCodeLengthRule{MaxLength: 32},
			&PreferenceWindowRevisionRangeRule{Min: 80, Max: 86400},
		},
	}
}

// PreferenceWindowStore keeps preference windows by code.
type PreferenceWindowStore interface {
	Find(code string) (*PreferenceWindow, bool)
	Save(item *PreferenceWindow)
	Remove(code string) bool
	List() []*PreferenceWindow
}

// MemoryPreferenceWindowStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceWindowStore struct {
	Items map[string]*PreferenceWindow
	Order []string
}

var _ PreferenceWindowStore = (*MemoryPreferenceWindowStore)(nil)

func (m *MemoryPreferenceWindowStore) Find(code string) (*PreferenceWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceWindowStore) Save(item *PreferenceWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceWindowStore) Remove(code string) bool {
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

func (m *MemoryPreferenceWindowStore) List() []*PreferenceWindow {
	out := []*PreferenceWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceWindowStore() PreferenceWindowStore {
	return &MemoryPreferenceWindowStore{Items: map[string]*PreferenceWindow{}, Order: []string{}}
}

// CachedPreferenceWindowStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceWindowStore struct {
	Inner  PreferenceWindowStore
	Cache  *cache.TTLCache[*PreferenceWindow]
	Hits   int
	Misses int
}

var _ PreferenceWindowStore = (*CachedPreferenceWindowStore)(nil)

func (c *CachedPreferenceWindowStore) Find(code string) (*PreferenceWindow, bool) {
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

func (c *CachedPreferenceWindowStore) Save(item *PreferenceWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceWindowStore) List() []*PreferenceWindow {
	return c.Inner.List()
}

func NewCachedPreferenceWindowStore(inner PreferenceWindowStore, ttl int, clockValue clock.Clock) PreferenceWindowStore {
	return &CachedPreferenceWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceWindowQuery selects preference windows. Empty fields match all.
type PreferenceWindowQuery struct {
	Name        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (p *PreferenceWindowQuery) Matches(item *PreferenceWindow) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Revision < p.MinRevision {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceWindowQuery) Apply(items []*PreferenceWindow) []*PreferenceWindow {
	matched := collections.Filter(items, func(candidate *PreferenceWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceWindows(store PreferenceWindowStore, query *PreferenceWindowQuery) []*PreferenceWindow {
	return query.Apply(store.List())
}

// PreferenceWindowModifier is one step of the preference window calculation.
type PreferenceWindowModifier interface {
	Describe() string
	Adjust(item *PreferenceWindow, value float64) float64
}

type PreferenceWindowRevisionOffsetAdjuster struct {
	Weight float64
}

var _ PreferenceWindowModifier = (*PreferenceWindowRevisionOffsetAdjuster)(nil)

func (p *PreferenceWindowRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", p.Weight)
}

func (p *PreferenceWindowRevisionOffsetAdjuster) Adjust(item *PreferenceWindow, value float64) float64 {
	return value + float64(item.Revision)*p.Weight
}

type NamePreferenceWindowAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceWindowModifier = (*NamePreferenceWindowAdjuster)(nil)

func (n *NamePreferenceWindowAdjuster) Describe() string {
	return "by name"
}

func (n *NamePreferenceWindowAdjuster) Adjust(item *PreferenceWindow, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPreferenceWindowAdjuster struct {
	Step float64
}

var _ PreferenceWindowModifier = (*RoundingPreferenceWindowAdjuster)(nil)

func (r *RoundingPreferenceWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceWindowAdjuster) Adjust(item *PreferenceWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPreferenceWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceWindowModifier = (*FlaggedPreferenceWindowAdjuster)(nil)

func (f *FlaggedPreferenceWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceWindowAdjuster) Adjust(item *PreferenceWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PreferenceWindowEngine runs the preference window steps in order and keeps a trace of each.
type PreferenceWindowEngine struct {
	Steps   []PreferenceWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceWindowEngine) Compute(item *PreferenceWindow) float64 {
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

func (p *PreferenceWindowEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceWindowEngine) EvaluateAll(items []*PreferenceWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPreferenceWindowEngine(flagsValue *flags.Registry) *PreferenceWindowEngine {
	return &PreferenceWindowEngine{
		Steps: []PreferenceWindowModifier{
			&PreferenceWindowRevisionOffsetAdjuster{Weight: 0.84},
			&NamePreferenceWindowAdjuster{
				Factors: map[string]float64{"online": 1.01, "north": 1.32, "central": 1.08},
			},
			&RoundingPreferenceWindowAdjuster{Step: 0.1},
			&FlaggedPreferenceWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-window-rolling",
				Percent: -0.3,
			},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 66561.7,
	}
}

func PreferenceWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PreferenceWindowBudgetFit counts how many amounts fit in a budget of 64845.0, in order.
func PreferenceWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64845.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PreferenceWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
