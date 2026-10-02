package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictRemittanceAuditStatus where a strict remittance audit is in its life cycle.
type StrictRemittanceAuditStatus string

const (
	StrictRemittanceAuditStatusCreated   StrictRemittanceAuditStatus = "created"
	StrictRemittanceAuditStatusValidated StrictRemittanceAuditStatus = "validated"
	StrictRemittanceAuditStatusPublished StrictRemittanceAuditStatus = "published"
	StrictRemittanceAuditStatusRetired   StrictRemittanceAuditStatus = "retired"
)

// StrictRemittanceAudit is one strict remittance audit, with what the planners need to act on it.
type StrictRemittanceAudit struct {
	Code     string
	Name     string
	Version  int
	StartsAt int
	PackSize int
	Pinned   bool
	Status   StrictRemittanceAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictRemittanceAudit) IsTerminal() bool {
	switch s.Status {
	case StrictRemittanceAuditStatusRetired:
		return true
	}
	return false
}

func (s *StrictRemittanceAudit) CanMoveTo(next StrictRemittanceAuditStatus) bool {
	switch s.Status {
	case StrictRemittanceAuditStatusCreated:
		return next == StrictRemittanceAuditStatusPublished || next == StrictRemittanceAuditStatusRetired
	case StrictRemittanceAuditStatusValidated:
		return next == StrictRemittanceAuditStatusPublished || next == StrictRemittanceAuditStatusRetired
	case StrictRemittanceAuditStatusPublished:
		switch next {
		case StrictRemittanceAuditStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *StrictRemittanceAudit) MoveTo(next StrictRemittanceAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict remittance audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *StrictRemittanceAudit) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *StrictRemittanceAudit) AdjustedLoad() float64 {
	return math.Round((float64(s.Version)+float64(s.PackSize))*100) / 100
}

func (s *StrictRemittanceAudit) Copy() *StrictRemittanceAudit {
	return &StrictRemittanceAudit{
		Code:     s.Code,
		Name:     s.Name,
		Version:  s.Version,
		StartsAt: s.StartsAt,
		PackSize: s.PackSize,
		Pinned:   s.Pinned,
		Status:   s.Status,
	}
}

func (s *StrictRemittanceAudit) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictRemittanceAudit starts a strict remittance audit in status created.
func NewStrictRemittanceAudit(code string, name string) *StrictRemittanceAudit {
	return &StrictRemittanceAudit{
		Code:     code,
		Name:     name,
		Version:  0,
		StartsAt: 0,
		PackSize: 0,
		Pinned:   false,
		Status:   StrictRemittanceAuditStatusCreated,
	}
}

// StrictRemittanceAuditRule is a rule a strict remittance audit must pass. Check returns its problems, or
// none.
type StrictRemittanceAuditRule interface {
	Check(item *StrictRemittanceAudit) []string
}

type StrictRemittanceAuditPackSizeRangeRule struct {
	Min int
	Max int
}

var _ StrictRemittanceAuditRule = (*StrictRemittanceAuditPackSizeRangeRule)(nil)

func (s *StrictRemittanceAuditPackSizeRangeRule) Check(item *StrictRemittanceAudit) []string {
	value := item.PackSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, s.Max))
	}
	return problems
}

type StrictRemittanceAuditCodePrefixRule struct {
	Prefix string
}

var _ StrictRemittanceAuditRule = (*StrictRemittanceAuditCodePrefixRule)(nil)

