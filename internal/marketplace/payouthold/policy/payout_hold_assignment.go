package policy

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

// PayoutHoldAssignmentStatus where a payout hold assignment is in its life cycle.
type PayoutHoldAssignmentStatus string

const (
	PayoutHoldAssignmentStatusDraft     PayoutHoldAssignmentStatus = "draft"
	PayoutHoldAssignmentStatusPending   PayoutHoldAssignmentStatus = "pending"
	PayoutHoldAssignmentStatusActive    PayoutHoldAssignmentStatus = "active"
	PayoutHoldAssignmentStatusSuspended PayoutHoldAssignmentStatus = "suspended"
	PayoutHoldAssignmentStatusClosed    PayoutHoldAssignmentStatus = "closed"
)

// PayoutHoldAssignment is one payout hold assignment, with what the planners need to act on it.
type PayoutHoldAssignment struct {
	Code         string
	Title        string
	UpdatedAt    int
	Minimum      float64
	ShelfCode    string
	Score        float64
	ReorderPoint int
	Status       PayoutHoldAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldAssignment) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldAssignmentStatusClosed:
		return true
	}
	return false
}

func (p *PayoutHoldAssignment) CanMoveTo(next PayoutHoldAssignmentStatus) bool {
	switch p.Status {
	case PayoutHoldAssignmentStatusDraft:
		switch next {
		case PayoutHoldAssignmentStatusSuspended:
			return true
		}
		return false
	case PayoutHoldAssignmentStatusPending:
		return next == PayoutHoldAssignmentStatusActive || next == PayoutHoldAssignmentStatusSuspended
	case PayoutHoldAssignmentStatusActive:
		switch next {
		case PayoutHoldAssignmentStatusSuspended, PayoutHoldAssignmentStatusClosed:
			return true
		}
		return false
	case PayoutHoldAssignmentStatusSuspended:
		return next == PayoutHoldAssignmentStatusClosed
	}
	return false
}

func (p *PayoutHoldAssignment) MoveTo(next PayoutHoldAssignmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold assignment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldAssignment) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PayoutHoldAssignment) NetVolume() float64 {
	return math.Round((float64(p.ReorderPoint)+float64(p.UpdatedAt))*100) / 100
}

func (p *PayoutHoldAssignment) Copy() *PayoutHoldAssignment {
	return &PayoutHoldAssignment{
		Code:         p.Code,
		Title:        p.Title,
		UpdatedAt:    p.UpdatedAt,
		Minimum:      p.Minimum,
		ShelfCode:    p.ShelfCode,
		Score:        p.Score,
		ReorderPoint: p.ReorderPoint,
		Status:       p.Status,
	}
}

func (p *PayoutHoldAssignment) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPayoutHoldAssignment starts a payout hold assignment in status draft.
func NewPayoutHoldAssignment(code string, title string) *PayoutHoldAssignment {
	return &PayoutHoldAssignment{
		Code:         code,
		Title:        title,
		UpdatedAt:    0,
		Minimum:      0.0,
		ShelfCode:    "",
		Score:        0.0,
		ReorderPoint: 0,
		Status:       PayoutHoldAssignmentStatusDraft,
	}
}

// PayoutHoldAssignmentRule is a rule a payout hold assignment must pass. Check returns its problems, or none.
type PayoutHoldAssignmentRule interface {
	Check(item *PayoutHoldAssignment) []string
}

type PayoutHoldAssignmentMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldAssignmentRule = (*PayoutHoldAssignmentMinimumRangeRule)(nil)

