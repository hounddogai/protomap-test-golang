package rungroup

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunMappingStatus where a forecast run mapping is in its life cycle.
type ForecastRunMappingStatus string

const (
	ForecastRunMappingStatusNew     ForecastRunMappingStatus = "new"
	ForecastRunMappingStatusQueued  ForecastRunMappingStatus = "queued"
	ForecastRunMappingStatusRunning ForecastRunMappingStatus = "running"
	ForecastRunMappingStatusDone    ForecastRunMappingStatus = "done"
	ForecastRunMappingStatusFailed  ForecastRunMappingStatus = "failed"
)

// ForecastRunMapping is one forecast run mapping, with what the planners need to act on it.
type ForecastRunMapping struct {
	Code     string
	Label    string
	Quantity int
	Channel  string
	StoreID  string
	Status   ForecastRunMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunMapping) IsTerminal() bool {
	switch f.Status {
	case ForecastRunMappingStatusFailed:
		return true
	}
	return false
}

func (f *ForecastRunMapping) CanMoveTo(next ForecastRunMappingStatus) bool {
	switch f.Status {
	case ForecastRunMappingStatusNew:
		switch next {
		case ForecastRunMappingStatusQueued:
			return true
		}
		return false
	case ForecastRunMappingStatusQueued:
		return next == ForecastRunMappingStatusFailed
	case ForecastRunMappingStatusRunning:
		switch next {
		case ForecastRunMappingStatusDone:
			return true
		}
		return false
	case ForecastRunMappingStatusDone:
		return next == ForecastRunMappingStatusFailed
	}
	return false
}

func (f *ForecastRunMapping) MoveTo(next ForecastRunMappingStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run mapping %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunMapping) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *ForecastRunMapping) MeasuredValue() float64 {
	return float64(f.Quantity)
}

func (f *ForecastRunMapping) Copy() *ForecastRunMapping {
	return &ForecastRunMapping{
		Code:     f.Code,
		Label:    f.Label,
		Quantity: f.Quantity,
		Channel:  f.Channel,
		StoreID:  f.StoreID,
		Status:   f.Status,
	}
}

func (f *ForecastRunMapping) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewForecastRunMapping starts a forecast run mapping in status new.
func NewForecastRunMapping(code string, label string) *ForecastRunMapping {
	return &ForecastRunMapping{
		Code:     code,
		Label:    label,
		Quantity: 0,
		Channel:  "",
		StoreID:  "",
		Status:   ForecastRunMappingStatusNew,
	}
}

// ForecastRunMappingRule is a rule a forecast run mapping must pass. Check returns its problems, or none.
type ForecastRunMappingRule interface {
	Check(item *ForecastRunMapping) []string
}

type ForecastRunMappingChannelLengthRule struct {
	MaxLength int
}

var _ ForecastRunMappingRule = (*ForecastRunMappingChannelLengthRule)(nil)

func (f *ForecastRunMappingChannelLengthRule) Check(item *ForecastRunMapping) []string {
	size := len(item.Channel)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunMappingRequiredLabelRule struct {
	Message string
}

var _ ForecastRunMappingRule = (*ForecastRunMappingRequiredLabelRule)(nil)

func (f *ForecastRunMappingRequiredLabelRule) Check(item *ForecastRunMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunMappingRequiredChannelRule struct {
	Message string
}

var _ ForecastRunMappingRule = (*ForecastRunMappingRequiredChannelRule)(nil)

func (f *ForecastRunMappingRequiredChannelRule) Check(item *ForecastRunMapping) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunMappingAllowedChannelRule struct {
	Allowed []string
}

var _ ForecastRunMappingRule = (*ForecastRunMappingAllowedChannelRule)(nil)

func (f *ForecastRunMappingAllowedChannelRule) Check(item *ForecastRunMapping) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is above maximum", item.Channel)}
	}
	return []string{}
}

// ForecastRunMappingValidator runs every rule of a forecast run mapping.
type ForecastRunMappingValidator struct {
	Rules []ForecastRunMappingRule
}

