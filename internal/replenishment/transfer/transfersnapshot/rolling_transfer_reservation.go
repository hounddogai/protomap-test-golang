package transfersnapshot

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

// RollingTransferReservationStatus where a rolling transfer reservation is in its life cycle.
type RollingTransferReservationStatus string

const (
	RollingTransferReservationStatusNew     RollingTransferReservationStatus = "new"
	RollingTransferReservationStatusQueued  RollingTransferReservationStatus = "queued"
	RollingTransferReservationStatusRunning RollingTransferReservationStatus = "running"
	RollingTransferReservationStatusDone    RollingTransferReservationStatus = "done"
	RollingTransferReservationStatusFailed  RollingTransferReservationStatus = "failed"
)

// RollingTransferReservation is a rolling transfer reservation as the transfer team keeps it.
type RollingTransferReservation struct {
	Code      string
	Name      string
	Minimum   float64
	Priority  int
	CreatedAt int
	Timezone  string
	Sequence  int
	Weight    float64
	PackSize  int
	Aisle     string
	Status    RollingTransferReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingTransferReservation) IsTerminal() bool {
	switch r.Status {
	case RollingTransferReservationStatusFailed:
		return true
	}
	return false
}

func (r *RollingTransferReservation) CanMoveTo(next RollingTransferReservationStatus) bool {
	switch r.Status {
	case RollingTransferReservationStatusNew:
		switch next {
		case RollingTransferReservationStatusFailed:
			return true
		}
		return false
	case RollingTransferReservationStatusQueued:
		return next == RollingTransferReservationStatusDone || next == RollingTransferReservationStatusFailed
	case RollingTransferReservationStatusRunning:
		switch next {
		case RollingTransferReservationStatusDone:
			return true
		}
		return false
	case RollingTransferReservationStatusDone:
		return next == RollingTransferReservationStatusFailed
	}
	return false
}

func (r *RollingTransferReservation) MoveTo(next RollingTransferReservationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling transfer reservation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RollingTransferReservation) Label() string {
	return fmt.Sprintf("%v %v", "rolling transfer reservation", r.Code)
}

func (r *RollingTransferReservation) AdjustedExposure() float64 {
	return math.Round((r.Weight-float64(r.PackSize))*100) / 100
}

func (r *RollingTransferReservation) Copy() *RollingTransferReservation {
	return &RollingTransferReservation{
		Code:      r.Code,
		Name:      r.Name,
		Minimum:   r.Minimum,
		Priority:  r.Priority,
		CreatedAt: r.CreatedAt,
		Timezone:  r.Timezone,
		Sequence:  r.Sequence,
		Weight:    r.Weight,
		PackSize:  r.PackSize,
		Aisle:     r.Aisle,
		Status:    r.Status,
	}
}

func (r *RollingTransferReservation) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingTransferReservation starts a rolling transfer reservation in status new.
func NewRollingTransferReservation(code string, name string) *RollingTransferReservation {
	return &RollingTransferReservation{
		Code:      code,
		Name:      name,
		Minimum:   0.0,
		Priority:  0,
		CreatedAt: 0,
		Timezone:  "",
		Sequence:  0,
		Weight:    0.0,
		PackSize:  0,
		Aisle:     "",
		Status:    RollingTransferReservationStatusNew,
	}
}

// RollingTransferReservationRule is a rule a rolling transfer reservation must pass. Check returns its
// problems, or none.
type RollingTransferReservationRule interface {
	Check(item *RollingTransferReservation) []string
}

type RollingTransferReservationMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ RollingTransferReservationRule = (*RollingTransferReservationMinimumRangeRule)(nil)

func (r *RollingTransferReservationMinimumRangeRule) Check(item *RollingTransferReservation) []string {
	value := item.Minimum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingTransferReservationRequiredAisleRule struct {
	Message string
}

var _ RollingTransferReservationRule = (*RollingTransferReservationRequiredAisleRule)(nil)

func (r *RollingTransferReservationRequiredAisleRule) Check(item *RollingTransferReservation) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingTransferReservationCodePrefixRule struct {
	Prefix string
}

var _ RollingTransferReservationRule = (*RollingTransferReservationCodePrefixRule)(nil)

func (r *RollingTransferReservationCodePrefixRule) Check(item *RollingTransferReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingTransferReservationCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ RollingTransferReservationRule = (*RollingTransferReservationCreatedAtRangeRule)(nil)

func (r *RollingTransferReservationCreatedAtRangeRule) Check(item *RollingTransferReservation) []string {
	value := item.CreatedAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingTransferReservationPriorityRangeRule struct {
	Min int
	Max int
}

var _ RollingTransferReservationRule = (*RollingTransferReservationPriorityRangeRule)(nil)

func (r *RollingTransferReservationPriorityRangeRule) Check(item *RollingTransferReservation) []string {
	value := item.Priority
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, r.Max))
	}
	return problems
}

