// Package reservation holds the endless aisle reservation records of omnichannel's endless aisle work, and
// the rules, stores, and calculations around them.
package reservation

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

// EndlessAisleReservationStatus where a endless aisle reservation is in its life cycle.
type EndlessAisleReservationStatus string

const (
	EndlessAisleReservationStatusDraft     EndlessAisleReservationStatus = "draft"
	EndlessAisleReservationStatusPending   EndlessAisleReservationStatus = "pending"
	EndlessAisleReservationStatusActive    EndlessAisleReservationStatus = "active"
	EndlessAisleReservationStatusSuspended EndlessAisleReservationStatus = "suspended"
	EndlessAisleReservationStatusClosed    EndlessAisleReservationStatus = "closed"
)

// EndlessAisleReservation is a endless aisle reservation. Its code is unique within a tenant.
type EndlessAisleReservation struct {
	Code      string
	Title     string
	Tags      []string
	Currency  string
	CreatedAt int
	UnitPrice float64
	Discount  float64
	Priority  int
	Status    EndlessAisleReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleReservation) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleReservationStatusClosed:
		return true
	}
	return false
}

func (e *EndlessAisleReservation) CanMoveTo(next EndlessAisleReservationStatus) bool {
	switch e.Status {
	case EndlessAisleReservationStatusDraft:
		switch next {
		case EndlessAisleReservationStatusClosed:
			return true
		}
		return false
	case EndlessAisleReservationStatusPending:
		return next == EndlessAisleReservationStatusClosed
	case EndlessAisleReservationStatusActive:
		return next == EndlessAisleReservationStatusSuspended
	case EndlessAisleReservationStatusSuspended:
		return next == EndlessAisleReservationStatusClosed
	}
	return false
}

func (e *EndlessAisleReservation) MoveTo(next EndlessAisleReservationStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle reservation %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.CreatedAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleReservation) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Title)
}

