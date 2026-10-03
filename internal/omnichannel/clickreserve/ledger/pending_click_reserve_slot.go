package ledger

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingClickReserveSlotStatus where a pending click reserve slot is in its life cycle.
type PendingClickReserveSlotStatus string

const (
	PendingClickReserveSlotStatusOpen     PendingClickReserveSlotStatus = "open"
	PendingClickReserveSlotStatusInReview PendingClickReserveSlotStatus = "in_review"
	PendingClickReserveSlotStatusResolved PendingClickReserveSlotStatus = "resolved"
	PendingClickReserveSlotStatusReopened PendingClickReserveSlotStatus = "reopened"
	PendingClickReserveSlotStatusArchived PendingClickReserveSlotStatus = "archived"
)

// PendingClickReserveSlot is the record of a pending click reserve slot and its current status.
type PendingClickReserveSlot struct {
	Code     string
	Name     string
	Priority int
	Summary  string
	Label    string
	StoreID  string
	Minimum  float64
	Segment  string
	Currency string
	Revision int
	Status   PendingClickReserveSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingClickReserveSlot) IsTerminal() bool {
	switch p.Status {
	case PendingClickReserveSlotStatusArchived:
		return true
	}
	return false
}

func (p *PendingClickReserveSlot) CanMoveTo(next PendingClickReserveSlotStatus) bool {
	switch p.Status {
	case PendingClickReserveSlotStatusOpen:
		switch next {
		case PendingClickReserveSlotStatusResolved, PendingClickReserveSlotStatusReopened:
			return true
		}
		return false
	case PendingClickReserveSlotStatusInReview:
		return next == PendingClickReserveSlotStatusResolved || next == PendingClickReserveSlotStatusReopened
	case PendingClickReserveSlotStatusResolved:
		return next == PendingClickReserveSlotStatusArchived
	case PendingClickReserveSlotStatusReopened:
		return next == PendingClickReserveSlotStatusArchived
	}
	return false
}

func (p *PendingClickReserveSlot) MoveTo(next PendingClickReserveSlotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending click reserve slot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PendingClickReserveSlot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PendingClickReserveSlot) EffectiveTotal() float64 {
	return math.Round((float64(p.Priority)-float64(p.Revision))*100) / 100
}

func (p *PendingClickReserveSlot) Copy() *PendingClickReserveSlot {
	return &PendingClickReserveSlot{
		Code:     p.Code,
		Name:     p.Name,
		Priority: p.Priority,
		Summary:  p.Summary,
		Label:    p.Label,
		StoreID:  p.StoreID,
		Minimum:  p.Minimum,
		Segment:  p.Segment,
		Currency: p.Currency,
		Revision: p.Revision,
		Status:   p.Status,
	}
}

func (p *PendingClickReserveSlot) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPendingClickReserveSlot starts a pending click reserve slot in status open.
func NewPendingClickReserveSlot(code string, name string) *PendingClickReserveSlot {
	return &PendingClickReserveSlot{
		Code:     code,
		Name:     name,
		Priority: 0,
		Summary:  "",
		Label:    "",
		StoreID:  "",
		Minimum:  0.0,
		Segment:  "",
		Currency: "",
		Revision: 0,
		Status:   PendingClickReserveSlotStatusOpen,
	}
}

// PendingClickReserveSlotRule is a rule a pending click reserve slot must pass. Check returns its problems,
// or none.
type PendingClickReserveSlotRule interface {
	Check(item *PendingClickReserveSlot) []string
}

type PendingClickReserveSlotNameLengthRule struct {
	MaxLength int
}

var _ PendingClickReserveSlotRule = (*PendingClickReserveSlotNameLengthRule)(nil)

func (p *PendingClickReserveSlotNameLengthRule) Check(item *PendingClickReserveSlot) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingClickReserveSlotRequiredNameRule struct {
	Message string
}

var _ PendingClickReserveSlotRule = (*PendingClickReserveSlotRequiredNameRule)(nil)

