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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardWindowStatus where a scorecard window is in its life cycle.
type ScorecardWindowStatus string

const (
	ScorecardWindowStatusProposed  ScorecardWindowStatus = "proposed"
	ScorecardWindowStatusApproved  ScorecardWindowStatus = "approved"
	ScorecardWindowStatusRejected  ScorecardWindowStatus = "rejected"
	ScorecardWindowStatusWithdrawn ScorecardWindowStatus = "withdrawn"
)

// ScorecardWindow is a scorecard window as the scorecard team keeps it.
type ScorecardWindow struct {
	Code      string
	Title     string
	TaxCode   string
	UpdatedAt int
	BatchSize int
	Checksum  string
	Amount    float64
	Retries   int
	Status    ScorecardWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardWindow) IsTerminal() bool {
	switch s.Status {
	case ScorecardWindowStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScorecardWindow) CanMoveTo(next ScorecardWindowStatus) bool {
	switch s.Status {
	case ScorecardWindowStatusProposed:
		return next == ScorecardWindowStatusRejected || next == ScorecardWindowStatusWithdrawn
	case ScorecardWindowStatusApproved:
		return next == ScorecardWindowStatusRejected || next == ScorecardWindowStatusWithdrawn
	case ScorecardWindowStatusRejected:
		return next == ScorecardWindowStatusWithdrawn
	}
	return false
}

func (s *ScorecardWindow) MoveTo(next ScorecardWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardWindow) Label() string {
	return fmt.Sprintf("%v %v", "scorecard window", s.Code)
}

func (s *ScorecardWindow) EffectiveVolume() float64 {
	return math.Round(float64(s.BatchSize)*float64(s.UpdatedAt)*100) / 100
}

func (s *ScorecardWindow) Copy() *ScorecardWindow {
	return &ScorecardWindow{
		Code:      s.Code,
		Title:     s.Title,
		TaxCode:   s.TaxCode,
		UpdatedAt: s.UpdatedAt,
		BatchSize: s.BatchSize,
		Checksum:  s.Checksum,
		Amount:    s.Amount,
		Retries:   s.Retries,
		Status:    s.Status,
	}
}

func (s *ScorecardWindow) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScorecardWindow starts a scorecard window in status proposed.
func NewScorecardWindow(code string, title string) *ScorecardWindow {
	return &ScorecardWindow{
		Code:      code,
		Title:     title,
		TaxCode:   "",
		UpdatedAt: 0,
		BatchSize: 0,
		Checksum:  "",
		Amount:    0.0,
		Retries:   0,
		Status:    ScorecardWindowStatusProposed,
	}
}

// ScorecardWindowRule is a rule a scorecard window must pass. Check returns its problems, or none.
type ScorecardWindowRule interface {
	Check(item *ScorecardWindow) []string
}

type ScorecardWindowChecksumLengthRule struct {
	MaxLength int
}

var _ ScorecardWindowRule = (*ScorecardWindowChecksumLengthRule)(nil)

func (s *ScorecardWindowChecksumLengthRule) Check(item *ScorecardWindow) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardWindowRequiredCodeRule struct {
	Message string
}

var _ ScorecardWindowRule = (*ScorecardWindowRequiredCodeRule)(nil)

func (s *ScorecardWindowRequiredCodeRule) Check(item *ScorecardWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardWindowCodePrefixRule struct {
	Prefix string
}

var _ ScorecardWindowRule = (*ScorecardWindowCodePrefixRule)(nil)

func (s *ScorecardWindowCodePrefixRule) Check(item *ScorecardWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ScorecardWindowValidator runs every rule of a scorecard window.
type ScorecardWindowValidator struct {
	Rules []ScorecardWindowRule
}

func (s *ScorecardWindowValidator) Validate(item *ScorecardWindow) []string {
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

func (s *ScorecardWindowValidator) RequireValid(item *ScorecardWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardWindowValidator) ValidateAll(items []*ScorecardWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardWindowValidator() *ScorecardWindowValidator {
	return &ScorecardWindowValidator{
		Rules: []ScorecardWindowRule{
			&ScorecardWindowChecksumLengthRule{MaxLength: 255},
			&ScorecardWindowRequiredCodeRule{Message: "scorecard window needs an entry"},
			&ScorecardWindowCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ScorecardWindowStore keeps scorecard windows by code.
type ScorecardWindowStore interface {
	Find(code string) (*ScorecardWindow, bool)
	Save(item *ScorecardWindow)
	Remove(code string) bool
	List() []*ScorecardWindow
}

// MemoryScorecardWindowStore keeps records in memory, in the order they were first saved.
type MemoryScorecardWindowStore struct {
	Items map[string]*ScorecardWindow
	Order []string
}

var _ ScorecardWindowStore = (*MemoryScorecardWindowStore)(nil)

func (m *MemoryScorecardWindowStore) Find(code string) (*ScorecardWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardWindowStore) Save(item *ScorecardWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardWindowStore) Remove(code string) bool {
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

func (m *MemoryScorecardWindowStore) List() []*ScorecardWindow {
	out := []*ScorecardWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardWindowStore() ScorecardWindowStore {
	return &MemoryScorecardWindowStore{Items: map[string]*ScorecardWindow{}, Order: []string{}}
}

// CachedScorecardWindowStore serves reads from a short-lived cache in front of another store.
type CachedScorecardWindowStore struct {
	Inner  ScorecardWindowStore
	Cache  *cache.TTLCache[*ScorecardWindow]
	Hits   int
	Misses int
}

var _ ScorecardWindowStore = (*CachedScorecardWindowStore)(nil)

func (c *CachedScorecardWindowStore) Find(code string) (*ScorecardWindow, bool) {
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

func (c *CachedScorecardWindowStore) Save(item *ScorecardWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardWindowStore) List() []*ScorecardWindow {
	return c.Inner.List()
}

func NewCachedScorecardWindowStore(inner ScorecardWindowStore, ttl int, clockValue clock.Clock) ScorecardWindowStore {
	return &CachedScorecardWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardWindowQuery selects scorecard windows. Empty fields match all.
type ScorecardWindowQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *ScorecardWindowQuery) Matches(item *ScorecardWindow) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardWindowQuery) Apply(items []*ScorecardWindow) []*ScorecardWindow {
	matched := collections.Filter(items, func(candidate *ScorecardWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardWindows(store ScorecardWindowStore, query *ScorecardWindowQuery) []*ScorecardWindow {
	return query.Apply(store.List())
}

// ProbeScorecardWindow runs the default retry policy against a probe that succeeds late.
func ProbeScorecardWindow() int {
	policy := retry.DefaultPolicy("scorecard-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyScorecardWindow names the band a scorecard window score falls in.
func ClassifyScorecardWindow(score float64) string {
	if score < 50.2 {
		return "high"
	}
	if score < 95.3 {
		return "watch"
	}
	return "low"
}
