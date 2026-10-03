package baseline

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

// ScorecardDraftStatus where a scorecard draft is in its life cycle.
type ScorecardDraftStatus string

const (
	ScorecardDraftStatusDraft     ScorecardDraftStatus = "draft"
	ScorecardDraftStatusPending   ScorecardDraftStatus = "pending"
	ScorecardDraftStatusActive    ScorecardDraftStatus = "active"
	ScorecardDraftStatusSuspended ScorecardDraftStatus = "suspended"
	ScorecardDraftStatusClosed    ScorecardDraftStatus = "closed"
)

// ScorecardDraft is the record of a scorecard draft and its current status.
type ScorecardDraft struct {
	Code      string
	Label     string
	OwnerID   string
	GraceDays int
	Discount  float64
	PromoCode string
	Status    ScorecardDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardDraft) IsTerminal() bool {
	switch s.Status {
	case ScorecardDraftStatusClosed:
		return true
	}
	return false
}

func (s *ScorecardDraft) CanMoveTo(next ScorecardDraftStatus) bool {
	switch s.Status {
	case ScorecardDraftStatusDraft:
		return next == ScorecardDraftStatusPending || next == ScorecardDraftStatusSuspended
	case ScorecardDraftStatusPending:
		switch next {
		case ScorecardDraftStatusActive:
			return true
		}
		return false
	case ScorecardDraftStatusActive:
		return next == ScorecardDraftStatusSuspended
	case ScorecardDraftStatusSuspended:
		switch next {
		case ScorecardDraftStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardDraft) MoveTo(next ScorecardDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard draft", s.Code)
}

func (s *ScorecardDraft) ProjectedExposure() float64 {
	return math.Round((float64(s.GraceDays)-s.Discount)*100) / 100
}

func (s *ScorecardDraft) Copy() *ScorecardDraft {
	return &ScorecardDraft{
		Code:      s.Code,
		Label:     s.Label,
		OwnerID:   s.OwnerID,
		GraceDays: s.GraceDays,
		Discount:  s.Discount,
		PromoCode: s.PromoCode,
		Status:    s.Status,
	}
}

func (s *ScorecardDraft) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardDraft starts a scorecard draft in status draft.
func NewScorecardDraft(code string, label string) *ScorecardDraft {
	return &ScorecardDraft{
		Code:      code,
		Label:     label,
		OwnerID:   "",
		GraceDays: 0,
		Discount:  0.0,
		PromoCode: "",
		Status:    ScorecardDraftStatusDraft,
	}
}

// ScorecardDraftRule is a rule a scorecard draft must pass. Check returns its problems, or none.
type ScorecardDraftRule interface {
	Check(item *ScorecardDraft) []string
}

type ScorecardDraftAllowedPromoCodeRule struct {
	Allowed []string
}

var _ ScorecardDraftRule = (*ScorecardDraftAllowedPromoCodeRule)(nil)

func (s *ScorecardDraftAllowedPromoCodeRule) Check(item *ScorecardDraft) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is too long", item.PromoCode)}
	}
	return []string{}
}

type ScorecardDraftOwnerIDLengthRule struct {
	MaxLength int
}

var _ ScorecardDraftRule = (*ScorecardDraftOwnerIDLengthRule)(nil)

func (s *ScorecardDraftOwnerIDLengthRule) Check(item *ScorecardDraft) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardDraftRequiredCodeRule struct {
	Message string
}

var _ ScorecardDraftRule = (*ScorecardDraftRequiredCodeRule)(nil)

