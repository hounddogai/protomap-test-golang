// Package taskwindow holds the seasonal task window records of storeops's task work, and the rules, stores,
// and calculations around them.
package taskwindow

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

// SeasonalTaskWindowStatus where a seasonal task window is in its life cycle.
type SeasonalTaskWindowStatus string

const (
	SeasonalTaskWindowStatusProposed  SeasonalTaskWindowStatus = "proposed"
	SeasonalTaskWindowStatusApproved  SeasonalTaskWindowStatus = "approved"
	SeasonalTaskWindowStatusRejected  SeasonalTaskWindowStatus = "rejected"
	SeasonalTaskWindowStatusWithdrawn SeasonalTaskWindowStatus = "withdrawn"
)

// SeasonalTaskWindow is a seasonal task window as the task team keeps it.
type SeasonalTaskWindow struct {
	Code     string
	Name     string
	Ratio    float64
	Checksum string
	Reviewer string
	OwnerID  string
	Locale   string
	Status   SeasonalTaskWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalTaskWindow) IsTerminal() bool {
	switch s.Status {
	case SeasonalTaskWindowStatusWithdrawn:
		return true
	}
	return false
}

func (s *SeasonalTaskWindow) CanMoveTo(next SeasonalTaskWindowStatus) bool {
	switch s.Status {
	case SeasonalTaskWindowStatusProposed:
		return next == SeasonalTaskWindowStatusRejected || next == SeasonalTaskWindowStatusWithdrawn
	case SeasonalTaskWindowStatusApproved:
		switch next {
		case SeasonalTaskWindowStatusRejected:
			return true
		}
		return false
	case SeasonalTaskWindowStatusRejected:
		return next == SeasonalTaskWindowStatusWithdrawn
	}
	return false
}

func (s *SeasonalTaskWindow) MoveTo(next SeasonalTaskWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal task window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalTaskWindow) Label() string {
	return fmt.Sprintf("%v %v", "seasonal task window", s.Code)
}

func (s *SeasonalTaskWindow) MeasuredValue() float64 {
	return s.Ratio
}

func (s *SeasonalTaskWindow) Copy() *SeasonalTaskWindow {
	return &SeasonalTaskWindow{
		Code:     s.Code,
		Name:     s.Name,
		Ratio:    s.Ratio,
		Checksum: s.Checksum,
		Reviewer: s.Reviewer,
		OwnerID:  s.OwnerID,
		Locale:   s.Locale,
		Status:   s.Status,
	}
}

func (s *SeasonalTaskWindow) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSeasonalTaskWindow starts a seasonal task window in status proposed.
func NewSeasonalTaskWindow(code string, name string) *SeasonalTaskWindow {
	return &SeasonalTaskWindow{
		Code:     code,
		Name:     name,
		Ratio:    0.0,
		Checksum: "",
		Reviewer: "",
		OwnerID:  "",
		Locale:   "",
		Status:   SeasonalTaskWindowStatusProposed,
	}
}

// SeasonalTaskWindowRule is a rule a seasonal task window must pass. Check returns its problems, or none.
type SeasonalTaskWindowRule interface {
	Check(item *SeasonalTaskWindow) []string
}

type SeasonalTaskWindowRequiredChecksumRule struct {
	Message string
}

var _ SeasonalTaskWindowRule = (*SeasonalTaskWindowRequiredChecksumRule)(nil)

func (s *SeasonalTaskWindowRequiredChecksumRule) Check(item *SeasonalTaskWindow) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalTaskWindowAllowedChecksumRule struct {
	Allowed []string
}

var _ SeasonalTaskWindowRule = (*SeasonalTaskWindowAllowedChecksumRule)(nil)

func (s *SeasonalTaskWindowAllowedChecksumRule) Check(item *SeasonalTaskWindow) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is below minimum", item.Checksum)}
	}
	return []string{}
}

type SeasonalTaskWindowRatioRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalTaskWindowRule = (*SeasonalTaskWindowRatioRangeRule)(nil)

