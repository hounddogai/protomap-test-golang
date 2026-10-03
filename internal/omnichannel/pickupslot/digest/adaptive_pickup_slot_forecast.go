package digest

import (
	"fmt"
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

// AdaptivePickupSlotForecastStatus where a adaptive pickup slot forecast is in its life cycle.
type AdaptivePickupSlotForecastStatus string

const (
	AdaptivePickupSlotForecastStatusNew     AdaptivePickupSlotForecastStatus = "new"
	AdaptivePickupSlotForecastStatusQueued  AdaptivePickupSlotForecastStatus = "queued"
	AdaptivePickupSlotForecastStatusRunning AdaptivePickupSlotForecastStatus = "running"
	AdaptivePickupSlotForecastStatusDone    AdaptivePickupSlotForecastStatus = "done"
	AdaptivePickupSlotForecastStatusFailed  AdaptivePickupSlotForecastStatus = "failed"
)

// AdaptivePickupSlotForecast is one adaptive pickup slot forecast, with what the planners need to act on it.
type AdaptivePickupSlotForecast struct {
	Code    string
	Title   string
	Name    string
	Phone   string
	Version int
	Status  AdaptivePickupSlotForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePickupSlotForecast) IsTerminal() bool {
	switch a.Status {
	case AdaptivePickupSlotForecastStatusFailed:
		return true
	}
	return false
}

func (a *AdaptivePickupSlotForecast) CanMoveTo(next AdaptivePickupSlotForecastStatus) bool {
	switch a.Status {
	case AdaptivePickupSlotForecastStatusNew:
		return next == AdaptivePickupSlotForecastStatusQueued
	case AdaptivePickupSlotForecastStatusQueued:
		switch next {
		case AdaptivePickupSlotForecastStatusRunning, AdaptivePickupSlotForecastStatusDone:
			return true
		}
		return false
	case AdaptivePickupSlotForecastStatusRunning:
		return next == AdaptivePickupSlotForecastStatusFailed
	case AdaptivePickupSlotForecastStatusDone:
		switch next {
		case AdaptivePickupSlotForecastStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptivePickupSlotForecast) MoveTo(next AdaptivePickupSlotForecastStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive pickup slot forecast %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AdaptivePickupSlotForecast) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AdaptivePickupSlotForecast) MeasuredValue() float64 {
	return float64(a.Version)
}

func (a *AdaptivePickupSlotForecast) Copy() *AdaptivePickupSlotForecast {
	return &AdaptivePickupSlotForecast{
		Code:    a.Code,
		Title:   a.Title,
		Name:    a.Name,
		Phone:   a.Phone,
		Version: a.Version,
		Status:  a.Status,
	}
}

func (a *AdaptivePickupSlotForecast) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptivePickupSlotForecast starts a adaptive pickup slot forecast in status new.
func NewAdaptivePickupSlotForecast(code string, title string) *AdaptivePickupSlotForecast {
	return &AdaptivePickupSlotForecast{
		Code:    code,
		Title:   title,
		Name:    "",
		Phone:   "",
		Version: 0,
		Status:  AdaptivePickupSlotForecastStatusNew,
	}
}

// AdaptivePickupSlotForecastRule is a rule a adaptive pickup slot forecast must pass. Check returns its
// problems, or none.
type AdaptivePickupSlotForecastRule interface {
	Check(item *AdaptivePickupSlotForecast) []string
}

type AdaptivePickupSlotForecastAllowedTitleRule struct {
	Allowed []string
}

var _ AdaptivePickupSlotForecastRule = (*AdaptivePickupSlotForecastAllowedTitleRule)(nil)

func (a *AdaptivePickupSlotForecastAllowedTitleRule) Check(item *AdaptivePickupSlotForecast) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is expired", item.Title)}
	}
	return []string{}
}

type AdaptivePickupSlotForecastRequiredTitleRule struct {
	Message string
}

var _ AdaptivePickupSlotForecastRule = (*AdaptivePickupSlotForecastRequiredTitleRule)(nil)

