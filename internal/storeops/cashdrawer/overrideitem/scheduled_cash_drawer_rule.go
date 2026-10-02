package overrideitem

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledCashDrawerRuleStatus where a scheduled cash drawer rule is in its life cycle.
type ScheduledCashDrawerRuleStatus string

const (
	ScheduledCashDrawerRuleStatusProposed  ScheduledCashDrawerRuleStatus = "proposed"
	ScheduledCashDrawerRuleStatusApproved  ScheduledCashDrawerRuleStatus = "approved"
	ScheduledCashDrawerRuleStatusRejected  ScheduledCashDrawerRuleStatus = "rejected"
	ScheduledCashDrawerRuleStatusWithdrawn ScheduledCashDrawerRuleStatus = "withdrawn"
)

// ScheduledCashDrawerRule is one scheduled cash drawer rule, with what the planners need to act on it.
type ScheduledCashDrawerRule struct {
	Code         string
	Label        string
	Margin       float64
	FloorValue   float64
	CreatedAt    int
	DiscountRate float64
	Sequence     int
	OwnerID      string
	UpdatedAt    int
	ExternalRef  string
	Status       ScheduledCashDrawerRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCashDrawerRule) IsTerminal() bool {
	switch s.Status {
	case ScheduledCashDrawerRuleStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScheduledCashDrawerRule) CanMoveTo(next ScheduledCashDrawerRuleStatus) bool {
	switch s.Status {
	case ScheduledCashDrawerRuleStatusProposed:
		switch next {
		case ScheduledCashDrawerRuleStatusApproved:
			return true
		}
		return false
	case ScheduledCashDrawerRuleStatusApproved:
		return next == ScheduledCashDrawerRuleStatusRejected || next == ScheduledCashDrawerRuleStatusWithdrawn
	case ScheduledCashDrawerRuleStatusRejected:
		return next == ScheduledCashDrawerRuleStatusWithdrawn
	}
	return false
}

func (s *ScheduledCashDrawerRule) MoveTo(next ScheduledCashDrawerRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled cash drawer rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledCashDrawerRule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *ScheduledCashDrawerRule) AdjustedValue() float64 {
	return math.Round((float64(s.UpdatedAt)+s.Margin)*100) / 100
}

func (s *ScheduledCashDrawerRule) Copy() *ScheduledCashDrawerRule {
	return &ScheduledCashDrawerRule{
		Code:         s.Code,
		Label:        s.Label,
		Margin:       s.Margin,
		FloorValue:   s.FloorValue,
		CreatedAt:    s.CreatedAt,
		DiscountRate: s.DiscountRate,
		Sequence:     s.Sequence,
		OwnerID:      s.OwnerID,
		UpdatedAt:    s.UpdatedAt,
		ExternalRef:  s.ExternalRef,
		Status:       s.Status,
	}
}

func (s *ScheduledCashDrawerRule) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledCashDrawerRule starts a scheduled cash drawer rule in status proposed.
func NewScheduledCashDrawerRule(code string, label string) *ScheduledCashDrawerRule {
	return &ScheduledCashDrawerRule{
		Code:         code,
		Label:        label,
		Margin:       0.0,
		FloorValue:   0.0,
		CreatedAt:    0,
		DiscountRate: 0.0,
		Sequence:     0,
		OwnerID:      "",
		UpdatedAt:    0,
		ExternalRef:  "",
		Status:       ScheduledCashDrawerRuleStatusProposed,
	}
}

// ScheduledCashDrawerRuleRule is a rule a scheduled cash drawer rule must pass. Check returns its problems,
// or none.
type ScheduledCashDrawerRuleRule interface {
	Check(item *ScheduledCashDrawerRule) []string
}

type ScheduledCashDrawerRuleRequiredOwnerIDRule struct {
	Message string
}

var _ ScheduledCashDrawerRuleRule = (*ScheduledCashDrawerRuleRequiredOwnerIDRule)(nil)

func (s *ScheduledCashDrawerRuleRequiredOwnerIDRule) Check(item *ScheduledCashDrawerRule) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCashDrawerRuleOwnerIDLengthRule struct {
	MaxLength int
}

var _ ScheduledCashDrawerRuleRule = (*ScheduledCashDrawerRuleOwnerIDLengthRule)(nil)

func (s *ScheduledCashDrawerRuleOwnerIDLengthRule) Check(item *ScheduledCashDrawerRule) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCashDrawerRuleRequiredLabelRule struct {
	Message string
}

var _ ScheduledCashDrawerRuleRule = (*ScheduledCashDrawerRuleRequiredLabelRule)(nil)

func (s *ScheduledCashDrawerRuleRequiredLabelRule) Check(item *ScheduledCashDrawerRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCashDrawerRuleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledCashDrawerRuleRule = (*ScheduledCashDrawerRuleMarginRangeRule)(nil)

func (s *ScheduledCashDrawerRuleMarginRangeRule) Check(item *ScheduledCashDrawerRule) []string {
	value := item.Margin
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledCashDrawerRuleCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ScheduledCashDrawerRuleRule = (*ScheduledCashDrawerRuleCreatedAtRangeRule)(nil)

func (s *ScheduledCashDrawerRuleCreatedAtRangeRule) Check(item *ScheduledCashDrawerRule) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledCashDrawerRuleRequiredExternalRefRule struct {
	Message string
}

var _ ScheduledCashDrawerRuleRule = (*ScheduledCashDrawerRuleRequiredExternalRefRule)(nil)

func (s *ScheduledCashDrawerRuleRequiredExternalRefRule) Check(item *ScheduledCashDrawerRule) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledCashDrawerRuleValidator runs every rule of a scheduled cash drawer rule.
type ScheduledCashDrawerRuleValidator struct {
	Rules []ScheduledCashDrawerRuleRule
}

func (s *ScheduledCashDrawerRuleValidator) Validate(item *ScheduledCashDrawerRule) []string {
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

func (s *ScheduledCashDrawerRuleValidator) RequireValid(item *ScheduledCashDrawerRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledCashDrawerRuleValidator) ValidateAll(items []*ScheduledCashDrawerRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledCashDrawerRuleValidator() *ScheduledCashDrawerRuleValidator {
	return &ScheduledCashDrawerRuleValidator{
		Rules: []ScheduledCashDrawerRuleRule{
			&ScheduledCashDrawerRuleRequiredOwnerIDRule{Message: "scheduled cash drawer rule needs a value"},
			&ScheduledCashDrawerRuleOwnerIDLengthRule{MaxLength: 255},
			&ScheduledCashDrawerRuleRequiredLabelRule{Message: "scheduled cash drawer rule needs an entry"},
			&ScheduledCashDrawerRuleMarginRangeRule{Min: 0.4, Max: 3333.8},
			&ScheduledCashDrawerRuleCreatedAtRangeRule{Min: 64, Max: 3600},
			&ScheduledCashDrawerRuleRequiredExternalRefRule{
				Message: "scheduled cash drawer rule needs this field",
			},
		},
	}
}

// ScheduledCashDrawerRuleStore keeps scheduled cash drawer rules by code.
type ScheduledCashDrawerRuleStore interface {
	Find(code string) (*ScheduledCashDrawerRule, bool)
	Save(item *ScheduledCashDrawerRule)
	Remove(code string) bool
	List() []*ScheduledCashDrawerRule
}

// MemoryScheduledCashDrawerRuleStore keeps records in memory, in the order they were first saved.
type MemoryScheduledCashDrawerRuleStore struct {
	Items map[string]*ScheduledCashDrawerRule
	Order []string
}

var _ ScheduledCashDrawerRuleStore = (*MemoryScheduledCashDrawerRuleStore)(nil)

func (m *MemoryScheduledCashDrawerRuleStore) Find(code string) (*ScheduledCashDrawerRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledCashDrawerRuleStore) Save(item *ScheduledCashDrawerRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledCashDrawerRuleStore) Remove(code string) bool {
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

func (m *MemoryScheduledCashDrawerRuleStore) List() []*ScheduledCashDrawerRule {
	out := []*ScheduledCashDrawerRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledCashDrawerRuleStore() ScheduledCashDrawerRuleStore {
	return &MemoryScheduledCashDrawerRuleStore{Items: map[string]*ScheduledCashDrawerRule{}, Order: []string{}}
}

// CachedScheduledCashDrawerRuleStore serves reads from a short-lived cache in front of another store.
type CachedScheduledCashDrawerRuleStore struct {
	Inner  ScheduledCashDrawerRuleStore
	Cache  *cache.TTLCache[*ScheduledCashDrawerRule]
	Hits   int
	Misses int
}

var _ ScheduledCashDrawerRuleStore = (*CachedScheduledCashDrawerRuleStore)(nil)

func (c *CachedScheduledCashDrawerRuleStore) Find(code string) (*ScheduledCashDrawerRule, bool) {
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

func (c *CachedScheduledCashDrawerRuleStore) Save(item *ScheduledCashDrawerRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledCashDrawerRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledCashDrawerRuleStore) List() []*ScheduledCashDrawerRule {
	return c.Inner.List()
}

func NewCachedScheduledCashDrawerRuleStore(inner ScheduledCashDrawerRuleStore, ttl int, clockValue clock.Clock) ScheduledCashDrawerRuleStore {
	return &CachedScheduledCashDrawerRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledCashDrawerRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledCashDrawerRuleQuery selects scheduled cash drawer rules. Empty fields match all.
type ScheduledCashDrawerRuleQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledCashDrawerRuleQuery) Matches(item *ScheduledCashDrawerRule) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Margin < s.MinMargin {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledCashDrawerRuleQuery) Apply(items []*ScheduledCashDrawerRule) []*ScheduledCashDrawerRule {
	matched := collections.Filter(items, func(candidate *ScheduledCashDrawerRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledCashDrawerRules(store ScheduledCashDrawerRuleStore, query *ScheduledCashDrawerRuleQuery) []*ScheduledCashDrawerRule {
	return query.Apply(store.List())
}

// ScheduledCashDrawerRuleView how screens and exports show a scheduled cash drawer rule.
type ScheduledCashDrawerRuleView struct {
	Code             string
	LabelText        string
	Margin           string
	FloorValueText   string
	CreatedAtText    string
	DiscountRateText string
	SequenceText     string
	OwnerID          string
	UpdatedAtText    string
	ExternalRef      string
	StatusLabel      string
}

func ToScheduledCashDrawerRuleView(item *ScheduledCashDrawerRule) *ScheduledCashDrawerRuleView {
	return &ScheduledCashDrawerRuleView{
		Code:             item.Code,
		LabelText:        text.Truncate(item.Label, 64),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		SequenceText:     strconv.Itoa(item.Sequence),
		OwnerID:          item.OwnerID,
		UpdatedAtText:    strconv.Itoa(item.UpdatedAt),
		ExternalRef:      text.Truncate(item.ExternalRef, 40),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledCashDrawerRuleViews(items []*ScheduledCashDrawerRule) []*ScheduledCashDrawerRuleView {
	views := []*ScheduledCashDrawerRuleView{}
	for _, item := range items {
		views = append(views, ToScheduledCashDrawerRuleView(item))
	}
	return views
}

func SumScheduledCashDrawerRuleView(view *ScheduledCashDrawerRuleView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedMargin + parsedFloorValue + float64(parsedCreatedAt), nil
}

// ScheduledCashDrawerRuleReport totals of scheduled cash drawer rules by label.
type ScheduledCashDrawerRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledCashDrawerRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledCashDrawerRuleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildScheduledCashDrawerRuleReport(title string, items []*ScheduledCashDrawerRule, clockValue clock.Clock) *ScheduledCashDrawerRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ScheduledCashDrawerRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledCashDrawerRuleService moves scheduled cash drawer rules through their life cycle and keeps a
// journal of what it did.
type ScheduledCashDrawerRuleService struct {
	Store     ScheduledCashDrawerRuleStore
	Validator *ScheduledCashDrawerRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledCashDrawerRuleService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledCashDrawerRuleService) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled cash drawer rule %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledCashDrawerRuleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *ScheduledCashDrawerRuleService) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled cash drawer rule %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledCashDrawerRuleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *ScheduledCashDrawerRuleService) ReviewStale(cutoff int) int {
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

func NewScheduledCashDrawerRuleService(store ScheduledCashDrawerRuleStore, clockValue clock.Clock) *ScheduledCashDrawerRuleService {
	return &ScheduledCashDrawerRuleService{
		Store:     store,
		Validator: DefaultScheduledCashDrawerRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ScheduledCashDrawerRuleBudgetFit counts how many amounts fit in a budget of 98070.0, in order.
func ScheduledCashDrawerRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98070.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeScheduledCashDrawerRuleCode puts a scheduled cash drawer rule code in its canonical SCDR- form.
func NormalizeScheduledCashDrawerRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCDR-") {
		return clean
	}
	return fmt.Sprintf("SCDR-%v", strings.ReplaceAll(clean, " ", "-"))
}
