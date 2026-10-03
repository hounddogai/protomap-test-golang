package summary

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

// PickupSlotReservationStatus where a pickup slot reservation is in its life cycle.
type PickupSlotReservationStatus string

const (
	PickupSlotReservationStatusIdle     PickupSlotReservationStatus = "idle"
	PickupSlotReservationStatusWarming  PickupSlotReservationStatus = "warming"
	PickupSlotReservationStatusReady    PickupSlotReservationStatus = "ready"
	PickupSlotReservationStatusDraining PickupSlotReservationStatus = "draining"
	PickupSlotReservationStatusStopped  PickupSlotReservationStatus = "stopped"
)

// PickupSlotReservation is a pickup slot reservation as the pickup slot team keeps it.
type PickupSlotReservation struct {
	Code      string
	Title     string
	Attempts  int
	Threshold float64
	Ceiling   float64
	Status    PickupSlotReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotReservation) IsTerminal() bool {
	switch p.Status {
	case PickupSlotReservationStatusStopped:
		return true
	}
	return false
}

func (p *PickupSlotReservation) CanMoveTo(next PickupSlotReservationStatus) bool {
	switch p.Status {
	case PickupSlotReservationStatusIdle:
		return next == PickupSlotReservationStatusDraining
	case PickupSlotReservationStatusWarming:
		return next == PickupSlotReservationStatusReady || next == PickupSlotReservationStatusDraining
	case PickupSlotReservationStatusReady:
		return next == PickupSlotReservationStatusDraining || next == PickupSlotReservationStatusStopped
	case PickupSlotReservationStatusDraining:
		return next == PickupSlotReservationStatusStopped
	}
	return false
}

func (p *PickupSlotReservation) MoveTo(next PickupSlotReservationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot reservation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotReservation) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PickupSlotReservation) ProjectedVolume() float64 {
	return math.Round(p.Ceiling*float64(p.Attempts)*100) / 100
}

func (p *PickupSlotReservation) Copy() *PickupSlotReservation {
	return &PickupSlotReservation{
		Code:      p.Code,
		Title:     p.Title,
		Attempts:  p.Attempts,
		Threshold: p.Threshold,
		Ceiling:   p.Ceiling,
		Status:    p.Status,
	}
}

func (p *PickupSlotReservation) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPickupSlotReservation starts a pickup slot reservation in status idle.
func NewPickupSlotReservation(code string, title string) *PickupSlotReservation {
	return &PickupSlotReservation{
		Code:      code,
		Title:     title,
		Attempts:  0,
		Threshold: 0.0,
		Ceiling:   0.0,
		Status:    PickupSlotReservationStatusIdle,
	}
}

// PickupSlotReservationRule is a rule a pickup slot reservation must pass. Check returns its problems, or
// none.
type PickupSlotReservationRule interface {
	Check(item *PickupSlotReservation) []string
}

type PickupSlotReservationRequiredTitleRule struct {
	Message string
}

var _ PickupSlotReservationRule = (*PickupSlotReservationRequiredTitleRule)(nil)

