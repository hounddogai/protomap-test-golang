package slot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedVarianceSlotStatus where a weighted variance slot is in its life cycle.
type WeightedVarianceSlotStatus string

const (
	WeightedVarianceSlotStatusIdle     WeightedVarianceSlotStatus = "idle"
	WeightedVarianceSlotStatusWarming  WeightedVarianceSlotStatus = "warming"
	WeightedVarianceSlotStatusReady    WeightedVarianceSlotStatus = "ready"
	WeightedVarianceSlotStatusDraining WeightedVarianceSlotStatus = "draining"
	WeightedVarianceSlotStatusStopped  WeightedVarianceSlotStatus = "stopped"
)

// WeightedVarianceSlot is a weighted variance slot as the variance team keeps it.
type WeightedVarianceSlot struct {
	Code     string
	Name     string
	EndsAt   int
	Capacity int
	Tags     []string
	Limit    int
	OwnerID  string
	Version  int
	Checksum string
	Status   WeightedVarianceSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedVarianceSlot) IsTerminal() bool {
	switch w.Status {
	case WeightedVarianceSlotStatusStopped:
		return true
	}
	return false
}

func (w *WeightedVarianceSlot) CanMoveTo(next WeightedVarianceSlotStatus) bool {
	switch w.Status {
	case WeightedVarianceSlotStatusIdle:
		switch next {
		case WeightedVarianceSlotStatusDraining:
			return true
		}
		return false
	case WeightedVarianceSlotStatusWarming:
		switch next {
		case WeightedVarianceSlotStatusStopped:
			return true
		}
		return false
	case WeightedVarianceSlotStatusReady:
		switch next {
		case WeightedVarianceSlotStatusDraining, WeightedVarianceSlotStatusStopped:
			return true
		}
		return false
	case WeightedVarianceSlotStatusDraining:
		switch next {
		case WeightedVarianceSlotStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedVarianceSlot) MoveTo(next WeightedVarianceSlotStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted variance slot %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	w.Version += 1
	return nil
}

func (w *WeightedVarianceSlot) Label() string {
	return fmt.Sprintf("%v %v", "weighted variance slot", w.Code)
}

func (w *WeightedVarianceSlot) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WeightedVarianceSlot) EffectiveExposure() float64 {
	return math.Round((float64(w.Limit)+float64(w.Version))*100) / 100
}

func (w *WeightedVarianceSlot) Copy() *WeightedVarianceSlot {
	return &WeightedVarianceSlot{
		Code:     w.Code,
		Name:     w.Name,
		EndsAt:   w.EndsAt,
		Capacity: w.Capacity,
		Tags:     w.Tags,
		Limit:    w.Limit,
		OwnerID:  w.OwnerID,
		Version:  w.Version,
		Checksum: w.Checksum,
		Status:   w.Status,
	}
}

func (w *WeightedVarianceSlot) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedVarianceSlot starts a weighted variance slot in status idle.
func NewWeightedVarianceSlot(code string, name string) *WeightedVarianceSlot {
	return &WeightedVarianceSlot{
		Code:     code,
		Name:     name,
		EndsAt:   0,
		Capacity: 0,
		Tags:     []string{},
		Limit:    0,
		OwnerID:  "",
		Version:  0,
		Checksum: "",
		Status:   WeightedVarianceSlotStatusIdle,
	}
}

// WeightedVarianceSlotRule is a rule a weighted variance slot must pass. Check returns its problems, or none.
type WeightedVarianceSlotRule interface {
	Check(item *WeightedVarianceSlot) []string
}

type WeightedVarianceSlotRequiredOwnerIDRule struct {
	Message string
}

var _ WeightedVarianceSlotRule = (*WeightedVarianceSlotRequiredOwnerIDRule)(nil)

func (w *WeightedVarianceSlotRequiredOwnerIDRule) Check(item *WeightedVarianceSlot) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedVarianceSlotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ WeightedVarianceSlotRule = (*WeightedVarianceSlotTagsLimitRule)(nil)

func (w *WeightedVarianceSlotTagsLimitRule) Check(item *WeightedVarianceSlot) []string {
	problems := []string{}
	if len(item.Tags) > w.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), w.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(w.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type WeightedVarianceSlotCodeLengthRule struct {
	MaxLength int
}

var _ WeightedVarianceSlotRule = (*WeightedVarianceSlotCodeLengthRule)(nil)

func (w *WeightedVarianceSlotCodeLengthRule) Check(item *WeightedVarianceSlot) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedVarianceSlotRequiredNameRule struct {
	Message string
}

var _ WeightedVarianceSlotRule = (*WeightedVarianceSlotRequiredNameRule)(nil)

func (w *WeightedVarianceSlotRequiredNameRule) Check(item *WeightedVarianceSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedVarianceSlotValidator runs every rule of a weighted variance slot.
type WeightedVarianceSlotValidator struct {
	Rules []WeightedVarianceSlotRule
}

func (w *WeightedVarianceSlotValidator) Validate(item *WeightedVarianceSlot) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedVarianceSlotValidator) RequireValid(item *WeightedVarianceSlot) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedVarianceSlotValidator) ValidateAll(items []*WeightedVarianceSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedVarianceSlotValidator() *WeightedVarianceSlotValidator {
	return &WeightedVarianceSlotValidator{
		Rules: []WeightedVarianceSlotRule{
			&WeightedVarianceSlotRequiredOwnerIDRule{Message: "weighted variance slot needs a value"},
			&WeightedVarianceSlotTagsLimitRule{MaxCount: 120, Banned: []string{"batched"}},
			&WeightedVarianceSlotCodeLengthRule{MaxLength: 32},
			&WeightedVarianceSlotRequiredNameRule{Message: "weighted variance slot needs this field"},
		},
	}
}

// WeightedVarianceSlotStore keeps weighted variance slots by code.
type WeightedVarianceSlotStore interface {
	Find(code string) (*WeightedVarianceSlot, bool)
	Save(item *WeightedVarianceSlot)
	Remove(code string) bool
	List() []*WeightedVarianceSlot
}

// MemoryWeightedVarianceSlotStore keeps records in memory, in the order they were first saved.
type MemoryWeightedVarianceSlotStore struct {
	Items map[string]*WeightedVarianceSlot
	Order []string
}

var _ WeightedVarianceSlotStore = (*MemoryWeightedVarianceSlotStore)(nil)

func (m *MemoryWeightedVarianceSlotStore) Find(code string) (*WeightedVarianceSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedVarianceSlotStore) Save(item *WeightedVarianceSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedVarianceSlotStore) Remove(code string) bool {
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

func (m *MemoryWeightedVarianceSlotStore) List() []*WeightedVarianceSlot {
	out := []*WeightedVarianceSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedVarianceSlotStore() WeightedVarianceSlotStore {
	return &MemoryWeightedVarianceSlotStore{Items: map[string]*WeightedVarianceSlot{}, Order: []string{}}
}

// CachedWeightedVarianceSlotStore serves reads from a short-lived cache in front of another store.
type CachedWeightedVarianceSlotStore struct {
	Inner  WeightedVarianceSlotStore
	Cache  *cache.TTLCache[*WeightedVarianceSlot]
	Hits   int
	Misses int
}

var _ WeightedVarianceSlotStore = (*CachedWeightedVarianceSlotStore)(nil)

func (c *CachedWeightedVarianceSlotStore) Find(code string) (*WeightedVarianceSlot, bool) {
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

func (c *CachedWeightedVarianceSlotStore) Save(item *WeightedVarianceSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedVarianceSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedVarianceSlotStore) List() []*WeightedVarianceSlot {
	return c.Inner.List()
}

func NewCachedWeightedVarianceSlotStore(inner WeightedVarianceSlotStore, ttl int, clockValue clock.Clock) WeightedVarianceSlotStore {
	return &CachedWeightedVarianceSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedVarianceSlot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedVarianceSlotQuery selects weighted variance slots. Empty fields match all.
type WeightedVarianceSlotQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (w *WeightedVarianceSlotQuery) Matches(item *WeightedVarianceSlot) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.Version < w.MinVersion {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedVarianceSlotQuery) Apply(items []*WeightedVarianceSlot) []*WeightedVarianceSlot {
	matched := collections.Filter(items, func(candidate *WeightedVarianceSlot) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedVarianceSlots(store WeightedVarianceSlotStore, query *WeightedVarianceSlotQuery) []*WeightedVarianceSlot {
	return query.Apply(store.List())
}

// WeightedVarianceSlotReport totals of weighted variance slots by name.
type WeightedVarianceSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedVarianceSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedVarianceSlotReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedVarianceSlotReport(title string, items []*WeightedVarianceSlot, clockValue clock.Clock) *WeightedVarianceSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &WeightedVarianceSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedVarianceSlotService moves weighted variance slots through their life cycle and keeps a journal of
// what it did.
type WeightedVarianceSlotService struct {
	Store     WeightedVarianceSlotStore
	Validator *WeightedVarianceSlotValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedVarianceSlotService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedVarianceSlotService) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted variance slot %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedVarianceSlotStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (w *WeightedVarianceSlotService) Complete(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted variance slot %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedVarianceSlotStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (w *WeightedVarianceSlotService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedVarianceSlotService(store WeightedVarianceSlotStore, clockValue clock.Clock) *WeightedVarianceSlotService {
	return &WeightedVarianceSlotService{
		Store:     store,
		Validator: DefaultWeightedVarianceSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeWeightedVarianceSlot runs the default retry policy against a probe that succeeds late.
func ProbeWeightedVarianceSlot() int {
	policy := retry.DefaultPolicy("weighted-variance-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedVarianceSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
