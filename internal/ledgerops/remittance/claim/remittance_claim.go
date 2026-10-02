// Package claim holds the remittance claim records of ledgerops's remittance work, and the rules, stores, and
// calculations around them.
package claim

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

// RemittanceClaimStatus where a remittance claim is in its life cycle.
type RemittanceClaimStatus string

const (
	RemittanceClaimStatusCreated   RemittanceClaimStatus = "created"
	RemittanceClaimStatusValidated RemittanceClaimStatus = "validated"
	RemittanceClaimStatusPublished RemittanceClaimStatus = "published"
	RemittanceClaimStatusRetired   RemittanceClaimStatus = "retired"
)

// RemittanceClaim is one remittance claim, with what the planners need to act on it.
type RemittanceClaim struct {
	Code         string
	Name         string
	Pinned       bool
	Title        string
	ExternalRef  string
	LeadTimeDays int
	TaxCode      string
	Currency     string
	Status       RemittanceClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceClaim) IsTerminal() bool {
	switch r.Status {
	case RemittanceClaimStatusRetired:
		return true
	}
	return false
}

func (r *RemittanceClaim) CanMoveTo(next RemittanceClaimStatus) bool {
	switch r.Status {
	case RemittanceClaimStatusCreated:
		return next == RemittanceClaimStatusPublished
	case RemittanceClaimStatusValidated:
		return next == RemittanceClaimStatusPublished || next == RemittanceClaimStatusRetired
	case RemittanceClaimStatusPublished:
		switch next {
		case RemittanceClaimStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceClaim) MoveTo(next RemittanceClaimStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance claim %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceClaim) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *RemittanceClaim) MeasuredValue() float64 {
	return float64(r.LeadTimeDays)
}

func (r *RemittanceClaim) Copy() *RemittanceClaim {
	return &RemittanceClaim{
		Code:         r.Code,
		Name:         r.Name,
		Pinned:       r.Pinned,
		Title:        r.Title,
		ExternalRef:  r.ExternalRef,
		LeadTimeDays: r.LeadTimeDays,
		TaxCode:      r.TaxCode,
		Currency:     r.Currency,
		Status:       r.Status,
	}
}

func (r *RemittanceClaim) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRemittanceClaim starts a remittance claim in status created.
func NewRemittanceClaim(code string, name string) *RemittanceClaim {
	return &RemittanceClaim{
		Code:         code,
		Name:         name,
		Pinned:       false,
		Title:        "",
		ExternalRef:  "",
		LeadTimeDays: 0,
		TaxCode:      "",
		Currency:     "",
		Status:       RemittanceClaimStatusCreated,
	}
}

// RemittanceClaimRule is a rule a remittance claim must pass. Check returns its problems, or none.
type RemittanceClaimRule interface {
	Check(item *RemittanceClaim) []string
}

type RemittanceClaimCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceClaimRule = (*RemittanceClaimCodeLengthRule)(nil)

func (r *RemittanceClaimCodeLengthRule) Check(item *RemittanceClaim) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceClaimLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ RemittanceClaimRule = (*RemittanceClaimLeadTimeDaysRangeRule)(nil)

func (r *RemittanceClaimLeadTimeDaysRangeRule) Check(item *RemittanceClaim) []string {
	value := item.LeadTimeDays
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceClaimTitleLengthRule struct {
	MaxLength int
}

var _ RemittanceClaimRule = (*RemittanceClaimTitleLengthRule)(nil)

func (r *RemittanceClaimTitleLengthRule) Check(item *RemittanceClaim) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceClaimRequiredNameRule struct {
	Message string
}

var _ RemittanceClaimRule = (*RemittanceClaimRequiredNameRule)(nil)

func (r *RemittanceClaimRequiredNameRule) Check(item *RemittanceClaim) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceClaimRequiredTitleRule struct {
	Message string
}

var _ RemittanceClaimRule = (*RemittanceClaimRequiredTitleRule)(nil)

func (r *RemittanceClaimRequiredTitleRule) Check(item *RemittanceClaim) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceClaimValidator runs every rule of a remittance claim.
type RemittanceClaimValidator struct {
	Rules []RemittanceClaimRule
}

func (r *RemittanceClaimValidator) Validate(item *RemittanceClaim) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RemittanceClaimValidator) RequireValid(item *RemittanceClaim) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceClaimValidator) ValidateAll(items []*RemittanceClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceClaimValidator() *RemittanceClaimValidator {
	return &RemittanceClaimValidator{
		Rules: []RemittanceClaimRule{
			&RemittanceClaimCodeLengthRule{MaxLength: 3600},
			&RemittanceClaimLeadTimeDaysRangeRule{Min: 32, Max: 255},
			&RemittanceClaimTitleLengthRule{MaxLength: 86400},
			&RemittanceClaimRequiredNameRule{Message: "remittance claim needs an entry"},
			&RemittanceClaimRequiredTitleRule{Message: "remittance claim needs a value"},
		},
	}
}

// RemittanceClaimStore keeps remittance claims by code.
type RemittanceClaimStore interface {
	Find(code string) (*RemittanceClaim, bool)
	Save(item *RemittanceClaim)
	Remove(code string) bool
	List() []*RemittanceClaim
}

// MemoryRemittanceClaimStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceClaimStore struct {
	Items map[string]*RemittanceClaim
	Order []string
}

