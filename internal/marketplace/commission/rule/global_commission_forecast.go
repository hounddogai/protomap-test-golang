package rule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalCommissionForecastStatus where a global commission forecast is in its life cycle.
type GlobalCommissionForecastStatus string

const (
	GlobalCommissionForecastStatusOpen     GlobalCommissionForecastStatus = "open"
	GlobalCommissionForecastStatusInReview GlobalCommissionForecastStatus = "in_review"
	GlobalCommissionForecastStatusResolved GlobalCommissionForecastStatus = "resolved"
	GlobalCommissionForecastStatusReopened GlobalCommissionForecastStatus = "reopened"
	GlobalCommissionForecastStatusArchived GlobalCommissionForecastStatus = "archived"
)

// GlobalCommissionForecast is the record of a global commission forecast and its current status.
type GlobalCommissionForecast struct {
	Code        string
	Title       string
	Rate        float64
	ExternalRef string
	Segment     string
	Archived    bool
	Phone       string
	Weight      float64
	Priority    int
	Status      GlobalCommissionForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCommissionForecast) IsTerminal() bool {
	switch g.Status {
	case GlobalCommissionForecastStatusArchived:
		return true
	}
	return false
}

func (g *GlobalCommissionForecast) CanMoveTo(next GlobalCommissionForecastStatus) bool {
	switch g.Status {
	case GlobalCommissionForecastStatusOpen:
		return next == GlobalCommissionForecastStatusInReview
	case GlobalCommissionForecastStatusInReview:
		switch next {
		case GlobalCommissionForecastStatusArchived:
			return true
		}
		return false
	case GlobalCommissionForecastStatusResolved:
		return next == GlobalCommissionForecastStatusReopened || next == GlobalCommissionForecastStatusArchived
	case GlobalCommissionForecastStatusReopened:
		return next == GlobalCommissionForecastStatusArchived
	}
	return false
}

func (g *GlobalCommissionForecast) MoveTo(next GlobalCommissionForecastStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global commission forecast %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalCommissionForecast) Label() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Title)
}

func (g *GlobalCommissionForecast) WeightedValue() float64 {
	return math.Round(float64(g.Priority)*g.Rate*100) / 100
}

func (g *GlobalCommissionForecast) Copy() *GlobalCommissionForecast {
	return &GlobalCommissionForecast{
		Code:        g.Code,
		Title:       g.Title,
		Rate:        g.Rate,
		ExternalRef: g.ExternalRef,
		Segment:     g.Segment,
		Archived:    g.Archived,
		Phone:       g.Phone,
		Weight:      g.Weight,
		Priority:    g.Priority,
		Status:      g.Status,
	}
}

func (g *GlobalCommissionForecast) GroupKey() string {
	return text.Normalize(g.Segment)
}

// NewGlobalCommissionForecast starts a global commission forecast in status open.
func NewGlobalCommissionForecast(code string, title string) *GlobalCommissionForecast {
	return &GlobalCommissionForecast{
		Code:        code,
		Title:       title,
		Rate:        0.0,
		ExternalRef: "",
		Segment:     "",
		Archived:    false,
		Phone:       "",
		Weight:      0.0,
		Priority:    0,
		Status:      GlobalCommissionForecastStatusOpen,
	}
}

// GlobalCommissionForecastRule is a rule a global commission forecast must pass. Check returns its problems,
// or none.
type GlobalCommissionForecastRule interface {
	Check(item *GlobalCommissionForecast) []string
}

type GlobalCommissionForecastRequiredCodeRule struct {
	Message string
}

var _ GlobalCommissionForecastRule = (*GlobalCommissionForecastRequiredCodeRule)(nil)