func (e *EndlessAisleReservation) HasTag(tag string) bool {
	for _, candidate := range e.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (e *EndlessAisleReservation) EffectiveTotal() float64 {
	return math.Round((e.UnitPrice+float64(e.Priority))*100) / 100
}

func (e *EndlessAisleReservation) Copy() *EndlessAisleReservation {
	return &EndlessAisleReservation{
		Code:      e.Code,
		Title:     e.Title,
		Tags:      e.Tags,
		Currency:  e.Currency,
		CreatedAt: e.CreatedAt,
		UnitPrice: e.UnitPrice,
		Discount:  e.Discount,
		Priority:  e.Priority,
		Status:    e.Status,
	}
}

func (e *EndlessAisleReservation) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleReservation starts a endless aisle reservation in status draft.
func NewEndlessAisleReservation(code string, title string) *EndlessAisleReservation {
	return &EndlessAisleReservation{
		Code:      code,
		Title:     title,
		Tags:      []string{},
		Currency:  "",
		CreatedAt: 0,
		UnitPrice: 0.0,
		Discount:  0.0,
		Priority:  0,
		Status:    EndlessAisleReservationStatusDraft,
	}
}

// EndlessAisleReservationRule is a rule a endless aisle reservation must pass. Check returns its problems, or
// none.
type EndlessAisleReservationRule interface {
	Check(item *EndlessAisleReservation) []string
}

type EndlessAisleReservationCurrencyLengthRule struct {
	MaxLength int
}

var _ EndlessAisleReservationRule = (*EndlessAisleReservationCurrencyLengthRule)(nil)

func (e *EndlessAisleReservationCurrencyLengthRule) Check(item *EndlessAisleReservation) []string {
	size := len(item.Currency)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleReservationRequiredTitleRule struct {
	Message string
}

var _ EndlessAisleReservationRule = (*EndlessAisleReservationRequiredTitleRule)(nil)

func (e *EndlessAisleReservationRequiredTitleRule) Check(item *EndlessAisleReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleReservationAllowedCodeRule struct {
	Allowed []string
}

var _ EndlessAisleReservationRule = (*EndlessAisleReservationAllowedCodeRule)(nil)

func (e *EndlessAisleReservationAllowedCodeRule) Check(item *EndlessAisleReservation) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type EndlessAisleReservationTitleLengthRule struct {
	MaxLength int
}

var _ EndlessAisleReservationRule = (*EndlessAisleReservationTitleLengthRule)(nil)

func (e *EndlessAisleReservationTitleLengthRule) Check(item *EndlessAisleReservation) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleReservationTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ EndlessAisleReservationRule = (*EndlessAisleReservationTagsLimitRule)(nil)

func (e *EndlessAisleReservationTagsLimitRule) Check(item *EndlessAisleReservation) []string {
	problems := []string{}
	if len(item.Tags) > e.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), e.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(e.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// EndlessAisleReservationValidator runs every rule of a endless aisle reservation.
type EndlessAisleReservationValidator struct {
	Rules []EndlessAisleReservationRule
}

func (e *EndlessAisleReservationValidator) Validate(item *EndlessAisleReservation) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAisleReservationValidator) RequireValid(item *EndlessAisleReservation) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleReservationValidator) ValidateAll(items []*EndlessAisleReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleReservationValidator() *EndlessAisleReservationValidator {
	return &EndlessAisleReservationValidator{
		Rules: []EndlessAisleReservationRule{
			&EndlessAisleReservationCurrencyLengthRule{MaxLength: 16},
			&EndlessAisleReservationRequiredTitleRule{Message: "endless aisle reservation needs this field"},
			&EndlessAisleReservationAllowedCodeRule{Allowed: []string{"adaptive", "strict"}},
			&EndlessAisleReservationTitleLengthRule{MaxLength: 1000},
			&EndlessAisleReservationTagsLimitRule{MaxCount: 80, Banned: []string{"fallback", "pending"}},
		},
	}
}

// EndlessAisleReservationStore keeps endless aisle reservations by code.
type EndlessAisleReservationStore interface {
	Find(code string) (*EndlessAisleReservation, bool)
	Save(item *EndlessAisleReservation)
	Remove(code string) bool
	List() []*EndlessAisleReservation
}

// MemoryEndlessAisleReservationStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleReservationStore struct {
	Items map[string]*EndlessAisleReservation
	Order []string
}

var _ EndlessAisleReservationStore = (*MemoryEndlessAisleReservationStore)(nil)

func (m *MemoryEndlessAisleReservationStore) Find(code string) (*EndlessAisleReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleReservationStore) Save(item *EndlessAisleReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleReservationStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleReservationStore) List() []*EndlessAisleReservation {
	out := []*EndlessAisleReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleReservationStore() EndlessAisleReservationStore {
	return &MemoryEndlessAisleReservationStore{Items: map[string]*EndlessAisleReservation{}, Order: []string{}}
}

// CachedEndlessAisleReservationStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleReservationStore struct {
	Inner  EndlessAisleReservationStore
	Cache  *cache.TTLCache[*EndlessAisleReservation]
	Hits   int
	Misses int
}

var _ EndlessAisleReservationStore = (*CachedEndlessAisleReservationStore)(nil)

func (c *CachedEndlessAisleReservationStore) Find(code string) (*EndlessAisleReservation, bool) {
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

func (c *CachedEndlessAisleReservationStore) Save(item *EndlessAisleReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleReservationStore) List() []*EndlessAisleReservation {
	return c.Inner.List()
}

func NewCachedEndlessAisleReservationStore(inner EndlessAisleReservationStore, ttl int, clockValue clock.Clock) EndlessAisleReservationStore {
	return &CachedEndlessAisleReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleReservationQuery selects endless aisle reservations. Empty fields match all.
type EndlessAisleReservationQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (e *EndlessAisleReservationQuery) Matches(item *EndlessAisleReservation) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.Priority < e.MinPriority {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleReservationQuery) Apply(items []*EndlessAisleReservation) []*EndlessAisleReservation {
	matched := collections.Filter(items, func(candidate *EndlessAisleReservation) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleReservations(store EndlessAisleReservationStore, query *EndlessAisleReservationQuery) []*EndlessAisleReservation {
	return query.Apply(store.List())
}

// EndlessAisleReservationView how screens and exports show a endless aisle reservation.
type EndlessAisleReservationView struct {
	Code         string
	Title        string
	Currency     string
	CreatedAt    string
	UnitPrice    string
	DiscountText string
	PriorityText string
	StatusLabel  string
}

func ToEndlessAisleReservationView(item *EndlessAisleReservation) *EndlessAisleReservationView {
	return &EndlessAisleReservationView{
		Code:         item.Code,
		Title:        item.Title,
		Currency:     item.Currency,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		PriorityText: strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleReservationViews(items []*EndlessAisleReservation) []*EndlessAisleReservationView {
	views := []*EndlessAisleReservationView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleReservationView(item))
	}
	return views
}

func SumEndlessAisleReservationView(view *EndlessAisleReservationView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedCreatedAt) + parsedUnitPrice + parsedDiscount, nil
}

// EndlessAisleReservationReport totals of endless aisle reservations by title.
type EndlessAisleReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleReservationReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleReservationReport(title string, items []*EndlessAisleReservation, clockValue clock.Clock) *EndlessAisleReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &EndlessAisleReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// EndlessAisleReservationService moves endless aisle reservations through their life cycle and keeps a
// journal of what it did.
type EndlessAisleReservationService struct {
	Store     EndlessAisleReservationStore
	Validator *EndlessAisleReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *EndlessAisleReservationService) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleReservationService) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle reservation %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleReservationStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (e *EndlessAisleReservationService) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle reservation %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleReservationStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (e *EndlessAisleReservationService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleReservationService(store EndlessAisleReservationStore, clockValue clock.Clock) *EndlessAisleReservationService {
	return &EndlessAisleReservationService{
		Store:     store,
		Validator: DefaultEndlessAisleReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeEndlessAisleReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func EndlessAisleReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeEndlessAisleReservationCode puts a endless aisle reservation code in its canonical EAR- form.
func NormalizeEndlessAisleReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAR-") {
		return clean
	}
	return fmt.Sprintf("EAR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyEndlessAisleReservation names the band a endless aisle reservation score falls in.
func ClassifyEndlessAisleReservation(score float64) string {
	if score < 13.3 {
		return "elevated"
	}
	if score < 25.0 {
		return "low"
	}
	if score < 46.1 {
		return "minimal"
	}
	if score < 70.1 {
		return "watch"
	}
	return "ok"
}
