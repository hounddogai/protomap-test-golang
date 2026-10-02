package qualityrollup

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedListingQualityDraftStatus where a capped listing quality draft is in its life cycle.
type CappedListingQualityDraftStatus string

const (
	CappedListingQualityDraftStatusOpen     CappedListingQualityDraftStatus = "open"
	CappedListingQualityDraftStatusInReview CappedListingQualityDraftStatus = "in_review"
	CappedListingQualityDraftStatusResolved CappedListingQualityDraftStatus = "resolved"
	CappedListingQualityDraftStatusReopened CappedListingQualityDraftStatus = "reopened"
	CappedListingQualityDraftStatusArchived CappedListingQualityDraftStatus = "archived"
)

// CappedListingQualityDraft is one capped listing quality draft, with what the planners need to act on it.
type CappedListingQualityDraft struct {
	Code      string
	Label     string
	Ratio     float64
	SKU       string
	PackSize  int
	UpdatedAt int
	Rate      float64
	Phone     string
	Revision  int
	Country   string
	Status    CappedListingQualityDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedListingQualityDraft) IsTerminal() bool {
	switch c.Status {
	case CappedListingQualityDraftStatusArchived:
		return true
	}
	return false
}

func (c *CappedListingQualityDraft) CanMoveTo(next CappedListingQualityDraftStatus) bool {
	switch c.Status {
	case CappedListingQualityDraftStatusOpen:
		return next == CappedListingQualityDraftStatusReopened
	case CappedListingQualityDraftStatusInReview:
		switch next {
		case CappedListingQualityDraftStatusReopened, CappedListingQualityDraftStatusArchived:
			return true
		}
		return false
	case CappedListingQualityDraftStatusResolved:
		return next == CappedListingQualityDraftStatusReopened || next == CappedListingQualityDraftStatusArchived
	case CappedListingQualityDraftStatusReopened:
		return next == CappedListingQualityDraftStatusArchived
	}
	return false
}

func (c *CappedListingQualityDraft) MoveTo(next CappedListingQualityDraftStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped listing quality draft %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *CappedListingQualityDraft) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CappedListingQualityDraft) ProjectedValue() float64 {
	return math.Round((float64(c.UpdatedAt)-float64(c.Revision))*100) / 100
}

func (c *CappedListingQualityDraft) Copy() *CappedListingQualityDraft {
	return &CappedListingQualityDraft{
		Code:      c.Code,
		Label:     c.Label,
		Ratio:     c.Ratio,
		SKU:       c.SKU,
		PackSize:  c.PackSize,
		UpdatedAt: c.UpdatedAt,
		Rate:      c.Rate,
		Phone:     c.Phone,
		Revision:  c.Revision,
		Country:   c.Country,
		Status:    c.Status,
	}
}

func (c *CappedListingQualityDraft) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCappedListingQualityDraft starts a capped listing quality draft in status open.
func NewCappedListingQualityDraft(code string, label string) *CappedListingQualityDraft {
	return &CappedListingQualityDraft{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		SKU:       "",
		PackSize:  0,
		UpdatedAt: 0,
		Rate:      0.0,
		Phone:     "",
		Revision:  0,
		Country:   "",
		Status:    CappedListingQualityDraftStatusOpen,
	}
}

// CappedListingQualityDraftRule is a rule a capped listing quality draft must pass. Check returns its
// problems, or none.
type CappedListingQualityDraftRule interface {
	Check(item *CappedListingQualityDraft) []string
}

type CappedListingQualityDraftRequiredPhoneRule struct {
	Message string
}

var _ CappedListingQualityDraftRule = (*CappedListingQualityDraftRequiredPhoneRule)(nil)

func (c *CappedListingQualityDraftRequiredPhoneRule) Check(item *CappedListingQualityDraft) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedListingQualityDraftPhoneLengthRule struct {
	MaxLength int
}

var _ CappedListingQualityDraftRule = (*CappedListingQualityDraftPhoneLengthRule)(nil)

func (c *CappedListingQualityDraftPhoneLengthRule) Check(item *CappedListingQualityDraft) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedListingQualityDraftRequiredCodeRule struct {
	Message string
}

var _ CappedListingQualityDraftRule = (*CappedListingQualityDraftRequiredCodeRule)(nil)

