// Package rollup holds the handover rollup records of storeops's handover work, and the rules, stores, and
// calculations around them.
package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverRollupStatus where a handover rollup is in its life cycle.
type HandoverRollupStatus string

const (
	HandoverRollupStatusPlanned    HandoverRollupStatus = "planned"
	HandoverRollupStatusScheduled  HandoverRollupStatus = "scheduled"
	HandoverRollupStatusInProgress HandoverRollupStatus = "in_progress"
	HandoverRollupStatusCompleted  HandoverRollupStatus = "completed"
	HandoverRollupStatusCancelled  HandoverRollupStatus = "cancelled"
)

// HandoverRollup is the record of a handover rollup and its current status.
type HandoverRollup struct {
	Code         string
	Name         string
	Revision     int
	BasketSize   int
	Notes        string
	Tags         []string
	Phone        string
	ContactEmail string
	Status       HandoverRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverRollup) IsTerminal() bool {
	switch h.Status {
	case HandoverRollupStatusCancelled:
		return true
	}
	return false
}

func (h *HandoverRollup) CanMoveTo(next HandoverRollupStatus) bool {
	switch h.Status {
	case HandoverRollupStatusPlanned:
		switch next {
		case HandoverRollupStatusCompleted:
			return true
		}
		return false
	case HandoverRollupStatusScheduled:
		return next == HandoverRollupStatusInProgress || next == HandoverRollupStatusCancelled
	case HandoverRollupStatusInProgress:
		return next == HandoverRollupStatusCompleted || next == HandoverRollupStatusCancelled
	case HandoverRollupStatusCompleted:
		return next == HandoverRollupStatusCancelled
	}
	return false
}

func (h *HandoverRollup) MoveTo(next HandoverRollupStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover rollup %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.Revision += 1
	return nil
}

func (h *HandoverRollup) Label() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Name)
}

func (h *HandoverRollup) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoverRollup) EffectiveVolume() float64 {
	return math.Round(float64(h.BasketSize)*float64(h.Revision)*100) / 100
}

func (h *HandoverRollup) Copy() *HandoverRollup {
	return &HandoverRollup{
		Code:         h.Code,
		Name:         h.Name,
		Revision:     h.Revision,
		BasketSize:   h.BasketSize,
		Notes:        h.Notes,
		Tags:         h.Tags,
		Phone:        h.Phone,
		ContactEmail: h.ContactEmail,
		Status:       h.Status,
	}
}

func (h *HandoverRollup) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoverRollup starts a handover rollup in status planned.
func NewHandoverRollup(code string, name string) *HandoverRollup {
	return &HandoverRollup{
		Code:         code,
		Name:         name,
		Revision:     0,
		BasketSize:   0,
		Notes:        "",
		Tags:         []string{},
		Phone:        "",
		ContactEmail: "",
		Status:       HandoverRollupStatusPlanned,
	}
}

// HandoverRollupRule is a rule a handover rollup must pass. Check returns its problems, or none.
type HandoverRollupRule interface {
	Check(item *HandoverRollup) []string
}

type HandoverRollupBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ HandoverRollupRule = (*HandoverRollupBasketSizeRangeRule)(nil)

