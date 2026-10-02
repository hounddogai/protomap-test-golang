// Package quota holds the handover quota records of storeops's handover work, and the rules, stores, and
// calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverQuotaStatus where a handover quota is in its life cycle.
type HandoverQuotaStatus string

const (
	HandoverQuotaStatusPlanned    HandoverQuotaStatus = "planned"
	HandoverQuotaStatusScheduled  HandoverQuotaStatus = "scheduled"
	HandoverQuotaStatusInProgress HandoverQuotaStatus = "in_progress"
	HandoverQuotaStatusCompleted  HandoverQuotaStatus = "completed"
	HandoverQuotaStatusCancelled  HandoverQuotaStatus = "cancelled"
)

// HandoverQuota is a handover quota. Its code is unique within a tenant.
type HandoverQuota struct {
	Code      string
	Name      string
	CreatedAt int
	Budget    float64
	Notes     string
	Status    HandoverQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverQuota) IsTerminal() bool {
	switch h.Status {
	case HandoverQuotaStatusCancelled:
		return true
	}
	return false
}

func (h *HandoverQuota) CanMoveTo(next HandoverQuotaStatus) bool {
	switch h.Status {
	case HandoverQuotaStatusPlanned:
		return next == HandoverQuotaStatusInProgress
	case HandoverQuotaStatusScheduled:
		return next == HandoverQuotaStatusCompleted
	case HandoverQuotaStatusInProgress:
		return next == HandoverQuotaStatusCompleted || next == HandoverQuotaStatusCancelled
	case HandoverQuotaStatusCompleted:
		switch next {
		case HandoverQuotaStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverQuota) MoveTo(next HandoverQuotaStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover quota %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.CreatedAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverQuota) Label() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Name)
}

func (h *HandoverQuota) NetExposure() float64 {
	return math.Round((float64(h.CreatedAt)-h.Budget)*100) / 100
}

func (h *HandoverQuota) Copy() *HandoverQuota {
	return &HandoverQuota{
		Code:      h.Code,
		Name:      h.Name,
		CreatedAt: h.CreatedAt,
		Budget:    h.Budget,
		Notes:     h.Notes,
		Status:    h.Status,
	}
}

func (h *HandoverQuota) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoverQuota starts a handover quota in status planned.
func NewHandoverQuota(code string, name string) *HandoverQuota {
	return &HandoverQuota{
		Code:      code,
		Name:      name,
		CreatedAt: 0,
		Budget:    0.0,
		Notes:     "",
		Status:    HandoverQuotaStatusPlanned,
	}
}

// HandoverQuotaRule is a rule a handover quota must pass. Check returns its problems, or none.
type HandoverQuotaRule interface {
	Check(item *HandoverQuota) []string
}

type HandoverQuotaCodePrefixRule struct {
	Prefix string
}

var _ HandoverQuotaRule = (*HandoverQuotaCodePrefixRule)(nil)