func (p *PendingClickReserveSlotRequiredNameRule) Check(item *PendingClickReserveSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingClickReserveSlotCodeLengthRule struct {
	MaxLength int
}

var _ PendingClickReserveSlotRule = (*PendingClickReserveSlotCodeLengthRule)(nil)

func (p *PendingClickReserveSlotCodeLengthRule) Check(item *PendingClickReserveSlot) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingClickReserveSlotLabelLengthRule struct {
	MaxLength int
}

var _ PendingClickReserveSlotRule = (*PendingClickReserveSlotLabelLengthRule)(nil)

func (p *PendingClickReserveSlotLabelLengthRule) Check(item *PendingClickReserveSlot) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingClickReserveSlotRevisionRangeRule struct {
	Min int
	Max int
}

var _ PendingClickReserveSlotRule = (*PendingClickReserveSlotRevisionRangeRule)(nil)

func (p *PendingClickReserveSlotRevisionRangeRule) Check(item *PendingClickReserveSlot) []string {
	value := item.Revision
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PendingClickReserveSlotValidator runs every rule of a pending click reserve slot.
type PendingClickReserveSlotValidator struct {
	Rules []PendingClickReserveSlotRule
}

func (p *PendingClickReserveSlotValidator) Validate(item *PendingClickReserveSlot) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingClickReserveSlotValidator) RequireValid(item *PendingClickReserveSlot) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingClickReserveSlotValidator) ValidateAll(items []*PendingClickReserveSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingClickReserveSlotValidator() *PendingClickReserveSlotValidator {
	return &PendingClickReserveSlotValidator{
		Rules: []PendingClickReserveSlotRule{
			&PendingClickReserveSlotNameLengthRule{MaxLength: 1000},
			&PendingClickReserveSlotRequiredNameRule{Message: "pending click reserve slot needs a value"},
			&PendingClickReserveSlotCodeLengthRule{MaxLength: 80},
			&PendingClickReserveSlotLabelLengthRule{MaxLength: 80},
			&PendingClickReserveSlotRevisionRangeRule{Min: 16, Max: 80},
		},
	}
}

// PendingClickReserveSlotStore keeps pending click reserve slots by code.
type PendingClickReserveSlotStore interface {
	Find(code string) (*PendingClickReserveSlot, bool)
	Save(item *PendingClickReserveSlot)
	Remove(code string) bool
	List() []*PendingClickReserveSlot
}

// MemoryPendingClickReserveSlotStore keeps records in memory, in the order they were first saved.
type MemoryPendingClickReserveSlotStore struct {
	Items map[string]*PendingClickReserveSlot
	Order []string
}

var _ PendingClickReserveSlotStore = (*MemoryPendingClickReserveSlotStore)(nil)

func (m *MemoryPendingClickReserveSlotStore) Find(code string) (*PendingClickReserveSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingClickReserveSlotStore) Save(item *PendingClickReserveSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingClickReserveSlotStore) Remove(code string) bool {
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

func (m *MemoryPendingClickReserveSlotStore) List() []*PendingClickReserveSlot {
	out := []*PendingClickReserveSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingClickReserveSlotStore() PendingClickReserveSlotStore {
	return &MemoryPendingClickReserveSlotStore{Items: map[string]*PendingClickReserveSlot{}, Order: []string{}}
}

// CachedPendingClickReserveSlotStore serves reads from a short-lived cache in front of another store.
type CachedPendingClickReserveSlotStore struct {
	Inner  PendingClickReserveSlotStore
	Cache  *cache.TTLCache[*PendingClickReserveSlot]
	Hits   int
	Misses int
}

var _ PendingClickReserveSlotStore = (*CachedPendingClickReserveSlotStore)(nil)

func (c *CachedPendingClickReserveSlotStore) Find(code string) (*PendingClickReserveSlot, bool) {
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

func (c *CachedPendingClickReserveSlotStore) Save(item *PendingClickReserveSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingClickReserveSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingClickReserveSlotStore) List() []*PendingClickReserveSlot {
	return c.Inner.List()
}

func NewCachedPendingClickReserveSlotStore(inner PendingClickReserveSlotStore, ttl int, clockValue clock.Clock) PendingClickReserveSlotStore {
	return &CachedPendingClickReserveSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingClickReserveSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingClickReserveSlotQuery selects pending click reserve slots. Empty fields match all.
type PendingClickReserveSlotQuery struct {
	Segment     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (p *PendingClickReserveSlotQuery) Matches(item *PendingClickReserveSlot) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.Priority < p.MinPriority {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingClickReserveSlotQuery) Apply(items []*PendingClickReserveSlot) []*PendingClickReserveSlot {
	matched := collections.Filter(items, func(candidate *PendingClickReserveSlot) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingClickReserveSlots(store PendingClickReserveSlotStore, query *PendingClickReserveSlotQuery) []*PendingClickReserveSlot {
	return query.Apply(store.List())
}

func MergePendingClickReserveSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PendingClickReserveSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ClassifyPendingClickReserveSlot names the band a pending click reserve slot score falls in.
func ClassifyPendingClickReserveSlot(score float64) string {
	if score < 17.1 {
		return "medium"
	}
	if score < 21.6 {
		return "ok"
	}
	if score < 27.3 {
		return "critical"
	}
	return "low"
}

// ProbePendingClickReserveSlot runs the default retry policy against a probe that succeeds late.
func ProbePendingClickReserveSlot() int {
	policy := retry.DefaultPolicy("pending-click-reserve-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
