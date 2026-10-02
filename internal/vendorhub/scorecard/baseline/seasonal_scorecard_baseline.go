// Package baseline holds the seasonal scorecard baseline records of vendorhub's scorecard work, and the
// rules, stores, and calculations around them.
package baseline

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalScorecardBaselineStatus where a seasonal scorecard baseline is in its life cycle.
type SeasonalScorecardBaselineStatus string

const (
	SeasonalScorecardBaselineStatusProposed  SeasonalScorecardBaselineStatus = "proposed"
	SeasonalScorecardBaselineStatusApproved  SeasonalScorecardBaselineStatus = "approved"
	SeasonalScorecardBaselineStatusRejected  SeasonalScorecardBaselineStatus = "rejected"
	SeasonalScorecardBaselineStatusWithdrawn SeasonalScorecardBaselineStatus = "withdrawn"
)

// SeasonalScorecardBaseline is the record of a seasonal scorecard baseline and its current status.
type SeasonalScorecardBaseline struct {
	Code    string
	Name    string
	OwnerID string
	SKU     string
	Maximum float64
	Status  SeasonalScorecardBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalScorecardBaseline) IsTerminal() bool {
	switch s.Status {
	case SeasonalScorecardBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (s *SeasonalScorecardBaseline) CanMoveTo(next SeasonalScorecardBaselineStatus) bool {
	switch s.Status {
	case SeasonalScorecardBaselineStatusProposed:
		switch next {
		case SeasonalScorecardBaselineStatusWithdrawn:
			return true
		}
		return false
	case SeasonalScorecardBaselineStatusApproved:
		return next == SeasonalScorecardBaselineStatusRejected || next == SeasonalScorecardBaselineStatusWithdrawn
	case SeasonalScorecardBaselineStatusRejected:
		switch next {
		case SeasonalScorecardBaselineStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalScorecardBaseline) MoveTo(next SeasonalScorecardBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal scorecard baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalScorecardBaseline) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *SeasonalScorecardBaseline) MeasuredValue() float64 {
	return s.Maximum
}

func (s *SeasonalScorecardBaseline) Copy() *SeasonalScorecardBaseline {
	return &SeasonalScorecardBaseline{
		Code:    s.Code,
		Name:    s.Name,
		OwnerID: s.OwnerID,
		SKU:     s.SKU,
		Maximum: s.Maximum,
		Status:  s.Status,
	}
}

func (s *SeasonalScorecardBaseline) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSeasonalScorecardBaseline starts a seasonal scorecard baseline in status proposed.
func NewSeasonalScorecardBaseline(code string, name string) *SeasonalScorecardBaseline {
	return &SeasonalScorecardBaseline{
		Code:    code,
		Name:    name,
		OwnerID: "",
		SKU:     "",
		Maximum: 0.0,
		Status:  SeasonalScorecardBaselineStatusProposed,
	}
}

// SeasonalScorecardBaselineRule is a rule a seasonal scorecard baseline must pass. Check returns its
// problems, or none.
type SeasonalScorecardBaselineRule interface {
	Check(item *SeasonalScorecardBaseline) []string
}

type SeasonalScorecardBaselineMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalScorecardBaselineRule = (*SeasonalScorecardBaselineMaximumRangeRule)(nil)

func (s *SeasonalScorecardBaselineMaximumRangeRule) Check(item *SeasonalScorecardBaseline) []string {
	value := item.Maximum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalScorecardBaselineRequiredOwnerIDRule struct {
	Message string
}

var _ SeasonalScorecardBaselineRule = (*SeasonalScorecardBaselineRequiredOwnerIDRule)(nil)

func (s *SeasonalScorecardBaselineRequiredOwnerIDRule) Check(item *SeasonalScorecardBaseline) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalScorecardBaselineOwnerIDLengthRule struct {
	MaxLength int
}

var _ SeasonalScorecardBaselineRule = (*SeasonalScorecardBaselineOwnerIDLengthRule)(nil)

func (s *SeasonalScorecardBaselineOwnerIDLengthRule) Check(item *SeasonalScorecardBaseline) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalScorecardBaselineRequiredNameRule struct {
	Message string
}

var _ SeasonalScorecardBaselineRule = (*SeasonalScorecardBaselineRequiredNameRule)(nil)

func (s *SeasonalScorecardBaselineRequiredNameRule) Check(item *SeasonalScorecardBaseline) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalScorecardBaselineRequiredCodeRule struct {
	Message string
}

var _ SeasonalScorecardBaselineRule = (*SeasonalScorecardBaselineRequiredCodeRule)(nil)

func (s *SeasonalScorecardBaselineRequiredCodeRule) Check(item *SeasonalScorecardBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalScorecardBaselineValidator runs every rule of a seasonal scorecard baseline.
type SeasonalScorecardBaselineValidator struct {
	Rules []SeasonalScorecardBaselineRule
}

func (s *SeasonalScorecardBaselineValidator) Validate(item *SeasonalScorecardBaseline) []string {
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

func (s *SeasonalScorecardBaselineValidator) RequireValid(item *SeasonalScorecardBaseline) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalScorecardBaselineValidator) ValidateAll(items []*SeasonalScorecardBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalScorecardBaselineValidator() *SeasonalScorecardBaselineValidator {
	return &SeasonalScorecardBaselineValidator{
		Rules: []SeasonalScorecardBaselineRule{
			&SeasonalScorecardBaselineMaximumRangeRule{Min: 3.8, Max: 2030.7},
			&SeasonalScorecardBaselineRequiredOwnerIDRule{Message: "seasonal scorecard baseline needs a value"},
			&SeasonalScorecardBaselineOwnerIDLengthRule{MaxLength: 86400},
			&SeasonalScorecardBaselineRequiredNameRule{Message: "seasonal scorecard baseline needs this field"},
			&SeasonalScorecardBaselineRequiredCodeRule{Message: "seasonal scorecard baseline needs this field"},
		},
	}
}

// SeasonalScorecardBaselineStore keeps seasonal scorecard baselines by code.
type SeasonalScorecardBaselineStore interface {
	Find(code string) (*SeasonalScorecardBaseline, bool)
	Save(item *SeasonalScorecardBaseline)
	Remove(code string) bool
	List() []*SeasonalScorecardBaseline
}

// MemorySeasonalScorecardBaselineStore keeps records in memory, in the order they were first saved.
type MemorySeasonalScorecardBaselineStore struct {
	Items map[string]*SeasonalScorecardBaseline
	Order []string
}

var _ SeasonalScorecardBaselineStore = (*MemorySeasonalScorecardBaselineStore)(nil)

func (m *MemorySeasonalScorecardBaselineStore) Find(code string) (*SeasonalScorecardBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalScorecardBaselineStore) Save(item *SeasonalScorecardBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalScorecardBaselineStore) Remove(code string) bool {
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

func (m *MemorySeasonalScorecardBaselineStore) List() []*SeasonalScorecardBaseline {
	out := []*SeasonalScorecardBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalScorecardBaselineStore() SeasonalScorecardBaselineStore {
	return &MemorySeasonalScorecardBaselineStore{
		Items: map[string]*SeasonalScorecardBaseline{},
		Order: []string{},
	}
}

// CachedSeasonalScorecardBaselineStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalScorecardBaselineStore struct {
	Inner  SeasonalScorecardBaselineStore
	Cache  *cache.TTLCache[*SeasonalScorecardBaseline]
	Hits   int
	Misses int
}

var _ SeasonalScorecardBaselineStore = (*CachedSeasonalScorecardBaselineStore)(nil)

func (c *CachedSeasonalScorecardBaselineStore) Find(code string) (*SeasonalScorecardBaseline, bool) {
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

func (c *CachedSeasonalScorecardBaselineStore) Save(item *SeasonalScorecardBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalScorecardBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalScorecardBaselineStore) List() []*SeasonalScorecardBaseline {
	return c.Inner.List()
}

func NewCachedSeasonalScorecardBaselineStore(inner SeasonalScorecardBaselineStore, ttl int, clockValue clock.Clock) SeasonalScorecardBaselineStore {
	return &CachedSeasonalScorecardBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalScorecardBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalScorecardBaselineQuery selects seasonal scorecard baselines. Empty fields match all.
type SeasonalScorecardBaselineQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (s *SeasonalScorecardBaselineQuery) Matches(item *SeasonalScorecardBaseline) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Maximum < s.MinMaximum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalScorecardBaselineQuery) Apply(items []*SeasonalScorecardBaseline) []*SeasonalScorecardBaseline {
	matched := collections.Filter(items, func(candidate *SeasonalScorecardBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalScorecardBaselines(store SeasonalScorecardBaselineStore, query *SeasonalScorecardBaselineQuery) []*SeasonalScorecardBaseline {
	return query.Apply(store.List())
}

// SeasonalScorecardBaselineView how screens and exports show a seasonal scorecard baseline.
type SeasonalScorecardBaselineView struct {
	CodeText    string
	Name        string
	OwnerID     string
	SKUText     string
	Maximum     string
	StatusLabel string
}

func ToSeasonalScorecardBaselineView(item *SeasonalScorecardBaseline) *SeasonalScorecardBaselineView {
	return &SeasonalScorecardBaselineView{
		CodeText:    item.Code,
		Name:        item.Name,
		OwnerID:     item.OwnerID,
		SKUText:     item.SKU,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalScorecardBaselineViews(items []*SeasonalScorecardBaseline) []*SeasonalScorecardBaselineView {
	views := []*SeasonalScorecardBaselineView{}
	for _, item := range items {
		views = append(views, ToSeasonalScorecardBaselineView(item))
	}
	return views
}

func SumSeasonalScorecardBaselineView(view *SeasonalScorecardBaselineView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMaximum, nil
}

// SeasonalScorecardBaselineCoordinator moves seasonal scorecard baselines through their life cycle and keeps
// a journal of what it did.
type SeasonalScorecardBaselineCoordinator struct {
	Store     SeasonalScorecardBaselineStore
	Validator *SeasonalScorecardBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SeasonalScorecardBaselineCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalScorecardBaselineCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal scorecard baseline %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalScorecardBaselineStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *SeasonalScorecardBaselineCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal scorecard baseline %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalScorecardBaselineStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *SeasonalScorecardBaselineCoordinator) Scan(cutoff int) int {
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

func NewSeasonalScorecardBaselineCoordinator(store SeasonalScorecardBaselineStore, clockValue clock.Clock) *SeasonalScorecardBaselineCoordinator {
	return &SeasonalScorecardBaselineCoordinator{
		Store:     store,
		Validator: DefaultSeasonalScorecardBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeSeasonalScorecardBaseline runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalScorecardBaseline() int {
	policy := retry.DefaultPolicy("seasonal-scorecard-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeSeasonalScorecardBaselineCode puts a seasonal scorecard baseline code in its canonical SSB- form.
func NormalizeSeasonalScorecardBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSB-") {
		return clean
	}
	return fmt.Sprintf("SSB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// SeasonalScorecardBaselineBudgetFit counts how many amounts fit in a budget of 22864.0, in order.
func SeasonalScorecardBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22864.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SeasonalScorecardBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
