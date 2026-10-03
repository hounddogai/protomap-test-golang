// Package summary holds the scorecard summary records of vendorhub's scorecard work, and the rules, stores,
// and calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardSummaryStatus where a scorecard summary is in its life cycle.
type ScorecardSummaryStatus string

const (
	ScorecardSummaryStatusNew     ScorecardSummaryStatus = "new"
	ScorecardSummaryStatusQueued  ScorecardSummaryStatus = "queued"
	ScorecardSummaryStatusRunning ScorecardSummaryStatus = "running"
	ScorecardSummaryStatusDone    ScorecardSummaryStatus = "done"
	ScorecardSummaryStatusFailed  ScorecardSummaryStatus = "failed"
)

// ScorecardSummary is one scorecard summary, with what the planners need to act on it.
type ScorecardSummary struct {
	Code         string
	Name         string
	Channel      string
	Rate         float64
	ListPrice    float64
	Source       string
	Region       string
	Archived     bool
	ReorderPoint int
	Currency     string
	Minimum      float64
	Status       ScorecardSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardSummary) IsTerminal() bool {
	switch s.Status {
	case ScorecardSummaryStatusFailed:
		return true
	}
	return false
}

func (s *ScorecardSummary) CanMoveTo(next ScorecardSummaryStatus) bool {
	switch s.Status {
	case ScorecardSummaryStatusNew:
		switch next {
		case ScorecardSummaryStatusQueued, ScorecardSummaryStatusDone:
			return true
		}
		return false
	case ScorecardSummaryStatusQueued:
		switch next {
		case ScorecardSummaryStatusRunning, ScorecardSummaryStatusDone:
			return true
		}
		return false
	case ScorecardSummaryStatusRunning:
		switch next {
		case ScorecardSummaryStatusDone:
			return true
		}
		return false
	case ScorecardSummaryStatusDone:
		return next == ScorecardSummaryStatusFailed
	}
	return false
}

func (s *ScorecardSummary) MoveTo(next ScorecardSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardSummary) Label() string {
	return fmt.Sprintf("%v %v", "scorecard summary", s.Code)
}

func (s *ScorecardSummary) NetExposure() float64 {
	return math.Round((s.Rate+float64(s.ReorderPoint))*100) / 100
}

func (s *ScorecardSummary) Copy() *ScorecardSummary {
	return &ScorecardSummary{
		Code:         s.Code,
		Name:         s.Name,
		Channel:      s.Channel,
		Rate:         s.Rate,
		ListPrice:    s.ListPrice,
		Source:       s.Source,
		Region:       s.Region,
		Archived:     s.Archived,
		ReorderPoint: s.ReorderPoint,
		Currency:     s.Currency,
		Minimum:      s.Minimum,
		Status:       s.Status,
	}
}

func (s *ScorecardSummary) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewScorecardSummary starts a scorecard summary in status new.
func NewScorecardSummary(code string, name string) *ScorecardSummary {
	return &ScorecardSummary{
		Code:         code,
		Name:         name,
		Channel:      "",
		Rate:         0.0,
		ListPrice:    0.0,
		Source:       "",
		Region:       "",
		Archived:     false,
		ReorderPoint: 0,
		Currency:     "",
		Minimum:      0.0,
		Status:       ScorecardSummaryStatusNew,
	}
}

// ScorecardSummaryRule is a rule a scorecard summary must pass. Check returns its problems, or none.
type ScorecardSummaryRule interface {
	Check(item *ScorecardSummary) []string
}

type ScorecardSummaryListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardSummaryRule = (*ScorecardSummaryListPriceRangeRule)(nil)

