package shiftgroup

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftClaimStatus where a shift claim is in its life cycle.
type ShiftClaimStatus string

const (
	ShiftClaimStatusRequested ShiftClaimStatus = "requested"
	ShiftClaimStatusGranted   ShiftClaimStatus = "granted"
	ShiftClaimStatusRevoked   ShiftClaimStatus = "revoked"
	ShiftClaimStatusExpired   ShiftClaimStatus = "expired"
)

// ShiftClaim is a shift claim as the shift team keeps it.
type ShiftClaim struct {
	Code      string
	Title     string
	PromoCode string
	StoreID   string
	Active    bool
	Amount    float64
	Status    ShiftClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftClaim) IsTerminal() bool {
	switch s.Status {
	case ShiftClaimStatusExpired:
		return true
	}
	return false
}

func (s *ShiftClaim) CanMoveTo(next ShiftClaimStatus) bool {
	switch s.Status {
	case ShiftClaimStatusRequested:
		return next == ShiftClaimStatusGranted || next == ShiftClaimStatusExpired
	case ShiftClaimStatusGranted:
		return next == ShiftClaimStatusRevoked
	case ShiftClaimStatusRevoked:
		return next == ShiftClaimStatusExpired
	}
	return false
}

func (s *ShiftClaim) MoveTo(next ShiftClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftClaim) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ShiftClaim) MeasuredValue() float64 {
	return s.Amount
}

func (s *ShiftClaim) Copy() *ShiftClaim {
	return &ShiftClaim{
		Code:      s.Code,
		Title:     s.Title,
		PromoCode: s.PromoCode,
		StoreID:   s.StoreID,
		Active:    s.Active,
		Amount:    s.Amount,
		Status:    s.Status,
	}
}

func (s *ShiftClaim) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShiftClaim starts a shift claim in status requested.
func NewShiftClaim(code string, title string) *ShiftClaim {
	return &ShiftClaim{
		Code:      code,
		Title:     title,
		PromoCode: "",
		StoreID:   "",
		Active:    false,
		Amount:    0.0,
		Status:    ShiftClaimStatusRequested,
	}
}

// ShiftClaimRule is a rule a shift claim must pass. Check returns its problems, or none.
type ShiftClaimRule interface {
	Check(item *ShiftClaim) []string
}

type ShiftClaimRequiredTitleRule struct {
	Message string
}

var _ ShiftClaimRule = (*ShiftClaimRequiredTitleRule)(nil)

func (s *ShiftClaimRequiredTitleRule) Check(item *ShiftClaim) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftClaimCodePrefixRule struct {
	Prefix string
}

var _ ShiftClaimRule = (*ShiftClaimCodePrefixRule)(nil)

func (s *ShiftClaimCodePrefixRule) Check(item *ShiftClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftClaimActiveGuardRule struct {
	Limit float64
}

var _ ShiftClaimRule = (*ShiftClaimActiveGuardRule)(nil)

func (s *ShiftClaimActiveGuardRule) Check(item *ShiftClaim) []string {
	if item.Active && item.Amount > s.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while active", item.Amount, s.Limit)}
	}
	return []string{}
}

// ShiftClaimValidator runs every rule of a shift claim.
type ShiftClaimValidator struct {
	Rules []ShiftClaimRule
}

