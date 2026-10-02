package threshold

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeReservationStatus where a dispute reservation is in its life cycle.
type DisputeReservationStatus string

const (
	DisputeReservationStatusPlanned    DisputeReservationStatus = "planned"
	DisputeReservationStatusScheduled  DisputeReservationStatus = "scheduled"
	DisputeReservationStatusInProgress DisputeReservationStatus = "in_progress"
	DisputeReservationStatusCompleted  DisputeReservationStatus = "completed"
	DisputeReservationStatusCancelled  DisputeReservationStatus = "cancelled"
)

// DisputeReservation is one dispute reservation, with what the planners need to act on it.
type DisputeReservation struct {
	Code      string
	Name      string
	EndsAt    int
	TaxCode   string
	Segment   string
	Limit     int
	UpdatedAt int
	Region    string
	Approved  bool
	Notes     string
	Archived  bool
	Status    DisputeReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeReservation) IsTerminal() bool {
	switch d.Status {
	case DisputeReservationStatusCancelled:
		return true
	}
	return false
}

func (d *DisputeReservation) CanMoveTo(next DisputeReservationStatus) bool {
	switch d.Status {
	case DisputeReservationStatusPlanned:
		return next == DisputeReservationStatusScheduled
	case DisputeReservationStatusScheduled:
		return next == DisputeReservationStatusInProgress || next == DisputeReservationStatusCompleted
	case DisputeReservationStatusInProgress:
		return next == DisputeReservationStatusCompleted
	case DisputeReservationStatusCompleted:
		switch next {
		case DisputeReservationStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeReservation) MoveTo(next DisputeReservationStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute reservation %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeReservation) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DisputeReservation) NetExposure() float64 {
	return math.Round((float64(d.UpdatedAt)-float64(d.EndsAt))*100) / 100
}

func (d *DisputeReservation) Copy() *DisputeReservation {
	return &DisputeReservation{
		Code:      d.Code,
		Name:      d.Name,
		EndsAt:    d.EndsAt,
		TaxCode:   d.TaxCode,
		Segment:   d.Segment,
		Limit:     d.Limit,
		UpdatedAt: d.UpdatedAt,
		Region:    d.Region,
		Approved:  d.Approved,
		Notes:     d.Notes,
		Archived:  d.Archived,
		Status:    d.Status,
	}
}

func (d *DisputeReservation) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDisputeReservation starts a dispute reservation in status planned.
func NewDisputeReservation(code string, name string) *DisputeReservation {
	return &DisputeReservation{
		Code:      code,
		Name:      name,
		EndsAt:    0,
		TaxCode:   "",
		Segment:   "",
		Limit:     0,
		UpdatedAt: 0,
		Region:    "",
		Approved:  false,
		Notes:     "",
		Archived:  false,
		Status:    DisputeReservationStatusPlanned,
	}
}

// DisputeReservationRule is a rule a dispute reservation must pass. Check returns its problems, or none.
type DisputeReservationRule interface {
	Check(item *DisputeReservation) []string
}

type DisputeReservationCodeLengthRule struct {
	MaxLength int
}

var _ DisputeReservationRule = (*DisputeReservationCodeLengthRule)(nil)

func (d *DisputeReservationCodeLengthRule) Check(item *DisputeReservation) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeReservationRequiredSegmentRule struct {
	Message string
}

var _ DisputeReservationRule = (*DisputeReservationRequiredSegmentRule)(nil)

func (d *DisputeReservationRequiredSegmentRule) Check(item *DisputeReservation) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeReservationTaxCodeLengthRule struct {
	MaxLength int
}

var _ DisputeReservationRule = (*DisputeReservationTaxCodeLengthRule)(nil)

func (d *DisputeReservationTaxCodeLengthRule) Check(item *DisputeReservation) []string {
	size := len(item.TaxCode)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeReservationApprovedGuardRule struct {
	Limit int
}

var _ DisputeReservationRule = (*DisputeReservationApprovedGuardRule)(nil)

func (d *DisputeReservationApprovedGuardRule) Check(item *DisputeReservation) []string {
	if item.Approved && item.EndsAt > d.Limit {
		return []string{fmt.Sprintf("ends at %v exceeds %v while approved", item.EndsAt, d.Limit)}
	}
	return []string{}
}

type DisputeReservationRequiredNameRule struct {
	Message string
}

var _ DisputeReservationRule = (*DisputeReservationRequiredNameRule)(nil)

func (d *DisputeReservationRequiredNameRule) Check(item *DisputeReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeReservationValidator runs every rule of a dispute reservation.
type DisputeReservationValidator struct {
	Rules []DisputeReservationRule
}

func (d *DisputeReservationValidator) Validate(item *DisputeReservation) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeReservationValidator) RequireValid(item *DisputeReservation) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeReservationValidator) ValidateAll(items []*DisputeReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeReservationValidator() *DisputeReservationValidator {
	return &DisputeReservationValidator{
		Rules: []DisputeReservationRule{
			&DisputeReservationCodeLengthRule{MaxLength: 120},
			&DisputeReservationRequiredSegmentRule{Message: "dispute reservation needs this field"},
			&DisputeReservationTaxCodeLengthRule{MaxLength: 32},
			&DisputeReservationApprovedGuardRule{Limit: 255},
			&DisputeReservationRequiredNameRule{Message: "dispute reservation needs a value"},
		},
	}
}

// DisputeReservationStore keeps dispute reservations by code.
type DisputeReservationStore interface {
	Find(code string) (*DisputeReservation, bool)
	Save(item *DisputeReservation)
	Remove(code string) bool
	List() []*DisputeReservation
}

// MemoryDisputeReservationStore keeps records in memory, in the order they were first saved.
type MemoryDisputeReservationStore struct {
	Items map[string]*DisputeReservation
	Order []string
}

var _ DisputeReservationStore = (*MemoryDisputeReservationStore)(nil)

func (m *MemoryDisputeReservationStore) Find(code string) (*DisputeReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeReservationStore) Save(item *DisputeReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeReservationStore) Remove(code string) bool {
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

func (m *MemoryDisputeReservationStore) List() []*DisputeReservation {
	out := []*DisputeReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeReservationStore() DisputeReservationStore {
	return &MemoryDisputeReservationStore{Items: map[string]*DisputeReservation{}, Order: []string{}}
}

// CachedDisputeReservationStore serves reads from a short-lived cache in front of another store.
type CachedDisputeReservationStore struct {
	Inner  DisputeReservationStore
	Cache  *cache.TTLCache[*DisputeReservation]
	Hits   int
	Misses int
}

var _ DisputeReservationStore = (*CachedDisputeReservationStore)(nil)

func (c *CachedDisputeReservationStore) Find(code string) (*DisputeReservation, bool) {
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

func (c *CachedDisputeReservationStore) Save(item *DisputeReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeReservationStore) List() []*DisputeReservation {
	return c.Inner.List()
}

func NewCachedDisputeReservationStore(inner DisputeReservationStore, ttl int, clockValue clock.Clock) DisputeReservationStore {
	return &CachedDisputeReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeReservationQuery selects dispute reservations. Empty fields match all.
type DisputeReservationQuery struct {
	Segment   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (d *DisputeReservationQuery) Matches(item *DisputeReservation) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.EndsAt < d.MinEndsAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeReservationQuery) Apply(items []*DisputeReservation) []*DisputeReservation {
	matched := collections.Filter(items, func(candidate *DisputeReservation) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeReservations(store DisputeReservationStore, query *DisputeReservationQuery) []*DisputeReservation {
	return query.Apply(store.List())
}

// DisputeReservationModifier is one step of the dispute reservation calculation.
type DisputeReservationModifier interface {
	Describe() string
	Adjust(item *DisputeReservation, value float64) float64
}

type MinimumDisputeReservationAdjuster struct {
	Minimum float64
}

var _ DisputeReservationModifier = (*MinimumDisputeReservationAdjuster)(nil)

func (m *MinimumDisputeReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDisputeReservationAdjuster) Adjust(item *DisputeReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedDisputeReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeReservationModifier = (*FlaggedDisputeReservationAdjuster)(nil)

func (f *FlaggedDisputeReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeReservationAdjuster) Adjust(item *DisputeReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDisputeReservationAdjuster struct {
	Percent float64
}

var _ DisputeReservationModifier = (*PercentDisputeReservationAdjuster)(nil)

func (p *PercentDisputeReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeReservationAdjuster) Adjust(item *DisputeReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DisputeReservationEngine runs the dispute reservation steps in order and keeps a trace of each.
type DisputeReservationEngine struct {
	Steps   []DisputeReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeReservationEngine) Evaluate(item *DisputeReservation) float64 {
	current := item.NetExposure()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DisputeReservationEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeReservationEngine) EvaluateAll(items []*DisputeReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeReservationEngine(flagsValue *flags.Registry) *DisputeReservationEngine {
	return &DisputeReservationEngine{
		Steps: []DisputeReservationModifier{
			&MinimumDisputeReservationAdjuster{Minimum: 11.3},
			&FlaggedDisputeReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "dispute-reservation-batched",
				Percent: 5.0,
			},
			&PercentDisputeReservationAdjuster{Percent: -22.0},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 43919.8,
	}
}

// DisputeReservationView how screens and exports show a dispute reservation.
type DisputeReservationView struct {
	Code         string
	Name         string
	EndsAt       string
	TaxCode      string
	Segment      string
	Limit        string
	UpdatedAt    string
	Region       string
	Approved     string
	NotesText    string
	ArchivedText string
	StatusLabel  string
}

func ToDisputeReservationView(item *DisputeReservation) *DisputeReservationView {
	return &DisputeReservationView{
		Code:         item.Code,
		Name:         item.Name,
		EndsAt:       strconv.Itoa(item.EndsAt),
		TaxCode:      text.Truncate(item.TaxCode, 120),
		Segment:      item.Segment,
		Limit:        strconv.Itoa(item.Limit),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Region:       item.Region,
		Approved:     fmt.Sprintf("%v", item.Approved),
		NotesText:    item.Notes,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeReservationViews(items []*DisputeReservation) []*DisputeReservationView {
	views := []*DisputeReservationView{}
	for _, item := range items {
		views = append(views, ToDisputeReservationView(item))
	}
	return views
}

func SumDisputeReservationView(view *DisputeReservationView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedLimit) + float64(parsedUpdatedAt), nil
}

// DisputeReservationDesk moves dispute reservations through their life cycle and keeps a journal of what it
// did.
type DisputeReservationDesk struct {
	Store     DisputeReservationStore
	Validator *DisputeReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeReservationEngine
}

func (d *DisputeReservationDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeReservationDesk) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute reservation %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeReservationStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DisputeReservationDesk) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute reservation %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeReservationStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DisputeReservationDesk) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute reservation %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeReservationDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDisputeReservationDesk(store DisputeReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *DisputeReservationDesk {
	return &DisputeReservationDesk{
		Store:     store,
		Validator: DefaultDisputeReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeReservationEngine(flagsValue),
	}
}

// NormalizeDisputeReservationCode puts a dispute reservation code in its canonical DR- form.
func NormalizeDisputeReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DR-") {
		return clean
	}
	return fmt.Sprintf("DR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeDisputeReservation runs the default retry policy against a probe that succeeds late.
func ProbeDisputeReservation() int {
	policy := retry.DefaultPolicy("dispute-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
