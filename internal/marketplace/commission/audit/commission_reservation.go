package audit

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

// CommissionReservationStatus where a commission reservation is in its life cycle.
type CommissionReservationStatus string

const (
	CommissionReservationStatusRequested CommissionReservationStatus = "requested"
	CommissionReservationStatusGranted   CommissionReservationStatus = "granted"
	CommissionReservationStatusRevoked   CommissionReservationStatus = "revoked"
	CommissionReservationStatusExpired   CommissionReservationStatus = "expired"
)

// CommissionReservation is a commission reservation. Its code is unique within a tenant.
type CommissionReservation struct {
	Code       string
	Name       string
	Approved   bool
	Attempts   int
	BatchSize  int
	Minimum    float64
	WindowDays int
	Status     CommissionReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionReservation) IsTerminal() bool {
	switch c.Status {
	case CommissionReservationStatusExpired:
		return true
	}
	return false
}

func (c *CommissionReservation) CanMoveTo(next CommissionReservationStatus) bool {
	switch c.Status {
	case CommissionReservationStatusRequested:
		switch next {
		case CommissionReservationStatusGranted, CommissionReservationStatusRevoked:
			return true
		}
		return false
	case CommissionReservationStatusGranted:
		switch next {
		case CommissionReservationStatusRevoked, CommissionReservationStatusExpired:
			return true
		}
		return false
	case CommissionReservationStatusRevoked:
		switch next {
		case CommissionReservationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionReservation) MoveTo(next CommissionReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionReservation) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CommissionReservation) WeightedLoad() float64 {
	return math.Round((float64(c.WindowDays)-float64(c.Attempts))*100) / 100
}

func (c *CommissionReservation) Copy() *CommissionReservation {
	return &CommissionReservation{
		Code:       c.Code,
		Name:       c.Name,
		Approved:   c.Approved,
		Attempts:   c.Attempts,
		BatchSize:  c.BatchSize,
		Minimum:    c.Minimum,
		WindowDays: c.WindowDays,
		Status:     c.Status,
	}
}

func (c *CommissionReservation) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionReservation starts a commission reservation in status requested.
func NewCommissionReservation(code string, name string) *CommissionReservation {
	return &CommissionReservation{
		Code:       code,
		Name:       name,
		Approved:   false,
		Attempts:   0,
		BatchSize:  0,
		Minimum:    0.0,
		WindowDays: 0,
		Status:     CommissionReservationStatusRequested,
	}
}

// CommissionReservationRule is a rule a commission reservation must pass. Check returns its problems, or
// none.
type CommissionReservationRule interface {
	Check(item *CommissionReservation) []string
}

type CommissionReservationRequiredNameRule struct {
	Message string
}

var _ CommissionReservationRule = (*CommissionReservationRequiredNameRule)(nil)

func (c *CommissionReservationRequiredNameRule) Check(item *CommissionReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionReservationAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CommissionReservationRule = (*CommissionReservationAttemptsRangeRule)(nil)

func (c *CommissionReservationAttemptsRangeRule) Check(item *CommissionReservation) []string {
	value := item.Attempts
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionReservationMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionReservationRule = (*CommissionReservationMinimumRangeRule)(nil)

func (c *CommissionReservationMinimumRangeRule) Check(item *CommissionReservation) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionReservationNameLengthRule struct {
	MaxLength int
}

var _ CommissionReservationRule = (*CommissionReservationNameLengthRule)(nil)

func (c *CommissionReservationNameLengthRule) Check(item *CommissionReservation) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionReservationRequiredCodeRule struct {
	Message string
}

var _ CommissionReservationRule = (*CommissionReservationRequiredCodeRule)(nil)

func (c *CommissionReservationRequiredCodeRule) Check(item *CommissionReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionReservationValidator runs every rule of a commission reservation.
type CommissionReservationValidator struct {
	Rules []CommissionReservationRule
}

func (c *CommissionReservationValidator) Validate(item *CommissionReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionReservationValidator) RequireValid(item *CommissionReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionReservationValidator) ValidateAll(items []*CommissionReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionReservationValidator() *CommissionReservationValidator {
	return &CommissionReservationValidator{
		Rules: []CommissionReservationRule{
			&CommissionReservationRequiredNameRule{Message: "commission reservation needs this field"},
			&CommissionReservationAttemptsRangeRule{Min: 1000, Max: 86400},
			&CommissionReservationMinimumRangeRule{Min: 7.1, Max: 3798.5},
			&CommissionReservationNameLengthRule{MaxLength: 255},
			&CommissionReservationRequiredCodeRule{Message: "commission reservation needs this field"},
		},
	}
}

// CommissionReservationStore keeps commission reservations by code.
type CommissionReservationStore interface {
	Find(code string) (*CommissionReservation, bool)
	Save(item *CommissionReservation)
	Remove(code string) bool
	List() []*CommissionReservation
}

// MemoryCommissionReservationStore keeps records in memory, in the order they were first saved.
type MemoryCommissionReservationStore struct {
	Items map[string]*CommissionReservation
	Order []string
}

var _ CommissionReservationStore = (*MemoryCommissionReservationStore)(nil)

func (m *MemoryCommissionReservationStore) Find(code string) (*CommissionReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionReservationStore) Save(item *CommissionReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionReservationStore) Remove(code string) bool {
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

func (m *MemoryCommissionReservationStore) List() []*CommissionReservation {
	out := []*CommissionReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionReservationStore() CommissionReservationStore {
	return &MemoryCommissionReservationStore{Items: map[string]*CommissionReservation{}, Order: []string{}}
}

// CachedCommissionReservationStore serves reads from a short-lived cache in front of another store.
type CachedCommissionReservationStore struct {
	Inner  CommissionReservationStore
	Cache  *cache.TTLCache[*CommissionReservation]
	Hits   int
	Misses int
}

var _ CommissionReservationStore = (*CachedCommissionReservationStore)(nil)

func (c *CachedCommissionReservationStore) Find(code string) (*CommissionReservation, bool) {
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

func (c *CachedCommissionReservationStore) Save(item *CommissionReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionReservationStore) List() []*CommissionReservation {
	return c.Inner.List()
}

func NewCachedCommissionReservationStore(inner CommissionReservationStore, ttl int, clockValue clock.Clock) CommissionReservationStore {
	return &CachedCommissionReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionReservation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionReservationQuery selects commission reservations. Empty fields match all.
type CommissionReservationQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (c *CommissionReservationQuery) Matches(item *CommissionReservation) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Attempts < c.MinAttempts {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionReservationQuery) Apply(items []*CommissionReservation) []*CommissionReservation {
	matched := collections.Filter(items, func(candidate *CommissionReservation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionReservations(store CommissionReservationStore, query *CommissionReservationQuery) []*CommissionReservation {
	return query.Apply(store.List())
}

// CommissionReservationReport totals of commission reservations by name.
type CommissionReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionReservationReport) Render() string {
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

func BuildCommissionReservationReport(title string, items []*CommissionReservation, clockValue clock.Clock) *CommissionReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &CommissionReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CommissionReservationManager moves commission reservations through their life cycle and keeps a journal of
// what it did.
type CommissionReservationManager struct {
	Store     CommissionReservationStore
	Validator *CommissionReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CommissionReservationManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionReservationManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission reservation %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionReservationStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CommissionReservationManager) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission reservation %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionReservationStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CommissionReservationManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCommissionReservationManager(store CommissionReservationStore, clockValue clock.Clock) *CommissionReservationManager {
	return &CommissionReservationManager{
		Store:     store,
		Validator: DefaultCommissionReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCommissionReservation names the band a commission reservation score falls in.
func ClassifyCommissionReservation(score float64) string {
	if score < 20.0 {
		return "high"
	}
	if score < 65.8 {
		return "minimal"
	}
	return "critical"
}

// ProbeCommissionReservation runs the default retry policy against a probe that succeeds late.
func ProbeCommissionReservation() int {
	policy := retry.DefaultPolicy("commission-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CommissionReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