func (f *ForecastRunMappingValidator) Validate(item *ForecastRunMapping) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *ForecastRunMappingValidator) RequireValid(item *ForecastRunMapping) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunMappingValidator) ValidateAll(items []*ForecastRunMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunMappingValidator() *ForecastRunMappingValidator {
	return &ForecastRunMappingValidator{
		Rules: []ForecastRunMappingRule{
			&ForecastRunMappingChannelLengthRule{MaxLength: 64},
			&ForecastRunMappingRequiredLabelRule{Message: "forecast run mapping needs a value"},
			&ForecastRunMappingRequiredChannelRule{Message: "forecast run mapping needs this field"},
			&ForecastRunMappingAllowedChannelRule{Allowed: []string{"lenient"}},
		},
	}
}

// ForecastRunMappingStore keeps forecast run mappings by code.
type ForecastRunMappingStore interface {
	Find(code string) (*ForecastRunMapping, bool)
	Save(item *ForecastRunMapping)
	Remove(code string) bool
	List() []*ForecastRunMapping
}

// MemoryForecastRunMappingStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunMappingStore struct {
	Items map[string]*ForecastRunMapping
	Order []string
}

var _ ForecastRunMappingStore = (*MemoryForecastRunMappingStore)(nil)

func (m *MemoryForecastRunMappingStore) Find(code string) (*ForecastRunMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunMappingStore) Save(item *ForecastRunMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunMappingStore) Remove(code string) bool {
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

func (m *MemoryForecastRunMappingStore) List() []*ForecastRunMapping {
	out := []*ForecastRunMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunMappingStore() ForecastRunMappingStore {
	return &MemoryForecastRunMappingStore{Items: map[string]*ForecastRunMapping{}, Order: []string{}}
}

// CachedForecastRunMappingStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunMappingStore struct {
	Inner  ForecastRunMappingStore
	Cache  *cache.TTLCache[*ForecastRunMapping]
	Hits   int
	Misses int
}

var _ ForecastRunMappingStore = (*CachedForecastRunMappingStore)(nil)

func (c *CachedForecastRunMappingStore) Find(code string) (*ForecastRunMapping, bool) {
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

func (c *CachedForecastRunMappingStore) Save(item *ForecastRunMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunMappingStore) List() []*ForecastRunMapping {
	return c.Inner.List()
}

func NewCachedForecastRunMappingStore(inner ForecastRunMappingStore, ttl int, clockValue clock.Clock) ForecastRunMappingStore {
	return &CachedForecastRunMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunMappingQuery selects forecast run mappings. Empty fields match all.
type ForecastRunMappingQuery struct {
	Channel     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunMappingQuery) Matches(item *ForecastRunMapping) bool {
	if f.Channel != "" && text.Normalize(item.Channel) != text.Normalize(f.Channel) {
		return false
	}
	if item.Quantity < f.MinQuantity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunMappingQuery) Apply(items []*ForecastRunMapping) []*ForecastRunMapping {
	matched := collections.Filter(items, func(candidate *ForecastRunMapping) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunMappings(store ForecastRunMappingStore, query *ForecastRunMappingQuery) []*ForecastRunMapping {
	return query.Apply(store.List())
}

// ForecastRunMappingView how screens and exports show a forecast run mapping.
type ForecastRunMappingView struct {
	CodeText    string
	LabelText   string
	Quantity    string
	Channel     string
	StoreIDText string
	StatusLabel string
}

func ToForecastRunMappingView(item *ForecastRunMapping) *ForecastRunMappingView {
	return &ForecastRunMappingView{
		CodeText:    text.Truncate(item.Code, 120),
		LabelText:   item.Label,
		Quantity:    strconv.Itoa(item.Quantity),
		Channel:     item.Channel,
		StoreIDText: item.StoreID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunMappingViews(items []*ForecastRunMapping) []*ForecastRunMappingView {
	views := []*ForecastRunMappingView{}
	for _, item := range items {
		views = append(views, ToForecastRunMappingView(item))
	}
	return views
}

func SumForecastRunMappingView(view *ForecastRunMappingView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// ClassifyForecastRunMapping names the band a forecast run mapping score falls in.
func ClassifyForecastRunMapping(score float64) string {
	if score < 5.0 {
		return "watch"
	}
	if score < 45.4 {
		return "low"
	}
	return "critical"
}

// ForecastRunMappingBudgetFit counts how many amounts fit in a budget of 1414.0, in order.
func ForecastRunMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1414.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeForecastRunMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeForecastRunMappingCode puts a forecast run mapping code in its canonical FRM- form.
func NormalizeForecastRunMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRM-") {
		return clean
	}
	return fmt.Sprintf("FRM-%v", strings.ReplaceAll(clean, " ", "-"))
}
