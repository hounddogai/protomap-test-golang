package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortReviewStatus where a cohort review is in its life cycle.
type CohortReviewStatus string

const (
	CohortReviewStatusRequested CohortReviewStatus = "requested"
	CohortReviewStatusGranted   CohortReviewStatus = "granted"
	CohortReviewStatusRevoked   CohortReviewStatus = "revoked"
	CohortReviewStatusExpired   CohortReviewStatus = "expired"
)

// CohortReview is the record of a cohort review and its current status.
type CohortReview struct {
	Code         string
	Label        string
	Version      int
	Summary      string
	ContactEmail string
	Revision     int
	LeadTimeDays int
	Phone        string
	PackSize     int
	Maximum      float64
	Status       CohortReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortReview) IsTerminal() bool {
	switch c.Status {
	case CohortReviewStatusExpired:
		return true
	}
	return false
}

func (c *CohortReview) CanMoveTo(next CohortReviewStatus) bool {
	switch c.Status {
	case CohortReviewStatusRequested:
		switch next {
		case CohortReviewStatusRevoked:
			return true
		}
		return false
	case CohortReviewStatusGranted:
		switch next {
		case CohortReviewStatusRevoked, CohortReviewStatusExpired:
			return true
		}
		return false
	case CohortReviewStatusRevoked:
		switch next {
		case CohortReviewStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortReview) MoveTo(next CohortReviewStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort review %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CohortReview) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CohortReview) AdjustedLoad() float64 {
	return math.Round((c.Maximum+float64(c.Revision))*100) / 100
}

func (c *CohortReview) Copy() *CohortReview {
	return &CohortReview{
		Code:         c.Code,
		Label:        c.Label,
		Version:      c.Version,
		Summary:      c.Summary,
		ContactEmail: c.ContactEmail,
		Revision:     c.Revision,
		LeadTimeDays: c.LeadTimeDays,
		Phone:        c.Phone,
		PackSize:     c.PackSize,
		Maximum:      c.Maximum,
		Status:       c.Status,
	}
}

func (c *CohortReview) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortReview starts a cohort review in status requested.
func NewCohortReview(code string, label string) *CohortReview {
	return &CohortReview{
		Code:         code,
		Label:        label,
		Version:      0,
		Summary:      "",
		ContactEmail: "",
		Revision:     0,
		LeadTimeDays: 0,
		Phone:        "",
		PackSize:     0,
		Maximum:      0.0,
		Status:       CohortReviewStatusRequested,
	}
}

// CohortReviewRule is a rule a cohort review must pass. Check returns its problems, or none.
type CohortReviewRule interface {
	Check(item *CohortReview) []string
}

type CohortReviewContactEmailLengthRule struct {
	MaxLength int
}

var _ CohortReviewRule = (*CohortReviewContactEmailLengthRule)(nil)

func (c *CohortReviewContactEmailLengthRule) Check(item *CohortReview) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortReviewRequiredContactEmailRule struct {
	Message string
}

var _ CohortReviewRule = (*CohortReviewRequiredContactEmailRule)(nil)

func (c *CohortReviewRequiredContactEmailRule) Check(item *CohortReview) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortReviewPackSizeRangeRule struct {
	Min int
	Max int
}

var _ CohortReviewRule = (*CohortReviewPackSizeRangeRule)(nil)

func (c *CohortReviewPackSizeRangeRule) Check(item *CohortReview) []string {
	value := item.PackSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, c.Max))
	}
	return problems
}

type CohortReviewRequiredSummaryRule struct {
	Message string
}

var _ CohortReviewRule = (*CohortReviewRequiredSummaryRule)(nil)

func (c *CohortReviewRequiredSummaryRule) Check(item *CohortReview) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortReviewLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ CohortReviewRule = (*CohortReviewLeadTimeDaysRangeRule)(nil)

func (c *CohortReviewLeadTimeDaysRangeRule) Check(item *CohortReview) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, c.Max))
	}
	return problems
}

// CohortReviewValidator runs every rule of a cohort review.
type CohortReviewValidator struct {
	Rules []CohortReviewRule
}

