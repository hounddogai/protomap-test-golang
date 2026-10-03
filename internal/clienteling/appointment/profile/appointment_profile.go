// Package profile holds the appointment profile records of clienteling's appointment work, and the rules,
// stores, and calculations around them.
package profile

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

// AppointmentProfileStatus where a appointment profile is in its life cycle.
type AppointmentProfileStatus string

const (
	AppointmentProfileStatusIdle     AppointmentProfileStatus = "idle"
	AppointmentProfileStatusWarming  AppointmentProfileStatus = "warming"
	AppointmentProfileStatusReady    AppointmentProfileStatus = "ready"
	AppointmentProfileStatusDraining AppointmentProfileStatus = "draining"
	AppointmentProfileStatusStopped  AppointmentProfileStatus = "stopped"
)

// AppointmentProfile is the record of a appointment profile and its current status.
type AppointmentProfile struct {
	Code       string
	Name       string
	OwnerID    string
	Summary    string
	Unit       string
	ShelfCode  string
	Cost       float64
	BasketSize int
	Attempts   int
	Amount     float64
	Status     AppointmentProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentProfile) IsTerminal() bool {
	switch a.Status {
	case AppointmentProfileStatusStopped:
		return true
	}
	return false
}

func (a *AppointmentProfile) CanMoveTo(next AppointmentProfileStatus) bool {
	switch a.Status {
	case AppointmentProfileStatusIdle:
		switch next {
		case AppointmentProfileStatusReady:
			return true
		}
		return false
	case AppointmentProfileStatusWarming:
		return next == AppointmentProfileStatusDraining || next == AppointmentProfileStatusStopped
	case AppointmentProfileStatusReady:
		return next == AppointmentProfileStatusDraining || next == AppointmentProfileStatusStopped
	case AppointmentProfileStatusDraining:
		switch next {
		case AppointmentProfileStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentProfile) MoveTo(next AppointmentProfileStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment profile %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentProfile) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AppointmentProfile) NetVolume() float64 {
	return math.Round((float64(a.BasketSize)-float64(a.Attempts))*100) / 100
}

func (a *AppointmentProfile) Copy() *AppointmentProfile {
	return &AppointmentProfile{
		Code:       a.Code,
		Name:       a.Name,
		OwnerID:    a.OwnerID,
		Summary:    a.Summary,
		Unit:       a.Unit,
		ShelfCode:  a.ShelfCode,
		Cost:       a.Cost,
		BasketSize: a.BasketSize,
		Attempts:   a.Attempts,
		Amount:     a.Amount,
		Status:     a.Status,
	}
}

func (a *AppointmentProfile) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAppointmentProfile starts a appointment profile in status idle.
func NewAppointmentProfile(code string, name string) *AppointmentProfile {
	return &AppointmentProfile{
		Code:       code,
		Name:       name,
		OwnerID:    "",
		Summary:    "",
		Unit:       "",
		ShelfCode:  "",
		Cost:       0.0,
		BasketSize: 0,
		Attempts:   0,
		Amount:     0.0,
		Status:     AppointmentProfileStatusIdle,
	}
}

// AppointmentProfileRule is a rule a appointment profile must pass. Check returns its problems, or none.
type AppointmentProfileRule interface {
	Check(item *AppointmentProfile) []string
}

type AppointmentProfileRequiredOwnerIDRule struct {
	Message string
}

var _ AppointmentProfileRule = (*AppointmentProfileRequiredOwnerIDRule)(nil)

func (a *AppointmentProfileRequiredOwnerIDRule) Check(item *AppointmentProfile) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentProfileBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ AppointmentProfileRule = (*AppointmentProfileBasketSizeRangeRule)(nil)

func (a *AppointmentProfileBasketSizeRangeRule) Check(item *AppointmentProfile) []string {
	value := item.BasketSize
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentProfileAmountRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentProfileRule = (*AppointmentProfileAmountRangeRule)(nil)

func (a *AppointmentProfileAmountRangeRule) Check(item *AppointmentProfile) []string {
	value := item.Amount
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, a.Max))
	}
	return problems
}

// AppointmentProfileValidator runs every rule of a appointment profile.
type AppointmentProfileValidator struct {
	Rules []AppointmentProfileRule
}

