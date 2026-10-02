package appointmentprofile

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentReservationStatus where a appointment reservation is in its life cycle.
type AppointmentReservationStatus string

const (
	AppointmentReservationStatusCreated   AppointmentReservationStatus = "created"
	AppointmentReservationStatusValidated AppointmentReservationStatus = "validated"
	AppointmentReservationStatusPublished AppointmentReservationStatus = "published"
	AppointmentReservationStatusRetired   AppointmentReservationStatus = "retired"
)

// AppointmentReservation is one appointment reservation, with what the planners need to act on it.
type AppointmentReservation struct {
	Code      string
	Name      string
	Channel   string
	Visible   bool
	Minimum   float64
	VendorID  string
	Archived  bool
	Discount  float64
	Active    bool
	GraceDays int
	Ceiling   float64
	Status    AppointmentReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentReservation) IsTerminal() bool {
	switch a.Status {
	case AppointmentReservationStatusRetired:
		return true
	}
	return false
}

func (a *AppointmentReservation) CanMoveTo(next AppointmentReservationStatus) bool {
	switch a.Status {
	case AppointmentReservationStatusCreated:
		return next == AppointmentReservationStatusRetired
	case AppointmentReservationStatusValidated:
		return next == AppointmentReservationStatusPublished || next == AppointmentReservationStatusRetired
	case AppointmentReservationStatusPublished:
		return next == AppointmentReservationStatusRetired
	}
	return false
}

func (a *AppointmentReservation) MoveTo(next AppointmentReservationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment reservation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentReservation) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AppointmentReservation) NetVolume() float64 {
	return math.Round(a.Minimum*float64(a.GraceDays)*100) / 100
}

func (a *AppointmentReservation) Copy() *AppointmentReservation {
	return &AppointmentReservation{
		Code:      a.Code,
		Name:      a.Name,
		Channel:   a.Channel,
		Visible:   a.Visible,
		Minimum:   a.Minimum,
		VendorID:  a.VendorID,
		Archived:  a.Archived,
		Discount:  a.Discount,
		Active:    a.Active,
		GraceDays: a.GraceDays,
		Ceiling:   a.Ceiling,
		Status:    a.Status,
	}
}

func (a *AppointmentReservation) GroupKey() string {
	return text.Normalize(a.Channel)
}

// NewAppointmentReservation starts a appointment reservation in status created.
func NewAppointmentReservation(code string, name string) *AppointmentReservation {
	return &AppointmentReservation{
		Code:      code,
		Name:      name,
		Channel:   "",
		Visible:   false,
		Minimum:   0.0,
		VendorID:  "",
		Archived:  false,
		Discount:  0.0,
		Active:    false,
		GraceDays: 0,
		Ceiling:   0.0,
		Status:    AppointmentReservationStatusCreated,
	}
}

// AppointmentReservationRule is a rule a appointment reservation must pass. Check returns its problems, or
// none.
type AppointmentReservationRule interface {
	Check(item *AppointmentReservation) []string
}

type AppointmentReservationVisibleGuardRule struct {
	Limit float64
}

var _ AppointmentReservationRule = (*AppointmentReservationVisibleGuardRule)(nil)

func (a *AppointmentReservationVisibleGuardRule) Check(item *AppointmentReservation) []string {
	if item.Visible && item.Minimum > a.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while visible", item.Minimum, a.Limit)}
	}
	return []string{}
}

type AppointmentReservationVendorIDLengthRule struct {
	MaxLength int
}

var _ AppointmentReservationRule = (*AppointmentReservationVendorIDLengthRule)(nil)

func (a *AppointmentReservationVendorIDLengthRule) Check(item *AppointmentReservation) []string {
	size := len(item.VendorID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentReservationMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentReservationRule = (*AppointmentReservationMinimumRangeRule)(nil)

func (a *AppointmentReservationMinimumRangeRule) Check(item *AppointmentReservation) []string {
	value := item.Minimum
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, a.Max))
	}
	return problems
}

// AppointmentReservationValidator runs every rule of a appointment reservation.
type AppointmentReservationValidator struct {
	Rules []AppointmentReservationRule
}

