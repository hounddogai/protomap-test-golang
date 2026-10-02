package proposal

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

// UpliftAssignmentStatus where a uplift assignment is in its life cycle.
type UpliftAssignmentStatus string

const (
	UpliftAssignmentStatusPlanned    UpliftAssignmentStatus = "planned"
	UpliftAssignmentStatusScheduled  UpliftAssignmentStatus = "scheduled"
	UpliftAssignmentStatusInProgress UpliftAssignmentStatus = "in_progress"
	UpliftAssignmentStatusCompleted  UpliftAssignmentStatus = "completed"
	UpliftAssignmentStatusCancelled  UpliftAssignmentStatus = "cancelled"
)

// UpliftAssignment is one uplift assignment, with what the planners need to act on it.
type UpliftAssignment struct {
	Code         string
	Title        string
	ReorderPoint int
	OwnerID      string
	Discount     float64
	Country      string
	Status       UpliftAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftAssignment) IsTerminal() bool {
	switch u.Status {
	case UpliftAssignmentStatusCancelled:
		return true
	}
	return false
}

func (u *UpliftAssignment) CanMoveTo(next UpliftAssignmentStatus) bool {
	switch u.Status {
	case UpliftAssignmentStatusPlanned:
		switch next {
		case UpliftAssignmentStatusScheduled, UpliftAssignmentStatusInProgress:
			return true
		}
		return false
	case UpliftAssignmentStatusScheduled:
		return next == UpliftAssignmentStatusCompleted
	case UpliftAssignmentStatusInProgress:
		switch next {
		case UpliftAssignmentStatusCompleted:
			return true
		}
		return false
	case UpliftAssignmentStatusCompleted:
		return next == UpliftAssignmentStatusCancelled
	}
	return false
}

func (u *UpliftAssignment) MoveTo(next UpliftAssignmentStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift assignment %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftAssignment) Label() string {
	return fmt.Sprintf("%v %v", "uplift assignment", u.Code)
}

func (u *UpliftAssignment) ProjectedValue() float64 {
	return math.Round(float64(u.ReorderPoint)*u.Discount*100) / 100
}

func (u *UpliftAssignment) Copy() *UpliftAssignment {
	return &UpliftAssignment{
		Code:         u.Code,
		Title:        u.Title,
		ReorderPoint: u.ReorderPoint,
		OwnerID:      u.OwnerID,
		Discount:     u.Discount,
		Country:      u.Country,
		Status:       u.Status,
	}
}

func (u *UpliftAssignment) GroupKey() string {
	return text.Normalize(u.Country)
}

// NewUpliftAssignment starts a uplift assignment in status planned.
func NewUpliftAssignment(code string, title string) *UpliftAssignment {
	return &UpliftAssignment{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		OwnerID:      "",
		Discount:     0.0,
		Country:      "",
		Status:       UpliftAssignmentStatusPlanned,
	}
}

// UpliftAssignmentRule is a rule a uplift assignment must pass. Check returns its problems, or none.
type UpliftAssignmentRule interface {
	Check(item *UpliftAssignment) []string
}

type UpliftAssignmentOwnerIDLengthRule struct {
	MaxLength int
}

var _ UpliftAssignmentRule = (*UpliftAssignmentOwnerIDLengthRule)(nil)

func (u *UpliftAssignmentOwnerIDLengthRule) Check(item *UpliftAssignment) []string {
	size := len(item.OwnerID)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftAssignmentDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftAssignmentRule = (*UpliftAssignmentDiscountRangeRule)(nil)

func (u *UpliftAssignmentDiscountRangeRule) Check(item *UpliftAssignment) []string {
	value := item.Discount
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, u.Max))
	}
	return problems
}

type UpliftAssignmentRequiredTitleRule struct {
	Message string
}

var _ UpliftAssignmentRule = (*UpliftAssignmentRequiredTitleRule)(nil)

