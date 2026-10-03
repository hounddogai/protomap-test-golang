package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalAttributionRuleStatus where a seasonal attribution rule is in its life cycle.
type SeasonalAttributionRuleStatus string

const (
	SeasonalAttributionRuleStatusCreated   SeasonalAttributionRuleStatus = "created"
	SeasonalAttributionRuleStatusValidated SeasonalAttributionRuleStatus = "validated"
	SeasonalAttributionRuleStatusPublished SeasonalAttributionRuleStatus = "published"
	SeasonalAttributionRuleStatusRetired   SeasonalAttributionRuleStatus = "retired"
)

// SeasonalAttributionRule is one seasonal attribution rule, with what the planners need to act on it.
type SeasonalAttributionRule struct {
	Code      string
	Name      string
	Weight    float64
	Locale    string
	ListPrice float64
	OwnerID   string
	Source    string
	Limit     int
	Phone     string
	Cost      float64
	UpdatedAt int
	Status    SeasonalAttributionRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalAttributionRule) IsTerminal() bool {
	switch s.Status {
	case SeasonalAttributionRuleStatusRetired:
		return true
	}
	return false
}

func (s *SeasonalAttributionRule) CanMoveTo(next SeasonalAttributionRuleStatus) bool {
	switch s.Status {
	case SeasonalAttributionRuleStatusCreated:
		return next == SeasonalAttributionRuleStatusPublished
	case SeasonalAttributionRuleStatusValidated:
		return next == SeasonalAttributionRuleStatusPublished || next == SeasonalAttributionRuleStatusRetired
	case SeasonalAttributionRuleStatusPublished:
		return next == SeasonalAttributionRuleStatusRetired
	}
	return false
}

func (s *SeasonalAttributionRule) MoveTo(next SeasonalAttributionRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal attribution rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SeasonalAttributionRule) Label() string {
	return fmt.Sprintf("%v %v", "seasonal attribution rule", s.Code)
}

func (s *SeasonalAttributionRule) WeightedLoad() float64 {
	return math.Round((float64(s.UpdatedAt)-float64(s.Limit))*100) / 100
}

func (s *SeasonalAttributionRule) Copy() *SeasonalAttributionRule {
	return &SeasonalAttributionRule{
		Code:      s.Code,
		Name:      s.Name,
		Weight:    s.Weight,
		Locale:    s.Locale,
		ListPrice: s.ListPrice,
		OwnerID:   s.OwnerID,
		Source:    s.Source,
		Limit:     s.Limit,
		Phone:     s.Phone,
		Cost:      s.Cost,
		UpdatedAt: s.UpdatedAt,
		Status:    s.Status,
	}
}

func (s *SeasonalAttributionRule) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSeasonalAttributionRule starts a seasonal attribution rule in status created.
func NewSeasonalAttributionRule(code string, name string) *SeasonalAttributionRule {
	return &SeasonalAttributionRule{
		Code:      code,
		Name:      name,
		Weight:    0.0,
		Locale:    "",
		ListPrice: 0.0,
		OwnerID:   "",
		Source:    "",
		Limit:     0,
		Phone:     "",
		Cost:      0.0,
		UpdatedAt: 0,
		Status:    SeasonalAttributionRuleStatusCreated,
	}
}

// SeasonalAttributionRuleRule is a rule a seasonal attribution rule must pass. Check returns its problems, or
// none.
type SeasonalAttributionRuleRule interface {
	Check(item *SeasonalAttributionRule) []string
}

type SeasonalAttributionRuleLocaleLengthRule struct {
	MaxLength int
}

var _ SeasonalAttributionRuleRule = (*SeasonalAttributionRuleLocaleLengthRule)(nil)

