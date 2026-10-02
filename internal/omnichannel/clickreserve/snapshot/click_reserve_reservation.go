package snapshot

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

// ClickReserveReservationStatus where a click reserve reservation is in its life cycle.
type ClickReserveReservationStatus string

const (
	ClickReserveReservationStatusDraft     ClickReserveReservationStatus = "draft"
	ClickReserveReservationStatusPending   ClickReserveReservationStatus = "pending"
	ClickReserveReservationStatusActive    ClickReserveReservationStatus = "active"
	ClickReserveReservationStatusSuspended ClickReserveReservationStatus = "suspended"
	ClickReserveReservationStatusClosed    ClickReserveReservationStatus = "closed"
)

// ClickReserveReservation is one click reserve reservation, with what the planners need to act on it.
type ClickReserveReservation struct {
	Code            string
	Label           string
	Description     string
	Region          string
	Phone           string
	DurationMinutes int
	Sequence        int
	Title           string
	Status          ClickReserveReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveReservation) IsTerminal() bool {
	switch c.Status {
	case ClickReserveReservationStatusClosed:
		return true
	}
	return false
}

func (c *ClickReserveReservation) CanMoveTo(next ClickReserveReservationStatus) bool {
	switch c.Status {
	case ClickReserveReservationStatusDraft:
		switch next {
		case ClickReserveReservationStatusActive, ClickReserveReservationStatusClosed:
			return true
		}
		return false
	case ClickReserveReservationStatusPending:
		switch next {
		case ClickReserveReservationStatusActive:
			return true
		}
		return false
	case ClickReserveReservationStatusActive:
		switch next {
		case ClickReserveReservationStatusSuspended, ClickReserveReservationStatusClosed:
			return true
		}
		return false
	case ClickReserveReservationStatusSuspended:
		return next == ClickReserveReservationStatusClosed
	}
	return false
}

func (c *ClickReserveReservation) MoveTo(next ClickReserveReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "click reserve reservation", c.Code)
}

func (c *ClickReserveReservation) AdjustedTotal() float64 {
	return math.Round((float64(c.Sequence)+float64(c.DurationMinutes))*100) / 100
}

func (c *ClickReserveReservation) Copy() *ClickReserveReservation {
	return &ClickReserveReservation{
		Code:            c.Code,
		Label:           c.Label,
		Description:     c.Description,
		Region:          c.Region,
		Phone:           c.Phone,
		DurationMinutes: c.DurationMinutes,
		Sequence:        c.Sequence,
		Title:           c.Title,
		Status:          c.Status,
	}
}

func (c *ClickReserveReservation) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewClickReserveReservation starts a click reserve reservation in status draft.
func NewClickReserveReservation(code string, label string) *ClickReserveReservation {
	return &ClickReserveReservation{
		Code:            code,
		Label:           label,
		Description:     "",
		Region:          "",
		Phone:           "",
		DurationMinutes: 0,
		Sequence:        0,
		Title:           "",
		Status:          ClickReserveReservationStatusDraft,
	}
}

// ClickReserveReservationRule is a rule a click reserve reservation must pass. Check returns its problems, or
// none.
type ClickReserveReservationRule interface {
	Check(item *ClickReserveReservation) []string
}

type ClickReserveReservationRequiredLabelRule struct {
	Message string
}

var _ ClickReserveReservationRule = (*ClickReserveReservationRequiredLabelRule)(nil)

