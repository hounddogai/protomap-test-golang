// Package budget holds the reconciliation budget records of ledgerops's reconciliation work, and the rules,
// stores, and calculations around them.
package budget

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

// ReconciliationBudgetStatus where a reconciliation budget is in its life cycle.
type ReconciliationBudgetStatus string

const (
	ReconciliationBudgetStatusRequested ReconciliationBudgetStatus = "requested"
	ReconciliationBudgetStatusGranted   ReconciliationBudgetStatus = "granted"
	ReconciliationBudgetStatusRevoked   ReconciliationBudgetStatus = "revoked"
	ReconciliationBudgetStatusExpired   ReconciliationBudgetStatus = "expired"
)

// ReconciliationBudget is a reconciliation budget as the reconciliation team keeps it.
type ReconciliationBudget struct {
	Code       string
	Label      string
	Attributes map[string]string
	Sequence   int
	Unit       string
	Retries    int
	Pinned     bool
	Attempts   int
	Name       string
	Aisle      string
	Status     ReconciliationBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationBudget) IsTerminal() bool {
	switch r.Status {
	case ReconciliationBudgetStatusExpired:
		return true
	}
	return false
}

func (r *ReconciliationBudget) CanMoveTo(next ReconciliationBudgetStatus) bool {
	switch r.Status {
	case ReconciliationBudgetStatusRequested:
		return next == ReconciliationBudgetStatusExpired
	case ReconciliationBudgetStatusGranted:
		return next == ReconciliationBudgetStatusRevoked
	case ReconciliationBudgetStatusRevoked:
		return next == ReconciliationBudgetStatusExpired
	}
	return false
}

func (r *ReconciliationBudget) MoveTo(next ReconciliationBudgetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation budget %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationBudget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *ReconciliationBudget) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *ReconciliationBudget) ProjectedVolume() float64 {
	return math.Round((float64(r.Sequence)+float64(r.Retries))*100) / 100
}

func (r *ReconciliationBudget) Copy() *ReconciliationBudget {
	return &ReconciliationBudget{
		Code:       r.Code,
		Label:      r.Label,
		Attributes: r.Attributes,
		Sequence:   r.Sequence,
		Unit:       r.Unit,
		Retries:    r.Retries,
		Pinned:     r.Pinned,
		Attempts:   r.Attempts,
		Name:       r.Name,
		Aisle:      r.Aisle,
		Status:     r.Status,
	}
}

func (r *ReconciliationBudget) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewReconciliationBudget starts a reconciliation budget in status requested.
func NewReconciliationBudget(code string, label string) *ReconciliationBudget {
	return &ReconciliationBudget{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		Sequence:   0,
		Unit:       "",
		Retries:    0,
		Pinned:     false,
		Attempts:   0,
		Name:       "",
		Aisle:      "",
		Status:     ReconciliationBudgetStatusRequested,
	}
}

// ReconciliationBudgetRule is a rule a reconciliation budget must pass. Check returns its problems, or none.
type ReconciliationBudgetRule interface {
	Check(item *ReconciliationBudget) []string
}

type ReconciliationBudgetRequiredLabelRule struct {
	Message string
}

var _ ReconciliationBudgetRule = (*ReconciliationBudgetRequiredLabelRule)(nil)

