package exception

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotCycleStatus where a pickup slot cycle is in its life cycle.
type PickupSlotCycleStatus string

const (
	PickupSlotCycleStatusCreated   PickupSlotCycleStatus = "created"
	PickupSlotCycleStatusValidated PickupSlotCycleStatus = "validated"
	PickupSlotCycleStatusPublished PickupSlotCycleStatus = "published"
	PickupSlotCycleStatusRetired   PickupSlotCycleStatus = "retired"
)

// PickupSlotCycle is one pickup slot cycle, with what the planners need to act on it.
type PickupSlotCycle struct {
	Code       string
	Title      string
	Retries    int
	Archived   bool
	OwnerID    string
	Tags       []string
	Attributes map[string]string
	Status     PickupSlotCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotCycle) IsTerminal() bool {
	switch p.Status {
	case PickupSlotCycleStatusRetired:
		return true
	}
	return false
}

func (p *PickupSlotCycle) CanMoveTo(next PickupSlotCycleStatus) bool {
	switch p.Status {
	case PickupSlotCycleStatusCreated:
		return next == PickupSlotCycleStatusPublished || next == PickupSlotCycleStatusRetired
	case PickupSlotCycleStatusValidated:
		switch next {
		case PickupSlotCycleStatusPublished, PickupSlotCycleStatusRetired:
			return true
		}
		return false
	case PickupSlotCycleStatusPublished:
		switch next {
		case PickupSlotCycleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotCycle) MoveTo(next PickupSlotCycleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot cycle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotCycle) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot cycle", p.Code)
}

func (p *PickupSlotCycle) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PickupSlotCycle) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PickupSlotCycle) MeasuredValue() float64 {
	return float64(p.Retries)
}

func (p *PickupSlotCycle) Copy() *PickupSlotCycle {
	return &PickupSlotCycle{
		Code:       p.Code,
		Title:      p.Title,
		Retries:    p.Retries,
		Archived:   p.Archived,
		OwnerID:    p.OwnerID,
		Tags:       p.Tags,
		Attributes: p.Attributes,
		Status:     p.Status,
	}
}

func (p *PickupSlotCycle) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPickupSlotCycle starts a pickup slot cycle in status created.
func NewPickupSlotCycle(code string, title string) *PickupSlotCycle {
	return &PickupSlotCycle{
		Code:       code,
		Title:      title,
		Retries:    0,
		Archived:   false,
		OwnerID:    "",
		Tags:       []string{},
		Attributes: map[string]string{},
		Status:     PickupSlotCycleStatusCreated,
	}
}

// PickupSlotCycleRule is a rule a pickup slot cycle must pass. Check returns its problems, or none.
type PickupSlotCycleRule interface {
	Check(item *PickupSlotCycle) []string
}

type PickupSlotCycleTitleLengthRule struct {
	MaxLength int
}

var _ PickupSlotCycleRule = (*PickupSlotCycleTitleLengthRule)(nil)

func (p *PickupSlotCycleTitleLengthRule) Check(item *PickupSlotCycle) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotCycleOwnerIDLengthRule struct {
	MaxLength int
}

var _ PickupSlotCycleRule = (*PickupSlotCycleOwnerIDLengthRule)(nil)

func (p *PickupSlotCycleOwnerIDLengthRule) Check(item *PickupSlotCycle) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotCycleRequiredOwnerIDRule struct {
	Message string
}

var _ PickupSlotCycleRule = (*PickupSlotCycleRequiredOwnerIDRule)(nil)

func (p *PickupSlotCycleRequiredOwnerIDRule) Check(item *PickupSlotCycle) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotCycleAllowedOwnerIDRule struct {
	Allowed []string
}

var _ PickupSlotCycleRule = (*PickupSlotCycleAllowedOwnerIDRule)(nil)

func (p *PickupSlotCycleAllowedOwnerIDRule) Check(item *PickupSlotCycle) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is expired", item.OwnerID)}
	}
	return []string{}
}

type PickupSlotCycleTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PickupSlotCycleRule = (*PickupSlotCycleTagsLimitRule)(nil)

func (p *PickupSlotCycleTagsLimitRule) Check(item *PickupSlotCycle) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// PickupSlotCycleValidator runs every rule of a pickup slot cycle.
type PickupSlotCycleValidator struct {
	Rules []PickupSlotCycleRule
}