func (p *PayoutHoldAssignmentMinimumRangeRule) Check(item *PayoutHoldAssignment) []string {
	value := item.Minimum
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldAssignmentRule = (*PayoutHoldAssignmentCodeLengthRule)(nil)

func (p *PayoutHoldAssignmentCodeLengthRule) Check(item *PayoutHoldAssignment) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldAssignmentReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldAssignmentRule = (*PayoutHoldAssignmentReorderPointRangeRule)(nil)

func (p *PayoutHoldAssignmentReorderPointRangeRule) Check(item *PayoutHoldAssignment) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldAssignmentShelfCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldAssignmentRule = (*PayoutHoldAssignmentShelfCodeLengthRule)(nil)

func (p *PayoutHoldAssignmentShelfCodeLengthRule) Check(item *PayoutHoldAssignment) []string {
	size := len(item.ShelfCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldAssignmentRequiredShelfCodeRule struct {
	Message string
}

var _ PayoutHoldAssignmentRule = (*PayoutHoldAssignmentRequiredShelfCodeRule)(nil)

func (p *PayoutHoldAssignmentRequiredShelfCodeRule) Check(item *PayoutHoldAssignment) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldAssignmentValidator runs every rule of a payout hold assignment.
type PayoutHoldAssignmentValidator struct {
	Rules []PayoutHoldAssignmentRule
}

func (p *PayoutHoldAssignmentValidator) Validate(item *PayoutHoldAssignment) []string {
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

func (p *PayoutHoldAssignmentValidator) RequireValid(item *PayoutHoldAssignment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldAssignmentValidator) ValidateAll(items []*PayoutHoldAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldAssignmentValidator() *PayoutHoldAssignmentValidator {
	return &PayoutHoldAssignmentValidator{
		Rules: []PayoutHoldAssignmentRule{
			&PayoutHoldAssignmentMinimumRangeRule{Min: 6.5, Max: 2902.6},
			&PayoutHoldAssignmentCodeLengthRule{MaxLength: 1000},
			&PayoutHoldAssignmentReorderPointRangeRule{Min: 32, Max: 120},
			&PayoutHoldAssignmentShelfCodeLengthRule{MaxLength: 32},
			&PayoutHoldAssignmentRequiredShelfCodeRule{Message: "payout hold assignment needs an entry"},
		},
	}
}

// PayoutHoldAssignmentStore keeps payout hold assignments by code.
type PayoutHoldAssignmentStore interface {
	Find(code string) (*PayoutHoldAssignment, bool)
	Save(item *PayoutHoldAssignment)
	Remove(code string) bool
	List() []*PayoutHoldAssignment
}

// MemoryPayoutHoldAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldAssignmentStore struct {
	Items map[string]*PayoutHoldAssignment
	Order []string
}

var _ PayoutHoldAssignmentStore = (*MemoryPayoutHoldAssignmentStore)(nil)

func (m *MemoryPayoutHoldAssignmentStore) Find(code string) (*PayoutHoldAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldAssignmentStore) Save(item *PayoutHoldAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldAssignmentStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldAssignmentStore) List() []*PayoutHoldAssignment {
	out := []*PayoutHoldAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldAssignmentStore() PayoutHoldAssignmentStore {
	return &MemoryPayoutHoldAssignmentStore{Items: map[string]*PayoutHoldAssignment{}, Order: []string{}}
}

// CachedPayoutHoldAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldAssignmentStore struct {
	Inner  PayoutHoldAssignmentStore
	Cache  *cache.TTLCache[*PayoutHoldAssignment]
	Hits   int
	Misses int
}

var _ PayoutHoldAssignmentStore = (*CachedPayoutHoldAssignmentStore)(nil)

func (c *CachedPayoutHoldAssignmentStore) Find(code string) (*PayoutHoldAssignment, bool) {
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

func (c *CachedPayoutHoldAssignmentStore) Save(item *PayoutHoldAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldAssignmentStore) List() []*PayoutHoldAssignment {
	return c.Inner.List()
}

func NewCachedPayoutHoldAssignmentStore(inner PayoutHoldAssignmentStore, ttl int, clockValue clock.Clock) PayoutHoldAssignmentStore {
	return &CachedPayoutHoldAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldAssignmentQuery selects payout hold assignments. Empty fields match all.
type PayoutHoldAssignmentQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (p *PayoutHoldAssignmentQuery) Matches(item *PayoutHoldAssignment) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.ReorderPoint < p.MinReorderPoint {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldAssignmentQuery) Apply(items []*PayoutHoldAssignment) []*PayoutHoldAssignment {
	matched := collections.Filter(items, func(candidate *PayoutHoldAssignment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldAssignments(store PayoutHoldAssignmentStore, query *PayoutHoldAssignmentQuery) []*PayoutHoldAssignment {
	return query.Apply(store.List())
}

// PayoutHoldAssignmentReport totals of payout hold assignments by title.
type PayoutHoldAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldAssignmentReport) Render() string {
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

func BuildPayoutHoldAssignmentReport(title string, items []*PayoutHoldAssignment, clockValue clock.Clock) *PayoutHoldAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &PayoutHoldAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PayoutHoldAssignmentService moves payout hold assignments through their life cycle and keeps a journal of
// what it did.
type PayoutHoldAssignmentService struct {
	Store     PayoutHoldAssignmentStore
	Validator *PayoutHoldAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldAssignmentService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldAssignmentService) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold assignment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldAssignmentStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PayoutHoldAssignmentService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold assignment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldAssignmentStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PayoutHoldAssignmentService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewPayoutHoldAssignmentService(store PayoutHoldAssignmentStore, clockValue clock.Clock) *PayoutHoldAssignmentService {
	return &PayoutHoldAssignmentService{
		Store:     store,
		Validator: DefaultPayoutHoldAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePayoutHoldAssignment runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldAssignment() int {
	policyValue := retry.DefaultPolicy("payout-hold-assignment")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PayoutHoldAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func PayoutHoldAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
