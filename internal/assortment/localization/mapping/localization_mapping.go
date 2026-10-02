// Package mapping holds the localization mapping records of assortment's localization work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationMappingStatus where a localization mapping is in its life cycle.
type LocalizationMappingStatus string

const (
	LocalizationMappingStatusRequested LocalizationMappingStatus = "requested"
	LocalizationMappingStatusGranted   LocalizationMappingStatus = "granted"
	LocalizationMappingStatusRevoked   LocalizationMappingStatus = "revoked"
	LocalizationMappingStatusExpired   LocalizationMappingStatus = "expired"
)

// LocalizationMapping is the record of a localization mapping and its current status.
type LocalizationMapping struct {
	Code            string
	Title           string
	GraceDays       int
	ShelfCode       string
	Reviewer        string
	Phone           string
	DurationMinutes int
	Budget          float64
	Approved        bool
	Visible         bool
	Segment         string
	Status          LocalizationMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationMapping) IsTerminal() bool {
	switch l.Status {
	case LocalizationMappingStatusExpired:
		return true
	}
	return false
}

func (l *LocalizationMapping) CanMoveTo(next LocalizationMappingStatus) bool {
	switch l.Status {
	case LocalizationMappingStatusRequested:
		switch next {
		case LocalizationMappingStatusGranted, LocalizationMappingStatusRevoked:
			return true
		}
		return false
	case LocalizationMappingStatusGranted:
		switch next {
		case LocalizationMappingStatusRevoked, LocalizationMappingStatusExpired:
			return true
		}
		return false
	case LocalizationMappingStatusRevoked:
		switch next {
		case LocalizationMappingStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationMapping) MoveTo(next LocalizationMappingStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization mapping %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationMapping) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *LocalizationMapping) WeightedValue() float64 {
	return math.Round(l.Budget*float64(l.GraceDays)*100) / 100
}

func (l *LocalizationMapping) Copy() *LocalizationMapping {
	return &LocalizationMapping{
		Code:            l.Code,
		Title:           l.Title,
		GraceDays:       l.GraceDays,
		ShelfCode:       l.ShelfCode,
		Reviewer:        l.Reviewer,
		Phone:           l.Phone,
		DurationMinutes: l.DurationMinutes,
		Budget:          l.Budget,
		Approved:        l.Approved,
		Visible:         l.Visible,
		Segment:         l.Segment,
		Status:          l.Status,
	}
}

func (l *LocalizationMapping) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLocalizationMapping starts a localization mapping in status requested.
func NewLocalizationMapping(code string, title string) *LocalizationMapping {
	return &LocalizationMapping{
		Code:            code,
		Title:           title,
		GraceDays:       0,
		ShelfCode:       "",
		Reviewer:        "",
		Phone:           "",
		DurationMinutes: 0,
		Budget:          0.0,
		Approved:        false,
		Visible:         false,
		Segment:         "",
		Status:          LocalizationMappingStatusRequested,
	}
}

// LocalizationMappingRule is a rule a localization mapping must pass. Check returns its problems, or none.
type LocalizationMappingRule interface {
	Check(item *LocalizationMapping) []string
}

type LocalizationMappingCodePrefixRule struct {
	Prefix string
}

var _ LocalizationMappingRule = (*LocalizationMappingCodePrefixRule)(nil)

func (l *LocalizationMappingCodePrefixRule) Check(item *LocalizationMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LocalizationMappingRequiredCodeRule struct {
	Message string
}

var _ LocalizationMappingRule = (*LocalizationMappingRequiredCodeRule)(nil)

func (l *LocalizationMappingRequiredCodeRule) Check(item *LocalizationMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationMappingRequiredShelfCodeRule struct {
	Message string
}

var _ LocalizationMappingRule = (*LocalizationMappingRequiredShelfCodeRule)(nil)

func (l *LocalizationMappingRequiredShelfCodeRule) Check(item *LocalizationMapping) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LocalizationMappingValidator runs every rule of a localization mapping.
type LocalizationMappingValidator struct {
	Rules []LocalizationMappingRule
}

func (l *LocalizationMappingValidator) Validate(item *LocalizationMapping) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationMappingValidator) RequireValid(item *LocalizationMapping) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationMappingValidator) ValidateAll(items []*LocalizationMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationMappingValidator() *LocalizationMappingValidator {
	return &LocalizationMappingValidator{
		Rules: []LocalizationMappingRule{
			&LocalizationMappingCodePrefixRule{Prefix: "ACM"},
			&LocalizationMappingRequiredCodeRule{Message: "localization mapping needs this field"},
			&LocalizationMappingRequiredShelfCodeRule{Message: "localization mapping needs this field"},
		},
	}
}

// LocalizationMappingStore keeps localization mappings by code.
type LocalizationMappingStore interface {
	Find(code string) (*LocalizationMapping, bool)
	Save(item *LocalizationMapping)
	Remove(code string) bool
	List() []*LocalizationMapping
}

// MemoryLocalizationMappingStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationMappingStore struct {
	Items map[string]*LocalizationMapping
	Order []string
}

var _ LocalizationMappingStore = (*MemoryLocalizationMappingStore)(nil)

func (m *MemoryLocalizationMappingStore) Find(code string) (*LocalizationMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationMappingStore) Save(item *LocalizationMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationMappingStore) Remove(code string) bool {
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

func (m *MemoryLocalizationMappingStore) List() []*LocalizationMapping {
	out := []*LocalizationMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationMappingStore() LocalizationMappingStore {
	return &MemoryLocalizationMappingStore{Items: map[string]*LocalizationMapping{}, Order: []string{}}
}

// CachedLocalizationMappingStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationMappingStore struct {
	Inner  LocalizationMappingStore
	Cache  *cache.TTLCache[*LocalizationMapping]
	Hits   int
	Misses int
}

var _ LocalizationMappingStore = (*CachedLocalizationMappingStore)(nil)

func (c *CachedLocalizationMappingStore) Find(code string) (*LocalizationMapping, bool) {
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

func (c *CachedLocalizationMappingStore) Save(item *LocalizationMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationMappingStore) List() []*LocalizationMapping {
	return c.Inner.List()
}

func NewCachedLocalizationMappingStore(inner LocalizationMappingStore, ttl int, clockValue clock.Clock) LocalizationMappingStore {
	return &CachedLocalizationMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationMappingQuery selects localization mappings. Empty fields match all.
type LocalizationMappingQuery struct {
	Segment      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (l *LocalizationMappingQuery) Matches(item *LocalizationMapping) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.GraceDays < l.MinGraceDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationMappingQuery) Apply(items []*LocalizationMapping) []*LocalizationMapping {
	matched := collections.Filter(items, func(candidate *LocalizationMapping) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationMappings(store LocalizationMappingStore, query *LocalizationMappingQuery) []*LocalizationMapping {
	return query.Apply(store.List())
}

// LocalizationMappingView how screens and exports show a localization mapping.
type LocalizationMappingView struct {
	Code                string
	Title               string
	GraceDays           string
	ShelfCode           string
	Reviewer            string
	PhoneText           string
	DurationMinutesText string
	Budget              string
	Approved            string
	Visible             string
	Segment             string
	StatusLabel         string
}

func ToLocalizationMappingView(item *LocalizationMapping) *LocalizationMappingView {
	return &LocalizationMappingView{
		Code:                item.Code,
		Title:               text.Truncate(item.Title, 80),
		GraceDays:           strconv.Itoa(item.GraceDays),
		ShelfCode:           item.ShelfCode,
		Reviewer:            item.Reviewer,
		PhoneText:           item.Phone,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Budget:              strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Approved:            fmt.Sprintf("%v", item.Approved),
		Visible:             fmt.Sprintf("%v", item.Visible),
		Segment:             text.Truncate(item.Segment, 120),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationMappingViews(items []*LocalizationMapping) []*LocalizationMappingView {
	views := []*LocalizationMappingView{}
	for _, item := range items {
		views = append(views, ToLocalizationMappingView(item))
	}
	return views
}

func SumLocalizationMappingView(view *LocalizationMappingView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedDurationMinutes) + parsedBudget, nil
}

// LocalizationMappingManager moves localization mappings through their life cycle and keeps a journal of what
// it did.
type LocalizationMappingManager struct {
	Store     LocalizationMappingStore
	Validator *LocalizationMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LocalizationMappingManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationMappingManager) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization mapping %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationMappingStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *LocalizationMappingManager) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization mapping %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationMappingStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *LocalizationMappingManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLocalizationMappingManager(store LocalizationMappingStore, clockValue clock.Clock) *LocalizationMappingManager {
	return &LocalizationMappingManager{
		Store:     store,
		Validator: DefaultLocalizationMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeLocalizationMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLocalizationMappingCode puts a localization mapping code in its canonical LM- form.
func NormalizeLocalizationMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LM-") {
		return clean
	}
	return fmt.Sprintf("LM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyLocalizationMapping names the band a localization mapping score falls in.
func ClassifyLocalizationMapping(score float64) string {
	if score < 19.1 {
		return "high"
	}
	if score < 43.3 {
		return "elevated"
	}
	return "watch"
}
