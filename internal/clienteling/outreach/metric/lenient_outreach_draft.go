package metric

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

// LenientOutreachDraftStatus where a lenient outreach draft is in its life cycle.
type LenientOutreachDraftStatus string

const (
	LenientOutreachDraftStatusRequested LenientOutreachDraftStatus = "requested"
	LenientOutreachDraftStatusGranted   LenientOutreachDraftStatus = "granted"
	LenientOutreachDraftStatusRevoked   LenientOutreachDraftStatus = "revoked"
	LenientOutreachDraftStatusExpired   LenientOutreachDraftStatus = "expired"
)

// LenientOutreachDraft is a lenient outreach draft. Its code is unique within a tenant.
type LenientOutreachDraft struct {
	Code      string
	Name      string
	Segment   string
	UpdatedAt int
	Archived  bool
	Region    string
	CreatedAt int
	Score     float64
	Approved  bool
	Cost      float64
	BatchSize int
	Status    LenientOutreachDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientOutreachDraft) IsTerminal() bool {
	switch l.Status {
	case LenientOutreachDraftStatusExpired:
		return true
	}
	return false
}

func (l *LenientOutreachDraft) CanMoveTo(next LenientOutreachDraftStatus) bool {
	switch l.Status {
	case LenientOutreachDraftStatusRequested:
		switch next {
		case LenientOutreachDraftStatusExpired:
			return true
		}
		return false
	case LenientOutreachDraftStatusGranted:
		return next == LenientOutreachDraftStatusRevoked
	case LenientOutreachDraftStatusRevoked:
		return next == LenientOutreachDraftStatusExpired
	}
	return false
}

func (l *LenientOutreachDraft) MoveTo(next LenientOutreachDraftStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient outreach draft %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LenientOutreachDraft) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LenientOutreachDraft) WeightedTotal() float64 {
	return math.Round(float64(l.BatchSize)*float64(l.UpdatedAt)*100) / 100
}

func (l *LenientOutreachDraft) Copy() *LenientOutreachDraft {
	return &LenientOutreachDraft{
		Code:      l.Code,
		Name:      l.Name,
		Segment:   l.Segment,
		UpdatedAt: l.UpdatedAt,
		Archived:  l.Archived,
		Region:    l.Region,
		CreatedAt: l.CreatedAt,
		Score:     l.Score,
		Approved:  l.Approved,
		Cost:      l.Cost,
		BatchSize: l.BatchSize,
		Status:    l.Status,
	}
}

func (l *LenientOutreachDraft) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLenientOutreachDraft starts a lenient outreach draft in status requested.
func NewLenientOutreachDraft(code string, name string) *LenientOutreachDraft {
	return &LenientOutreachDraft{
		Code:      code,
		Name:      name,
		Segment:   "",
		UpdatedAt: 0,
		Archived:  false,
		Region:    "",
		CreatedAt: 0,
		Score:     0.0,
		Approved:  false,
		Cost:      0.0,
		BatchSize: 0,
		Status:    LenientOutreachDraftStatusRequested,
	}
}

// LenientOutreachDraftRule is a rule a lenient outreach draft must pass. Check returns its problems, or none.
type LenientOutreachDraftRule interface {
	Check(item *LenientOutreachDraft) []string
}

type LenientOutreachDraftRequiredSegmentRule struct {
	Message string
}

var _ LenientOutreachDraftRule = (*LenientOutreachDraftRequiredSegmentRule)(nil)

func (l *LenientOutreachDraftRequiredSegmentRule) Check(item *LenientOutreachDraft) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientOutreachDraftCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ LenientOutreachDraftRule = (*LenientOutreachDraftCreatedAtRangeRule)(nil)