func (s *StrictRemittanceAuditCodePrefixRule) Check(item *StrictRemittanceAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictRemittanceAuditCodeLengthRule struct {
	MaxLength int
}

var _ StrictRemittanceAuditRule = (*StrictRemittanceAuditCodeLengthRule)(nil)

func (s *StrictRemittanceAuditCodeLengthRule) Check(item *StrictRemittanceAudit) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictRemittanceAuditValidator runs every rule of a strict remittance audit.
type StrictRemittanceAuditValidator struct {
	Rules []StrictRemittanceAuditRule
}

func (s *StrictRemittanceAuditValidator) Validate(item *StrictRemittanceAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StrictRemittanceAuditValidator) RequireValid(item *StrictRemittanceAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictRemittanceAuditValidator) ValidateAll(items []*StrictRemittanceAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictRemittanceAuditValidator() *StrictRemittanceAuditValidator {
	return &StrictRemittanceAuditValidator{
		Rules: []StrictRemittanceAuditRule{
			&StrictRemittanceAuditPackSizeRangeRule{Min: 32, Max: 64},
			&StrictRemittanceAuditCodePrefixRule{Prefix: "Q"},
			&StrictRemittanceAuditCodeLengthRule{MaxLength: 120},
		},
	}
}

// StrictRemittanceAuditStore keeps strict remittance audits by code.
type StrictRemittanceAuditStore interface {
	Find(code string) (*StrictRemittanceAudit, bool)
	Save(item *StrictRemittanceAudit)
	Remove(code string) bool
	List() []*StrictRemittanceAudit
}

// MemoryStrictRemittanceAuditStore keeps records in memory, in the order they were first saved.
type MemoryStrictRemittanceAuditStore struct {
	Items map[string]*StrictRemittanceAudit
	Order []string
}

var _ StrictRemittanceAuditStore = (*MemoryStrictRemittanceAuditStore)(nil)

func (m *MemoryStrictRemittanceAuditStore) Find(code string) (*StrictRemittanceAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictRemittanceAuditStore) Save(item *StrictRemittanceAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictRemittanceAuditStore) Remove(code string) bool {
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

func (m *MemoryStrictRemittanceAuditStore) List() []*StrictRemittanceAudit {
	out := []*StrictRemittanceAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictRemittanceAuditStore() StrictRemittanceAuditStore {
	return &MemoryStrictRemittanceAuditStore{Items: map[string]*StrictRemittanceAudit{}, Order: []string{}}
}

// CachedStrictRemittanceAuditStore serves reads from a short-lived cache in front of another store.
type CachedStrictRemittanceAuditStore struct {
	Inner  StrictRemittanceAuditStore
	Cache  *cache.TTLCache[*StrictRemittanceAudit]
	Hits   int
	Misses int
}

var _ StrictRemittanceAuditStore = (*CachedStrictRemittanceAuditStore)(nil)

func (c *CachedStrictRemittanceAuditStore) Find(code string) (*StrictRemittanceAudit, bool) {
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

func (c *CachedStrictRemittanceAuditStore) Save(item *StrictRemittanceAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictRemittanceAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictRemittanceAuditStore) List() []*StrictRemittanceAudit {
	return c.Inner.List()
}

func NewCachedStrictRemittanceAuditStore(inner StrictRemittanceAuditStore, ttl int, clockValue clock.Clock) StrictRemittanceAuditStore {
	return &CachedStrictRemittanceAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictRemittanceAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictRemittanceAuditQuery selects strict remittance audits. Empty fields match all.
type StrictRemittanceAuditQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *StrictRemittanceAuditQuery) Matches(item *StrictRemittanceAudit) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictRemittanceAuditQuery) Apply(items []*StrictRemittanceAudit) []*StrictRemittanceAudit {
	matched := collections.Filter(items, func(candidate *StrictRemittanceAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictRemittanceAudits(store StrictRemittanceAuditStore, query *StrictRemittanceAuditQuery) []*StrictRemittanceAudit {
	return query.Apply(store.List())
}

// StrictRemittanceAuditView how screens and exports show a strict remittance audit.
type StrictRemittanceAuditView struct {
	Code         string
	NameText     string
	Version      string
	StartsAt     string
	PackSizeText string
	Pinned       string
	StatusLabel  string
}

func ToStrictRemittanceAuditView(item *StrictRemittanceAudit) *StrictRemittanceAuditView {
	return &StrictRemittanceAuditView{
		Code:         item.Code,
		NameText:     item.Name,
		Version:      strconv.Itoa(item.Version),
		StartsAt:     strconv.Itoa(item.StartsAt),
		PackSizeText: strconv.Itoa(item.PackSize),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictRemittanceAuditViews(items []*StrictRemittanceAudit) []*StrictRemittanceAuditView {
	views := []*StrictRemittanceAuditView{}
	for _, item := range items {
		views = append(views, ToStrictRemittanceAuditView(item))
	}
	return views
}

func SumStrictRemittanceAuditView(view *StrictRemittanceAuditView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedVersion) + float64(parsedStartsAt) + float64(parsedPackSize), nil
}

// StrictRemittanceAuditService moves strict remittance audits through their life cycle and keeps a journal of
// what it did.
type StrictRemittanceAuditService struct {
	Store     StrictRemittanceAuditStore
	Validator *StrictRemittanceAuditValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StrictRemittanceAuditService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictRemittanceAuditService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict remittance audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictRemittanceAuditStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *StrictRemittanceAuditService) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict remittance audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictRemittanceAuditStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *StrictRemittanceAuditService) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewStrictRemittanceAuditService(store StrictRemittanceAuditStore, clockValue clock.Clock) *StrictRemittanceAuditService {
	return &StrictRemittanceAuditService{
		Store:     store,
		Validator: DefaultStrictRemittanceAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StrictRemittanceAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// StrictRemittanceAuditBudgetFit counts how many amounts fit in a budget of 28193.0, in order.
func StrictRemittanceAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 28193.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StrictRemittanceAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeStrictRemittanceAudit runs the default retry policy against a probe that succeeds late.
func ProbeStrictRemittanceAudit() int {
	policy := retry.DefaultPolicy("strict-remittance-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