func (s *SeasonalTaskWindowRatioRangeRule) Check(item *SeasonalTaskWindow) []string {
	value := item.Ratio
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalTaskWindowCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalTaskWindowRule = (*SeasonalTaskWindowCodeLengthRule)(nil)

func (s *SeasonalTaskWindowCodeLengthRule) Check(item *SeasonalTaskWindow) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalTaskWindowReviewerLengthRule struct {
	MaxLength int
}

var _ SeasonalTaskWindowRule = (*SeasonalTaskWindowReviewerLengthRule)(nil)

func (s *SeasonalTaskWindowReviewerLengthRule) Check(item *SeasonalTaskWindow) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalTaskWindowChecksumLengthRule struct {
	MaxLength int
}

var _ SeasonalTaskWindowRule = (*SeasonalTaskWindowChecksumLengthRule)(nil)

func (s *SeasonalTaskWindowChecksumLengthRule) Check(item *SeasonalTaskWindow) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalTaskWindowValidator runs every rule of a seasonal task window.
type SeasonalTaskWindowValidator struct {
	Rules []SeasonalTaskWindowRule
}

func (s *SeasonalTaskWindowValidator) Validate(item *SeasonalTaskWindow) []string {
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

func (s *SeasonalTaskWindowValidator) RequireValid(item *SeasonalTaskWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalTaskWindowValidator) ValidateAll(items []*SeasonalTaskWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalTaskWindowValidator() *SeasonalTaskWindowValidator {
	return &SeasonalTaskWindowValidator{
		Rules: []SeasonalTaskWindowRule{
			&SeasonalTaskWindowRequiredChecksumRule{Message: "seasonal task window needs an entry"},
			&SeasonalTaskWindowAllowedChecksumRule{Allowed: []string{"global", "legacy", "scheduled"}},
			&SeasonalTaskWindowRatioRangeRule{Min: 7.3, Max: 3236.7},
			&SeasonalTaskWindowCodeLengthRule{MaxLength: 64},
			&SeasonalTaskWindowReviewerLengthRule{MaxLength: 255},
			&SeasonalTaskWindowChecksumLengthRule{MaxLength: 80},
		},
	}
}

// SeasonalTaskWindowStore keeps seasonal task windows by code.
type SeasonalTaskWindowStore interface {
	Find(code string) (*SeasonalTaskWindow, bool)
	Save(item *SeasonalTaskWindow)
	Remove(code string) bool
	List() []*SeasonalTaskWindow
}

// MemorySeasonalTaskWindowStore keeps records in memory, in the order they were first saved.
type MemorySeasonalTaskWindowStore struct {
	Items map[string]*SeasonalTaskWindow
	Order []string
}

var _ SeasonalTaskWindowStore = (*MemorySeasonalTaskWindowStore)(nil)

func (m *MemorySeasonalTaskWindowStore) Find(code string) (*SeasonalTaskWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalTaskWindowStore) Save(item *SeasonalTaskWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalTaskWindowStore) Remove(code string) bool {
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

func (m *MemorySeasonalTaskWindowStore) List() []*SeasonalTaskWindow {
	out := []*SeasonalTaskWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalTaskWindowStore() SeasonalTaskWindowStore {
	return &MemorySeasonalTaskWindowStore{Items: map[string]*SeasonalTaskWindow{}, Order: []string{}}
}

// CachedSeasonalTaskWindowStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalTaskWindowStore struct {
	Inner  SeasonalTaskWindowStore
	Cache  *cache.TTLCache[*SeasonalTaskWindow]
	Hits   int
	Misses int
}

var _ SeasonalTaskWindowStore = (*CachedSeasonalTaskWindowStore)(nil)

func (c *CachedSeasonalTaskWindowStore) Find(code string) (*SeasonalTaskWindow, bool) {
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

func (c *CachedSeasonalTaskWindowStore) Save(item *SeasonalTaskWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalTaskWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalTaskWindowStore) List() []*SeasonalTaskWindow {
	return c.Inner.List()
}

func NewCachedSeasonalTaskWindowStore(inner SeasonalTaskWindowStore, ttl int, clockValue clock.Clock) SeasonalTaskWindowStore {
	return &CachedSeasonalTaskWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalTaskWindow](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalTaskWindowQuery selects seasonal task windows. Empty fields match all.
type SeasonalTaskWindowQuery struct {
	Locale   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (s *SeasonalTaskWindowQuery) Matches(item *SeasonalTaskWindow) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Ratio < s.MinRatio {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalTaskWindowQuery) Apply(items []*SeasonalTaskWindow) []*SeasonalTaskWindow {
	matched := collections.Filter(items, func(candidate *SeasonalTaskWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalTaskWindows(store SeasonalTaskWindowStore, query *SeasonalTaskWindowQuery) []*SeasonalTaskWindow {
	return query.Apply(store.List())
}

// SeasonalTaskWindowAdjuster is one step of the seasonal task window calculation.
type SeasonalTaskWindowAdjuster interface {
	Describe() string
	Adjust(item *SeasonalTaskWindow, value float64) float64
}

type LocaleSeasonalTaskWindowAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalTaskWindowAdjuster = (*LocaleSeasonalTaskWindowAdjuster)(nil)

func (l *LocaleSeasonalTaskWindowAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleSeasonalTaskWindowAdjuster) Adjust(item *SeasonalTaskWindow, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumSeasonalTaskWindowAdjuster struct {
	Minimum float64
}

var _ SeasonalTaskWindowAdjuster = (*MinimumSeasonalTaskWindowAdjuster)(nil)

func (m *MinimumSeasonalTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalTaskWindowAdjuster) Adjust(item *SeasonalTaskWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSeasonalTaskWindowAdjuster struct {
	Percent float64
}

var _ SeasonalTaskWindowAdjuster = (*PercentSeasonalTaskWindowAdjuster)(nil)

func (p *PercentSeasonalTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalTaskWindowAdjuster) Adjust(item *SeasonalTaskWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SeasonalTaskWindowEngine runs the seasonal task window steps in order and keeps a trace of each.
type SeasonalTaskWindowEngine struct {
	Steps   []SeasonalTaskWindowAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalTaskWindowEngine) Price(item *SeasonalTaskWindow) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SeasonalTaskWindowEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalTaskWindowEngine) EvaluateAll(items []*SeasonalTaskWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalTaskWindowEngine() *SeasonalTaskWindowEngine {
	return &SeasonalTaskWindowEngine{
		Steps: []SeasonalTaskWindowAdjuster{
			&LocaleSeasonalTaskWindowAdjuster{
				Factors: map[string]float64{"retail": 1.05, "south": 1.26, "central": 0.73},
			},
			&MinimumSeasonalTaskWindowAdjuster{Minimum: 23.2},
			&PercentSeasonalTaskWindowAdjuster{Percent: -11.2},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 2383.3,
	}
}

// SeasonalTaskWindowView how screens and exports show a seasonal task window.
type SeasonalTaskWindowView struct {
	CodeText    string
	Name        string
	RatioText   string
	Checksum    string
	Reviewer    string
	OwnerID     string
	LocaleText  string
	StatusLabel string
}

func ToSeasonalTaskWindowView(item *SeasonalTaskWindow) *SeasonalTaskWindowView {
	return &SeasonalTaskWindowView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 64),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Checksum:    item.Checksum,
		Reviewer:    text.Truncate(item.Reviewer, 40),
		OwnerID:     text.Truncate(item.OwnerID, 64),
		LocaleText:  item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalTaskWindowViews(items []*SeasonalTaskWindow) []*SeasonalTaskWindowView {
	views := []*SeasonalTaskWindowView{}
	for _, item := range items {
		views = append(views, ToSeasonalTaskWindowView(item))
	}
	return views
}

func SumSeasonalTaskWindowView(view *SeasonalTaskWindowView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedRatio, nil
}

// SeasonalTaskWindowReport totals of seasonal task windows by locale.
type SeasonalTaskWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalTaskWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalTaskWindowReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildSeasonalTaskWindowReport(title string, items []*SeasonalTaskWindow, clockValue clock.Clock) *SeasonalTaskWindowReport {
	groups := collections.GroupBy(items, func(entry *SeasonalTaskWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalTaskWindow) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalTaskWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SeasonalTaskWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.04
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifySeasonalTaskWindow names the band a seasonal task window score falls in.
func ClassifySeasonalTaskWindow(score float64) string {
	if score < 47.7 {
		return "watch"
	}
	if score < 67.7 {
		return "critical"
	}
	if score < 97.2 {
		return "minimal"
	}
	return "medium"
}

func SeasonalTaskWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
