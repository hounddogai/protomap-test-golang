package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryTaskAssignmentStatus where a primary task assignment is in its life cycle.
type PrimaryTaskAssignmentStatus string

const (
	PrimaryTaskAssignmentStatusOpen     PrimaryTaskAssignmentStatus = "open"
	PrimaryTaskAssignmentStatusInReview PrimaryTaskAssignmentStatus = "in_review"
	PrimaryTaskAssignmentStatusResolved PrimaryTaskAssignmentStatus = "resolved"
	PrimaryTaskAssignmentStatusReopened PrimaryTaskAssignmentStatus = "reopened"
	PrimaryTaskAssignmentStatusArchived PrimaryTaskAssignmentStatus = "archived"
)

// PrimaryTaskAssignment is a primary task assignment as the task team keeps it.
type PrimaryTaskAssignment struct {
	Code       string
	Name       string
	BasketSize int
	Checksum   string
	Active     bool
	Attempts   int
	Status     PrimaryTaskAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryTaskAssignment) IsTerminal() bool {
	switch p.Status {
	case PrimaryTaskAssignmentStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryTaskAssignment) CanMoveTo(next PrimaryTaskAssignmentStatus) bool {
	switch p.Status {
	case PrimaryTaskAssignmentStatusOpen:
		switch next {
		case PrimaryTaskAssignmentStatusResolved, PrimaryTaskAssignmentStatusArchived:
			return true
		}
		return false
	case PrimaryTaskAssignmentStatusInReview:
		switch next {
		case PrimaryTaskAssignmentStatusResolved, PrimaryTaskAssignmentStatusArchived:
			return true
		}
		return false
	case PrimaryTaskAssignmentStatusResolved:
		switch next {
		case PrimaryTaskAssignmentStatusReopened:
			return true
		}
		return false
	case PrimaryTaskAssignmentStatusReopened:
		switch next {
		case PrimaryTaskAssignmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryTaskAssignment) MoveTo(next PrimaryTaskAssignmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary task assignment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryTaskAssignment) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PrimaryTaskAssignment) WeightedTotal() float64 {
	return math.Round((float64(p.Attempts)-float64(p.BasketSize))*100) / 100
}

func (p *PrimaryTaskAssignment) Copy() *PrimaryTaskAssignment {
	return &PrimaryTaskAssignment{
		Code:       p.Code,
		Name:       p.Name,
		BasketSize: p.BasketSize,
		Checksum:   p.Checksum,
		Active:     p.Active,
		Attempts:   p.Attempts,
		Status:     p.Status,
	}
}

func (p *PrimaryTaskAssignment) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryTaskAssignment starts a primary task assignment in status open.
func NewPrimaryTaskAssignment(code string, name string) *PrimaryTaskAssignment {
	return &PrimaryTaskAssignment{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		Checksum:   "",
		Active:     false,
		Attempts:   0,
		Status:     PrimaryTaskAssignmentStatusOpen,
	}
}

// PrimaryTaskAssignmentRule is a rule a primary task assignment must pass. Check returns its problems, or
// none.
type PrimaryTaskAssignmentRule interface {
	Check(item *PrimaryTaskAssignment) []string
}

type PrimaryTaskAssignmentCodePrefixRule struct {
	Prefix string
}

var _ PrimaryTaskAssignmentRule = (*PrimaryTaskAssignmentCodePrefixRule)(nil)

func (p *PrimaryTaskAssignmentCodePrefixRule) Check(item *PrimaryTaskAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryTaskAssignmentAttemptsRangeRule struct {
	Min int
	Max int
}

var _ PrimaryTaskAssignmentRule = (*PrimaryTaskAssignmentAttemptsRangeRule)(nil)

func (p *PrimaryTaskAssignmentAttemptsRangeRule) Check(item *PrimaryTaskAssignment) []string {
	value := item.Attempts
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryTaskAssignmentAllowedNameRule struct {
	Allowed []string
}

var _ PrimaryTaskAssignmentRule = (*PrimaryTaskAssignmentAllowedNameRule)(nil)

func (p *PrimaryTaskAssignmentAllowedNameRule) Check(item *PrimaryTaskAssignment) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

// PrimaryTaskAssignmentValidator runs every rule of a primary task assignment.
type PrimaryTaskAssignmentValidator struct {
	Rules []PrimaryTaskAssignmentRule
}

func (p *PrimaryTaskAssignmentValidator) Validate(item *PrimaryTaskAssignment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryTaskAssignmentValidator) RequireValid(item *PrimaryTaskAssignment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryTaskAssignmentValidator) ValidateAll(items []*PrimaryTaskAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryTaskAssignmentValidator() *PrimaryTaskAssignmentValidator {
	return &PrimaryTaskAssignmentValidator{
		Rules: []PrimaryTaskAssignmentRule{
			&PrimaryTaskAssignmentCodePrefixRule{Prefix: "X"},
			&PrimaryTaskAssignmentAttemptsRangeRule{Min: 255, Max: 255},
			&PrimaryTaskAssignmentAllowedNameRule{Allowed: []string{}},
		},
	}
}

// PrimaryTaskAssignmentStore keeps primary task assignments by code.
type PrimaryTaskAssignmentStore interface {
	Find(code string) (*PrimaryTaskAssignment, bool)
	Save(item *PrimaryTaskAssignment)
	Remove(code string) bool
	List() []*PrimaryTaskAssignment
}

// MemoryPrimaryTaskAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryTaskAssignmentStore struct {
	Items map[string]*PrimaryTaskAssignment
	Order []string
}

var _ PrimaryTaskAssignmentStore = (*MemoryPrimaryTaskAssignmentStore)(nil)

func (m *MemoryPrimaryTaskAssignmentStore) Find(code string) (*PrimaryTaskAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryTaskAssignmentStore) Save(item *PrimaryTaskAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryTaskAssignmentStore) Remove(code string) bool {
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

func (m *MemoryPrimaryTaskAssignmentStore) List() []*PrimaryTaskAssignment {
	out := []*PrimaryTaskAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryTaskAssignmentStore() PrimaryTaskAssignmentStore {
	return &MemoryPrimaryTaskAssignmentStore{Items: map[string]*PrimaryTaskAssignment{}, Order: []string{}}
}

// CachedPrimaryTaskAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryTaskAssignmentStore struct {
	Inner  PrimaryTaskAssignmentStore
	Cache  *cache.TTLCache[*PrimaryTaskAssignment]
	Hits   int
	Misses int
}

var _ PrimaryTaskAssignmentStore = (*CachedPrimaryTaskAssignmentStore)(nil)

func (c *CachedPrimaryTaskAssignmentStore) Find(code string) (*PrimaryTaskAssignment, bool) {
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

func (c *CachedPrimaryTaskAssignmentStore) Save(item *PrimaryTaskAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryTaskAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryTaskAssignmentStore) List() []*PrimaryTaskAssignment {
	return c.Inner.List()
}

func NewCachedPrimaryTaskAssignmentStore(inner PrimaryTaskAssignmentStore, ttl int, clockValue clock.Clock) PrimaryTaskAssignmentStore {
	return &CachedPrimaryTaskAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryTaskAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryTaskAssignmentQuery selects primary task assignments. Empty fields match all.
type PrimaryTaskAssignmentQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (p *PrimaryTaskAssignmentQuery) Matches(item *PrimaryTaskAssignment) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Attempts < p.MinAttempts {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryTaskAssignmentQuery) Apply(items []*PrimaryTaskAssignment) []*PrimaryTaskAssignment {
	matched := collections.Filter(items, func(candidate *PrimaryTaskAssignment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryTaskAssignments(store PrimaryTaskAssignmentStore, query *PrimaryTaskAssignmentQuery) []*PrimaryTaskAssignment {
	return query.Apply(store.List())
}

// PrimaryTaskAssignmentFactor is one step of the primary task assignment calculation.
type PrimaryTaskAssignmentFactor interface {
	Describe() string
	Adjust(item *PrimaryTaskAssignment, value float64) float64
}

type FlaggedPrimaryTaskAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryTaskAssignmentFactor = (*FlaggedPrimaryTaskAssignmentAdjuster)(nil)

func (f *FlaggedPrimaryTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryTaskAssignmentAdjuster) Adjust(item *PrimaryTaskAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PrimaryTaskAssignmentAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryTaskAssignmentFactor = (*PrimaryTaskAssignmentAttemptsOffsetAdjuster)(nil)

func (p *PrimaryTaskAssignmentAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", p.Weight)
}

func (p *PrimaryTaskAssignmentAttemptsOffsetAdjuster) Adjust(item *PrimaryTaskAssignment, value float64) float64 {
	return value + float64(item.Attempts)*p.Weight
}

type NamePrimaryTaskAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryTaskAssignmentFactor = (*NamePrimaryTaskAssignmentAdjuster)(nil)

func (n *NamePrimaryTaskAssignmentAdjuster) Describe() string {
	return "by name"
}

func (n *NamePrimaryTaskAssignmentAdjuster) Adjust(item *PrimaryTaskAssignment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPrimaryTaskAssignmentAdjuster struct {
	Step float64
}

var _ PrimaryTaskAssignmentFactor = (*RoundingPrimaryTaskAssignmentAdjuster)(nil)

func (r *RoundingPrimaryTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryTaskAssignmentAdjuster) Adjust(item *PrimaryTaskAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPrimaryTaskAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryTaskAssignmentFactor = (*TieredPrimaryTaskAssignmentAdjuster)(nil)

func (tptaa *TieredPrimaryTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tptaa.Bounds))
}

func (tptaa *TieredPrimaryTaskAssignmentAdjuster) Adjust(item *PrimaryTaskAssignment, value float64) float64 {
	for index := range len(tptaa.Bounds) {
		if value <= tptaa.Bounds[index] && index < len(tptaa.Rates) {
			return value * tptaa.Rates[index]
		}
	}
	return value
}

// PrimaryTaskAssignmentEngine runs the primary task assignment steps in order and keeps a trace of each.
type PrimaryTaskAssignmentEngine struct {
	Steps   []PrimaryTaskAssignmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryTaskAssignmentEngine) Compute(item *PrimaryTaskAssignment) float64 {
	current := item.WeightedTotal()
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

func (p *PrimaryTaskAssignmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryTaskAssignmentEngine) EvaluateAll(items []*PrimaryTaskAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryTaskAssignmentEngine(flagsValue *flags.Registry) *PrimaryTaskAssignmentEngine {
	return &PrimaryTaskAssignmentEngine{
		Steps: []PrimaryTaskAssignmentFactor{
			&FlaggedPrimaryTaskAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-task-assignment-pending",
				Percent: -8.4,
			},
			&PrimaryTaskAssignmentAttemptsOffsetAdjuster{Weight: 1.24},
			&NamePrimaryTaskAssignmentAdjuster{Factors: map[string]float64{"retail": 1.29, "east": 0.82}},
			&RoundingPrimaryTaskAssignmentAdjuster{Step: 0.1},
			&TieredPrimaryTaskAssignmentAdjuster{
				Bounds: []float64{3867.0, 6345.0, 8139.0},
				Rates:  []float64{0.95, 1.1, 1.03},
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 21622.1,
	}
}

// PrimaryTaskAssignmentReport totals of primary task assignments by name.
type PrimaryTaskAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryTaskAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryTaskAssignmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPrimaryTaskAssignmentReport(title string, items []*PrimaryTaskAssignment, clockValue clock.Clock) *PrimaryTaskAssignmentReport {
	groups := collections.GroupBy(items, func(entry *PrimaryTaskAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryTaskAssignment) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryTaskAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryTaskAssignmentService moves primary task assignments through their life cycle and keeps a journal of
// what it did.
type PrimaryTaskAssignmentService struct {
	Store     PrimaryTaskAssignmentStore
	Validator *PrimaryTaskAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryTaskAssignmentEngine
}

func (p *PrimaryTaskAssignmentService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryTaskAssignmentService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary task assignment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryTaskAssignmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PrimaryTaskAssignmentService) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary task assignment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryTaskAssignmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PrimaryTaskAssignmentService) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary task assignment %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryTaskAssignmentService) Sweep(cutoff int) int {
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

func NewPrimaryTaskAssignmentService(store PrimaryTaskAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *PrimaryTaskAssignmentService {
	return &PrimaryTaskAssignmentService{
		Store:     store,
		Validator: DefaultPrimaryTaskAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryTaskAssignmentEngine(flagsValue),
	}
}

// ProbePrimaryTaskAssignment runs the default retry policy against a probe that succeeds late.
func ProbePrimaryTaskAssignment() int {
	policy := retry.DefaultPolicy("primary-task-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePrimaryTaskAssignmentCode puts a primary task assignment code in its canonical PTA- form.
func NormalizePrimaryTaskAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PTA-") {
		return clean
	}
	return fmt.Sprintf("PTA-%v", strings.ReplaceAll(clean, " ", "-"))
}
