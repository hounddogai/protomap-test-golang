package notice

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictListingPreferenceStatus where a strict listing preference is in its life cycle.
type StrictListingPreferenceStatus string

const (
	StrictListingPreferenceStatusCreated   StrictListingPreferenceStatus = "created"
	StrictListingPreferenceStatusValidated StrictListingPreferenceStatus = "validated"
	StrictListingPreferenceStatusPublished StrictListingPreferenceStatus = "published"
	StrictListingPreferenceStatusRetired   StrictListingPreferenceStatus = "retired"
)

// StrictListingPreference is a strict listing preference as the listing team keeps it.
type StrictListingPreference struct {
	Code            string
	Name            string
	ExpiresAt       int
	DurationMinutes int
	BatchSize       int
	PromoCode       string
	Brand           string
	Priority        int
	Status          StrictListingPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictListingPreference) IsTerminal() bool {
	switch s.Status {
	case StrictListingPreferenceStatusRetired:
		return true
	}
	return false
}

func (s *StrictListingPreference) CanMoveTo(next StrictListingPreferenceStatus) bool {
	switch s.Status {
	case StrictListingPreferenceStatusCreated:
		switch next {
		case StrictListingPreferenceStatusRetired:
			return true
		}
		return false
	case StrictListingPreferenceStatusValidated:
		return next == StrictListingPreferenceStatusRetired
	case StrictListingPreferenceStatusPublished:
		return next == StrictListingPreferenceStatusRetired
	}
	return false
}

func (s *StrictListingPreference) MoveTo(next StrictListingPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict listing preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *StrictListingPreference) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *StrictListingPreference) ProjectedTotal() float64 {
	return math.Round((float64(s.DurationMinutes)+float64(s.ExpiresAt))*100) / 100
}

func (s *StrictListingPreference) Copy() *StrictListingPreference {
	return &StrictListingPreference{
		Code:            s.Code,
		Name:            s.Name,
		ExpiresAt:       s.ExpiresAt,
		DurationMinutes: s.DurationMinutes,
		BatchSize:       s.BatchSize,
		PromoCode:       s.PromoCode,
		Brand:           s.Brand,
		Priority:        s.Priority,
		Status:          s.Status,
	}
}

func (s *StrictListingPreference) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictListingPreference starts a strict listing preference in status created.
func NewStrictListingPreference(code string, name string) *StrictListingPreference {
	return &StrictListingPreference{
		Code:            code,
		Name:            name,
		ExpiresAt:       0,
		DurationMinutes: 0,
		BatchSize:       0,
		PromoCode:       "",
		Brand:           "",
		Priority:        0,
		Status:          StrictListingPreferenceStatusCreated,
	}
}

// StrictListingPreferenceRule is a rule a strict listing preference must pass. Check returns its problems, or
// none.
type StrictListingPreferenceRule interface {
	Check(item *StrictListingPreference) []string
}

type StrictListingPreferenceRequiredNameRule struct {
	Message string
}

var _ StrictListingPreferenceRule = (*StrictListingPreferenceRequiredNameRule)(nil)

func (s *StrictListingPreferenceRequiredNameRule) Check(item *StrictListingPreference) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictListingPreferenceAllowedPromoCodeRule struct {
	Allowed []string
}

var _ StrictListingPreferenceRule = (*StrictListingPreferenceAllowedPromoCodeRule)(nil)

func (s *StrictListingPreferenceAllowedPromoCodeRule) Check(item *StrictListingPreference) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is not allowed", item.PromoCode)}
	}
	return []string{}
}

type StrictListingPreferenceDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ StrictListingPreferenceRule = (*StrictListingPreferenceDurationMinutesRangeRule)(nil)

