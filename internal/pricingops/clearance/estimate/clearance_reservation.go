package estimate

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

// ClearanceReservationStatus where a clearance reservation is in its life cycle.
type ClearanceReservationStatus string

const (
	ClearanceReservationStatusCreated   ClearanceReservationStatus = "created"
	ClearanceReservationStatusValidated ClearanceReservationStatus = "validated"
	ClearanceReservationStatusPublished ClearanceReservationStatus = "published"
	ClearanceReservationStatusRetired   ClearanceReservationStatus = "retired"
)

// ClearanceReservation is a clearance reservation. Its code is unique within a tenant.
type ClearanceReservation struct {
	Code        string
	Name        string
	Phone       string
	Aisle       string
	ExternalRef string
	Amount      float64
	Status      ClearanceReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceReservation) IsTerminal() bool {
	switch c.Status {
	case ClearanceReservationStatusRetired:
		return true
	}
	return false
}

func (c *ClearanceReservation) CanMoveTo(next ClearanceReservationStatus) bool {
	switch c.Status {
	case ClearanceReservationStatusCreated:
		switch next {
		case ClearanceReservationStatusPublished, ClearanceReservationStatusRetired:
			return true
		}
		return false
	case ClearanceReservationStatusValidated:
		return next == ClearanceReservationStatusPublished || next == ClearanceReservationStatusRetired
	case ClearanceReservationStatusPublished:
		return next == ClearanceReservationStatusRetired
	}
	return false
}

func (c *ClearanceReservation) MoveTo(next ClearanceReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceReservation) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *ClearanceReservation) MeasuredValue() float64 {
	return c.Amount
}

func (c *ClearanceReservation) Copy() *ClearanceReservation {
	return &ClearanceReservation{
		Code:        c.Code,
		Name:        c.Name,
		Phone:       c.Phone,
		Aisle:       c.Aisle,
		ExternalRef: c.ExternalRef,
		Amount:      c.Amount,
		Status:      c.Status,
	}
}

func (c *ClearanceReservation) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClearanceReservation starts a clearance reservation in status created.
func NewClearanceReservation(code string, name string) *ClearanceReservation {
	return &ClearanceReservation{
		Code:        code,
		Name:        name,
		Phone:       "",
		Aisle:       "",
		ExternalRef: "",
		Amount:      0.0,
		Status:      ClearanceReservationStatusCreated,
	}
}

// ClearanceReservationRule is a rule a clearance reservation must pass. Check returns its problems, or none.
type ClearanceReservationRule interface {
	Check(item *ClearanceReservation) []string
}

type ClearanceReservationNameLengthRule struct {
	MaxLength int
}

var _ ClearanceReservationRule = (*ClearanceReservationNameLengthRule)(nil)

func (c *ClearanceReservationNameLengthRule) Check(item *ClearanceReservation) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceReservationAllowedExternalRefRule struct {
	Allowed []string
}

var _ ClearanceReservationRule = (*ClearanceReservationAllowedExternalRefRule)(nil)

func (c *ClearanceReservationAllowedExternalRefRule) Check(item *ClearanceReservation) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is above maximum", item.ExternalRef)}
	}
	return []string{}
}

type ClearanceReservationRequiredCodeRule struct {
	Message string
}

var _ ClearanceReservationRule = (*ClearanceReservationRequiredCodeRule)(nil)

