package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualReservationStatus where a accrual reservation is in its life cycle.
type AccrualReservationStatus string

const (
	AccrualReservationStatusRequested AccrualReservationStatus = "requested"
	AccrualReservationStatusGranted   AccrualReservationStatus = "granted"
	AccrualReservationStatusRevoked   AccrualReservationStatus = "revoked"
	AccrualReservationStatusExpired   AccrualReservationStatus = "expired"
)

// AccrualReservation is a accrual reservation. Its code is unique within a tenant.
type AccrualReservation struct {
	Code         string
	Title        string
	Name         string
	Description  string
	Channel      string
	ShelfCode    string
	Approved     bool
	Phone        string
	Capacity     int
	ReorderPoint int
	Status       AccrualReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualReservation) IsTerminal() bool {
	switch a.Status {
	case AccrualReservationStatusExpired:
		return true
	}
	return false
}

func (a *AccrualReservation) CanMoveTo(next AccrualReservationStatus) bool {
	switch a.Status {
	case AccrualReservationStatusRequested:
		switch next {
		case AccrualReservationStatusGranted:
			return true
		}
		return false
	case AccrualReservationStatusGranted:
		switch next {
		case AccrualReservationStatusRevoked:
			return true
		}
		return false
	case AccrualReservationStatusRevoked:
		return next == AccrualReservationStatusExpired
	}
	return false
}

func (a *AccrualReservation) MoveTo(next AccrualReservationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual reservation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualReservation) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AccrualReservation) NetExposure() float64 {
	return math.Round((float64(a.Capacity)+float64(a.ReorderPoint))*100) / 100
}

func (a *AccrualReservation) Copy() *AccrualReservation {
	return &AccrualReservation{
		Code:         a.Code,
		Title:        a.Title,
		Name:         a.Name,
		Description:  a.Description,
		Channel:      a.Channel,
		ShelfCode:    a.ShelfCode,
		Approved:     a.Approved,
		Phone:        a.Phone,
		Capacity:     a.Capacity,
		ReorderPoint: a.ReorderPoint,
		Status:       a.Status,
	}
}

func (a *AccrualReservation) GroupKey() string {
	return text.Normalize(a.Channel)
}

// NewAccrualReservation starts a accrual reservation in status requested.
func NewAccrualReservation(code string, title string) *AccrualReservation {
	return &AccrualReservation{
		Code:         code,
		Title:        title,
		Name:         "",
		Description:  "",
		Channel:      "",
		ShelfCode:    "",
		Approved:     false,
		Phone:        "",
		Capacity:     0,
		ReorderPoint: 0,
		Status:       AccrualReservationStatusRequested,
	}
}

// AccrualReservationRule is a rule a accrual reservation must pass. Check returns its problems, or none.
type AccrualReservationRule interface {
	Check(item *AccrualReservation) []string
}

type AccrualReservationApprovedGuardRule struct {
	Limit int
}

var _ AccrualReservationRule = (*AccrualReservationApprovedGuardRule)(nil)

func (a *AccrualReservationApprovedGuardRule) Check(item *AccrualReservation) []string {
	if item.Approved && item.Capacity > a.Limit {
		return []string{fmt.Sprintf("capacity %v exceeds %v while approved", item.Capacity, a.Limit)}
	}
	return []string{}
}

type AccrualReservationAllowedTitleRule struct {
	Allowed []string
}

var _ AccrualReservationRule = (*AccrualReservationAllowedTitleRule)(nil)

func (a *AccrualReservationAllowedTitleRule) Check(item *AccrualReservation) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type AccrualReservationReorderPointRangeRule struct {
	Min int
	Max int
}

var _ AccrualReservationRule = (*AccrualReservationReorderPointRangeRule)(nil)

func (a *AccrualReservationReorderPointRangeRule) Check(item *AccrualReservation) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualReservationNameLengthRule struct {
	MaxLength int
}

var _ AccrualReservationRule = (*AccrualReservationNameLengthRule)(nil)

func (a *AccrualReservationNameLengthRule) Check(item *AccrualReservation) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualReservationRequiredCodeRule struct {
	Message string
}

var _ AccrualReservationRule = (*AccrualReservationRequiredCodeRule)(nil)