func (g *GlobalCommissionForecastRequiredCodeRule) Check(item *GlobalCommissionForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCommissionForecastCodeLengthRule struct {
	MaxLength int
}

var _ GlobalCommissionForecastRule = (*GlobalCommissionForecastCodeLengthRule)(nil)

func (g *GlobalCommissionForecastCodeLengthRule) Check(item *GlobalCommissionForecast) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCommissionForecastRateRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalCommissionForecastRule = (*GlobalCommissionForecastRateRangeRule)(nil)

func (g *GlobalCommissionForecastRateRangeRule) Check(item *GlobalCommissionForecast) []string {
	value := item.Rate
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalCommissionForecastCodePrefixRule struct {
	Prefix string
}

var _ GlobalCommissionForecastRule = (*GlobalCommissionForecastCodePrefixRule)(nil)

func (g *GlobalCommissionForecastCodePrefixRule) Check(item *GlobalCommissionForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalCommissionForecastPriorityRangeRule struct {
	Min int
	Max int
}

var _ GlobalCommissionForecastRule = (*GlobalCommissionForecastPriorityRangeRule)(nil)

func (g *GlobalCommissionForecastPriorityRangeRule) Check(item *GlobalCommissionForecast) []string {
	value := item.Priority
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalCommissionForecastValidator runs every rule of a global commission forecast.
type GlobalCommissionForecastValidator struct {
	Rules []GlobalCommissionForecastRule
}

func (g *GlobalCommissionForecastValidator) Validate(item *GlobalCommissionForecast) []string {
	problems := []string{}
	for _, ruleValue := range g.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (g *GlobalCommissionForecastValidator) RequireValid(item *GlobalCommissionForecast) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCommissionForecastValidator) ValidateAll(items []*GlobalCommissionForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCommissionForecastValidator() *GlobalCommissionForecastValidator {
	return &GlobalCommissionForecastValidator{
		Rules: []GlobalCommissionForecastRule{
			&GlobalCommissionForecastRequiredCodeRule{Message: "global commission forecast needs a value"},
			&GlobalCommissionForecastCodeLengthRule{MaxLength: 120},
			&GlobalCommissionForecastRateRangeRule{Min: 7.0, Max: 2829.4},
			&GlobalCommissionForecastCodePrefixRule{Prefix: "REF"},
			&GlobalCommissionForecastPriorityRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// GlobalCommissionForecastStore keeps global commission forecasts by code.
type GlobalCommissionForecastStore interface {
	Find(code string) (*GlobalCommissionForecast, bool)
	Save(item *GlobalCommissionForecast)
	Remove(code string) bool
	List() []*GlobalCommissionForecast
}

// MemoryGlobalCommissionForecastStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCommissionForecastStore struct {
	Items map[string]*GlobalCommissionForecast
	Order []string
}

var _ GlobalCommissionForecastStore = (*MemoryGlobalCommissionForecastStore)(nil)

func (m *MemoryGlobalCommissionForecastStore) Find(code string) (*GlobalCommissionForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCommissionForecastStore) Save(item *GlobalCommissionForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCommissionForecastStore) Remove(code string) bool {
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

func (m *MemoryGlobalCommissionForecastStore) List() []*GlobalCommissionForecast {
	out := []*GlobalCommissionForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCommissionForecastStore() GlobalCommissionForecastStore {
	return &MemoryGlobalCommissionForecastStore{
		Items: map[string]*GlobalCommissionForecast{},
		Order: []string{},
	}
}

// CachedGlobalCommissionForecastStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCommissionForecastStore struct {
	Inner  GlobalCommissionForecastStore
	Cache  *cache.TTLCache[*GlobalCommissionForecast]
	Hits   int
	Misses int
}

var _ GlobalCommissionForecastStore = (*CachedGlobalCommissionForecastStore)(nil)

func (c *CachedGlobalCommissionForecastStore) Find(code string) (*GlobalCommissionForecast, bool) {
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

func (c *CachedGlobalCommissionForecastStore) Save(item *GlobalCommissionForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCommissionForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCommissionForecastStore) List() []*GlobalCommissionForecast {
	return c.Inner.List()
}

func NewCachedGlobalCommissionForecastStore(inner GlobalCommissionForecastStore, ttl int, clockValue clock.Clock) GlobalCommissionForecastStore {
	return &CachedGlobalCommissionForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCommissionForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCommissionForecastQuery selects global commission forecasts. Empty fields match all.
type GlobalCommissionForecastQuery struct {
	Segment   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (g *GlobalCommissionForecastQuery) Matches(item *GlobalCommissionForecast) bool {
	if g.Segment != "" && text.Normalize(item.Segment) != text.Normalize(g.Segment) {
		return false
	}
	if item.Weight < g.MinWeight {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCommissionForecastQuery) Apply(items []*GlobalCommissionForecast) []*GlobalCommissionForecast {
	matched := collections.Filter(items, func(candidate *GlobalCommissionForecast) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCommissionForecasts(store GlobalCommissionForecastStore, query *GlobalCommissionForecastQuery) []*GlobalCommissionForecast {
	return query.Apply(store.List())
}

// GlobalCommissionForecastView how screens and exports show a global commission forecast.
type GlobalCommissionForecastView struct {
	Code            string
	TitleText       string
	RateText        string
	ExternalRefText string
	SegmentText     string
	ArchivedText    string
	Phone           string
	Weight          string
	Priority        string
	StatusLabel     string
}

func ToGlobalCommissionForecastView(item *GlobalCommissionForecast) *GlobalCommissionForecastView {
	return &GlobalCommissionForecastView{
		Code:            text.Truncate(item.Code, 40),
		TitleText:       item.Title,
		RateText:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ExternalRefText: item.ExternalRef,
		SegmentText:     item.Segment,
		ArchivedText:    fmt.Sprintf("%v", item.Archived),
		Phone:           text.Truncate(item.Phone, 120),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Priority:        strconv.Itoa(item.Priority),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCommissionForecastViews(items []*GlobalCommissionForecast) []*GlobalCommissionForecastView {
	views := []*GlobalCommissionForecastView{}
	for _, item := range items {
		views = append(views, ToGlobalCommissionForecastView(item))
	}
	return views
}

func SumGlobalCommissionForecastView(view *GlobalCommissionForecastView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedRate + parsedWeight + float64(parsedPriority), nil
}

// GlobalCommissionForecastService moves global commission forecasts through their life cycle and keeps a
// journal of what it did.
type GlobalCommissionForecastService struct {
	Store     GlobalCommissionForecastStore
	Validator *GlobalCommissionForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalCommissionForecastService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalCommissionForecastService) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global commission forecast %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalCommissionForecastStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (g *GlobalCommissionForecastService) Finish(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global commission forecast %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalCommissionForecastStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (g *GlobalCommissionForecastService) Scan(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalCommissionForecastService(store GlobalCommissionForecastStore, clockValue clock.Clock) *GlobalCommissionForecastService {
	return &GlobalCommissionForecastService{
		Store:     store,
		Validator: DefaultGlobalCommissionForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeGlobalCommissionForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeGlobalCommissionForecast runs the default retry policy against a probe that succeeds late.
func ProbeGlobalCommissionForecast() int {
	policy := retry.DefaultPolicy("global-commission-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
