package policy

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

// CappedSettlementReviewStatus where a capped settlement review is in its life cycle.
type CappedSettlementReviewStatus string

const (
	CappedSettlementReviewStatusRequested CappedSettlementReviewStatus = "requested"
	CappedSettlementReviewStatusGranted   CappedSettlementReviewStatus = "granted"
	CappedSettlementReviewStatusRevoked   CappedSettlementReviewStatus = "revoked"
	CappedSettlementReviewStatusExpired   CappedSettlementReviewStatus = "expired"
)

// CappedSettlementReview is one capped settlement review, with what the planners need to act on it.
type CappedSettlementReview struct {
	Code            string
	Title           string
	Threshold       float64
	Phone           string
	Approved        bool
	DurationMinutes int
	TaxCode         string
	StartsAt        int
	Attempts        int
	StoreID         string
	Status          CappedSettlementReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedSettlementReview) IsTerminal() bool {
	switch c.Status {
	case CappedSettlementReviewStatusExpired:
		return true
	}
	return false
}

func (c *CappedSettlementReview) CanMoveTo(next CappedSettlementReviewStatus) bool {
	switch c.Status {
	case CappedSettlementReviewStatusRequested:
		return next == CappedSettlementReviewStatusGranted || next == CappedSettlementReviewStatusExpired
	case CappedSettlementReviewStatusGranted:
		switch next {
		case CappedSettlementReviewStatusRevoked, CappedSettlementReviewStatusExpired:
			return true
		}
		return false
	case CappedSettlementReviewStatusRevoked:
		return next == CappedSettlementReviewStatusExpired
	}
	return false
}

func (c *CappedSettlementReview) MoveTo(next CappedSettlementReviewStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped settlement review %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedSettlementReview) Label() string {
	return fmt.Sprintf("%v %v", "capped settlement review", c.Code)
}

func (c *CappedSettlementReview) WeightedVolume() float64 {
	return math.Round((float64(c.DurationMinutes)+float64(c.StartsAt))*100) / 100
}

func (c *CappedSettlementReview) Copy() *CappedSettlementReview {
	return &CappedSettlementReview{
		Code:            c.Code,
		Title:           c.Title,
		Threshold:       c.Threshold,
		Phone:           c.Phone,
		Approved:        c.Approved,
		DurationMinutes: c.DurationMinutes,
		TaxCode:         c.TaxCode,
		StartsAt:        c.StartsAt,
		Attempts:        c.Attempts,
		StoreID:         c.StoreID,
		Status:          c.Status,
	}
}

func (c *CappedSettlementReview) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedSettlementReview starts a capped settlement review in status requested.
func NewCappedSettlementReview(code string, title string) *CappedSettlementReview {
	return &CappedSettlementReview{
		Code:            code,
		Title:           title,
		Threshold:       0.0,
		Phone:           "",
		Approved:        false,
		DurationMinutes: 0,
		TaxCode:         "",
		StartsAt:        0,
		Attempts:        0,
		StoreID:         "",
		Status:          CappedSettlementReviewStatusRequested,
	}
}

// CappedSettlementReviewRule is a rule a capped settlement review must pass. Check returns its problems, or
// none.
type CappedSettlementReviewRule interface {
	Check(item *CappedSettlementReview) []string
}

type CappedSettlementReviewTaxCodeLengthRule struct {
	MaxLength int
}

var _ CappedSettlementReviewRule = (*CappedSettlementReviewTaxCodeLengthRule)(nil)

func (c *CappedSettlementReviewTaxCodeLengthRule) Check(item *CappedSettlementReview) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedSettlementReviewAllowedCodeRule struct {
	Allowed []string
}

var _ CappedSettlementReviewRule = (*CappedSettlementReviewAllowedCodeRule)(nil)

func (c *CappedSettlementReviewAllowedCodeRule) Check(item *CappedSettlementReview) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type CappedSettlementReviewApprovedGuardRule struct {
	Limit float64
}

var _ CappedSettlementReviewRule = (*CappedSettlementReviewApprovedGuardRule)(nil)

