// Package summary holds the remittance summary records of ledgerops's remittance work, and the rules, stores,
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceSummaryStatus where a remittance summary is in its life cycle.
type RemittanceSummaryStatus string

const (
	RemittanceSummaryStatusIdle     RemittanceSummaryStatus = "idle"
	RemittanceSummaryStatusWarming  RemittanceSummaryStatus = "warming"
	RemittanceSummaryStatusReady    RemittanceSummaryStatus = "ready"
	RemittanceSummaryStatusDraining RemittanceSummaryStatus = "draining"
	RemittanceSummaryStatusStopped  RemittanceSummaryStatus = "stopped"
)

// RemittanceSummary is a remittance summary. Its code is unique within a tenant.
type RemittanceSummary struct {
	Code        string
	Title       string
	Limit       int
	SKU         string
	Summary     string
	Description string
	ExternalRef string
	Status      RemittanceSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceSummary) IsTerminal() bool {
	switch r.Status {
	case RemittanceSummaryStatusStopped:
		return true
	}
	return false
}

func (r *RemittanceSummary) CanMoveTo(next RemittanceSummaryStatus) bool {
	switch r.Status {
	case RemittanceSummaryStatusIdle:
		return next == RemittanceSummaryStatusReady
	case RemittanceSummaryStatusWarming:
		switch next {
		case RemittanceSummaryStatusDraining, RemittanceSummaryStatusStopped:
			return true
		}
		return false
	case RemittanceSummaryStatusReady:
		switch next {
		case RemittanceSummaryStatusDraining:
			return true
		}
		return false
	case RemittanceSummaryStatusDraining:
		return next == RemittanceSummaryStatusStopped
	}
	return false
}

func (r *RemittanceSummary) MoveTo(next RemittanceSummaryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance summary %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceSummary) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RemittanceSummary) MeasuredValue() float64 {
	return float64(r.Limit)
}

func (r *RemittanceSummary) Copy() *RemittanceSummary {
	return &RemittanceSummary{
		Code:        r.Code,
		Title:       r.Title,
		Limit:       r.Limit,
		SKU:         r.SKU,
		Summary:     r.Summary,
		Description: r.Description,
		ExternalRef: r.ExternalRef,
		Status:      r.Status,
	}
}

func (r *RemittanceSummary) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRemittanceSummary starts a remittance summary in status idle.
func NewRemittanceSummary(code string, title string) *RemittanceSummary {
	return &RemittanceSummary{
		Code:        code,
		Title:       title,
		Limit:       0,
		SKU:         "",
		Summary:     "",
		Description: "",
		ExternalRef: "",
		Status:      RemittanceSummaryStatusIdle,
	}
}

// RemittanceSummaryRule is a rule a remittance summary must pass. Check returns its problems, or none.
type RemittanceSummaryRule interface {
	Check(item *RemittanceSummary) []string
}

type RemittanceSummaryTitleLengthRule struct {
	MaxLength int
}

var _ RemittanceSummaryRule = (*RemittanceSummaryTitleLengthRule)(nil)

func (r *RemittanceSummaryTitleLengthRule) Check(item *RemittanceSummary) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceSummaryRequiredTitleRule struct {
	Message string
}

var _ RemittanceSummaryRule = (*RemittanceSummaryRequiredTitleRule)(nil)

func (r *RemittanceSummaryRequiredTitleRule) Check(item *RemittanceSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceSummaryAllowedDescriptionRule struct {
	Allowed []string
}

var _ RemittanceSummaryRule = (*RemittanceSummaryAllowedDescriptionRule)(nil)

func (r *RemittanceSummaryAllowedDescriptionRule) Check(item *RemittanceSummary) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is inconsistent", item.Description)}
	}
	return []string{}
}

type RemittanceSummaryLimitRangeRule struct {
	Min int
	Max int
}

var _ RemittanceSummaryRule = (*RemittanceSummaryLimitRangeRule)(nil)

func (r *RemittanceSummaryLimitRangeRule) Check(item *RemittanceSummary) []string {
	value := item.Limit
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, r.Max))
	}
	return problems
}

type RemittanceSummaryCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceSummaryRule = (*RemittanceSummaryCodeLengthRule)(nil)

func (r *RemittanceSummaryCodeLengthRule) Check(item *RemittanceSummary) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceSummaryCodePrefixRule struct {
	Prefix string
}

var _ RemittanceSummaryRule = (*RemittanceSummaryCodePrefixRule)(nil)

func (r *RemittanceSummaryCodePrefixRule) Check(item *RemittanceSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RemittanceSummaryValidator runs every rule of a remittance summary.
type RemittanceSummaryValidator struct {
	Rules []RemittanceSummaryRule
}

func (r *RemittanceSummaryValidator) Validate(item *RemittanceSummary) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceSummaryValidator) RequireValid(item *RemittanceSummary) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceSummaryValidator) ValidateAll(items []*RemittanceSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceSummaryValidator() *RemittanceSummaryValidator {
	return &RemittanceSummaryValidator{
		Rules: []RemittanceSummaryRule{
			&RemittanceSummaryTitleLengthRule{MaxLength: 64},
			&RemittanceSummaryRequiredTitleRule{Message: "remittance summary needs an entry"},
			&RemittanceSummaryAllowedDescriptionRule{Allowed: []string{"fallback", "fallback"}},
			&RemittanceSummaryLimitRangeRule{Min: 80, Max: 255},
			&RemittanceSummaryCodeLengthRule{MaxLength: 1000},
			&RemittanceSummaryCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// RemittanceSummaryStore keeps remittance summaries by code.
type RemittanceSummaryStore interface {
	Find(code string) (*RemittanceSummary, bool)
	Save(item *RemittanceSummary)
	Remove(code string) bool
	List() []*RemittanceSummary
}

// MemoryRemittanceSummaryStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceSummaryStore struct {
	Items map[string]*RemittanceSummary
	Order []string
}

var _ RemittanceSummaryStore = (*MemoryRemittanceSummaryStore)(nil)

func (m *MemoryRemittanceSummaryStore) Find(code string) (*RemittanceSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceSummaryStore) Save(item *RemittanceSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceSummaryStore) Remove(code string) bool {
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

func (m *MemoryRemittanceSummaryStore) List() []*RemittanceSummary {
	out := []*RemittanceSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceSummaryStore() RemittanceSummaryStore {
	return &MemoryRemittanceSummaryStore{Items: map[string]*RemittanceSummary{}, Order: []string{}}
}

// CachedRemittanceSummaryStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceSummaryStore struct {
	Inner  RemittanceSummaryStore
	Cache  *cache.TTLCache[*RemittanceSummary]
	Hits   int
	Misses int
}

var _ RemittanceSummaryStore = (*CachedRemittanceSummaryStore)(nil)

func (c *CachedRemittanceSummaryStore) Find(code string) (*RemittanceSummary, bool) {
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

func (c *CachedRemittanceSummaryStore) Save(item *RemittanceSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceSummaryStore) List() []*RemittanceSummary {
	return c.Inner.List()
}

func NewCachedRemittanceSummaryStore(inner RemittanceSummaryStore, ttl int, clockValue clock.Clock) RemittanceSummaryStore {
	return &CachedRemittanceSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceSummaryQuery selects remittance summaries. Empty fields match all.
type RemittanceSummaryQuery struct {
	Title    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (r *RemittanceSummaryQuery) Matches(item *RemittanceSummary) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Limit < r.MinLimit {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceSummaryQuery) Apply(items []*RemittanceSummary) []*RemittanceSummary {
	matched := collections.Filter(items, func(candidate *RemittanceSummary) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceSummaries(store RemittanceSummaryStore, query *RemittanceSummaryQuery) []*RemittanceSummary {
	return query.Apply(store.List())
}

// RemittanceSummaryModifier is one step of the remittance summary calculation.
type RemittanceSummaryModifier interface {
	Describe() string
	Adjust(item *RemittanceSummary, value float64) float64
}

type TitleRemittanceSummaryAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceSummaryModifier = (*TitleRemittanceSummaryAdjuster)(nil)

func (trsa *TitleRemittanceSummaryAdjuster) Describe() string {
	return "by title"
}

func (trsa *TitleRemittanceSummaryAdjuster) Adjust(item *RemittanceSummary, value float64) float64 {
	factor, ok := trsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapRemittanceSummaryAdjuster struct {
	Cap float64
}

var _ RemittanceSummaryModifier = (*CapRemittanceSummaryAdjuster)(nil)

func (c *CapRemittanceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceSummaryAdjuster) Adjust(item *RemittanceSummary, value float64) float64 {
	return min(value, c.Cap)
}

type RemittanceSummaryLimitOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceSummaryModifier = (*RemittanceSummaryLimitOffsetAdjuster)(nil)

func (r *RemittanceSummaryLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", r.Weight)
}

func (r *RemittanceSummaryLimitOffsetAdjuster) Adjust(item *RemittanceSummary, value float64) float64 {
	return value + float64(item.Limit)*r.Weight
}

type FlaggedRemittanceSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceSummaryModifier = (*FlaggedRemittanceSummaryAdjuster)(nil)

func (f *FlaggedRemittanceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceSummaryAdjuster) Adjust(item *RemittanceSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RemittanceSummaryEngine runs the remittance summary steps in order and keeps a trace of each.
type RemittanceSummaryEngine struct {
	Steps   []RemittanceSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceSummaryEngine) Evaluate(item *RemittanceSummary) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RemittanceSummaryEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceSummaryEngine) EvaluateAll(items []*RemittanceSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceSummaryEngine(flagsValue *flags.Registry) *RemittanceSummaryEngine {
	return &RemittanceSummaryEngine{
		Steps: []RemittanceSummaryModifier{
			&TitleRemittanceSummaryAdjuster{Factors: map[string]float64{"central": 0.71, "east": 0.75}},
			&CapRemittanceSummaryAdjuster{Cap: 8340.0},
			&RemittanceSummaryLimitOffsetAdjuster{Weight: 1.36},
			&FlaggedRemittanceSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "remittance-summary-lenient",
				Percent: 5.5,
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 68118.8,
	}
}

// RemittanceSummaryView how screens and exports show a remittance summary.
type RemittanceSummaryView struct {
	Code            string
	Title           string
	Limit           string
	SKU             string
	Summary         string
	DescriptionText string
	ExternalRef     string
	StatusLabel     string
}

func ToRemittanceSummaryView(item *RemittanceSummary) *RemittanceSummaryView {
	return &RemittanceSummaryView{
		Code:            item.Code,
		Title:           item.Title,
		Limit:           strconv.Itoa(item.Limit),
		SKU:             text.Truncate(item.SKU, 80),
		Summary:         item.Summary,
		DescriptionText: item.Description,
		ExternalRef:     item.ExternalRef,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceSummaryViews(items []*RemittanceSummary) []*RemittanceSummaryView {
	views := []*RemittanceSummaryView{}
	for _, item := range items {
		views = append(views, ToRemittanceSummaryView(item))
	}
	return views
}

func SumRemittanceSummaryView(view *RemittanceSummaryView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedLimit), nil
}

// RemittanceSummaryService moves remittance summaries through their life cycle and keeps a journal of what it
// did.
type RemittanceSummaryService struct {
	Store     RemittanceSummaryStore
	Validator *RemittanceSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceSummaryEngine
}

func (r *RemittanceSummaryService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceSummaryService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance summary %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceSummaryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RemittanceSummaryService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance summary %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceSummaryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RemittanceSummaryService) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance summary %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceSummaryService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRemittanceSummaryService(store RemittanceSummaryStore, clockValue clock.Clock, flagsValue *flags.Registry) *RemittanceSummaryService {
	return &RemittanceSummaryService{
		Store:     store,
		Validator: DefaultRemittanceSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceSummaryEngine(flagsValue),
	}
}

func MergeRemittanceSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// RemittanceSummaryBudgetFit counts how many amounts fit in a budget of 99239.0, in order.
func RemittanceSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99239.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