func (a *AccrualReservationRequiredCodeRule) Check(item *AccrualReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualReservationValidator runs every rule of a accrual reservation.
type AccrualReservationValidator struct {
	Rules []AccrualReservationRule
}

func (a *AccrualReservationValidator) Validate(item *AccrualReservation) []string {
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

func (a *AccrualReservationValidator) RequireValid(item *AccrualReservation) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualReservationValidator) ValidateAll(items []*AccrualReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualReservationValidator() *AccrualReservationValidator {
	return &AccrualReservationValidator{
		Rules: []AccrualReservationRule{
			&AccrualReservationApprovedGuardRule{Limit: 120},
			&AccrualReservationAllowedTitleRule{Allowed: []string{"default"}},
			&AccrualReservationReorderPointRangeRule{Min: 32, Max: 32},
			&AccrualReservationNameLengthRule{MaxLength: 86400},
			&AccrualReservationRequiredCodeRule{Message: "accrual reservation needs this field"},
		},
	}
}

// AccrualReservationStore keeps accrual reservations by code.
type AccrualReservationStore interface {
	Find(code string) (*AccrualReservation, bool)
	Save(item *AccrualReservation)
	Remove(code string) bool
	List() []*AccrualReservation
}

// MemoryAccrualReservationStore keeps records in memory, in the order they were first saved.
type MemoryAccrualReservationStore struct {
	Items map[string]*AccrualReservation
	Order []string
}

var _ AccrualReservationStore = (*MemoryAccrualReservationStore)(nil)

func (m *MemoryAccrualReservationStore) Find(code string) (*AccrualReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualReservationStore) Save(item *AccrualReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualReservationStore) Remove(code string) bool {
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

func (m *MemoryAccrualReservationStore) List() []*AccrualReservation {
	out := []*AccrualReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualReservationStore() AccrualReservationStore {
	return &MemoryAccrualReservationStore{Items: map[string]*AccrualReservation{}, Order: []string{}}
}

// CachedAccrualReservationStore serves reads from a short-lived cache in front of another store.
type CachedAccrualReservationStore struct {
	Inner  AccrualReservationStore
	Cache  *cache.TTLCache[*AccrualReservation]
	Hits   int
	Misses int
}

var _ AccrualReservationStore = (*CachedAccrualReservationStore)(nil)

func (c *CachedAccrualReservationStore) Find(code string) (*AccrualReservation, bool) {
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

func (c *CachedAccrualReservationStore) Save(item *AccrualReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualReservationStore) List() []*AccrualReservation {
	return c.Inner.List()
}

func NewCachedAccrualReservationStore(inner AccrualReservationStore, ttl int, clockValue clock.Clock) AccrualReservationStore {
	return &CachedAccrualReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualReservationQuery selects accrual reservations. Empty fields match all.
type AccrualReservationQuery struct {
	Channel         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (a *AccrualReservationQuery) Matches(item *AccrualReservation) bool {
	if a.Channel != "" && text.Normalize(item.Channel) != text.Normalize(a.Channel) {
		return false
	}
	if item.ReorderPoint < a.MinReorderPoint {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualReservationQuery) Apply(items []*AccrualReservation) []*AccrualReservation {
	matched := collections.Filter(items, func(candidate *AccrualReservation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualReservations(store AccrualReservationStore, query *AccrualReservationQuery) []*AccrualReservation {
	return query.Apply(store.List())
}

// AccrualReservationFactor is one step of the accrual reservation calculation.
type AccrualReservationFactor interface {
	Describe() string
	Adjust(item *AccrualReservation, value float64) float64
}

type RoundingAccrualReservationAdjuster struct {
	Step float64
}

var _ AccrualReservationFactor = (*RoundingAccrualReservationAdjuster)(nil)

func (r *RoundingAccrualReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualReservationAdjuster) Adjust(item *AccrualReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type AccrualReservationCapacityOffsetAdjuster struct {
	Weight float64
}

var _ AccrualReservationFactor = (*AccrualReservationCapacityOffsetAdjuster)(nil)

func (a *AccrualReservationCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", a.Weight)
}

func (a *AccrualReservationCapacityOffsetAdjuster) Adjust(item *AccrualReservation, value float64) float64 {
	return value + float64(item.Capacity)*a.Weight
}

type ChannelAccrualReservationAdjuster struct {
	Factors map[string]float64
}

var _ AccrualReservationFactor = (*ChannelAccrualReservationAdjuster)(nil)

func (c *ChannelAccrualReservationAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelAccrualReservationAdjuster) Adjust(item *AccrualReservation, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAccrualReservationAdjuster struct {
	Percent float64
}

var _ AccrualReservationFactor = (*PercentAccrualReservationAdjuster)(nil)

func (p *PercentAccrualReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualReservationAdjuster) Adjust(item *AccrualReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAccrualReservationAdjuster struct {
	Cap float64
}

var _ AccrualReservationFactor = (*CapAccrualReservationAdjuster)(nil)

func (c *CapAccrualReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualReservationAdjuster) Adjust(item *AccrualReservation, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAccrualReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualReservationFactor = (*TieredAccrualReservationAdjuster)(nil)

func (tara *TieredAccrualReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tara.Bounds))
}

func (tara *TieredAccrualReservationAdjuster) Adjust(item *AccrualReservation, value float64) float64 {
	for index := range len(tara.Bounds) {
		if value <= tara.Bounds[index] && index < len(tara.Rates) {
			return value * tara.Rates[index]
		}
	}
	return value
}

// AccrualReservationEngine runs the accrual reservation steps in order and keeps a trace of each.
type AccrualReservationEngine struct {
	Steps   []AccrualReservationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualReservationEngine) Run(item *AccrualReservation) float64 {
	current := item.NetExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualReservationEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualReservationEngine) EvaluateAll(items []*AccrualReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAccrualReservationEngine() *AccrualReservationEngine {
	return &AccrualReservationEngine{
		Steps: []AccrualReservationFactor{
			&RoundingAccrualReservationAdjuster{Step: 5.0},
			&AccrualReservationCapacityOffsetAdjuster{Weight: 1.6},
			&ChannelAccrualReservationAdjuster{
				Factors: map[string]float64{"east": 1.36, "south": 0.92, "online": 0.75},
			},
			&PercentAccrualReservationAdjuster{Percent: -17.9},
			&CapAccrualReservationAdjuster{Cap: 33465.0},
			&TieredAccrualReservationAdjuster{Bounds: []float64{8212.0, 8222.0}, Rates: []float64{0.94, 1.05}},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 58664.6,
	}
}

// AccrualReservationView how screens and exports show a accrual reservation.
type AccrualReservationView struct {
	CodeText     string
	Title        string
	Name         string
	Description  string
	Channel      string
	ShelfCode    string
	Approved     string
	PhoneText    string
	Capacity     string
	ReorderPoint string
	StatusLabel  string
}

func ToAccrualReservationView(item *AccrualReservation) *AccrualReservationView {
	return &AccrualReservationView{
		CodeText:     item.Code,
		Title:        item.Title,
		Name:         item.Name,
		Description:  text.Truncate(item.Description, 64),
		Channel:      item.Channel,
		ShelfCode:    item.ShelfCode,
		Approved:     fmt.Sprintf("%v", item.Approved),
		PhoneText:    item.Phone,
		Capacity:     strconv.Itoa(item.Capacity),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualReservationViews(items []*AccrualReservation) []*AccrualReservationView {
	views := []*AccrualReservationView{}
	for _, item := range items {
		views = append(views, ToAccrualReservationView(item))
	}
	return views
}

func SumAccrualReservationView(view *AccrualReservationView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedReorderPoint), nil
}

// AccrualReservationDesk moves accrual reservations through their life cycle and keeps a journal of what it
// did.
type AccrualReservationDesk struct {
	Store     AccrualReservationStore
	Validator *AccrualReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualReservationEngine
}

func (a *AccrualReservationDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualReservationDesk) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual reservation %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualReservationStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AccrualReservationDesk) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual reservation %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualReservationStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AccrualReservationDesk) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual reservation %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualReservationDesk) ReviewStale(cutoff int) int {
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

func NewAccrualReservationDesk(store AccrualReservationStore, clockValue clock.Clock) *AccrualReservationDesk {
	return &AccrualReservationDesk{
		Store:     store,
		Validator: DefaultAccrualReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualReservationEngine(),
	}
}

// AccrualReservationBudgetFit counts how many amounts fit in a budget of 99170.0, in order.
func AccrualReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99170.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeAccrualReservation runs the default retry policy against a probe that succeeds late.
func ProbeAccrualReservation() int {
	policy := retry.DefaultPolicy("accrual-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