func (s *ShiftClaimValidator) Validate(item *ShiftClaim) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftClaimValidator) RequireValid(item *ShiftClaim) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftClaimValidator) ValidateAll(items []*ShiftClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftClaimValidator() *ShiftClaimValidator {
	return &ShiftClaimValidator{
		Rules: []ShiftClaimRule{
			&ShiftClaimRequiredTitleRule{Message: "shift claim needs a value"},
			&ShiftClaimCodePrefixRule{Prefix: "X"},
			&ShiftClaimActiveGuardRule{Limit: 1.2},
		},
	}
}

// ShiftClaimStore keeps shift claims by code.
type ShiftClaimStore interface {
	Find(code string) (*ShiftClaim, bool)
	Save(item *ShiftClaim)
	Remove(code string) bool
	List() []*ShiftClaim
}

// MemoryShiftClaimStore keeps records in memory, in the order they were first saved.
type MemoryShiftClaimStore struct {
	Items map[string]*ShiftClaim
	Order []string
}

var _ ShiftClaimStore = (*MemoryShiftClaimStore)(nil)

func (m *MemoryShiftClaimStore) Find(code string) (*ShiftClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftClaimStore) Save(item *ShiftClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftClaimStore) Remove(code string) bool {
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

func (m *MemoryShiftClaimStore) List() []*ShiftClaim {
	out := []*ShiftClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftClaimStore() ShiftClaimStore {
	return &MemoryShiftClaimStore{Items: map[string]*ShiftClaim{}, Order: []string{}}
}

// CachedShiftClaimStore serves reads from a short-lived cache in front of another store.
type CachedShiftClaimStore struct {
	Inner  ShiftClaimStore
	Cache  *cache.TTLCache[*ShiftClaim]
	Hits   int
	Misses int
}

var _ ShiftClaimStore = (*CachedShiftClaimStore)(nil)

func (c *CachedShiftClaimStore) Find(code string) (*ShiftClaim, bool) {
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

func (c *CachedShiftClaimStore) Save(item *ShiftClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftClaimStore) List() []*ShiftClaim {
	return c.Inner.List()
}

func NewCachedShiftClaimStore(inner ShiftClaimStore, ttl int, clockValue clock.Clock) ShiftClaimStore {
	return &CachedShiftClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftClaimQuery selects shift claims. Empty fields match all.
type ShiftClaimQuery struct {
	Title     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *ShiftClaimQuery) Matches(item *ShiftClaim) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftClaimQuery) Apply(items []*ShiftClaim) []*ShiftClaim {
	matched := collections.Filter(items, func(candidate *ShiftClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftClaims(store ShiftClaimStore, query *ShiftClaimQuery) []*ShiftClaim {
	return query.Apply(store.List())
}

// ShiftClaimView how screens and exports show a shift claim.
type ShiftClaimView struct {
	Code        string
	Title       string
	PromoCode   string
	StoreID     string
	Active      string
	AmountText  string
	StatusLabel string
}

func ToShiftClaimView(item *ShiftClaim) *ShiftClaimView {
	return &ShiftClaimView{
		Code:        item.Code,
		Title:       item.Title,
		PromoCode:   item.PromoCode,
		StoreID:     item.StoreID,
		Active:      fmt.Sprintf("%v", item.Active),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShiftClaimViews(items []*ShiftClaim) []*ShiftClaimView {
	views := []*ShiftClaimView{}
	for _, item := range items {
		views = append(views, ToShiftClaimView(item))
	}
	return views
}

func SumShiftClaimView(view *ShiftClaimView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// ShiftClaimReport totals of shift claims by title.
type ShiftClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftClaimReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShiftClaimReport(title string, items []*ShiftClaim, clockValue clock.Clock) *ShiftClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ShiftClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftClaimService moves shift claims through their life cycle and keeps a journal of what it did.
type ShiftClaimService struct {
	Store     ShiftClaimStore
	Validator *ShiftClaimValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftClaimService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftClaimService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift claim %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftClaimStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *ShiftClaimService) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift claim %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftClaimStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *ShiftClaimService) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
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

func NewShiftClaimService(store ShiftClaimStore, clockValue clock.Clock) *ShiftClaimService {
	return &ShiftClaimService{
		Store:     store,
		Validator: DefaultShiftClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ShiftClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyShiftClaim names the band a shift claim score falls in.
func ClassifyShiftClaim(score float64) string {
	if score < 15.2 {
		return "ok"
	}
	if score < 26.9 {
		return "high"
	}
	if score < 56.5 {
		return "critical"
	}
	if score < 93.4 {
		return "medium"
	}
	return "elevated"
}

// NormalizeShiftClaimCode puts a shift claim code in its canonical SC- form.
func NormalizeShiftClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SC-") {
		return clean
	}
	return fmt.Sprintf("SC-%v", strings.ReplaceAll(clean, " ", "-"))
}