func (c *ClickReserveReservationRequiredLabelRule) Check(item *ClickReserveReservation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveReservationRequiredDescriptionRule struct {
	Message string
}

var _ ClickReserveReservationRule = (*ClickReserveReservationRequiredDescriptionRule)(nil)

func (c *ClickReserveReservationRequiredDescriptionRule) Check(item *ClickReserveReservation) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveReservationRequiredCodeRule struct {
	Message string
}

var _ ClickReserveReservationRule = (*ClickReserveReservationRequiredCodeRule)(nil)

func (c *ClickReserveReservationRequiredCodeRule) Check(item *ClickReserveReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveReservationCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveReservationRule = (*ClickReserveReservationCodePrefixRule)(nil)

func (c *ClickReserveReservationCodePrefixRule) Check(item *ClickReserveReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClickReserveReservationValidator runs every rule of a click reserve reservation.
type ClickReserveReservationValidator struct {
	Rules []ClickReserveReservationRule
}

func (c *ClickReserveReservationValidator) Validate(item *ClickReserveReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveReservationValidator) RequireValid(item *ClickReserveReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveReservationValidator) ValidateAll(items []*ClickReserveReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveReservationValidator() *ClickReserveReservationValidator {
	return &ClickReserveReservationValidator{
		Rules: []ClickReserveReservationRule{
			&ClickReserveReservationRequiredLabelRule{Message: "click reserve reservation needs an entry"},
			&ClickReserveReservationRequiredDescriptionRule{Message: "click reserve reservation needs an entry"},
			&ClickReserveReservationRequiredCodeRule{Message: "click reserve reservation needs an entry"},
			&ClickReserveReservationCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// ClickReserveReservationStore keeps click reserve reservations by code.
type ClickReserveReservationStore interface {
	Find(code string) (*ClickReserveReservation, bool)
	Save(item *ClickReserveReservation)
	Remove(code string) bool
	List() []*ClickReserveReservation
}

// MemoryClickReserveReservationStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveReservationStore struct {
	Items map[string]*ClickReserveReservation
	Order []string
}

var _ ClickReserveReservationStore = (*MemoryClickReserveReservationStore)(nil)

func (m *MemoryClickReserveReservationStore) Find(code string) (*ClickReserveReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveReservationStore) Save(item *ClickReserveReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveReservationStore) Remove(code string) bool {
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

func (m *MemoryClickReserveReservationStore) List() []*ClickReserveReservation {
	out := []*ClickReserveReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveReservationStore() ClickReserveReservationStore {
	return &MemoryClickReserveReservationStore{Items: map[string]*ClickReserveReservation{}, Order: []string{}}
}

// CachedClickReserveReservationStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveReservationStore struct {
	Inner  ClickReserveReservationStore
	Cache  *cache.TTLCache[*ClickReserveReservation]
	Hits   int
	Misses int
}

var _ ClickReserveReservationStore = (*CachedClickReserveReservationStore)(nil)

func (c *CachedClickReserveReservationStore) Find(code string) (*ClickReserveReservation, bool) {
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

func (c *CachedClickReserveReservationStore) Save(item *ClickReserveReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveReservationStore) List() []*ClickReserveReservation {
	return c.Inner.List()
}

func NewCachedClickReserveReservationStore(inner ClickReserveReservationStore, ttl int, clockValue clock.Clock) ClickReserveReservationStore {
	return &CachedClickReserveReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveReservationQuery selects click reserve reservations. Empty fields match all.
type ClickReserveReservationQuery struct {
	Region      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (c *ClickReserveReservationQuery) Matches(item *ClickReserveReservation) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Sequence < c.MinSequence {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveReservationQuery) Apply(items []*ClickReserveReservation) []*ClickReserveReservation {
	matched := collections.Filter(items, func(candidate *ClickReserveReservation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveReservations(store ClickReserveReservationStore, query *ClickReserveReservationQuery) []*ClickReserveReservation {
	return query.Apply(store.List())
}

// ClickReserveReservationView how screens and exports show a click reserve reservation.
type ClickReserveReservationView struct {
	CodeText        string
	Label           string
	Description     string
	Region          string
	Phone           string
	DurationMinutes string
	Sequence        string
	TitleText       string
	StatusLabel     string
}

func ToClickReserveReservationView(item *ClickReserveReservation) *ClickReserveReservationView {
	return &ClickReserveReservationView{
		CodeText:        item.Code,
		Label:           item.Label,
		Description:     item.Description,
		Region:          text.Truncate(item.Region, 64),
		Phone:           item.Phone,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Sequence:        strconv.Itoa(item.Sequence),
		TitleText:       text.Truncate(item.Title, 40),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveReservationViews(items []*ClickReserveReservation) []*ClickReserveReservationView {
	views := []*ClickReserveReservationView{}
	for _, item := range items {
		views = append(views, ToClickReserveReservationView(item))
	}
	return views
}

func SumClickReserveReservationView(view *ClickReserveReservationView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedSequence), nil
}

func ClickReserveReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func ClickReserveReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
