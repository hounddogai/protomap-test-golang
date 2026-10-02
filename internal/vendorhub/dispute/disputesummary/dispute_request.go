package disputesummary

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

// DisputeRequestStatus where a dispute request is in its life cycle.
type DisputeRequestStatus string

const (
	DisputeRequestStatusCreated   DisputeRequestStatus = "created"
	DisputeRequestStatusValidated DisputeRequestStatus = "validated"
	DisputeRequestStatusPublished DisputeRequestStatus = "published"
	DisputeRequestStatusRetired   DisputeRequestStatus = "retired"
)

// DisputeRequest is one dispute request, with what the planners need to act on it.
type DisputeRequest struct {
	Code      string
	Title     string
	Score     float64
	Threshold float64
	TaxCode   string
	PromoCode string
	BatchSize int
	Status    DisputeRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeRequest) IsTerminal() bool {
	switch d.Status {
	case DisputeRequestStatusRetired:
		return true
	}
	return false
}

func (d *DisputeRequest) CanMoveTo(next DisputeRequestStatus) bool {
	switch d.Status {
	case DisputeRequestStatusCreated:
		return next == DisputeRequestStatusPublished
	case DisputeRequestStatusValidated:
		switch next {
		case DisputeRequestStatusPublished, DisputeRequestStatusRetired:
			return true
		}
		return false
	case DisputeRequestStatusPublished:
		switch next {
		case DisputeRequestStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeRequest) MoveTo(next DisputeRequestStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute request %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeRequest) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DisputeRequest) EffectiveTotal() float64 {
	return math.Round((float64(d.BatchSize)+d.Threshold)*100) / 100
}

func (d *DisputeRequest) Copy() *DisputeRequest {
	return &DisputeRequest{
		Code:      d.Code,
		Title:     d.Title,
		Score:     d.Score,
		Threshold: d.Threshold,
		TaxCode:   d.TaxCode,
		PromoCode: d.PromoCode,
		BatchSize: d.BatchSize,
		Status:    d.Status,
	}
}

func (d *DisputeRequest) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDisputeRequest starts a dispute request in status created.
func NewDisputeRequest(code string, title string) *DisputeRequest {
	return &DisputeRequest{
		Code:      code,
		Title:     title,
		Score:     0.0,
		Threshold: 0.0,
		TaxCode:   "",
		PromoCode: "",
		BatchSize: 0,
		Status:    DisputeRequestStatusCreated,
	}
}

// DisputeRequestRule is a rule a dispute request must pass. Check returns its problems, or none.
type DisputeRequestRule interface {
	Check(item *DisputeRequest) []string
}

type DisputeRequestAllowedTaxCodeRule struct {
	Allowed []string
}

var _ DisputeRequestRule = (*DisputeRequestAllowedTaxCodeRule)(nil)

func (d *DisputeRequestAllowedTaxCodeRule) Check(item *DisputeRequest) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is stale", item.TaxCode)}
	}
	return []string{}
}

type DisputeRequestRequiredTitleRule struct {
	Message string
}

var _ DisputeRequestRule = (*DisputeRequestRequiredTitleRule)(nil)

func (d *DisputeRequestRequiredTitleRule) Check(item *DisputeRequest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeRequestRequiredCodeRule struct {
	Message string
}

var _ DisputeRequestRule = (*DisputeRequestRequiredCodeRule)(nil)

func (d *DisputeRequestRequiredCodeRule) Check(item *DisputeRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeRequestValidator runs every rule of a dispute request.
type DisputeRequestValidator struct {
	Rules []DisputeRequestRule
}

func (d *DisputeRequestValidator) Validate(item *DisputeRequest) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeRequestValidator) RequireValid(item *DisputeRequest) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeRequestValidator) ValidateAll(items []*DisputeRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeRequestValidator() *DisputeRequestValidator {
	return &DisputeRequestValidator{
		Rules: []DisputeRequestRule{
			&DisputeRequestAllowedTaxCodeRule{Allowed: []string{"fallback", "batched"}},
			&DisputeRequestRequiredTitleRule{Message: "dispute request needs a value"},
			&DisputeRequestRequiredCodeRule{Message: "dispute request needs this field"},
		},
	}
}

// DisputeRequestStore keeps dispute requests by code.
type DisputeRequestStore interface {
	Find(code string) (*DisputeRequest, bool)
	Save(item *DisputeRequest)
	Remove(code string) bool
	List() []*DisputeRequest
}

// MemoryDisputeRequestStore keeps records in memory, in the order they were first saved.
type MemoryDisputeRequestStore struct {
	Items map[string]*DisputeRequest
	Order []string
}

var _ DisputeRequestStore = (*MemoryDisputeRequestStore)(nil)

func (m *MemoryDisputeRequestStore) Find(code string) (*DisputeRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeRequestStore) Save(item *DisputeRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeRequestStore) Remove(code string) bool {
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

func (m *MemoryDisputeRequestStore) List() []*DisputeRequest {
	out := []*DisputeRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeRequestStore() DisputeRequestStore {
	return &MemoryDisputeRequestStore{Items: map[string]*DisputeRequest{}, Order: []string{}}
}

// CachedDisputeRequestStore serves reads from a short-lived cache in front of another store.
type CachedDisputeRequestStore struct {
	Inner  DisputeRequestStore
	Cache  *cache.TTLCache[*DisputeRequest]
	Hits   int
	Misses int
}

var _ DisputeRequestStore = (*CachedDisputeRequestStore)(nil)

func (c *CachedDisputeRequestStore) Find(code string) (*DisputeRequest, bool) {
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

func (c *CachedDisputeRequestStore) Save(item *DisputeRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeRequestStore) List() []*DisputeRequest {
	return c.Inner.List()
}

func NewCachedDisputeRequestStore(inner DisputeRequestStore, ttl int, clockValue clock.Clock) DisputeRequestStore {
	return &CachedDisputeRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeRequest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeRequestQuery selects dispute requests. Empty fields match all.
type DisputeRequestQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (d *DisputeRequestQuery) Matches(item *DisputeRequest) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Score < d.MinScore {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeRequestQuery) Apply(items []*DisputeRequest) []*DisputeRequest {
	matched := collections.Filter(items, func(candidate *DisputeRequest) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeRequests(store DisputeRequestStore, query *DisputeRequestQuery) []*DisputeRequest {
	return query.Apply(store.List())
}

// DisputeRequestReport totals of dispute requests by title.
type DisputeRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeRequestReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDisputeRequestReport(title string, items []*DisputeRequest, clockValue clock.Clock) *DisputeRequestReport {
	groups := collections.GroupBy(items, func(entry *DisputeRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeRequest) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DisputeRequestDesk moves dispute requests through their life cycle and keeps a journal of what it did.
type DisputeRequestDesk struct {
	Store     DisputeRequestStore
	Validator *DisputeRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DisputeRequestDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeRequestDesk) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute request %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeRequestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DisputeRequestDesk) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute request %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeRequestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DisputeRequestDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDisputeRequestDesk(store DisputeRequestStore, clockValue clock.Clock) *DisputeRequestDesk {
	return &DisputeRequestDesk{
		Store:     store,
		Validator: DefaultDisputeRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// DisputeRequestBudgetFit counts how many amounts fit in a budget of 93559.0, in order.
func DisputeRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 93559.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DisputeRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
