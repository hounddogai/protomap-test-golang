package overrideitem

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

// RollingHandoffReservationStatus where a rolling handoff reservation is in its life cycle.
type RollingHandoffReservationStatus string

const (
	RollingHandoffReservationStatusDraft     RollingHandoffReservationStatus = "draft"
	RollingHandoffReservationStatusPending   RollingHandoffReservationStatus = "pending"
	RollingHandoffReservationStatusActive    RollingHandoffReservationStatus = "active"
	RollingHandoffReservationStatusSuspended RollingHandoffReservationStatus = "suspended"
	RollingHandoffReservationStatusClosed    RollingHandoffReservationStatus = "closed"
)

// RollingHandoffReservation is a rolling handoff reservation. Its code is unique within a tenant.
type RollingHandoffReservation struct {
	Code      string
	Label     string
	Maximum   float64
	GraceDays int
	Visible   bool
	Pinned    bool
	Weight    float64
	Discount  float64
	Status    RollingHandoffReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingHandoffReservation) IsTerminal() bool {
	switch r.Status {
	case RollingHandoffReservationStatusClosed:
		return true
	}
	return false
}

func (r *RollingHandoffReservation) CanMoveTo(next RollingHandoffReservationStatus) bool {
	switch r.Status {
	case RollingHandoffReservationStatusDraft:
		switch next {
		case RollingHandoffReservationStatusClosed:
			return true
		}
		return false
	case RollingHandoffReservationStatusPending:
		switch next {
		case RollingHandoffReservationStatusActive, RollingHandoffReservationStatusSuspended:
			return true
		}
		return false
	case RollingHandoffReservationStatusActive:
		switch next {
		case RollingHandoffReservationStatusClosed:
			return true
		}
		return false
	case RollingHandoffReservationStatusSuspended:
		return next == RollingHandoffReservationStatusClosed
	}
	return false
}

func (r *RollingHandoffReservation) MoveTo(next RollingHandoffReservationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling handoff reservation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingHandoffReservation) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RollingHandoffReservation) EffectiveLoad() float64 {
	return math.Round((float64(r.GraceDays)+r.Maximum)*100) / 100
}

func (r *RollingHandoffReservation) Copy() *RollingHandoffReservation {
	return &RollingHandoffReservation{
		Code:      r.Code,
		Label:     r.Label,
		Maximum:   r.Maximum,
		GraceDays: r.GraceDays,
		Visible:   r.Visible,
		Pinned:    r.Pinned,
		Weight:    r.Weight,
		Discount:  r.Discount,
		Status:    r.Status,
	}
}

func (r *RollingHandoffReservation) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRollingHandoffReservation starts a rolling handoff reservation in status draft.
func NewRollingHandoffReservation(code string, label string) *RollingHandoffReservation {
	return &RollingHandoffReservation{
		Code:      code,
		Label:     label,
		Maximum:   0.0,
		GraceDays: 0,
		Visible:   false,
		Pinned:    false,
		Weight:    0.0,
		Discount:  0.0,
		Status:    RollingHandoffReservationStatusDraft,
	}
}

// RollingHandoffReservationRule is a rule a rolling handoff reservation must pass. Check returns its
// problems, or none.
type RollingHandoffReservationRule interface {
	Check(item *RollingHandoffReservation) []string
}

type RollingHandoffReservationRequiredCodeRule struct {
	Message string
}

var _ RollingHandoffReservationRule = (*RollingHandoffReservationRequiredCodeRule)(nil)

func (r *RollingHandoffReservationRequiredCodeRule) Check(item *RollingHandoffReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingHandoffReservationLabelLengthRule struct {
	MaxLength int
}

var _ RollingHandoffReservationRule = (*RollingHandoffReservationLabelLengthRule)(nil)

func (r *RollingHandoffReservationLabelLengthRule) Check(item *RollingHandoffReservation) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingHandoffReservationMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RollingHandoffReservationRule = (*RollingHandoffReservationMaximumRangeRule)(nil)

func (r *RollingHandoffReservationMaximumRangeRule) Check(item *RollingHandoffReservation) []string {
	value := item.Maximum
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, r.Max))
	}
	return problems
}

type RollingHandoffReservationRequiredLabelRule struct {
	Message string
}

var _ RollingHandoffReservationRule = (*RollingHandoffReservationRequiredLabelRule)(nil)

