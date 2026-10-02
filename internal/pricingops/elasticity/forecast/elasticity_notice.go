package forecast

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

// ElasticityNoticeStatus where a elasticity notice is in its life cycle.
type ElasticityNoticeStatus string

const (
	ElasticityNoticeStatusCreated   ElasticityNoticeStatus = "created"
	ElasticityNoticeStatusValidated ElasticityNoticeStatus = "validated"
	ElasticityNoticeStatusPublished ElasticityNoticeStatus = "published"
	ElasticityNoticeStatusRetired   ElasticityNoticeStatus = "retired"
)

// ElasticityNotice is the record of a elasticity notice and its current status.
type ElasticityNotice struct {
	Code         string
	Title        string
	Channel      string
	DiscountRate float64
	Pinned       bool
	Status       ElasticityNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityNotice) IsTerminal() bool {
	switch e.Status {
	case ElasticityNoticeStatusRetired:
		return true
	}
	return false
}

func (e *ElasticityNotice) CanMoveTo(next ElasticityNoticeStatus) bool {
	switch e.Status {
	case ElasticityNoticeStatusCreated:
		return next == ElasticityNoticeStatusValidated || next == ElasticityNoticeStatusRetired
	case ElasticityNoticeStatusValidated:
		return next == ElasticityNoticeStatusPublished || next == ElasticityNoticeStatusRetired
	case ElasticityNoticeStatusPublished:
		return next == ElasticityNoticeStatusRetired
	}
	return false
}

func (e *ElasticityNotice) MoveTo(next ElasticityNoticeStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity notice %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityNotice) Label() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Title)
}

func (e *ElasticityNotice) MeasuredValue() float64 {
	return e.DiscountRate
}

func (e *ElasticityNotice) Copy() *ElasticityNotice {
	return &ElasticityNotice{
		Code:         e.Code,
		Title:        e.Title,
		Channel:      e.Channel,
		DiscountRate: e.DiscountRate,
		Pinned:       e.Pinned,
		Status:       e.Status,
	}
}

func (e *ElasticityNotice) GroupKey() string {
	return text.Normalize(e.Channel)
}

// NewElasticityNotice starts a elasticity notice in status created.
func NewElasticityNotice(code string, title string) *ElasticityNotice {
	return &ElasticityNotice{
		Code:         code,
		Title:        title,
		Channel:      "",
		DiscountRate: 0.0,
		Pinned:       false,
		Status:       ElasticityNoticeStatusCreated,
	}
}

// ElasticityNoticeRule is a rule a elasticity notice must pass. Check returns its problems, or none.
type ElasticityNoticeRule interface {
	Check(item *ElasticityNotice) []string
}

type ElasticityNoticeRequiredCodeRule struct {
	Message string
}

var _ ElasticityNoticeRule = (*ElasticityNoticeRequiredCodeRule)(nil)