func (c *ClearanceReservationRequiredCodeRule) Check(item *ClearanceReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceReservationValidator runs every rule of a clearance reservation.
type ClearanceReservationValidator struct {
	Rules []ClearanceReservationRule
}

func (c *ClearanceReservationValidator) Validate(item *ClearanceReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceReservationValidator) RequireValid(item *ClearanceReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceReservationValidator) ValidateAll(items []*ClearanceReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceReservationValidator() *ClearanceReservationValidator {
	return &ClearanceReservationValidator{
		Rules: []ClearanceReservationRule{
			&ClearanceReservationNameLengthRule{MaxLength: 3600},
			&ClearanceReservationAllowedExternalRefRule{Allowed: []string{}},
			&ClearanceReservationRequiredCodeRule{Message: "clearance reservation needs this field"},
		},
	}
}

// ClearanceReservationStore keeps clearance reservations by code.
type ClearanceReservationStore interface {
	Find(code string) (*ClearanceReservation, bool)
	Save(item *ClearanceReservation)
	Remove(code string) bool
	List() []*ClearanceReservation
}

// MemoryClearanceReservationStore keeps records in memory, in the order they were first saved.
type MemoryClearanceReservationStore struct {
	Items map[string]*ClearanceReservation
	Order []string
}

var _ ClearanceReservationStore = (*MemoryClearanceReservationStore)(nil)

func (m *MemoryClearanceReservationStore) Find(code string) (*ClearanceReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceReservationStore) Save(item *ClearanceReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceReservationStore) Remove(code string) bool {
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

func (m *MemoryClearanceReservationStore) List() []*ClearanceReservation {
	out := []*ClearanceReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceReservationStore() ClearanceReservationStore {
	return &MemoryClearanceReservationStore{Items: map[string]*ClearanceReservation{}, Order: []string{}}
}

// CachedClearanceReservationStore serves reads from a short-lived cache in front of another store.
type CachedClearanceReservationStore struct {
	Inner  ClearanceReservationStore
	Cache  *cache.TTLCache[*ClearanceReservation]
	Hits   int
	Misses int
}

var _ ClearanceReservationStore = (*CachedClearanceReservationStore)(nil)

func (c *CachedClearanceReservationStore) Find(code string) (*ClearanceReservation, bool) {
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

func (c *CachedClearanceReservationStore) Save(item *ClearanceReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceReservationStore) List() []*ClearanceReservation {
	return c.Inner.List()
}

func NewCachedClearanceReservationStore(inner ClearanceReservationStore, ttl int, clockValue clock.Clock) ClearanceReservationStore {
	return &CachedClearanceReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceReservationQuery selects clearance reservations. Empty fields match all.
type ClearanceReservationQuery struct {
	Name      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *ClearanceReservationQuery) Matches(item *ClearanceReservation) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceReservationQuery) Apply(items []*ClearanceReservation) []*ClearanceReservation {
	matched := collections.Filter(items, func(candidate *ClearanceReservation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceReservations(store ClearanceReservationStore, query *ClearanceReservationQuery) []*ClearanceReservation {
	return query.Apply(store.List())
}

// ClearanceReservationFactor is one step of the clearance reservation calculation.
type ClearanceReservationFactor interface {
	Describe() string
	Adjust(item *ClearanceReservation, value float64) float64
}

type MinimumClearanceReservationAdjuster struct {
	Minimum float64
}

var _ ClearanceReservationFactor = (*MinimumClearanceReservationAdjuster)(nil)

func (m *MinimumClearanceReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearanceReservationAdjuster) Adjust(item *ClearanceReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapClearanceReservationAdjuster struct {
	Cap float64
}

var _ ClearanceReservationFactor = (*CapClearanceReservationAdjuster)(nil)

func (c *CapClearanceReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceReservationAdjuster) Adjust(item *ClearanceReservation, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingClearanceReservationAdjuster struct {
	Step float64
}

var _ ClearanceReservationFactor = (*RoundingClearanceReservationAdjuster)(nil)

func (r *RoundingClearanceReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceReservationAdjuster) Adjust(item *ClearanceReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ClearanceReservationEngine runs the clearance reservation steps in order and keeps a trace of each.
type ClearanceReservationEngine struct {
	Steps   []ClearanceReservationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceReservationEngine) Price(item *ClearanceReservation) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceReservationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceReservationEngine) EvaluateAll(items []*ClearanceReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClearanceReservationEngine() *ClearanceReservationEngine {
	return &ClearanceReservationEngine{
		Steps: []ClearanceReservationFactor{
			&MinimumClearanceReservationAdjuster{Minimum: 29.2},
			&CapClearanceReservationAdjuster{Cap: 13368.0},
			&RoundingClearanceReservationAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 7921.1,
	}
}

// ClearanceReservationReport totals of clearance reservations by name.
type ClearanceReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceReservationReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildClearanceReservationReport(title string, items []*ClearanceReservation, clockValue clock.Clock) *ClearanceReservationReport {
	groups := collections.GroupBy(items, func(entry *ClearanceReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceReservation) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeClearanceReservationCode puts a clearance reservation code in its canonical CR- form.
func NormalizeClearanceReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ClearanceReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ProbeClearanceReservation runs the default retry policy against a probe that succeeds late.
func ProbeClearanceReservation() int {
	policy := retry.DefaultPolicy("clearance-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
