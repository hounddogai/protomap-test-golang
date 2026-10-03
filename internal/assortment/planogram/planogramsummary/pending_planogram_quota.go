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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingPlanogramQuotaStatus where a pending planogram quota is in its life cycle.
type PendingPlanogramQuotaStatus string

const (
	PendingPlanogramQuotaStatusDraft     PendingPlanogramQuotaStatus = "draft"
	PendingPlanogramQuotaStatusPending   PendingPlanogramQuotaStatus = "pending"
	PendingPlanogramQuotaStatusActive    PendingPlanogramQuotaStatus = "active"
	PendingPlanogramQuotaStatusSuspended PendingPlanogramQuotaStatus = "suspended"
	PendingPlanogramQuotaStatusClosed    PendingPlanogramQuotaStatus = "closed"
)

// PendingPlanogramQuota is a pending planogram quota. Its code is unique within a tenant.
type PendingPlanogramQuota struct {
	Code         string
	Name         string
	ReorderPoint int
	Discount     float64
	Pinned       bool
	Status       PendingPlanogramQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingPlanogramQuota) IsTerminal() bool {
	switch p.Status {
	case PendingPlanogramQuotaStatusClosed:
		return true
	}
	return false
}

func (p *PendingPlanogramQuota) CanMoveTo(next PendingPlanogramQuotaStatus) bool {
	switch p.Status {
	case PendingPlanogramQuotaStatusDraft:
		return next == PendingPlanogramQuotaStatusPending || next == PendingPlanogramQuotaStatusClosed
	case PendingPlanogramQuotaStatusPending:
		switch next {
		case PendingPlanogramQuotaStatusSuspended, PendingPlanogramQuotaStatusClosed:
			return true
		}
		return false
	case PendingPlanogramQuotaStatusActive:
		return next == PendingPlanogramQuotaStatusSuspended || next == PendingPlanogramQuotaStatusClosed
	case PendingPlanogramQuotaStatusSuspended:
		return next == PendingPlanogramQuotaStatusClosed
	}
	return false
}

func (p *PendingPlanogramQuota) MoveTo(next PendingPlanogramQuotaStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending planogram quota %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingPlanogramQuota) Label() string {
	return fmt.Sprintf("%v %v", "pending planogram quota", p.Code)
}

func (p *PendingPlanogramQuota) WeightedVolume() float64 {
	return math.Round((p.Discount-float64(p.ReorderPoint))*100) / 100
}

func (p *PendingPlanogramQuota) Copy() *PendingPlanogramQuota {
	return &PendingPlanogramQuota{
		Code:         p.Code,
		Name:         p.Name,
		ReorderPoint: p.ReorderPoint,
		Discount:     p.Discount,
		Pinned:       p.Pinned,
		Status:       p.Status,
	}
}

func (p *PendingPlanogramQuota) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingPlanogramQuota starts a pending planogram quota in status draft.
func NewPendingPlanogramQuota(code string, name string) *PendingPlanogramQuota {
	return &PendingPlanogramQuota{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Discount:     0.0,
		Pinned:       false,
		Status:       PendingPlanogramQuotaStatusDraft,
	}
}

// PendingPlanogramQuotaRule is a rule a pending planogram quota must pass. Check returns its problems, or
// none.
type PendingPlanogramQuotaRule interface {
	Check(item *PendingPlanogramQuota) []string
}

type PendingPlanogramQuotaRequiredNameRule struct {
	Message string
}

var _ PendingPlanogramQuotaRule = (*PendingPlanogramQuotaRequiredNameRule)(nil)

func (p *PendingPlanogramQuotaRequiredNameRule) Check(item *PendingPlanogramQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingPlanogramQuotaDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PendingPlanogramQuotaRule = (*PendingPlanogramQuotaDiscountRangeRule)(nil)

func (p *PendingPlanogramQuotaDiscountRangeRule) Check(item *PendingPlanogramQuota) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

type PendingPlanogramQuotaReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PendingPlanogramQuotaRule = (*PendingPlanogramQuotaReorderPointRangeRule)(nil)

func (p *PendingPlanogramQuotaReorderPointRangeRule) Check(item *PendingPlanogramQuota) []string {
	value := item.ReorderPoint
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingPlanogramQuotaAllowedNameRule struct {
	Allowed []string
}

var _ PendingPlanogramQuotaRule = (*PendingPlanogramQuotaAllowedNameRule)(nil)

func (p *PendingPlanogramQuotaAllowedNameRule) Check(item *PendingPlanogramQuota) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is duplicated", item.Name)}
	}
	return []string{}
}

type PendingPlanogramQuotaNameLengthRule struct {
	MaxLength int
}

var _ PendingPlanogramQuotaRule = (*PendingPlanogramQuotaNameLengthRule)(nil)

func (p *PendingPlanogramQuotaNameLengthRule) Check(item *PendingPlanogramQuota) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingPlanogramQuotaValidator runs every rule of a pending planogram quota.
type PendingPlanogramQuotaValidator struct {
	Rules []PendingPlanogramQuotaRule
}