func (s *StrictListingPreferenceDurationMinutesRangeRule) Check(item *StrictListingPreference) []string {
	value := item.DurationMinutes
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictListingPreferenceRequiredCodeRule struct {
	Message string
}

var _ StrictListingPreferenceRule = (*StrictListingPreferenceRequiredCodeRule)(nil)

func (s *StrictListingPreferenceRequiredCodeRule) Check(item *StrictListingPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StrictListingPreferenceValidator runs every rule of a strict listing preference.
type StrictListingPreferenceValidator struct {
	Rules []StrictListingPreferenceRule
}

func (s *StrictListingPreferenceValidator) Validate(item *StrictListingPreference) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictListingPreferenceValidator) RequireValid(item *StrictListingPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictListingPreferenceValidator) ValidateAll(items []*StrictListingPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictListingPreferenceValidator() *StrictListingPreferenceValidator {
	return &StrictListingPreferenceValidator{
		Rules: []StrictListingPreferenceRule{
			&StrictListingPreferenceRequiredNameRule{Message: "strict listing preference needs an entry"},
			&StrictListingPreferenceAllowedPromoCodeRule{Allowed: []string{"scheduled"}},
			&StrictListingPreferenceDurationMinutesRangeRule{Min: 80, Max: 3600},
			&StrictListingPreferenceRequiredCodeRule{Message: "strict listing preference needs an entry"},
		},
	}
}

// StrictListingPreferenceStore keeps strict listing preferences by code.
type StrictListingPreferenceStore interface {
	Find(code string) (*StrictListingPreference, bool)
	Save(item *StrictListingPreference)
	Remove(code string) bool
	List() []*StrictListingPreference
}

// MemoryStrictListingPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryStrictListingPreferenceStore struct {
	Items map[string]*StrictListingPreference
	Order []string
}

var _ StrictListingPreferenceStore = (*MemoryStrictListingPreferenceStore)(nil)

func (m *MemoryStrictListingPreferenceStore) Find(code string) (*StrictListingPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictListingPreferenceStore) Save(item *StrictListingPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictListingPreferenceStore) Remove(code string) bool {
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

func (m *MemoryStrictListingPreferenceStore) List() []*StrictListingPreference {
	out := []*StrictListingPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictListingPreferenceStore() StrictListingPreferenceStore {
	return &MemoryStrictListingPreferenceStore{Items: map[string]*StrictListingPreference{}, Order: []string{}}
}

// CachedStrictListingPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedStrictListingPreferenceStore struct {
	Inner  StrictListingPreferenceStore
	Cache  *cache.TTLCache[*StrictListingPreference]
	Hits   int
	Misses int
}

var _ StrictListingPreferenceStore = (*CachedStrictListingPreferenceStore)(nil)

func (c *CachedStrictListingPreferenceStore) Find(code string) (*StrictListingPreference, bool) {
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

func (c *CachedStrictListingPreferenceStore) Save(item *StrictListingPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictListingPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictListingPreferenceStore) List() []*StrictListingPreference {
	return c.Inner.List()
}

func NewCachedStrictListingPreferenceStore(inner StrictListingPreferenceStore, ttl int, clockValue clock.Clock) StrictListingPreferenceStore {
	return &CachedStrictListingPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictListingPreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictListingPreferenceQuery selects strict listing preferences. Empty fields match all.
type StrictListingPreferenceQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *StrictListingPreferenceQuery) Matches(item *StrictListingPreference) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictListingPreferenceQuery) Apply(items []*StrictListingPreference) []*StrictListingPreference {
	matched := collections.Filter(items, func(candidate *StrictListingPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictListingPreferences(store StrictListingPreferenceStore, query *StrictListingPreferenceQuery) []*StrictListingPreference {
	return query.Apply(store.List())
}

// StrictListingPreferenceView how screens and exports show a strict listing preference.
type StrictListingPreferenceView struct {
	CodeText        string
	NameText        string
	ExpiresAt       string
	DurationMinutes string
	BatchSize       string
	PromoCode       string
	Brand           string
	PriorityText    string
	StatusLabel     string
}

func ToStrictListingPreferenceView(item *StrictListingPreference) *StrictListingPreferenceView {
	return &StrictListingPreferenceView{
		CodeText:        text.Truncate(item.Code, 40),
		NameText:        item.Name,
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		BatchSize:       strconv.Itoa(item.BatchSize),
		PromoCode:       item.PromoCode,
		Brand:           item.Brand,
		PriorityText:    strconv.Itoa(item.Priority),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToStrictListingPreferenceViews(items []*StrictListingPreference) []*StrictListingPreferenceView {
	views := []*StrictListingPreferenceView{}
	for _, item := range items {
		views = append(views, ToStrictListingPreferenceView(item))
	}
	return views
}

func SumStrictListingPreferenceView(view *StrictListingPreferenceView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedDurationMinutes) + float64(parsedBatchSize), nil
}

func StrictListingPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// StrictListingPreferenceBudgetFit counts how many amounts fit in a budget of 95609.0, in order.
func StrictListingPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95609.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeStrictListingPreferenceCode puts a strict listing preference code in its canonical SLP- form.
func NormalizeStrictListingPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SLP-") {
		return clean
	}
	return fmt.Sprintf("SLP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyStrictListingPreference names the band a strict listing preference score falls in.
func ClassifyStrictListingPreference(score float64) string {
	if score < 6.2 {
		return "critical"
	}
	if score < 16.0 {
		return "high"
	}
	return "ok"
}