func (l *LenientOutreachDraftCreatedAtRangeRule) Check(item *LenientOutreachDraft) []string {
	value := item.CreatedAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientOutreachDraftUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ LenientOutreachDraftRule = (*LenientOutreachDraftUpdatedAtRangeRule)(nil)

func (l *LenientOutreachDraftUpdatedAtRangeRule) Check(item *LenientOutreachDraft) []string {
	value := item.UpdatedAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientOutreachDraftCodeLengthRule struct {
	MaxLength int
}

var _ LenientOutreachDraftRule = (*LenientOutreachDraftCodeLengthRule)(nil)

func (l *LenientOutreachDraftCodeLengthRule) Check(item *LenientOutreachDraft) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientOutreachDraftRequiredRegionRule struct {
	Message string
}

var _ LenientOutreachDraftRule = (*LenientOutreachDraftRequiredRegionRule)(nil)

func (l *LenientOutreachDraftRequiredRegionRule) Check(item *LenientOutreachDraft) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientOutreachDraftRequiredCodeRule struct {
	Message string
}

var _ LenientOutreachDraftRule = (*LenientOutreachDraftRequiredCodeRule)(nil)

func (l *LenientOutreachDraftRequiredCodeRule) Check(item *LenientOutreachDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientOutreachDraftValidator runs every rule of a lenient outreach draft.
type LenientOutreachDraftValidator struct {
	Rules []LenientOutreachDraftRule
}

func (l *LenientOutreachDraftValidator) Validate(item *LenientOutreachDraft) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientOutreachDraftValidator) RequireValid(item *LenientOutreachDraft) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientOutreachDraftValidator) ValidateAll(items []*LenientOutreachDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientOutreachDraftValidator() *LenientOutreachDraftValidator {
	return &LenientOutreachDraftValidator{
		Rules: []LenientOutreachDraftRule{
			&LenientOutreachDraftRequiredSegmentRule{Message: "lenient outreach draft needs a value"},
			&LenientOutreachDraftCreatedAtRangeRule{Min: 1000, Max: 86400},
			&LenientOutreachDraftUpdatedAtRangeRule{Min: 16, Max: 80},
			&LenientOutreachDraftCodeLengthRule{MaxLength: 255},
			&LenientOutreachDraftRequiredRegionRule{Message: "lenient outreach draft needs an entry"},
			&LenientOutreachDraftRequiredCodeRule{Message: "lenient outreach draft needs a value"},
		},
	}
}

// LenientOutreachDraftStore keeps lenient outreach drafts by code.
type LenientOutreachDraftStore interface {
	Find(code string) (*LenientOutreachDraft, bool)
	Save(item *LenientOutreachDraft)
	Remove(code string) bool
	List() []*LenientOutreachDraft
}

// MemoryLenientOutreachDraftStore keeps records in memory, in the order they were first saved.
type MemoryLenientOutreachDraftStore struct {
	Items map[string]*LenientOutreachDraft
	Order []string
}

var _ LenientOutreachDraftStore = (*MemoryLenientOutreachDraftStore)(nil)

func (m *MemoryLenientOutreachDraftStore) Find(code string) (*LenientOutreachDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientOutreachDraftStore) Save(item *LenientOutreachDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientOutreachDraftStore) Remove(code string) bool {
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

func (m *MemoryLenientOutreachDraftStore) List() []*LenientOutreachDraft {
	out := []*LenientOutreachDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientOutreachDraftStore() LenientOutreachDraftStore {
	return &MemoryLenientOutreachDraftStore{Items: map[string]*LenientOutreachDraft{}, Order: []string{}}
}

// CachedLenientOutreachDraftStore serves reads from a short-lived cache in front of another store.
type CachedLenientOutreachDraftStore struct {
	Inner  LenientOutreachDraftStore
	Cache  *cache.TTLCache[*LenientOutreachDraft]
	Hits   int
	Misses int
}

var _ LenientOutreachDraftStore = (*CachedLenientOutreachDraftStore)(nil)

func (c *CachedLenientOutreachDraftStore) Find(code string) (*LenientOutreachDraft, bool) {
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

func (c *CachedLenientOutreachDraftStore) Save(item *LenientOutreachDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientOutreachDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientOutreachDraftStore) List() []*LenientOutreachDraft {
	return c.Inner.List()
}

func NewCachedLenientOutreachDraftStore(inner LenientOutreachDraftStore, ttl int, clockValue clock.Clock) LenientOutreachDraftStore {
	return &CachedLenientOutreachDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientOutreachDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientOutreachDraftQuery selects lenient outreach drafts. Empty fields match all.
type LenientOutreachDraftQuery struct {
	Segment  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (l *LenientOutreachDraftQuery) Matches(item *LenientOutreachDraft) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Cost < l.MinCost {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientOutreachDraftQuery) Apply(items []*LenientOutreachDraft) []*LenientOutreachDraft {
	matched := collections.Filter(items, func(candidate *LenientOutreachDraft) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientOutreachDrafts(store LenientOutreachDraftStore, query *LenientOutreachDraftQuery) []*LenientOutreachDraft {
	return query.Apply(store.List())
}

// LenientOutreachDraftService moves lenient outreach drafts through their life cycle and keeps a journal of
// what it did.
type LenientOutreachDraftService struct {
	Store     LenientOutreachDraftStore
	Validator *LenientOutreachDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientOutreachDraftService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientOutreachDraftService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient outreach draft %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientOutreachDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *LenientOutreachDraftService) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient outreach draft %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientOutreachDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *LenientOutreachDraftService) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientOutreachDraftService(store LenientOutreachDraftStore, clockValue clock.Clock) *LenientOutreachDraftService {
	return &LenientOutreachDraftService{
		Store:     store,
		Validator: DefaultLenientOutreachDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LenientOutreachDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyLenientOutreachDraft names the band a lenient outreach draft score falls in.
func ClassifyLenientOutreachDraft(score float64) string {
	if score < 21.6 {
		return "ok"
	}
	if score < 34.8 {
		return "minimal"
	}
	if score < 77.3 {
		return "elevated"
	}
	return "high"
}
