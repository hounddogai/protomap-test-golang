package mapping

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceReservationStatus where a remittance reservation is in its life cycle.
type RemittanceReservationStatus string

const (
	RemittanceReservationStatusProposed  RemittanceReservationStatus = "proposed"
	RemittanceReservationStatusApproved  RemittanceReservationStatus = "approved"
	RemittanceReservationStatusRejected  RemittanceReservationStatus = "rejected"
	RemittanceReservationStatusWithdrawn RemittanceReservationStatus = "withdrawn"
)

// RemittanceReservation is one remittance reservation, with what the planners need to act on it.
type RemittanceReservation struct {
	Code            string
	Title           string
	Archived        bool
	ExternalRef     string
	DurationMinutes int
	Source          string
	MarginRate      float64
	Status          RemittanceReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceReservation) IsTerminal() bool {
	switch r.Status {
	case RemittanceReservationStatusWithdrawn:
		return true
	}
	return false
}

func (r *RemittanceReservation) CanMoveTo(next RemittanceReservationStatus) bool {
	switch r.Status {
	case RemittanceReservationStatusProposed:
		switch next {
		case RemittanceReservationStatusApproved, RemittanceReservationStatusRejected:
			return true
		}
		return false
	case RemittanceReservationStatusApproved:
		switch next {
		case RemittanceReservationStatusRejected, RemittanceReservationStatusWithdrawn:
			return true
		}
		return false
	case RemittanceReservationStatusRejected:
		return next == RemittanceReservationStatusWithdrawn
	}
	return false
}

func (r *RemittanceReservation) MoveTo(next RemittanceReservationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance reservation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceReservation) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RemittanceReservation) ProjectedVolume() float64 {
	return math.Round(r.MarginRate*float64(r.DurationMinutes)*100) / 100
}

func (r *RemittanceReservation) Copy() *RemittanceReservation {
	return &RemittanceReservation{
		Code:            r.Code,
		Title:           r.Title,
		Archived:        r.Archived,
		ExternalRef:     r.ExternalRef,
		DurationMinutes: r.DurationMinutes,
		Source:          r.Source,
		MarginRate:      r.MarginRate,
		Status:          r.Status,
	}
}

func (r *RemittanceReservation) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRemittanceReservation starts a remittance reservation in status proposed.
func NewRemittanceReservation(code string, title string) *RemittanceReservation {
	return &RemittanceReservation{
		Code:            code,
		Title:           title,
		Archived:        false,
		ExternalRef:     "",
		DurationMinutes: 0,
		Source:          "",
		MarginRate:      0.0,
		Status:          RemittanceReservationStatusProposed,
	}
}

// RemittanceReservationRule is a rule a remittance reservation must pass. Check returns its problems, or
// none.
type RemittanceReservationRule interface {
	Check(item *RemittanceReservation) []string
}

type RemittanceReservationMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceReservationRule = (*RemittanceReservationMarginRateRangeRule)(nil)

