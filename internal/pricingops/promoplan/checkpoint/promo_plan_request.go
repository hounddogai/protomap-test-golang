package checkpoint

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

// PromoPlanRequestStatus where a promo plan request is in its life cycle.
type PromoPlanRequestStatus string

const (
	PromoPlanRequestStatusPlanned    PromoPlanRequestStatus = "planned"
	PromoPlanRequestStatusScheduled  PromoPlanRequestStatus = "scheduled"
	PromoPlanRequestStatusInProgress PromoPlanRequestStatus = "in_progress"
	PromoPlanRequestStatusCompleted  PromoPlanRequestStatus = "completed"
	PromoPlanRequestStatusCancelled  PromoPlanRequestStatus = "cancelled"
)

// PromoPlanRequest is one promo plan request, with what the planners need to act on it.
type PromoPlanRequest struct {
	Code     string
	Name     string
	Title    string
	Ratio    float64
	Discount float64
	OwnerID  string
	Status   PromoPlanRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanRequest) IsTerminal() bool {
	switch p.Status {
	case PromoPlanRequestStatusCancelled:
		return true
	}
	return false
}

func (p *PromoPlanRequest) CanMoveTo(next PromoPlanRequestStatus) bool {
	switch p.Status {
	case PromoPlanRequestStatusPlanned:
		return next == PromoPlanRequestStatusInProgress
	case PromoPlanRequestStatusScheduled:
		return next == PromoPlanRequestStatusInProgress || next == PromoPlanRequestStatusCancelled
	case PromoPlanRequestStatusInProgress:
		switch next {
		case PromoPlanRequestStatusCancelled:
			return true
		}
		return false
	case PromoPlanRequestStatusCompleted:
		return next == PromoPlanRequestStatusCancelled
	}
	return false
}

func (p *PromoPlanRequest) MoveTo(next PromoPlanRequestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan request %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanRequest) Label() string {
	return fmt.Sprintf("%v %v", "promo plan request", p.Code)
}

func (p *PromoPlanRequest) AdjustedLoad() float64 {
	return math.Round((p.Discount+p.Ratio)*100) / 100
}

func (p *PromoPlanRequest) Copy() *PromoPlanRequest {
	return &PromoPlanRequest{
		Code:     p.Code,
		Name:     p.Name,
		Title:    p.Title,
		Ratio:    p.Ratio,
		Discount: p.Discount,
		OwnerID:  p.OwnerID,
		Status:   p.Status,
	}
}

func (p *PromoPlanRequest) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPromoPlanRequest starts a promo plan request in status planned.
func NewPromoPlanRequest(code string, name string) *PromoPlanRequest {
	return &PromoPlanRequest{
		Code:     code,
		Name:     name,
		Title:    "",
		Ratio:    0.0,
		Discount: 0.0,
		OwnerID:  "",
		Status:   PromoPlanRequestStatusPlanned,
	}
}

// PromoPlanRequestRule is a rule a promo plan request must pass. Check returns its problems, or none.
type PromoPlanRequestRule interface {
	Check(item *PromoPlanRequest) []string
}

type PromoPlanRequestTitleLengthRule struct {
	MaxLength int
}

var _ PromoPlanRequestRule = (*PromoPlanRequestTitleLengthRule)(nil)

func (p *PromoPlanRequestTitleLengthRule) Check(item *PromoPlanRequest) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanRequestRequiredCodeRule struct {
	Message string
}

var _ PromoPlanRequestRule = (*PromoPlanRequestRequiredCodeRule)(nil)

