package budget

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

// StylistSummaryStatus where a stylist summary is in its life cycle.
type StylistSummaryStatus string

const (
	StylistSummaryStatusRequested StylistSummaryStatus = "requested"
	StylistSummaryStatusGranted   StylistSummaryStatus = "granted"
	StylistSummaryStatusRevoked   StylistSummaryStatus = "revoked"
	StylistSummaryStatusExpired   StylistSummaryStatus = "expired"
)

// StylistSummary is a stylist summary. Its code is unique within a tenant.
type StylistSummary struct {
	Code        string
	Label       string
	MarginRate  float64
	ShelfCode   string
	Margin      float64
	Rate        float64
	Description string
	Ceiling     float64
	Score       float64
	SKU         string
	Attributes  map[string]string
	Status      StylistSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistSummary) IsTerminal() bool {
	switch s.Status {
	case StylistSummaryStatusExpired:
		return true
	}
	return false
}

func (s *StylistSummary) CanMoveTo(next StylistSummaryStatus) bool {
	switch s.Status {
	case StylistSummaryStatusRequested:
		return next == StylistSummaryStatusGranted || next == StylistSummaryStatusExpired
	case StylistSummaryStatusGranted:
		switch next {
		case StylistSummaryStatusRevoked, StylistSummaryStatusExpired:
			return true
		}
		return false
	case StylistSummaryStatusRevoked:
		return next == StylistSummaryStatusExpired
	}
	return false
}

func (s *StylistSummary) MoveTo(next StylistSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistSummary) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *StylistSummary) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StylistSummary) AdjustedTotal() float64 {
	return math.Round((s.Score+s.MarginRate)*100) / 100
}

func (s *StylistSummary) Copy() *StylistSummary {
	return &StylistSummary{
		Code:        s.Code,
		Label:       s.Label,
		MarginRate:  s.MarginRate,
		ShelfCode:   s.ShelfCode,
		Margin:      s.Margin,
		Rate:        s.Rate,
		Description: s.Description,
		Ceiling:     s.Ceiling,
		Score:       s.Score,
		SKU:         s.SKU,
		Attributes:  s.Attributes,
		Status:      s.Status,
	}
}

func (s *StylistSummary) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStylistSummary starts a stylist summary in status requested.
func NewStylistSummary(code string, label string) *StylistSummary {
	return &StylistSummary{
		Code:        code,
		Label:       label,
		MarginRate:  0.0,
		ShelfCode:   "",
		Margin:      0.0,
		Rate:        0.0,
		Description: "",
		Ceiling:     0.0,
		Score:       0.0,
		SKU:         "",
		Attributes:  map[string]string{},
		Status:      StylistSummaryStatusRequested,
	}
}

// StylistSummaryRule is a rule a stylist summary must pass. Check returns its problems, or none.
type StylistSummaryRule interface {
	Check(item *StylistSummary) []string
}

type StylistSummaryRequiredShelfCodeRule struct {
	Message string
}

var _ StylistSummaryRule = (*StylistSummaryRequiredShelfCodeRule)(nil)

func (s *StylistSummaryRequiredShelfCodeRule) Check(item *StylistSummary) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistSummaryMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ StylistSummaryRule = (*StylistSummaryMarginRateRangeRule)(nil)

func (s *StylistSummaryMarginRateRangeRule) Check(item *StylistSummary) []string {
	value := item.MarginRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, s.Max))
	}
	return problems
}

type StylistSummaryRequiredCodeRule struct {
	Message string
}

var _ StylistSummaryRule = (*StylistSummaryRequiredCodeRule)(nil)