func (a *AdaptivePickupSlotForecastRequiredTitleRule) Check(item *AdaptivePickupSlotForecast) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePickupSlotForecastCodePrefixRule struct {
	Prefix string
}

var _ AdaptivePickupSlotForecastRule = (*AdaptivePickupSlotForecastCodePrefixRule)(nil)

func (a *AdaptivePickupSlotForecastCodePrefixRule) Check(item *AdaptivePickupSlotForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptivePickupSlotForecastVersionRangeRule struct {
	Min int
	Max int
}

var _ AdaptivePickupSlotForecastRule = (*AdaptivePickupSlotForecastVersionRangeRule)(nil)

func (a *AdaptivePickupSlotForecastVersionRangeRule) Check(item *AdaptivePickupSlotForecast) []string {
	value := item.Version
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptivePickupSlotForecastNameLengthRule struct {
	MaxLength int
}

var _ AdaptivePickupSlotForecastRule = (*AdaptivePickupSlotForecastNameLengthRule)(nil)

func (a *AdaptivePickupSlotForecastNameLengthRule) Check(item *AdaptivePickupSlotForecast) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptivePickupSlotForecastValidator runs every rule of a adaptive pickup slot forecast.
type AdaptivePickupSlotForecastValidator struct {
	Rules []AdaptivePickupSlotForecastRule
}

func (a *AdaptivePickupSlotForecastValidator) Validate(item *AdaptivePickupSlotForecast) []string {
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

func (a *AdaptivePickupSlotForecastValidator) RequireValid(item *AdaptivePickupSlotForecast) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptivePickupSlotForecastValidator) ValidateAll(items []*AdaptivePickupSlotForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptivePickupSlotForecastValidator() *AdaptivePickupSlotForecastValidator {
	return &AdaptivePickupSlotForecastValidator{
		Rules: []AdaptivePickupSlotForecastRule{
			&AdaptivePickupSlotForecastAllowedTitleRule{Allowed: []string{}},
			&AdaptivePickupSlotForecastRequiredTitleRule{
				Message: "adaptive pickup slot forecast needs this field",
			},
			&AdaptivePickupSlotForecastCodePrefixRule{Prefix: "ACM"},
			&AdaptivePickupSlotForecastVersionRangeRule{Min: 1000, Max: 86400},
			&AdaptivePickupSlotForecastNameLengthRule{MaxLength: 255},
		},
	}
}

// AdaptivePickupSlotForecastStore keeps adaptive pickup slot forecasts by code.
type AdaptivePickupSlotForecastStore interface {
	Find(code string) (*AdaptivePickupSlotForecast, bool)
	Save(item *AdaptivePickupSlotForecast)
	Remove(code string) bool
	List() []*AdaptivePickupSlotForecast
}

// MemoryAdaptivePickupSlotForecastStore keeps records in memory, in the order they were first saved.
type MemoryAdaptivePickupSlotForecastStore struct {
	Items map[string]*AdaptivePickupSlotForecast
	Order []string
}

var _ AdaptivePickupSlotForecastStore = (*MemoryAdaptivePickupSlotForecastStore)(nil)

func (m *MemoryAdaptivePickupSlotForecastStore) Find(code string) (*AdaptivePickupSlotForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptivePickupSlotForecastStore) Save(item *AdaptivePickupSlotForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptivePickupSlotForecastStore) Remove(code string) bool {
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

func (m *MemoryAdaptivePickupSlotForecastStore) List() []*AdaptivePickupSlotForecast {
	out := []*AdaptivePickupSlotForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptivePickupSlotForecastStore() AdaptivePickupSlotForecastStore {
	return &MemoryAdaptivePickupSlotForecastStore{
		Items: map[string]*AdaptivePickupSlotForecast{},
		Order: []string{},
	}
}

// CachedAdaptivePickupSlotForecastStore serves reads from a short-lived cache in front of another store.
type CachedAdaptivePickupSlotForecastStore struct {
	Inner  AdaptivePickupSlotForecastStore
	Cache  *cache.TTLCache[*AdaptivePickupSlotForecast]
	Hits   int
	Misses int
}

var _ AdaptivePickupSlotForecastStore = (*CachedAdaptivePickupSlotForecastStore)(nil)

func (c *CachedAdaptivePickupSlotForecastStore) Find(code string) (*AdaptivePickupSlotForecast, bool) {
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

func (c *CachedAdaptivePickupSlotForecastStore) Save(item *AdaptivePickupSlotForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptivePickupSlotForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptivePickupSlotForecastStore) List() []*AdaptivePickupSlotForecast {
	return c.Inner.List()
}

func NewCachedAdaptivePickupSlotForecastStore(inner AdaptivePickupSlotForecastStore, ttl int, clockValue clock.Clock) AdaptivePickupSlotForecastStore {
	return &CachedAdaptivePickupSlotForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptivePickupSlotForecast](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptivePickupSlotForecastQuery selects adaptive pickup slot forecasts. Empty fields match all.
type AdaptivePickupSlotForecastQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (a *AdaptivePickupSlotForecastQuery) Matches(item *AdaptivePickupSlotForecast) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Version < a.MinVersion {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptivePickupSlotForecastQuery) Apply(items []*AdaptivePickupSlotForecast) []*AdaptivePickupSlotForecast {
	matched := collections.Filter(items, func(candidate *AdaptivePickupSlotForecast) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptivePickupSlotForecasts(store AdaptivePickupSlotForecastStore, query *AdaptivePickupSlotForecastQuery) []*AdaptivePickupSlotForecast {
	return query.Apply(store.List())
}

// AdaptivePickupSlotForecastView how screens and exports show a adaptive pickup slot forecast.
type AdaptivePickupSlotForecastView struct {
	Code        string
	TitleText   string
	Name        string
	PhoneText   string
	VersionText string
	StatusLabel string
}

func ToAdaptivePickupSlotForecastView(item *AdaptivePickupSlotForecast) *AdaptivePickupSlotForecastView {
	return &AdaptivePickupSlotForecastView{
		Code:        text.Truncate(item.Code, 120),
		TitleText:   text.Truncate(item.Title, 40),
		Name:        item.Name,
		PhoneText:   text.Truncate(item.Phone, 120),
		VersionText: strconv.Itoa(item.Version),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptivePickupSlotForecastViews(items []*AdaptivePickupSlotForecast) []*AdaptivePickupSlotForecastView {
	views := []*AdaptivePickupSlotForecastView{}
	for _, item := range items {
		views = append(views, ToAdaptivePickupSlotForecastView(item))
	}
	return views
}

func SumAdaptivePickupSlotForecastView(view *AdaptivePickupSlotForecastView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedVersion), nil
}

// AdaptivePickupSlotForecastDesk moves adaptive pickup slot forecasts through their life cycle and keeps a
// journal of what it did.
type AdaptivePickupSlotForecastDesk struct {
	Store     AdaptivePickupSlotForecastStore
	Validator *AdaptivePickupSlotForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptivePickupSlotForecastDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptivePickupSlotForecastDesk) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive pickup slot forecast %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptivePickupSlotForecastStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AdaptivePickupSlotForecastDesk) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive pickup slot forecast %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptivePickupSlotForecastStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AdaptivePickupSlotForecastDesk) Audit(cutoff int) int {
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

func NewAdaptivePickupSlotForecastDesk(store AdaptivePickupSlotForecastStore, clockValue clock.Clock) *AdaptivePickupSlotForecastDesk {
	return &AdaptivePickupSlotForecastDesk{
		Store:     store,
		Validator: DefaultAdaptivePickupSlotForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AdaptivePickupSlotForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeAdaptivePickupSlotForecast runs the default retry policy against a probe that succeeds late.
func ProbeAdaptivePickupSlotForecast() int {
	policy := retry.DefaultPolicy("adaptive-pickup-slot-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AdaptivePickupSlotForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