func (p *PromoPlanRequestRequiredCodeRule) Check(item *PromoPlanRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanRequestRequiredTitleRule struct {
	Message string
}

var _ PromoPlanRequestRule = (*PromoPlanRequestRequiredTitleRule)(nil)

func (p *PromoPlanRequestRequiredTitleRule) Check(item *PromoPlanRequest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanRequestOwnerIDLengthRule struct {
	MaxLength int
}

var _ PromoPlanRequestRule = (*PromoPlanRequestOwnerIDLengthRule)(nil)

func (p *PromoPlanRequestOwnerIDLengthRule) Check(item *PromoPlanRequest) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanRequestValidator runs every rule of a promo plan request.
type PromoPlanRequestValidator struct {
	Rules []PromoPlanRequestRule
}

func (p *PromoPlanRequestValidator) Validate(item *PromoPlanRequest) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanRequestValidator) RequireValid(item *PromoPlanRequest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanRequestValidator) ValidateAll(items []*PromoPlanRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanRequestValidator() *PromoPlanRequestValidator {
	return &PromoPlanRequestValidator{
		Rules: []PromoPlanRequestRule{
			&PromoPlanRequestTitleLengthRule{MaxLength: 120},
			&PromoPlanRequestRequiredCodeRule{Message: "promo plan request needs this field"},
			&PromoPlanRequestRequiredTitleRule{Message: "promo plan request needs this field"},
			&PromoPlanRequestOwnerIDLengthRule{MaxLength: 16},
		},
	}
}

// PromoPlanRequestStore keeps promo plan requests by code.
type PromoPlanRequestStore interface {
	Find(code string) (*PromoPlanRequest, bool)
	Save(item *PromoPlanRequest)
	Remove(code string) bool
	List() []*PromoPlanRequest
}

// MemoryPromoPlanRequestStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanRequestStore struct {
	Items map[string]*PromoPlanRequest
	Order []string
}

var _ PromoPlanRequestStore = (*MemoryPromoPlanRequestStore)(nil)

func (m *MemoryPromoPlanRequestStore) Find(code string) (*PromoPlanRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanRequestStore) Save(item *PromoPlanRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanRequestStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanRequestStore) List() []*PromoPlanRequest {
	out := []*PromoPlanRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanRequestStore() PromoPlanRequestStore {
	return &MemoryPromoPlanRequestStore{Items: map[string]*PromoPlanRequest{}, Order: []string{}}
}

// CachedPromoPlanRequestStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanRequestStore struct {
	Inner  PromoPlanRequestStore
	Cache  *cache.TTLCache[*PromoPlanRequest]
	Hits   int
	Misses int
}

var _ PromoPlanRequestStore = (*CachedPromoPlanRequestStore)(nil)

func (c *CachedPromoPlanRequestStore) Find(code string) (*PromoPlanRequest, bool) {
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

func (c *CachedPromoPlanRequestStore) Save(item *PromoPlanRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanRequestStore) List() []*PromoPlanRequest {
	return c.Inner.List()
}

func NewCachedPromoPlanRequestStore(inner PromoPlanRequestStore, ttl int, clockValue clock.Clock) PromoPlanRequestStore {
	return &CachedPromoPlanRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanRequest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanRequestQuery selects promo plan requests. Empty fields match all.
type PromoPlanRequestQuery struct {
	Name        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (p *PromoPlanRequestQuery) Matches(item *PromoPlanRequest) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Discount < p.MinDiscount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanRequestQuery) Apply(items []*PromoPlanRequest) []*PromoPlanRequest {
	matched := collections.Filter(items, func(candidate *PromoPlanRequest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanRequests(store PromoPlanRequestStore, query *PromoPlanRequestQuery) []*PromoPlanRequest {
	return query.Apply(store.List())
}

// PromoPlanRequestReport totals of promo plan requests by name.
type PromoPlanRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanRequestReport) Render() string {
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

func BuildPromoPlanRequestReport(title string, items []*PromoPlanRequest, clockValue clock.Clock) *PromoPlanRequestReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanRequest) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanRequestWorkflow moves promo plan requests through their life cycle and keeps a journal of what it
// did.
type PromoPlanRequestWorkflow struct {
	Store     PromoPlanRequestStore
	Validator *PromoPlanRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PromoPlanRequestWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanRequestWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan request %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanRequestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PromoPlanRequestWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan request %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanRequestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PromoPlanRequestWorkflow) Audit(cutoff int) int {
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

func NewPromoPlanRequestWorkflow(store PromoPlanRequestStore, clockValue clock.Clock) *PromoPlanRequestWorkflow {
	return &PromoPlanRequestWorkflow{
		Store:     store,
		Validator: DefaultPromoPlanRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PromoPlanRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizePromoPlanRequestCode puts a promo plan request code in its canonical PPR- form.
func NormalizePromoPlanRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPR-") {
		return clean
	}
	return fmt.Sprintf("PPR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PromoPlanRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
