package target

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

// StylistQuotaStatus where a stylist quota is in its life cycle.
type StylistQuotaStatus string

const (
	StylistQuotaStatusPlanned    StylistQuotaStatus = "planned"
	StylistQuotaStatusScheduled  StylistQuotaStatus = "scheduled"
	StylistQuotaStatusInProgress StylistQuotaStatus = "in_progress"
	StylistQuotaStatusCompleted  StylistQuotaStatus = "completed"
	StylistQuotaStatusCancelled  StylistQuotaStatus = "cancelled"
)

// StylistQuota is a stylist quota. Its code is unique within a tenant.
type StylistQuota struct {
	Code         string
	Label        string
	LeadTimeDays int
	Title        string
	Discount     float64
	Locale       string
	GraceDays    int
	Status       StylistQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistQuota) IsTerminal() bool {
	switch s.Status {
	case StylistQuotaStatusCancelled:
		return true
	}
	return false
}

func (s *StylistQuota) CanMoveTo(next StylistQuotaStatus) bool {
	switch s.Status {
	case StylistQuotaStatusPlanned:
		return next == StylistQuotaStatusCancelled
	case StylistQuotaStatusScheduled:
		return next == StylistQuotaStatusCompleted
	case StylistQuotaStatusInProgress:
		switch next {
		case StylistQuotaStatusCancelled:
			return true
		}
		return false
	case StylistQuotaStatusCompleted:
		switch next {
		case StylistQuotaStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *StylistQuota) MoveTo(next StylistQuotaStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist quota %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *StylistQuota) NetLoad() float64 {
	return math.Round((float64(s.LeadTimeDays)-s.Discount)*100) / 100
}

func (s *StylistQuota) Copy() *StylistQuota {
	return &StylistQuota{
		Code:         s.Code,
		Label:        s.Label,
		LeadTimeDays: s.LeadTimeDays,
		Title:        s.Title,
		Discount:     s.Discount,
		Locale:       s.Locale,
		GraceDays:    s.GraceDays,
		Status:       s.Status,
	}
}

func (s *StylistQuota) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewStylistQuota starts a stylist quota in status planned.
func NewStylistQuota(code string, label string) *StylistQuota {
	return &StylistQuota{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Title:        "",
		Discount:     0.0,
		Locale:       "",
		GraceDays:    0,
		Status:       StylistQuotaStatusPlanned,
	}
}

// StylistQuotaRule is a rule a stylist quota must pass. Check returns its problems, or none.
type StylistQuotaRule interface {
	Check(item *StylistQuota) []string
}

type StylistQuotaTitleLengthRule struct {
	MaxLength int
}

var _ StylistQuotaRule = (*StylistQuotaTitleLengthRule)(nil)

func (s *StylistQuotaTitleLengthRule) Check(item *StylistQuota) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistQuotaAllowedLabelRule struct {
	Allowed []string
}

var _ StylistQuotaRule = (*StylistQuotaAllowedLabelRule)(nil)

func (s *StylistQuotaAllowedLabelRule) Check(item *StylistQuota) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type StylistQuotaRequiredLocaleRule struct {
	Message string
}

var _ StylistQuotaRule = (*StylistQuotaRequiredLocaleRule)(nil)

func (s *StylistQuotaRequiredLocaleRule) Check(item *StylistQuota) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistQuotaValidator runs every rule of a stylist quota.
type StylistQuotaValidator struct {
	Rules []StylistQuotaRule
}

func (s *StylistQuotaValidator) Validate(item *StylistQuota) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StylistQuotaValidator) RequireValid(item *StylistQuota) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistQuotaValidator) ValidateAll(items []*StylistQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistQuotaValidator() *StylistQuotaValidator {
	return &StylistQuotaValidator{
		Rules: []StylistQuotaRule{
			&StylistQuotaTitleLengthRule{MaxLength: 86400},
			&StylistQuotaAllowedLabelRule{Allowed: []string{"batched", "batched", "pending"}},
			&StylistQuotaRequiredLocaleRule{Message: "stylist quota needs this field"},
		},
	}
}

// StylistQuotaStore keeps stylist quotas by code.
type StylistQuotaStore interface {
	Find(code string) (*StylistQuota, bool)
	Save(item *StylistQuota)
	Remove(code string) bool
	List() []*StylistQuota
}

// MemoryStylistQuotaStore keeps records in memory, in the order they were first saved.
type MemoryStylistQuotaStore struct {
	Items map[string]*StylistQuota
	Order []string
}

var _ StylistQuotaStore = (*MemoryStylistQuotaStore)(nil)

func (m *MemoryStylistQuotaStore) Find(code string) (*StylistQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistQuotaStore) Save(item *StylistQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistQuotaStore) Remove(code string) bool {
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

func (m *MemoryStylistQuotaStore) List() []*StylistQuota {
	out := []*StylistQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistQuotaStore() StylistQuotaStore {
	return &MemoryStylistQuotaStore{Items: map[string]*StylistQuota{}, Order: []string{}}
}

// CachedStylistQuotaStore serves reads from a short-lived cache in front of another store.
type CachedStylistQuotaStore struct {
	Inner  StylistQuotaStore
	Cache  *cache.TTLCache[*StylistQuota]
	Hits   int
	Misses int
}

var _ StylistQuotaStore = (*CachedStylistQuotaStore)(nil)

func (c *CachedStylistQuotaStore) Find(code string) (*StylistQuota, bool) {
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

func (c *CachedStylistQuotaStore) Save(item *StylistQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistQuotaStore) List() []*StylistQuota {
	return c.Inner.List()
}

func NewCachedStylistQuotaStore(inner StylistQuotaStore, ttl int, clockValue clock.Clock) StylistQuotaStore {
	return &CachedStylistQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistQuota](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistQuotaQuery selects stylist quotas. Empty fields match all.
type StylistQuotaQuery struct {
	Locale      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *StylistQuotaQuery) Matches(item *StylistQuota) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistQuotaQuery) Apply(items []*StylistQuota) []*StylistQuota {
	matched := collections.Filter(items, func(candidate *StylistQuota) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistQuotas(store StylistQuotaStore, query *StylistQuotaQuery) []*StylistQuota {
	return query.Apply(store.List())
}

// StylistQuotaView how screens and exports show a stylist quota.
type StylistQuotaView struct {
	CodeText         string
	LabelText        string
	LeadTimeDaysText string
	Title            string
	Discount         string
	Locale           string
	GraceDays        string
	StatusLabel      string
}

func ToStylistQuotaView(item *StylistQuota) *StylistQuotaView {
	return &StylistQuotaView{
		CodeText:         item.Code,
		LabelText:        text.Truncate(item.Label, 120),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Title:            text.Truncate(item.Title, 80),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Locale:           item.Locale,
		GraceDays:        strconv.Itoa(item.GraceDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToStylistQuotaViews(items []*StylistQuota) []*StylistQuotaView {
	views := []*StylistQuotaView{}
	for _, item := range items {
		views = append(views, ToStylistQuotaView(item))
	}
	return views
}

func SumStylistQuotaView(view *StylistQuotaView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedDiscount + float64(parsedGraceDays), nil
}

func StylistQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeStylistQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
