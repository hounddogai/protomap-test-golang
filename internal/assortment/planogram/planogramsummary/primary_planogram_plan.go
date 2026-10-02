package planogramsummary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryPlanogramPlanStatus where a primary planogram plan is in its life cycle.
type PrimaryPlanogramPlanStatus string

const (
	PrimaryPlanogramPlanStatusOpen     PrimaryPlanogramPlanStatus = "open"
	PrimaryPlanogramPlanStatusInReview PrimaryPlanogramPlanStatus = "in_review"
	PrimaryPlanogramPlanStatusResolved PrimaryPlanogramPlanStatus = "resolved"
	PrimaryPlanogramPlanStatusReopened PrimaryPlanogramPlanStatus = "reopened"
	PrimaryPlanogramPlanStatusArchived PrimaryPlanogramPlanStatus = "archived"
)

// PrimaryPlanogramPlan is the record of a primary planogram plan and its current status.
type PrimaryPlanogramPlan struct {
	Code         string
	Label        string
	Score        float64
	Summary      string
	Visible      bool
	Pinned       bool
	Name         string
	Country      string
	ContactEmail string
	Margin       float64
	FloorValue   float64
	Status       PrimaryPlanogramPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPlanogramPlan) IsTerminal() bool {
	switch p.Status {
	case PrimaryPlanogramPlanStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryPlanogramPlan) CanMoveTo(next PrimaryPlanogramPlanStatus) bool {
	switch p.Status {
	case PrimaryPlanogramPlanStatusOpen:
		switch next {
		case PrimaryPlanogramPlanStatusResolved:
			return true
		}
		return false
	case PrimaryPlanogramPlanStatusInReview:
		switch next {
		case PrimaryPlanogramPlanStatusResolved:
			return true
		}
		return false
	case PrimaryPlanogramPlanStatusResolved:
		switch next {
		case PrimaryPlanogramPlanStatusArchived:
			return true
		}
		return false
	case PrimaryPlanogramPlanStatusReopened:
		return next == PrimaryPlanogramPlanStatusArchived
	}
	return false
}

func (p *PrimaryPlanogramPlan) MoveTo(next PrimaryPlanogramPlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary planogram plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryPlanogramPlan) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PrimaryPlanogramPlan) AdjustedTotal() float64 {
	return math.Round(p.FloorValue*p.Score*100) / 100
}

func (p *PrimaryPlanogramPlan) Copy() *PrimaryPlanogramPlan {
	return &PrimaryPlanogramPlan{
		Code:         p.Code,
		Label:        p.Label,
		Score:        p.Score,
		Summary:      p.Summary,
		Visible:      p.Visible,
		Pinned:       p.Pinned,
		Name:         p.Name,
		Country:      p.Country,
		ContactEmail: p.ContactEmail,
		Margin:       p.Margin,
		FloorValue:   p.FloorValue,
		Status:       p.Status,
	}
}

func (p *PrimaryPlanogramPlan) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPrimaryPlanogramPlan starts a primary planogram plan in status open.
func NewPrimaryPlanogramPlan(code string, label string) *PrimaryPlanogramPlan {
	return &PrimaryPlanogramPlan{
		Code:         code,
		Label:        label,
		Score:        0.0,
		Summary:      "",
		Visible:      false,
		Pinned:       false,
		Name:         "",
		Country:      "",
		ContactEmail: "",
		Margin:       0.0,
		FloorValue:   0.0,
		Status:       PrimaryPlanogramPlanStatusOpen,
	}
}

// PrimaryPlanogramPlanRule is a rule a primary planogram plan must pass. Check returns its problems, or none.
type PrimaryPlanogramPlanRule interface {
	Check(item *PrimaryPlanogramPlan) []string
}

type PrimaryPlanogramPlanSummaryLengthRule struct {
	MaxLength int
}

var _ PrimaryPlanogramPlanRule = (*PrimaryPlanogramPlanSummaryLengthRule)(nil)