func (s *ScorecardDraftRequiredCodeRule) Check(item *ScorecardDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardDraftCodePrefixRule struct {
	Prefix string
}

var _ ScorecardDraftRule = (*ScorecardDraftCodePrefixRule)(nil)

func (s *ScorecardDraftCodePrefixRule) Check(item *ScorecardDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScorecardDraftRequiredOwnerIDRule struct {
	Message string
}

var _ ScorecardDraftRule = (*ScorecardDraftRequiredOwnerIDRule)(nil)

func (s *ScorecardDraftRequiredOwnerIDRule) Check(item *ScorecardDraft) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardDraftValidator runs every rule of a scorecard draft.
type ScorecardDraftValidator struct {
	Rules []ScorecardDraftRule
}

func (s *ScorecardDraftValidator) Validate(item *ScorecardDraft) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardDraftValidator) RequireValid(item *ScorecardDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardDraftValidator) ValidateAll(items []*ScorecardDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardDraftValidator() *ScorecardDraftValidator {
	return &ScorecardDraftValidator{
		Rules: []ScorecardDraftRule{
			&ScorecardDraftAllowedPromoCodeRule{Allowed: []string{"regional", "global"}},
			&ScorecardDraftOwnerIDLengthRule{MaxLength: 32},
			&ScorecardDraftRequiredCodeRule{Message: "scorecard draft needs an entry"},
			&ScorecardDraftCodePrefixRule{Prefix: "OPS"},
			&ScorecardDraftRequiredOwnerIDRule{Message: "scorecard draft needs an entry"},
		},
	}
}

// ScorecardDraftStore keeps scorecard drafts by code.
type ScorecardDraftStore interface {
	Find(code string) (*ScorecardDraft, bool)
	Save(item *ScorecardDraft)
	Remove(code string) bool
	List() []*ScorecardDraft
}

// MemoryScorecardDraftStore keeps records in memory, in the order they were first saved.
type MemoryScorecardDraftStore struct {
	Items map[string]*ScorecardDraft
	Order []string
}

var _ ScorecardDraftStore = (*MemoryScorecardDraftStore)(nil)

func (m *MemoryScorecardDraftStore) Find(code string) (*ScorecardDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardDraftStore) Save(item *ScorecardDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardDraftStore) Remove(code string) bool {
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

func (m *MemoryScorecardDraftStore) List() []*ScorecardDraft {
	out := []*ScorecardDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardDraftStore() ScorecardDraftStore {
	return &MemoryScorecardDraftStore{Items: map[string]*ScorecardDraft{}, Order: []string{}}
}

// CachedScorecardDraftStore serves reads from a short-lived cache in front of another store.
type CachedScorecardDraftStore struct {
	Inner  ScorecardDraftStore
	Cache  *cache.TTLCache[*ScorecardDraft]
	Hits   int
	Misses int
}

var _ ScorecardDraftStore = (*CachedScorecardDraftStore)(nil)

func (c *CachedScorecardDraftStore) Find(code string) (*ScorecardDraft, bool) {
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

func (c *CachedScorecardDraftStore) Save(item *ScorecardDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardDraftStore) List() []*ScorecardDraft {
	return c.Inner.List()
}

func NewCachedScorecardDraftStore(inner ScorecardDraftStore, ttl int, clockValue clock.Clock) ScorecardDraftStore {
	return &CachedScorecardDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardDraftQuery selects scorecard drafts. Empty fields match all.
type ScorecardDraftQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *ScorecardDraftQuery) Matches(item *ScorecardDraft) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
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

func (s *ScorecardDraftQuery) Apply(items []*ScorecardDraft) []*ScorecardDraft {
	matched := collections.Filter(items, func(candidate *ScorecardDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardDrafts(store ScorecardDraftStore, query *ScorecardDraftQuery) []*ScorecardDraft {
	return query.Apply(store.List())
}

// ScorecardDraftView how screens and exports show a scorecard draft.
type ScorecardDraftView struct {
	CodeText    string
	Label       string
	OwnerID     string
	GraceDays   string
	Discount    string
	PromoCode   string
	StatusLabel string
}

func ToScorecardDraftView(item *ScorecardDraft) *ScorecardDraftView {
	return &ScorecardDraftView{
		CodeText:    item.Code,
		Label:       item.Label,
		OwnerID:     text.Truncate(item.OwnerID, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		PromoCode:   text.Truncate(item.PromoCode, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardDraftViews(items []*ScorecardDraft) []*ScorecardDraftView {
	views := []*ScorecardDraftView{}
	for _, item := range items {
		views = append(views, ToScorecardDraftView(item))
	}
	return views
}

func SumScorecardDraftView(view *ScorecardDraftView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedGraceDays) + parsedDiscount, nil
}

// ClassifyScorecardDraft names the band a scorecard draft score falls in.
func ClassifyScorecardDraft(score float64) string {
	if score < 18.2 {
		return "low"
	}
	if score < 52.6 {
		return "watch"
	}
	return "minimal"
}

func ScorecardDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
