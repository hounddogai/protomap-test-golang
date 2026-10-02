package rebatebaseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingRebateBatchStatus where a pending rebate batch is in its life cycle.
type PendingRebateBatchStatus string

const (
	PendingRebateBatchStatusPlanned    PendingRebateBatchStatus = "planned"
	PendingRebateBatchStatusScheduled  PendingRebateBatchStatus = "scheduled"
	PendingRebateBatchStatusInProgress PendingRebateBatchStatus = "in_progress"
	PendingRebateBatchStatusCompleted  PendingRebateBatchStatus = "completed"
	PendingRebateBatchStatusCancelled  PendingRebateBatchStatus = "cancelled"
)

// PendingRebateBatch is the record of a pending rebate batch and its current status.
type PendingRebateBatch struct {
	Code         string
	Title        string
	Name         string
	Attempts     int
	ReorderPoint int
	StartsAt     int
	Discount     float64
	Checksum     string
	FloorValue   float64
	Status       PendingRebateBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingRebateBatch) IsTerminal() bool {
	switch p.Status {
	case PendingRebateBatchStatusCancelled:
		return true
	}
	return false
}

func (p *PendingRebateBatch) CanMoveTo(next PendingRebateBatchStatus) bool {
	switch p.Status {
	case PendingRebateBatchStatusPlanned:
		switch next {
		case PendingRebateBatchStatusInProgress:
			return true
		}
		return false
	case PendingRebateBatchStatusScheduled:
		switch next {
		case PendingRebateBatchStatusCancelled:
			return true
		}
		return false
	case PendingRebateBatchStatusInProgress:
		return next == PendingRebateBatchStatusCompleted || next == PendingRebateBatchStatusCancelled
	case PendingRebateBatchStatusCompleted:
		return next == PendingRebateBatchStatusCancelled
	}
	return false
}

func (p *PendingRebateBatch) MoveTo(next PendingRebateBatchStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending rebate batch %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PendingRebateBatch) Label() string {
	return fmt.Sprintf("%v %v", "pending rebate batch", p.Code)
}

func (p *PendingRebateBatch) NetValue() float64 {
	return math.Round(p.Discount*float64(p.Attempts)*100) / 100
}

func (p *PendingRebateBatch) Copy() *PendingRebateBatch {
	return &PendingRebateBatch{
		Code:         p.Code,
		Title:        p.Title,
		Name:         p.Name,
		Attempts:     p.Attempts,
		ReorderPoint: p.ReorderPoint,
		StartsAt:     p.StartsAt,
		Discount:     p.Discount,
		Checksum:     p.Checksum,
		FloorValue:   p.FloorValue,
		Status:       p.Status,
	}
}

func (p *PendingRebateBatch) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingRebateBatch starts a pending rebate batch in status planned.
func NewPendingRebateBatch(code string, title string) *PendingRebateBatch {
	return &PendingRebateBatch{
		Code:         code,
		Title:        title,
		Name:         "",
		Attempts:     0,
		ReorderPoint: 0,
		StartsAt:     0,
		Discount:     0.0,
		Checksum:     "",
		FloorValue:   0.0,
		Status:       PendingRebateBatchStatusPlanned,
	}
}

// PendingRebateBatchRule is a rule a pending rebate batch must pass. Check returns its problems, or none.
type PendingRebateBatchRule interface {
	Check(item *PendingRebateBatch) []string
}

type PendingRebateBatchRequiredChecksumRule struct {
	Message string
}

var _ PendingRebateBatchRule = (*PendingRebateBatchRequiredChecksumRule)(nil)

func (p *PendingRebateBatchRequiredChecksumRule) Check(item *PendingRebateBatch) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingRebateBatchReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PendingRebateBatchRule = (*PendingRebateBatchReorderPointRangeRule)(nil)

func (p *PendingRebateBatchReorderPointRangeRule) Check(item *PendingRebateBatch) []string {
	value := item.ReorderPoint
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingRebateBatchChecksumLengthRule struct {
	MaxLength int
}

var _ PendingRebateBatchRule = (*PendingRebateBatchChecksumLengthRule)(nil)

func (p *PendingRebateBatchChecksumLengthRule) Check(item *PendingRebateBatch) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRebateBatchCodeLengthRule struct {
	MaxLength int
}

var _ PendingRebateBatchRule = (*PendingRebateBatchCodeLengthRule)(nil)

func (p *PendingRebateBatchCodeLengthRule) Check(item *PendingRebateBatch) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRebateBatchStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PendingRebateBatchRule = (*PendingRebateBatchStartsAtRangeRule)(nil)

func (p *PendingRebateBatchStartsAtRangeRule) Check(item *PendingRebateBatch) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingRebateBatchAttemptsRangeRule struct {
	Min int
	Max int
}

var _ PendingRebateBatchRule = (*PendingRebateBatchAttemptsRangeRule)(nil)

func (p *PendingRebateBatchAttemptsRangeRule) Check(item *PendingRebateBatch) []string {
	value := item.Attempts
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, p.Max))
	}
	return problems
}

// PendingRebateBatchValidator runs every rule of a pending rebate batch.
type PendingRebateBatchValidator struct {
	Rules []PendingRebateBatchRule
}

