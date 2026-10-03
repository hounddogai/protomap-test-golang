package policy

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingSettlementPolicyRule is a rule a rolling settlement policy must pass. Check returns its problems, or
// none.
type RollingSettlementPolicyRule interface {
	Check(item *RollingSettlementPolicy) []string
}

type RollingSettlementPolicyRequiredCodeRule struct {
	Message string
}

var _ RollingSettlementPolicyRule = (*RollingSettlementPolicyRequiredCodeRule)(nil)

func (r *RollingSettlementPolicyRequiredCodeRule) Check(item *RollingSettlementPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingSettlementPolicyVersionRangeRule struct {
	Min int
	Max int
}

var _ RollingSettlementPolicyRule = (*RollingSettlementPolicyVersionRangeRule)(nil)

func (r *RollingSettlementPolicyVersionRangeRule) Check(item *RollingSettlementPolicy) []string {
	value := item.Version
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingSettlementPolicyCodePrefixRule struct {
	Prefix string
}

var _ RollingSettlementPolicyRule = (*RollingSettlementPolicyCodePrefixRule)(nil)

func (r *RollingSettlementPolicyCodePrefixRule) Check(item *RollingSettlementPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingSettlementPolicyNameLengthRule struct {
	MaxLength int
}

var _ RollingSettlementPolicyRule = (*RollingSettlementPolicyNameLengthRule)(nil)

func (r *RollingSettlementPolicyNameLengthRule) Check(item *RollingSettlementPolicy) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingSettlementPolicyValidator runs every rule of a rolling settlement policy.
type RollingSettlementPolicyValidator struct {
	Rules []RollingSettlementPolicyRule
}

func (r *RollingSettlementPolicyValidator) Validate(item *RollingSettlementPolicy) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingSettlementPolicyValidator) RequireValid(item *RollingSettlementPolicy) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingSettlementPolicyValidator) ValidateAll(items []*RollingSettlementPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingSettlementPolicyValidator() *RollingSettlementPolicyValidator {
	return &RollingSettlementPolicyValidator{
		Rules: []RollingSettlementPolicyRule{
			&RollingSettlementPolicyRequiredCodeRule{Message: "rolling settlement policy needs a value"},
			&RollingSettlementPolicyVersionRangeRule{Min: 255, Max: 86400},
			&RollingSettlementPolicyCodePrefixRule{Prefix: "ACM"},
			&RollingSettlementPolicyNameLengthRule{MaxLength: 3600},
		},
	}
}

// RollingSettlementPolicyStore keeps rolling settlement policies by code.
type RollingSettlementPolicyStore interface {
	Find(code string) (*RollingSettlementPolicy, bool)
	Save(item *RollingSettlementPolicy)
	Remove(code string) bool
	List() []*RollingSettlementPolicy
}

// MemoryRollingSettlementPolicyStore keeps records in memory, in the order they were first saved.
type MemoryRollingSettlementPolicyStore struct {
	Items map[string]*RollingSettlementPolicy
	Order []string
}

var _ RollingSettlementPolicyStore = (*MemoryRollingSettlementPolicyStore)(nil)

func (m *MemoryRollingSettlementPolicyStore) Find(code string) (*RollingSettlementPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingSettlementPolicyStore) Save(item *RollingSettlementPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingSettlementPolicyStore) Remove(code string) bool {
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

func (m *MemoryRollingSettlementPolicyStore) List() []*RollingSettlementPolicy {
	out := []*RollingSettlementPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingSettlementPolicyStore() RollingSettlementPolicyStore {
	return &MemoryRollingSettlementPolicyStore{Items: map[string]*RollingSettlementPolicy{}, Order: []string{}}
}

// CachedRollingSettlementPolicyStore serves reads from a short-lived cache in front of another store.
type CachedRollingSettlementPolicyStore struct {
	Inner  RollingSettlementPolicyStore
	Cache  *cache.TTLCache[*RollingSettlementPolicy]
	Hits   int
	Misses int
}

var _ RollingSettlementPolicyStore = (*CachedRollingSettlementPolicyStore)(nil)

func (c *CachedRollingSettlementPolicyStore) Find(code string) (*RollingSettlementPolicy, bool) {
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

func (c *CachedRollingSettlementPolicyStore) Save(item *RollingSettlementPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingSettlementPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingSettlementPolicyStore) List() []*RollingSettlementPolicy {
	return c.Inner.List()
}

func NewCachedRollingSettlementPolicyStore(inner RollingSettlementPolicyStore, ttl int, clockValue clock.Clock) RollingSettlementPolicyStore {
	return &CachedRollingSettlementPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingSettlementPolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingSettlementPolicyQuery selects rolling settlement policies. Empty fields match all.
type RollingSettlementPolicyQuery struct {
	Locale     string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (r *RollingSettlementPolicyQuery) Matches(item *RollingSettlementPolicy) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.Version < r.MinVersion {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingSettlementPolicyQuery) Apply(items []*RollingSettlementPolicy) []*RollingSettlementPolicy {
	matched := collections.Filter(items, func(candidate *RollingSettlementPolicy) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingSettlementPolicies(store RollingSettlementPolicyStore, query *RollingSettlementPolicyQuery) []*RollingSettlementPolicy {
	return query.Apply(store.List())
}

// RollingSettlementPolicyView how screens and exports show a rolling settlement policy.
type RollingSettlementPolicyView struct {
	Code         string
	Name         string
	LimitText    string
	VersionText  string
	Locale       string
	CategoryText string
	Currency     string
	Priority     string
	StatusLabel  string
}

func ToRollingSettlementPolicyView(item *RollingSettlementPolicy) *RollingSettlementPolicyView {
	return &RollingSettlementPolicyView{
		Code:         item.Code,
		Name:         item.Name,
		LimitText:    strconv.Itoa(item.Limit),
		VersionText:  strconv.Itoa(item.Version),
		Locale:       item.Locale,
		CategoryText: item.Category,
		Currency:     item.Currency,
		Priority:     strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingSettlementPolicyViews(items []*RollingSettlementPolicy) []*RollingSettlementPolicyView {
	views := []*RollingSettlementPolicyView{}
	for _, item := range items {
		views = append(views, ToRollingSettlementPolicyView(item))
	}
	return views
}

func SumRollingSettlementPolicyView(view *RollingSettlementPolicyView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedLimit) + float64(parsedVersion) + float64(parsedPriority), nil
}

// RollingSettlementPolicyService moves rolling settlement policies through their life cycle and keeps a
// journal of what it did.
type RollingSettlementPolicyService struct {
	Store     RollingSettlementPolicyStore
	Validator *RollingSettlementPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingSettlementPolicyService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingSettlementPolicyService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling settlement policy %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingSettlementPolicyStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RollingSettlementPolicyService) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling settlement policy %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingSettlementPolicyStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RollingSettlementPolicyService) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRollingSettlementPolicyService(store RollingSettlementPolicyStore, clockValue clock.Clock) *RollingSettlementPolicyService {
	return &RollingSettlementPolicyService{
		Store:     store,
		Validator: DefaultRollingSettlementPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRollingSettlementPolicy names the band a rolling settlement policy score falls in.
func ClassifyRollingSettlementPolicy(score float64) string {
	if score < 18.4 {
		return "critical"
	}
	if score < 78.5 {
		return "high"
	}
	if score < 91.6 {
		return "minimal"
	}
	return "medium"
}

func RollingSettlementPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
