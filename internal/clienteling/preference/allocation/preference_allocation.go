// Package allocation holds the preference allocation records of clienteling's preference work, and the rules,
// stores, and calculations around them.
package allocation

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

// PreferenceAllocationStatus where a preference allocation is in its life cycle.
type PreferenceAllocationStatus string

const (
	PreferenceAllocationStatusPlanned    PreferenceAllocationStatus = "planned"
	PreferenceAllocationStatusScheduled  PreferenceAllocationStatus = "scheduled"
	PreferenceAllocationStatusInProgress PreferenceAllocationStatus = "in_progress"
	PreferenceAllocationStatusCompleted  PreferenceAllocationStatus = "completed"
	PreferenceAllocationStatusCancelled  PreferenceAllocationStatus = "cancelled"
)

// PreferenceAllocation is a preference allocation as the preference team keeps it.
type PreferenceAllocation struct {
	Code            string
	Label           string
	Cost            float64
	LeadTimeDays    int
	Score           float64
	Currency        string
	Threshold       float64
	DurationMinutes int
	Minimum         float64
	PromoCode       string
	Visible         bool
	Status          PreferenceAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceAllocation) IsTerminal() bool {
	switch p.Status {
	case PreferenceAllocationStatusCancelled:
		return true
	}
	return false
}