func (a *AppointmentProfileValidator) Validate(item *AppointmentProfile) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentProfileValidator) RequireValid(item *AppointmentProfile) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentProfileValidator) ValidateAll(items []*AppointmentProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentProfileValidator() *AppointmentProfileValidator {
	return &AppointmentProfileValidator{
		Rules: []AppointmentProfileRule{
			&AppointmentProfileRequiredOwnerIDRule{Message: "appointment profile needs an entry"},
			&AppointmentProfileBasketSizeRangeRule{Min: 32, Max: 80},
			&AppointmentProfileAmountRangeRule{Min: 6.7, Max: 1371.4},
		},
	}
}

// AppointmentProfileStore keeps appointment profiles by code.
type AppointmentProfileStore interface {
	Find(code string) (*AppointmentProfile, bool)
	Save(item *AppointmentProfile)
	Remove(code string) bool
	List() []*AppointmentProfile
}

// MemoryAppointmentProfileStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentProfileStore struct {
	Items map[string]*AppointmentProfile
	Order []string
}

var _ AppointmentProfileStore = (*MemoryAppointmentProfileStore)(nil)

func (m *MemoryAppointmentProfileStore) Find(code string) (*AppointmentProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentProfileStore) Save(item *AppointmentProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentProfileStore) Remove(code string) bool {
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

func (m *MemoryAppointmentProfileStore) List() []*AppointmentProfile {
	out := []*AppointmentProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentProfileStore() AppointmentProfileStore {
	return &MemoryAppointmentProfileStore{Items: map[string]*AppointmentProfile{}, Order: []string{}}
}

// CachedAppointmentProfileStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentProfileStore struct {
	Inner  AppointmentProfileStore
	Cache  *cache.TTLCache[*AppointmentProfile]
	Hits   int
	Misses int
}

var _ AppointmentProfileStore = (*CachedAppointmentProfileStore)(nil)

func (c *CachedAppointmentProfileStore) Find(code string) (*AppointmentProfile, bool) {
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

func (c *CachedAppointmentProfileStore) Save(item *AppointmentProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentProfileStore) List() []*AppointmentProfile {
	return c.Inner.List()
}

func NewCachedAppointmentProfileStore(inner AppointmentProfileStore, ttl int, clockValue clock.Clock) AppointmentProfileStore {
	return &CachedAppointmentProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentProfile](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentProfileQuery selects appointment profiles. Empty fields match all.
type AppointmentProfileQuery struct {
	Unit      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AppointmentProfileQuery) Matches(item *AppointmentProfile) bool {
	if a.Unit != "" && text.Normalize(item.Unit) != text.Normalize(a.Unit) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentProfileQuery) Apply(items []*AppointmentProfile) []*AppointmentProfile {
	matched := collections.Filter(items, func(candidate *AppointmentProfile) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentProfiles(store AppointmentProfileStore, query *AppointmentProfileQuery) []*AppointmentProfile {
	return query.Apply(store.List())
}

// AppointmentProfileView how screens and exports show a appointment profile.
type AppointmentProfileView struct {
	Code         string
	Name         string
	OwnerID      string
	SummaryText  string
	Unit         string
	ShelfCode    string
	CostText     string
	BasketSize   string
	AttemptsText string
	Amount       string
	StatusLabel  string
}

func ToAppointmentProfileView(item *AppointmentProfile) *AppointmentProfileView {
	return &AppointmentProfileView{
		Code:         item.Code,
		Name:         item.Name,
		OwnerID:      text.Truncate(item.OwnerID, 40),
		SummaryText:  item.Summary,
		Unit:         text.Truncate(item.Unit, 64),
		ShelfCode:    item.ShelfCode,
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		AttemptsText: strconv.Itoa(item.Attempts),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentProfileViews(items []*AppointmentProfile) []*AppointmentProfileView {
	views := []*AppointmentProfileView{}
	for _, item := range items {
		views = append(views, ToAppointmentProfileView(item))
	}
	return views
}

func SumAppointmentProfileView(view *AppointmentProfileView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedCost + float64(parsedBasketSize) + float64(parsedAttempts), nil
}

// AppointmentProfileWorkflow moves appointment profiles through their life cycle and keeps a journal of what
// it did.
type AppointmentProfileWorkflow struct {
	Store     AppointmentProfileStore
	Validator *AppointmentProfileValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AppointmentProfileWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentProfileWorkflow) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment profile %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentProfileStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AppointmentProfileWorkflow) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment profile %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentProfileStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AppointmentProfileWorkflow) Sweep(cutoff int) int {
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

func NewAppointmentProfileWorkflow(store AppointmentProfileStore, clockValue clock.Clock) *AppointmentProfileWorkflow {
	return &AppointmentProfileWorkflow{
		Store:     store,
		Validator: DefaultAppointmentProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AppointmentProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyAppointmentProfile names the band a appointment profile score falls in.
func ClassifyAppointmentProfile(score float64) string {
	if score < 6.4 {
		return "watch"
	}
	if score < 27.5 {
		return "ok"
	}
	return "critical"
}