func (e *ElasticityNoticeRequiredCodeRule) Check(item *ElasticityNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityNoticeTitleLengthRule struct {
	MaxLength int
}

var _ ElasticityNoticeRule = (*ElasticityNoticeTitleLengthRule)(nil)

func (e *ElasticityNoticeTitleLengthRule) Check(item *ElasticityNotice) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityNoticeRequiredChannelRule struct {
	Message string
}

var _ ElasticityNoticeRule = (*ElasticityNoticeRequiredChannelRule)(nil)

func (e *ElasticityNoticeRequiredChannelRule) Check(item *ElasticityNotice) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityNoticeCodeLengthRule struct {
	MaxLength int
}

var _ ElasticityNoticeRule = (*ElasticityNoticeCodeLengthRule)(nil)

func (e *ElasticityNoticeCodeLengthRule) Check(item *ElasticityNotice) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityNoticeDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityNoticeRule = (*ElasticityNoticeDiscountRateRangeRule)(nil)

func (e *ElasticityNoticeDiscountRateRangeRule) Check(item *ElasticityNotice) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ ElasticityNoticeRule = (*ElasticityNoticeAllowedCodeRule)(nil)

func (e *ElasticityNoticeAllowedCodeRule) Check(item *ElasticityNotice) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

// ElasticityNoticeValidator runs every rule of a elasticity notice.
type ElasticityNoticeValidator struct {
	Rules []ElasticityNoticeRule
}

func (e *ElasticityNoticeValidator) Validate(item *ElasticityNotice) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityNoticeValidator) RequireValid(item *ElasticityNotice) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityNoticeValidator) ValidateAll(items []*ElasticityNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityNoticeValidator() *ElasticityNoticeValidator {
	return &ElasticityNoticeValidator{
		Rules: []ElasticityNoticeRule{
			&ElasticityNoticeRequiredCodeRule{Message: "elasticity notice needs an entry"},
			&ElasticityNoticeTitleLengthRule{MaxLength: 255},
			&ElasticityNoticeRequiredChannelRule{Message: "elasticity notice needs an entry"},
			&ElasticityNoticeCodeLengthRule{MaxLength: 120},
			&ElasticityNoticeDiscountRateRangeRule{Min: 8.1, Max: 4107.6},
			&ElasticityNoticeAllowedCodeRule{Allowed: []string{"regional", "weighted", "pending"}},
		},
	}
}

// ElasticityNoticeStore keeps elasticity notices by code.
type ElasticityNoticeStore interface {
	Find(code string) (*ElasticityNotice, bool)
	Save(item *ElasticityNotice)
	Remove(code string) bool
	List() []*ElasticityNotice
}

// MemoryElasticityNoticeStore keeps records in memory, in the order they were first saved.
type MemoryElasticityNoticeStore struct {
	Items map[string]*ElasticityNotice
	Order []string
}

var _ ElasticityNoticeStore = (*MemoryElasticityNoticeStore)(nil)

func (m *MemoryElasticityNoticeStore) Find(code string) (*ElasticityNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityNoticeStore) Save(item *ElasticityNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityNoticeStore) Remove(code string) bool {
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

func (m *MemoryElasticityNoticeStore) List() []*ElasticityNotice {
	out := []*ElasticityNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityNoticeStore() ElasticityNoticeStore {
	return &MemoryElasticityNoticeStore{Items: map[string]*ElasticityNotice{}, Order: []string{}}
}

// CachedElasticityNoticeStore serves reads from a short-lived cache in front of another store.
type CachedElasticityNoticeStore struct {
	Inner  ElasticityNoticeStore
	Cache  *cache.TTLCache[*ElasticityNotice]
	Hits   int
	Misses int
}

var _ ElasticityNoticeStore = (*CachedElasticityNoticeStore)(nil)

func (c *CachedElasticityNoticeStore) Find(code string) (*ElasticityNotice, bool) {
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

func (c *CachedElasticityNoticeStore) Save(item *ElasticityNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityNoticeStore) List() []*ElasticityNotice {
	return c.Inner.List()
}

func NewCachedElasticityNoticeStore(inner ElasticityNoticeStore, ttl int, clockValue clock.Clock) ElasticityNoticeStore {
	return &CachedElasticityNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityNoticeQuery selects elasticity notices. Empty fields match all.
type ElasticityNoticeQuery struct {
	Channel         string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (e *ElasticityNoticeQuery) Matches(item *ElasticityNotice) bool {
	if e.Channel != "" && text.Normalize(item.Channel) != text.Normalize(e.Channel) {
		return false
	}
	if item.DiscountRate < e.MinDiscountRate {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityNoticeQuery) Apply(items []*ElasticityNotice) []*ElasticityNotice {
	matched := collections.Filter(items, func(candidate *ElasticityNotice) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityNotices(store ElasticityNoticeStore, query *ElasticityNoticeQuery) []*ElasticityNotice {
	return query.Apply(store.List())
}

// ElasticityNoticeView how screens and exports show a elasticity notice.
type ElasticityNoticeView struct {
	CodeText         string
	Title            string
	Channel          string
	DiscountRateText string
	Pinned           string
	StatusLabel      string
}

func ToElasticityNoticeView(item *ElasticityNotice) *ElasticityNoticeView {
	return &ElasticityNoticeView{
		CodeText:         text.Truncate(item.Code, 64),
		Title:            item.Title,
		Channel:          text.Truncate(item.Channel, 120),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityNoticeViews(items []*ElasticityNotice) []*ElasticityNoticeView {
	views := []*ElasticityNoticeView{}
	for _, item := range items {
		views = append(views, ToElasticityNoticeView(item))
	}
	return views
}

func SumElasticityNoticeView(view *ElasticityNoticeView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedDiscountRate, nil
}

// ElasticityNoticeReport totals of elasticity notices by channel.
type ElasticityNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityNoticeReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityNoticeReport(title string, items []*ElasticityNotice, clockValue clock.Clock) *ElasticityNoticeReport {
	groups := collections.GroupBy(items, func(entry *ElasticityNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityNotice) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ElasticityNoticeDesk moves elasticity notices through their life cycle and keeps a journal of what it did.
type ElasticityNoticeDesk struct {
	Store     ElasticityNoticeStore
	Validator *ElasticityNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *ElasticityNoticeDesk) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityNoticeDesk) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity notice %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityNoticeStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (e *ElasticityNoticeDesk) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity notice %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityNoticeStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (e *ElasticityNoticeDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewElasticityNoticeDesk(store ElasticityNoticeStore, clockValue clock.Clock) *ElasticityNoticeDesk {
	return &ElasticityNoticeDesk{
		Store:     store,
		Validator: DefaultElasticityNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyElasticityNotice names the band a elasticity notice score falls in.
func ClassifyElasticityNotice(score float64) string {
	if score < 13.2 {
		return "watch"
	}
	if score < 42.0 {
		return "elevated"
	}
	if score < 70.0 {
		return "low"
	}
	if score < 76.3 {
		return "minimal"
	}
	return "ok"
}

// ElasticityNoticeBudgetFit counts how many amounts fit in a budget of 26693.0, in order.
func ElasticityNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26693.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ElasticityNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.42
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