func (h *HandoverQuotaCodePrefixRule) Check(item *HandoverQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoverQuotaRequiredNameRule struct {
	Message string
}

var _ HandoverQuotaRule = (*HandoverQuotaRequiredNameRule)(nil)

func (h *HandoverQuotaRequiredNameRule) Check(item *HandoverQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverQuotaNotesLengthRule struct {
	MaxLength int
}

var _ HandoverQuotaRule = (*HandoverQuotaNotesLengthRule)(nil)

func (h *HandoverQuotaNotesLengthRule) Check(item *HandoverQuota) []string {
	size := len(item.Notes)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverQuotaCodeLengthRule struct {
	MaxLength int
}

var _ HandoverQuotaRule = (*HandoverQuotaCodeLengthRule)(nil)

func (h *HandoverQuotaCodeLengthRule) Check(item *HandoverQuota) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoverQuotaValidator runs every rule of a handover quota.
type HandoverQuotaValidator struct {
	Rules []HandoverQuotaRule
}

func (h *HandoverQuotaValidator) Validate(item *HandoverQuota) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoverQuotaValidator) RequireValid(item *HandoverQuota) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverQuotaValidator) ValidateAll(items []*HandoverQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverQuotaValidator() *HandoverQuotaValidator {
	return &HandoverQuotaValidator{
		Rules: []HandoverQuotaRule{
			&HandoverQuotaCodePrefixRule{Prefix: "X"},
			&HandoverQuotaRequiredNameRule{Message: "handover quota needs this field"},
			&HandoverQuotaNotesLengthRule{MaxLength: 120},
			&HandoverQuotaCodeLengthRule{MaxLength: 80},
		},
	}
}

// HandoverQuotaStore keeps handover quotas by code.
type HandoverQuotaStore interface {
	Find(code string) (*HandoverQuota, bool)
	Save(item *HandoverQuota)
	Remove(code string) bool
	List() []*HandoverQuota
}

// MemoryHandoverQuotaStore keeps records in memory, in the order they were first saved.
type MemoryHandoverQuotaStore struct {
	Items map[string]*HandoverQuota
	Order []string
}

var _ HandoverQuotaStore = (*MemoryHandoverQuotaStore)(nil)

func (m *MemoryHandoverQuotaStore) Find(code string) (*HandoverQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverQuotaStore) Save(item *HandoverQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverQuotaStore) Remove(code string) bool {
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

func (m *MemoryHandoverQuotaStore) List() []*HandoverQuota {
	out := []*HandoverQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverQuotaStore() HandoverQuotaStore {
	return &MemoryHandoverQuotaStore{Items: map[string]*HandoverQuota{}, Order: []string{}}
}

// CachedHandoverQuotaStore serves reads from a short-lived cache in front of another store.
type CachedHandoverQuotaStore struct {
	Inner  HandoverQuotaStore
	Cache  *cache.TTLCache[*HandoverQuota]
	Hits   int
	Misses int
}

var _ HandoverQuotaStore = (*CachedHandoverQuotaStore)(nil)

func (c *CachedHandoverQuotaStore) Find(code string) (*HandoverQuota, bool) {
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

func (c *CachedHandoverQuotaStore) Save(item *HandoverQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverQuotaStore) List() []*HandoverQuota {
	return c.Inner.List()
}

func NewCachedHandoverQuotaStore(inner HandoverQuotaStore, ttl int, clockValue clock.Clock) HandoverQuotaStore {
	return &CachedHandoverQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverQuotaQuery selects handover quotas. Empty fields match all.
type HandoverQuotaQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (h *HandoverQuotaQuery) Matches(item *HandoverQuota) bool {
	if h.Name != "" && text.Normalize(item.Name) != text.Normalize(h.Name) {
		return false
	}
	if item.Budget < h.MinBudget {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverQuotaQuery) Apply(items []*HandoverQuota) []*HandoverQuota {
	matched := collections.Filter(items, func(candidate *HandoverQuota) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverQuotas(store HandoverQuotaStore, query *HandoverQuotaQuery) []*HandoverQuota {
	return query.Apply(store.List())
}

// HandoverQuotaView how screens and exports show a handover quota.
type HandoverQuotaView struct {
	CodeText    string
	Name        string
	CreatedAt   string
	Budget      string
	Notes       string
	StatusLabel string
}

func ToHandoverQuotaView(item *HandoverQuota) *HandoverQuotaView {
	return &HandoverQuotaView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        item.Name,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Notes:       text.Truncate(item.Notes, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverQuotaViews(items []*HandoverQuota) []*HandoverQuotaView {
	views := []*HandoverQuotaView{}
	for _, item := range items {
		views = append(views, ToHandoverQuotaView(item))
	}
	return views
}

func SumHandoverQuotaView(view *HandoverQuotaView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCreatedAt) + parsedBudget, nil
}

// HandoverQuotaService moves handover quotas through their life cycle and keeps a journal of what it did.
type HandoverQuotaService struct {
	Store     HandoverQuotaStore
	Validator *HandoverQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoverQuotaService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverQuotaService) Open(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover quota %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverQuotaStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (h *HandoverQuotaService) Close(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover quota %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverQuotaStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (h *HandoverQuotaService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoverQuotaService(store HandoverQuotaStore, clockValue clock.Clock) *HandoverQuotaService {
	return &HandoverQuotaService{
		Store:     store,
		Validator: DefaultHandoverQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeHandoverQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoverQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