func (c *CappedListingQualityDraftRequiredCodeRule) Check(item *CappedListingQualityDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedListingQualityDraftRateRangeRule struct {
	Min float64
	Max float64
}

var _ CappedListingQualityDraftRule = (*CappedListingQualityDraftRateRangeRule)(nil)

func (c *CappedListingQualityDraftRateRangeRule) Check(item *CappedListingQualityDraft) []string {
	value := item.Rate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedListingQualityDraftRatioRangeRule struct {
	Min float64
	Max float64
}

var _ CappedListingQualityDraftRule = (*CappedListingQualityDraftRatioRangeRule)(nil)

func (c *CappedListingQualityDraftRatioRangeRule) Check(item *CappedListingQualityDraft) []string {
	value := item.Ratio
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedListingQualityDraftRequiredSKURule struct {
	Message string
}

var _ CappedListingQualityDraftRule = (*CappedListingQualityDraftRequiredSKURule)(nil)

func (c *CappedListingQualityDraftRequiredSKURule) Check(item *CappedListingQualityDraft) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedListingQualityDraftValidator runs every rule of a capped listing quality draft.
type CappedListingQualityDraftValidator struct {
	Rules []CappedListingQualityDraftRule
}

func (c *CappedListingQualityDraftValidator) Validate(item *CappedListingQualityDraft) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedListingQualityDraftValidator) RequireValid(item *CappedListingQualityDraft) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedListingQualityDraftValidator) ValidateAll(items []*CappedListingQualityDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedListingQualityDraftValidator() *CappedListingQualityDraftValidator {
	return &CappedListingQualityDraftValidator{
		Rules: []CappedListingQualityDraftRule{
			&CappedListingQualityDraftRequiredPhoneRule{Message: "capped listing quality draft needs a value"},
			&CappedListingQualityDraftPhoneLengthRule{MaxLength: 86400},
			&CappedListingQualityDraftRequiredCodeRule{Message: "capped listing quality draft needs a value"},
			&CappedListingQualityDraftRateRangeRule{Min: 1.5, Max: 3191.6},
			&CappedListingQualityDraftRatioRangeRule{Min: 1.9, Max: 2042.8},
			&CappedListingQualityDraftRequiredSKURule{Message: "capped listing quality draft needs an entry"},
		},
	}
}

// CappedListingQualityDraftStore keeps capped listing quality drafts by code.
type CappedListingQualityDraftStore interface {
	Find(code string) (*CappedListingQualityDraft, bool)
	Save(item *CappedListingQualityDraft)
	Remove(code string) bool
	List() []*CappedListingQualityDraft
}

// MemoryCappedListingQualityDraftStore keeps records in memory, in the order they were first saved.
type MemoryCappedListingQualityDraftStore struct {
	Items map[string]*CappedListingQualityDraft
	Order []string
}

var _ CappedListingQualityDraftStore = (*MemoryCappedListingQualityDraftStore)(nil)

func (m *MemoryCappedListingQualityDraftStore) Find(code string) (*CappedListingQualityDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedListingQualityDraftStore) Save(item *CappedListingQualityDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedListingQualityDraftStore) Remove(code string) bool {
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

func (m *MemoryCappedListingQualityDraftStore) List() []*CappedListingQualityDraft {
	out := []*CappedListingQualityDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedListingQualityDraftStore() CappedListingQualityDraftStore {
	return &MemoryCappedListingQualityDraftStore{
		Items: map[string]*CappedListingQualityDraft{},
		Order: []string{},
	}
}

// CachedCappedListingQualityDraftStore serves reads from a short-lived cache in front of another store.
type CachedCappedListingQualityDraftStore struct {
	Inner  CappedListingQualityDraftStore
	Cache  *cache.TTLCache[*CappedListingQualityDraft]
	Hits   int
	Misses int
}

var _ CappedListingQualityDraftStore = (*CachedCappedListingQualityDraftStore)(nil)

func (c *CachedCappedListingQualityDraftStore) Find(code string) (*CappedListingQualityDraft, bool) {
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

func (c *CachedCappedListingQualityDraftStore) Save(item *CappedListingQualityDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedListingQualityDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedListingQualityDraftStore) List() []*CappedListingQualityDraft {
	return c.Inner.List()
}

func NewCachedCappedListingQualityDraftStore(inner CappedListingQualityDraftStore, ttl int, clockValue clock.Clock) CappedListingQualityDraftStore {
	return &CachedCappedListingQualityDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedListingQualityDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedListingQualityDraftQuery selects capped listing quality drafts. Empty fields match all.
type CappedListingQualityDraftQuery struct {
	Country     string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *CappedListingQualityDraftQuery) Matches(item *CappedListingQualityDraft) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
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

func (c *CappedListingQualityDraftQuery) Apply(items []*CappedListingQualityDraft) []*CappedListingQualityDraft {
	matched := collections.Filter(items, func(candidate *CappedListingQualityDraft) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedListingQualityDrafts(store CappedListingQualityDraftStore, query *CappedListingQualityDraftQuery) []*CappedListingQualityDraft {
	return query.Apply(store.List())
}

// CappedListingQualityDraftStep is one step of the capped listing quality draft calculation.
type CappedListingQualityDraftStep interface {
	Describe() string
	Adjust(item *CappedListingQualityDraft, value float64) float64
}

type CappedListingQualityDraftPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ CappedListingQualityDraftStep = (*CappedListingQualityDraftPackSizeOffsetAdjuster)(nil)

func (c *CappedListingQualityDraftPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", c.Weight)
}

func (c *CappedListingQualityDraftPackSizeOffsetAdjuster) Adjust(item *CappedListingQualityDraft, value float64) float64 {
	return value + float64(item.PackSize)*c.Weight
}

type CountryCappedListingQualityDraftAdjuster struct {
	Factors map[string]float64
}

var _ CappedListingQualityDraftStep = (*CountryCappedListingQualityDraftAdjuster)(nil)

func (c *CountryCappedListingQualityDraftAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCappedListingQualityDraftAdjuster) Adjust(item *CappedListingQualityDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedCappedListingQualityDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedListingQualityDraftStep = (*FlaggedCappedListingQualityDraftAdjuster)(nil)

func (f *FlaggedCappedListingQualityDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedListingQualityDraftAdjuster) Adjust(item *CappedListingQualityDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CappedListingQualityDraftEngine runs the capped listing quality draft steps in order and keeps a trace of
// each.
type CappedListingQualityDraftEngine struct {
	Steps   []CappedListingQualityDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedListingQualityDraftEngine) Compute(item *CappedListingQualityDraft) float64 {
	current := item.ProjectedValue()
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

func (c *CappedListingQualityDraftEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedListingQualityDraftEngine) EvaluateAll(items []*CappedListingQualityDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedListingQualityDraftEngine(flagsValue *flags.Registry) *CappedListingQualityDraftEngine {
	return &CappedListingQualityDraftEngine{
		Steps: []CappedListingQualityDraftStep{
			&CappedListingQualityDraftPackSizeOffsetAdjuster{Weight: 0.94},
			&CountryCappedListingQualityDraftAdjuster{
				Factors: map[string]float64{"online": 1.38, "central": 1.17, "retail": 0.81},
			},
			&FlaggedCappedListingQualityDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-listing-quality-draft-regional",
				Percent: 6.2,
			},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 30152.2,
	}
}

// CappedListingQualityDraftView how screens and exports show a capped listing quality draft.
type CappedListingQualityDraftView struct {
	CodeText     string
	LabelText    string
	Ratio        string
	SKUText      string
	PackSize     string
	UpdatedAt    string
	Rate         string
	Phone        string
	RevisionText string
	Country      string
	StatusLabel  string
}

func ToCappedListingQualityDraftView(item *CappedListingQualityDraft) *CappedListingQualityDraftView {
	return &CappedListingQualityDraftView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SKUText:      item.SKU,
		PackSize:     strconv.Itoa(item.PackSize),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Phone:        text.Truncate(item.Phone, 80),
		RevisionText: strconv.Itoa(item.Revision),
		Country:      text.Truncate(item.Country, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedListingQualityDraftViews(items []*CappedListingQualityDraft) []*CappedListingQualityDraftView {
	views := []*CappedListingQualityDraftView{}
	for _, item := range items {
		views = append(views, ToCappedListingQualityDraftView(item))
	}
	return views
}

func SumCappedListingQualityDraftView(view *CappedListingQualityDraftView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedRatio + float64(parsedPackSize) + float64(parsedUpdatedAt), nil
}

// CappedListingQualityDraftManager moves capped listing quality drafts through their life cycle and keeps a
// journal of what it did.
type CappedListingQualityDraftManager struct {
	Store     CappedListingQualityDraftStore
	Validator *CappedListingQualityDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedListingQualityDraftEngine
}

func (c *CappedListingQualityDraftManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedListingQualityDraftManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped listing quality draft %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedListingQualityDraftStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CappedListingQualityDraftManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped listing quality draft %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedListingQualityDraftStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CappedListingQualityDraftManager) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped listing quality draft %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedListingQualityDraftManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewCappedListingQualityDraftManager(store CappedListingQualityDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedListingQualityDraftManager {
	return &CappedListingQualityDraftManager{
		Store:     store,
		Validator: DefaultCappedListingQualityDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedListingQualityDraftEngine(flagsValue),
	}
}

// ProbeCappedListingQualityDraft runs the default retry policy against a probe that succeeds late.
func ProbeCappedListingQualityDraft() int {
	policy := retry.DefaultPolicy("capped-listing-quality-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CappedListingQualityDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
