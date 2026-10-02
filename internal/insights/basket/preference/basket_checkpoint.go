package preference

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketCheckpointStatus where a basket checkpoint is in its life cycle.
type BasketCheckpointStatus string

const (
	BasketCheckpointStatusIdle     BasketCheckpointStatus = "idle"
	BasketCheckpointStatusWarming  BasketCheckpointStatus = "warming"
	BasketCheckpointStatusReady    BasketCheckpointStatus = "ready"
	BasketCheckpointStatusDraining BasketCheckpointStatus = "draining"
	BasketCheckpointStatusStopped  BasketCheckpointStatus = "stopped"
)

// BasketCheckpoint is a basket checkpoint. Its code is unique within a tenant.
type BasketCheckpoint struct {
	Code            string
	Title           string
	EndsAt          int
	PackSize        int
	DurationMinutes int
	Attributes      map[string]string
	Status          BasketCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketCheckpoint) IsTerminal() bool {
	switch b.Status {
	case BasketCheckpointStatusStopped:
		return true
	}
	return false
}

func (b *BasketCheckpoint) CanMoveTo(next BasketCheckpointStatus) bool {
	switch b.Status {
	case BasketCheckpointStatusIdle:
		return next == BasketCheckpointStatusWarming || next == BasketCheckpointStatusStopped
	case BasketCheckpointStatusWarming:
		return next == BasketCheckpointStatusReady || next == BasketCheckpointStatusDraining
	case BasketCheckpointStatusReady:
		return next == BasketCheckpointStatusDraining
	case BasketCheckpointStatusDraining:
		return next == BasketCheckpointStatusStopped
	}
	return false
}

func (b *BasketCheckpoint) MoveTo(next BasketCheckpointStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket checkpoint %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	return nil
}

func (b *BasketCheckpoint) Label() string {
	return fmt.Sprintf("%v %v", "basket checkpoint", b.Code)
}

func (b *BasketCheckpoint) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BasketCheckpoint) NetLoad() float64 {
	return math.Round((float64(b.PackSize)+float64(b.DurationMinutes))*100) / 100
}

func (b *BasketCheckpoint) Copy() *BasketCheckpoint {
	return &BasketCheckpoint{
		Code:            b.Code,
		Title:           b.Title,
		EndsAt:          b.EndsAt,
		PackSize:        b.PackSize,
		DurationMinutes: b.DurationMinutes,
		Attributes:      b.Attributes,
		Status:          b.Status,
	}
}

func (b *BasketCheckpoint) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBasketCheckpoint starts a basket checkpoint in status idle.
func NewBasketCheckpoint(code string, title string) *BasketCheckpoint {
	return &BasketCheckpoint{
		Code:            code,
		Title:           title,
		EndsAt:          0,
		PackSize:        0,
		DurationMinutes: 0,
		Attributes:      map[string]string{},
		Status:          BasketCheckpointStatusIdle,
	}
}

// BasketCheckpointRule is a rule a basket checkpoint must pass. Check returns its problems, or none.
type BasketCheckpointRule interface {
	Check(item *BasketCheckpoint) []string
}

type BasketCheckpointPackSizeRangeRule struct {
	Min int
	Max int
}

var _ BasketCheckpointRule = (*BasketCheckpointPackSizeRangeRule)(nil)

func (b *BasketCheckpointPackSizeRangeRule) Check(item *BasketCheckpoint) []string {
	value := item.PackSize
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, b.Max))
	}
	return problems
}

type BasketCheckpointRequiredTitleRule struct {
	Message string
}

var _ BasketCheckpointRule = (*BasketCheckpointRequiredTitleRule)(nil)

