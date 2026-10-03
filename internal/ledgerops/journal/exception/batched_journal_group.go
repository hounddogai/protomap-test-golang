package exception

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

// BatchedJournalGroupStatus where a batched journal group is in its life cycle.
type BatchedJournalGroupStatus string

const (
	BatchedJournalGroupStatusPlanned    BatchedJournalGroupStatus = "planned"
	BatchedJournalGroupStatusScheduled  BatchedJournalGroupStatus = "scheduled"
	BatchedJournalGroupStatusInProgress BatchedJournalGroupStatus = "in_progress"
	BatchedJournalGroupStatusCompleted  BatchedJournalGroupStatus = "completed"
	BatchedJournalGroupStatusCancelled  BatchedJournalGroupStatus = "cancelled"
)

// BatchedJournalGroup is a batched journal group as the journal team keeps it.
type BatchedJournalGroup struct {
	Code     string
	Name     string
	Source   string
	Quantity int
	Capacity int
	Segment  string
	Country  string
	Retries  int
	Discount float64
	Budget   float64
	Status   BatchedJournalGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedJournalGroup) IsTerminal() bool {
	switch b.Status {
	case BatchedJournalGroupStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedJournalGroup) CanMoveTo(next BatchedJournalGroupStatus) bool {
	switch b.Status {
	case BatchedJournalGroupStatusPlanned:
		return next == BatchedJournalGroupStatusCompleted || next == BatchedJournalGroupStatusCancelled
	case BatchedJournalGroupStatusScheduled:
		switch next {
		case BatchedJournalGroupStatusCompleted:
			return true
		}
		return false
	case BatchedJournalGroupStatusInProgress:
		return next == BatchedJournalGroupStatusCompleted
	case BatchedJournalGroupStatusCompleted:
		switch next {
		case BatchedJournalGroupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedJournalGroup) MoveTo(next BatchedJournalGroupStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched journal group %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedJournalGroup) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Name)
}

func (b *BatchedJournalGroup) ProjectedVolume() float64 {
	return math.Round((float64(b.Retries)+b.Budget)*100) / 100
}

func (b *BatchedJournalGroup) Copy() *BatchedJournalGroup {
	return &BatchedJournalGroup{
		Code:     b.Code,
		Name:     b.Name,
		Source:   b.Source,
		Quantity: b.Quantity,
		Capacity: b.Capacity,
		Segment:  b.Segment,
		Country:  b.Country,
		Retries:  b.Retries,
		Discount: b.Discount,
		Budget:   b.Budget,
		Status:   b.Status,
	}
}

func (b *BatchedJournalGroup) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBatchedJournalGroup starts a batched journal group in status planned.
func NewBatchedJournalGroup(code string, name string) *BatchedJournalGroup {
	return &BatchedJournalGroup{
		Code:     code,
		Name:     name,
		Source:   "",
		Quantity: 0,
		Capacity: 0,
		Segment:  "",
		Country:  "",
		Retries:  0,
		Discount: 0.0,
		Budget:   0.0,
		Status:   BatchedJournalGroupStatusPlanned,
	}
}

// BatchedJournalGroupRule is a rule a batched journal group must pass. Check returns its problems, or none.
type BatchedJournalGroupRule interface {
	Check(item *BatchedJournalGroup) []string
}

type BatchedJournalGroupSegmentLengthRule struct {
	MaxLength int
}

var _ BatchedJournalGroupRule = (*BatchedJournalGroupSegmentLengthRule)(nil)

func (b *BatchedJournalGroupSegmentLengthRule) Check(item *BatchedJournalGroup) []string {
	size := len(item.Segment)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedJournalGroupRetriesRangeRule struct {
	Min int
	Max int
}

var _ BatchedJournalGroupRule = (*BatchedJournalGroupRetriesRangeRule)(nil)

func (b *BatchedJournalGroupRetriesRangeRule) Check(item *BatchedJournalGroup) []string {
	value := item.Retries
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedJournalGroupRequiredNameRule struct {
	Message string
}

var _ BatchedJournalGroupRule = (*BatchedJournalGroupRequiredNameRule)(nil)

func (b *BatchedJournalGroupRequiredNameRule) Check(item *BatchedJournalGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedJournalGroupCapacityRangeRule struct {
	Min int
	Max int
}

var _ BatchedJournalGroupRule = (*BatchedJournalGroupCapacityRangeRule)(nil)

func (b *BatchedJournalGroupCapacityRangeRule) Check(item *BatchedJournalGroup) []string {
	value := item.Capacity
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BatchedJournalGroupValidator runs every rule of a batched journal group.
type BatchedJournalGroupValidator struct {
	Rules []BatchedJournalGroupRule
}

func (b *BatchedJournalGroupValidator) Validate(item *BatchedJournalGroup) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BatchedJournalGroupValidator) RequireValid(item *BatchedJournalGroup) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedJournalGroupValidator) ValidateAll(items []*BatchedJournalGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedJournalGroupValidator() *BatchedJournalGroupValidator {
	return &BatchedJournalGroupValidator{
		Rules: []BatchedJournalGroupRule{
			&BatchedJournalGroupSegmentLengthRule{MaxLength: 3600},
			&BatchedJournalGroupRetriesRangeRule{Min: 255, Max: 1000},
			&BatchedJournalGroupRequiredNameRule{Message: "batched journal group needs an entry"},
			&BatchedJournalGroupCapacityRangeRule{Min: 255, Max: 3600},
		},
	}
}

// BatchedJournalGroupStore keeps batched journal groups by code.
type BatchedJournalGroupStore interface {
	Find(code string) (*BatchedJournalGroup, bool)
	Save(item *BatchedJournalGroup)
	Remove(code string) bool
	List() []*BatchedJournalGroup
}

// MemoryBatchedJournalGroupStore keeps records in memory, in the order they were first saved.
type MemoryBatchedJournalGroupStore struct {
	Items map[string]*BatchedJournalGroup
	Order []string
}

var _ BatchedJournalGroupStore = (*MemoryBatchedJournalGroupStore)(nil)

func (m *MemoryBatchedJournalGroupStore) Find(code string) (*BatchedJournalGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedJournalGroupStore) Save(item *BatchedJournalGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedJournalGroupStore) Remove(code string) bool {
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

func (m *MemoryBatchedJournalGroupStore) List() []*BatchedJournalGroup {
	out := []*BatchedJournalGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedJournalGroupStore() BatchedJournalGroupStore {
	return &MemoryBatchedJournalGroupStore{Items: map[string]*BatchedJournalGroup{}, Order: []string{}}
}

// CachedBatchedJournalGroupStore serves reads from a short-lived cache in front of another store.
type CachedBatchedJournalGroupStore struct {
	Inner  BatchedJournalGroupStore
	Cache  *cache.TTLCache[*BatchedJournalGroup]
	Hits   int
	Misses int
}

var _ BatchedJournalGroupStore = (*CachedBatchedJournalGroupStore)(nil)

func (c *CachedBatchedJournalGroupStore) Find(code string) (*BatchedJournalGroup, bool) {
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

func (c *CachedBatchedJournalGroupStore) Save(item *BatchedJournalGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedJournalGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedJournalGroupStore) List() []*BatchedJournalGroup {
	return c.Inner.List()
}

func NewCachedBatchedJournalGroupStore(inner BatchedJournalGroupStore, ttl int, clockValue clock.Clock) BatchedJournalGroupStore {
	return &CachedBatchedJournalGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedJournalGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedJournalGroupQuery selects batched journal groups. Empty fields match all.
type BatchedJournalGroupQuery struct {
	Source      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (b *BatchedJournalGroupQuery) Matches(item *BatchedJournalGroup) bool {
	if b.Source != "" && text.Normalize(item.Source) != text.Normalize(b.Source) {
		return false
	}
	if item.Capacity < b.MinCapacity {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedJournalGroupQuery) Apply(items []*BatchedJournalGroup) []*BatchedJournalGroup {
	matched := collections.Filter(items, func(candidate *BatchedJournalGroup) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedJournalGroups(store BatchedJournalGroupStore, query *BatchedJournalGroupQuery) []*BatchedJournalGroup {
	return query.Apply(store.List())
}

// BatchedJournalGroupFactor is one step of the batched journal group calculation.
type BatchedJournalGroupFactor interface {
	Describe() string
	Adjust(item *BatchedJournalGroup, value float64) float64
}

type CapBatchedJournalGroupAdjuster struct {
	Cap float64
}

var _ BatchedJournalGroupFactor = (*CapBatchedJournalGroupAdjuster)(nil)

func (c *CapBatchedJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedJournalGroupAdjuster) Adjust(item *BatchedJournalGroup, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumBatchedJournalGroupAdjuster struct {
	Minimum float64
}

var _ BatchedJournalGroupFactor = (*MinimumBatchedJournalGroupAdjuster)(nil)

func (m *MinimumBatchedJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedJournalGroupAdjuster) Adjust(item *BatchedJournalGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentBatchedJournalGroupAdjuster struct {
	Percent float64
}

var _ BatchedJournalGroupFactor = (*PercentBatchedJournalGroupAdjuster)(nil)

func (p *PercentBatchedJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedJournalGroupAdjuster) Adjust(item *BatchedJournalGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBatchedJournalGroupAdjuster struct {
	Step float64
}

var _ BatchedJournalGroupFactor = (*RoundingBatchedJournalGroupAdjuster)(nil)

func (r *RoundingBatchedJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedJournalGroupAdjuster) Adjust(item *BatchedJournalGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredBatchedJournalGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedJournalGroupFactor = (*TieredBatchedJournalGroupAdjuster)(nil)

func (tbjga *TieredBatchedJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbjga.Bounds))
}

func (tbjga *TieredBatchedJournalGroupAdjuster) Adjust(item *BatchedJournalGroup, value float64) float64 {
	for index := range len(tbjga.Bounds) {
		if value <= tbjga.Bounds[index] && index < len(tbjga.Rates) {
			return value * tbjga.Rates[index]
		}
	}
	return value
}

type BatchedJournalGroupRetriesOffsetAdjuster struct {
	Weight float64
}

var _ BatchedJournalGroupFactor = (*BatchedJournalGroupRetriesOffsetAdjuster)(nil)

func (b *BatchedJournalGroupRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", b.Weight)
}

func (b *BatchedJournalGroupRetriesOffsetAdjuster) Adjust(item *BatchedJournalGroup, value float64) float64 {
	return value + float64(item.Retries)*b.Weight
}

// BatchedJournalGroupEngine runs the batched journal group steps in order and keeps a trace of each.
type BatchedJournalGroupEngine struct {
	Steps   []BatchedJournalGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedJournalGroupEngine) Compute(item *BatchedJournalGroup) float64 {
	current := item.ProjectedVolume()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedJournalGroupEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedJournalGroupEngine) EvaluateAll(items []*BatchedJournalGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBatchedJournalGroupEngine() *BatchedJournalGroupEngine {
	return &BatchedJournalGroupEngine{
		Steps: []BatchedJournalGroupFactor{
			&CapBatchedJournalGroupAdjuster{Cap: 29045.0},
			&MinimumBatchedJournalGroupAdjuster{Minimum: 13.0},
			&PercentBatchedJournalGroupAdjuster{Percent: 11.4},
			&RoundingBatchedJournalGroupAdjuster{Step: 1.0},
			&TieredBatchedJournalGroupAdjuster{
				Bounds: []float64{2895.0, 4472.0, 6264.0, 7203.0},
				Rates:  []float64{0.98, 1.11, 1.19, 1.18},
			},
			&BatchedJournalGroupRetriesOffsetAdjuster{Weight: 1.15},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 85395.6,
	}
}

// BatchedJournalGroupView how screens and exports show a batched journal group.
type BatchedJournalGroupView struct {
	Code         string
	Name         string
	Source       string
	Quantity     string
	CapacityText string
	Segment      string
	Country      string
	Retries      string
	DiscountText string
	Budget       string
	StatusLabel  string
}

func ToBatchedJournalGroupView(item *BatchedJournalGroup) *BatchedJournalGroupView {
	return &BatchedJournalGroupView{
		Code:         item.Code,
		Name:         item.Name,
		Source:       item.Source,
		Quantity:     strconv.Itoa(item.Quantity),
		CapacityText: strconv.Itoa(item.Capacity),
		Segment:      text.Truncate(item.Segment, 40),
		Country:      item.Country,
		Retries:      strconv.Itoa(item.Retries),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedJournalGroupViews(items []*BatchedJournalGroup) []*BatchedJournalGroupView {
	views := []*BatchedJournalGroupView{}
	for _, item := range items {
		views = append(views, ToBatchedJournalGroupView(item))
	}
	return views
}

func SumBatchedJournalGroupView(view *BatchedJournalGroupView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedCapacity) + float64(parsedRetries), nil
}

// BatchedJournalGroupDesk moves batched journal groups through their life cycle and keeps a journal of what
// it did.
type BatchedJournalGroupDesk struct {
	Store     BatchedJournalGroupStore
	Validator *BatchedJournalGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedJournalGroupEngine
}

func (b *BatchedJournalGroupDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedJournalGroupDesk) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched journal group %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedJournalGroupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (b *BatchedJournalGroupDesk) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched journal group %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedJournalGroupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (b *BatchedJournalGroupDesk) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched journal group %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedJournalGroupDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBatchedJournalGroupDesk(store BatchedJournalGroupStore, clockValue clock.Clock) *BatchedJournalGroupDesk {
	return &BatchedJournalGroupDesk{
		Store:     store,
		Validator: DefaultBatchedJournalGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedJournalGroupEngine(),
	}
}

// BatchedJournalGroupBudgetFit counts how many amounts fit in a budget of 66706.0, in order.
func BatchedJournalGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66706.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeBatchedJournalGroupCode puts a batched journal group code in its canonical BJG- form.
func NormalizeBatchedJournalGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BJG-") {
		return clean
	}
	return fmt.Sprintf("BJG-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeBatchedJournalGroup runs the default retry policy against a probe that succeeds late.
func ProbeBatchedJournalGroup() int {
	policy := retry.DefaultPolicy("batched-journal-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyBatchedJournalGroup names the band a batched journal group score falls in.
func ClassifyBatchedJournalGroup(score float64) string {
	if score < 3.2 {
		return "low"
	}
	if score < 24.7 {
		return "medium"
	}
	return "elevated"
}