var _ RemittanceClaimStore = (*MemoryRemittanceClaimStore)(nil)

func (m *MemoryRemittanceClaimStore) Find(code string) (*RemittanceClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceClaimStore) Save(item *RemittanceClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceClaimStore) Remove(code string) bool {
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

func (m *MemoryRemittanceClaimStore) List() []*RemittanceClaim {
	out := []*RemittanceClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceClaimStore() RemittanceClaimStore {
	return &MemoryRemittanceClaimStore{Items: map[string]*RemittanceClaim{}, Order: []string{}}
}

// CachedRemittanceClaimStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceClaimStore struct {
	Inner  RemittanceClaimStore
	Cache  *cache.TTLCache[*RemittanceClaim]
	Hits   int
	Misses int
}

var _ RemittanceClaimStore = (*CachedRemittanceClaimStore)(nil)

func (c *CachedRemittanceClaimStore) Find(code string) (*RemittanceClaim, bool) {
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

func (c *CachedRemittanceClaimStore) Save(item *RemittanceClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceClaimStore) List() []*RemittanceClaim {
	return c.Inner.List()
}

func NewCachedRemittanceClaimStore(inner RemittanceClaimStore, ttl int, clockValue clock.Clock) RemittanceClaimStore {
	return &CachedRemittanceClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceClaimQuery selects remittance claims. Empty fields match all.
type RemittanceClaimQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (r *RemittanceClaimQuery) Matches(item *RemittanceClaim) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.LeadTimeDays < r.MinLeadTimeDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceClaimQuery) Apply(items []*RemittanceClaim) []*RemittanceClaim {
	matched := collections.Filter(items, func(candidate *RemittanceClaim) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceClaims(store RemittanceClaimStore, query *RemittanceClaimQuery) []*RemittanceClaim {
	return query.Apply(store.List())
}

// RemittanceClaimReport totals of remittance claims by name.
type RemittanceClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceClaimReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceClaimReport(title string, items []*RemittanceClaim, clockValue clock.Clock) *RemittanceClaimReport {
	groups := collections.GroupBy(items, func(entry *RemittanceClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceClaim) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RemittanceClaimWorkflow moves remittance claims through their life cycle and keeps a journal of what it
// did.
type RemittanceClaimWorkflow struct {
	Store     RemittanceClaimStore
	Validator *RemittanceClaimValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RemittanceClaimWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceClaimWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance claim %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceClaimStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RemittanceClaimWorkflow) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance claim %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceClaimStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RemittanceClaimWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRemittanceClaimWorkflow(store RemittanceClaimStore, clockValue clock.Clock) *RemittanceClaimWorkflow {
	return &RemittanceClaimWorkflow{
		Store:     store,
		Validator: DefaultRemittanceClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeRemittanceClaimCode puts a remittance claim code in its canonical RC- form.
func NormalizeRemittanceClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RC-") {
		return clean
	}
	return fmt.Sprintf("RC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// RemittanceClaimBudgetFit counts how many amounts fit in a budget of 95393.0, in order.
func RemittanceClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95393.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
