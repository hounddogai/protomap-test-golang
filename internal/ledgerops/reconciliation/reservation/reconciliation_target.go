package reservation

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

// ReconciliationTargetStatus where a reconciliation target is in its life cycle.
type ReconciliationTargetStatus string

const (
	ReconciliationTargetStatusPlanned    ReconciliationTargetStatus = "planned"
	ReconciliationTargetStatusScheduled  ReconciliationTargetStatus = "scheduled"
	ReconciliationTargetStatusInProgress ReconciliationTargetStatus = "in_progress"
	ReconciliationTargetStatusCompleted  ReconciliationTargetStatus = "completed"
	ReconciliationTargetStatusCancelled  ReconciliationTargetStatus = "cancelled"
)

// ReconciliationTarget is the record of a reconciliation target and its current status.
type ReconciliationTarget struct {
	Code         string
	Title        string
	Phone        string
	Description  string
	Aisle        string
	ContactEmail string
	ReorderPoint int
	Status       ReconciliationTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationTarget) IsTerminal() bool {
	switch r.Status {
	case ReconciliationTargetStatusCancelled:
		return true
	}
	return false
}

func (r *ReconciliationTarget) CanMoveTo(next ReconciliationTargetStatus) bool {
	switch r.Status {
	case ReconciliationTargetStatusPlanned:
		switch next {
		case ReconciliationTargetStatusCompleted:
			return true
		}
		return false
	case ReconciliationTargetStatusScheduled:
		switch next {
		case ReconciliationTargetStatusCompleted:
			return true
		}
		return false
	case ReconciliationTargetStatusInProgress:
		switch next {
		case ReconciliationTargetStatusCompleted:
			return true
		}
		return false
	case ReconciliationTargetStatusCompleted:
		switch next {
		case ReconciliationTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationTarget) MoveTo(next ReconciliationTargetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation target %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationTarget) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *ReconciliationTarget) MeasuredValue() float64 {
	return float64(r.ReorderPoint)
}

func (r *ReconciliationTarget) Copy() *ReconciliationTarget {
	return &ReconciliationTarget{
		Code:         r.Code,
		Title:        r.Title,
		Phone:        r.Phone,
		Description:  r.Description,
		Aisle:        r.Aisle,
		ContactEmail: r.ContactEmail,
		ReorderPoint: r.ReorderPoint,
		Status:       r.Status,
	}
}

func (r *ReconciliationTarget) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewReconciliationTarget starts a reconciliation target in status planned.
func NewReconciliationTarget(code string, title string) *ReconciliationTarget {
	return &ReconciliationTarget{
		Code:         code,
		Title:        title,
		Phone:        "",
		Description:  "",
		Aisle:        "",
		ContactEmail: "",
		ReorderPoint: 0,
		Status:       ReconciliationTargetStatusPlanned,
	}
}

// ReconciliationTargetRule is a rule a reconciliation target must pass. Check returns its problems, or none.
type ReconciliationTargetRule interface {
	Check(item *ReconciliationTarget) []string
}

type ReconciliationTargetRequiredPhoneRule struct {
	Message string
}

var _ ReconciliationTargetRule = (*ReconciliationTargetRequiredPhoneRule)(nil)

func (r *ReconciliationTargetRequiredPhoneRule) Check(item *ReconciliationTarget) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationTargetRequiredTitleRule struct {
	Message string
}

var _ ReconciliationTargetRule = (*ReconciliationTargetRequiredTitleRule)(nil)

func (r *ReconciliationTargetRequiredTitleRule) Check(item *ReconciliationTarget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationTargetAllowedDescriptionRule struct {
	Allowed []string
}

var _ ReconciliationTargetRule = (*ReconciliationTargetAllowedDescriptionRule)(nil)

func (r *ReconciliationTargetAllowedDescriptionRule) Check(item *ReconciliationTarget) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is too long", item.Description)}
	}
	return []string{}
}

type ReconciliationTargetDescriptionLengthRule struct {
	MaxLength int
}

var _ ReconciliationTargetRule = (*ReconciliationTargetDescriptionLengthRule)(nil)