func (c *CappedSettlementReviewApprovedGuardRule) Check(item *CappedSettlementReview) []string {
	if item.Approved && item.Threshold > c.Limit {
		return []string{fmt.Sprintf("threshold %v exceeds %v while approved", item.Threshold, c.Limit)}
	}
	return []string{}
}

// CappedSettlementReviewValidator runs every rule of a capped settlement review.
type CappedSettlementReviewValidator struct {
	Rules []CappedSettlementReviewRule
}

func (c *CappedSettlementReviewValidator) Validate(item *CappedSettlementReview) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedSettlementReviewValidator) RequireValid(item *CappedSettlementReview) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedSettlementReviewValidator) ValidateAll(items []*CappedSettlementReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedSettlementReviewValidator() *CappedSettlementReviewValidator {
	return &CappedSettlementReviewValidator{
		Rules: []CappedSettlementReviewRule{
			&CappedSettlementReviewTaxCodeLengthRule{MaxLength: 86400},
			&CappedSettlementReviewAllowedCodeRule{Allowed: []string{}},
			&CappedSettlementReviewApprovedGuardRule{Limit: 4.1},
		},
	}
}

// CappedSettlementReviewStore keeps capped settlement reviews by code.
type CappedSettlementReviewStore interface {
	Find(code string) (*CappedSettlementReview, bool)
	Save(item *CappedSettlementReview)
	Remove(code string) bool
	List() []*CappedSettlementReview
}

// MemoryCappedSettlementReviewStore keeps records in memory, in the order they were first saved.
type MemoryCappedSettlementReviewStore struct {
	Items map[string]*CappedSettlementReview
	Order []string
}

var _ CappedSettlementReviewStore = (*MemoryCappedSettlementReviewStore)(nil)

func (m *MemoryCappedSettlementReviewStore) Find(code string) (*CappedSettlementReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedSettlementReviewStore) Save(item *CappedSettlementReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedSettlementReviewStore) Remove(code string) bool {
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

func (m *MemoryCappedSettlementReviewStore) List() []*CappedSettlementReview {
	out := []*CappedSettlementReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedSettlementReviewStore() CappedSettlementReviewStore {
	return &MemoryCappedSettlementReviewStore{Items: map[string]*CappedSettlementReview{}, Order: []string{}}
}

// CachedCappedSettlementReviewStore serves reads from a short-lived cache in front of another store.
type CachedCappedSettlementReviewStore struct {
	Inner  CappedSettlementReviewStore
	Cache  *cache.TTLCache[*CappedSettlementReview]
	Hits   int
	Misses int
}

var _ CappedSettlementReviewStore = (*CachedCappedSettlementReviewStore)(nil)

func (c *CachedCappedSettlementReviewStore) Find(code string) (*CappedSettlementReview, bool) {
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

func (c *CachedCappedSettlementReviewStore) Save(item *CappedSettlementReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedSettlementReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedSettlementReviewStore) List() []*CappedSettlementReview {
	return c.Inner.List()
}

func NewCachedCappedSettlementReviewStore(inner CappedSettlementReviewStore, ttl int, clockValue clock.Clock) CappedSettlementReviewStore {
	return &CachedCappedSettlementReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedSettlementReview](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedSettlementReviewQuery selects capped settlement reviews. Empty fields match all.
type CappedSettlementReviewQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (c *CappedSettlementReviewQuery) Matches(item *CappedSettlementReview) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.DurationMinutes < c.MinDurationMinutes {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedSettlementReviewQuery) Apply(items []*CappedSettlementReview) []*CappedSettlementReview {
	matched := collections.Filter(items, func(candidate *CappedSettlementReview) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedSettlementReviews(store CappedSettlementReviewStore, query *CappedSettlementReviewQuery) []*CappedSettlementReview {
	return query.Apply(store.List())
}

// CappedSettlementReviewStep is one step of the capped settlement review calculation.
type CappedSettlementReviewStep interface {
	Describe() string
	Adjust(item *CappedSettlementReview, value float64) float64
}

type CapCappedSettlementReviewAdjuster struct {
	Cap float64
}

var _ CappedSettlementReviewStep = (*CapCappedSettlementReviewAdjuster)(nil)

func (c *CapCappedSettlementReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedSettlementReviewAdjuster) Adjust(item *CappedSettlementReview, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCappedSettlementReviewAdjuster struct {
	Percent float64
}

var _ CappedSettlementReviewStep = (*PercentCappedSettlementReviewAdjuster)(nil)

func (p *PercentCappedSettlementReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedSettlementReviewAdjuster) Adjust(item *CappedSettlementReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumCappedSettlementReviewAdjuster struct {
	Minimum float64
}

var _ CappedSettlementReviewStep = (*MinimumCappedSettlementReviewAdjuster)(nil)

func (m *MinimumCappedSettlementReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedSettlementReviewAdjuster) Adjust(item *CappedSettlementReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCappedSettlementReviewAdjuster struct {
	Step float64
}

var _ CappedSettlementReviewStep = (*RoundingCappedSettlementReviewAdjuster)(nil)

func (r *RoundingCappedSettlementReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedSettlementReviewAdjuster) Adjust(item *CappedSettlementReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CappedSettlementReviewEngine runs the capped settlement review steps in order and keeps a trace of each.
type CappedSettlementReviewEngine struct {
	Steps   []CappedSettlementReviewStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedSettlementReviewEngine) Evaluate(item *CappedSettlementReview) float64 {
	current := item.WeightedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedSettlementReviewEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedSettlementReviewEngine) EvaluateAll(items []*CappedSettlementReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedSettlementReviewEngine() *CappedSettlementReviewEngine {
	return &CappedSettlementReviewEngine{
		Steps: []CappedSettlementReviewStep{
			&CapCappedSettlementReviewAdjuster{Cap: 35691.0},
			&PercentCappedSettlementReviewAdjuster{Percent: -19.0},
			&MinimumCappedSettlementReviewAdjuster{Minimum: 39.7},
			&RoundingCappedSettlementReviewAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 3583.0,
	}
}

// CappedSettlementReviewView how screens and exports show a capped settlement review.
type CappedSettlementReviewView struct {
	Code            string
	TitleText       string
	ThresholdText   string
	Phone           string
	Approved        string
	DurationMinutes string
	TaxCode         string
	StartsAtText    string
	Attempts        string
	StoreID         string
	StatusLabel     string
}

func ToCappedSettlementReviewView(item *CappedSettlementReview) *CappedSettlementReviewView {
	return &CappedSettlementReviewView{
		Code:            text.Truncate(item.Code, 64),
		TitleText:       text.Truncate(item.Title, 80),
		ThresholdText:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Phone:           text.Truncate(item.Phone, 120),
		Approved:        fmt.Sprintf("%v", item.Approved),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		TaxCode:         text.Truncate(item.TaxCode, 80),
		StartsAtText:    strconv.Itoa(item.StartsAt),
		Attempts:        strconv.Itoa(item.Attempts),
		StoreID:         text.Truncate(item.StoreID, 120),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCappedSettlementReviewViews(items []*CappedSettlementReview) []*CappedSettlementReviewView {
	views := []*CappedSettlementReviewView{}
	for _, item := range items {
		views = append(views, ToCappedSettlementReviewView(item))
	}
	return views
}

func SumCappedSettlementReviewView(view *CappedSettlementReviewView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedThreshold + float64(parsedDurationMinutes) + float64(parsedStartsAt), nil
}

// CappedSettlementReviewReport totals of capped settlement reviews by title.
type CappedSettlementReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedSettlementReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedSettlementReviewReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCappedSettlementReviewReport(title string, items []*CappedSettlementReview, clockValue clock.Clock) *CappedSettlementReviewReport {
	groups := collections.GroupBy(items, func(entry *CappedSettlementReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedSettlementReview) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedSettlementReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedSettlementReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyCappedSettlementReview names the band a capped settlement review score falls in.
func ClassifyCappedSettlementReview(score float64) string {
	if score < 20.0 {
		return "high"
	}
	if score < 46.4 {
		return "medium"
	}
	return "critical"
}