func (h *HandoverRollupBasketSizeRangeRule) Check(item *HandoverRollup) []string {
	value := item.BasketSize
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverRollupNameLengthRule struct {
	MaxLength int
}

var _ HandoverRollupRule = (*HandoverRollupNameLengthRule)(nil)

func (h *HandoverRollupNameLengthRule) Check(item *HandoverRollup) []string {
	size := len(item.Name)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverRollupPhoneLengthRule struct {
	MaxLength int
}

var _ HandoverRollupRule = (*HandoverRollupPhoneLengthRule)(nil)

func (h *HandoverRollupPhoneLengthRule) Check(item *HandoverRollup) []string {
	size := len(item.Phone)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverRollupNotesLengthRule struct {
	MaxLength int
}

var _ HandoverRollupRule = (*HandoverRollupNotesLengthRule)(nil)

func (h *HandoverRollupNotesLengthRule) Check(item *HandoverRollup) []string {
	size := len(item.Notes)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverRollupRequiredNotesRule struct {
	Message string
}

var _ HandoverRollupRule = (*HandoverRollupRequiredNotesRule)(nil)

func (h *HandoverRollupRequiredNotesRule) Check(item *HandoverRollup) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverRollupRequiredPhoneRule struct {
	Message string
}

var _ HandoverRollupRule = (*HandoverRollupRequiredPhoneRule)(nil)

func (h *HandoverRollupRequiredPhoneRule) Check(item *HandoverRollup) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoverRollupValidator runs every rule of a handover rollup.
type HandoverRollupValidator struct {
	Rules []HandoverRollupRule
}

func (h *HandoverRollupValidator) Validate(item *HandoverRollup) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoverRollupValidator) RequireValid(item *HandoverRollup) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverRollupValidator) ValidateAll(items []*HandoverRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverRollupValidator() *HandoverRollupValidator {
	return &HandoverRollupValidator{
		Rules: []HandoverRollupRule{
			&HandoverRollupBasketSizeRangeRule{Min: 255, Max: 1000},
			&HandoverRollupNameLengthRule{MaxLength: 120},
			&HandoverRollupPhoneLengthRule{MaxLength: 120},
			&HandoverRollupNotesLengthRule{MaxLength: 16},
			&HandoverRollupRequiredNotesRule{Message: "handover rollup needs a value"},
			&HandoverRollupRequiredPhoneRule{Message: "handover rollup needs an entry"},
		},
	}
}

// HandoverRollupStore keeps handover rollups by code.
type HandoverRollupStore interface {
	Find(code string) (*HandoverRollup, bool)
	Save(item *HandoverRollup)
	Remove(code string) bool
	List() []*HandoverRollup
}

// MemoryHandoverRollupStore keeps records in memory, in the order they were first saved.
type MemoryHandoverRollupStore struct {
	Items map[string]*HandoverRollup
	Order []string
}

var _ HandoverRollupStore = (*MemoryHandoverRollupStore)(nil)

func (m *MemoryHandoverRollupStore) Find(code string) (*HandoverRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverRollupStore) Save(item *HandoverRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverRollupStore) Remove(code string) bool {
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

func (m *MemoryHandoverRollupStore) List() []*HandoverRollup {
	out := []*HandoverRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverRollupStore() HandoverRollupStore {
	return &MemoryHandoverRollupStore{Items: map[string]*HandoverRollup{}, Order: []string{}}
}

// CachedHandoverRollupStore serves reads from a short-lived cache in front of another store.
type CachedHandoverRollupStore struct {
	Inner  HandoverRollupStore
	Cache  *cache.TTLCache[*HandoverRollup]
	Hits   int
	Misses int
}

var _ HandoverRollupStore = (*CachedHandoverRollupStore)(nil)

func (c *CachedHandoverRollupStore) Find(code string) (*HandoverRollup, bool) {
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

func (c *CachedHandoverRollupStore) Save(item *HandoverRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverRollupStore) List() []*HandoverRollup {
	return c.Inner.List()
}

func NewCachedHandoverRollupStore(inner HandoverRollupStore, ttl int, clockValue clock.Clock) HandoverRollupStore {
	return &CachedHandoverRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverRollupQuery selects handover rollups. Empty fields match all.
type HandoverRollupQuery struct {
	Name          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (h *HandoverRollupQuery) Matches(item *HandoverRollup) bool {
	if h.Name != "" && text.Normalize(item.Name) != text.Normalize(h.Name) {
		return false
	}
	if item.BasketSize < h.MinBasketSize {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverRollupQuery) Apply(items []*HandoverRollup) []*HandoverRollup {
	matched := collections.Filter(items, func(candidate *HandoverRollup) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverRollups(store HandoverRollupStore, query *HandoverRollupQuery) []*HandoverRollup {
	return query.Apply(store.List())
}

// HandoverRollupReport totals of handover rollups by name.
type HandoverRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverRollupReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoverRollupReport(title string, items []*HandoverRollup, clockValue clock.Clock) *HandoverRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &HandoverRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverRollupCoordinator moves handover rollups through their life cycle and keeps a journal of what it
// did.
type HandoverRollupCoordinator struct {
	Store     HandoverRollupStore
	Validator *HandoverRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoverRollupCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverRollupCoordinator) Open(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover rollup %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverRollupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (h *HandoverRollupCoordinator) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover rollup %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverRollupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (h *HandoverRollupCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoverRollupCoordinator(store HandoverRollupStore, clockValue clock.Clock) *HandoverRollupCoordinator {
	return &HandoverRollupCoordinator{
		Store:     store,
		Validator: DefaultHandoverRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func HandoverRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeHandoverRollupCode puts a handover rollup code in its canonical HR- form.
func NormalizeHandoverRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HR-") {
		return clean
	}
	return fmt.Sprintf("HR-%v", strings.ReplaceAll(clean, " ", "-"))
}