func (c *CohortReviewValidator) Validate(item *CohortReview) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortReviewValidator) RequireValid(item *CohortReview) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortReviewValidator) ValidateAll(items []*CohortReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortReviewValidator() *CohortReviewValidator {
	return &CohortReviewValidator{
		Rules: []CohortReviewRule{
			&CohortReviewContactEmailLengthRule{MaxLength: 120},
			&CohortReviewRequiredContactEmailRule{Message: "cohort review needs a value"},
			&CohortReviewPackSizeRangeRule{Min: 32, Max: 80},
			&CohortReviewRequiredSummaryRule{Message: "cohort review needs an entry"},
			&CohortReviewLeadTimeDaysRangeRule{Min: 64, Max: 255},
		},
	}
}

// CohortReviewStore keeps cohort reviews by code.
type CohortReviewStore interface {
	Find(code string) (*CohortReview, bool)
	Save(item *CohortReview)
	Remove(code string) bool
	List() []*CohortReview
}

// MemoryCohortReviewStore keeps records in memory, in the order they were first saved.
type MemoryCohortReviewStore struct {
	Items map[string]*CohortReview
	Order []string
}

var _ CohortReviewStore = (*MemoryCohortReviewStore)(nil)

func (m *MemoryCohortReviewStore) Find(code string) (*CohortReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortReviewStore) Save(item *CohortReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortReviewStore) Remove(code string) bool {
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

func (m *MemoryCohortReviewStore) List() []*CohortReview {
	out := []*CohortReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortReviewStore() CohortReviewStore {
	return &MemoryCohortReviewStore{Items: map[string]*CohortReview{}, Order: []string{}}
}

// CachedCohortReviewStore serves reads from a short-lived cache in front of another store.
type CachedCohortReviewStore struct {
	Inner  CohortReviewStore
	Cache  *cache.TTLCache[*CohortReview]
	Hits   int
	Misses int
}

var _ CohortReviewStore = (*CachedCohortReviewStore)(nil)

func (c *CachedCohortReviewStore) Find(code string) (*CohortReview, bool) {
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

func (c *CachedCohortReviewStore) Save(item *CohortReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortReviewStore) List() []*CohortReview {
	return c.Inner.List()
}

func NewCachedCohortReviewStore(inner CohortReviewStore, ttl int, clockValue clock.Clock) CohortReviewStore {
	return &CachedCohortReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortReviewQuery selects cohort reviews. Empty fields match all.
type CohortReviewQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *CohortReviewQuery) Matches(item *CohortReview) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Revision < c.MinRevision {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortReviewQuery) Apply(items []*CohortReview) []*CohortReview {
	matched := collections.Filter(items, func(candidate *CohortReview) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortReviews(store CohortReviewStore, query *CohortReviewQuery) []*CohortReview {
	return query.Apply(store.List())
}

// CohortReviewFactor is one step of the cohort review calculation.
type CohortReviewFactor interface {
	Describe() string
	Adjust(item *CohortReview, value float64) float64
}

type LabelCohortReviewAdjuster struct {
	Factors map[string]float64
}

var _ CohortReviewFactor = (*LabelCohortReviewAdjuster)(nil)

func (l *LabelCohortReviewAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCohortReviewAdjuster) Adjust(item *CohortReview, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCohortReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortReviewFactor = (*TieredCohortReviewAdjuster)(nil)

func (tcra *TieredCohortReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcra.Bounds))
}

func (tcra *TieredCohortReviewAdjuster) Adjust(item *CohortReview, value float64) float64 {
	for index := range len(tcra.Bounds) {
		if value <= tcra.Bounds[index] && index < len(tcra.Rates) {
			return value * tcra.Rates[index]
		}
	}
	return value
}

type FlaggedCohortReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortReviewFactor = (*FlaggedCohortReviewAdjuster)(nil)

func (f *FlaggedCohortReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortReviewAdjuster) Adjust(item *CohortReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CohortReviewEngine runs the cohort review steps in order and keeps a trace of each.
type CohortReviewEngine struct {
	Steps   []CohortReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortReviewEngine) Run(item *CohortReview) float64 {
	current := item.AdjustedLoad()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CohortReviewEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortReviewEngine) EvaluateAll(items []*CohortReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCohortReviewEngine(flagsValue *flags.Registry) *CohortReviewEngine {
	return &CohortReviewEngine{
		Steps: []CohortReviewFactor{
			&LabelCohortReviewAdjuster{Factors: map[string]float64{"west": 0.84, "online": 0.81}},
			&TieredCohortReviewAdjuster{
				Bounds: []float64{1986.0, 2241.0, 7614.0, 7753.0},
				Rates:  []float64{0.96, 1.08, 0.84, 1.15},
			},
			&FlaggedCohortReviewAdjuster{Flags: flagsValue, Flag: "cohort-review-manual", Percent: -9.0},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 57035.7,
	}
}

// CohortReviewReport totals of cohort reviews by label.
type CohortReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortReviewReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCohortReviewReport(title string, items []*CohortReview, clockValue clock.Clock) *CohortReviewReport {
	groups := collections.GroupBy(items, func(entry *CohortReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CohortReview) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CohortReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func CohortReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CohortReviewBudgetFit counts how many amounts fit in a budget of 90264.0, in order.
func CohortReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90264.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CohortReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
