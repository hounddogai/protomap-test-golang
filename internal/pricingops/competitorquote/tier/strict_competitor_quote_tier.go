package tier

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

// StrictCompetitorQuoteTierStatus where a strict competitor quote tier is in its life cycle.
type StrictCompetitorQuoteTierStatus string

const (
	StrictCompetitorQuoteTierStatusPlanned    StrictCompetitorQuoteTierStatus = "planned"
	StrictCompetitorQuoteTierStatusScheduled  StrictCompetitorQuoteTierStatus = "scheduled"
	StrictCompetitorQuoteTierStatusInProgress StrictCompetitorQuoteTierStatus = "in_progress"
	StrictCompetitorQuoteTierStatusCompleted  StrictCompetitorQuoteTierStatus = "completed"
	StrictCompetitorQuoteTierStatusCancelled  StrictCompetitorQuoteTierStatus = "cancelled"
)

// StrictCompetitorQuoteTier is a strict competitor quote tier. Its code is unique within a tenant.
type StrictCompetitorQuoteTier struct {
	Code            string
	Title           string
	Phone           string
	OwnerID         string
	DurationMinutes int
	PackSize        int
	VendorID        string
	Status          StrictCompetitorQuoteTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictCompetitorQuoteTier) IsTerminal() bool {
	switch s.Status {
	case StrictCompetitorQuoteTierStatusCancelled:
		return true
	}
	return false
}