func (p *PickupSlotCycleValidator) Validate(item *PickupSlotCycle) []string {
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

func (p *PickupSlotCycleValidator) RequireValid(item *PickupSlotCycle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotCycleValidator) ValidateAll(items []*PickupSlotCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotCycleValidator() *PickupSlotCycleValidator {
	return &PickupSlotCycleValidator{
		Rules: []PickupSlotCycleRule{
			&PickupSlotCycleTitleLengthRule{MaxLength: 255},
			&PickupSlotCycleOwnerIDLengthRule{MaxLength: 120},
			&PickupSlotCycleRequiredOwnerIDRule{Message: "pickup slot cycle needs an entry"},
			&PickupSlotCycleAllowedOwnerIDRule{Allowed: []string{}},
			&PickupSlotCycleTagsLimitRule{MaxCount: 255, Banned: []string{"strict"}},
		},
	}
}

// PickupSlotCycleStore keeps pickup slot cycles by code.
type PickupSlotCycleStore interface {
	Find(code string) (*PickupSlotCycle, bool)
	Save(item *PickupSlotCycle)
	Remove(code string) bool
	List() []*PickupSlotCycle
}

// MemoryPickupSlotCycleStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotCycleStore struct {
	Items map[string]*PickupSlotCycle
	Order []string
}

var _ PickupSlotCycleStore = (*MemoryPickupSlotCycleStore)(nil)

func (m *MemoryPickupSlotCycleStore) Find(code string) (*PickupSlotCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotCycleStore) Save(item *PickupSlotCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotCycleStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotCycleStore) List() []*PickupSlotCycle {
	out := []*PickupSlotCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotCycleStore() PickupSlotCycleStore {
	return &MemoryPickupSlotCycleStore{Items: map[string]*PickupSlotCycle{}, Order: []string{}}
}

// CachedPickupSlotCycleStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotCycleStore struct {
	Inner  PickupSlotCycleStore
	Cache  *cache.TTLCache[*PickupSlotCycle]
	Hits   int
	Misses int
}

var _ PickupSlotCycleStore = (*CachedPickupSlotCycleStore)(nil)

func (c *CachedPickupSlotCycleStore) Find(code string) (*PickupSlotCycle, bool) {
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

func (c *CachedPickupSlotCycleStore) Save(item *PickupSlotCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotCycleStore) List() []*PickupSlotCycle {
	return c.Inner.List()
}

func NewCachedPickupSlotCycleStore(inner PickupSlotCycleStore, ttl int, clockValue clock.Clock) PickupSlotCycleStore {
	return &CachedPickupSlotCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotCycle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotCycleQuery selects pickup slot cycles. Empty fields match all.
type PickupSlotCycleQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (p *PickupSlotCycleQuery) Matches(item *PickupSlotCycle) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Retries < p.MinRetries {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotCycleQuery) Apply(items []*PickupSlotCycle) []*PickupSlotCycle {
	matched := collections.Filter(items, func(candidate *PickupSlotCycle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotCycles(store PickupSlotCycleStore, query *PickupSlotCycleQuery) []*PickupSlotCycle {
	return query.Apply(store.List())
}

// PickupSlotCycleModifier is one step of the pickup slot cycle calculation.
type PickupSlotCycleModifier interface {
	Describe() string
	Adjust(item *PickupSlotCycle, value float64) float64
}

type MinimumPickupSlotCycleAdjuster struct {
	Minimum float64
}

var _ PickupSlotCycleModifier = (*MinimumPickupSlotCycleAdjuster)(nil)

func (m *MinimumPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotCycleAdjuster) Adjust(item *PickupSlotCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPickupSlotCycleAdjuster struct {
	Percent float64
}

var _ PickupSlotCycleModifier = (*PercentPickupSlotCycleAdjuster)(nil)

func (p *PercentPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotCycleAdjuster) Adjust(item *PickupSlotCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPickupSlotCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotCycleModifier = (*TieredPickupSlotCycleAdjuster)(nil)

func (tpsca *TieredPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsca.Bounds))
}

func (tpsca *TieredPickupSlotCycleAdjuster) Adjust(item *PickupSlotCycle, value float64) float64 {
	for index := range len(tpsca.Bounds) {
		if value <= tpsca.Bounds[index] && index < len(tpsca.Rates) {
			return value * tpsca.Rates[index]
		}
	}
	return value
}

type CapPickupSlotCycleAdjuster struct {
	Cap float64
}

var _ PickupSlotCycleModifier = (*CapPickupSlotCycleAdjuster)(nil)

func (c *CapPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotCycleAdjuster) Adjust(item *PickupSlotCycle, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPickupSlotCycleAdjuster struct {
	Step float64
}

var _ PickupSlotCycleModifier = (*RoundingPickupSlotCycleAdjuster)(nil)

func (r *RoundingPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotCycleAdjuster) Adjust(item *PickupSlotCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPickupSlotCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotCycleModifier = (*FlaggedPickupSlotCycleAdjuster)(nil)

func (f *FlaggedPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotCycleAdjuster) Adjust(item *PickupSlotCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PickupSlotCycleEngine runs the pickup slot cycle steps in order and keeps a trace of each.
type PickupSlotCycleEngine struct {
	Steps   []PickupSlotCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotCycleEngine) Compute(item *PickupSlotCycle) float64 {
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

func (p *PickupSlotCycleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotCycleEngine) EvaluateAll(items []*PickupSlotCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPickupSlotCycleEngine(flagsValue *flags.Registry) *PickupSlotCycleEngine {
	return &PickupSlotCycleEngine{
		Steps: []PickupSlotCycleModifier{
			&MinimumPickupSlotCycleAdjuster{Minimum: 29.5},
			&PercentPickupSlotCycleAdjuster{Percent: -2.7},
			&TieredPickupSlotCycleAdjuster{
				Bounds: []float64{1619.0, 5476.0, 8035.0},
				Rates:  []float64{0.85, 1.04, 1.06},
			},
			&CapPickupSlotCycleAdjuster{Cap: 38886.0},
			&RoundingPickupSlotCycleAdjuster{Step: 1.0},
			&FlaggedPickupSlotCycleAdjuster{Flags: flagsValue, Flag: "pickup-slot-cycle-adaptive", Percent: 9.7},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 12165.8,
	}
}

// PickupSlotCycleReport totals of pickup slot cycles by title.
type PickupSlotCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotCycleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPickupSlotCycleReport(title string, items []*PickupSlotCycle, clockValue clock.Clock) *PickupSlotCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PickupSlotCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergePickupSlotCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPickupSlotCycle names the band a pickup slot cycle score falls in.
func ClassifyPickupSlotCycle(score float64) string {
	if score < 27.3 {
		return "minimal"
	}
	if score < 27.7 {
		return "high"
	}
	if score < 72.6 {
		return "low"
	}
	if score < 79.9 {
		return "critical"
	}
	return "elevated"
}

func PickupSlotCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PickupSlotCycleBudgetFit counts how many amounts fit in a budget of 31484.0, in order.
func PickupSlotCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31484.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
