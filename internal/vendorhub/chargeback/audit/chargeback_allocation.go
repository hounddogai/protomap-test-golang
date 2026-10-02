package audit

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackAllocationStatus where a chargeback allocation is in its life cycle.
type ChargebackAllocationStatus string

const (
	ChargebackAllocationStatusRequested ChargebackAllocationStatus = "requested"
	ChargebackAllocationStatusGranted   ChargebackAllocationStatus = "granted"
	ChargebackAllocationStatusRevoked   ChargebackAllocationStatus = "revoked"
	ChargebackAllocationStatusExpired   ChargebackAllocationStatus = "expired"
)

// ChargebackAllocation is the record of a chargeback allocation and its current status.
type ChargebackAllocation struct {
	Code      string
	Title     string
	Budget    float64
	CreatedAt int
	Priority  int
	Status    ChargebackAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackAllocation) IsTerminal() bool {
	switch c.Status {
	case ChargebackAllocationStatusExpired:
		return true
	}
	return false
}

func (c *ChargebackAllocation) CanMoveTo(next ChargebackAllocationStatus) bool {
	switch c.Status {
	case ChargebackAllocationStatusRequested:
		switch next {
		case ChargebackAllocationStatusGranted, ChargebackAllocationStatusExpired:
			return true
		}
		return false
	case ChargebackAllocationStatusGranted:
		return next == ChargebackAllocationStatusRevoked || next == ChargebackAllocationStatusExpired
	case ChargebackAllocationStatusRevoked:
		return next == ChargebackAllocationStatusExpired
	}
	return false
}

func (c *ChargebackAllocation) MoveTo(next ChargebackAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *ChargebackAllocation) WeightedTotal() float64 {
	return math.Round((float64(c.CreatedAt)-c.Budget)*100) / 100
}

func (c *ChargebackAllocation) Copy() *ChargebackAllocation {
	return &ChargebackAllocation{
		Code:      c.Code,
		Title:     c.Title,
		Budget:    c.Budget,
		CreatedAt: c.CreatedAt,
		Priority:  c.Priority,
		Status:    c.Status,
	}
}

func (c *ChargebackAllocation) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChargebackAllocation starts a chargeback allocation in status requested.
func NewChargebackAllocation(code string, title string) *ChargebackAllocation {
	return &ChargebackAllocation{
		Code:      code,
		Title:     title,
		Budget:    0.0,
		CreatedAt: 0,
		Priority:  0,
		Status:    ChargebackAllocationStatusRequested,
	}
}

// ChargebackAllocationRule is a rule a chargeback allocation must pass. Check returns its problems, or none.
type ChargebackAllocationRule interface {
	Check(item *ChargebackAllocation) []string
}

type ChargebackAllocationTitleLengthRule struct {
	MaxLength int
}

var _ ChargebackAllocationRule = (*ChargebackAllocationTitleLengthRule)(nil)

func (c *ChargebackAllocationTitleLengthRule) Check(item *ChargebackAllocation) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackAllocationRequiredTitleRule struct {
	Message string
}

var _ ChargebackAllocationRule = (*ChargebackAllocationRequiredTitleRule)(nil)