// RollingTransferReservationValidator runs every rule of a rolling transfer reservation.
type RollingTransferReservationValidator struct {
	Rules []RollingTransferReservationRule
}

func (r *RollingTransferReservationValidator) Validate(item *RollingTransferReservation) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingTransferReservationValidator) RequireValid(item *RollingTransferReservation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingTransferReservationValidator) ValidateAll(items []*RollingTransferReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingTransferReservationValidator() *RollingTransferReservationValidator {
	return &RollingTransferReservationValidator{
		Rules: []RollingTransferReservationRule{
			&RollingTransferReservationMinimumRangeRule{Min: 7.8, Max: 2827.9},
			&RollingTransferReservationRequiredAisleRule{Message: "rolling transfer reservation needs a value"},
			&RollingTransferReservationCodePrefixRule{Prefix: "ACM"},
			&RollingTransferReservationCreatedAtRangeRule{Min: 32, Max: 3600},
			&RollingTransferReservationPriorityRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// RollingTransferReservationStore keeps rolling transfer reservations by code.
type RollingTransferReservationStore interface {
	Find(code string) (*RollingTransferReservation, bool)
	Save(item *RollingTransferReservation)
	Remove(code string) bool
	List() []*RollingTransferReservation
}

// MemoryRollingTransferReservationStore keeps records in memory, in the order they were first saved.
type MemoryRollingTransferReservationStore struct {
	Items map[string]*RollingTransferReservation
	Order []string
}

var _ RollingTransferReservationStore = (*MemoryRollingTransferReservationStore)(nil)

func (m *MemoryRollingTransferReservationStore) Find(code string) (*RollingTransferReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingTransferReservationStore) Save(item *RollingTransferReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingTransferReservationStore) Remove(code string) bool {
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

func (m *MemoryRollingTransferReservationStore) List() []*RollingTransferReservation {
	out := []*RollingTransferReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingTransferReservationStore() RollingTransferReservationStore {
	return &MemoryRollingTransferReservationStore{
		Items: map[string]*RollingTransferReservation{},
		Order: []string{},
	}
}

// CachedRollingTransferReservationStore serves reads from a short-lived cache in front of another store.
type CachedRollingTransferReservationStore struct {
	Inner  RollingTransferReservationStore
	Cache  *cache.TTLCache[*RollingTransferReservation]
	Hits   int
	Misses int
}

var _ RollingTransferReservationStore = (*CachedRollingTransferReservationStore)(nil)

func (c *CachedRollingTransferReservationStore) Find(code string) (*RollingTransferReservation, bool) {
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

func (c *CachedRollingTransferReservationStore) Save(item *RollingTransferReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingTransferReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingTransferReservationStore) List() []*RollingTransferReservation {
	return c.Inner.List()
}

func NewCachedRollingTransferReservationStore(inner RollingTransferReservationStore, ttl int, clockValue clock.Clock) RollingTransferReservationStore {
	return &CachedRollingTransferReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingTransferReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingTransferReservationQuery selects rolling transfer reservations. Empty fields match all.
type RollingTransferReservationQuery struct {
	Name        string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (r *RollingTransferReservationQuery) Matches(item *RollingTransferReservation) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Priority < r.MinPriority {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingTransferReservationQuery) Apply(items []*RollingTransferReservation) []*RollingTransferReservation {
	matched := collections.Filter(items, func(candidate *RollingTransferReservation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingTransferReservations(store RollingTransferReservationStore, query *RollingTransferReservationQuery) []*RollingTransferReservation {
	return query.Apply(store.List())
}

// RollingTransferReservationReport totals of rolling transfer reservations by name.
type RollingTransferReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingTransferReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingTransferReservationReport) Render() string {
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

func BuildRollingTransferReservationReport(title string, items []*RollingTransferReservation, clockValue clock.Clock) *RollingTransferReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &RollingTransferReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRollingTransferReservationCode puts a rolling transfer reservation code in its canonical RTR-
// form.
func NormalizeRollingTransferReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RTR-") {
		return clean
	}
	return fmt.Sprintf("RTR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRollingTransferReservation names the band a rolling transfer reservation score falls in.
func ClassifyRollingTransferReservation(score float64) string {
	if score < 34.4 {
		return "medium"
	}
	if score < 36.2 {
		return "high"
	}
	return "ok"
}

func RollingTransferReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
