// Package proposal holds the scorecard proposal records of vendorhub's scorecard work, and the rules, stores,
// and calculations around them.
package proposal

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

// ScorecardProposalStatus where a scorecard proposal is in its life cycle.
type ScorecardProposalStatus string

const (
	ScorecardProposalStatusNew     ScorecardProposalStatus = "new"
	ScorecardProposalStatusQueued  ScorecardProposalStatus = "queued"
	ScorecardProposalStatusRunning ScorecardProposalStatus = "running"
	ScorecardProposalStatusDone    ScorecardProposalStatus = "done"
	ScorecardProposalStatusFailed  ScorecardProposalStatus = "failed"
)

// ScorecardProposal is the record of a scorecard proposal and its current status.
type ScorecardProposal struct {
	Code         string
	Label        string
	Margin       float64
	UpdatedAt    int
	Ratio        float64
	Tags         []string
	ReorderPoint int
	Retries      int
	Budget       float64
	Category     string
	Capacity     int
	Status       ScorecardProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardProposal) IsTerminal() bool {
	switch s.Status {
	case ScorecardProposalStatusFailed:
		return true
	}
	return false
}

func (s *ScorecardProposal) CanMoveTo(next ScorecardProposalStatus) bool {
	switch s.Status {
	case ScorecardProposalStatusNew:
		switch next {
		case ScorecardProposalStatusRunning, ScorecardProposalStatusFailed:
			return true
		}
		return false
	case ScorecardProposalStatusQueued:
		return next == ScorecardProposalStatusRunning
	case ScorecardProposalStatusRunning:
		return next == ScorecardProposalStatusDone || next == ScorecardProposalStatusFailed
	case ScorecardProposalStatusDone:
		return next == ScorecardProposalStatusFailed
	}
	return false
}

func (s *ScorecardProposal) MoveTo(next ScorecardProposalStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard proposal %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardProposal) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ScorecardProposal) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScorecardProposal) AdjustedExposure() float64 {
	return math.Round((float64(s.UpdatedAt)+float64(s.Retries))*100) / 100
}

func (s *ScorecardProposal) Copy() *ScorecardProposal {
	return &ScorecardProposal{
		Code:         s.Code,
		Label:        s.Label,
		Margin:       s.Margin,
		UpdatedAt:    s.UpdatedAt,
		Ratio:        s.Ratio,
		Tags:         s.Tags,
		ReorderPoint: s.ReorderPoint,
		Retries:      s.Retries,
		Budget:       s.Budget,
		Category:     s.Category,
		Capacity:     s.Capacity,
		Status:       s.Status,
	}
}

func (s *ScorecardProposal) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScorecardProposal starts a scorecard proposal in status new.
func NewScorecardProposal(code string, label string) *ScorecardProposal {
	return &ScorecardProposal{
		Code:         code,
		Label:        label,
		Margin:       0.0,
		UpdatedAt:    0,
		Ratio:        0.0,
		Tags:         []string{},
		ReorderPoint: 0,
		Retries:      0,
		Budget:       0.0,
		Category:     "",
		Capacity:     0,
		Status:       ScorecardProposalStatusNew,
	}
}

// ScorecardProposalRule is a rule a scorecard proposal must pass. Check returns its problems, or none.
type ScorecardProposalRule interface {
	Check(item *ScorecardProposal) []string
}

type ScorecardProposalCategoryLengthRule struct {
	MaxLength int
}

var _ ScorecardProposalRule = (*ScorecardProposalCategoryLengthRule)(nil)

func (s *ScorecardProposalCategoryLengthRule) Check(item *ScorecardProposal) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardProposalLabelLengthRule struct {
	MaxLength int
}

var _ ScorecardProposalRule = (*ScorecardProposalLabelLengthRule)(nil)

func (s *ScorecardProposalLabelLengthRule) Check(item *ScorecardProposal) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardProposalReorderPointRangeRule struct {
	Min int
	Max int
}

var _ ScorecardProposalRule = (*ScorecardProposalReorderPointRangeRule)(nil)

func (s *ScorecardProposalReorderPointRangeRule) Check(item *ScorecardProposal) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardProposalTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ScorecardProposalRule = (*ScorecardProposalTagsLimitRule)(nil)

func (s *ScorecardProposalTagsLimitRule) Check(item *ScorecardProposal) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ScorecardProposalRequiredCodeRule struct {
	Message string
}

var _ ScorecardProposalRule = (*ScorecardProposalRequiredCodeRule)(nil)

