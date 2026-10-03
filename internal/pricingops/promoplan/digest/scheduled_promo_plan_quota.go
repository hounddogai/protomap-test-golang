package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledPromoPlanQuotaStatus where a scheduled promo plan quota is in its life cycle.
type ScheduledPromoPlanQuotaStatus string

const (
	ScheduledPromoPlanQuotaStatusDraft     ScheduledPromoPlanQuotaStatus = "draft"
	ScheduledPromoPlanQuotaStatusPending   ScheduledPromoPlanQuotaStatus = "pending"
	ScheduledPromoPlanQuotaStatusActive    ScheduledPromoPlanQuotaStatus = "active"
	ScheduledPromoPlanQuotaStatusSuspended ScheduledPromoPlanQuotaStatus = "suspended"
	ScheduledPromoPlanQuotaStatusClosed    ScheduledPromoPlanQuotaStatus = "closed"
)

// ScheduledPromoPlanQuota is a scheduled promo plan quota as the promo plan team keeps it.
type ScheduledPromoPlanQuota struct {
	Code         string
	Title        string
	Country      string
	Limit        int
	Budget       float64
	ReorderPoint int
	Ratio        float64
	Status       ScheduledPromoPlanQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledPromoPlanQuota) IsTerminal() bool {
	switch s.Status {
	case ScheduledPromoPlanQuotaStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledPromoPlanQuota) CanMoveTo(next ScheduledPromoPlanQuotaStatus) bool {
	switch s.Status {
	case ScheduledPromoPlanQuotaStatusDraft:
		return next == ScheduledPromoPlanQuotaStatusPending
	case ScheduledPromoPlanQuotaStatusPending:
		return next == ScheduledPromoPlanQuotaStatusActive || next == ScheduledPromoPlanQuotaStatusSuspended
	case ScheduledPromoPlanQuotaStatusActive:
		return next == ScheduledPromoPlanQuotaStatusSuspended
	case ScheduledPromoPlanQuotaStatusSuspended:
		return next == ScheduledPromoPlanQuotaStatusClosed
	}
	return false
}

func (s *ScheduledPromoPlanQuota) MoveTo(next ScheduledPromoPlanQuotaStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled promo plan quota %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledPromoPlanQuota) Label() string {
	return fmt.Sprintf("%v %v", "scheduled promo plan quota", s.Code)
}

func (s *ScheduledPromoPlanQuota) AdjustedTotal() float64 {
	return math.Round(float64(s.ReorderPoint)*s.Ratio*100) / 100
}

func (s *ScheduledPromoPlanQuota) Copy() *ScheduledPromoPlanQuota {
	return &ScheduledPromoPlanQuota{
		Code:         s.Code,
		Title:        s.Title,
		Country:      s.Country,
		Limit:        s.Limit,
		Budget:       s.Budget,
		ReorderPoint: s.ReorderPoint,
		Ratio:        s.Ratio,
		Status:       s.Status,
	}
}

func (s *ScheduledPromoPlanQuota) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewScheduledPromoPlanQuota starts a scheduled promo plan quota in status draft.
func NewScheduledPromoPlanQuota(code string, title string) *ScheduledPromoPlanQuota {
	return &ScheduledPromoPlanQuota{
		Code:         code,
		Title:        title,
		Country:      "",
		Limit:        0,
		Budget:       0.0,
		ReorderPoint: 0,
		Ratio:        0.0,
		Status:       ScheduledPromoPlanQuotaStatusDraft,
	}
}

// ScheduledPromoPlanQuotaRule is a rule a scheduled promo plan quota must pass. Check returns its problems,
// or none.
type ScheduledPromoPlanQuotaRule interface {
	Check(item *ScheduledPromoPlanQuota) []string
}

type ScheduledPromoPlanQuotaTitleLengthRule struct {
	MaxLength int
}

var _ ScheduledPromoPlanQuotaRule = (*ScheduledPromoPlanQuotaTitleLengthRule)(nil)

func (s *ScheduledPromoPlanQuotaTitleLengthRule) Check(item *ScheduledPromoPlanQuota) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledPromoPlanQuotaRequiredCountryRule struct {
	Message string
}

var _ ScheduledPromoPlanQuotaRule = (*ScheduledPromoPlanQuotaRequiredCountryRule)(nil)

func (s *ScheduledPromoPlanQuotaRequiredCountryRule) Check(item *ScheduledPromoPlanQuota) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPromoPlanQuotaCountryLengthRule struct {
	MaxLength int
}

var _ ScheduledPromoPlanQuotaRule = (*ScheduledPromoPlanQuotaCountryLengthRule)(nil)

func (s *ScheduledPromoPlanQuotaCountryLengthRule) Check(item *ScheduledPromoPlanQuota) []string {
	size := len(item.Country)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledPromoPlanQuotaValidator runs every rule of a scheduled promo plan quota.
type ScheduledPromoPlanQuotaValidator struct {
	Rules []ScheduledPromoPlanQuotaRule
}

func (s *ScheduledPromoPlanQuotaValidator) Validate(item *ScheduledPromoPlanQuota) []string {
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

func (s *ScheduledPromoPlanQuotaValidator) RequireValid(item *ScheduledPromoPlanQuota) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledPromoPlanQuotaValidator) ValidateAll(items []*ScheduledPromoPlanQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledPromoPlanQuotaValidator() *ScheduledPromoPlanQuotaValidator {
	return &ScheduledPromoPlanQuotaValidator{
		Rules: []ScheduledPromoPlanQuotaRule{
			&ScheduledPromoPlanQuotaTitleLengthRule{MaxLength: 16},
			&ScheduledPromoPlanQuotaRequiredCountryRule{Message: "scheduled promo plan quota needs an entry"},
			&ScheduledPromoPlanQuotaCountryLengthRule{MaxLength: 32},
		},
	}
}

// ScheduledPromoPlanQuotaStore keeps scheduled promo plan quotas by code.
type ScheduledPromoPlanQuotaStore interface {
	Find(code string) (*ScheduledPromoPlanQuota, bool)
	Save(item *ScheduledPromoPlanQuota)
	Remove(code string) bool
	List() []*ScheduledPromoPlanQuota
}

// MemoryScheduledPromoPlanQuotaStore keeps records in memory, in the order they were first saved.
type MemoryScheduledPromoPlanQuotaStore struct {
	Items map[string]*ScheduledPromoPlanQuota
	Order []string
}

var _ ScheduledPromoPlanQuotaStore = (*MemoryScheduledPromoPlanQuotaStore)(nil)

func (m *MemoryScheduledPromoPlanQuotaStore) Find(code string) (*ScheduledPromoPlanQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledPromoPlanQuotaStore) Save(item *ScheduledPromoPlanQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledPromoPlanQuotaStore) Remove(code string) bool {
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

func (m *MemoryScheduledPromoPlanQuotaStore) List() []*ScheduledPromoPlanQuota {
	out := []*ScheduledPromoPlanQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledPromoPlanQuotaStore() ScheduledPromoPlanQuotaStore {
	return &MemoryScheduledPromoPlanQuotaStore{Items: map[string]*ScheduledPromoPlanQuota{}, Order: []string{}}
}

// CachedScheduledPromoPlanQuotaStore serves reads from a short-lived cache in front of another store.
type CachedScheduledPromoPlanQuotaStore struct {
	Inner  ScheduledPromoPlanQuotaStore
	Cache  *cache.TTLCache[*ScheduledPromoPlanQuota]
	Hits   int
	Misses int
}

var _ ScheduledPromoPlanQuotaStore = (*CachedScheduledPromoPlanQuotaStore)(nil)

func (c *CachedScheduledPromoPlanQuotaStore) Find(code string) (*ScheduledPromoPlanQuota, bool) {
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

func (c *CachedScheduledPromoPlanQuotaStore) Save(item *ScheduledPromoPlanQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledPromoPlanQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledPromoPlanQuotaStore) List() []*ScheduledPromoPlanQuota {
	return c.Inner.List()
}

func NewCachedScheduledPromoPlanQuotaStore(inner ScheduledPromoPlanQuotaStore, ttl int, clockValue clock.Clock) ScheduledPromoPlanQuotaStore {
	return &CachedScheduledPromoPlanQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledPromoPlanQuota](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledPromoPlanQuotaQuery selects scheduled promo plan quotas. Empty fields match all.
type ScheduledPromoPlanQuotaQuery struct {
	Country   string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledPromoPlanQuotaQuery) Matches(item *ScheduledPromoPlanQuota) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledPromoPlanQuotaQuery) Apply(items []*ScheduledPromoPlanQuota) []*ScheduledPromoPlanQuota {
	matched := collections.Filter(items, func(candidate *ScheduledPromoPlanQuota) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledPromoPlanQuotas(store ScheduledPromoPlanQuotaStore, query *ScheduledPromoPlanQuotaQuery) []*ScheduledPromoPlanQuota {
	return query.Apply(store.List())
}

// ScheduledPromoPlanQuotaView how screens and exports show a scheduled promo plan quota.
type ScheduledPromoPlanQuotaView struct {
	Code             string
	TitleText        string
	CountryText      string
	Limit            string
	Budget           string
	ReorderPointText string
	Ratio            string
	StatusLabel      string
}

func ToScheduledPromoPlanQuotaView(item *ScheduledPromoPlanQuota) *ScheduledPromoPlanQuotaView {
	return &ScheduledPromoPlanQuotaView{
		Code:             item.Code,
		TitleText:        text.Truncate(item.Title, 120),
		CountryText:      item.Country,
		Limit:            strconv.Itoa(item.Limit),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledPromoPlanQuotaViews(items []*ScheduledPromoPlanQuota) []*ScheduledPromoPlanQuotaView {
	views := []*ScheduledPromoPlanQuotaView{}
	for _, item := range items {
		views = append(views, ToScheduledPromoPlanQuotaView(item))
	}
	return views
}

func SumScheduledPromoPlanQuotaView(view *ScheduledPromoPlanQuotaView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedLimit) + parsedBudget + float64(parsedReorderPoint), nil
}

// ScheduledPromoPlanQuotaReport totals of scheduled promo plan quotas by country.
type ScheduledPromoPlanQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledPromoPlanQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledPromoPlanQuotaReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildScheduledPromoPlanQuotaReport(title string, items []*ScheduledPromoPlanQuota, clockValue clock.Clock) *ScheduledPromoPlanQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &ScheduledPromoPlanQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledPromoPlanQuotaDesk moves scheduled promo plan quotas through their life cycle and keeps a journal
// of what it did.
type ScheduledPromoPlanQuotaDesk struct {
	Store     ScheduledPromoPlanQuotaStore
	Validator *ScheduledPromoPlanQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledPromoPlanQuotaDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledPromoPlanQuotaDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled promo plan quota %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledPromoPlanQuotaStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ScheduledPromoPlanQuotaDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled promo plan quota %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledPromoPlanQuotaStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ScheduledPromoPlanQuotaDesk) Sweep(cutoff int) int {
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

func NewScheduledPromoPlanQuotaDesk(store ScheduledPromoPlanQuotaStore, clockValue clock.Clock) *ScheduledPromoPlanQuotaDesk {
	return &ScheduledPromoPlanQuotaDesk{
		Store:     store,
		Validator: DefaultScheduledPromoPlanQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ScheduledPromoPlanQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeScheduledPromoPlanQuota runs the default retry policy against a probe that succeeds late.
func ProbeScheduledPromoPlanQuota() int {
	policy := retry.DefaultPolicy("scheduled-promo-plan-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