func (a *AppointmentReservationValidator) Validate(item *AppointmentReservation) []string {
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

func (a *AppointmentReservationValidator) RequireValid(item *AppointmentReservation) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentReservationValidator) ValidateAll(items []*AppointmentReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentReservationValidator() *AppointmentReservationValidator {
	return &AppointmentReservationValidator{
		Rules: []AppointmentReservationRule{
			&AppointmentReservationVisibleGuardRule{Limit: 2.6},
			&AppointmentReservationVendorIDLengthRule{MaxLength: 80},
			&AppointmentReservationMinimumRangeRule{Min: 0.2, Max: 2417.7},
		},
	}
}

// AppointmentReservationStore keeps appointment reservations by code.
type AppointmentReservationStore interface {
	Find(code string) (*AppointmentReservation, bool)
	Save(item *AppointmentReservation)
	Remove(code string) bool
	List() []*AppointmentReservation
}

// MemoryAppointmentReservationStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentReservationStore struct {
	Items map[string]*AppointmentReservation
	Order []string
}

var _ AppointmentReservationStore = (*MemoryAppointmentReservationStore)(nil)

func (m *MemoryAppointmentReservationStore) Find(code string) (*AppointmentReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentReservationStore) Save(item *AppointmentReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentReservationStore) Remove(code string) bool {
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

func (m *MemoryAppointmentReservationStore) List() []*AppointmentReservation {
	out := []*AppointmentReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentReservationStore() AppointmentReservationStore {
	return &MemoryAppointmentReservationStore{Items: map[string]*AppointmentReservation{}, Order: []string{}}
}

// CachedAppointmentReservationStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentReservationStore struct {
	Inner  AppointmentReservationStore
	Cache  *cache.TTLCache[*AppointmentReservation]
	Hits   int
	Misses int
}

var _ AppointmentReservationStore = (*CachedAppointmentReservationStore)(nil)

func (c *CachedAppointmentReservationStore) Find(code string) (*AppointmentReservation, bool) {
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

func (c *CachedAppointmentReservationStore) Save(item *AppointmentReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentReservationStore) List() []*AppointmentReservation {
	return c.Inner.List()
}

func NewCachedAppointmentReservationStore(inner AppointmentReservationStore, ttl int, clockValue clock.Clock) AppointmentReservationStore {
	return &CachedAppointmentReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentReservation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentReservationQuery selects appointment reservations. Empty fields match all.
type AppointmentReservationQuery struct {
	Channel    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (a *AppointmentReservationQuery) Matches(item *AppointmentReservation) bool {
	if a.Channel != "" && text.Normalize(item.Channel) != text.Normalize(a.Channel) {
		return false
	}
	if item.Ceiling < a.MinCeiling {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentReservationQuery) Apply(items []*AppointmentReservation) []*AppointmentReservation {
	matched := collections.Filter(items, func(candidate *AppointmentReservation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentReservations(store AppointmentReservationStore, query *AppointmentReservationQuery) []*AppointmentReservation {
	return query.Apply(store.List())
}

// AppointmentReservationAdjuster is one step of the appointment reservation calculation.
type AppointmentReservationAdjuster interface {
	Describe() string
	Adjust(item *AppointmentReservation, value float64) float64
}

type RoundingAppointmentReservationAdjuster struct {
	Step float64
}

var _ AppointmentReservationAdjuster = (*RoundingAppointmentReservationAdjuster)(nil)

func (r *RoundingAppointmentReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentReservationAdjuster) Adjust(item *AppointmentReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAppointmentReservationAdjuster struct {
	Minimum float64
}

var _ AppointmentReservationAdjuster = (*MinimumAppointmentReservationAdjuster)(nil)

func (m *MinimumAppointmentReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentReservationAdjuster) Adjust(item *AppointmentReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAppointmentReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentReservationAdjuster = (*FlaggedAppointmentReservationAdjuster)(nil)

func (f *FlaggedAppointmentReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentReservationAdjuster) Adjust(item *AppointmentReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentAppointmentReservationAdjuster struct {
	Percent float64
}

var _ AppointmentReservationAdjuster = (*PercentAppointmentReservationAdjuster)(nil)

func (p *PercentAppointmentReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentReservationAdjuster) Adjust(item *AppointmentReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredAppointmentReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentReservationAdjuster = (*TieredAppointmentReservationAdjuster)(nil)

func (tara *TieredAppointmentReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tara.Bounds))
}

func (tara *TieredAppointmentReservationAdjuster) Adjust(item *AppointmentReservation, value float64) float64 {
	for index := range len(tara.Bounds) {
		if value <= tara.Bounds[index] && index < len(tara.Rates) {
			return value * tara.Rates[index]
		}
	}
	return value
}

// AppointmentReservationEngine runs the appointment reservation steps in order and keeps a trace of each.
type AppointmentReservationEngine struct {
	Steps   []AppointmentReservationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentReservationEngine) Compute(item *AppointmentReservation) float64 {
	current := item.NetVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentReservationEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentReservationEngine) EvaluateAll(items []*AppointmentReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAppointmentReservationEngine(flagsValue *flags.Registry) *AppointmentReservationEngine {
	return &AppointmentReservationEngine{
		Steps: []AppointmentReservationAdjuster{
			&RoundingAppointmentReservationAdjuster{Step: 0.1},
			&MinimumAppointmentReservationAdjuster{Minimum: 28.7},
			&FlaggedAppointmentReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "appointment-reservation-tiered",
				Percent: -8.6,
			},
			&PercentAppointmentReservationAdjuster{Percent: 1.0},
			&TieredAppointmentReservationAdjuster{
				Bounds: []float64{2070.0, 3456.0},
				Rates:  []float64{1.16, 0.87},
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 25439.3,
	}
}

// AppointmentReservationView how screens and exports show a appointment reservation.
type AppointmentReservationView struct {
	Code         string
	Name         string
	ChannelText  string
	Visible      string
	Minimum      string
	VendorID     string
	ArchivedText string
	DiscountText string
	ActiveText   string
	GraceDays    string
	Ceiling      string
	StatusLabel  string
}

func ToAppointmentReservationView(item *AppointmentReservation) *AppointmentReservationView {
	return &AppointmentReservationView{
		Code:         text.Truncate(item.Code, 80),
		Name:         item.Name,
		ChannelText:  item.Channel,
		Visible:      fmt.Sprintf("%v", item.Visible),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		VendorID:     item.VendorID,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentReservationViews(items []*AppointmentReservation) []*AppointmentReservationView {
	views := []*AppointmentReservationView{}
	for _, item := range items {
		views = append(views, ToAppointmentReservationView(item))
	}
	return views
}

func SumAppointmentReservationView(view *AppointmentReservationView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedMinimum + parsedDiscount + float64(parsedGraceDays), nil
}

// AppointmentReservationDesk moves appointment reservations through their life cycle and keeps a journal of
// what it did.
type AppointmentReservationDesk struct {
	Store     AppointmentReservationStore
	Validator *AppointmentReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentReservationEngine
}

func (a *AppointmentReservationDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentReservationDesk) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment reservation %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentReservationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (a *AppointmentReservationDesk) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment reservation %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentReservationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (a *AppointmentReservationDesk) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment reservation %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentReservationDesk) ReviewStale(cutoff int) int {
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

func NewAppointmentReservationDesk(store AppointmentReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *AppointmentReservationDesk {
	return &AppointmentReservationDesk{
		Store:     store,
		Validator: DefaultAppointmentReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentReservationEngine(flagsValue),
	}
}

func AppointmentReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ProbeAppointmentReservation runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentReservation() int {
	policy := retry.DefaultPolicy("appointment-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAppointmentReservation names the band a appointment reservation score falls in.
func ClassifyAppointmentReservation(score float64) string {
	if score < 29.7 {
		return "low"
	}
	if score < 37.0 {
		return "high"
	}
	if score < 49.0 {
		return "ok"
	}
	return "watch"
}