func (r *RemittanceReservationMarginRateRangeRule) Check(item *RemittanceReservation) []string {
	value := item.MarginRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceReservationRequiredExternalRefRule struct {
	Message string
}

var _ RemittanceReservationRule = (*RemittanceReservationRequiredExternalRefRule)(nil)

func (r *RemittanceReservationRequiredExternalRefRule) Check(item *RemittanceReservation) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceReservationRequiredCodeRule struct {
	Message string
}

var _ RemittanceReservationRule = (*RemittanceReservationRequiredCodeRule)(nil)

func (r *RemittanceReservationRequiredCodeRule) Check(item *RemittanceReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceReservationCodePrefixRule struct {
	Prefix string
}

var _ RemittanceReservationRule = (*RemittanceReservationCodePrefixRule)(nil)

func (r *RemittanceReservationCodePrefixRule) Check(item *RemittanceReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceReservationArchivedGuardRule struct {
	Limit int
}

var _ RemittanceReservationRule = (*RemittanceReservationArchivedGuardRule)(nil)

func (r *RemittanceReservationArchivedGuardRule) Check(item *RemittanceReservation) []string {
	if item.Archived && item.DurationMinutes > r.Limit {
		return []string{
			fmt.Sprintf("duration minutes %v exceeds %v while archived", item.DurationMinutes, r.Limit),
		}
	}
	return []string{}
}

// RemittanceReservationValidator runs every rule of a remittance reservation.
type RemittanceReservationValidator struct {
	Rules []RemittanceReservationRule
}

func (r *RemittanceReservationValidator) Validate(item *RemittanceReservation) []string {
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

func (r *RemittanceReservationValidator) RequireValid(item *RemittanceReservation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceReservationValidator) ValidateAll(items []*RemittanceReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceReservationValidator() *RemittanceReservationValidator {
	return &RemittanceReservationValidator{
		Rules: []RemittanceReservationRule{
			&RemittanceReservationMarginRateRangeRule{Min: 0.7, Max: 4939.7},
			&RemittanceReservationRequiredExternalRefRule{Message: "remittance reservation needs an entry"},
			&RemittanceReservationRequiredCodeRule{Message: "remittance reservation needs this field"},
			&RemittanceReservationCodePrefixRule{Prefix: "OPS"},
			&RemittanceReservationArchivedGuardRule{Limit: 120},
		},
	}
}

// RemittanceReservationStore keeps remittance reservations by code.
type RemittanceReservationStore interface {
	Find(code string) (*RemittanceReservation, bool)
	Save(item *RemittanceReservation)
	Remove(code string) bool
	List() []*RemittanceReservation
}

// MemoryRemittanceReservationStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceReservationStore struct {
	Items map[string]*RemittanceReservation
	Order []string
}

var _ RemittanceReservationStore = (*MemoryRemittanceReservationStore)(nil)

func (m *MemoryRemittanceReservationStore) Find(code string) (*RemittanceReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceReservationStore) Save(item *RemittanceReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceReservationStore) Remove(code string) bool {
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

func (m *MemoryRemittanceReservationStore) List() []*RemittanceReservation {
	out := []*RemittanceReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceReservationStore() RemittanceReservationStore {
	return &MemoryRemittanceReservationStore{Items: map[string]*RemittanceReservation{}, Order: []string{}}
}

// CachedRemittanceReservationStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceReservationStore struct {
	Inner  RemittanceReservationStore
	Cache  *cache.TTLCache[*RemittanceReservation]
	Hits   int
	Misses int
}

var _ RemittanceReservationStore = (*CachedRemittanceReservationStore)(nil)

func (c *CachedRemittanceReservationStore) Find(code string) (*RemittanceReservation, bool) {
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

func (c *CachedRemittanceReservationStore) Save(item *RemittanceReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceReservationStore) List() []*RemittanceReservation {
	return c.Inner.List()
}

func NewCachedRemittanceReservationStore(inner RemittanceReservationStore, ttl int, clockValue clock.Clock) RemittanceReservationStore {
	return &CachedRemittanceReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceReservationQuery selects remittance reservations. Empty fields match all.
type RemittanceReservationQuery struct {
	Source             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (r *RemittanceReservationQuery) Matches(item *RemittanceReservation) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.DurationMinutes < r.MinDurationMinutes {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceReservationQuery) Apply(items []*RemittanceReservation) []*RemittanceReservation {
	matched := collections.Filter(items, func(candidate *RemittanceReservation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceReservations(store RemittanceReservationStore, query *RemittanceReservationQuery) []*RemittanceReservation {
	return query.Apply(store.List())
}

// RemittanceReservationView how screens and exports show a remittance reservation.
type RemittanceReservationView struct {
	Code            string
	TitleText       string
	ArchivedText    string
	ExternalRef     string
	DurationMinutes string
	Source          string
	MarginRateText  string
	StatusLabel     string
}

func ToRemittanceReservationView(item *RemittanceReservation) *RemittanceReservationView {
	return &RemittanceReservationView{
		Code:            item.Code,
		TitleText:       item.Title,
		ArchivedText:    fmt.Sprintf("%v", item.Archived),
		ExternalRef:     item.ExternalRef,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Source:          item.Source,
		MarginRateText:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceReservationViews(items []*RemittanceReservation) []*RemittanceReservationView {
	views := []*RemittanceReservationView{}
	for _, item := range items {
		views = append(views, ToRemittanceReservationView(item))
	}
	return views
}

func SumRemittanceReservationView(view *RemittanceReservationView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedMarginRate, nil
}

// RemittanceReservationCoordinator moves remittance reservations through their life cycle and keeps a journal
// of what it did.
type RemittanceReservationCoordinator struct {
	Store     RemittanceReservationStore
	Validator *RemittanceReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RemittanceReservationCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceReservationCoordinator) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance reservation %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceReservationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RemittanceReservationCoordinator) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance reservation %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceReservationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RemittanceReservationCoordinator) ReviewStale(cutoff int) int {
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

func NewRemittanceReservationCoordinator(store RemittanceReservationStore, clockValue clock.Clock) *RemittanceReservationCoordinator {
	return &RemittanceReservationCoordinator{
		Store:     store,
		Validator: DefaultRemittanceReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// RemittanceReservationBudgetFit counts how many amounts fit in a budget of 64373.0, in order.
func RemittanceReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64373.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeRemittanceReservationCode puts a remittance reservation code in its canonical RR- form.
func NormalizeRemittanceReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RR-") {
		return clean
	}
	return fmt.Sprintf("RR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RemittanceReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