func (s *StylistSummaryRequiredCodeRule) Check(item *StylistSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistSummaryValidator runs every rule of a stylist summary.
type StylistSummaryValidator struct {
	Rules []StylistSummaryRule
}

func (s *StylistSummaryValidator) Validate(item *StylistSummary) []string {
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

func (s *StylistSummaryValidator) RequireValid(item *StylistSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistSummaryValidator) ValidateAll(items []*StylistSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistSummaryValidator() *StylistSummaryValidator {
	return &StylistSummaryValidator{
		Rules: []StylistSummaryRule{
			&StylistSummaryRequiredShelfCodeRule{Message: "stylist summary needs this field"},
			&StylistSummaryMarginRateRangeRule{Min: 5.0, Max: 2665.4},
			&StylistSummaryRequiredCodeRule{Message: "stylist summary needs this field"},
		},
	}
}

// StylistSummaryStore keeps stylist summaries by code.
type StylistSummaryStore interface {
	Find(code string) (*StylistSummary, bool)
	Save(item *StylistSummary)
	Remove(code string) bool
	List() []*StylistSummary
}

// MemoryStylistSummaryStore keeps records in memory, in the order they were first saved.
type MemoryStylistSummaryStore struct {
	Items map[string]*StylistSummary
	Order []string
}

var _ StylistSummaryStore = (*MemoryStylistSummaryStore)(nil)

func (m *MemoryStylistSummaryStore) Find(code string) (*StylistSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistSummaryStore) Save(item *StylistSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistSummaryStore) Remove(code string) bool {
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

func (m *MemoryStylistSummaryStore) List() []*StylistSummary {
	out := []*StylistSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistSummaryStore() StylistSummaryStore {
	return &MemoryStylistSummaryStore{Items: map[string]*StylistSummary{}, Order: []string{}}
}

// CachedStylistSummaryStore serves reads from a short-lived cache in front of another store.
type CachedStylistSummaryStore struct {
	Inner  StylistSummaryStore
	Cache  *cache.TTLCache[*StylistSummary]
	Hits   int
	Misses int
}

var _ StylistSummaryStore = (*CachedStylistSummaryStore)(nil)

func (c *CachedStylistSummaryStore) Find(code string) (*StylistSummary, bool) {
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

func (c *CachedStylistSummaryStore) Save(item *StylistSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistSummaryStore) List() []*StylistSummary {
	return c.Inner.List()
}

func NewCachedStylistSummaryStore(inner StylistSummaryStore, ttl int, clockValue clock.Clock) StylistSummaryStore {
	return &CachedStylistSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistSummaryQuery selects stylist summaries. Empty fields match all.
type StylistSummaryQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *StylistSummaryQuery) Matches(item *StylistSummary) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistSummaryQuery) Apply(items []*StylistSummary) []*StylistSummary {
	matched := collections.Filter(items, func(candidate *StylistSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistSummaries(store StylistSummaryStore, query *StylistSummaryQuery) []*StylistSummary {
	return query.Apply(store.List())
}

// StylistSummaryView how screens and exports show a stylist summary.
type StylistSummaryView struct {
	Code           string
	Label          string
	MarginRateText string
	ShelfCode      string
	Margin         string
	RateText       string
	Description    string
	Ceiling        string
	Score          string
	SKU            string
	StatusLabel    string
}

func ToStylistSummaryView(item *StylistSummary) *StylistSummaryView {
	return &StylistSummaryView{
		Code:           item.Code,
		Label:          item.Label,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ShelfCode:      text.Truncate(item.ShelfCode, 120),
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		RateText:       strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Description:    item.Description,
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		SKU:            item.SKU,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToStylistSummaryViews(items []*StylistSummary) []*StylistSummaryView {
	views := []*StylistSummaryView{}
	for _, item := range items {
		views = append(views, ToStylistSummaryView(item))
	}
	return views
}

func SumStylistSummaryView(view *StylistSummaryView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedMarginRate + parsedMargin + parsedRate, nil
}

// StylistSummaryReport totals of stylist summaries by label.
type StylistSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistSummaryReport) Render() string {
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

func BuildStylistSummaryReport(title string, items []*StylistSummary, clockValue clock.Clock) *StylistSummaryReport {
	groups := collections.GroupBy(items, func(entry *StylistSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistSummary) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistSummaryService moves stylist summaries through their life cycle and keeps a journal of what it did.
type StylistSummaryService struct {
	Store     StylistSummaryStore
	Validator *StylistSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StylistSummaryService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistSummaryService) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist summary %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistSummaryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *StylistSummaryService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist summary %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistSummaryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *StylistSummaryService) Sweep(cutoff int) int {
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

func NewStylistSummaryService(store StylistSummaryStore, clockValue clock.Clock) *StylistSummaryService {
	return &StylistSummaryService{
		Store:     store,
		Validator: DefaultStylistSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StylistSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeStylistSummaryCode puts a stylist summary code in its canonical SS- form.
func NormalizeStylistSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SS-") {
		return clean
	}
	return fmt.Sprintf("SS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StylistSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeStylistSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