func (u *UpliftAssignmentRequiredTitleRule) Check(item *UpliftAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftAssignmentCodePrefixRule struct {
	Prefix string
}

var _ UpliftAssignmentRule = (*UpliftAssignmentCodePrefixRule)(nil)

func (u *UpliftAssignmentCodePrefixRule) Check(item *UpliftAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftAssignmentRequiredCountryRule struct {
	Message string
}

var _ UpliftAssignmentRule = (*UpliftAssignmentRequiredCountryRule)(nil)

func (u *UpliftAssignmentRequiredCountryRule) Check(item *UpliftAssignment) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftAssignmentReorderPointRangeRule struct {
	Min int
	Max int
}

var _ UpliftAssignmentRule = (*UpliftAssignmentReorderPointRangeRule)(nil)

func (u *UpliftAssignmentReorderPointRangeRule) Check(item *UpliftAssignment) []string {
	value := item.ReorderPoint
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

// UpliftAssignmentValidator runs every rule of a uplift assignment.
type UpliftAssignmentValidator struct {
	Rules []UpliftAssignmentRule
}

func (u *UpliftAssignmentValidator) Validate(item *UpliftAssignment) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftAssignmentValidator) RequireValid(item *UpliftAssignment) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftAssignmentValidator) ValidateAll(items []*UpliftAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftAssignmentValidator() *UpliftAssignmentValidator {
	return &UpliftAssignmentValidator{
		Rules: []UpliftAssignmentRule{
			&UpliftAssignmentOwnerIDLengthRule{MaxLength: 80},
			&UpliftAssignmentDiscountRangeRule{Min: 2.1, Max: 3664.3},
			&UpliftAssignmentRequiredTitleRule{Message: "uplift assignment needs a value"},
			&UpliftAssignmentCodePrefixRule{Prefix: "ACM"},
			&UpliftAssignmentRequiredCountryRule{Message: "uplift assignment needs a value"},
			&UpliftAssignmentReorderPointRangeRule{Min: 64, Max: 255},
		},
	}
}

// UpliftAssignmentStore keeps uplift assignments by code.
type UpliftAssignmentStore interface {
	Find(code string) (*UpliftAssignment, bool)
	Save(item *UpliftAssignment)
	Remove(code string) bool
	List() []*UpliftAssignment
}

// MemoryUpliftAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryUpliftAssignmentStore struct {
	Items map[string]*UpliftAssignment
	Order []string
}

var _ UpliftAssignmentStore = (*MemoryUpliftAssignmentStore)(nil)

func (m *MemoryUpliftAssignmentStore) Find(code string) (*UpliftAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftAssignmentStore) Save(item *UpliftAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftAssignmentStore) Remove(code string) bool {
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

func (m *MemoryUpliftAssignmentStore) List() []*UpliftAssignment {
	out := []*UpliftAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftAssignmentStore() UpliftAssignmentStore {
	return &MemoryUpliftAssignmentStore{Items: map[string]*UpliftAssignment{}, Order: []string{}}
}

// CachedUpliftAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedUpliftAssignmentStore struct {
	Inner  UpliftAssignmentStore
	Cache  *cache.TTLCache[*UpliftAssignment]
	Hits   int
	Misses int
}

var _ UpliftAssignmentStore = (*CachedUpliftAssignmentStore)(nil)

func (c *CachedUpliftAssignmentStore) Find(code string) (*UpliftAssignment, bool) {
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

func (c *CachedUpliftAssignmentStore) Save(item *UpliftAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftAssignmentStore) List() []*UpliftAssignment {
	return c.Inner.List()
}

func NewCachedUpliftAssignmentStore(inner UpliftAssignmentStore, ttl int, clockValue clock.Clock) UpliftAssignmentStore {
	return &CachedUpliftAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftAssignmentQuery selects uplift assignments. Empty fields match all.
type UpliftAssignmentQuery struct {
	Country         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (u *UpliftAssignmentQuery) Matches(item *UpliftAssignment) bool {
	if u.Country != "" && text.Normalize(item.Country) != text.Normalize(u.Country) {
		return false
	}
	if item.ReorderPoint < u.MinReorderPoint {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftAssignmentQuery) Apply(items []*UpliftAssignment) []*UpliftAssignment {
	matched := collections.Filter(items, func(candidate *UpliftAssignment) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftAssignments(store UpliftAssignmentStore, query *UpliftAssignmentQuery) []*UpliftAssignment {
	return query.Apply(store.List())
}

// UpliftAssignmentView how screens and exports show a uplift assignment.
type UpliftAssignmentView struct {
	Code             string
	Title            string
	ReorderPointText string
	OwnerIDText      string
	Discount         string
	Country          string
	StatusLabel      string
}

func ToUpliftAssignmentView(item *UpliftAssignment) *UpliftAssignmentView {
	return &UpliftAssignmentView{
		Code:             item.Code,
		Title:            text.Truncate(item.Title, 120),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		OwnerIDText:      item.OwnerID,
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Country:          text.Truncate(item.Country, 120),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftAssignmentViews(items []*UpliftAssignment) []*UpliftAssignmentView {
	views := []*UpliftAssignmentView{}
	for _, item := range items {
		views = append(views, ToUpliftAssignmentView(item))
	}
	return views
}

func SumUpliftAssignmentView(view *UpliftAssignmentView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedReorderPoint) + parsedDiscount, nil
}

// UpliftAssignmentReport totals of uplift assignments by country.
type UpliftAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftAssignmentReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftAssignmentReport(title string, items []*UpliftAssignment, clockValue clock.Clock) *UpliftAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &UpliftAssignmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// UpliftAssignmentCoordinator moves uplift assignments through their life cycle and keeps a journal of what
// it did.
type UpliftAssignmentCoordinator struct {
	Store     UpliftAssignmentStore
	Validator *UpliftAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (u *UpliftAssignmentCoordinator) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftAssignmentCoordinator) Advance(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift assignment %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftAssignmentStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (u *UpliftAssignmentCoordinator) Settle(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift assignment %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftAssignmentStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (u *UpliftAssignmentCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftAssignmentCoordinator(store UpliftAssignmentStore, clockValue clock.Clock) *UpliftAssignmentCoordinator {
	return &UpliftAssignmentCoordinator{
		Store:     store,
		Validator: DefaultUpliftAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeUpliftAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func UpliftAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// UpliftAssignmentBudgetFit counts how many amounts fit in a budget of 5990.0, in order.
func UpliftAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5990.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