func (p *PendingRebateBatchValidator) Validate(item *PendingRebateBatch) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingRebateBatchValidator) RequireValid(item *PendingRebateBatch) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingRebateBatchValidator) ValidateAll(items []*PendingRebateBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingRebateBatchValidator() *PendingRebateBatchValidator {
	return &PendingRebateBatchValidator{
		Rules: []PendingRebateBatchRule{
			&PendingRebateBatchRequiredChecksumRule{Message: "pending rebate batch needs an entry"},
			&PendingRebateBatchReorderPointRangeRule{Min: 80, Max: 80},
			&PendingRebateBatchChecksumLengthRule{MaxLength: 64},
			&PendingRebateBatchCodeLengthRule{MaxLength: 32},
			&PendingRebateBatchStartsAtRangeRule{Min: 32, Max: 3600},
			&PendingRebateBatchAttemptsRangeRule{Min: 64, Max: 120},
		},
	}
}

// PendingRebateBatchStore keeps pending rebate batches by code.
type PendingRebateBatchStore interface {
	Find(code string) (*PendingRebateBatch, bool)
	Save(item *PendingRebateBatch)
	Remove(code string) bool
	List() []*PendingRebateBatch
}

// MemoryPendingRebateBatchStore keeps records in memory, in the order they were first saved.
type MemoryPendingRebateBatchStore struct {
	Items map[string]*PendingRebateBatch
	Order []string
}

var _ PendingRebateBatchStore = (*MemoryPendingRebateBatchStore)(nil)

func (m *MemoryPendingRebateBatchStore) Find(code string) (*PendingRebateBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingRebateBatchStore) Save(item *PendingRebateBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingRebateBatchStore) Remove(code string) bool {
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

func (m *MemoryPendingRebateBatchStore) List() []*PendingRebateBatch {
	out := []*PendingRebateBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingRebateBatchStore() PendingRebateBatchStore {
	return &MemoryPendingRebateBatchStore{Items: map[string]*PendingRebateBatch{}, Order: []string{}}
}

// CachedPendingRebateBatchStore serves reads from a short-lived cache in front of another store.
type CachedPendingRebateBatchStore struct {
	Inner  PendingRebateBatchStore
	Cache  *cache.TTLCache[*PendingRebateBatch]
	Hits   int
	Misses int
}

var _ PendingRebateBatchStore = (*CachedPendingRebateBatchStore)(nil)

func (c *CachedPendingRebateBatchStore) Find(code string) (*PendingRebateBatch, bool) {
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

func (c *CachedPendingRebateBatchStore) Save(item *PendingRebateBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingRebateBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingRebateBatchStore) List() []*PendingRebateBatch {
	return c.Inner.List()
}

func NewCachedPendingRebateBatchStore(inner PendingRebateBatchStore, ttl int, clockValue clock.Clock) PendingRebateBatchStore {
	return &CachedPendingRebateBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingRebateBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingRebateBatchQuery selects pending rebate batches. Empty fields match all.
type PendingRebateBatchQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (p *PendingRebateBatchQuery) Matches(item *PendingRebateBatch) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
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

func (p *PendingRebateBatchQuery) Apply(items []*PendingRebateBatch) []*PendingRebateBatch {
	matched := collections.Filter(items, func(candidate *PendingRebateBatch) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingRebateBatches(store PendingRebateBatchStore, query *PendingRebateBatchQuery) []*PendingRebateBatch {
	return query.Apply(store.List())
}

// PendingRebateBatchView how screens and exports show a pending rebate batch.
type PendingRebateBatchView struct {
	Code         string
	Title        string
	Name         string
	Attempts     string
	ReorderPoint string
	StartsAt     string
	DiscountText string
	ChecksumText string
	FloorValue   string
	StatusLabel  string
}

func ToPendingRebateBatchView(item *PendingRebateBatch) *PendingRebateBatchView {
	return &PendingRebateBatchView{
		Code:         item.Code,
		Title:        item.Title,
		Name:         text.Truncate(item.Name, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StartsAt:     strconv.Itoa(item.StartsAt),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ChecksumText: item.Checksum,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingRebateBatchViews(items []*PendingRebateBatch) []*PendingRebateBatchView {
	views := []*PendingRebateBatchView{}
	for _, item := range items {
		views = append(views, ToPendingRebateBatchView(item))
	}
	return views
}

func SumPendingRebateBatchView(view *PendingRebateBatchView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedReorderPoint) + float64(parsedStartsAt), nil
}

// PendingRebateBatchWorkflow moves pending rebate batches through their life cycle and keeps a journal of
// what it did.
type PendingRebateBatchWorkflow struct {
	Store     PendingRebateBatchStore
	Validator *PendingRebateBatchValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PendingRebateBatchWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingRebateBatchWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending rebate batch %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingRebateBatchStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PendingRebateBatchWorkflow) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending rebate batch %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingRebateBatchStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PendingRebateBatchWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewPendingRebateBatchWorkflow(store PendingRebateBatchStore, clockValue clock.Clock) *PendingRebateBatchWorkflow {
	return &PendingRebateBatchWorkflow{
		Store:     store,
		Validator: DefaultPendingRebateBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PendingRebateBatchBudgetFit counts how many amounts fit in a budget of 78897.0, in order.
func PendingRebateBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78897.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePendingRebateBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
