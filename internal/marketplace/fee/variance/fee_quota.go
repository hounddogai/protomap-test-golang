package variance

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

// FeeQuotaStatus where a fee quota is in its life cycle.
type FeeQuotaStatus string

const (
	FeeQuotaStatusIdle     FeeQuotaStatus = "idle"
	FeeQuotaStatusWarming  FeeQuotaStatus = "warming"
	FeeQuotaStatusReady    FeeQuotaStatus = "ready"
	FeeQuotaStatusDraining FeeQuotaStatus = "draining"
	FeeQuotaStatusStopped  FeeQuotaStatus = "stopped"
)

// FeeQuota is the record of a fee quota and its current status.
type FeeQuota struct {
	Code        string
	Name        string
	BasketSize  int
	Reviewer    string
	Description string
	ShelfCode   string
	Maximum     float64
	Category    string
	Unit        string
	Status      FeeQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeQuota) IsTerminal() bool {
	switch f.Status {
	case FeeQuotaStatusStopped:
		return true
	}
	return false
}

func (f *FeeQuota) CanMoveTo(next FeeQuotaStatus) bool {
	switch f.Status {
	case FeeQuotaStatusIdle:
		return next == FeeQuotaStatusWarming || next == FeeQuotaStatusDraining
	case FeeQuotaStatusWarming:
		switch next {
		case FeeQuotaStatusReady, FeeQuotaStatusDraining:
			return true
		}
		return false
	case FeeQuotaStatusReady:
		switch next {
		case FeeQuotaStatusStopped:
			return true
		}
		return false
	case FeeQuotaStatusDraining:
		switch next {
		case FeeQuotaStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FeeQuota) MoveTo(next FeeQuotaStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee quota %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeQuota) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FeeQuota) NetExposure() float64 {
	return math.Round((float64(f.BasketSize)-f.Maximum)*100) / 100
}

func (f *FeeQuota) Copy() *FeeQuota {
	return &FeeQuota{
		Code:        f.Code,
		Name:        f.Name,
		BasketSize:  f.BasketSize,
		Reviewer:    f.Reviewer,
		Description: f.Description,
		ShelfCode:   f.ShelfCode,
		Maximum:     f.Maximum,
		Category:    f.Category,
		Unit:        f.Unit,
		Status:      f.Status,
	}
}

func (f *FeeQuota) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewFeeQuota starts a fee quota in status idle.
func NewFeeQuota(code string, name string) *FeeQuota {
	return &FeeQuota{
		Code:        code,
		Name:        name,
		BasketSize:  0,
		Reviewer:    "",
		Description: "",
		ShelfCode:   "",
		Maximum:     0.0,
		Category:    "",
		Unit:        "",
		Status:      FeeQuotaStatusIdle,
	}
}

// FeeQuotaRule is a rule a fee quota must pass. Check returns its problems, or none.
type FeeQuotaRule interface {
	Check(item *FeeQuota) []string
}

type FeeQuotaRequiredReviewerRule struct {
	Message string
}

var _ FeeQuotaRule = (*FeeQuotaRequiredReviewerRule)(nil)

func (f *FeeQuotaRequiredReviewerRule) Check(item *FeeQuota) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeQuotaRequiredDescriptionRule struct {
	Message string
}

var _ FeeQuotaRule = (*FeeQuotaRequiredDescriptionRule)(nil)

func (f *FeeQuotaRequiredDescriptionRule) Check(item *FeeQuota) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeQuotaAllowedUnitRule struct {
	Allowed []string
}

var _ FeeQuotaRule = (*FeeQuotaAllowedUnitRule)(nil)

func (f *FeeQuotaAllowedUnitRule) Check(item *FeeQuota) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is above maximum", item.Unit)}
	}
	return []string{}
}

// FeeQuotaValidator runs every rule of a fee quota.
type FeeQuotaValidator struct {
	Rules []FeeQuotaRule
}

