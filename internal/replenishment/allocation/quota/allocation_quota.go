// Package quota holds the allocation quota records of replenishment's allocation work, and the rules, stores,
// and calculations around them.
package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationQuotaStatus where a allocation quota is in its life cycle.
type AllocationQuotaStatus string

const (
	AllocationQuotaStatusDraft     AllocationQuotaStatus = "draft"
	AllocationQuotaStatusPending   AllocationQuotaStatus = "pending"
	AllocationQuotaStatusActive    AllocationQuotaStatus = "active"
	AllocationQuotaStatusSuspended AllocationQuotaStatus = "suspended"
	AllocationQuotaStatusClosed    AllocationQuotaStatus = "closed"
)

// AllocationQuota is the record of a allocation quota and its current status.
type AllocationQuota struct {
	Code       string
	Title      string
	Priority   int
	TaxCode    string
	PackSize   int
	BasketSize int
	Archived   bool
	ExpiresAt  int
	Status     AllocationQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationQuota) IsTerminal() bool {
	switch a.Status {
	case AllocationQuotaStatusClosed:
		return true
	}
	return false
}

func (a *AllocationQuota) CanMoveTo(next AllocationQuotaStatus) bool {
	switch a.Status {
	case AllocationQuotaStatusDraft:
		switch next {
		case AllocationQuotaStatusActive, AllocationQuotaStatusClosed:
			return true
		}
		return false
	case AllocationQuotaStatusPending:
		switch next {
		case AllocationQuotaStatusSuspended:
			return true
		}
		return false
	case AllocationQuotaStatusActive:
		switch next {
		case AllocationQuotaStatusSuspended:
			return true
		}
		return false
	case AllocationQuotaStatusSuspended:
		switch next {
		case AllocationQuotaStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationQuota) MoveTo(next AllocationQuotaStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation quota %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AllocationQuota) Label() string {
	return fmt.Sprintf("%v %v", "allocation quota", a.Code)
}

func (a *AllocationQuota) ProjectedExposure() float64 {
	return math.Round(float64(a.ExpiresAt)*float64(a.BasketSize)*100) / 100
}

func (a *AllocationQuota) Copy() *AllocationQuota {
	return &AllocationQuota{
		Code:       a.Code,
		Title:      a.Title,
		Priority:   a.Priority,
		TaxCode:    a.TaxCode,
		PackSize:   a.PackSize,
		BasketSize: a.BasketSize,
		Archived:   a.Archived,
		ExpiresAt:  a.ExpiresAt,
		Status:     a.Status,
	}
}

func (a *AllocationQuota) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAllocationQuota starts a allocation quota in status draft.
func NewAllocationQuota(code string, title string) *AllocationQuota {
	return &AllocationQuota{
		Code:       code,
		Title:      title,
		Priority:   0,
		TaxCode:    "",
		PackSize:   0,
		BasketSize: 0,
		Archived:   false,
		ExpiresAt:  0,
		Status:     AllocationQuotaStatusDraft,
	}
}

// AllocationQuotaRule is a rule a allocation quota must pass. Check returns its problems, or none.
type AllocationQuotaRule interface {
	Check(item *AllocationQuota) []string
}

type AllocationQuotaCodePrefixRule struct {
	Prefix string
}

var _ AllocationQuotaRule = (*AllocationQuotaCodePrefixRule)(nil)

func (a *AllocationQuotaCodePrefixRule) Check(item *AllocationQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationQuotaArchivedGuardRule struct {
	Limit int
}

var _ AllocationQuotaRule = (*AllocationQuotaArchivedGuardRule)(nil)

func (a *AllocationQuotaArchivedGuardRule) Check(item *AllocationQuota) []string {
	if item.Archived && item.Priority > a.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while archived", item.Priority, a.Limit)}
	}
	return []string{}
}

type AllocationQuotaTaxCodeLengthRule struct {
	MaxLength int
}

var _ AllocationQuotaRule = (*AllocationQuotaTaxCodeLengthRule)(nil)

func (a *AllocationQuotaTaxCodeLengthRule) Check(item *AllocationQuota) []string {
	size := len(item.TaxCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationQuotaRequiredCodeRule struct {
	Message string
}

var _ AllocationQuotaRule = (*AllocationQuotaRequiredCodeRule)(nil)

func (a *AllocationQuotaRequiredCodeRule) Check(item *AllocationQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationQuotaRequiredTaxCodeRule struct {
	Message string
}

var _ AllocationQuotaRule = (*AllocationQuotaRequiredTaxCodeRule)(nil)

func (a *AllocationQuotaRequiredTaxCodeRule) Check(item *AllocationQuota) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationQuotaValidator runs every rule of a allocation quota.
type AllocationQuotaValidator struct {
	Rules []AllocationQuotaRule
}

func (a *AllocationQuotaValidator) Validate(item *AllocationQuota) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationQuotaValidator) RequireValid(item *AllocationQuota) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationQuotaValidator) ValidateAll(items []*AllocationQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationQuotaValidator() *AllocationQuotaValidator {
	return &AllocationQuotaValidator{
		Rules: []AllocationQuotaRule{
			&AllocationQuotaCodePrefixRule{Prefix: "ACM"},
			&AllocationQuotaArchivedGuardRule{Limit: 32},
			&AllocationQuotaTaxCodeLengthRule{MaxLength: 255},
			&AllocationQuotaRequiredCodeRule{Message: "allocation quota needs this field"},
			&AllocationQuotaRequiredTaxCodeRule{Message: "allocation quota needs an entry"},
		},
	}
}

// AllocationQuotaStore keeps allocation quotas by code.
type AllocationQuotaStore interface {
	Find(code string) (*AllocationQuota, bool)
	Save(item *AllocationQuota)
	Remove(code string) bool
	List() []*AllocationQuota
}

// MemoryAllocationQuotaStore keeps records in memory, in the order they were first saved.
type MemoryAllocationQuotaStore struct {
	Items map[string]*AllocationQuota
	Order []string
}

var _ AllocationQuotaStore = (*MemoryAllocationQuotaStore)(nil)

func (m *MemoryAllocationQuotaStore) Find(code string) (*AllocationQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationQuotaStore) Save(item *AllocationQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationQuotaStore) Remove(code string) bool {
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

func (m *MemoryAllocationQuotaStore) List() []*AllocationQuota {
	out := []*AllocationQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationQuotaStore() AllocationQuotaStore {
	return &MemoryAllocationQuotaStore{Items: map[string]*AllocationQuota{}, Order: []string{}}
}

// CachedAllocationQuotaStore serves reads from a short-lived cache in front of another store.
type CachedAllocationQuotaStore struct {
	Inner  AllocationQuotaStore
	Cache  *cache.TTLCache[*AllocationQuota]
	Hits   int
	Misses int
}

var _ AllocationQuotaStore = (*CachedAllocationQuotaStore)(nil)

func (c *CachedAllocationQuotaStore) Find(code string) (*AllocationQuota, bool) {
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

func (c *CachedAllocationQuotaStore) Save(item *AllocationQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationQuotaStore) List() []*AllocationQuota {
	return c.Inner.List()
}

func NewCachedAllocationQuotaStore(inner AllocationQuotaStore, ttl int, clockValue clock.Clock) AllocationQuotaStore {
	return &CachedAllocationQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationQuota](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationQuotaQuery selects allocation quotas. Empty fields match all.
type AllocationQuotaQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (a *AllocationQuotaQuery) Matches(item *AllocationQuota) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.PackSize < a.MinPackSize {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationQuotaQuery) Apply(items []*AllocationQuota) []*AllocationQuota {
	matched := collections.Filter(items, func(candidate *AllocationQuota) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationQuotas(store AllocationQuotaStore, query *AllocationQuotaQuery) []*AllocationQuota {
	return query.Apply(store.List())
}

// AllocationQuotaModifier is one step of the allocation quota calculation.
type AllocationQuotaModifier interface {
	Describe() string
	Adjust(item *AllocationQuota, value float64) float64
}

type FlaggedAllocationQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationQuotaModifier = (*FlaggedAllocationQuotaAdjuster)(nil)

func (f *FlaggedAllocationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationQuotaAdjuster) Adjust(item *AllocationQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapAllocationQuotaAdjuster struct {
	Cap float64
}

var _ AllocationQuotaModifier = (*CapAllocationQuotaAdjuster)(nil)

func (c *CapAllocationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationQuotaAdjuster) Adjust(item *AllocationQuota, value float64) float64 {
	return min(value, c.Cap)
}

type TitleAllocationQuotaAdjuster struct {
	Factors map[string]float64
}

var _ AllocationQuotaModifier = (*TitleAllocationQuotaAdjuster)(nil)

func (taqa *TitleAllocationQuotaAdjuster) Describe() string {
	return "by title"
}

func (taqa *TitleAllocationQuotaAdjuster) Adjust(item *AllocationQuota, value float64) float64 {
	factor, ok := taqa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingAllocationQuotaAdjuster struct {
	Step float64
}

var _ AllocationQuotaModifier = (*RoundingAllocationQuotaAdjuster)(nil)

func (r *RoundingAllocationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationQuotaAdjuster) Adjust(item *AllocationQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentAllocationQuotaAdjuster struct {
	Percent float64
}

var _ AllocationQuotaModifier = (*PercentAllocationQuotaAdjuster)(nil)

func (p *PercentAllocationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationQuotaAdjuster) Adjust(item *AllocationQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type AllocationQuotaPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ AllocationQuotaModifier = (*AllocationQuotaPackSizeOffsetAdjuster)(nil)

func (a *AllocationQuotaPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", a.Weight)
}

func (a *AllocationQuotaPackSizeOffsetAdjuster) Adjust(item *AllocationQuota, value float64) float64 {
	return value + float64(item.PackSize)*a.Weight
}

// AllocationQuotaEngine runs the allocation quota steps in order and keeps a trace of each.
type AllocationQuotaEngine struct {
	Steps   []AllocationQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationQuotaEngine) Evaluate(item *AllocationQuota) float64 {
	current := item.ProjectedExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationQuotaEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationQuotaEngine) EvaluateAll(items []*AllocationQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAllocationQuotaEngine(flagsValue *flags.Registry) *AllocationQuotaEngine {
	return &AllocationQuotaEngine{
		Steps: []AllocationQuotaModifier{
			&FlaggedAllocationQuotaAdjuster{Flags: flagsValue, Flag: "allocation-quota-global", Percent: 3.6},
			&CapAllocationQuotaAdjuster{Cap: 6613.0},
			&TitleAllocationQuotaAdjuster{Factors: map[string]float64{"south": 0.88}},
			&RoundingAllocationQuotaAdjuster{Step: 0.1},
			&PercentAllocationQuotaAdjuster{Percent: 23.8},
			&AllocationQuotaPackSizeOffsetAdjuster{Weight: 1.83},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 42844.9,
	}
}

// AllocationQuotaView how screens and exports show a allocation quota.
type AllocationQuotaView struct {
	CodeText     string
	Title        string
	PriorityText string
	TaxCode      string
	PackSize     string
	BasketSize   string
	Archived     string
	ExpiresAt    string
	StatusLabel  string
}

func ToAllocationQuotaView(item *AllocationQuota) *AllocationQuotaView {
	return &AllocationQuotaView{
		CodeText:     text.Truncate(item.Code, 64),
		Title:        text.Truncate(item.Title, 64),
		PriorityText: strconv.Itoa(item.Priority),
		TaxCode:      text.Truncate(item.TaxCode, 64),
		PackSize:     strconv.Itoa(item.PackSize),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Archived:     fmt.Sprintf("%v", item.Archived),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationQuotaViews(items []*AllocationQuota) []*AllocationQuotaView {
	views := []*AllocationQuotaView{}
	for _, item := range items {
		views = append(views, ToAllocationQuotaView(item))
	}
	return views
}

func SumAllocationQuotaView(view *AllocationQuotaView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedPriority) + float64(parsedPackSize) + float64(parsedBasketSize), nil
}

func MergeAllocationQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// AllocationQuotaBudgetFit counts how many amounts fit in a budget of 7299.0, in order.
func AllocationQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7299.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
