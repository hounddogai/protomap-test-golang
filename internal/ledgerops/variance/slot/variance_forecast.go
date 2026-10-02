package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceForecastStatus where a variance forecast is in its life cycle.
type VarianceForecastStatus string

const (
	VarianceForecastStatusRequested VarianceForecastStatus = "requested"
	VarianceForecastStatusGranted   VarianceForecastStatus = "granted"
	VarianceForecastStatusRevoked   VarianceForecastStatus = "revoked"
	VarianceForecastStatusExpired   VarianceForecastStatus = "expired"
)

// VarianceForecast is one variance forecast, with what the planners need to act on it.
type VarianceForecast struct {
	Code         string
	Title        string
	Notes        string
	BasketSize   int
	Country      string
	WindowDays   int
	ListPrice    float64
	ReorderPoint int
	Status       VarianceForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceForecast) IsTerminal() bool {
	switch v.Status {
	case VarianceForecastStatusExpired:
		return true
	}
	return false
}

func (v *VarianceForecast) CanMoveTo(next VarianceForecastStatus) bool {
	switch v.Status {
	case VarianceForecastStatusRequested:
		return next == VarianceForecastStatusRevoked
	case VarianceForecastStatusGranted:
		switch next {
		case VarianceForecastStatusExpired:
			return true
		}
		return false
	case VarianceForecastStatusRevoked:
		switch next {
		case VarianceForecastStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceForecast) MoveTo(next VarianceForecastStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance forecast %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceForecast) Label() string {
	return fmt.Sprintf("%v %v", "variance forecast", v.Code)
}

func (v *VarianceForecast) WeightedVolume() float64 {
	return math.Round((float64(v.WindowDays)+float64(v.BasketSize))*100) / 100
}

func (v *VarianceForecast) Copy() *VarianceForecast {
	return &VarianceForecast{
		Code:         v.Code,
		Title:        v.Title,
		Notes:        v.Notes,
		BasketSize:   v.BasketSize,
		Country:      v.Country,
		WindowDays:   v.WindowDays,
		ListPrice:    v.ListPrice,
		ReorderPoint: v.ReorderPoint,
		Status:       v.Status,
	}
}

func (v *VarianceForecast) GroupKey() string {
	return text.Normalize(v.Country)
}

// NewVarianceForecast starts a variance forecast in status requested.
func NewVarianceForecast(code string, title string) *VarianceForecast {
	return &VarianceForecast{
		Code:         code,
		Title:        title,
		Notes:        "",
		BasketSize:   0,
		Country:      "",
		WindowDays:   0,
		ListPrice:    0.0,
		ReorderPoint: 0,
		Status:       VarianceForecastStatusRequested,
	}
}

// VarianceForecastRule is a rule a variance forecast must pass. Check returns its problems, or none.
type VarianceForecastRule interface {
	Check(item *VarianceForecast) []string
}

type VarianceForecastCountryLengthRule struct {
	MaxLength int
}

var _ VarianceForecastRule = (*VarianceForecastCountryLengthRule)(nil)

func (v *VarianceForecastCountryLengthRule) Check(item *VarianceForecast) []string {
	size := len(item.Country)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceForecastRequiredNotesRule struct {
	Message string
}

var _ VarianceForecastRule = (*VarianceForecastRequiredNotesRule)(nil)

func (v *VarianceForecastRequiredNotesRule) Check(item *VarianceForecast) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceForecastWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ VarianceForecastRule = (*VarianceForecastWindowDaysRangeRule)(nil)

func (v *VarianceForecastWindowDaysRangeRule) Check(item *VarianceForecast) []string {
	value := item.WindowDays
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, v.Max))
	}
	return problems
}

// VarianceForecastValidator runs every rule of a variance forecast.
type VarianceForecastValidator struct {
	Rules []VarianceForecastRule
}

