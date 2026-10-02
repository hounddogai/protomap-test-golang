package checkpoint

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

// CohortEstimateStatus where a cohort estimate is in its life cycle.
type CohortEstimateStatus string

const (
	CohortEstimateStatusNew     CohortEstimateStatus = "new"
	CohortEstimateStatusQueued  CohortEstimateStatus = "queued"
	CohortEstimateStatusRunning CohortEstimateStatus = "running"
	CohortEstimateStatusDone    CohortEstimateStatus = "done"
	CohortEstimateStatusFailed  CohortEstimateStatus = "failed"
)

// CohortEstimate is a cohort estimate. Its code is unique within a tenant.
type CohortEstimate struct {
	Code      string
	Label     string
	Country   string
	OwnerID   string
	Maximum   float64
	Threshold float64
	Status    CohortEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortEstimate) IsTerminal() bool {
	switch c.Status {
	case CohortEstimateStatusFailed:
		return true
	}
	return false
}

func (c *CohortEstimate) CanMoveTo(next CohortEstimateStatus) bool {
	switch c.Status {
	case CohortEstimateStatusNew:
		return next == CohortEstimateStatusRunning || next == CohortEstimateStatusFailed
	case CohortEstimateStatusQueued:
		switch next {
		case CohortEstimateStatusDone:
			return true
		}
		return false
	case CohortEstimateStatusRunning:
		switch next {
		case CohortEstimateStatusFailed:
			return true
		}
		return false
	case CohortEstimateStatusDone:
		return next == CohortEstimateStatusFailed
	}
	return false
}

func (c *CohortEstimate) MoveTo(next CohortEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CohortEstimate) EffectiveExposure() float64 {
	return math.Round((c.Maximum+c.Threshold)*100) / 100
}

func (c *CohortEstimate) Copy() *CohortEstimate {
	return &CohortEstimate{
		Code:      c.Code,
		Label:     c.Label,
		Country:   c.Country,
		OwnerID:   c.OwnerID,
		Maximum:   c.Maximum,
		Threshold: c.Threshold,
		Status:    c.Status,
	}
}

func (c *CohortEstimate) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCohortEstimate starts a cohort estimate in status new.
func NewCohortEstimate(code string, label string) *CohortEstimate {
	return &CohortEstimate{
		Code:      code,
		Label:     label,
		Country:   "",
		OwnerID:   "",
		Maximum:   0.0,
		Threshold: 0.0,
		Status:    CohortEstimateStatusNew,
	}
}

// CohortEstimateRule is a rule a cohort estimate must pass. Check returns its problems, or none.
type CohortEstimateRule interface {
	Check(item *CohortEstimate) []string
}

type CohortEstimateAllowedLabelRule struct {
	Allowed []string
}

var _ CohortEstimateRule = (*CohortEstimateAllowedLabelRule)(nil)

func (c *CohortEstimateAllowedLabelRule) Check(item *CohortEstimate) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is unknown", item.Label)}
	}
	return []string{}
}

type CohortEstimateCodeLengthRule struct {
	MaxLength int
}

var _ CohortEstimateRule = (*CohortEstimateCodeLengthRule)(nil)

func (c *CohortEstimateCodeLengthRule) Check(item *CohortEstimate) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortEstimateCodePrefixRule struct {
	Prefix string
}

var _ CohortEstimateRule = (*CohortEstimateCodePrefixRule)(nil)

func (c *CohortEstimateCodePrefixRule) Check(item *CohortEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortEstimateThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ CohortEstimateRule = (*CohortEstimateThresholdRangeRule)(nil)

func (c *CohortEstimateThresholdRangeRule) Check(item *CohortEstimate) []string {
	value := item.Threshold
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, c.Max))
	}
	return problems
}

type CohortEstimateCountryLengthRule struct {
	MaxLength int
}

var _ CohortEstimateRule = (*CohortEstimateCountryLengthRule)(nil)