func (r *RollingHandoffReservationRequiredLabelRule) Check(item *RollingHandoffReservation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingHandoffReservationCodePrefixRule struct {
	Prefix string
}

var _ RollingHandoffReservationRule = (*RollingHandoffReservationCodePrefixRule)(nil)

func (r *RollingHandoffReservationCodePrefixRule) Check(item *RollingHandoffReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingHandoffReservationCodeLengthRule struct {
	MaxLength int
}

var _ RollingHandoffReservationRule = (*RollingHandoffReservationCodeLengthRule)(nil)

func (r *RollingHandoffReservationCodeLengthRule) Check(item *RollingHandoffReservation) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingHandoffReservationValidator runs every rule of a rolling handoff reservation.
type RollingHandoffReservationValidator struct {
	Rules []RollingHandoffReservationRule
}

func (r *RollingHandoffReservationValidator) Validate(item *RollingHandoffReservation) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingHandoffReservationValidator) RequireValid(item *RollingHandoffReservation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingHandoffReservationValidator) ValidateAll(items []*RollingHandoffReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingHandoffReservationValidator() *RollingHandoffReservationValidator {
	return &RollingHandoffReservationValidator{
		Rules: []RollingHandoffReservationRule{
			&RollingHandoffReservationRequiredCodeRule{Message: "rolling handoff reservation needs an entry"},
			&RollingHandoffReservationLabelLengthRule{MaxLength: 3600},
			&RollingHandoffReservationMaximumRangeRule{Min: 7.9, Max: 621.8},
			&RollingHandoffReservationRequiredLabelRule{Message: "rolling handoff reservation needs an entry"},
			&RollingHandoffReservationCodePrefixRule{Prefix: "OPS"},
			&RollingHandoffReservationCodeLengthRule{MaxLength: 3600},
		},
	}
}

// RollingHandoffReservationStore keeps rolling handoff reservations by code.
type RollingHandoffReservationStore interface {
	Find(code string) (*RollingHandoffReservation, bool)
	Save(item *RollingHandoffReservation)
	Remove(code string) bool
	List() []*RollingHandoffReservation
}

// MemoryRollingHandoffReservationStore keeps records in memory, in the order they were first saved.
type MemoryRollingHandoffReservationStore struct {
	Items map[string]*RollingHandoffReservation
	Order []string
}

var _ RollingHandoffReservationStore = (*MemoryRollingHandoffReservationStore)(nil)

func (m *MemoryRollingHandoffReservationStore) Find(code string) (*RollingHandoffReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingHandoffReservationStore) Save(item *RollingHandoffReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingHandoffReservationStore) Remove(code string) bool {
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

func (m *MemoryRollingHandoffReservationStore) List() []*RollingHandoffReservation {
	out := []*RollingHandoffReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingHandoffReservationStore() RollingHandoffReservationStore {
	return &MemoryRollingHandoffReservationStore{
		Items: map[string]*RollingHandoffReservation{},
		Order: []string{},
	}
}

// CachedRollingHandoffReservationStore serves reads from a short-lived cache in front of another store.
type CachedRollingHandoffReservationStore struct {
	Inner  RollingHandoffReservationStore
	Cache  *cache.TTLCache[*RollingHandoffReservation]
	Hits   int
	Misses int
}

var _ RollingHandoffReservationStore = (*CachedRollingHandoffReservationStore)(nil)

func (c *CachedRollingHandoffReservationStore) Find(code string) (*RollingHandoffReservation, bool) {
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

func (c *CachedRollingHandoffReservationStore) Save(item *RollingHandoffReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingHandoffReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingHandoffReservationStore) List() []*RollingHandoffReservation {
	return c.Inner.List()
}

func NewCachedRollingHandoffReservationStore(inner RollingHandoffReservationStore, ttl int, clockValue clock.Clock) RollingHandoffReservationStore {
	return &CachedRollingHandoffReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingHandoffReservation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingHandoffReservationQuery selects rolling handoff reservations. Empty fields match all.
type RollingHandoffReservationQuery struct {
	Label      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (r *RollingHandoffReservationQuery) Matches(item *RollingHandoffReservation) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Maximum < r.MinMaximum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingHandoffReservationQuery) Apply(items []*RollingHandoffReservation) []*RollingHandoffReservation {
	matched := collections.Filter(items, func(candidate *RollingHandoffReservation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingHandoffReservations(store RollingHandoffReservationStore, query *RollingHandoffReservationQuery) []*RollingHandoffReservation {
	return query.Apply(store.List())
}

// RollingHandoffReservationReport totals of rolling handoff reservations by label.
type RollingHandoffReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingHandoffReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingHandoffReservationReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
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

func BuildRollingHandoffReservationReport(title string, items []*RollingHandoffReservation, clockValue clock.Clock) *RollingHandoffReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &RollingHandoffReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingHandoffReservationWorkflow moves rolling handoff reservations through their life cycle and keeps a
// journal of what it did.
type RollingHandoffReservationWorkflow struct {
	Store     RollingHandoffReservationStore
	Validator *RollingHandoffReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingHandoffReservationWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingHandoffReservationWorkflow) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling handoff reservation %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingHandoffReservationStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RollingHandoffReservationWorkflow) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling handoff reservation %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingHandoffReservationStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RollingHandoffReservationWorkflow) Sweep(cutoff int) int {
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

func NewRollingHandoffReservationWorkflow(store RollingHandoffReservationStore, clockValue clock.Clock) *RollingHandoffReservationWorkflow {
	return &RollingHandoffReservationWorkflow{
		Store:     store,
		Validator: DefaultRollingHandoffReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeRollingHandoffReservationCode puts a rolling handoff reservation code in its canonical RHR- form.
func NormalizeRollingHandoffReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RHR-") {
		return clean
	}
	return fmt.Sprintf("RHR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRollingHandoffReservation runs the default retry policy against a probe that succeeds late.
func ProbeRollingHandoffReservation() int {
	policy := retry.DefaultPolicy("rolling-handoff-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