func (p *PrimaryPlanogramPlanSummaryLengthRule) Check(item *PrimaryPlanogramPlan) []string {
	size := len(item.Summary)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPlanogramPlanCodePrefixRule struct {
	Prefix string
}

var _ PrimaryPlanogramPlanRule = (*PrimaryPlanogramPlanCodePrefixRule)(nil)

func (p *PrimaryPlanogramPlanCodePrefixRule) Check(item *PrimaryPlanogramPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryPlanogramPlanRequiredNameRule struct {
	Message string
}

var _ PrimaryPlanogramPlanRule = (*PrimaryPlanogramPlanRequiredNameRule)(nil)

func (p *PrimaryPlanogramPlanRequiredNameRule) Check(item *PrimaryPlanogramPlan) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPlanogramPlanRequiredSummaryRule struct {
	Message string
}

var _ PrimaryPlanogramPlanRule = (*PrimaryPlanogramPlanRequiredSummaryRule)(nil)

func (p *PrimaryPlanogramPlanRequiredSummaryRule) Check(item *PrimaryPlanogramPlan) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryPlanogramPlanValidator runs every rule of a primary planogram plan.
type PrimaryPlanogramPlanValidator struct {
	Rules []PrimaryPlanogramPlanRule
}

func (p *PrimaryPlanogramPlanValidator) Validate(item *PrimaryPlanogramPlan) []string {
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

func (p *PrimaryPlanogramPlanValidator) RequireValid(item *PrimaryPlanogramPlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryPlanogramPlanValidator) ValidateAll(items []*PrimaryPlanogramPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryPlanogramPlanValidator() *PrimaryPlanogramPlanValidator {
	return &PrimaryPlanogramPlanValidator{
		Rules: []PrimaryPlanogramPlanRule{
			&PrimaryPlanogramPlanSummaryLengthRule{MaxLength: 64},
			&PrimaryPlanogramPlanCodePrefixRule{Prefix: "OPS"},
			&PrimaryPlanogramPlanRequiredNameRule{Message: "primary planogram plan needs a value"},
			&PrimaryPlanogramPlanRequiredSummaryRule{Message: "primary planogram plan needs a value"},
		},
	}
}

// PrimaryPlanogramPlanStore keeps primary planogram plans by code.
type PrimaryPlanogramPlanStore interface {
	Find(code string) (*PrimaryPlanogramPlan, bool)
	Save(item *PrimaryPlanogramPlan)
	Remove(code string) bool
	List() []*PrimaryPlanogramPlan
}

// MemoryPrimaryPlanogramPlanStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryPlanogramPlanStore struct {
	Items map[string]*PrimaryPlanogramPlan
	Order []string
}

var _ PrimaryPlanogramPlanStore = (*MemoryPrimaryPlanogramPlanStore)(nil)

func (m *MemoryPrimaryPlanogramPlanStore) Find(code string) (*PrimaryPlanogramPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryPlanogramPlanStore) Save(item *PrimaryPlanogramPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryPlanogramPlanStore) Remove(code string) bool {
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

func (m *MemoryPrimaryPlanogramPlanStore) List() []*PrimaryPlanogramPlan {
	out := []*PrimaryPlanogramPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryPlanogramPlanStore() PrimaryPlanogramPlanStore {
	return &MemoryPrimaryPlanogramPlanStore{Items: map[string]*PrimaryPlanogramPlan{}, Order: []string{}}
}

// CachedPrimaryPlanogramPlanStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryPlanogramPlanStore struct {
	Inner  PrimaryPlanogramPlanStore
	Cache  *cache.TTLCache[*PrimaryPlanogramPlan]
	Hits   int
	Misses int
}

var _ PrimaryPlanogramPlanStore = (*CachedPrimaryPlanogramPlanStore)(nil)

func (c *CachedPrimaryPlanogramPlanStore) Find(code string) (*PrimaryPlanogramPlan, bool) {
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

func (c *CachedPrimaryPlanogramPlanStore) Save(item *PrimaryPlanogramPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryPlanogramPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryPlanogramPlanStore) List() []*PrimaryPlanogramPlan {
	return c.Inner.List()
}

func NewCachedPrimaryPlanogramPlanStore(inner PrimaryPlanogramPlanStore, ttl int, clockValue clock.Clock) PrimaryPlanogramPlanStore {
	return &CachedPrimaryPlanogramPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryPlanogramPlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryPlanogramPlanQuery selects primary planogram plans. Empty fields match all.
type PrimaryPlanogramPlanQuery struct {
	Country       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (p *PrimaryPlanogramPlanQuery) Matches(item *PrimaryPlanogramPlan) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.FloorValue < p.MinFloorValue {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryPlanogramPlanQuery) Apply(items []*PrimaryPlanogramPlan) []*PrimaryPlanogramPlan {
	matched := collections.Filter(items, func(candidate *PrimaryPlanogramPlan) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryPlanogramPlans(store PrimaryPlanogramPlanStore, query *PrimaryPlanogramPlanQuery) []*PrimaryPlanogramPlan {
	return query.Apply(store.List())
}

// PrimaryPlanogramPlanView how screens and exports show a primary planogram plan.
type PrimaryPlanogramPlanView struct {
	Code             string
	Label            string
	Score            string
	Summary          string
	Visible          string
	Pinned           string
	NameText         string
	Country          string
	ContactEmailText string
	MarginText       string
	FloorValueText   string
	StatusLabel      string
}

func ToPrimaryPlanogramPlanView(item *PrimaryPlanogramPlan) *PrimaryPlanogramPlanView {
	return &PrimaryPlanogramPlanView{
		Code:             item.Code,
		Label:            item.Label,
		Score:            strconv.FormatFloat(item.Score, 'f', 2, 64),
		Summary:          item.Summary,
		Visible:          fmt.Sprintf("%v", item.Visible),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		NameText:         text.Truncate(item.Name, 120),
		Country:          item.Country,
		ContactEmailText: text.Truncate(item.ContactEmail, 120),
		MarginText:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryPlanogramPlanViews(items []*PrimaryPlanogramPlan) []*PrimaryPlanogramPlanView {
	views := []*PrimaryPlanogramPlanView{}
	for _, item := range items {
		views = append(views, ToPrimaryPlanogramPlanView(item))
	}
	return views
}

func SumPrimaryPlanogramPlanView(view *PrimaryPlanogramPlanView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedScore + parsedMargin + parsedFloorValue, nil
}

// ProbePrimaryPlanogramPlan runs the default retry policy against a probe that succeeds late.
func ProbePrimaryPlanogramPlan() int {
	policy := retry.DefaultPolicy("primary-planogram-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PrimaryPlanogramPlanBudgetFit counts how many amounts fit in a budget of 22255.0, in order.
func PrimaryPlanogramPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22255.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryPlanogramPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