func (c *ChargebackAllocationRequiredTitleRule) Check(item *ChargebackAllocation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackAllocationCodePrefixRule struct {
	Prefix string
}

var _ ChargebackAllocationRule = (*ChargebackAllocationCodePrefixRule)(nil)

func (c *ChargebackAllocationCodePrefixRule) Check(item *ChargebackAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackAllocationAllowedCodeRule struct {
	Allowed []string
}

var _ ChargebackAllocationRule = (*ChargebackAllocationAllowedCodeRule)(nil)

func (c *ChargebackAllocationAllowedCodeRule) Check(item *ChargebackAllocation) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

// ChargebackAllocationValidator runs every rule of a chargeback allocation.
type ChargebackAllocationValidator struct {
	Rules []ChargebackAllocationRule
}

func (c *ChargebackAllocationValidator) Validate(item *ChargebackAllocation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChargebackAllocationValidator) RequireValid(item *ChargebackAllocation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackAllocationValidator) ValidateAll(items []*ChargebackAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackAllocationValidator() *ChargebackAllocationValidator {
	return &ChargebackAllocationValidator{
		Rules: []ChargebackAllocationRule{
			&ChargebackAllocationTitleLengthRule{MaxLength: 16},
			&ChargebackAllocationRequiredTitleRule{Message: "chargeback allocation needs an entry"},
			&ChargebackAllocationCodePrefixRule{Prefix: "X"},
			&ChargebackAllocationAllowedCodeRule{Allowed: []string{"seasonal", "capped"}},
		},
	}
}

// ChargebackAllocationStore keeps chargeback allocations by code.
type ChargebackAllocationStore interface {
	Find(code string) (*ChargebackAllocation, bool)
	Save(item *ChargebackAllocation)
	Remove(code string) bool
	List() []*ChargebackAllocation
}

// MemoryChargebackAllocationStore keeps records in memory, in the order they were first saved.
type MemoryChargebackAllocationStore struct {
	Items map[string]*ChargebackAllocation
	Order []string
}

var _ ChargebackAllocationStore = (*MemoryChargebackAllocationStore)(nil)

func (m *MemoryChargebackAllocationStore) Find(code string) (*ChargebackAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackAllocationStore) Save(item *ChargebackAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackAllocationStore) Remove(code string) bool {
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

func (m *MemoryChargebackAllocationStore) List() []*ChargebackAllocation {
	out := []*ChargebackAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackAllocationStore() ChargebackAllocationStore {
	return &MemoryChargebackAllocationStore{Items: map[string]*ChargebackAllocation{}, Order: []string{}}
}

// CachedChargebackAllocationStore serves reads from a short-lived cache in front of another store.
type CachedChargebackAllocationStore struct {
	Inner  ChargebackAllocationStore
	Cache  *cache.TTLCache[*ChargebackAllocation]
	Hits   int
	Misses int
}

var _ ChargebackAllocationStore = (*CachedChargebackAllocationStore)(nil)

func (c *CachedChargebackAllocationStore) Find(code string) (*ChargebackAllocation, bool) {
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

func (c *CachedChargebackAllocationStore) Save(item *ChargebackAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackAllocationStore) List() []*ChargebackAllocation {
	return c.Inner.List()
}

func NewCachedChargebackAllocationStore(inner ChargebackAllocationStore, ttl int, clockValue clock.Clock) ChargebackAllocationStore {
	return &CachedChargebackAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackAllocationQuery selects chargeback allocations. Empty fields match all.
type ChargebackAllocationQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (c *ChargebackAllocationQuery) Matches(item *ChargebackAllocation) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Priority < c.MinPriority {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackAllocationQuery) Apply(items []*ChargebackAllocation) []*ChargebackAllocation {
	matched := collections.Filter(items, func(candidate *ChargebackAllocation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackAllocations(store ChargebackAllocationStore, query *ChargebackAllocationQuery) []*ChargebackAllocation {
	return query.Apply(store.List())
}

// ChargebackAllocationView how screens and exports show a chargeback allocation.
type ChargebackAllocationView struct {
	Code         string
	Title        string
	Budget       string
	CreatedAt    string
	PriorityText string
	StatusLabel  string
}

func ToChargebackAllocationView(item *ChargebackAllocation) *ChargebackAllocationView {
	return &ChargebackAllocationView{
		Code:         text.Truncate(item.Code, 64),
		Title:        item.Title,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		PriorityText: strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackAllocationViews(items []*ChargebackAllocation) []*ChargebackAllocationView {
	views := []*ChargebackAllocationView{}
	for _, item := range items {
		views = append(views, ToChargebackAllocationView(item))
	}
	return views
}

func SumChargebackAllocationView(view *ChargebackAllocationView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedBudget + float64(parsedCreatedAt) + float64(parsedPriority), nil
}

// ChargebackAllocationReport totals of chargeback allocations by title.
type ChargebackAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackAllocationReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChargebackAllocationReport(title string, items []*ChargebackAllocation, clockValue clock.Clock) *ChargebackAllocationReport {
	groups := collections.GroupBy(items, func(entry *ChargebackAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChargebackAllocation) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ChargebackAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ChargebackAllocationDesk moves chargeback allocations through their life cycle and keeps a journal of what
// it did.
type ChargebackAllocationDesk struct {
	Store     ChargebackAllocationStore
	Validator *ChargebackAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ChargebackAllocationDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackAllocationDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback allocation %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackAllocationStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ChargebackAllocationDesk) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback allocation %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackAllocationStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ChargebackAllocationDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewChargebackAllocationDesk(store ChargebackAllocationStore, clockValue clock.Clock) *ChargebackAllocationDesk {
	return &ChargebackAllocationDesk{
		Store:     store,
		Validator: DefaultChargebackAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ChargebackAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ChargebackAllocationBudgetFit counts how many amounts fit in a budget of 21053.0, in order.
func ChargebackAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21053.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
