package variancebaseline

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

// SeasonalVarianceAdjustmentStatus where a seasonal variance adjustment is in its life cycle.
type SeasonalVarianceAdjustmentStatus string

const (
	SeasonalVarianceAdjustmentStatusCreated   SeasonalVarianceAdjustmentStatus = "created"
	SeasonalVarianceAdjustmentStatusValidated SeasonalVarianceAdjustmentStatus = "validated"
	SeasonalVarianceAdjustmentStatusPublished SeasonalVarianceAdjustmentStatus = "published"
	SeasonalVarianceAdjustmentStatusRetired   SeasonalVarianceAdjustmentStatus = "retired"
)

// SeasonalVarianceAdjustment is one seasonal variance adjustment, with what the planners need to act on it.
type SeasonalVarianceAdjustment struct {
	Code         string
	Name         string
	Reviewer     string
	Country      string
	Brand        string
	Summary      string
	Source       string
	Minimum      float64
	Margin       float64
	LeadTimeDays int
	Archived     bool
	Status       SeasonalVarianceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalVarianceAdjustment) IsTerminal() bool {
	switch s.Status {
	case SeasonalVarianceAdjustmentStatusRetired:
		return true
	}
	return false
}

func (s *SeasonalVarianceAdjustment) CanMoveTo(next SeasonalVarianceAdjustmentStatus) bool {
	switch s.Status {
	case SeasonalVarianceAdjustmentStatusCreated:
		return next == SeasonalVarianceAdjustmentStatusPublished
	case SeasonalVarianceAdjustmentStatusValidated:
		return next == SeasonalVarianceAdjustmentStatusPublished
	case SeasonalVarianceAdjustmentStatusPublished:
		switch next {
		case SeasonalVarianceAdjustmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalVarianceAdjustment) MoveTo(next SeasonalVarianceAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal variance adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalVarianceAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "seasonal variance adjustment", s.Code)
}

func (s *SeasonalVarianceAdjustment) NetValue() float64 {
	return math.Round((s.Minimum+float64(s.LeadTimeDays))*100) / 100
}

func (s *SeasonalVarianceAdjustment) Copy() *SeasonalVarianceAdjustment {
	return &SeasonalVarianceAdjustment{
		Code:         s.Code,
		Name:         s.Name,
		Reviewer:     s.Reviewer,
		Country:      s.Country,
		Brand:        s.Brand,
		Summary:      s.Summary,
		Source:       s.Source,
		Minimum:      s.Minimum,
		Margin:       s.Margin,
		LeadTimeDays: s.LeadTimeDays,
		Archived:     s.Archived,
		Status:       s.Status,
	}
}

func (s *SeasonalVarianceAdjustment) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSeasonalVarianceAdjustment starts a seasonal variance adjustment in status created.
func NewSeasonalVarianceAdjustment(code string, name string) *SeasonalVarianceAdjustment {
	return &SeasonalVarianceAdjustment{
		Code:         code,
		Name:         name,
		Reviewer:     "",
		Country:      "",
		Brand:        "",
		Summary:      "",
		Source:       "",
		Minimum:      0.0,
		Margin:       0.0,
		LeadTimeDays: 0,
		Archived:     false,
		Status:       SeasonalVarianceAdjustmentStatusCreated,
	}
}

// SeasonalVarianceAdjustmentRule is a rule a seasonal variance adjustment must pass. Check returns its
// problems, or none.
type SeasonalVarianceAdjustmentRule interface {
	Check(item *SeasonalVarianceAdjustment) []string
}

type SeasonalVarianceAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ SeasonalVarianceAdjustmentRule = (*SeasonalVarianceAdjustmentNameLengthRule)(nil)

func (s *SeasonalVarianceAdjustmentNameLengthRule) Check(item *SeasonalVarianceAdjustment) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalVarianceAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ SeasonalVarianceAdjustmentRule = (*SeasonalVarianceAdjustmentCodePrefixRule)(nil)

func (s *SeasonalVarianceAdjustmentCodePrefixRule) Check(item *SeasonalVarianceAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalVarianceAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalVarianceAdjustmentRule = (*SeasonalVarianceAdjustmentCodeLengthRule)(nil)

func (s *SeasonalVarianceAdjustmentCodeLengthRule) Check(item *SeasonalVarianceAdjustment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalVarianceAdjustmentRequiredCountryRule struct {
	Message string
}

var _ SeasonalVarianceAdjustmentRule = (*SeasonalVarianceAdjustmentRequiredCountryRule)(nil)

func (s *SeasonalVarianceAdjustmentRequiredCountryRule) Check(item *SeasonalVarianceAdjustment) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalVarianceAdjustmentRequiredNameRule struct {
	Message string
}

var _ SeasonalVarianceAdjustmentRule = (*SeasonalVarianceAdjustmentRequiredNameRule)(nil)

func (s *SeasonalVarianceAdjustmentRequiredNameRule) Check(item *SeasonalVarianceAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalVarianceAdjustmentValidator runs every rule of a seasonal variance adjustment.
type SeasonalVarianceAdjustmentValidator struct {
	Rules []SeasonalVarianceAdjustmentRule
}

func (s *SeasonalVarianceAdjustmentValidator) Validate(item *SeasonalVarianceAdjustment) []string {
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

func (s *SeasonalVarianceAdjustmentValidator) RequireValid(item *SeasonalVarianceAdjustment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalVarianceAdjustmentValidator) ValidateAll(items []*SeasonalVarianceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalVarianceAdjustmentValidator() *SeasonalVarianceAdjustmentValidator {
	return &SeasonalVarianceAdjustmentValidator{
		Rules: []SeasonalVarianceAdjustmentRule{
			&SeasonalVarianceAdjustmentNameLengthRule{MaxLength: 120},
			&SeasonalVarianceAdjustmentCodePrefixRule{Prefix: "OPS"},
			&SeasonalVarianceAdjustmentCodeLengthRule{MaxLength: 3600},
			&SeasonalVarianceAdjustmentRequiredCountryRule{
				Message: "seasonal variance adjustment needs this field",
			},
			&SeasonalVarianceAdjustmentRequiredNameRule{Message: "seasonal variance adjustment needs an entry"},
		},
	}
}

// SeasonalVarianceAdjustmentStore keeps seasonal variance adjustments by code.
type SeasonalVarianceAdjustmentStore interface {
	Find(code string) (*SeasonalVarianceAdjustment, bool)
	Save(item *SeasonalVarianceAdjustment)
	Remove(code string) bool
	List() []*SeasonalVarianceAdjustment
}

// MemorySeasonalVarianceAdjustmentStore keeps records in memory, in the order they were first saved.
type MemorySeasonalVarianceAdjustmentStore struct {
	Items map[string]*SeasonalVarianceAdjustment
	Order []string
}

var _ SeasonalVarianceAdjustmentStore = (*MemorySeasonalVarianceAdjustmentStore)(nil)

func (m *MemorySeasonalVarianceAdjustmentStore) Find(code string) (*SeasonalVarianceAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalVarianceAdjustmentStore) Save(item *SeasonalVarianceAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalVarianceAdjustmentStore) Remove(code string) bool {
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

func (m *MemorySeasonalVarianceAdjustmentStore) List() []*SeasonalVarianceAdjustment {
	out := []*SeasonalVarianceAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalVarianceAdjustmentStore() SeasonalVarianceAdjustmentStore {
	return &MemorySeasonalVarianceAdjustmentStore{
		Items: map[string]*SeasonalVarianceAdjustment{},
		Order: []string{},
	}
}

// CachedSeasonalVarianceAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalVarianceAdjustmentStore struct {
	Inner  SeasonalVarianceAdjustmentStore
	Cache  *cache.TTLCache[*SeasonalVarianceAdjustment]
	Hits   int
	Misses int
}

var _ SeasonalVarianceAdjustmentStore = (*CachedSeasonalVarianceAdjustmentStore)(nil)

func (c *CachedSeasonalVarianceAdjustmentStore) Find(code string) (*SeasonalVarianceAdjustment, bool) {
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

func (c *CachedSeasonalVarianceAdjustmentStore) Save(item *SeasonalVarianceAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalVarianceAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalVarianceAdjustmentStore) List() []*SeasonalVarianceAdjustment {
	return c.Inner.List()
}

func NewCachedSeasonalVarianceAdjustmentStore(inner SeasonalVarianceAdjustmentStore, ttl int, clockValue clock.Clock) SeasonalVarianceAdjustmentStore {
	return &CachedSeasonalVarianceAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalVarianceAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalVarianceAdjustmentQuery selects seasonal variance adjustments. Empty fields match all.
type SeasonalVarianceAdjustmentQuery struct {
	Country    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *SeasonalVarianceAdjustmentQuery) Matches(item *SeasonalVarianceAdjustment) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalVarianceAdjustmentQuery) Apply(items []*SeasonalVarianceAdjustment) []*SeasonalVarianceAdjustment {
	matched := collections.Filter(items, func(candidate *SeasonalVarianceAdjustment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalVarianceAdjustments(store SeasonalVarianceAdjustmentStore, query *SeasonalVarianceAdjustmentQuery) []*SeasonalVarianceAdjustment {
	return query.Apply(store.List())
}

// SeasonalVarianceAdjustmentView how screens and exports show a seasonal variance adjustment.
type SeasonalVarianceAdjustmentView struct {
	CodeText     string
	Name         string
	ReviewerText string
	Country      string
	Brand        string
	Summary      string
	Source       string
	Minimum      string
	MarginText   string
	LeadTimeDays string
	ArchivedText string
	StatusLabel  string
}

func ToSeasonalVarianceAdjustmentView(item *SeasonalVarianceAdjustment) *SeasonalVarianceAdjustmentView {
	return &SeasonalVarianceAdjustmentView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 40),
		ReviewerText: text.Truncate(item.Reviewer, 80),
		Country:      item.Country,
		Brand:        item.Brand,
		Summary:      item.Summary,
		Source:       item.Source,
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalVarianceAdjustmentViews(items []*SeasonalVarianceAdjustment) []*SeasonalVarianceAdjustmentView {
	views := []*SeasonalVarianceAdjustmentView{}
	for _, item := range items {
		views = append(views, ToSeasonalVarianceAdjustmentView(item))
	}
	return views
}

func SumSeasonalVarianceAdjustmentView(view *SeasonalVarianceAdjustmentView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedMinimum + parsedMargin + float64(parsedLeadTimeDays), nil
}

// SeasonalVarianceAdjustmentReport totals of seasonal variance adjustments by country.
type SeasonalVarianceAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalVarianceAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalVarianceAdjustmentReport) Render() string {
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

func BuildSeasonalVarianceAdjustmentReport(title string, items []*SeasonalVarianceAdjustment, clockValue clock.Clock) *SeasonalVarianceAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *SeasonalVarianceAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalVarianceAdjustment) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalVarianceAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalVarianceAdjustmentDesk moves seasonal variance adjustments through their life cycle and keeps a
// journal of what it did.
type SeasonalVarianceAdjustmentDesk struct {
	Store     SeasonalVarianceAdjustmentStore
	Validator *SeasonalVarianceAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SeasonalVarianceAdjustmentDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalVarianceAdjustmentDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal variance adjustment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalVarianceAdjustmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *SeasonalVarianceAdjustmentDesk) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal variance adjustment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalVarianceAdjustmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *SeasonalVarianceAdjustmentDesk) Scan(cutoff int) int {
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

func NewSeasonalVarianceAdjustmentDesk(store SeasonalVarianceAdjustmentStore, clockValue clock.Clock) *SeasonalVarianceAdjustmentDesk {
	return &SeasonalVarianceAdjustmentDesk{
		Store:     store,
		Validator: DefaultSeasonalVarianceAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeSeasonalVarianceAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalVarianceAdjustment() int {
	policy := retry.DefaultPolicy("seasonal-variance-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeSeasonalVarianceAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
