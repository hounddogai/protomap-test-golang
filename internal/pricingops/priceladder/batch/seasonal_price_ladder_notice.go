package batch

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

// SeasonalPriceLadderNoticeStatus where a seasonal price ladder notice is in its life cycle.
type SeasonalPriceLadderNoticeStatus string

const (
	SeasonalPriceLadderNoticeStatusNew     SeasonalPriceLadderNoticeStatus = "new"
	SeasonalPriceLadderNoticeStatusQueued  SeasonalPriceLadderNoticeStatus = "queued"
	SeasonalPriceLadderNoticeStatusRunning SeasonalPriceLadderNoticeStatus = "running"
	SeasonalPriceLadderNoticeStatusDone    SeasonalPriceLadderNoticeStatus = "done"
	SeasonalPriceLadderNoticeStatusFailed  SeasonalPriceLadderNoticeStatus = "failed"
)

// SeasonalPriceLadderNotice is the record of a seasonal price ladder notice and its current status.
type SeasonalPriceLadderNotice struct {
	Code         string
	Name         string
	GraceDays    int
	Weight       float64
	LeadTimeDays int
	Attempts     int
	Reviewer     string
	Unit         string
	Status       SeasonalPriceLadderNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalPriceLadderNotice) IsTerminal() bool {
	switch s.Status {
	case SeasonalPriceLadderNoticeStatusFailed:
		return true
	}
	return false
}

func (s *SeasonalPriceLadderNotice) CanMoveTo(next SeasonalPriceLadderNoticeStatus) bool {
	switch s.Status {
	case SeasonalPriceLadderNoticeStatusNew:
		return next == SeasonalPriceLadderNoticeStatusQueued || next == SeasonalPriceLadderNoticeStatusDone
	case SeasonalPriceLadderNoticeStatusQueued:
		switch next {
		case SeasonalPriceLadderNoticeStatusRunning, SeasonalPriceLadderNoticeStatusFailed:
			return true
		}
		return false
	case SeasonalPriceLadderNoticeStatusRunning:
		switch next {
		case SeasonalPriceLadderNoticeStatusDone, SeasonalPriceLadderNoticeStatusFailed:
			return true
		}
		return false
	case SeasonalPriceLadderNoticeStatusDone:
		switch next {
		case SeasonalPriceLadderNoticeStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalPriceLadderNotice) MoveTo(next SeasonalPriceLadderNoticeStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal price ladder notice %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalPriceLadderNotice) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SeasonalPriceLadderNotice) WeightedValue() float64 {
	return math.Round((float64(s.GraceDays)+float64(s.Attempts))*100) / 100
}

func (s *SeasonalPriceLadderNotice) Copy() *SeasonalPriceLadderNotice {
	return &SeasonalPriceLadderNotice{
		Code:         s.Code,
		Name:         s.Name,
		GraceDays:    s.GraceDays,
		Weight:       s.Weight,
		LeadTimeDays: s.LeadTimeDays,
		Attempts:     s.Attempts,
		Reviewer:     s.Reviewer,
		Unit:         s.Unit,
		Status:       s.Status,
	}
}

func (s *SeasonalPriceLadderNotice) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewSeasonalPriceLadderNotice starts a seasonal price ladder notice in status new.
func NewSeasonalPriceLadderNotice(code string, name string) *SeasonalPriceLadderNotice {
	return &SeasonalPriceLadderNotice{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		Weight:       0.0,
		LeadTimeDays: 0,
		Attempts:     0,
		Reviewer:     "",
		Unit:         "",
		Status:       SeasonalPriceLadderNoticeStatusNew,
	}
}

// SeasonalPriceLadderNoticeRule is a rule a seasonal price ladder notice must pass. Check returns its
// problems, or none.
type SeasonalPriceLadderNoticeRule interface {
	Check(item *SeasonalPriceLadderNotice) []string
}

type SeasonalPriceLadderNoticeNameLengthRule struct {
	MaxLength int
}

var _ SeasonalPriceLadderNoticeRule = (*SeasonalPriceLadderNoticeNameLengthRule)(nil)

func (s *SeasonalPriceLadderNoticeNameLengthRule) Check(item *SeasonalPriceLadderNotice) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalPriceLadderNoticeRequiredUnitRule struct {
	Message string
}

var _ SeasonalPriceLadderNoticeRule = (*SeasonalPriceLadderNoticeRequiredUnitRule)(nil)

func (s *SeasonalPriceLadderNoticeRequiredUnitRule) Check(item *SeasonalPriceLadderNotice) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalPriceLadderNoticeAllowedUnitRule struct {
	Allowed []string
}

var _ SeasonalPriceLadderNoticeRule = (*SeasonalPriceLadderNoticeAllowedUnitRule)(nil)

func (s *SeasonalPriceLadderNoticeAllowedUnitRule) Check(item *SeasonalPriceLadderNotice) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is inconsistent", item.Unit)}
	}
	return []string{}
}

type SeasonalPriceLadderNoticeGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ SeasonalPriceLadderNoticeRule = (*SeasonalPriceLadderNoticeGraceDaysRangeRule)(nil)

func (s *SeasonalPriceLadderNoticeGraceDaysRangeRule) Check(item *SeasonalPriceLadderNotice) []string {
	value := item.GraceDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalPriceLadderNoticeWeightRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalPriceLadderNoticeRule = (*SeasonalPriceLadderNoticeWeightRangeRule)(nil)

func (s *SeasonalPriceLadderNoticeWeightRangeRule) Check(item *SeasonalPriceLadderNotice) []string {
	value := item.Weight
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalPriceLadderNoticeRequiredNameRule struct {
	Message string
}

var _ SeasonalPriceLadderNoticeRule = (*SeasonalPriceLadderNoticeRequiredNameRule)(nil)

func (s *SeasonalPriceLadderNoticeRequiredNameRule) Check(item *SeasonalPriceLadderNotice) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalPriceLadderNoticeValidator runs every rule of a seasonal price ladder notice.
type SeasonalPriceLadderNoticeValidator struct {
	Rules []SeasonalPriceLadderNoticeRule
}

func (s *SeasonalPriceLadderNoticeValidator) Validate(item *SeasonalPriceLadderNotice) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalPriceLadderNoticeValidator) RequireValid(item *SeasonalPriceLadderNotice) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalPriceLadderNoticeValidator) ValidateAll(items []*SeasonalPriceLadderNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalPriceLadderNoticeValidator() *SeasonalPriceLadderNoticeValidator {
	return &SeasonalPriceLadderNoticeValidator{
		Rules: []SeasonalPriceLadderNoticeRule{
			&SeasonalPriceLadderNoticeNameLengthRule{MaxLength: 86400},
			&SeasonalPriceLadderNoticeRequiredUnitRule{Message: "seasonal price ladder notice needs a value"},
			&SeasonalPriceLadderNoticeAllowedUnitRule{Allowed: []string{"global"}},
			&SeasonalPriceLadderNoticeGraceDaysRangeRule{Min: 3600, Max: 3600},
			&SeasonalPriceLadderNoticeWeightRangeRule{Min: 6.6, Max: 3256.3},
			&SeasonalPriceLadderNoticeRequiredNameRule{Message: "seasonal price ladder notice needs an entry"},
		},
	}
}

// SeasonalPriceLadderNoticeStore keeps seasonal price ladder notices by code.
type SeasonalPriceLadderNoticeStore interface {
	Find(code string) (*SeasonalPriceLadderNotice, bool)
	Save(item *SeasonalPriceLadderNotice)
	Remove(code string) bool
	List() []*SeasonalPriceLadderNotice
}

// MemorySeasonalPriceLadderNoticeStore keeps records in memory, in the order they were first saved.
type MemorySeasonalPriceLadderNoticeStore struct {
	Items map[string]*SeasonalPriceLadderNotice
	Order []string
}

var _ SeasonalPriceLadderNoticeStore = (*MemorySeasonalPriceLadderNoticeStore)(nil)

func (m *MemorySeasonalPriceLadderNoticeStore) Find(code string) (*SeasonalPriceLadderNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalPriceLadderNoticeStore) Save(item *SeasonalPriceLadderNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalPriceLadderNoticeStore) Remove(code string) bool {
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

func (m *MemorySeasonalPriceLadderNoticeStore) List() []*SeasonalPriceLadderNotice {
	out := []*SeasonalPriceLadderNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalPriceLadderNoticeStore() SeasonalPriceLadderNoticeStore {
	return &MemorySeasonalPriceLadderNoticeStore{
		Items: map[string]*SeasonalPriceLadderNotice{},
		Order: []string{},
	}
}

// CachedSeasonalPriceLadderNoticeStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalPriceLadderNoticeStore struct {
	Inner  SeasonalPriceLadderNoticeStore
	Cache  *cache.TTLCache[*SeasonalPriceLadderNotice]
	Hits   int
	Misses int
}

var _ SeasonalPriceLadderNoticeStore = (*CachedSeasonalPriceLadderNoticeStore)(nil)

func (c *CachedSeasonalPriceLadderNoticeStore) Find(code string) (*SeasonalPriceLadderNotice, bool) {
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

func (c *CachedSeasonalPriceLadderNoticeStore) Save(item *SeasonalPriceLadderNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalPriceLadderNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalPriceLadderNoticeStore) List() []*SeasonalPriceLadderNotice {
	return c.Inner.List()
}

func NewCachedSeasonalPriceLadderNoticeStore(inner SeasonalPriceLadderNoticeStore, ttl int, clockValue clock.Clock) SeasonalPriceLadderNoticeStore {
	return &CachedSeasonalPriceLadderNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalPriceLadderNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalPriceLadderNoticeQuery selects seasonal price ladder notices. Empty fields match all.
type SeasonalPriceLadderNoticeQuery struct {
	Unit      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *SeasonalPriceLadderNoticeQuery) Matches(item *SeasonalPriceLadderNotice) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalPriceLadderNoticeQuery) Apply(items []*SeasonalPriceLadderNotice) []*SeasonalPriceLadderNotice {
	matched := collections.Filter(items, func(candidate *SeasonalPriceLadderNotice) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalPriceLadderNotices(store SeasonalPriceLadderNoticeStore, query *SeasonalPriceLadderNoticeQuery) []*SeasonalPriceLadderNotice {
	return query.Apply(store.List())
}

// SeasonalPriceLadderNoticeView how screens and exports show a seasonal price ladder notice.
type SeasonalPriceLadderNoticeView struct {
	CodeText     string
	NameText     string
	GraceDays    string
	WeightText   string
	LeadTimeDays string
	Attempts     string
	Reviewer     string
	UnitText     string
	StatusLabel  string
}

func ToSeasonalPriceLadderNoticeView(item *SeasonalPriceLadderNotice) *SeasonalPriceLadderNoticeView {
	return &SeasonalPriceLadderNoticeView{
		CodeText:     item.Code,
		NameText:     item.Name,
		GraceDays:    strconv.Itoa(item.GraceDays),
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Attempts:     strconv.Itoa(item.Attempts),
		Reviewer:     item.Reviewer,
		UnitText:     item.Unit,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalPriceLadderNoticeViews(items []*SeasonalPriceLadderNotice) []*SeasonalPriceLadderNoticeView {
	views := []*SeasonalPriceLadderNoticeView{}
	for _, item := range items {
		views = append(views, ToSeasonalPriceLadderNoticeView(item))
	}
	return views
}

func SumSeasonalPriceLadderNoticeView(view *SeasonalPriceLadderNoticeView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedGraceDays) + parsedWeight + float64(parsedLeadTimeDays), nil
}

// SeasonalPriceLadderNoticeReport totals of seasonal price ladder notices by unit.
type SeasonalPriceLadderNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalPriceLadderNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalPriceLadderNoticeReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"unit", "count", "total", "share"})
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

func BuildSeasonalPriceLadderNoticeReport(title string, items []*SeasonalPriceLadderNotice, clockValue clock.Clock) *SeasonalPriceLadderNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &SeasonalPriceLadderNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalPriceLadderNoticeManager moves seasonal price ladder notices through their life cycle and keeps a
// journal of what it did.
type SeasonalPriceLadderNoticeManager struct {
	Store     SeasonalPriceLadderNoticeStore
	Validator *SeasonalPriceLadderNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SeasonalPriceLadderNoticeManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalPriceLadderNoticeManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal price ladder notice %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalPriceLadderNoticeStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *SeasonalPriceLadderNoticeManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal price ladder notice %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalPriceLadderNoticeStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *SeasonalPriceLadderNoticeManager) Audit(cutoff int) int {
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

func NewSeasonalPriceLadderNoticeManager(store SeasonalPriceLadderNoticeStore, clockValue clock.Clock) *SeasonalPriceLadderNoticeManager {
	return &SeasonalPriceLadderNoticeManager{
		Store:     store,
		Validator: DefaultSeasonalPriceLadderNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifySeasonalPriceLadderNotice names the band a seasonal price ladder notice score falls in.
func ClassifySeasonalPriceLadderNotice(score float64) string {
	if score < 45.8 {
		return "ok"
	}
	if score < 56.8 {
		return "medium"
	}
	return "minimal"
}

func SeasonalPriceLadderNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
