package cohortbaseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortExceptionStatus where a cohort exception is in its life cycle.
type CohortExceptionStatus string

const (
	CohortExceptionStatusNew     CohortExceptionStatus = "new"
	CohortExceptionStatusQueued  CohortExceptionStatus = "queued"
	CohortExceptionStatusRunning CohortExceptionStatus = "running"
	CohortExceptionStatusDone    CohortExceptionStatus = "done"
	CohortExceptionStatusFailed  CohortExceptionStatus = "failed"
)

// CohortException is the record of a cohort exception and its current status.
type CohortException struct {
	Code        string
	Title       string
	ExternalRef string
	Weight      float64
	Phone       string
	Aisle       string
	Locale      string
	Limit       int
	PromoCode   string
	EndsAt      int
	UpdatedAt   int
	Status      CohortExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortException) IsTerminal() bool {
	switch c.Status {
	case CohortExceptionStatusFailed:
		return true
	}
	return false
}

func (c *CohortException) CanMoveTo(next CohortExceptionStatus) bool {
	switch c.Status {
	case CohortExceptionStatusNew:
		switch next {
		case CohortExceptionStatusDone:
			return true
		}
		return false
	case CohortExceptionStatusQueued:
		return next == CohortExceptionStatusRunning || next == CohortExceptionStatusFailed
	case CohortExceptionStatusRunning:
		return next == CohortExceptionStatusDone
	case CohortExceptionStatusDone:
		switch next {
		case CohortExceptionStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CohortException) MoveTo(next CohortExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CohortException) Label() string {
	return fmt.Sprintf("%v %v", "cohort exception", c.Code)
}

func (c *CohortException) AdjustedTotal() float64 {
	return math.Round((float64(c.UpdatedAt)+c.Weight)*100) / 100
}

func (c *CohortException) Copy() *CohortException {
	return &CohortException{
		Code:        c.Code,
		Title:       c.Title,
		ExternalRef: c.ExternalRef,
		Weight:      c.Weight,
		Phone:       c.Phone,
		Aisle:       c.Aisle,
		Locale:      c.Locale,
		Limit:       c.Limit,
		PromoCode:   c.PromoCode,
		EndsAt:      c.EndsAt,
		UpdatedAt:   c.UpdatedAt,
		Status:      c.Status,
	}
}

func (c *CohortException) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCohortException starts a cohort exception in status new.
func NewCohortException(code string, title string) *CohortException {
	return &CohortException{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		Weight:      0.0,
		Phone:       "",
		Aisle:       "",
		Locale:      "",
		Limit:       0,
		PromoCode:   "",
		EndsAt:      0,
		UpdatedAt:   0,
		Status:      CohortExceptionStatusNew,
	}
}

// CohortExceptionRule is a rule a cohort exception must pass. Check returns its problems, or none.
type CohortExceptionRule interface {
	Check(item *CohortException) []string
}

type CohortExceptionRequiredCodeRule struct {
	Message string
}

var _ CohortExceptionRule = (*CohortExceptionRequiredCodeRule)(nil)

func (c *CohortExceptionRequiredCodeRule) Check(item *CohortException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortExceptionRequiredExternalRefRule struct {
	Message string
}

var _ CohortExceptionRule = (*CohortExceptionRequiredExternalRefRule)(nil)

func (c *CohortExceptionRequiredExternalRefRule) Check(item *CohortException) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortExceptionRequiredPhoneRule struct {
	Message string
}

var _ CohortExceptionRule = (*CohortExceptionRequiredPhoneRule)(nil)

func (c *CohortExceptionRequiredPhoneRule) Check(item *CohortException) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortExceptionPhoneLengthRule struct {
	MaxLength int
}

var _ CohortExceptionRule = (*CohortExceptionPhoneLengthRule)(nil)

func (c *CohortExceptionPhoneLengthRule) Check(item *CohortException) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortExceptionRequiredTitleRule struct {
	Message string
}

var _ CohortExceptionRule = (*CohortExceptionRequiredTitleRule)(nil)

func (c *CohortExceptionRequiredTitleRule) Check(item *CohortException) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortExceptionCodeLengthRule struct {
	MaxLength int
}

var _ CohortExceptionRule = (*CohortExceptionCodeLengthRule)(nil)

func (c *CohortExceptionCodeLengthRule) Check(item *CohortException) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CohortExceptionValidator runs every rule of a cohort exception.
type CohortExceptionValidator struct {
	Rules []CohortExceptionRule
}

func (c *CohortExceptionValidator) Validate(item *CohortException) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CohortExceptionValidator) RequireValid(item *CohortException) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortExceptionValidator) ValidateAll(items []*CohortException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortExceptionValidator() *CohortExceptionValidator {
	return &CohortExceptionValidator{
		Rules: []CohortExceptionRule{
			&CohortExceptionRequiredCodeRule{Message: "cohort exception needs a value"},
			&CohortExceptionRequiredExternalRefRule{Message: "cohort exception needs an entry"},
			&CohortExceptionRequiredPhoneRule{Message: "cohort exception needs this field"},
			&CohortExceptionPhoneLengthRule{MaxLength: 16},
			&CohortExceptionRequiredTitleRule{Message: "cohort exception needs an entry"},
			&CohortExceptionCodeLengthRule{MaxLength: 120},
		},
	}
}

// CohortExceptionStore keeps cohort exceptions by code.
type CohortExceptionStore interface {
	Find(code string) (*CohortException, bool)
	Save(item *CohortException)
	Remove(code string) bool
	List() []*CohortException
}

// MemoryCohortExceptionStore keeps records in memory, in the order they were first saved.
type MemoryCohortExceptionStore struct {
	Items map[string]*CohortException
	Order []string
}

var _ CohortExceptionStore = (*MemoryCohortExceptionStore)(nil)

func (m *MemoryCohortExceptionStore) Find(code string) (*CohortException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortExceptionStore) Save(item *CohortException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortExceptionStore) Remove(code string) bool {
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

func (m *MemoryCohortExceptionStore) List() []*CohortException {
	out := []*CohortException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortExceptionStore() CohortExceptionStore {
	return &MemoryCohortExceptionStore{Items: map[string]*CohortException{}, Order: []string{}}
}

// CachedCohortExceptionStore serves reads from a short-lived cache in front of another store.
type CachedCohortExceptionStore struct {
	Inner  CohortExceptionStore
	Cache  *cache.TTLCache[*CohortException]
	Hits   int
	Misses int
}

var _ CohortExceptionStore = (*CachedCohortExceptionStore)(nil)

func (c *CachedCohortExceptionStore) Find(code string) (*CohortException, bool) {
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

func (c *CachedCohortExceptionStore) Save(item *CohortException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortExceptionStore) List() []*CohortException {
	return c.Inner.List()
}

func NewCachedCohortExceptionStore(inner CohortExceptionStore, ttl int, clockValue clock.Clock) CohortExceptionStore {
	return &CachedCohortExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortExceptionQuery selects cohort exceptions. Empty fields match all.
type CohortExceptionQuery struct {
	Locale    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (c *CohortExceptionQuery) Matches(item *CohortException) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Weight < c.MinWeight {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortExceptionQuery) Apply(items []*CohortException) []*CohortException {
	matched := collections.Filter(items, func(candidate *CohortException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortExceptions(store CohortExceptionStore, query *CohortExceptionQuery) []*CohortException {
	return query.Apply(store.List())
}

// CohortExceptionService moves cohort exceptions through their life cycle and keeps a journal of what it did.
type CohortExceptionService struct {
	Store     CohortExceptionStore
	Validator *CohortExceptionValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CohortExceptionService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortExceptionService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort exception %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortExceptionStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CohortExceptionService) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort exception %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortExceptionStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CohortExceptionService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewCohortExceptionService(store CohortExceptionStore, clockValue clock.Clock) *CohortExceptionService {
	return &CohortExceptionService{
		Store:     store,
		Validator: DefaultCohortExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCohortException names the band a cohort exception score falls in.
func ClassifyCohortException(score float64) string {
	if score < 37.3 {
		return "critical"
	}
	if score < 74.8 {
		return "low"
	}
	if score < 77.5 {
		return "elevated"
	}
	return "minimal"
}

// ProbeCohortException runs the default retry policy against a probe that succeeds late.
func ProbeCohortException() int {
	policy := retry.DefaultPolicy("cohort-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CohortExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func CohortExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
