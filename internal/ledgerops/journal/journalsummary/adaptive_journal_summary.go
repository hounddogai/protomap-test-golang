// Package journalsummary holds the adaptive journal summary records of ledgerops's journal work, and the
// rules, stores, and calculations around them.
package journalsummary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveJournalSummaryStatus where a adaptive journal summary is in its life cycle.
type AdaptiveJournalSummaryStatus string

const (
	AdaptiveJournalSummaryStatusProposed  AdaptiveJournalSummaryStatus = "proposed"
	AdaptiveJournalSummaryStatusApproved  AdaptiveJournalSummaryStatus = "approved"
	AdaptiveJournalSummaryStatusRejected  AdaptiveJournalSummaryStatus = "rejected"
	AdaptiveJournalSummaryStatusWithdrawn AdaptiveJournalSummaryStatus = "withdrawn"
)

// AdaptiveJournalSummary is a adaptive journal summary as the journal team keeps it.
type AdaptiveJournalSummary struct {
	Code            string
	Title           string
	DurationMinutes int
	Rate            float64
	FloorValue      float64
	Budget          float64
	Limit           int
	Maximum         float64
	EndsAt          int
	Pinned          bool
	Active          bool
	Status          AdaptiveJournalSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveJournalSummary) IsTerminal() bool {
	switch a.Status {
	case AdaptiveJournalSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptiveJournalSummary) CanMoveTo(next AdaptiveJournalSummaryStatus) bool {
	switch a.Status {
	case AdaptiveJournalSummaryStatusProposed:
		return next == AdaptiveJournalSummaryStatusWithdrawn
	case AdaptiveJournalSummaryStatusApproved:
		return next == AdaptiveJournalSummaryStatusRejected || next == AdaptiveJournalSummaryStatusWithdrawn
	case AdaptiveJournalSummaryStatusRejected:
		switch next {
		case AdaptiveJournalSummaryStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveJournalSummary) MoveTo(next AdaptiveJournalSummaryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive journal summary %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptiveJournalSummary) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Title)
}

func (a *AdaptiveJournalSummary) ProjectedExposure() float64 {
	return math.Round(float64(a.DurationMinutes)*a.Rate*100) / 100
}

func (a *AdaptiveJournalSummary) Copy() *AdaptiveJournalSummary {
	return &AdaptiveJournalSummary{
		Code:            a.Code,
		Title:           a.Title,
		DurationMinutes: a.DurationMinutes,
		Rate:            a.Rate,
		FloorValue:      a.FloorValue,
		Budget:          a.Budget,
		Limit:           a.Limit,
		Maximum:         a.Maximum,
		EndsAt:          a.EndsAt,
		Pinned:          a.Pinned,
		Active:          a.Active,
		Status:          a.Status,
	}
}

func (a *AdaptiveJournalSummary) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveJournalSummary starts a adaptive journal summary in status proposed.
func NewAdaptiveJournalSummary(code string, title string) *AdaptiveJournalSummary {
	return &AdaptiveJournalSummary{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Rate:            0.0,
		FloorValue:      0.0,
		Budget:          0.0,
		Limit:           0,
		Maximum:         0.0,
		EndsAt:          0,
		Pinned:          false,
		Active:          false,
		Status:          AdaptiveJournalSummaryStatusProposed,
	}
}

// AdaptiveJournalSummaryRule is a rule a adaptive journal summary must pass. Check returns its problems, or
// none.
type AdaptiveJournalSummaryRule interface {
	Check(item *AdaptiveJournalSummary) []string
}

type AdaptiveJournalSummaryCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveJournalSummaryRule = (*AdaptiveJournalSummaryCodePrefixRule)(nil)

func (a *AdaptiveJournalSummaryCodePrefixRule) Check(item *AdaptiveJournalSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveJournalSummaryRequiredTitleRule struct {
	Message string
}

var _ AdaptiveJournalSummaryRule = (*AdaptiveJournalSummaryRequiredTitleRule)(nil)

func (a *AdaptiveJournalSummaryRequiredTitleRule) Check(item *AdaptiveJournalSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveJournalSummaryRequiredCodeRule struct {
	Message string
}

var _ AdaptiveJournalSummaryRule = (*AdaptiveJournalSummaryRequiredCodeRule)(nil)

func (a *AdaptiveJournalSummaryRequiredCodeRule) Check(item *AdaptiveJournalSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AdaptiveJournalSummaryValidator runs every rule of a adaptive journal summary.
type AdaptiveJournalSummaryValidator struct {
	Rules []AdaptiveJournalSummaryRule
}

func (a *AdaptiveJournalSummaryValidator) Validate(item *AdaptiveJournalSummary) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveJournalSummaryValidator) RequireValid(item *AdaptiveJournalSummary) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveJournalSummaryValidator) ValidateAll(items []*AdaptiveJournalSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveJournalSummaryValidator() *AdaptiveJournalSummaryValidator {
	return &AdaptiveJournalSummaryValidator{
		Rules: []AdaptiveJournalSummaryRule{
			&AdaptiveJournalSummaryCodePrefixRule{Prefix: "OPS"},
			&AdaptiveJournalSummaryRequiredTitleRule{Message: "adaptive journal summary needs this field"},
			&AdaptiveJournalSummaryRequiredCodeRule{Message: "adaptive journal summary needs a value"},
		},
	}
}

// AdaptiveJournalSummaryStore keeps adaptive journal summaries by code.
type AdaptiveJournalSummaryStore interface {
	Find(code string) (*AdaptiveJournalSummary, bool)
	Save(item *AdaptiveJournalSummary)
	Remove(code string) bool
	List() []*AdaptiveJournalSummary
}

// MemoryAdaptiveJournalSummaryStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveJournalSummaryStore struct {
	Items map[string]*AdaptiveJournalSummary
	Order []string
}

var _ AdaptiveJournalSummaryStore = (*MemoryAdaptiveJournalSummaryStore)(nil)

func (m *MemoryAdaptiveJournalSummaryStore) Find(code string) (*AdaptiveJournalSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveJournalSummaryStore) Save(item *AdaptiveJournalSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveJournalSummaryStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveJournalSummaryStore) List() []*AdaptiveJournalSummary {
	out := []*AdaptiveJournalSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveJournalSummaryStore() AdaptiveJournalSummaryStore {
	return &MemoryAdaptiveJournalSummaryStore{Items: map[string]*AdaptiveJournalSummary{}, Order: []string{}}
}

// CachedAdaptiveJournalSummaryStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveJournalSummaryStore struct {
	Inner  AdaptiveJournalSummaryStore
	Cache  *cache.TTLCache[*AdaptiveJournalSummary]
	Hits   int
	Misses int
}

var _ AdaptiveJournalSummaryStore = (*CachedAdaptiveJournalSummaryStore)(nil)

func (c *CachedAdaptiveJournalSummaryStore) Find(code string) (*AdaptiveJournalSummary, bool) {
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

func (c *CachedAdaptiveJournalSummaryStore) Save(item *AdaptiveJournalSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveJournalSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveJournalSummaryStore) List() []*AdaptiveJournalSummary {
	return c.Inner.List()
}

func NewCachedAdaptiveJournalSummaryStore(inner AdaptiveJournalSummaryStore, ttl int, clockValue clock.Clock) AdaptiveJournalSummaryStore {
	return &CachedAdaptiveJournalSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveJournalSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveJournalSummaryQuery selects adaptive journal summaries. Empty fields match all.
type AdaptiveJournalSummaryQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (a *AdaptiveJournalSummaryQuery) Matches(item *AdaptiveJournalSummary) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Maximum < a.MinMaximum {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveJournalSummaryQuery) Apply(items []*AdaptiveJournalSummary) []*AdaptiveJournalSummary {
	matched := collections.Filter(items, func(candidate *AdaptiveJournalSummary) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveJournalSummaries(store AdaptiveJournalSummaryStore, query *AdaptiveJournalSummaryQuery) []*AdaptiveJournalSummary {
	return query.Apply(store.List())
}

// AdaptiveJournalSummaryView how screens and exports show a adaptive journal summary.
type AdaptiveJournalSummaryView struct {
	Code                string
	TitleText           string
	DurationMinutesText string
	Rate                string
	FloorValue          string
	Budget              string
	LimitText           string
	Maximum             string
	EndsAt              string
	Pinned              string
	Active              string
	StatusLabel         string
}

func ToAdaptiveJournalSummaryView(item *AdaptiveJournalSummary) *AdaptiveJournalSummaryView {
	return &AdaptiveJournalSummaryView{
		Code:                item.Code,
		TitleText:           item.Title,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Rate:                strconv.FormatFloat(item.Rate, 'f', 2, 64),
		FloorValue:          strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Budget:              strconv.FormatFloat(item.Budget, 'f', 2, 64),
		LimitText:           strconv.Itoa(item.Limit),
		Maximum:             strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		EndsAt:              strconv.Itoa(item.EndsAt),
		Pinned:              fmt.Sprintf("%v", item.Pinned),
		Active:              fmt.Sprintf("%v", item.Active),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveJournalSummaryViews(items []*AdaptiveJournalSummary) []*AdaptiveJournalSummaryView {
	views := []*AdaptiveJournalSummaryView{}
	for _, item := range items {
		views = append(views, ToAdaptiveJournalSummaryView(item))
	}
	return views
}

func SumAdaptiveJournalSummaryView(view *AdaptiveJournalSummaryView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedRate + parsedFloorValue, nil
}

// AdaptiveJournalSummaryManager moves adaptive journal summaries through their life cycle and keeps a journal
// of what it did.
type AdaptiveJournalSummaryManager struct {
	Store     AdaptiveJournalSummaryStore
	Validator *AdaptiveJournalSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveJournalSummaryManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveJournalSummaryManager) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive journal summary %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveJournalSummaryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AdaptiveJournalSummaryManager) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive journal summary %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveJournalSummaryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AdaptiveJournalSummaryManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveJournalSummaryManager(store AdaptiveJournalSummaryStore, clockValue clock.Clock) *AdaptiveJournalSummaryManager {
	return &AdaptiveJournalSummaryManager{
		Store:     store,
		Validator: DefaultAdaptiveJournalSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AdaptiveJournalSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// AdaptiveJournalSummaryBudgetFit counts how many amounts fit in a budget of 61524.0, in order.
func AdaptiveJournalSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61524.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeAdaptiveJournalSummaryCode puts a adaptive journal summary code in its canonical AJS- form.
func NormalizeAdaptiveJournalSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AJS-") {
		return clean
	}
	return fmt.Sprintf("AJS-%v", strings.ReplaceAll(clean, " ", "-"))
}
