package item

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

// RangeReviewReservationStatus where a range review reservation is in its life cycle.
type RangeReviewReservationStatus string

const (
	RangeReviewReservationStatusDraft     RangeReviewReservationStatus = "draft"
	RangeReviewReservationStatusPending   RangeReviewReservationStatus = "pending"
	RangeReviewReservationStatusActive    RangeReviewReservationStatus = "active"
	RangeReviewReservationStatusSuspended RangeReviewReservationStatus = "suspended"
	RangeReviewReservationStatusClosed    RangeReviewReservationStatus = "closed"
)

// RangeReviewReservation is a range review reservation as the range review team keeps it.
type RangeReviewReservation struct {
	Code      string
	Title     string
	Capacity  int
	Unit      string
	Version   int
	Sequence  int
	StoreID   string
	Brand     string
	UnitPrice float64
	Ratio     float64
	Aisle     string
	Status    RangeReviewReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewReservation) IsTerminal() bool {
	switch r.Status {
	case RangeReviewReservationStatusClosed:
		return true
	}
	return false
}

func (r *RangeReviewReservation) CanMoveTo(next RangeReviewReservationStatus) bool {
	switch r.Status {
	case RangeReviewReservationStatusDraft:
		switch next {
		case RangeReviewReservationStatusActive, RangeReviewReservationStatusSuspended:
			return true
		}
		return false
	case RangeReviewReservationStatusPending:
		return next == RangeReviewReservationStatusActive || next == RangeReviewReservationStatusSuspended
	case RangeReviewReservationStatusActive:
		switch next {
		case RangeReviewReservationStatusClosed:
			return true
		}
		return false
	case RangeReviewReservationStatusSuspended:
		switch next {
		case RangeReviewReservationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewReservation) MoveTo(next RangeReviewReservationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review reservation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RangeReviewReservation) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RangeReviewReservation) AdjustedLoad() float64 {
	return math.Round(float64(r.Capacity)*r.UnitPrice*100) / 100
}

func (r *RangeReviewReservation) Copy() *RangeReviewReservation {
	return &RangeReviewReservation{
		Code:      r.Code,
		Title:     r.Title,
		Capacity:  r.Capacity,
		Unit:      r.Unit,
		Version:   r.Version,
		Sequence:  r.Sequence,
		StoreID:   r.StoreID,
		Brand:     r.Brand,
		UnitPrice: r.UnitPrice,
		Ratio:     r.Ratio,
		Aisle:     r.Aisle,
		Status:    r.Status,
	}
}

func (r *RangeReviewReservation) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRangeReviewReservation starts a range review reservation in status draft.
func NewRangeReviewReservation(code string, title string) *RangeReviewReservation {
	return &RangeReviewReservation{
		Code:      code,
		Title:     title,
		Capacity:  0,
		Unit:      "",
		Version:   0,
		Sequence:  0,
		StoreID:   "",
		Brand:     "",
		UnitPrice: 0.0,
		Ratio:     0.0,
		Aisle:     "",
		Status:    RangeReviewReservationStatusDraft,
	}
}

// RangeReviewReservationRule is a rule a range review reservation must pass. Check returns its problems, or
// none.
type RangeReviewReservationRule interface {
	Check(itemValue *RangeReviewReservation) []string
}

type RangeReviewReservationRequiredStoreIDRule struct {
	Message string
}

var _ RangeReviewReservationRule = (*RangeReviewReservationRequiredStoreIDRule)(nil)

func (r *RangeReviewReservationRequiredStoreIDRule) Check(itemValue *RangeReviewReservation) []string {
	if strings.TrimSpace(itemValue.StoreID) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewReservationAllowedAisleRule struct {
	Allowed []string
}

var _ RangeReviewReservationRule = (*RangeReviewReservationAllowedAisleRule)(nil)

func (r *RangeReviewReservationAllowedAisleRule) Check(itemValue *RangeReviewReservation) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(itemValue.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is above maximum", itemValue.Aisle)}
	}
	return []string{}
}

type RangeReviewReservationCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewReservationRule = (*RangeReviewReservationCodeLengthRule)(nil)

func (r *RangeReviewReservationCodeLengthRule) Check(itemValue *RangeReviewReservation) []string {
	size := len(itemValue.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewReservationValidator runs every rule of a range review reservation.
type RangeReviewReservationValidator struct {
	Rules []RangeReviewReservationRule
}

func (r *RangeReviewReservationValidator) Validate(itemValue *RangeReviewReservation) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(itemValue) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewReservationValidator) RequireValid(itemValue *RangeReviewReservation) error {
	problems := r.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewReservationValidator) ValidateAll(items []*RangeReviewReservation) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := r.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewReservationValidator() *RangeReviewReservationValidator {
	return &RangeReviewReservationValidator{
		Rules: []RangeReviewReservationRule{
			&RangeReviewReservationRequiredStoreIDRule{Message: "range review reservation needs a value"},
			&RangeReviewReservationAllowedAisleRule{Allowed: []string{"strict"}},
			&RangeReviewReservationCodeLengthRule{MaxLength: 1000},
		},
	}
}

// RangeReviewReservationStore keeps range review reservations by code.
type RangeReviewReservationStore interface {
	Find(code string) (*RangeReviewReservation, bool)
	Save(itemValue *RangeReviewReservation)
	Remove(code string) bool
	List() []*RangeReviewReservation
}

// MemoryRangeReviewReservationStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewReservationStore struct {
	Items map[string]*RangeReviewReservation
	Order []string
}

var _ RangeReviewReservationStore = (*MemoryRangeReviewReservationStore)(nil)

func (m *MemoryRangeReviewReservationStore) Find(code string) (*RangeReviewReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewReservationStore) Save(itemValue *RangeReviewReservation) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryRangeReviewReservationStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewReservationStore) List() []*RangeReviewReservation {
	out := []*RangeReviewReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewReservationStore() RangeReviewReservationStore {
	return &MemoryRangeReviewReservationStore{Items: map[string]*RangeReviewReservation{}, Order: []string{}}
}

// CachedRangeReviewReservationStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewReservationStore struct {
	Inner  RangeReviewReservationStore
	Cache  *cache.TTLCache[*RangeReviewReservation]
	Hits   int
	Misses int
}

