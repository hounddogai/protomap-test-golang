package template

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

// TransferAssignmentStatus where a transfer assignment is in its life cycle.
type TransferAssignmentStatus string

const (
	TransferAssignmentStatusProposed  TransferAssignmentStatus = "proposed"
	TransferAssignmentStatusApproved  TransferAssignmentStatus = "approved"
	TransferAssignmentStatusRejected  TransferAssignmentStatus = "rejected"
	TransferAssignmentStatusWithdrawn TransferAssignmentStatus = "withdrawn"
)

// TransferAssignment is a transfer assignment as the transfer team keeps it.
type TransferAssignment struct {
	Code       string
	Title      string
	FloorValue float64
	SKU        string
	Currency   string
	Unit       string
	EndsAt     int
	Status     TransferAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ta *TransferAssignment) IsTerminal() bool {
	switch ta.Status {
	case TransferAssignmentStatusWithdrawn:
		return true
	}
	return false
}

func (ta *TransferAssignment) CanMoveTo(next TransferAssignmentStatus) bool {
	switch ta.Status {
	case TransferAssignmentStatusProposed:
		switch next {
		case TransferAssignmentStatusApproved:
			return true
		}
		return false
	case TransferAssignmentStatusApproved:
		return next == TransferAssignmentStatusWithdrawn
	case TransferAssignmentStatusRejected:
		return next == TransferAssignmentStatusWithdrawn
	}
	return false
}

func (ta *TransferAssignment) MoveTo(next TransferAssignmentStatus) error {
	if !ta.CanMoveTo(next) {
		return fmt.Errorf("transfer assignment %v cannot move from %v to %v", ta.Code, ta.Status, next)
	}
	ta.Status = next
	ta.EndsAt = int(time.Now().Unix())
	return nil
}

func (ta *TransferAssignment) Label() string {
	return fmt.Sprintf("%v / %v", ta.Code, ta.Title)
}

func (ta *TransferAssignment) ProjectedValue() float64 {
	return math.Round((float64(ta.EndsAt)-ta.FloorValue)*100) / 100
}

func (ta *TransferAssignment) Copy() *TransferAssignment {
	return &TransferAssignment{
		Code:       ta.Code,
		Title:      ta.Title,
		FloorValue: ta.FloorValue,
		SKU:        ta.SKU,
		Currency:   ta.Currency,
		Unit:       ta.Unit,
		EndsAt:     ta.EndsAt,
		Status:     ta.Status,
	}
}

func (ta *TransferAssignment) GroupKey() string {
	return text.Normalize(ta.Unit)
}

// NewTransferAssignment starts a transfer assignment in status proposed.
func NewTransferAssignment(code string, title string) *TransferAssignment {
	return &TransferAssignment{
		Code:       code,
		Title:      title,
		FloorValue: 0.0,
		SKU:        "",
		Currency:   "",
		Unit:       "",
		EndsAt:     0,
		Status:     TransferAssignmentStatusProposed,
	}
}

// TransferAssignmentRule is a rule a transfer assignment must pass. Check returns its problems, or none.
type TransferAssignmentRule interface {
	Check(item *TransferAssignment) []string
}

type TransferAssignmentFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ TransferAssignmentRule = (*TransferAssignmentFloorValueRangeRule)(nil)

func (tafvrr *TransferAssignmentFloorValueRangeRule) Check(item *TransferAssignment) []string {
	value := item.FloorValue
	if value < tafvrr.Min || value > tafvrr.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, tafvrr.Min, tafvrr.Max)}
	}
	return []string{}
}

type TransferAssignmentRequiredCodeRule struct {
	Message string
}

var _ TransferAssignmentRule = (*TransferAssignmentRequiredCodeRule)(nil)

func (tarcr *TransferAssignmentRequiredCodeRule) Check(item *TransferAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tarcr.Message}
	}
	return []string{}
}

type TransferAssignmentRequiredCurrencyRule struct {
	Message string
}

var _ TransferAssignmentRule = (*TransferAssignmentRequiredCurrencyRule)(nil)

func (tarcr *TransferAssignmentRequiredCurrencyRule) Check(item *TransferAssignment) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{tarcr.Message}
	}
	return []string{}
}

// TransferAssignmentValidator runs every rule of a transfer assignment.
type TransferAssignmentValidator struct {
	Rules []TransferAssignmentRule
}