func (b *BasketCheckpointRequiredTitleRule) Check(item *BasketCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketCheckpointCodePrefixRule struct {
	Prefix string
}

var _ BasketCheckpointRule = (*BasketCheckpointCodePrefixRule)(nil)

func (b *BasketCheckpointCodePrefixRule) Check(item *BasketCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketCheckpointEndsAtRangeRule struct {
	Min int
	Max int
}

var _ BasketCheckpointRule = (*BasketCheckpointEndsAtRangeRule)(nil)

func (b *BasketCheckpointEndsAtRangeRule) Check(item *BasketCheckpoint) []string {
	value := item.EndsAt
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketCheckpointRequiredCodeRule struct {
	Message string
}

var _ BasketCheckpointRule = (*BasketCheckpointRequiredCodeRule)(nil)

func (b *BasketCheckpointRequiredCodeRule) Check(item *BasketCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketCheckpointAllowedTitleRule struct {
	Allowed []string
}

var _ BasketCheckpointRule = (*BasketCheckpointAllowedTitleRule)(nil)

func (b *BasketCheckpointAllowedTitleRule) Check(item *BasketCheckpoint) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

// BasketCheckpointValidator runs every rule of a basket checkpoint.
type BasketCheckpointValidator struct {
	Rules []BasketCheckpointRule
}

func (b *BasketCheckpointValidator) Validate(item *BasketCheckpoint) []string {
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

func (b *BasketCheckpointValidator) RequireValid(item *BasketCheckpoint) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketCheckpointValidator) ValidateAll(items []*BasketCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketCheckpointValidator() *BasketCheckpointValidator {
	return &BasketCheckpointValidator{
		Rules: []BasketCheckpointRule{
			&BasketCheckpointPackSizeRangeRule{Min: 80, Max: 86400},
			&BasketCheckpointRequiredTitleRule{Message: "basket checkpoint needs a value"},
			&BasketCheckpointCodePrefixRule{Prefix: "REF"},
			&BasketCheckpointEndsAtRangeRule{Min: 16, Max: 255},
			&BasketCheckpointRequiredCodeRule{Message: "basket checkpoint needs an entry"},
			&BasketCheckpointAllowedTitleRule{Allowed: []string{"fallback", "regional", "lenient"}},
		},
	}
}

// BasketCheckpointStore keeps basket checkpoints by code.
type BasketCheckpointStore interface {
	Find(code string) (*BasketCheckpoint, bool)
	Save(item *BasketCheckpoint)
	Remove(code string) bool
	List() []*BasketCheckpoint
}

// MemoryBasketCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryBasketCheckpointStore struct {
	Items map[string]*BasketCheckpoint
	Order []string
}

var _ BasketCheckpointStore = (*MemoryBasketCheckpointStore)(nil)

func (m *MemoryBasketCheckpointStore) Find(code string) (*BasketCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketCheckpointStore) Save(item *BasketCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketCheckpointStore) Remove(code string) bool {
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

func (m *MemoryBasketCheckpointStore) List() []*BasketCheckpoint {
	out := []*BasketCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketCheckpointStore() BasketCheckpointStore {
	return &MemoryBasketCheckpointStore{Items: map[string]*BasketCheckpoint{}, Order: []string{}}
}

// CachedBasketCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedBasketCheckpointStore struct {
	Inner  BasketCheckpointStore
	Cache  *cache.TTLCache[*BasketCheckpoint]
	Hits   int
	Misses int
}

var _ BasketCheckpointStore = (*CachedBasketCheckpointStore)(nil)

func (c *CachedBasketCheckpointStore) Find(code string) (*BasketCheckpoint, bool) {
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

func (c *CachedBasketCheckpointStore) Save(item *BasketCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketCheckpointStore) List() []*BasketCheckpoint {
	return c.Inner.List()
}

func NewCachedBasketCheckpointStore(inner BasketCheckpointStore, ttl int, clockValue clock.Clock) BasketCheckpointStore {
	return &CachedBasketCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketCheckpointQuery selects basket checkpoints. Empty fields match all.
type BasketCheckpointQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (b *BasketCheckpointQuery) Matches(item *BasketCheckpoint) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.DurationMinutes < b.MinDurationMinutes {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketCheckpointQuery) Apply(items []*BasketCheckpoint) []*BasketCheckpoint {
	matched := collections.Filter(items, func(candidate *BasketCheckpoint) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketCheckpoints(store BasketCheckpointStore, query *BasketCheckpointQuery) []*BasketCheckpoint {
	return query.Apply(store.List())
}

// BasketCheckpointFactor is one step of the basket checkpoint calculation.
type BasketCheckpointFactor interface {
	Describe() string
	Adjust(item *BasketCheckpoint, value float64) float64
}

type FlaggedBasketCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketCheckpointFactor = (*FlaggedBasketCheckpointAdjuster)(nil)

func (f *FlaggedBasketCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketCheckpointAdjuster) Adjust(item *BasketCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type BasketCheckpointDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ BasketCheckpointFactor = (*BasketCheckpointDurationMinutesOffsetAdjuster)(nil)

func (b *BasketCheckpointDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", b.Weight)
}

func (b *BasketCheckpointDurationMinutesOffsetAdjuster) Adjust(item *BasketCheckpoint, value float64) float64 {
	return value + float64(item.DurationMinutes)*b.Weight
}

type MinimumBasketCheckpointAdjuster struct {
	Minimum float64
}

var _ BasketCheckpointFactor = (*MinimumBasketCheckpointAdjuster)(nil)

func (m *MinimumBasketCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketCheckpointAdjuster) Adjust(item *BasketCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapBasketCheckpointAdjuster struct {
	Cap float64
}

var _ BasketCheckpointFactor = (*CapBasketCheckpointAdjuster)(nil)

func (c *CapBasketCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketCheckpointAdjuster) Adjust(item *BasketCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

// BasketCheckpointEngine runs the basket checkpoint steps in order and keeps a trace of each.
type BasketCheckpointEngine struct {
	Steps   []BasketCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketCheckpointEngine) Price(item *BasketCheckpoint) float64 {
	current := item.NetLoad()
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

func (b *BasketCheckpointEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketCheckpointEngine) EvaluateAll(items []*BasketCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBasketCheckpointEngine(flagsValue *flags.Registry) *BasketCheckpointEngine {
	return &BasketCheckpointEngine{
		Steps: []BasketCheckpointFactor{
			&FlaggedBasketCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "basket-checkpoint-scheduled",
				Percent: 4.5,
			},
			&BasketCheckpointDurationMinutesOffsetAdjuster{Weight: 1.94},
			&MinimumBasketCheckpointAdjuster{Minimum: 27.6},
			&CapBasketCheckpointAdjuster{Cap: 34704.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 49342.7,
	}
}

// BasketCheckpointReport totals of basket checkpoints by title.
type BasketCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketCheckpointReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketCheckpointReport(title string, items []*BasketCheckpoint, clockValue clock.Clock) *BasketCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &BasketCheckpointReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BasketCheckpointDesk moves basket checkpoints through their life cycle and keeps a journal of what it did.
type BasketCheckpointDesk struct {
	Store     BasketCheckpointStore
	Validator *BasketCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketCheckpointEngine
}

func (b *BasketCheckpointDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketCheckpointDesk) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket checkpoint %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketCheckpointStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (b *BasketCheckpointDesk) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketCheckpointStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (b *BasketCheckpointDesk) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket checkpoint %v not found", code)
	}
	result := b.Engine.Price(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketCheckpointDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewBasketCheckpointDesk(store BasketCheckpointStore, clockValue clock.Clock, flagsValue *flags.Registry) *BasketCheckpointDesk {
	return &BasketCheckpointDesk{
		Store:     store,
		Validator: DefaultBasketCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketCheckpointEngine(flagsValue),
	}
}

// BasketCheckpointBudgetFit counts how many amounts fit in a budget of 62991.0, in order.
func BasketCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62991.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBasketCheckpoint names the band a basket checkpoint score falls in.
func ClassifyBasketCheckpoint(score float64) string {
	if score < 5.6 {
		return "critical"
	}
	if score < 11.0 {
		return "elevated"
	}
	if score < 46.8 {
		return "ok"
	}
	if score < 66.5 {
		return "medium"
	}
	return "high"
}

// ProbeBasketCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeBasketCheckpoint() int {
	policy := retry.DefaultPolicy("basket-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BasketCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