func (s *StrictCompetitorQuoteTier) CanMoveTo(next StrictCompetitorQuoteTierStatus) bool {
	switch s.Status {
	case StrictCompetitorQuoteTierStatusPlanned:
		switch next {
		case StrictCompetitorQuoteTierStatusInProgress, StrictCompetitorQuoteTierStatusCancelled:
			return true
		}
		return false
	case StrictCompetitorQuoteTierStatusScheduled:
		return next == StrictCompetitorQuoteTierStatusCancelled
	case StrictCompetitorQuoteTierStatusInProgress:
		switch next {
		case StrictCompetitorQuoteTierStatusCompleted:
			return true
		}
		return false
	case StrictCompetitorQuoteTierStatusCompleted:
		switch next {
		case StrictCompetitorQuoteTierStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *StrictCompetitorQuoteTier) MoveTo(next StrictCompetitorQuoteTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict competitor quote tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictCompetitorQuoteTier) Label() string {
	return fmt.Sprintf("%v %v", "strict competitor quote tier", s.Code)
}

func (s *StrictCompetitorQuoteTier) NetLoad() float64 {
	return math.Round((float64(s.PackSize)-float64(s.DurationMinutes))*100) / 100
}

func (s *StrictCompetitorQuoteTier) Copy() *StrictCompetitorQuoteTier {
	return &StrictCompetitorQuoteTier{
		Code:            s.Code,
		Title:           s.Title,
		Phone:           s.Phone,
		OwnerID:         s.OwnerID,
		DurationMinutes: s.DurationMinutes,
		PackSize:        s.PackSize,
		VendorID:        s.VendorID,
		Status:          s.Status,
	}
}

func (s *StrictCompetitorQuoteTier) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictCompetitorQuoteTier starts a strict competitor quote tier in status planned.
func NewStrictCompetitorQuoteTier(code string, title string) *StrictCompetitorQuoteTier {
	return &StrictCompetitorQuoteTier{
		Code:            code,
		Title:           title,
		Phone:           "",
		OwnerID:         "",
		DurationMinutes: 0,
		PackSize:        0,
		VendorID:        "",
		Status:          StrictCompetitorQuoteTierStatusPlanned,
	}
}

// StrictCompetitorQuoteTierRule is a rule a strict competitor quote tier must pass. Check returns its
// problems, or none.
type StrictCompetitorQuoteTierRule interface {
	Check(item *StrictCompetitorQuoteTier) []string
}

type StrictCompetitorQuoteTierOwnerIDLengthRule struct {
	MaxLength int
}

var _ StrictCompetitorQuoteTierRule = (*StrictCompetitorQuoteTierOwnerIDLengthRule)(nil)

func (s *StrictCompetitorQuoteTierOwnerIDLengthRule) Check(item *StrictCompetitorQuoteTier) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictCompetitorQuoteTierRequiredTitleRule struct {
	Message string
}

var _ StrictCompetitorQuoteTierRule = (*StrictCompetitorQuoteTierRequiredTitleRule)(nil)

func (s *StrictCompetitorQuoteTierRequiredTitleRule) Check(item *StrictCompetitorQuoteTier) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictCompetitorQuoteTierPhoneLengthRule struct {
	MaxLength int
}

var _ StrictCompetitorQuoteTierRule = (*StrictCompetitorQuoteTierPhoneLengthRule)(nil)

func (s *StrictCompetitorQuoteTierPhoneLengthRule) Check(item *StrictCompetitorQuoteTier) []string {
	size := len(item.Phone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictCompetitorQuoteTierValidator runs every rule of a strict competitor quote tier.
type StrictCompetitorQuoteTierValidator struct {
	Rules []StrictCompetitorQuoteTierRule
}

func (s *StrictCompetitorQuoteTierValidator) Validate(item *StrictCompetitorQuoteTier) []string {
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

func (s *StrictCompetitorQuoteTierValidator) RequireValid(item *StrictCompetitorQuoteTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictCompetitorQuoteTierValidator) ValidateAll(items []*StrictCompetitorQuoteTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictCompetitorQuoteTierValidator() *StrictCompetitorQuoteTierValidator {
	return &StrictCompetitorQuoteTierValidator{
		Rules: []StrictCompetitorQuoteTierRule{
			&StrictCompetitorQuoteTierOwnerIDLengthRule{MaxLength: 80},
			&StrictCompetitorQuoteTierRequiredTitleRule{
				Message: "strict competitor quote tier needs this field",
			},
			&StrictCompetitorQuoteTierPhoneLengthRule{MaxLength: 255},
		},
	}
}

// StrictCompetitorQuoteTierStore keeps strict competitor quote tiers by code.
type StrictCompetitorQuoteTierStore interface {
	Find(code string) (*StrictCompetitorQuoteTier, bool)
	Save(item *StrictCompetitorQuoteTier)
	Remove(code string) bool
	List() []*StrictCompetitorQuoteTier
}

// MemoryStrictCompetitorQuoteTierStore keeps records in memory, in the order they were first saved.
type MemoryStrictCompetitorQuoteTierStore struct {
	Items map[string]*StrictCompetitorQuoteTier
	Order []string
}

var _ StrictCompetitorQuoteTierStore = (*MemoryStrictCompetitorQuoteTierStore)(nil)

func (m *MemoryStrictCompetitorQuoteTierStore) Find(code string) (*StrictCompetitorQuoteTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictCompetitorQuoteTierStore) Save(item *StrictCompetitorQuoteTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictCompetitorQuoteTierStore) Remove(code string) bool {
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

func (m *MemoryStrictCompetitorQuoteTierStore) List() []*StrictCompetitorQuoteTier {
	out := []*StrictCompetitorQuoteTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictCompetitorQuoteTierStore() StrictCompetitorQuoteTierStore {
	return &MemoryStrictCompetitorQuoteTierStore{
		Items: map[string]*StrictCompetitorQuoteTier{},
		Order: []string{},
	}
}

// CachedStrictCompetitorQuoteTierStore serves reads from a short-lived cache in front of another store.
type CachedStrictCompetitorQuoteTierStore struct {
	Inner  StrictCompetitorQuoteTierStore
	Cache  *cache.TTLCache[*StrictCompetitorQuoteTier]
	Hits   int
	Misses int
}

var _ StrictCompetitorQuoteTierStore = (*CachedStrictCompetitorQuoteTierStore)(nil)

func (c *CachedStrictCompetitorQuoteTierStore) Find(code string) (*StrictCompetitorQuoteTier, bool) {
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

func (c *CachedStrictCompetitorQuoteTierStore) Save(item *StrictCompetitorQuoteTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictCompetitorQuoteTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictCompetitorQuoteTierStore) List() []*StrictCompetitorQuoteTier {
	return c.Inner.List()
}

func NewCachedStrictCompetitorQuoteTierStore(inner StrictCompetitorQuoteTierStore, ttl int, clockValue clock.Clock) StrictCompetitorQuoteTierStore {
	return &CachedStrictCompetitorQuoteTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictCompetitorQuoteTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictCompetitorQuoteTierQuery selects strict competitor quote tiers. Empty fields match all.
type StrictCompetitorQuoteTierQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *StrictCompetitorQuoteTierQuery) Matches(item *StrictCompetitorQuoteTier) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictCompetitorQuoteTierQuery) Apply(items []*StrictCompetitorQuoteTier) []*StrictCompetitorQuoteTier {
	matched := collections.Filter(items, func(candidate *StrictCompetitorQuoteTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictCompetitorQuoteTiers(store StrictCompetitorQuoteTierStore, query *StrictCompetitorQuoteTierQuery) []*StrictCompetitorQuoteTier {
	return query.Apply(store.List())
}

// StrictCompetitorQuoteTierView how screens and exports show a strict competitor quote tier.
type StrictCompetitorQuoteTierView struct {
	CodeText        string
	Title           string
	Phone           string
	OwnerID         string
	DurationMinutes string
	PackSize        string
	VendorIDText    string
	StatusLabel     string
}

func ToStrictCompetitorQuoteTierView(item *StrictCompetitorQuoteTier) *StrictCompetitorQuoteTierView {
	return &StrictCompetitorQuoteTierView{
		CodeText:        text.Truncate(item.Code, 80),
		Title:           item.Title,
		Phone:           item.Phone,
		OwnerID:         text.Truncate(item.OwnerID, 80),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		PackSize:        strconv.Itoa(item.PackSize),
		VendorIDText:    item.VendorID,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToStrictCompetitorQuoteTierViews(items []*StrictCompetitorQuoteTier) []*StrictCompetitorQuoteTierView {
	views := []*StrictCompetitorQuoteTierView{}
	for _, item := range items {
		views = append(views, ToStrictCompetitorQuoteTierView(item))
	}
	return views
}

func SumStrictCompetitorQuoteTierView(view *StrictCompetitorQuoteTierView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedPackSize), nil
}

// StrictCompetitorQuoteTierReport totals of strict competitor quote tiers by title.
type StrictCompetitorQuoteTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictCompetitorQuoteTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictCompetitorQuoteTierReport) Render() string {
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

func BuildStrictCompetitorQuoteTierReport(title string, items []*StrictCompetitorQuoteTier, clockValue clock.Clock) *StrictCompetitorQuoteTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &StrictCompetitorQuoteTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictCompetitorQuoteTierDesk moves strict competitor quote tiers through their life cycle and keeps a
// journal of what it did.
type StrictCompetitorQuoteTierDesk struct {
	Store     StrictCompetitorQuoteTierStore
	Validator *StrictCompetitorQuoteTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StrictCompetitorQuoteTierDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictCompetitorQuoteTierDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict competitor quote tier %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictCompetitorQuoteTierStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *StrictCompetitorQuoteTierDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict competitor quote tier %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictCompetitorQuoteTierStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *StrictCompetitorQuoteTierDesk) Scan(cutoff int) int {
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

func NewStrictCompetitorQuoteTierDesk(store StrictCompetitorQuoteTierStore, clockValue clock.Clock) *StrictCompetitorQuoteTierDesk {
	return &StrictCompetitorQuoteTierDesk{
		Store:     store,
		Validator: DefaultStrictCompetitorQuoteTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StrictCompetitorQuoteTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func MergeStrictCompetitorQuoteTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
