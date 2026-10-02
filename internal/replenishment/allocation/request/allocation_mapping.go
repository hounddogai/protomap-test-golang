package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationMappingStatus where a allocation mapping is in its life cycle.
type AllocationMappingStatus string

const (
	AllocationMappingStatusRequested AllocationMappingStatus = "requested"
	AllocationMappingStatusGranted   AllocationMappingStatus = "granted"
	AllocationMappingStatusRevoked   AllocationMappingStatus = "revoked"
	AllocationMappingStatusExpired   AllocationMappingStatus = "expired"
)

// AllocationMapping is one allocation mapping, with what the planners need to act on it.
type AllocationMapping struct {
	Code         string
	Title        string
	Country      string
	ContactEmail string
	Amount       float64
	Budget       float64
	Summary      string
	Checksum     string
	Active       bool
	Status       AllocationMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationMapping) IsTerminal() bool {
	switch a.Status {
	case AllocationMappingStatusExpired:
		return true
	}
	return false
}

func (a *AllocationMapping) CanMoveTo(next AllocationMappingStatus) bool {
	switch a.Status {
	case AllocationMappingStatusRequested:
		switch next {
		case AllocationMappingStatusGranted, AllocationMappingStatusExpired:
			return true
		}
		return false
	case AllocationMappingStatusGranted:
		switch next {
		case AllocationMappingStatusExpired:
			return true
		}
		return false
	case AllocationMappingStatusRevoked:
		switch next {
		case AllocationMappingStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationMapping) MoveTo(next AllocationMappingStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation mapping %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationMapping) Label() string {
	return fmt.Sprintf("%v %v", "allocation mapping", a.Code)
}

func (a *AllocationMapping) EffectiveExposure() float64 {
	return math.Round((a.Budget-a.Amount)*100) / 100
}

func (a *AllocationMapping) Copy() *AllocationMapping {
	return &AllocationMapping{
		Code:         a.Code,
		Title:        a.Title,
		Country:      a.Country,
		ContactEmail: a.ContactEmail,
		Amount:       a.Amount,
		Budget:       a.Budget,
		Summary:      a.Summary,
		Checksum:     a.Checksum,
		Active:       a.Active,
		Status:       a.Status,
	}
}

func (a *AllocationMapping) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAllocationMapping starts a allocation mapping in status requested.
func NewAllocationMapping(code string, title string) *AllocationMapping {
	return &AllocationMapping{
		Code:         code,
		Title:        title,
		Country:      "",
		ContactEmail: "",
		Amount:       0.0,
		Budget:       0.0,
		Summary:      "",
		Checksum:     "",
		Active:       false,
		Status:       AllocationMappingStatusRequested,
	}
}

// AllocationMappingRule is a rule a allocation mapping must pass. Check returns its problems, or none.
type AllocationMappingRule interface {
	Check(item *AllocationMapping) []string
}

type AllocationMappingRequiredCountryRule struct {
	Message string
}

var _ AllocationMappingRule = (*AllocationMappingRequiredCountryRule)(nil)

func (a *AllocationMappingRequiredCountryRule) Check(item *AllocationMapping) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationMappingContactEmailLengthRule struct {
	MaxLength int
}

var _ AllocationMappingRule = (*AllocationMappingContactEmailLengthRule)(nil)

func (a *AllocationMappingContactEmailLengthRule) Check(item *AllocationMapping) []string {
	size := len(item.ContactEmail)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationMappingBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationMappingRule = (*AllocationMappingBudgetRangeRule)(nil)

func (a *AllocationMappingBudgetRangeRule) Check(item *AllocationMapping) []string {
	value := item.Budget
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, a.Max))
	}
	return problems
}

// AllocationMappingValidator runs every rule of a allocation mapping.
type AllocationMappingValidator struct {
	Rules []AllocationMappingRule
}