func (s *SeasonalAttributionRuleLocaleLengthRule) Check(item *SeasonalAttributionRule) []string {
	size := len(item.Locale)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAttributionRuleOwnerIDLengthRule struct {
	MaxLength int
}

var _ SeasonalAttributionRuleRule = (*SeasonalAttributionRuleOwnerIDLengthRule)(nil)

func (s *SeasonalAttributionRuleOwnerIDLengthRule) Check(item *SeasonalAttributionRule) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAttributionRuleAllowedCodeRule struct {
	Allowed []string
}

var _ SeasonalAttributionRuleRule = (*SeasonalAttributionRuleAllowedCodeRule)(nil)

func (s *SeasonalAttributionRuleAllowedCodeRule) Check(item *SeasonalAttributionRule) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type SeasonalAttributionRuleRequiredOwnerIDRule struct {
	Message string
}

var _ SeasonalAttributionRuleRule = (*SeasonalAttributionRuleRequiredOwnerIDRule)(nil)

func (s *SeasonalAttributionRuleRequiredOwnerIDRule) Check(item *SeasonalAttributionRule) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalAttributionRuleLimitRangeRule struct {
	Min int
	Max int
}

var _ SeasonalAttributionRuleRule = (*SeasonalAttributionRuleLimitRangeRule)(nil)

func (s *SeasonalAttributionRuleLimitRangeRule) Check(item *SeasonalAttributionRule) []string {
	value := item.Limit
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SeasonalAttributionRuleValidator runs every rule of a seasonal attribution rule.
type SeasonalAttributionRuleValidator struct {
	Rules []SeasonalAttributionRuleRule
}

func (s *SeasonalAttributionRuleValidator) Validate(item *SeasonalAttributionRule) []string {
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

func (s *SeasonalAttributionRuleValidator) RequireValid(item *SeasonalAttributionRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalAttributionRuleValidator) ValidateAll(items []*SeasonalAttributionRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalAttributionRuleValidator() *SeasonalAttributionRuleValidator {
	return &SeasonalAttributionRuleValidator{
		Rules: []SeasonalAttributionRuleRule{
			&SeasonalAttributionRuleLocaleLengthRule{MaxLength: 3600},
			&SeasonalAttributionRuleOwnerIDLengthRule{MaxLength: 80},
			&SeasonalAttributionRuleAllowedCodeRule{Allowed: []string{"default", "manual", "default"}},
			&SeasonalAttributionRuleRequiredOwnerIDRule{Message: "seasonal attribution rule needs this field"},
			&SeasonalAttributionRuleLimitRangeRule{Min: 255, Max: 255},
		},
	}
}

// SeasonalAttributionRuleStore keeps seasonal attribution rules by code.
type SeasonalAttributionRuleStore interface {
	Find(code string) (*SeasonalAttributionRule, bool)
	Save(item *SeasonalAttributionRule)
	Remove(code string) bool
	List() []*SeasonalAttributionRule
}

// MemorySeasonalAttributionRuleStore keeps records in memory, in the order they were first saved.
type MemorySeasonalAttributionRuleStore struct {
	Items map[string]*SeasonalAttributionRule
	Order []string
}

var _ SeasonalAttributionRuleStore = (*MemorySeasonalAttributionRuleStore)(nil)

func (m *MemorySeasonalAttributionRuleStore) Find(code string) (*SeasonalAttributionRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalAttributionRuleStore) Save(item *SeasonalAttributionRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalAttributionRuleStore) Remove(code string) bool {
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

func (m *MemorySeasonalAttributionRuleStore) List() []*SeasonalAttributionRule {
	out := []*SeasonalAttributionRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalAttributionRuleStore() SeasonalAttributionRuleStore {
	return &MemorySeasonalAttributionRuleStore{Items: map[string]*SeasonalAttributionRule{}, Order: []string{}}
}

// CachedSeasonalAttributionRuleStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalAttributionRuleStore struct {
	Inner  SeasonalAttributionRuleStore
	Cache  *cache.TTLCache[*SeasonalAttributionRule]
	Hits   int
	Misses int
}

var _ SeasonalAttributionRuleStore = (*CachedSeasonalAttributionRuleStore)(nil)

func (c *CachedSeasonalAttributionRuleStore) Find(code string) (*SeasonalAttributionRule, bool) {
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

func (c *CachedSeasonalAttributionRuleStore) Save(item *SeasonalAttributionRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalAttributionRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalAttributionRuleStore) List() []*SeasonalAttributionRule {
	return c.Inner.List()
}

func NewCachedSeasonalAttributionRuleStore(inner SeasonalAttributionRuleStore, ttl int, clockValue clock.Clock) SeasonalAttributionRuleStore {
	return &CachedSeasonalAttributionRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalAttributionRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalAttributionRuleQuery selects seasonal attribution rules. Empty fields match all.
type SeasonalAttributionRuleQuery struct {
	Locale    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *SeasonalAttributionRuleQuery) Matches(item *SeasonalAttributionRule) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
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

func (s *SeasonalAttributionRuleQuery) Apply(items []*SeasonalAttributionRule) []*SeasonalAttributionRule {
	matched := collections.Filter(items, func(candidate *SeasonalAttributionRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalAttributionRules(store SeasonalAttributionRuleStore, query *SeasonalAttributionRuleQuery) []*SeasonalAttributionRule {
	return query.Apply(store.List())
}

// SeasonalAttributionRuleView how screens and exports show a seasonal attribution rule.
type SeasonalAttributionRuleView struct {
	Code          string
	Name          string
	Weight        string
	Locale        string
	ListPrice     string
	OwnerID       string
	Source        string
	Limit         string
	Phone         string
	Cost          string
	UpdatedAtText string
	StatusLabel   string
}

func ToSeasonalAttributionRuleView(item *SeasonalAttributionRule) *SeasonalAttributionRuleView {
	return &SeasonalAttributionRuleView{
		Code:          text.Truncate(item.Code, 120),
		Name:          item.Name,
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Locale:        item.Locale,
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		OwnerID:       text.Truncate(item.OwnerID, 64),
		Source:        item.Source,
		Limit:         strconv.Itoa(item.Limit),
		Phone:         text.Truncate(item.Phone, 40),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalAttributionRuleViews(items []*SeasonalAttributionRule) []*SeasonalAttributionRuleView {
	views := []*SeasonalAttributionRuleView{}
	for _, item := range items {
		views = append(views, ToSeasonalAttributionRuleView(item))
	}
	return views
}

func SumSeasonalAttributionRuleView(view *SeasonalAttributionRuleView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedWeight + parsedListPrice + float64(parsedLimit), nil
}

// SeasonalAttributionRuleReport totals of seasonal attribution rules by locale.
type SeasonalAttributionRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalAttributionRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalAttributionRuleReport) Render() string {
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

func BuildSeasonalAttributionRuleReport(title string, items []*SeasonalAttributionRule, clockValue clock.Clock) *SeasonalAttributionRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &SeasonalAttributionRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeSeasonalAttributionRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeSeasonalAttributionRuleCode puts a seasonal attribution rule code in its canonical SAR- form.
func NormalizeSeasonalAttributionRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SAR-") {
		return clean
	}
	return fmt.Sprintf("SAR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifySeasonalAttributionRule names the band a seasonal attribution rule score falls in.
func ClassifySeasonalAttributionRule(score float64) string {
	if score < 12.0 {
		return "medium"
	}
	if score < 89.4 {
		return "ok"
	}
	if score < 90.3 {
		return "low"
	}
	return "minimal"
}

// ProbeSeasonalAttributionRule runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalAttributionRule() int {
	policy := retry.DefaultPolicy("seasonal-attribution-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