func (r *ReconciliationBudgetRequiredLabelRule) Check(item *ReconciliationBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationBudgetNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationBudgetRule = (*ReconciliationBudgetNameLengthRule)(nil)

func (r *ReconciliationBudgetNameLengthRule) Check(item *ReconciliationBudget) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationBudgetRequiredCodeRule struct {
	Message string
}

var _ ReconciliationBudgetRule = (*ReconciliationBudgetRequiredCodeRule)(nil)

func (r *ReconciliationBudgetRequiredCodeRule) Check(item *ReconciliationBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationBudgetCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationBudgetRule = (*ReconciliationBudgetCodePrefixRule)(nil)

func (r *ReconciliationBudgetCodePrefixRule) Check(item *ReconciliationBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// ReconciliationBudgetValidator runs every rule of a reconciliation budget.
type ReconciliationBudgetValidator struct {
	Rules []ReconciliationBudgetRule
}

func (r *ReconciliationBudgetValidator) Validate(item *ReconciliationBudget) []string {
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

func (r *ReconciliationBudgetValidator) RequireValid(item *ReconciliationBudget) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationBudgetValidator) ValidateAll(items []*ReconciliationBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationBudgetValidator() *ReconciliationBudgetValidator {
	return &ReconciliationBudgetValidator{
		Rules: []ReconciliationBudgetRule{
			&ReconciliationBudgetRequiredLabelRule{Message: "reconciliation budget needs an entry"},
			&ReconciliationBudgetNameLengthRule{MaxLength: 80},
			&ReconciliationBudgetRequiredCodeRule{Message: "reconciliation budget needs a value"},
			&ReconciliationBudgetCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ReconciliationBudgetStore keeps reconciliation budgets by code.
type ReconciliationBudgetStore interface {
	Find(code string) (*ReconciliationBudget, bool)
	Save(item *ReconciliationBudget)
	Remove(code string) bool
	List() []*ReconciliationBudget
}

// MemoryReconciliationBudgetStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationBudgetStore struct {
	Items map[string]*ReconciliationBudget
	Order []string
}

var _ ReconciliationBudgetStore = (*MemoryReconciliationBudgetStore)(nil)

func (m *MemoryReconciliationBudgetStore) Find(code string) (*ReconciliationBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationBudgetStore) Save(item *ReconciliationBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationBudgetStore) Remove(code string) bool {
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

func (m *MemoryReconciliationBudgetStore) List() []*ReconciliationBudget {
	out := []*ReconciliationBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationBudgetStore() ReconciliationBudgetStore {
	return &MemoryReconciliationBudgetStore{Items: map[string]*ReconciliationBudget{}, Order: []string{}}
}

// CachedReconciliationBudgetStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationBudgetStore struct {
	Inner  ReconciliationBudgetStore
	Cache  *cache.TTLCache[*ReconciliationBudget]
	Hits   int
	Misses int
}

var _ ReconciliationBudgetStore = (*CachedReconciliationBudgetStore)(nil)

func (c *CachedReconciliationBudgetStore) Find(code string) (*ReconciliationBudget, bool) {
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

func (c *CachedReconciliationBudgetStore) Save(item *ReconciliationBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationBudgetStore) List() []*ReconciliationBudget {
	return c.Inner.List()
}

func NewCachedReconciliationBudgetStore(inner ReconciliationBudgetStore, ttl int, clockValue clock.Clock) ReconciliationBudgetStore {
	return &CachedReconciliationBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationBudget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationBudgetQuery selects reconciliation budgets. Empty fields match all.
type ReconciliationBudgetQuery struct {
	Unit        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (r *ReconciliationBudgetQuery) Matches(item *ReconciliationBudget) bool {
	if r.Unit != "" && text.Normalize(item.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if item.Sequence < r.MinSequence {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationBudgetQuery) Apply(items []*ReconciliationBudget) []*ReconciliationBudget {
	matched := collections.Filter(items, func(candidate *ReconciliationBudget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationBudgets(store ReconciliationBudgetStore, query *ReconciliationBudgetQuery) []*ReconciliationBudget {
	return query.Apply(store.List())
}

// ReconciliationBudgetView how screens and exports show a reconciliation budget.
type ReconciliationBudgetView struct {
	Code        string
	LabelText   string
	Sequence    string
	UnitText    string
	Retries     string
	PinnedText  string
	Attempts    string
	Name        string
	Aisle       string
	StatusLabel string
}

func ToReconciliationBudgetView(item *ReconciliationBudget) *ReconciliationBudgetView {
	return &ReconciliationBudgetView{
		Code:        item.Code,
		LabelText:   item.Label,
		Sequence:    strconv.Itoa(item.Sequence),
		UnitText:    item.Unit,
		Retries:     strconv.Itoa(item.Retries),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		Attempts:    strconv.Itoa(item.Attempts),
		Name:        item.Name,
		Aisle:       item.Aisle,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationBudgetViews(items []*ReconciliationBudget) []*ReconciliationBudgetView {
	views := []*ReconciliationBudgetView{}
	for _, item := range items {
		views = append(views, ToReconciliationBudgetView(item))
	}
	return views
}

func SumReconciliationBudgetView(view *ReconciliationBudgetView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedSequence) + float64(parsedRetries) + float64(parsedAttempts), nil
}

// ReconciliationBudgetReport totals of reconciliation budgets by unit.
type ReconciliationBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationBudgetReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"unit", "count", "total", "share"})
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

func BuildReconciliationBudgetReport(title string, items []*ReconciliationBudget, clockValue clock.Clock) *ReconciliationBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &ReconciliationBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ReconciliationBudgetDesk moves reconciliation budgets through their life cycle and keeps a journal of what
// it did.
type ReconciliationBudgetDesk struct {
	Store     ReconciliationBudgetStore
	Validator *ReconciliationBudgetValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *ReconciliationBudgetDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationBudgetDesk) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation budget %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationBudgetStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (r *ReconciliationBudgetDesk) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation budget %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationBudgetStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (r *ReconciliationBudgetDesk) Scan(cutoff int) int {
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

func NewReconciliationBudgetDesk(store ReconciliationBudgetStore, clockValue clock.Clock) *ReconciliationBudgetDesk {
	return &ReconciliationBudgetDesk{
		Store:     store,
		Validator: DefaultReconciliationBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeReconciliationBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ReconciliationBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ReconciliationBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