func (s *ScorecardProposalRequiredCodeRule) Check(item *ScorecardProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardProposalValidator runs every rule of a scorecard proposal.
type ScorecardProposalValidator struct {
	Rules []ScorecardProposalRule
}

func (s *ScorecardProposalValidator) Validate(item *ScorecardProposal) []string {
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

func (s *ScorecardProposalValidator) RequireValid(item *ScorecardProposal) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardProposalValidator) ValidateAll(items []*ScorecardProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardProposalValidator() *ScorecardProposalValidator {
	return &ScorecardProposalValidator{
		Rules: []ScorecardProposalRule{
			&ScorecardProposalCategoryLengthRule{MaxLength: 120},
			&ScorecardProposalLabelLengthRule{MaxLength: 86400},
			&ScorecardProposalReorderPointRangeRule{Min: 16, Max: 120},
			&ScorecardProposalTagsLimitRule{MaxCount: 16, Banned: []string{"regional", "weighted"}},
			&ScorecardProposalRequiredCodeRule{Message: "scorecard proposal needs an entry"},
		},
	}
}

// ScorecardProposalStore keeps scorecard proposals by code.
type ScorecardProposalStore interface {
	Find(code string) (*ScorecardProposal, bool)
	Save(item *ScorecardProposal)
	Remove(code string) bool
	List() []*ScorecardProposal
}

// MemoryScorecardProposalStore keeps records in memory, in the order they were first saved.
type MemoryScorecardProposalStore struct {
	Items map[string]*ScorecardProposal
	Order []string
}

var _ ScorecardProposalStore = (*MemoryScorecardProposalStore)(nil)

func (m *MemoryScorecardProposalStore) Find(code string) (*ScorecardProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardProposalStore) Save(item *ScorecardProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardProposalStore) Remove(code string) bool {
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

func (m *MemoryScorecardProposalStore) List() []*ScorecardProposal {
	out := []*ScorecardProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardProposalStore() ScorecardProposalStore {
	return &MemoryScorecardProposalStore{Items: map[string]*ScorecardProposal{}, Order: []string{}}
}

// CachedScorecardProposalStore serves reads from a short-lived cache in front of another store.
type CachedScorecardProposalStore struct {
	Inner  ScorecardProposalStore
	Cache  *cache.TTLCache[*ScorecardProposal]
	Hits   int
	Misses int
}

var _ ScorecardProposalStore = (*CachedScorecardProposalStore)(nil)

func (c *CachedScorecardProposalStore) Find(code string) (*ScorecardProposal, bool) {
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

func (c *CachedScorecardProposalStore) Save(item *ScorecardProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardProposalStore) List() []*ScorecardProposal {
	return c.Inner.List()
}

func NewCachedScorecardProposalStore(inner ScorecardProposalStore, ttl int, clockValue clock.Clock) ScorecardProposalStore {
	return &CachedScorecardProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardProposalQuery selects scorecard proposals. Empty fields match all.
type ScorecardProposalQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *ScorecardProposalQuery) Matches(item *ScorecardProposal) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardProposalQuery) Apply(items []*ScorecardProposal) []*ScorecardProposal {
	matched := collections.Filter(items, func(candidate *ScorecardProposal) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardProposals(store ScorecardProposalStore, query *ScorecardProposalQuery) []*ScorecardProposal {
	return query.Apply(store.List())
}

// ScorecardProposalFactor is one step of the scorecard proposal calculation.
type ScorecardProposalFactor interface {
	Describe() string
	Adjust(item *ScorecardProposal, value float64) float64
}

type PercentScorecardProposalAdjuster struct {
	Percent float64
}

var _ ScorecardProposalFactor = (*PercentScorecardProposalAdjuster)(nil)

func (p *PercentScorecardProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardProposalAdjuster) Adjust(item *ScorecardProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ScorecardProposalCapacityOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardProposalFactor = (*ScorecardProposalCapacityOffsetAdjuster)(nil)

func (s *ScorecardProposalCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", s.Weight)
}

func (s *ScorecardProposalCapacityOffsetAdjuster) Adjust(item *ScorecardProposal, value float64) float64 {
	return value + float64(item.Capacity)*s.Weight
}

type MinimumScorecardProposalAdjuster struct {
	Minimum float64
}

var _ ScorecardProposalFactor = (*MinimumScorecardProposalAdjuster)(nil)

func (m *MinimumScorecardProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardProposalAdjuster) Adjust(item *ScorecardProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScorecardProposalEngine runs the scorecard proposal steps in order and keeps a trace of each.
type ScorecardProposalEngine struct {
	Steps   []ScorecardProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardProposalEngine) Price(item *ScorecardProposal) float64 {
	current := item.AdjustedExposure()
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

func (s *ScorecardProposalEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardProposalEngine) EvaluateAll(items []*ScorecardProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScorecardProposalEngine() *ScorecardProposalEngine {
	return &ScorecardProposalEngine{
		Steps: []ScorecardProposalFactor{
			&PercentScorecardProposalAdjuster{Percent: 13.7},
			&ScorecardProposalCapacityOffsetAdjuster{Weight: 0.76},
			&MinimumScorecardProposalAdjuster{Minimum: 32.0},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 30395.2,
	}
}

// ScorecardProposalView how screens and exports show a scorecard proposal.
type ScorecardProposalView struct {
	Code             string
	LabelText        string
	Margin           string
	UpdatedAt        string
	Ratio            string
	ReorderPointText string
	Retries          string
	Budget           string
	Category         string
	Capacity         string
	StatusLabel      string
}

func ToScorecardProposalView(item *ScorecardProposal) *ScorecardProposalView {
	return &ScorecardProposalView{
		Code:             item.Code,
		LabelText:        item.Label,
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Retries:          strconv.Itoa(item.Retries),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Category:         item.Category,
		Capacity:         strconv.Itoa(item.Capacity),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardProposalViews(items []*ScorecardProposal) []*ScorecardProposalView {
	views := []*ScorecardProposalView{}
	for _, item := range items {
		views = append(views, ToScorecardProposalView(item))
	}
	return views
}

func SumScorecardProposalView(view *ScorecardProposalView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedMargin + float64(parsedUpdatedAt) + parsedRatio, nil
}

// ScorecardProposalReport totals of scorecard proposals by category.
type ScorecardProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardProposalReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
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

func BuildScorecardProposalReport(title string, items []*ScorecardProposal, clockValue clock.Clock) *ScorecardProposalReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &ScorecardProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyScorecardProposal names the band a scorecard proposal score falls in.
func ClassifyScorecardProposal(score float64) string {
	if score < 30.5 {
		return "medium"
	}
	if score < 80.8 {
		return "critical"
	}
	return "elevated"
}

func MergeScorecardProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScorecardProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