func (p *PendingPlanogramQuotaValidator) Validate(item *PendingPlanogramQuota) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingPlanogramQuotaValidator) RequireValid(item *PendingPlanogramQuota) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingPlanogramQuotaValidator) ValidateAll(items []*PendingPlanogramQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingPlanogramQuotaValidator() *PendingPlanogramQuotaValidator {
	return &PendingPlanogramQuotaValidator{
		Rules: []PendingPlanogramQuotaRule{
			&PendingPlanogramQuotaRequiredNameRule{Message: "pending planogram quota needs a value"},
			&PendingPlanogramQuotaDiscountRangeRule{Min: 1.1, Max: 4212.5},
			&PendingPlanogramQuotaReorderPointRangeRule{Min: 32, Max: 255},
			&PendingPlanogramQuotaAllowedNameRule{Allowed: []string{"weighted", "global"}},
			&PendingPlanogramQuotaNameLengthRule{MaxLength: 86400},
		},
	}
}

// PendingPlanogramQuotaStore keeps pending planogram quotas by code.
type PendingPlanogramQuotaStore interface {
	Find(code string) (*PendingPlanogramQuota, bool)
	Save(item *PendingPlanogramQuota)
	Remove(code string) bool
	List() []*PendingPlanogramQuota
}

// MemoryPendingPlanogramQuotaStore keeps records in memory, in the order they were first saved.
type MemoryPendingPlanogramQuotaStore struct {
	Items map[string]*PendingPlanogramQuota
	Order []string
}

var _ PendingPlanogramQuotaStore = (*MemoryPendingPlanogramQuotaStore)(nil)

func (m *MemoryPendingPlanogramQuotaStore) Find(code string) (*PendingPlanogramQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingPlanogramQuotaStore) Save(item *PendingPlanogramQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingPlanogramQuotaStore) Remove(code string) bool {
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

func (m *MemoryPendingPlanogramQuotaStore) List() []*PendingPlanogramQuota {
	out := []*PendingPlanogramQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingPlanogramQuotaStore() PendingPlanogramQuotaStore {
	return &MemoryPendingPlanogramQuotaStore{Items: map[string]*PendingPlanogramQuota{}, Order: []string{}}
}

// CachedPendingPlanogramQuotaStore serves reads from a short-lived cache in front of another store.
type CachedPendingPlanogramQuotaStore struct {
	Inner  PendingPlanogramQuotaStore
	Cache  *cache.TTLCache[*PendingPlanogramQuota]
	Hits   int
	Misses int
}

var _ PendingPlanogramQuotaStore = (*CachedPendingPlanogramQuotaStore)(nil)

func (c *CachedPendingPlanogramQuotaStore) Find(code string) (*PendingPlanogramQuota, bool) {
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

func (c *CachedPendingPlanogramQuotaStore) Save(item *PendingPlanogramQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingPlanogramQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingPlanogramQuotaStore) List() []*PendingPlanogramQuota {
	return c.Inner.List()
}

func NewCachedPendingPlanogramQuotaStore(inner PendingPlanogramQuotaStore, ttl int, clockValue clock.Clock) PendingPlanogramQuotaStore {
	return &CachedPendingPlanogramQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingPlanogramQuota](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingPlanogramQuotaQuery selects pending planogram quotas. Empty fields match all.
type PendingPlanogramQuotaQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (p *PendingPlanogramQuotaQuery) Matches(item *PendingPlanogramQuota) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.ReorderPoint < p.MinReorderPoint {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingPlanogramQuotaQuery) Apply(items []*PendingPlanogramQuota) []*PendingPlanogramQuota {
	matched := collections.Filter(items, func(candidate *PendingPlanogramQuota) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingPlanogramQuotas(store PendingPlanogramQuotaStore, query *PendingPlanogramQuotaQuery) []*PendingPlanogramQuota {
	return query.Apply(store.List())
}

// PendingPlanogramQuotaView how screens and exports show a pending planogram quota.
type PendingPlanogramQuotaView struct {
	CodeText     string
	Name         string
	ReorderPoint string
	DiscountText string
	Pinned       string
	StatusLabel  string
}

func ToPendingPlanogramQuotaView(item *PendingPlanogramQuota) *PendingPlanogramQuotaView {
	return &PendingPlanogramQuotaView{
		CodeText:     text.Truncate(item.Code, 64),
		Name:         item.Name,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingPlanogramQuotaViews(items []*PendingPlanogramQuota) []*PendingPlanogramQuotaView {
	views := []*PendingPlanogramQuotaView{}
	for _, item := range items {
		views = append(views, ToPendingPlanogramQuotaView(item))
	}
	return views
}

func SumPendingPlanogramQuotaView(view *PendingPlanogramQuotaView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedReorderPoint) + parsedDiscount, nil
}

// PendingPlanogramQuotaManager moves pending planogram quotas through their life cycle and keeps a journal of
// what it did.
type PendingPlanogramQuotaManager struct {
	Store     PendingPlanogramQuotaStore
	Validator *PendingPlanogramQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PendingPlanogramQuotaManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingPlanogramQuotaManager) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending planogram quota %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingPlanogramQuotaStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PendingPlanogramQuotaManager) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending planogram quota %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingPlanogramQuotaStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PendingPlanogramQuotaManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingPlanogramQuotaManager(store PendingPlanogramQuotaStore, clockValue clock.Clock) *PendingPlanogramQuotaManager {
	return &PendingPlanogramQuotaManager{
		Store:     store,
		Validator: DefaultPendingPlanogramQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PendingPlanogramQuotaBudgetFit counts how many amounts fit in a budget of 36396.0, in order.
func PendingPlanogramQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36396.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPendingPlanogramQuota names the band a pending planogram quota score falls in.
func ClassifyPendingPlanogramQuota(score float64) string {
	if score < 50.6 {
		return "ok"
	}
	if score < 78.5 {
		return "elevated"
	}
	if score < 89.7 {
		return "low"
	}
	if score < 93.3 {
		return "high"
	}
	return "medium"
}

func PendingPlanogramQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PendingPlanogramQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