func (tav *TransferAssignmentValidator) Validate(item *TransferAssignment) []string {
	problems := []string{}
	for _, rule := range tav.Rules {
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

func (tav *TransferAssignmentValidator) RequireValid(item *TransferAssignment) error {
	problems := tav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tav *TransferAssignmentValidator) ValidateAll(items []*TransferAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferAssignmentValidator() *TransferAssignmentValidator {
	return &TransferAssignmentValidator{
		Rules: []TransferAssignmentRule{
			&TransferAssignmentFloorValueRangeRule{Min: 8.2, Max: 651.3},
			&TransferAssignmentRequiredCodeRule{Message: "transfer assignment needs an entry"},
			&TransferAssignmentRequiredCurrencyRule{Message: "transfer assignment needs this field"},
		},
	}
}

// TransferAssignmentStore keeps transfer assignments by code.
type TransferAssignmentStore interface {
	Find(code string) (*TransferAssignment, bool)
	Save(item *TransferAssignment)
	Remove(code string) bool
	List() []*TransferAssignment
}

// MemoryTransferAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryTransferAssignmentStore struct {
	Items map[string]*TransferAssignment
	Order []string
}

var _ TransferAssignmentStore = (*MemoryTransferAssignmentStore)(nil)

func (m *MemoryTransferAssignmentStore) Find(code string) (*TransferAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferAssignmentStore) Save(item *TransferAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferAssignmentStore) Remove(code string) bool {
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

func (m *MemoryTransferAssignmentStore) List() []*TransferAssignment {
	out := []*TransferAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferAssignmentStore() TransferAssignmentStore {
	return &MemoryTransferAssignmentStore{Items: map[string]*TransferAssignment{}, Order: []string{}}
}

// CachedTransferAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedTransferAssignmentStore struct {
	Inner  TransferAssignmentStore
	Cache  *cache.TTLCache[*TransferAssignment]
	Hits   int
	Misses int
}

var _ TransferAssignmentStore = (*CachedTransferAssignmentStore)(nil)

func (c *CachedTransferAssignmentStore) Find(code string) (*TransferAssignment, bool) {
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

func (c *CachedTransferAssignmentStore) Save(item *TransferAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferAssignmentStore) List() []*TransferAssignment {
	return c.Inner.List()
}

func NewCachedTransferAssignmentStore(inner TransferAssignmentStore, ttl int, clockValue clock.Clock) TransferAssignmentStore {
	return &CachedTransferAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferAssignment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferAssignmentQuery selects transfer assignments. Empty fields match all.
type TransferAssignmentQuery struct {
	Unit      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (taq *TransferAssignmentQuery) Matches(item *TransferAssignment) bool {
	if taq.Unit != "" && text.Normalize(item.Unit) != text.Normalize(taq.Unit) {
		return false
	}
	if item.EndsAt < taq.MinEndsAt {
		return false
	}
	if len(taq.Statuses) > 0 && !slices.Contains(taq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (taq *TransferAssignmentQuery) Apply(items []*TransferAssignment) []*TransferAssignment {
	matched := collections.Filter(items, func(candidate *TransferAssignment) bool { return taq.Matches(candidate) })
	if taq.Limit > 0 && len(matched) > taq.Limit {
		return collections.Take(matched, taq.Limit)
	}
	return matched
}

func FindTransferAssignments(store TransferAssignmentStore, query *TransferAssignmentQuery) []*TransferAssignment {
	return query.Apply(store.List())
}

// TransferAssignmentReport totals of transfer assignments by unit.
type TransferAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tar *TransferAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tar.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tar.Totals[key] })
	return collections.Take(ranked, count)
}

func (tar *TransferAssignmentReport) Render() string {
	tableValue := table.NewTable(tar.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tar.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferAssignmentReport(title string, items []*TransferAssignment, clockValue clock.Clock) *TransferAssignmentReport {
	groups := collections.GroupBy(items, func(entry *TransferAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferAssignment) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TransferAssignmentService moves transfer assignments through their life cycle and keeps a journal of what
// it did.
type TransferAssignmentService struct {
	Store     TransferAssignmentStore
	Validator *TransferAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (tas *TransferAssignmentService) note(message string) {
	tas.Journal = append(tas.Journal, fmt.Sprintf("%v %v", tas.Clock.Now(), message))
}

func (tas *TransferAssignmentService) Advance(code string) error {
	item, ok := tas.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer assignment %v not found", code)
	}
	if err := tas.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferAssignmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tas.Store.Save(item)
	tas.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (tas *TransferAssignmentService) Complete(code string, reason string) error {
	item, ok := tas.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer assignment %v not found", code)
	}
	if item.IsTerminal() {
		tas.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferAssignmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tas.Store.Save(item)
	tas.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (tas *TransferAssignmentService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tas.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := tas.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tas.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferAssignmentService(store TransferAssignmentStore, clockValue clock.Clock) *TransferAssignmentService {
	return &TransferAssignmentService{
		Store:     store,
		Validator: DefaultTransferAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeTransferAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeTransferAssignmentCode puts a transfer assignment code in its canonical TA- form.
func NormalizeTransferAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TA-") {
		return clean
	}
	return fmt.Sprintf("TA-%v", strings.ReplaceAll(clean, " ", "-"))
}