func (s *ScorecardSummaryListPriceRangeRule) Check(item *ScorecardSummary) []string {
	value := item.ListPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardSummaryChannelLengthRule struct {
	MaxLength int
}

var _ ScorecardSummaryRule = (*ScorecardSummaryChannelLengthRule)(nil)

func (s *ScorecardSummaryChannelLengthRule) Check(item *ScorecardSummary) []string {
	size := len(item.Channel)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardSummaryRequiredCodeRule struct {
	Message string
}

var _ ScorecardSummaryRule = (*ScorecardSummaryRequiredCodeRule)(nil)

func (s *ScorecardSummaryRequiredCodeRule) Check(item *ScorecardSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardSummaryRequiredSourceRule struct {
	Message string
}

var _ ScorecardSummaryRule = (*ScorecardSummaryRequiredSourceRule)(nil)

func (s *ScorecardSummaryRequiredSourceRule) Check(item *ScorecardSummary) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardSummaryRequiredNameRule struct {
	Message string
}

var _ ScorecardSummaryRule = (*ScorecardSummaryRequiredNameRule)(nil)

func (s *ScorecardSummaryRequiredNameRule) Check(item *ScorecardSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardSummaryValidator runs every rule of a scorecard summary.
type ScorecardSummaryValidator struct {
	Rules []ScorecardSummaryRule
}

func (s *ScorecardSummaryValidator) Validate(item *ScorecardSummary) []string {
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

func (s *ScorecardSummaryValidator) RequireValid(item *ScorecardSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardSummaryValidator) ValidateAll(items []*ScorecardSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardSummaryValidator() *ScorecardSummaryValidator {
	return &ScorecardSummaryValidator{
		Rules: []ScorecardSummaryRule{
			&ScorecardSummaryListPriceRangeRule{Min: 6.7, Max: 3084.6},
			&ScorecardSummaryChannelLengthRule{MaxLength: 1000},
			&ScorecardSummaryRequiredCodeRule{Message: "scorecard summary needs a value"},
			&ScorecardSummaryRequiredSourceRule{Message: "scorecard summary needs a value"},
			&ScorecardSummaryRequiredNameRule{Message: "scorecard summary needs an entry"},
		},
	}
}

// ScorecardSummaryStore keeps scorecard summaries by code.
type ScorecardSummaryStore interface {
	Find(code string) (*ScorecardSummary, bool)
	Save(item *ScorecardSummary)
	Remove(code string) bool
	List() []*ScorecardSummary
}

// MemoryScorecardSummaryStore keeps records in memory, in the order they were first saved.
type MemoryScorecardSummaryStore struct {
	Items map[string]*ScorecardSummary
	Order []string
}

var _ ScorecardSummaryStore = (*MemoryScorecardSummaryStore)(nil)

func (m *MemoryScorecardSummaryStore) Find(code string) (*ScorecardSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardSummaryStore) Save(item *ScorecardSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardSummaryStore) Remove(code string) bool {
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

func (m *MemoryScorecardSummaryStore) List() []*ScorecardSummary {
	out := []*ScorecardSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardSummaryStore() ScorecardSummaryStore {
	return &MemoryScorecardSummaryStore{Items: map[string]*ScorecardSummary{}, Order: []string{}}
}

// CachedScorecardSummaryStore serves reads from a short-lived cache in front of another store.
type CachedScorecardSummaryStore struct {
	Inner  ScorecardSummaryStore
	Cache  *cache.TTLCache[*ScorecardSummary]
	Hits   int
	Misses int
}

var _ ScorecardSummaryStore = (*CachedScorecardSummaryStore)(nil)

func (c *CachedScorecardSummaryStore) Find(code string) (*ScorecardSummary, bool) {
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

func (c *CachedScorecardSummaryStore) Save(item *ScorecardSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardSummaryStore) List() []*ScorecardSummary {
	return c.Inner.List()
}

func NewCachedScorecardSummaryStore(inner ScorecardSummaryStore, ttl int, clockValue clock.Clock) ScorecardSummaryStore {
	return &CachedScorecardSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardSummaryQuery selects scorecard summaries. Empty fields match all.
type ScorecardSummaryQuery struct {
	Channel      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *ScorecardSummaryQuery) Matches(item *ScorecardSummary) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardSummaryQuery) Apply(items []*ScorecardSummary) []*ScorecardSummary {
	matched := collections.Filter(items, func(candidate *ScorecardSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardSummaries(store ScorecardSummaryStore, query *ScorecardSummaryQuery) []*ScorecardSummary {
	return query.Apply(store.List())
}

// ScorecardSummaryAdjuster is one step of the scorecard summary calculation.
type ScorecardSummaryAdjuster interface {
	Describe() string
	Adjust(item *ScorecardSummary, value float64) float64
}

type ChannelScorecardSummaryAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardSummaryAdjuster = (*ChannelScorecardSummaryAdjuster)(nil)

func (c *ChannelScorecardSummaryAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelScorecardSummaryAdjuster) Adjust(item *ScorecardSummary, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingScorecardSummaryAdjuster struct {
	Step float64
}

var _ ScorecardSummaryAdjuster = (*RoundingScorecardSummaryAdjuster)(nil)

func (r *RoundingScorecardSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardSummaryAdjuster) Adjust(item *ScorecardSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumScorecardSummaryAdjuster struct {
	Minimum float64
}

var _ ScorecardSummaryAdjuster = (*MinimumScorecardSummaryAdjuster)(nil)

func (m *MinimumScorecardSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardSummaryAdjuster) Adjust(item *ScorecardSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentScorecardSummaryAdjuster struct {
	Percent float64
}

var _ ScorecardSummaryAdjuster = (*PercentScorecardSummaryAdjuster)(nil)

func (p *PercentScorecardSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardSummaryAdjuster) Adjust(item *ScorecardSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapScorecardSummaryAdjuster struct {
	Cap float64
}

var _ ScorecardSummaryAdjuster = (*CapScorecardSummaryAdjuster)(nil)

func (c *CapScorecardSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardSummaryAdjuster) Adjust(item *ScorecardSummary, value float64) float64 {
	return min(value, c.Cap)
}

// ScorecardSummaryEngine runs the scorecard summary steps in order and keeps a trace of each.
type ScorecardSummaryEngine struct {
	Steps   []ScorecardSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardSummaryEngine) Evaluate(item *ScorecardSummary) float64 {
	current := item.NetExposure()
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

func (s *ScorecardSummaryEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardSummaryEngine) EvaluateAll(items []*ScorecardSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScorecardSummaryEngine() *ScorecardSummaryEngine {
	return &ScorecardSummaryEngine{
		Steps: []ScorecardSummaryAdjuster{
			&ChannelScorecardSummaryAdjuster{Factors: map[string]float64{"east": 1.13, "central": 1.1}},
			&RoundingScorecardSummaryAdjuster{Step: 0.1},
			&MinimumScorecardSummaryAdjuster{Minimum: 46.6},
			&PercentScorecardSummaryAdjuster{Percent: -18.3},
			&CapScorecardSummaryAdjuster{Cap: 1619.0},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 96180.0,
	}
}

// ScorecardSummaryView how screens and exports show a scorecard summary.
type ScorecardSummaryView struct {
	CodeText     string
	Name         string
	Channel      string
	Rate         string
	ListPrice    string
	Source       string
	Region       string
	ArchivedText string
	ReorderPoint string
	Currency     string
	Minimum      string
	StatusLabel  string
}

func ToScorecardSummaryView(item *ScorecardSummary) *ScorecardSummaryView {
	return &ScorecardSummaryView{
		CodeText:     text.Truncate(item.Code, 40),
		Name:         text.Truncate(item.Name, 80),
		Channel:      item.Channel,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Source:       item.Source,
		Region:       text.Truncate(item.Region, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Currency:     item.Currency,
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardSummaryViews(items []*ScorecardSummary) []*ScorecardSummaryView {
	views := []*ScorecardSummaryView{}
	for _, item := range items {
		views = append(views, ToScorecardSummaryView(item))
	}
	return views
}

func SumScorecardSummaryView(view *ScorecardSummaryView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedRate + parsedListPrice + float64(parsedReorderPoint), nil
}

func ScorecardSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func MergeScorecardSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ScorecardSummaryBudgetFit counts how many amounts fit in a budget of 56086.0, in order.
func ScorecardSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 56086.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeScorecardSummaryCode puts a scorecard summary code in its canonical SS- form.
func NormalizeScorecardSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SS-") {
		return clean
	}
	return fmt.Sprintf("SS-%v", strings.ReplaceAll(clean, " ", "-"))
}