func (p *PreferenceAllocation) CanMoveTo(next PreferenceAllocationStatus) bool {
	switch p.Status {
	case PreferenceAllocationStatusPlanned:
		switch next {
		case PreferenceAllocationStatusScheduled, PreferenceAllocationStatusInProgress:
			return true
		}
		return false
	case PreferenceAllocationStatusScheduled:
		return next == PreferenceAllocationStatusCompleted || next == PreferenceAllocationStatusCancelled
	case PreferenceAllocationStatusInProgress:
		switch next {
		case PreferenceAllocationStatusCompleted, PreferenceAllocationStatusCancelled:
			return true
		}
		return false
	case PreferenceAllocationStatusCompleted:
		switch next {
		case PreferenceAllocationStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceAllocation) MoveTo(next PreferenceAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PreferenceAllocation) NetVolume() float64 {
	return math.Round((float64(p.DurationMinutes)-p.Cost)*100) / 100
}

func (p *PreferenceAllocation) Copy() *PreferenceAllocation {
	return &PreferenceAllocation{
		Code:            p.Code,
		Label:           p.Label,
		Cost:            p.Cost,
		LeadTimeDays:    p.LeadTimeDays,
		Score:           p.Score,
		Currency:        p.Currency,
		Threshold:       p.Threshold,
		DurationMinutes: p.DurationMinutes,
		Minimum:         p.Minimum,
		PromoCode:       p.PromoCode,
		Visible:         p.Visible,
		Status:          p.Status,
	}
}

func (p *PreferenceAllocation) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPreferenceAllocation starts a preference allocation in status planned.
func NewPreferenceAllocation(code string, label string) *PreferenceAllocation {
	return &PreferenceAllocation{
		Code:            code,
		Label:           label,
		Cost:            0.0,
		LeadTimeDays:    0,
		Score:           0.0,
		Currency:        "",
		Threshold:       0.0,
		DurationMinutes: 0,
		Minimum:         0.0,
		PromoCode:       "",
		Visible:         false,
		Status:          PreferenceAllocationStatusPlanned,
	}
}

// PreferenceAllocationRule is a rule a preference allocation must pass. Check returns its problems, or none.
type PreferenceAllocationRule interface {
	Check(item *PreferenceAllocation) []string
}

type PreferenceAllocationRequiredCurrencyRule struct {
	Message string
}

var _ PreferenceAllocationRule = (*PreferenceAllocationRequiredCurrencyRule)(nil)

func (p *PreferenceAllocationRequiredCurrencyRule) Check(item *PreferenceAllocation) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceAllocationPromoCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceAllocationRule = (*PreferenceAllocationPromoCodeLengthRule)(nil)

func (p *PreferenceAllocationPromoCodeLengthRule) Check(item *PreferenceAllocation) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceAllocationLabelLengthRule struct {
	MaxLength int
}

var _ PreferenceAllocationRule = (*PreferenceAllocationLabelLengthRule)(nil)

func (p *PreferenceAllocationLabelLengthRule) Check(item *PreferenceAllocation) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceAllocationValidator runs every rule of a preference allocation.
type PreferenceAllocationValidator struct {
	Rules []PreferenceAllocationRule
}

func (p *PreferenceAllocationValidator) Validate(item *PreferenceAllocation) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PreferenceAllocationValidator) RequireValid(item *PreferenceAllocation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceAllocationValidator) ValidateAll(items []*PreferenceAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceAllocationValidator() *PreferenceAllocationValidator {
	return &PreferenceAllocationValidator{
		Rules: []PreferenceAllocationRule{
			&PreferenceAllocationRequiredCurrencyRule{Message: "preference allocation needs this field"},
			&PreferenceAllocationPromoCodeLengthRule{MaxLength: 32},
			&PreferenceAllocationLabelLengthRule{MaxLength: 1000},
		},
	}
}

// PreferenceAllocationStore keeps preference allocations by code.
type PreferenceAllocationStore interface {
	Find(code string) (*PreferenceAllocation, bool)
	Save(item *PreferenceAllocation)
	Remove(code string) bool
	List() []*PreferenceAllocation
}

// MemoryPreferenceAllocationStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceAllocationStore struct {
	Items map[string]*PreferenceAllocation
	Order []string
}

var _ PreferenceAllocationStore = (*MemoryPreferenceAllocationStore)(nil)

func (m *MemoryPreferenceAllocationStore) Find(code string) (*PreferenceAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceAllocationStore) Save(item *PreferenceAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceAllocationStore) Remove(code string) bool {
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

func (m *MemoryPreferenceAllocationStore) List() []*PreferenceAllocation {
	out := []*PreferenceAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceAllocationStore() PreferenceAllocationStore {
	return &MemoryPreferenceAllocationStore{Items: map[string]*PreferenceAllocation{}, Order: []string{}}
}

// CachedPreferenceAllocationStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceAllocationStore struct {
	Inner  PreferenceAllocationStore
	Cache  *cache.TTLCache[*PreferenceAllocation]
	Hits   int
	Misses int
}

var _ PreferenceAllocationStore = (*CachedPreferenceAllocationStore)(nil)

func (c *CachedPreferenceAllocationStore) Find(code string) (*PreferenceAllocation, bool) {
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

func (c *CachedPreferenceAllocationStore) Save(item *PreferenceAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceAllocationStore) List() []*PreferenceAllocation {
	return c.Inner.List()
}

func NewCachedPreferenceAllocationStore(inner PreferenceAllocationStore, ttl int, clockValue clock.Clock) PreferenceAllocationStore {
	return &CachedPreferenceAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceAllocationQuery selects preference allocations. Empty fields match all.
type PreferenceAllocationQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (p *PreferenceAllocationQuery) Matches(item *PreferenceAllocation) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.LeadTimeDays < p.MinLeadTimeDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceAllocationQuery) Apply(items []*PreferenceAllocation) []*PreferenceAllocation {
	matched := collections.Filter(items, func(candidate *PreferenceAllocation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceAllocations(store PreferenceAllocationStore, query *PreferenceAllocationQuery) []*PreferenceAllocation {
	return query.Apply(store.List())
}

// PreferenceAllocationView how screens and exports show a preference allocation.
type PreferenceAllocationView struct {
	CodeText            string
	LabelText           string
	Cost                string
	LeadTimeDaysText    string
	ScoreText           string
	Currency            string
	Threshold           string
	DurationMinutesText string
	MinimumText         string
	PromoCodeText       string
	Visible             string
	StatusLabel         string
}

func ToPreferenceAllocationView(item *PreferenceAllocation) *PreferenceAllocationView {
	return &PreferenceAllocationView{
		CodeText:            text.Truncate(item.Code, 80),
		LabelText:           item.Label,
		Cost:                strconv.FormatFloat(item.Cost, 'f', 2, 64),
		LeadTimeDaysText:    strconv.Itoa(item.LeadTimeDays),
		ScoreText:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		Currency:            text.Truncate(item.Currency, 120),
		Threshold:           strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		MinimumText:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		PromoCodeText:       item.PromoCode,
		Visible:             fmt.Sprintf("%v", item.Visible),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceAllocationViews(items []*PreferenceAllocation) []*PreferenceAllocationView {
	views := []*PreferenceAllocationView{}
	for _, item := range items {
		views = append(views, ToPreferenceAllocationView(item))
	}
	return views
}

func SumPreferenceAllocationView(view *PreferenceAllocationView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedCost + float64(parsedLeadTimeDays) + parsedScore, nil
}

// PreferenceAllocationReport totals of preference allocations by label.
type PreferenceAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceAllocationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPreferenceAllocationReport(title string, items []*PreferenceAllocation, clockValue clock.Clock) *PreferenceAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &PreferenceAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizePreferenceAllocationCode puts a preference allocation code in its canonical PA- form.
func NormalizePreferenceAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PA-") {
		return clean
	}
	return fmt.Sprintf("PA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPreferenceAllocation names the band a preference allocation score falls in.
func ClassifyPreferenceAllocation(score float64) string {
	if score < 19.7 {
		return "elevated"
	}
	if score < 30.9 {
		return "watch"
	}
	return "high"
}

func PreferenceAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