func (v *VarianceForecastValidator) Validate(item *VarianceForecast) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceForecastValidator) RequireValid(item *VarianceForecast) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceForecastValidator) ValidateAll(items []*VarianceForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceForecastValidator() *VarianceForecastValidator {
	return &VarianceForecastValidator{
		Rules: []VarianceForecastRule{
			&VarianceForecastCountryLengthRule{MaxLength: 32},
			&VarianceForecastRequiredNotesRule{Message: "variance forecast needs an entry"},
			&VarianceForecastWindowDaysRangeRule{Min: 32, Max: 64},
		},
	}
}

// VarianceForecastStore keeps variance forecasts by code.
type VarianceForecastStore interface {
	Find(code string) (*VarianceForecast, bool)
	Save(item *VarianceForecast)
	Remove(code string) bool
	List() []*VarianceForecast
}

// MemoryVarianceForecastStore keeps records in memory, in the order they were first saved.
type MemoryVarianceForecastStore struct {
	Items map[string]*VarianceForecast
	Order []string
}

var _ VarianceForecastStore = (*MemoryVarianceForecastStore)(nil)

func (m *MemoryVarianceForecastStore) Find(code string) (*VarianceForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceForecastStore) Save(item *VarianceForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceForecastStore) Remove(code string) bool {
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

func (m *MemoryVarianceForecastStore) List() []*VarianceForecast {
	out := []*VarianceForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceForecastStore() VarianceForecastStore {
	return &MemoryVarianceForecastStore{Items: map[string]*VarianceForecast{}, Order: []string{}}
}

// CachedVarianceForecastStore serves reads from a short-lived cache in front of another store.
type CachedVarianceForecastStore struct {
	Inner  VarianceForecastStore
	Cache  *cache.TTLCache[*VarianceForecast]
	Hits   int
	Misses int
}

var _ VarianceForecastStore = (*CachedVarianceForecastStore)(nil)

func (c *CachedVarianceForecastStore) Find(code string) (*VarianceForecast, bool) {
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

func (c *CachedVarianceForecastStore) Save(item *VarianceForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceForecastStore) List() []*VarianceForecast {
	return c.Inner.List()
}

func NewCachedVarianceForecastStore(inner VarianceForecastStore, ttl int, clockValue clock.Clock) VarianceForecastStore {
	return &CachedVarianceForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceForecast](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceForecastQuery selects variance forecasts. Empty fields match all.
type VarianceForecastQuery struct {
	Country      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (v *VarianceForecastQuery) Matches(item *VarianceForecast) bool {
	if v.Country != "" && text.Normalize(item.Country) != text.Normalize(v.Country) {
		return false
	}
	if item.ListPrice < v.MinListPrice {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceForecastQuery) Apply(items []*VarianceForecast) []*VarianceForecast {
	matched := collections.Filter(items, func(candidate *VarianceForecast) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceForecasts(store VarianceForecastStore, query *VarianceForecastQuery) []*VarianceForecast {
	return query.Apply(store.List())
}

// VarianceForecastView how screens and exports show a variance forecast.
type VarianceForecastView struct {
	CodeText       string
	Title          string
	Notes          string
	BasketSizeText string
	Country        string
	WindowDays     string
	ListPrice      string
	ReorderPoint   string
	StatusLabel    string
}

func ToVarianceForecastView(item *VarianceForecast) *VarianceForecastView {
	return &VarianceForecastView{
		CodeText:       item.Code,
		Title:          item.Title,
		Notes:          text.Truncate(item.Notes, 40),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Country:        item.Country,
		WindowDays:     strconv.Itoa(item.WindowDays),
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceForecastViews(items []*VarianceForecast) []*VarianceForecastView {
	views := []*VarianceForecastView{}
	for _, item := range items {
		views = append(views, ToVarianceForecastView(item))
	}
	return views
}

func SumVarianceForecastView(view *VarianceForecastView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedWindowDays) + parsedListPrice, nil
}

// VarianceForecastService moves variance forecasts through their life cycle and keeps a journal of what it
// did.
type VarianceForecastService struct {
	Store     VarianceForecastStore
	Validator *VarianceForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceForecastService) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceForecastService) Start(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance forecast %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceForecastStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (v *VarianceForecastService) Complete(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance forecast %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceForecastStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (v *VarianceForecastService) Scan(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceForecastService(store VarianceForecastStore, clockValue clock.Clock) *VarianceForecastService {
	return &VarianceForecastService{
		Store:     store,
		Validator: DefaultVarianceForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func VarianceForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeVarianceForecastCode puts a variance forecast code in its canonical VF- form.
func NormalizeVarianceForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VF-") {
		return clean
	}
	return fmt.Sprintf("VF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeVarianceForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
