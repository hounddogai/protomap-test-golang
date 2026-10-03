package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketQuotaStatus where a basket quota is in its life cycle.
type BasketQuotaStatus string

const (
	BasketQuotaStatusOpen     BasketQuotaStatus = "open"
	BasketQuotaStatusInReview BasketQuotaStatus = "in_review"
	BasketQuotaStatusResolved BasketQuotaStatus = "resolved"
	BasketQuotaStatusReopened BasketQuotaStatus = "reopened"
	BasketQuotaStatusArchived BasketQuotaStatus = "archived"
)

// BasketQuota is a basket quota as the basket team keeps it.
type BasketQuota struct {
	Code      string
	Title     string
	Version   int
	UpdatedAt int
	Quantity  int
	Archived  bool
	GraceDays int
	Aisle     string
	Notes     string
	Status    BasketQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketQuota) IsTerminal() bool {
	switch b.Status {
	case BasketQuotaStatusArchived:
		return true
	}
	return false
}

func (b *BasketQuota) CanMoveTo(next BasketQuotaStatus) bool {
	switch b.Status {
	case BasketQuotaStatusOpen:
		switch next {
		case BasketQuotaStatusInReview:
			return true
		}
		return false
	case BasketQuotaStatusInReview:
		return next == BasketQuotaStatusResolved
	case BasketQuotaStatusResolved:
		switch next {
		case BasketQuotaStatusReopened, BasketQuotaStatusArchived:
			return true
		}
		return false
	case BasketQuotaStatusReopened:
		return next == BasketQuotaStatusArchived
	}
	return false
}

func (b *BasketQuota) MoveTo(next BasketQuotaStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket quota %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	b.Version += 1
	return nil
}

func (b *BasketQuota) Label() string {
	return fmt.Sprintf("%v %v", "basket quota", b.Code)
}

func (b *BasketQuota) AdjustedExposure() float64 {
	return math.Round((float64(b.Version)+float64(b.Quantity))*100) / 100
}

func (b *BasketQuota) Copy() *BasketQuota {
	return &BasketQuota{
		Code:      b.Code,
		Title:     b.Title,
		Version:   b.Version,
		UpdatedAt: b.UpdatedAt,
		Quantity:  b.Quantity,
		Archived:  b.Archived,
		GraceDays: b.GraceDays,
		Aisle:     b.Aisle,
		Notes:     b.Notes,
		Status:    b.Status,
	}
}

func (b *BasketQuota) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBasketQuota starts a basket quota in status open.
func NewBasketQuota(code string, title string) *BasketQuota {
	return &BasketQuota{
		Code:      code,
		Title:     title,
		Version:   0,
		UpdatedAt: 0,
		Quantity:  0,
		Archived:  false,
		GraceDays: 0,
		Aisle:     "",
		Notes:     "",
		Status:    BasketQuotaStatusOpen,
	}
}

// BasketQuotaRule is a rule a basket quota must pass. Check returns its problems, or none.
type BasketQuotaRule interface {
	Check(item *BasketQuota) []string
}

type BasketQuotaRequiredCodeRule struct {
	Message string
}

var _ BasketQuotaRule = (*BasketQuotaRequiredCodeRule)(nil)

