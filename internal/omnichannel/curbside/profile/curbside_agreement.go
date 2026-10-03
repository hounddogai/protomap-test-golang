package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideAgreementStatus where a curbside agreement is in its life cycle.
type CurbsideAgreementStatus string

const (
	CurbsideAgreementStatusCreated   CurbsideAgreementStatus = "created"
	CurbsideAgreementStatusValidated CurbsideAgreementStatus = "validated"
	CurbsideAgreementStatusPublished CurbsideAgreementStatus = "published"
	CurbsideAgreementStatusRetired   CurbsideAgreementStatus = "retired"
)

// CurbsideAgreement is a curbside agreement as the curbside team keeps it.
type CurbsideAgreement struct {
	Code         string
	Label        string
	Discount     float64
	Name         string
	Quantity     int
	ReorderPoint int
	StartsAt     int
	Country      string
	Checksum     string
	Status       CurbsideAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideAgreement) IsTerminal() bool {
	switch c.Status {
	case CurbsideAgreementStatusRetired:
		return true
	}
	return false
}

func (c *CurbsideAgreement) CanMoveTo(next CurbsideAgreementStatus) bool {
	switch c.Status {
	case CurbsideAgreementStatusCreated:
		return next == CurbsideAgreementStatusValidated || next == CurbsideAgreementStatusRetired
	case CurbsideAgreementStatusValidated:
		return next == CurbsideAgreementStatusPublished || next == CurbsideAgreementStatusRetired
	case CurbsideAgreementStatusPublished:
		switch next {
		case CurbsideAgreementStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideAgreement) MoveTo(next CurbsideAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CurbsideAgreement) WeightedVolume() float64 {
	return math.Round(float64(c.Quantity)*float64(c.StartsAt)*100) / 100
}

func (c *CurbsideAgreement) Copy() *CurbsideAgreement {
	return &CurbsideAgreement{
		Code:         c.Code,
		Label:        c.Label,
		Discount:     c.Discount,
		Name:         c.Name,
		Quantity:     c.Quantity,
		ReorderPoint: c.ReorderPoint,
		StartsAt:     c.StartsAt,
		Country:      c.Country,
		Checksum:     c.Checksum,
		Status:       c.Status,
	}
}

func (c *CurbsideAgreement) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCurbsideAgreement starts a curbside agreement in status created.
func NewCurbsideAgreement(code string, label string) *CurbsideAgreement {
	return &CurbsideAgreement{
		Code:         code,
		Label:        label,
		Discount:     0.0,
		Name:         "",
		Quantity:     0,
		ReorderPoint: 0,
		StartsAt:     0,
		Country:      "",
		Checksum:     "",
		Status:       CurbsideAgreementStatusCreated,
	}
}

// CurbsideAgreementRule is a rule a curbside agreement must pass. Check returns its problems, or none.
type CurbsideAgreementRule interface {
	Check(item *CurbsideAgreement) []string
}

type CurbsideAgreementRequiredCodeRule struct {
	Message string
}

var _ CurbsideAgreementRule = (*CurbsideAgreementRequiredCodeRule)(nil)

func (c *CurbsideAgreementRequiredCodeRule) Check(item *CurbsideAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideAgreementAllowedCountryRule struct {
	Allowed []string
}

var _ CurbsideAgreementRule = (*CurbsideAgreementAllowedCountryRule)(nil)

func (c *CurbsideAgreementAllowedCountryRule) Check(item *CurbsideAgreement) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is too long", item.Country)}
	}
	return []string{}
}

type CurbsideAgreementNameLengthRule struct {
	MaxLength int
}

var _ CurbsideAgreementRule = (*CurbsideAgreementNameLengthRule)(nil)

func (c *CurbsideAgreementNameLengthRule) Check(item *CurbsideAgreement) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideAgreementRequiredLabelRule struct {
	Message string
}

var _ CurbsideAgreementRule = (*CurbsideAgreementRequiredLabelRule)(nil)

func (c *CurbsideAgreementRequiredLabelRule) Check(item *CurbsideAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideAgreementRequiredNameRule struct {
	Message string
}

var _ CurbsideAgreementRule = (*CurbsideAgreementRequiredNameRule)(nil)

func (c *CurbsideAgreementRequiredNameRule) Check(item *CurbsideAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CurbsideAgreementValidator runs every rule of a curbside agreement.
type CurbsideAgreementValidator struct {
	Rules []CurbsideAgreementRule
}

func (c *CurbsideAgreementValidator) Validate(item *CurbsideAgreement) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideAgreementValidator) RequireValid(item *CurbsideAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideAgreementValidator) ValidateAll(items []*CurbsideAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideAgreementValidator() *CurbsideAgreementValidator {
	return &CurbsideAgreementValidator{
		Rules: []CurbsideAgreementRule{
			&CurbsideAgreementRequiredCodeRule{Message: "curbside agreement needs a value"},
			&CurbsideAgreementAllowedCountryRule{Allowed: []string{"pending", "lenient"}},
			&CurbsideAgreementNameLengthRule{MaxLength: 16},
			&CurbsideAgreementRequiredLabelRule{Message: "curbside agreement needs this field"},
			&CurbsideAgreementRequiredNameRule{Message: "curbside agreement needs a value"},
		},
	}
}

// CurbsideAgreementStore keeps curbside agreements by code.
type CurbsideAgreementStore interface {
	Find(code string) (*CurbsideAgreement, bool)
	Save(item *CurbsideAgreement)
	Remove(code string) bool
	List() []*CurbsideAgreement
}

// MemoryCurbsideAgreementStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideAgreementStore struct {
	Items map[string]*CurbsideAgreement
	Order []string
}

var _ CurbsideAgreementStore = (*MemoryCurbsideAgreementStore)(nil)

func (m *MemoryCurbsideAgreementStore) Find(code string) (*CurbsideAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideAgreementStore) Save(item *CurbsideAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideAgreementStore) Remove(code string) bool {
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

func (m *MemoryCurbsideAgreementStore) List() []*CurbsideAgreement {
	out := []*CurbsideAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideAgreementStore() CurbsideAgreementStore {
	return &MemoryCurbsideAgreementStore{Items: map[string]*CurbsideAgreement{}, Order: []string{}}
}

// CachedCurbsideAgreementStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideAgreementStore struct {
	Inner  CurbsideAgreementStore
	Cache  *cache.TTLCache[*CurbsideAgreement]
	Hits   int
	Misses int
}

var _ CurbsideAgreementStore = (*CachedCurbsideAgreementStore)(nil)

func (c *CachedCurbsideAgreementStore) Find(code string) (*CurbsideAgreement, bool) {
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

func (c *CachedCurbsideAgreementStore) Save(item *CurbsideAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideAgreementStore) List() []*CurbsideAgreement {
	return c.Inner.List()
}

func NewCachedCurbsideAgreementStore(inner CurbsideAgreementStore, ttl int, clockValue clock.Clock) CurbsideAgreementStore {
	return &CachedCurbsideAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideAgreementQuery selects curbside agreements. Empty fields match all.
type CurbsideAgreementQuery struct {
	Country         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (c *CurbsideAgreementQuery) Matches(item *CurbsideAgreement) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.ReorderPoint < c.MinReorderPoint {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideAgreementQuery) Apply(items []*CurbsideAgreement) []*CurbsideAgreement {
	matched := collections.Filter(items, func(candidate *CurbsideAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideAgreements(store CurbsideAgreementStore, query *CurbsideAgreementQuery) []*CurbsideAgreement {
	return query.Apply(store.List())
}

// CurbsideAgreementWorkflow moves curbside agreements through their life cycle and keeps a journal of what it
// did.
type CurbsideAgreementWorkflow struct {
	Store     CurbsideAgreementStore
	Validator *CurbsideAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CurbsideAgreementWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideAgreementWorkflow) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside agreement %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideAgreementStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CurbsideAgreementWorkflow) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside agreement %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideAgreementStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CurbsideAgreementWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCurbsideAgreementWorkflow(store CurbsideAgreementStore, clockValue clock.Clock) *CurbsideAgreementWorkflow {
	return &CurbsideAgreementWorkflow{
		Store:     store,
		Validator: DefaultCurbsideAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CurbsideAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeCurbsideAgreement runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideAgreement() int {
	policy := retry.DefaultPolicy("curbside-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
