package cycle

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

// StylistThresholdStatus where a stylist threshold is in its life cycle.
type StylistThresholdStatus string

const (
	StylistThresholdStatusProposed  StylistThresholdStatus = "proposed"
	StylistThresholdStatusApproved  StylistThresholdStatus = "approved"
	StylistThresholdStatusRejected  StylistThresholdStatus = "rejected"
	StylistThresholdStatusWithdrawn StylistThresholdStatus = "withdrawn"
)

// StylistThreshold is the record of a stylist threshold and its current status.
type StylistThreshold struct {
	Code         string
	Title        string
	Budget       float64
	LeadTimeDays int
	Discount     float64
	CreatedAt    int
	TaxCode      string
	ReorderPoint int
	Status       StylistThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistThreshold) IsTerminal() bool {
	switch s.Status {
	case StylistThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (s *StylistThreshold) CanMoveTo(next StylistThresholdStatus) bool {
	switch s.Status {
	case StylistThresholdStatusProposed:
		switch next {
		case StylistThresholdStatusWithdrawn:
			return true
		}
		return false
	case StylistThresholdStatusApproved:
		return next == StylistThresholdStatusRejected || next == StylistThresholdStatusWithdrawn
	case StylistThresholdStatusRejected:
		switch next {
		case StylistThresholdStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *StylistThreshold) MoveTo(next StylistThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *StylistThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *StylistThreshold) NetTotal() float64 {
	return math.Round((float64(s.CreatedAt)+s.Budget)*100) / 100
}

func (s *StylistThreshold) Copy() *StylistThreshold {
	return &StylistThreshold{
		Code:         s.Code,
		Title:        s.Title,
		Budget:       s.Budget,
		LeadTimeDays: s.LeadTimeDays,
		Discount:     s.Discount,
		CreatedAt:    s.CreatedAt,
		TaxCode:      s.TaxCode,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *StylistThreshold) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStylistThreshold starts a stylist threshold in status proposed.
func NewStylistThreshold(code string, title string) *StylistThreshold {
	return &StylistThreshold{
		Code:         code,
		Title:        title,
		Budget:       0.0,
		LeadTimeDays: 0,
		Discount:     0.0,
		CreatedAt:    0,
		TaxCode:      "",
		ReorderPoint: 0,
		Status:       StylistThresholdStatusProposed,
	}
}

// StylistThresholdRule is a rule a stylist threshold must pass. Check returns its problems, or none.
type StylistThresholdRule interface {
	Check(item *StylistThreshold) []string
}

type StylistThresholdRequiredTaxCodeRule struct {
	Message string
}

var _ StylistThresholdRule = (*StylistThresholdRequiredTaxCodeRule)(nil)

func (s *StylistThresholdRequiredTaxCodeRule) Check(item *StylistThreshold) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistThresholdCodePrefixRule struct {
	Prefix string
}

var _ StylistThresholdRule = (*StylistThresholdCodePrefixRule)(nil)

func (s *StylistThresholdCodePrefixRule) Check(item *StylistThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ StylistThresholdRule = (*StylistThresholdAllowedCodeRule)(nil)

func (s *StylistThresholdAllowedCodeRule) Check(item *StylistThreshold) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// StylistThresholdValidator runs every rule of a stylist threshold.
type StylistThresholdValidator struct {
	Rules []StylistThresholdRule
}

func (s *StylistThresholdValidator) Validate(item *StylistThreshold) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistThresholdValidator) RequireValid(item *StylistThreshold) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistThresholdValidator) ValidateAll(items []*StylistThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistThresholdValidator() *StylistThresholdValidator {
	return &StylistThresholdValidator{
		Rules: []StylistThresholdRule{
			&StylistThresholdRequiredTaxCodeRule{Message: "stylist threshold needs this field"},
			&StylistThresholdCodePrefixRule{Prefix: "ACM"},
			&StylistThresholdAllowedCodeRule{Allowed: []string{"global"}},
		},
	}
}

// StylistThresholdStore keeps stylist thresholds by code.
type StylistThresholdStore interface {
	Find(code string) (*StylistThreshold, bool)
	Save(item *StylistThreshold)
	Remove(code string) bool
	List() []*StylistThreshold
}

// MemoryStylistThresholdStore keeps records in memory, in the order they were first saved.
type MemoryStylistThresholdStore struct {
	Items map[string]*StylistThreshold
	Order []string
}

var _ StylistThresholdStore = (*MemoryStylistThresholdStore)(nil)

func (m *MemoryStylistThresholdStore) Find(code string) (*StylistThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistThresholdStore) Save(item *StylistThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistThresholdStore) Remove(code string) bool {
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

func (m *MemoryStylistThresholdStore) List() []*StylistThreshold {
	out := []*StylistThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistThresholdStore() StylistThresholdStore {
	return &MemoryStylistThresholdStore{Items: map[string]*StylistThreshold{}, Order: []string{}}
}

// CachedStylistThresholdStore serves reads from a short-lived cache in front of another store.
type CachedStylistThresholdStore struct {
	Inner  StylistThresholdStore
	Cache  *cache.TTLCache[*StylistThreshold]
	Hits   int
	Misses int
}

var _ StylistThresholdStore = (*CachedStylistThresholdStore)(nil)

func (c *CachedStylistThresholdStore) Find(code string) (*StylistThreshold, bool) {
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

func (c *CachedStylistThresholdStore) Save(item *StylistThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistThresholdStore) List() []*StylistThreshold {
	return c.Inner.List()
}

func NewCachedStylistThresholdStore(inner StylistThresholdStore, ttl int, clockValue clock.Clock) StylistThresholdStore {
	return &CachedStylistThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistThreshold](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistThresholdQuery selects stylist thresholds. Empty fields match all.
type StylistThresholdQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *StylistThresholdQuery) Matches(item *StylistThreshold) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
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

func (s *StylistThresholdQuery) Apply(items []*StylistThreshold) []*StylistThreshold {
	matched := collections.Filter(items, func(candidate *StylistThreshold) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistThresholds(store StylistThresholdStore, query *StylistThresholdQuery) []*StylistThreshold {
	return query.Apply(store.List())
}

// StylistThresholdView how screens and exports show a stylist threshold.
type StylistThresholdView struct {
	Code         string
	Title        string
	Budget       string
	LeadTimeDays string
	DiscountText string
	CreatedAt    string
	TaxCodeText  string
	ReorderPoint string
	StatusLabel  string
}

func ToStylistThresholdView(item *StylistThreshold) *StylistThresholdView {
	return &StylistThresholdView{
		Code:         item.Code,
		Title:        item.Title,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		TaxCodeText:  item.TaxCode,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistThresholdViews(items []*StylistThreshold) []*StylistThresholdView {
	views := []*StylistThresholdView{}
	for _, item := range items {
		views = append(views, ToStylistThresholdView(item))
	}
	return views
}

func SumStylistThresholdView(view *StylistThresholdView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedBudget + float64(parsedLeadTimeDays) + parsedDiscount, nil
}

// StylistThresholdCoordinator moves stylist thresholds through their life cycle and keeps a journal of what
// it did.
type StylistThresholdCoordinator struct {
	Store     StylistThresholdStore
	Validator *StylistThresholdValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StylistThresholdCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistThresholdCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist threshold %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistThresholdStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *StylistThresholdCoordinator) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist threshold %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistThresholdStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *StylistThresholdCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewStylistThresholdCoordinator(store StylistThresholdStore, clockValue clock.Clock) *StylistThresholdCoordinator {
	return &StylistThresholdCoordinator{
		Store:     store,
		Validator: DefaultStylistThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// StylistThresholdBudgetFit counts how many amounts fit in a budget of 13958.0, in order.
func StylistThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13958.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeStylistThresholdCode puts a stylist threshold code in its canonical ST- form.
func NormalizeStylistThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ST-") {
		return clean
	}
	return fmt.Sprintf("ST-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeStylistThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