func (r *ReconciliationTargetDescriptionLengthRule) Check(item *ReconciliationTarget) []string {
	size := len(item.Description)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationTargetRequiredCodeRule struct {
	Message string
}

var _ ReconciliationTargetRule = (*ReconciliationTargetRequiredCodeRule)(nil)

func (r *ReconciliationTargetRequiredCodeRule) Check(item *ReconciliationTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationTargetValidator runs every rule of a reconciliation target.
type ReconciliationTargetValidator struct {
	Rules []ReconciliationTargetRule
}

func (r *ReconciliationTargetValidator) Validate(item *ReconciliationTarget) []string {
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

func (r *ReconciliationTargetValidator) RequireValid(item *ReconciliationTarget) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationTargetValidator) ValidateAll(items []*ReconciliationTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationTargetValidator() *ReconciliationTargetValidator {
	return &ReconciliationTargetValidator{
		Rules: []ReconciliationTargetRule{
			&ReconciliationTargetRequiredPhoneRule{Message: "reconciliation target needs an entry"},
			&ReconciliationTargetRequiredTitleRule{Message: "reconciliation target needs an entry"},
			&ReconciliationTargetAllowedDescriptionRule{Allowed: []string{"seasonal", "default"}},
			&ReconciliationTargetDescriptionLengthRule{MaxLength: 255},
			&ReconciliationTargetRequiredCodeRule{Message: "reconciliation target needs a value"},
		},
	}
}

// ReconciliationTargetStore keeps reconciliation targets by code.
type ReconciliationTargetStore interface {
	Find(code string) (*ReconciliationTarget, bool)
	Save(item *ReconciliationTarget)
	Remove(code string) bool
	List() []*ReconciliationTarget
}

// MemoryReconciliationTargetStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationTargetStore struct {
	Items map[string]*ReconciliationTarget
	Order []string
}

var _ ReconciliationTargetStore = (*MemoryReconciliationTargetStore)(nil)

func (m *MemoryReconciliationTargetStore) Find(code string) (*ReconciliationTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationTargetStore) Save(item *ReconciliationTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationTargetStore) Remove(code string) bool {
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

func (m *MemoryReconciliationTargetStore) List() []*ReconciliationTarget {
	out := []*ReconciliationTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationTargetStore() ReconciliationTargetStore {
	return &MemoryReconciliationTargetStore{Items: map[string]*ReconciliationTarget{}, Order: []string{}}
}

// CachedReconciliationTargetStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationTargetStore struct {
	Inner  ReconciliationTargetStore
	Cache  *cache.TTLCache[*ReconciliationTarget]
	Hits   int
	Misses int
}

var _ ReconciliationTargetStore = (*CachedReconciliationTargetStore)(nil)

func (c *CachedReconciliationTargetStore) Find(code string) (*ReconciliationTarget, bool) {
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

func (c *CachedReconciliationTargetStore) Save(item *ReconciliationTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationTargetStore) List() []*ReconciliationTarget {
	return c.Inner.List()
}

func NewCachedReconciliationTargetStore(inner ReconciliationTargetStore, ttl int, clockValue clock.Clock) ReconciliationTargetStore {
	return &CachedReconciliationTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationTargetQuery selects reconciliation targets. Empty fields match all.
type ReconciliationTargetQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (r *ReconciliationTargetQuery) Matches(item *ReconciliationTarget) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.ReorderPoint < r.MinReorderPoint {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationTargetQuery) Apply(items []*ReconciliationTarget) []*ReconciliationTarget {
	matched := collections.Filter(items, func(candidate *ReconciliationTarget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationTargets(store ReconciliationTargetStore, query *ReconciliationTargetQuery) []*ReconciliationTarget {
	return query.Apply(store.List())
}

// ReconciliationTargetReport totals of reconciliation targets by title.
type ReconciliationTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationTargetReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildReconciliationTargetReport(title string, items []*ReconciliationTarget, clockValue clock.Clock) *ReconciliationTargetReport {
	groups := collections.GroupBy(items, func(entry *ReconciliationTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ReconciliationTarget) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ReconciliationTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyReconciliationTarget names the band a reconciliation target score falls in.
func ClassifyReconciliationTarget(score float64) string {
	if score < 18.8 {
		return "ok"
	}
	if score < 31.8 {
		return "minimal"
	}
	if score < 36.2 {
		return "high"
	}
	return "medium"
}

func ReconciliationTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeReconciliationTargetCode puts a reconciliation target code in its canonical RT- form.
func NormalizeReconciliationTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RT-") {
		return clean
	}
	return fmt.Sprintf("RT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ReconciliationTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