func (a *AllocationMappingValidator) Validate(item *AllocationMapping) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationMappingValidator) RequireValid(item *AllocationMapping) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationMappingValidator) ValidateAll(items []*AllocationMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationMappingValidator() *AllocationMappingValidator {
	return &AllocationMappingValidator{
		Rules: []AllocationMappingRule{
			&AllocationMappingRequiredCountryRule{Message: "allocation mapping needs an entry"},
			&AllocationMappingContactEmailLengthRule{MaxLength: 32},
			&AllocationMappingBudgetRangeRule{Min: 3.3, Max: 4796.8},
		},
	}
}

// AllocationMappingStore keeps allocation mappings by code.
type AllocationMappingStore interface {
	Find(code string) (*AllocationMapping, bool)
	Save(item *AllocationMapping)
	Remove(code string) bool
	List() []*AllocationMapping
}

// MemoryAllocationMappingStore keeps records in memory, in the order they were first saved.
type MemoryAllocationMappingStore struct {
	Items map[string]*AllocationMapping
	Order []string
}

var _ AllocationMappingStore = (*MemoryAllocationMappingStore)(nil)

func (m *MemoryAllocationMappingStore) Find(code string) (*AllocationMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationMappingStore) Save(item *AllocationMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationMappingStore) Remove(code string) bool {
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

func (m *MemoryAllocationMappingStore) List() []*AllocationMapping {
	out := []*AllocationMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationMappingStore() AllocationMappingStore {
	return &MemoryAllocationMappingStore{Items: map[string]*AllocationMapping{}, Order: []string{}}
}

// CachedAllocationMappingStore serves reads from a short-lived cache in front of another store.
type CachedAllocationMappingStore struct {
	Inner  AllocationMappingStore
	Cache  *cache.TTLCache[*AllocationMapping]
	Hits   int
	Misses int
}

var _ AllocationMappingStore = (*CachedAllocationMappingStore)(nil)

func (c *CachedAllocationMappingStore) Find(code string) (*AllocationMapping, bool) {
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

func (c *CachedAllocationMappingStore) Save(item *AllocationMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationMappingStore) List() []*AllocationMapping {
	return c.Inner.List()
}

func NewCachedAllocationMappingStore(inner AllocationMappingStore, ttl int, clockValue clock.Clock) AllocationMappingStore {
	return &CachedAllocationMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationMapping](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationMappingQuery selects allocation mappings. Empty fields match all.
type AllocationMappingQuery struct {
	Country   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AllocationMappingQuery) Matches(item *AllocationMapping) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationMappingQuery) Apply(items []*AllocationMapping) []*AllocationMapping {
	matched := collections.Filter(items, func(candidate *AllocationMapping) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationMappings(store AllocationMappingStore, query *AllocationMappingQuery) []*AllocationMapping {
	return query.Apply(store.List())
}

// AllocationMappingReport totals of allocation mappings by country.
type AllocationMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationMappingReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationMappingReport(title string, items []*AllocationMapping, clockValue clock.Clock) *AllocationMappingReport {
	groups := collections.GroupBy(items, func(entry *AllocationMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AllocationMapping) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &AllocationMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AllocationMappingWorkflow moves allocation mappings through their life cycle and keeps a journal of what it
// did.
type AllocationMappingWorkflow struct {
	Store     AllocationMappingStore
	Validator *AllocationMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AllocationMappingWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationMappingWorkflow) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation mapping %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationMappingStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AllocationMappingWorkflow) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation mapping %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationMappingStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AllocationMappingWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAllocationMappingWorkflow(store AllocationMappingStore, clockValue clock.Clock) *AllocationMappingWorkflow {
	return &AllocationMappingWorkflow{
		Store:     store,
		Validator: DefaultAllocationMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeAllocationMappingCode puts a allocation mapping code in its canonical AM- form.
func NormalizeAllocationMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AM-") {
		return clean
	}
	return fmt.Sprintf("AM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAllocationMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeAllocationMapping runs the default retry policy against a probe that succeeds late.
func ProbeAllocationMapping() int {
	policy := retry.DefaultPolicy("allocation-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAllocationMapping names the band a allocation mapping score falls in.
func ClassifyAllocationMapping(score float64) string {
	if score < 8.6 {
		return "ok"
	}
	if score < 25.4 {
		return "high"
	}
	return "elevated"
}