func (c *CohortEstimateCountryLengthRule) Check(item *CohortEstimate) []string {
	size := len(item.Country)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortEstimateMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CohortEstimateRule = (*CohortEstimateMaximumRangeRule)(nil)

func (c *CohortEstimateMaximumRangeRule) Check(item *CohortEstimate) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CohortEstimateValidator runs every rule of a cohort estimate.
type CohortEstimateValidator struct {
	Rules []CohortEstimateRule
}

func (c *CohortEstimateValidator) Validate(item *CohortEstimate) []string {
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

func (c *CohortEstimateValidator) RequireValid(item *CohortEstimate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortEstimateValidator) ValidateAll(items []*CohortEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortEstimateValidator() *CohortEstimateValidator {
	return &CohortEstimateValidator{
		Rules: []CohortEstimateRule{
			&CohortEstimateAllowedLabelRule{Allowed: []string{"adaptive", "batched", "rolling"}},
			&CohortEstimateCodeLengthRule{MaxLength: 120},
			&CohortEstimateCodePrefixRule{Prefix: "OPS"},
			&CohortEstimateThresholdRangeRule{Min: 0.6, Max: 4989.2},
			&CohortEstimateCountryLengthRule{MaxLength: 64},
			&CohortEstimateMaximumRangeRule{Min: 7.1, Max: 1501.2},
		},
	}
}

// CohortEstimateStore keeps cohort estimates by code.
type CohortEstimateStore interface {
	Find(code string) (*CohortEstimate, bool)
	Save(item *CohortEstimate)
	Remove(code string) bool
	List() []*CohortEstimate
}

// MemoryCohortEstimateStore keeps records in memory, in the order they were first saved.
type MemoryCohortEstimateStore struct {
	Items map[string]*CohortEstimate
	Order []string
}

var _ CohortEstimateStore = (*MemoryCohortEstimateStore)(nil)

func (m *MemoryCohortEstimateStore) Find(code string) (*CohortEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortEstimateStore) Save(item *CohortEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortEstimateStore) Remove(code string) bool {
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

func (m *MemoryCohortEstimateStore) List() []*CohortEstimate {
	out := []*CohortEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortEstimateStore() CohortEstimateStore {
	return &MemoryCohortEstimateStore{Items: map[string]*CohortEstimate{}, Order: []string{}}
}

// CachedCohortEstimateStore serves reads from a short-lived cache in front of another store.
type CachedCohortEstimateStore struct {
	Inner  CohortEstimateStore
	Cache  *cache.TTLCache[*CohortEstimate]
	Hits   int
	Misses int
}

var _ CohortEstimateStore = (*CachedCohortEstimateStore)(nil)

func (c *CachedCohortEstimateStore) Find(code string) (*CohortEstimate, bool) {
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

func (c *CachedCohortEstimateStore) Save(item *CohortEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortEstimateStore) List() []*CohortEstimate {
	return c.Inner.List()
}

func NewCachedCohortEstimateStore(inner CohortEstimateStore, ttl int, clockValue clock.Clock) CohortEstimateStore {
	return &CachedCohortEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortEstimateQuery selects cohort estimates. Empty fields match all.
type CohortEstimateQuery struct {
	Country      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *CohortEstimateQuery) Matches(item *CohortEstimate) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortEstimateQuery) Apply(items []*CohortEstimate) []*CohortEstimate {
	matched := collections.Filter(items, func(candidate *CohortEstimate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortEstimates(store CohortEstimateStore, query *CohortEstimateQuery) []*CohortEstimate {
	return query.Apply(store.List())
}

// CohortEstimateView how screens and exports show a cohort estimate.
type CohortEstimateView struct {
	Code          string
	Label         string
	Country       string
	OwnerID       string
	Maximum       string
	ThresholdText string
	StatusLabel   string
}

func ToCohortEstimateView(item *CohortEstimate) *CohortEstimateView {
	return &CohortEstimateView{
		Code:          text.Truncate(item.Code, 80),
		Label:         item.Label,
		Country:       item.Country,
		OwnerID:       item.OwnerID,
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCohortEstimateViews(items []*CohortEstimate) []*CohortEstimateView {
	views := []*CohortEstimateView{}
	for _, item := range items {
		views = append(views, ToCohortEstimateView(item))
	}
	return views
}

func SumCohortEstimateView(view *CohortEstimateView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedMaximum + parsedThreshold, nil
}

// CohortEstimateService moves cohort estimates through their life cycle and keeps a journal of what it did.
type CohortEstimateService struct {
	Store     CohortEstimateStore
	Validator *CohortEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CohortEstimateService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortEstimateService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort estimate %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortEstimateStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CohortEstimateService) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort estimate %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortEstimateStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CohortEstimateService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCohortEstimateService(store CohortEstimateStore, clockValue clock.Clock) *CohortEstimateService {
	return &CohortEstimateService{
		Store:     store,
		Validator: DefaultCohortEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CohortEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CohortEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyCohortEstimate names the band a cohort estimate score falls in.
func ClassifyCohortEstimate(score float64) string {
	if score < 1.6 {
		return "critical"
	}
	if score < 19.3 {
		return "low"
	}
	if score < 25.8 {
		return "elevated"
	}
	return "watch"
}