func (f *FeeQuotaValidator) Validate(item *FeeQuota) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeQuotaValidator) RequireValid(item *FeeQuota) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeQuotaValidator) ValidateAll(items []*FeeQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeQuotaValidator() *FeeQuotaValidator {
	return &FeeQuotaValidator{
		Rules: []FeeQuotaRule{
			&FeeQuotaRequiredReviewerRule{Message: "fee quota needs a value"},
			&FeeQuotaRequiredDescriptionRule{Message: "fee quota needs this field"},
			&FeeQuotaAllowedUnitRule{Allowed: []string{"default", "weighted"}},
		},
	}
}

// FeeQuotaStore keeps fee quotas by code.
type FeeQuotaStore interface {
	Find(code string) (*FeeQuota, bool)
	Save(item *FeeQuota)
	Remove(code string) bool
	List() []*FeeQuota
}

// MemoryFeeQuotaStore keeps records in memory, in the order they were first saved.
type MemoryFeeQuotaStore struct {
	Items map[string]*FeeQuota
	Order []string
}

var _ FeeQuotaStore = (*MemoryFeeQuotaStore)(nil)

func (m *MemoryFeeQuotaStore) Find(code string) (*FeeQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeQuotaStore) Save(item *FeeQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeQuotaStore) Remove(code string) bool {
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

func (m *MemoryFeeQuotaStore) List() []*FeeQuota {
	out := []*FeeQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeQuotaStore() FeeQuotaStore {
	return &MemoryFeeQuotaStore{Items: map[string]*FeeQuota{}, Order: []string{}}
}

// CachedFeeQuotaStore serves reads from a short-lived cache in front of another store.
type CachedFeeQuotaStore struct {
	Inner  FeeQuotaStore
	Cache  *cache.TTLCache[*FeeQuota]
	Hits   int
	Misses int
}

var _ FeeQuotaStore = (*CachedFeeQuotaStore)(nil)

func (c *CachedFeeQuotaStore) Find(code string) (*FeeQuota, bool) {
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

func (c *CachedFeeQuotaStore) Save(item *FeeQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeQuotaStore) List() []*FeeQuota {
	return c.Inner.List()
}

func NewCachedFeeQuotaStore(inner FeeQuotaStore, ttl int, clockValue clock.Clock) FeeQuotaStore {
	return &CachedFeeQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeQuota](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeQuotaQuery selects fee quotas. Empty fields match all.
type FeeQuotaQuery struct {
	Category      string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (f *FeeQuotaQuery) Matches(item *FeeQuota) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.BasketSize < f.MinBasketSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeQuotaQuery) Apply(items []*FeeQuota) []*FeeQuota {
	matched := collections.Filter(items, func(candidate *FeeQuota) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeQuotas(store FeeQuotaStore, query *FeeQuotaQuery) []*FeeQuota {
	return query.Apply(store.List())
}

// FeeQuotaView how screens and exports show a fee quota.
type FeeQuotaView struct {
	Code            string
	NameText        string
	BasketSize      string
	Reviewer        string
	DescriptionText string
	ShelfCode       string
	Maximum         string
	Category        string
	UnitText        string
	StatusLabel     string
}

func ToFeeQuotaView(item *FeeQuota) *FeeQuotaView {
	return &FeeQuotaView{
		Code:            item.Code,
		NameText:        item.Name,
		BasketSize:      strconv.Itoa(item.BasketSize),
		Reviewer:        text.Truncate(item.Reviewer, 64),
		DescriptionText: item.Description,
		ShelfCode:       text.Truncate(item.ShelfCode, 80),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Category:        item.Category,
		UnitText:        item.Unit,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFeeQuotaViews(items []*FeeQuota) []*FeeQuotaView {
	views := []*FeeQuotaView{}
	for _, item := range items {
		views = append(views, ToFeeQuotaView(item))
	}
	return views
}

func SumFeeQuotaView(view *FeeQuotaView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedBasketSize) + parsedMaximum, nil
}

// FeeQuotaBudgetFit counts how many amounts fit in a budget of 78899.0, in order.
func FeeQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78899.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FeeQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyFeeQuota names the band a fee quota score falls in.
func ClassifyFeeQuota(score float64) string {
	if score < 45.1 {
		return "medium"
	}
	if score < 53.6 {
		return "low"
	}
	if score < 68.5 {
		return "critical"
	}
	return "ok"
}
