package review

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

// VarianceItemStatus where a variance item is in its life cycle.
type VarianceItemStatus string

const (
	VarianceItemStatusCreated   VarianceItemStatus = "created"
	VarianceItemStatusValidated VarianceItemStatus = "validated"
	VarianceItemStatusPublished VarianceItemStatus = "published"
	VarianceItemStatusRetired   VarianceItemStatus = "retired"
)

// VarianceItem is the record of a variance item and its current status.
type VarianceItem struct {
	Code         string
	Name         string
	ListPrice    float64
	Version      int
	MarginRate   float64
	Threshold    float64
	Retries      int
	DiscountRate float64
	Title        string
	ContactEmail string
	Status       VarianceItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceItem) IsTerminal() bool {
	switch v.Status {
	case VarianceItemStatusRetired:
		return true
	}
	return false
}

func (v *VarianceItem) CanMoveTo(next VarianceItemStatus) bool {
	switch v.Status {
	case VarianceItemStatusCreated:
		return next == VarianceItemStatusPublished || next == VarianceItemStatusRetired
	case VarianceItemStatusValidated:
		return next == VarianceItemStatusPublished
	case VarianceItemStatusPublished:
		switch next {
		case VarianceItemStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceItem) MoveTo(next VarianceItemStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance item %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.Version += 1
	return nil
}

func (v *VarianceItem) Label() string {
	return fmt.Sprintf("%v %v", "variance item", v.Code)
}

func (v *VarianceItem) WeightedVolume() float64 {
	return math.Round((v.DiscountRate-v.MarginRate)*100) / 100
}

func (v *VarianceItem) Copy() *VarianceItem {
	return &VarianceItem{
		Code:         v.Code,
		Name:         v.Name,
		ListPrice:    v.ListPrice,
		Version:      v.Version,
		MarginRate:   v.MarginRate,
		Threshold:    v.Threshold,
		Retries:      v.Retries,
		DiscountRate: v.DiscountRate,
		Title:        v.Title,
		ContactEmail: v.ContactEmail,
		Status:       v.Status,
	}
}

func (v *VarianceItem) GroupKey() string {
	return text.Normalize(v.Name)
}

// NewVarianceItem starts a variance item in status created.
func NewVarianceItem(code string, name string) *VarianceItem {
	return &VarianceItem{
		Code:         code,
		Name:         name,
		ListPrice:    0.0,
		Version:      0,
		MarginRate:   0.0,
		Threshold:    0.0,
		Retries:      0,
		DiscountRate: 0.0,
		Title:        "",
		ContactEmail: "",
		Status:       VarianceItemStatusCreated,
	}
}

// VarianceItemRule is a rule a variance item must pass. Check returns its problems, or none.
type VarianceItemRule interface {
	Check(item *VarianceItem) []string
}

type VarianceItemListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceItemRule = (*VarianceItemListPriceRangeRule)(nil)

func (v *VarianceItemListPriceRangeRule) Check(item *VarianceItem) []string {
	value := item.ListPrice
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceItemRequiredCodeRule struct {
	Message string
}

var _ VarianceItemRule = (*VarianceItemRequiredCodeRule)(nil)

func (v *VarianceItemRequiredCodeRule) Check(item *VarianceItem) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceItemRequiredContactEmailRule struct {
	Message string
}

var _ VarianceItemRule = (*VarianceItemRequiredContactEmailRule)(nil)

func (v *VarianceItemRequiredContactEmailRule) Check(item *VarianceItem) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceItemRequiredNameRule struct {
	Message string
}

var _ VarianceItemRule = (*VarianceItemRequiredNameRule)(nil)

func (v *VarianceItemRequiredNameRule) Check(item *VarianceItem) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceItemTitleLengthRule struct {
	MaxLength int
}

var _ VarianceItemRule = (*VarianceItemTitleLengthRule)(nil)

func (v *VarianceItemTitleLengthRule) Check(item *VarianceItem) []string {
	size := len(item.Title)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceItemValidator runs every rule of a variance item.
type VarianceItemValidator struct {
	Rules []VarianceItemRule
}

func (v *VarianceItemValidator) Validate(item *VarianceItem) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceItemValidator) RequireValid(item *VarianceItem) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceItemValidator) ValidateAll(items []*VarianceItem) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceItemValidator() *VarianceItemValidator {
	return &VarianceItemValidator{
		Rules: []VarianceItemRule{
			&VarianceItemListPriceRangeRule{Min: 0.3, Max: 1068.0},
			&VarianceItemRequiredCodeRule{Message: "variance item needs an entry"},
			&VarianceItemRequiredContactEmailRule{Message: "variance item needs a value"},
			&VarianceItemRequiredNameRule{Message: "variance item needs a value"},
			&VarianceItemTitleLengthRule{MaxLength: 255},
		},
	}
}

// VarianceItemStore keeps variance items by code.
type VarianceItemStore interface {
	Find(code string) (*VarianceItem, bool)
	Save(item *VarianceItem)
	Remove(code string) bool
	List() []*VarianceItem
}

// MemoryVarianceItemStore keeps records in memory, in the order they were first saved.
type MemoryVarianceItemStore struct {
	Items map[string]*VarianceItem
	Order []string
}

var _ VarianceItemStore = (*MemoryVarianceItemStore)(nil)

func (m *MemoryVarianceItemStore) Find(code string) (*VarianceItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceItemStore) Save(item *VarianceItem) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceItemStore) Remove(code string) bool {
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

func (m *MemoryVarianceItemStore) List() []*VarianceItem {
	out := []*VarianceItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceItemStore() VarianceItemStore {
	return &MemoryVarianceItemStore{Items: map[string]*VarianceItem{}, Order: []string{}}
}

// CachedVarianceItemStore serves reads from a short-lived cache in front of another store.
type CachedVarianceItemStore struct {
	Inner  VarianceItemStore
	Cache  *cache.TTLCache[*VarianceItem]
	Hits   int
	Misses int
}

var _ VarianceItemStore = (*CachedVarianceItemStore)(nil)

func (c *CachedVarianceItemStore) Find(code string) (*VarianceItem, bool) {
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

func (c *CachedVarianceItemStore) Save(item *VarianceItem) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceItemStore) List() []*VarianceItem {
	return c.Inner.List()
}

func NewCachedVarianceItemStore(inner VarianceItemStore, ttl int, clockValue clock.Clock) VarianceItemStore {
	return &CachedVarianceItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceItem](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceItemQuery selects variance items. Empty fields match all.
type VarianceItemQuery struct {
	Name         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (v *VarianceItemQuery) Matches(item *VarianceItem) bool {
	if v.Name != "" && text.Normalize(item.Name) != text.Normalize(v.Name) {
		return false
	}
	if item.ListPrice < v.MinListPrice {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceItemQuery) Apply(items []*VarianceItem) []*VarianceItem {
	matched := collections.Filter(items, func(candidate *VarianceItem) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceItems(store VarianceItemStore, query *VarianceItemQuery) []*VarianceItem {
	return query.Apply(store.List())
}

// VarianceItemAdjuster is one step of the variance item calculation.
type VarianceItemAdjuster interface {
	Describe() string
	Adjust(item *VarianceItem, value float64) float64
}

type RoundingVarianceItemAdjuster struct {
	Step float64
}

var _ VarianceItemAdjuster = (*RoundingVarianceItemAdjuster)(nil)

func (r *RoundingVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVarianceItemAdjuster) Adjust(item *VarianceItem, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentVarianceItemAdjuster struct {
	Percent float64
}

var _ VarianceItemAdjuster = (*PercentVarianceItemAdjuster)(nil)

func (p *PercentVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceItemAdjuster) Adjust(item *VarianceItem, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedVarianceItemAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceItemAdjuster = (*FlaggedVarianceItemAdjuster)(nil)

func (f *FlaggedVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceItemAdjuster) Adjust(item *VarianceItem, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// VarianceItemEngine runs the variance item steps in order and keeps a trace of each.
type VarianceItemEngine struct {
	Steps   []VarianceItemAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceItemEngine) Evaluate(item *VarianceItem) float64 {
	current := item.WeightedVolume()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceItemEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceItemEngine) EvaluateAll(items []*VarianceItem) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Evaluate(item)
	}
	return results
}

func DefaultVarianceItemEngine(flagsValue *flags.Registry) *VarianceItemEngine {
	return &VarianceItemEngine{
		Steps: []VarianceItemAdjuster{
			&RoundingVarianceItemAdjuster{Step: 1.0},
			&PercentVarianceItemAdjuster{Percent: 4.1},
			&FlaggedVarianceItemAdjuster{Flags: flagsValue, Flag: "variance-item-weighted", Percent: -6.5},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 91850.3,
	}
}

// VarianceItemView how screens and exports show a variance item.
type VarianceItemView struct {
	Code             string
	NameText         string
	ListPrice        string
	Version          string
	MarginRate       string
	Threshold        string
	Retries          string
	DiscountRateText string
	Title            string
	ContactEmailText string
	StatusLabel      string
}

func ToVarianceItemView(item *VarianceItem) *VarianceItemView {
	return &VarianceItemView{
		Code:             item.Code,
		NameText:         text.Truncate(item.Name, 120),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Version:          strconv.Itoa(item.Version),
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Retries:          strconv.Itoa(item.Retries),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Title:            text.Truncate(item.Title, 120),
		ContactEmailText: text.Truncate(item.ContactEmail, 120),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceItemViews(items []*VarianceItem) []*VarianceItemView {
	views := []*VarianceItemView{}
	for _, item := range items {
		views = append(views, ToVarianceItemView(item))
	}
	return views
}

func SumVarianceItemView(view *VarianceItemView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedListPrice + float64(parsedVersion) + parsedMarginRate, nil
}

// VarianceItemDesk moves variance items through their life cycle and keeps a journal of what it did.
type VarianceItemDesk struct {
	Store     VarianceItemStore
	Validator *VarianceItemValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceItemEngine
}

func (v *VarianceItemDesk) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceItemDesk) Submit(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance item %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceItemStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (v *VarianceItemDesk) Retire(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance item %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceItemStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (v *VarianceItemDesk) Estimate(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance item %v not found", code)
	}
	result := v.Engine.Evaluate(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceItemDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceItemDesk(store VarianceItemStore, clockValue clock.Clock, flagsValue *flags.Registry) *VarianceItemDesk {
	return &VarianceItemDesk{
		Store:     store,
		Validator: DefaultVarianceItemValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceItemEngine(flagsValue),
	}
}

func VarianceItemWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func VarianceItemBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