var _ RangeReviewReservationStore = (*CachedRangeReviewReservationStore)(nil)

func (c *CachedRangeReviewReservationStore) Find(code string) (*RangeReviewReservation, bool) {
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

func (c *CachedRangeReviewReservationStore) Save(itemValue *RangeReviewReservation) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedRangeReviewReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewReservationStore) List() []*RangeReviewReservation {
	return c.Inner.List()
}

func NewCachedRangeReviewReservationStore(inner RangeReviewReservationStore, ttl int, clockValue clock.Clock) RangeReviewReservationStore {
	return &CachedRangeReviewReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewReservationQuery selects range review reservations. Empty fields match all.
type RangeReviewReservationQuery struct {
	Unit     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (r *RangeReviewReservationQuery) Matches(itemValue *RangeReviewReservation) bool {
	if r.Unit != "" && text.Normalize(itemValue.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if itemValue.Ratio < r.MinRatio {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewReservationQuery) Apply(items []*RangeReviewReservation) []*RangeReviewReservation {
	matched := collections.Filter(items, func(candidate *RangeReviewReservation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewReservations(store RangeReviewReservationStore, query *RangeReviewReservationQuery) []*RangeReviewReservation {
	return query.Apply(store.List())
}

// RangeReviewReservationView how screens and exports show a range review reservation.
type RangeReviewReservationView struct {
	CodeText      string
	Title         string
	Capacity      string
	Unit          string
	Version       string
	Sequence      string
	StoreID       string
	BrandText     string
	UnitPriceText string
	Ratio         string
	Aisle         string
	StatusLabel   string
}

func ToRangeReviewReservationView(itemValue *RangeReviewReservation) *RangeReviewReservationView {
	return &RangeReviewReservationView{
		CodeText:      text.Truncate(itemValue.Code, 120),
		Title:         text.Truncate(itemValue.Title, 64),
		Capacity:      strconv.Itoa(itemValue.Capacity),
		Unit:          itemValue.Unit,
		Version:       strconv.Itoa(itemValue.Version),
		Sequence:      strconv.Itoa(itemValue.Sequence),
		StoreID:       text.Truncate(itemValue.StoreID, 64),
		BrandText:     itemValue.Brand,
		UnitPriceText: strconv.FormatFloat(itemValue.UnitPrice, 'f', 2, 64),
		Ratio:         strconv.FormatFloat(itemValue.Ratio, 'f', 2, 64),
		Aisle:         itemValue.Aisle,
		StatusLabel:   strings.ToUpper(string(itemValue.Status)),
	}
}

func ToRangeReviewReservationViews(items []*RangeReviewReservation) []*RangeReviewReservationView {
	views := []*RangeReviewReservationView{}
	for _, itemValue := range items {
		views = append(views, ToRangeReviewReservationView(itemValue))
	}
	return views
}

func SumRangeReviewReservationView(view *RangeReviewReservationView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedVersion) + float64(parsedSequence), nil
}

// RangeReviewReservationReport totals of range review reservations by unit.
type RangeReviewReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewReservationReport) Render() string {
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

func BuildRangeReviewReservationReport(title string, items []*RangeReviewReservation, clockValue clock.Clock) *RangeReviewReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, itemValue := range items {
		if itemValue.IsTerminal() {
			continue
		}
		key := itemValue.GroupKey()
		totals[key] += itemValue.AdjustedLoad()
		counts[key] += 1
	}
	return &RangeReviewReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewReservationManager moves range review reservations through their life cycle and keeps a journal
// of what it did.
type RangeReviewReservationManager struct {
	Store     RangeReviewReservationStore
	Validator *RangeReviewReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewReservationManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewReservationManager) Submit(code string) error {
	itemValue, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review reservation %v not found", code)
	}
	if err := r.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(RangeReviewReservationStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(itemValue)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RangeReviewReservationManager) Finish(code string, reason string) error {
	itemValue, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review reservation %v not found", code)
	}
	if itemValue.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(RangeReviewReservationStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(itemValue)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RangeReviewReservationManager) Audit(cutoff int) int {
	changed := 0
	for _, itemValue := range r.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRangeReviewReservationManager(store RangeReviewReservationStore, clockValue clock.Clock) *RangeReviewReservationManager {
	return &RangeReviewReservationManager{
		Store:     store,
		Validator: DefaultRangeReviewReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRangeReviewReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RangeReviewReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizeRangeReviewReservationCode puts a range review reservation code in its canonical RRR- form.
func NormalizeRangeReviewReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRR-") {
		return clean
	}
	return fmt.Sprintf("RRR-%v", strings.ReplaceAll(clean, " ", "-"))
}