func (b *BasketQuotaRequiredCodeRule) Check(item *BasketQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketQuotaRequiredNotesRule struct {
	Message string
}

var _ BasketQuotaRule = (*BasketQuotaRequiredNotesRule)(nil)

func (b *BasketQuotaRequiredNotesRule) Check(item *BasketQuota) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketQuotaRequiredTitleRule struct {
	Message string
}

var _ BasketQuotaRule = (*BasketQuotaRequiredTitleRule)(nil)

func (b *BasketQuotaRequiredTitleRule) Check(item *BasketQuota) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketQuotaValidator runs every rule of a basket quota.
type BasketQuotaValidator struct {
	Rules []BasketQuotaRule
}

func (b *BasketQuotaValidator) Validate(item *BasketQuota) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketQuotaValidator) RequireValid(item *BasketQuota) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketQuotaValidator) ValidateAll(items []*BasketQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketQuotaValidator() *BasketQuotaValidator {
	return &BasketQuotaValidator{
		Rules: []BasketQuotaRule{
			&BasketQuotaRequiredCodeRule{Message: "basket quota needs an entry"},
			&BasketQuotaRequiredNotesRule{Message: "basket quota needs an entry"},
			&BasketQuotaRequiredTitleRule{Message: "basket quota needs this field"},
		},
	}
}

// BasketQuotaStore keeps basket quotas by code.
type BasketQuotaStore interface {
	Find(code string) (*BasketQuota, bool)
	Save(item *BasketQuota)
	Remove(code string) bool
	List() []*BasketQuota
}

// MemoryBasketQuotaStore keeps records in memory, in the order they were first saved.
type MemoryBasketQuotaStore struct {
	Items map[string]*BasketQuota
	Order []string
}

var _ BasketQuotaStore = (*MemoryBasketQuotaStore)(nil)

func (m *MemoryBasketQuotaStore) Find(code string) (*BasketQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketQuotaStore) Save(item *BasketQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketQuotaStore) Remove(code string) bool {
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

func (m *MemoryBasketQuotaStore) List() []*BasketQuota {
	out := []*BasketQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketQuotaStore() BasketQuotaStore {
	return &MemoryBasketQuotaStore{Items: map[string]*BasketQuota{}, Order: []string{}}
}

// CachedBasketQuotaStore serves reads from a short-lived cache in front of another store.
type CachedBasketQuotaStore struct {
	Inner  BasketQuotaStore
	Cache  *cache.TTLCache[*BasketQuota]
	Hits   int
	Misses int
}

var _ BasketQuotaStore = (*CachedBasketQuotaStore)(nil)

func (c *CachedBasketQuotaStore) Find(code string) (*BasketQuota, bool) {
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

func (c *CachedBasketQuotaStore) Save(item *BasketQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketQuotaStore) List() []*BasketQuota {
	return c.Inner.List()
}

func NewCachedBasketQuotaStore(inner BasketQuotaStore, ttl int, clockValue clock.Clock) BasketQuotaStore {
	return &CachedBasketQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketQuota](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketQuotaQuery selects basket quotas. Empty fields match all.
type BasketQuotaQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (b *BasketQuotaQuery) Matches(item *BasketQuota) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.Version < b.MinVersion {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketQuotaQuery) Apply(items []*BasketQuota) []*BasketQuota {
	matched := collections.Filter(items, func(candidate *BasketQuota) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketQuotas(store BasketQuotaStore, query *BasketQuotaQuery) []*BasketQuota {
	return query.Apply(store.List())
}

// BasketQuotaService moves basket quotas through their life cycle and keeps a journal of what it did.
type BasketQuotaService struct {
	Store     BasketQuotaStore
	Validator *BasketQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BasketQuotaService) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketQuotaService) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket quota %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketQuotaStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BasketQuotaService) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket quota %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketQuotaStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BasketQuotaService) Audit(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketQuotaService(store BasketQuotaStore, clockValue clock.Clock) *BasketQuotaService {
	return &BasketQuotaService{
		Store:     store,
		Validator: DefaultBasketQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func BasketQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyBasketQuota names the band a basket quota score falls in.
func ClassifyBasketQuota(score float64) string {
	if score < 43.8 {
		return "minimal"
	}
	if score < 93.3 {
		return "critical"
	}
	return "medium"
}

// NormalizeBasketQuotaCode puts a basket quota code in its canonical BQ- form.
func NormalizeBasketQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BQ-") {
		return clean
	}
	return fmt.Sprintf("BQ-%v", strings.ReplaceAll(clean, " ", "-"))
}