func (p *PickupSlotReservationRequiredTitleRule) Check(item *PickupSlotReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotReservationTitleLengthRule struct {
	MaxLength int
}

var _ PickupSlotReservationRule = (*PickupSlotReservationTitleLengthRule)(nil)

func (p *PickupSlotReservationTitleLengthRule) Check(item *PickupSlotReservation) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotReservationThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotReservationRule = (*PickupSlotReservationThresholdRangeRule)(nil)

func (p *PickupSlotReservationThresholdRangeRule) Check(item *PickupSlotReservation) []string {
	value := item.Threshold
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotReservationAttemptsRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotReservationRule = (*PickupSlotReservationAttemptsRangeRule)(nil)

func (p *PickupSlotReservationAttemptsRangeRule) Check(item *PickupSlotReservation) []string {
	value := item.Attempts
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotReservationCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotReservationRule = (*PickupSlotReservationCeilingRangeRule)(nil)

func (p *PickupSlotReservationCeilingRangeRule) Check(item *PickupSlotReservation) []string {
	value := item.Ceiling
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotReservationAllowedCodeRule struct {
	Allowed []string
}

var _ PickupSlotReservationRule = (*PickupSlotReservationAllowedCodeRule)(nil)

func (p *PickupSlotReservationAllowedCodeRule) Check(item *PickupSlotReservation) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

// PickupSlotReservationValidator runs every rule of a pickup slot reservation.
type PickupSlotReservationValidator struct {
	Rules []PickupSlotReservationRule
}

func (p *PickupSlotReservationValidator) Validate(item *PickupSlotReservation) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PickupSlotReservationValidator) RequireValid(item *PickupSlotReservation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotReservationValidator) ValidateAll(items []*PickupSlotReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotReservationValidator() *PickupSlotReservationValidator {
	return &PickupSlotReservationValidator{
		Rules: []PickupSlotReservationRule{
			&PickupSlotReservationRequiredTitleRule{Message: "pickup slot reservation needs a value"},
			&PickupSlotReservationTitleLengthRule{MaxLength: 16},
			&PickupSlotReservationThresholdRangeRule{Min: 2.1, Max: 2899.1},
			&PickupSlotReservationAttemptsRangeRule{Min: 86400, Max: 86400},
			&PickupSlotReservationCeilingRangeRule{Min: 0.1, Max: 1207.5},
			&PickupSlotReservationAllowedCodeRule{Allowed: []string{"weighted", "scheduled"}},
		},
	}
}

// PickupSlotReservationStore keeps pickup slot reservations by code.
type PickupSlotReservationStore interface {
	Find(code string) (*PickupSlotReservation, bool)
	Save(item *PickupSlotReservation)
	Remove(code string) bool
	List() []*PickupSlotReservation
}

// MemoryPickupSlotReservationStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotReservationStore struct {
	Items map[string]*PickupSlotReservation
	Order []string
}

var _ PickupSlotReservationStore = (*MemoryPickupSlotReservationStore)(nil)

func (m *MemoryPickupSlotReservationStore) Find(code string) (*PickupSlotReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotReservationStore) Save(item *PickupSlotReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotReservationStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotReservationStore) List() []*PickupSlotReservation {
	out := []*PickupSlotReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotReservationStore() PickupSlotReservationStore {
	return &MemoryPickupSlotReservationStore{Items: map[string]*PickupSlotReservation{}, Order: []string{}}
}

// CachedPickupSlotReservationStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotReservationStore struct {
	Inner  PickupSlotReservationStore
	Cache  *cache.TTLCache[*PickupSlotReservation]
	Hits   int
	Misses int
}

var _ PickupSlotReservationStore = (*CachedPickupSlotReservationStore)(nil)

func (c *CachedPickupSlotReservationStore) Find(code string) (*PickupSlotReservation, bool) {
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

func (c *CachedPickupSlotReservationStore) Save(item *PickupSlotReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotReservationStore) List() []*PickupSlotReservation {
	return c.Inner.List()
}

func NewCachedPickupSlotReservationStore(inner PickupSlotReservationStore, ttl int, clockValue clock.Clock) PickupSlotReservationStore {
	return &CachedPickupSlotReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotReservation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotReservationQuery selects pickup slot reservations. Empty fields match all.
type PickupSlotReservationQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (p *PickupSlotReservationQuery) Matches(item *PickupSlotReservation) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Ceiling < p.MinCeiling {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotReservationQuery) Apply(items []*PickupSlotReservation) []*PickupSlotReservation {
	matched := collections.Filter(items, func(candidate *PickupSlotReservation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotReservations(store PickupSlotReservationStore, query *PickupSlotReservationQuery) []*PickupSlotReservation {
	return query.Apply(store.List())
}

// PickupSlotReservationView how screens and exports show a pickup slot reservation.
type PickupSlotReservationView struct {
	CodeText    string
	Title       string
	Attempts    string
	Threshold   string
	Ceiling     string
	StatusLabel string
}

func ToPickupSlotReservationView(item *PickupSlotReservation) *PickupSlotReservationView {
	return &PickupSlotReservationView{
		CodeText:    text.Truncate(item.Code, 120),
		Title:       item.Title,
		Attempts:    strconv.Itoa(item.Attempts),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotReservationViews(items []*PickupSlotReservation) []*PickupSlotReservationView {
	views := []*PickupSlotReservationView{}
	for _, item := range items {
		views = append(views, ToPickupSlotReservationView(item))
	}
	return views
}

func SumPickupSlotReservationView(view *PickupSlotReservationView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedAttempts) + parsedThreshold + parsedCeiling, nil
}

func MergePickupSlotReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPickupSlotReservation names the band a pickup slot reservation score falls in.
func ClassifyPickupSlotReservation(score float64) string {
	if score < 35.9 {
		return "ok"
	}
	if score < 44.4 {
		return "minimal"
	}
	if score < 82.9 {
		return "medium"
	}
	return "elevated"
}

func PickupSlotReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
