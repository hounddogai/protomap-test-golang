package group

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalReconciliationNoticeStatus where a regional reconciliation notice is in its life cycle.
type RegionalReconciliationNoticeStatus string

const (
	RegionalReconciliationNoticeStatusNew     RegionalReconciliationNoticeStatus = "new"
	RegionalReconciliationNoticeStatusQueued  RegionalReconciliationNoticeStatus = "queued"
	RegionalReconciliationNoticeStatusRunning RegionalReconciliationNoticeStatus = "running"
	RegionalReconciliationNoticeStatusDone    RegionalReconciliationNoticeStatus = "done"
	RegionalReconciliationNoticeStatusFailed  RegionalReconciliationNoticeStatus = "failed"
)

// RegionalReconciliationNotice is a regional reconciliation notice. Its code is unique within a tenant.
type RegionalReconciliationNotice struct {
	Code      string
	Label     string
	CreatedAt int
	GraceDays int
	ListPrice float64
	OwnerID   string
	Status    RegionalReconciliationNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalReconciliationNotice) IsTerminal() bool {
	switch r.Status {
	case RegionalReconciliationNoticeStatusFailed:
		return true
	}
	return false
}

func (r *RegionalReconciliationNotice) CanMoveTo(next RegionalReconciliationNoticeStatus) bool {
	switch r.Status {
	case RegionalReconciliationNoticeStatusNew:
		switch next {
		case RegionalReconciliationNoticeStatusQueued, RegionalReconciliationNoticeStatusRunning:
			return true
		}
		return false
	case RegionalReconciliationNoticeStatusQueued:
		switch next {
		case RegionalReconciliationNoticeStatusDone, RegionalReconciliationNoticeStatusFailed:
			return true
		}
		return false
	case RegionalReconciliationNoticeStatusRunning:
		return next == RegionalReconciliationNoticeStatusDone || next == RegionalReconciliationNoticeStatusFailed
	case RegionalReconciliationNoticeStatusDone:
		switch next {
		case RegionalReconciliationNoticeStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalReconciliationNotice) MoveTo(next RegionalReconciliationNoticeStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional reconciliation notice %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalReconciliationNotice) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RegionalReconciliationNotice) WeightedLoad() float64 {
	return math.Round((r.ListPrice+float64(r.GraceDays))*100) / 100
}

func (r *RegionalReconciliationNotice) Copy() *RegionalReconciliationNotice {
	return &RegionalReconciliationNotice{
		Code:      r.Code,
		Label:     r.Label,
		CreatedAt: r.CreatedAt,
		GraceDays: r.GraceDays,
		ListPrice: r.ListPrice,
		OwnerID:   r.OwnerID,
		Status:    r.Status,
	}
}

func (r *RegionalReconciliationNotice) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalReconciliationNotice starts a regional reconciliation notice in status new.
func NewRegionalReconciliationNotice(code string, label string) *RegionalReconciliationNotice {
	return &RegionalReconciliationNotice{
		Code:      code,
		Label:     label,
		CreatedAt: 0,
		GraceDays: 0,
		ListPrice: 0.0,
		OwnerID:   "",
		Status:    RegionalReconciliationNoticeStatusNew,
	}
}

// RegionalReconciliationNoticeRule is a rule a regional reconciliation notice must pass. Check returns its
// problems, or none.
type RegionalReconciliationNoticeRule interface {
	Check(item *RegionalReconciliationNotice) []string
}

type RegionalReconciliationNoticeRequiredOwnerIDRule struct {
	Message string
}

var _ RegionalReconciliationNoticeRule = (*RegionalReconciliationNoticeRequiredOwnerIDRule)(nil)

func (r *RegionalReconciliationNoticeRequiredOwnerIDRule) Check(item *RegionalReconciliationNotice) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalReconciliationNoticeLabelLengthRule struct {
	MaxLength int
}

var _ RegionalReconciliationNoticeRule = (*RegionalReconciliationNoticeLabelLengthRule)(nil)

func (r *RegionalReconciliationNoticeLabelLengthRule) Check(item *RegionalReconciliationNotice) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalReconciliationNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ RegionalReconciliationNoticeRule = (*RegionalReconciliationNoticeAllowedCodeRule)(nil)

func (r *RegionalReconciliationNoticeAllowedCodeRule) Check(item *RegionalReconciliationNotice) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type RegionalReconciliationNoticeCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ RegionalReconciliationNoticeRule = (*RegionalReconciliationNoticeCreatedAtRangeRule)(nil)

func (r *RegionalReconciliationNoticeCreatedAtRangeRule) Check(item *RegionalReconciliationNotice) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalReconciliationNoticeListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalReconciliationNoticeRule = (*RegionalReconciliationNoticeListPriceRangeRule)(nil)

func (r *RegionalReconciliationNoticeListPriceRangeRule) Check(item *RegionalReconciliationNotice) []string {
	value := item.ListPrice
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalReconciliationNoticeRequiredLabelRule struct {
	Message string
}

var _ RegionalReconciliationNoticeRule = (*RegionalReconciliationNoticeRequiredLabelRule)(nil)

func (r *RegionalReconciliationNoticeRequiredLabelRule) Check(item *RegionalReconciliationNotice) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalReconciliationNoticeValidator runs every rule of a regional reconciliation notice.
type RegionalReconciliationNoticeValidator struct {
	Rules []RegionalReconciliationNoticeRule
}

func (r *RegionalReconciliationNoticeValidator) Validate(item *RegionalReconciliationNotice) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalReconciliationNoticeValidator) RequireValid(item *RegionalReconciliationNotice) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalReconciliationNoticeValidator) ValidateAll(items []*RegionalReconciliationNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalReconciliationNoticeValidator() *RegionalReconciliationNoticeValidator {
	return &RegionalReconciliationNoticeValidator{
		Rules: []RegionalReconciliationNoticeRule{
			&RegionalReconciliationNoticeRequiredOwnerIDRule{
				Message: "regional reconciliation notice needs a value",
			},
			&RegionalReconciliationNoticeLabelLengthRule{MaxLength: 255},
			&RegionalReconciliationNoticeAllowedCodeRule{Allowed: []string{"primary", "batched", "regional"}},
			&RegionalReconciliationNoticeCreatedAtRangeRule{Min: 32, Max: 120},
			&RegionalReconciliationNoticeListPriceRangeRule{Min: 0.7, Max: 3883.1},
			&RegionalReconciliationNoticeRequiredLabelRule{
				Message: "regional reconciliation notice needs this field",
			},
		},
	}
}

// RegionalReconciliationNoticeStore keeps regional reconciliation notices by code.
type RegionalReconciliationNoticeStore interface {
	Find(code string) (*RegionalReconciliationNotice, bool)
	Save(item *RegionalReconciliationNotice)
	Remove(code string) bool
	List() []*RegionalReconciliationNotice
}

// MemoryRegionalReconciliationNoticeStore keeps records in memory, in the order they were first saved.
type MemoryRegionalReconciliationNoticeStore struct {
	Items map[string]*RegionalReconciliationNotice
	Order []string
}

var _ RegionalReconciliationNoticeStore = (*MemoryRegionalReconciliationNoticeStore)(nil)

func (m *MemoryRegionalReconciliationNoticeStore) Find(code string) (*RegionalReconciliationNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalReconciliationNoticeStore) Save(item *RegionalReconciliationNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalReconciliationNoticeStore) Remove(code string) bool {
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

func (m *MemoryRegionalReconciliationNoticeStore) List() []*RegionalReconciliationNotice {
	out := []*RegionalReconciliationNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalReconciliationNoticeStore() RegionalReconciliationNoticeStore {
	return &MemoryRegionalReconciliationNoticeStore{
		Items: map[string]*RegionalReconciliationNotice{},
		Order: []string{},
	}
}

// CachedRegionalReconciliationNoticeStore serves reads from a short-lived cache in front of another store.
type CachedRegionalReconciliationNoticeStore struct {
	Inner  RegionalReconciliationNoticeStore
	Cache  *cache.TTLCache[*RegionalReconciliationNotice]
	Hits   int
	Misses int
}

var _ RegionalReconciliationNoticeStore = (*CachedRegionalReconciliationNoticeStore)(nil)

func (c *CachedRegionalReconciliationNoticeStore) Find(code string) (*RegionalReconciliationNotice, bool) {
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

func (c *CachedRegionalReconciliationNoticeStore) Save(item *RegionalReconciliationNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalReconciliationNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalReconciliationNoticeStore) List() []*RegionalReconciliationNotice {
	return c.Inner.List()
}

func NewCachedRegionalReconciliationNoticeStore(inner RegionalReconciliationNoticeStore, ttl int, clockValue clock.Clock) RegionalReconciliationNoticeStore {
	return &CachedRegionalReconciliationNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalReconciliationNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalReconciliationNoticeQuery selects regional reconciliation notices. Empty fields match all.
type RegionalReconciliationNoticeQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (r *RegionalReconciliationNoticeQuery) Matches(item *RegionalReconciliationNotice) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.GraceDays < r.MinGraceDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalReconciliationNoticeQuery) Apply(items []*RegionalReconciliationNotice) []*RegionalReconciliationNotice {
	matched := collections.Filter(items, func(candidate *RegionalReconciliationNotice) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalReconciliationNotices(store RegionalReconciliationNoticeStore, query *RegionalReconciliationNoticeQuery) []*RegionalReconciliationNotice {
	return query.Apply(store.List())
}

// RegionalReconciliationNoticeWorkflow moves regional reconciliation notices through their life cycle and
// keeps a journal of what it did.
type RegionalReconciliationNoticeWorkflow struct {
	Store     RegionalReconciliationNoticeStore
	Validator *RegionalReconciliationNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalReconciliationNoticeWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalReconciliationNoticeWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional reconciliation notice %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalReconciliationNoticeStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RegionalReconciliationNoticeWorkflow) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional reconciliation notice %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalReconciliationNoticeStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RegionalReconciliationNoticeWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRegionalReconciliationNoticeWorkflow(store RegionalReconciliationNoticeStore, clockValue clock.Clock) *RegionalReconciliationNoticeWorkflow {
	return &RegionalReconciliationNoticeWorkflow{
		Store:     store,
		Validator: DefaultRegionalReconciliationNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRegionalReconciliationNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RegionalReconciliationNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// RegionalReconciliationNoticeBudgetFit counts how many amounts fit in a budget of 15560.0, in order.
func RegionalReconciliationNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15560.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
