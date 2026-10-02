package slot

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceBundleStatus where a remittance bundle is in its life cycle.
type RemittanceBundleStatus string

const (
	RemittanceBundleStatusProposed  RemittanceBundleStatus = "proposed"
	RemittanceBundleStatusApproved  RemittanceBundleStatus = "approved"
	RemittanceBundleStatusRejected  RemittanceBundleStatus = "rejected"
	RemittanceBundleStatusWithdrawn RemittanceBundleStatus = "withdrawn"
)

// RemittanceBundle is a remittance bundle. Its code is unique within a tenant.
type RemittanceBundle struct {
	Code        string
	Label       string
	Category    string
	Description string
	PromoCode   string
	Score       float64
	Status      RemittanceBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceBundle) IsTerminal() bool {
	switch r.Status {
	case RemittanceBundleStatusWithdrawn:
		return true
	}
	return false
}

func (r *RemittanceBundle) CanMoveTo(next RemittanceBundleStatus) bool {
	switch r.Status {
	case RemittanceBundleStatusProposed:
		switch next {
		case RemittanceBundleStatusRejected, RemittanceBundleStatusWithdrawn:
			return true
		}
		return false
	case RemittanceBundleStatusApproved:
		switch next {
		case RemittanceBundleStatusRejected:
			return true
		}
		return false
	case RemittanceBundleStatusRejected:
		return next == RemittanceBundleStatusWithdrawn
	}
	return false
}

func (r *RemittanceBundle) MoveTo(next RemittanceBundleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance bundle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "remittance bundle", r.Code)
}

func (r *RemittanceBundle) MeasuredValue() float64 {
	return r.Score
}

func (r *RemittanceBundle) Copy() *RemittanceBundle {
	return &RemittanceBundle{
		Code:        r.Code,
		Label:       r.Label,
		Category:    r.Category,
		Description: r.Description,
		PromoCode:   r.PromoCode,
		Score:       r.Score,
		Status:      r.Status,
	}
}

func (r *RemittanceBundle) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRemittanceBundle starts a remittance bundle in status proposed.
func NewRemittanceBundle(code string, label string) *RemittanceBundle {
	return &RemittanceBundle{
		Code:        code,
		Label:       label,
		Category:    "",
		Description: "",
		PromoCode:   "",
		Score:       0.0,
		Status:      RemittanceBundleStatusProposed,
	}
}

// RemittanceBundleRule is a rule a remittance bundle must pass. Check returns its problems, or none.
type RemittanceBundleRule interface {
	Check(item *RemittanceBundle) []string
}

type RemittanceBundleCategoryLengthRule struct {
	MaxLength int
}

var _ RemittanceBundleRule = (*RemittanceBundleCategoryLengthRule)(nil)

func (r *RemittanceBundleCategoryLengthRule) Check(item *RemittanceBundle) []string {
	size := len(item.Category)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceBundleRequiredDescriptionRule struct {
	Message string
}

var _ RemittanceBundleRule = (*RemittanceBundleRequiredDescriptionRule)(nil)

func (r *RemittanceBundleRequiredDescriptionRule) Check(item *RemittanceBundle) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceBundleRequiredLabelRule struct {
	Message string
}

var _ RemittanceBundleRule = (*RemittanceBundleRequiredLabelRule)(nil)

func (r *RemittanceBundleRequiredLabelRule) Check(item *RemittanceBundle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceBundleCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceBundleRule = (*RemittanceBundleCodeLengthRule)(nil)

func (r *RemittanceBundleCodeLengthRule) Check(item *RemittanceBundle) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceBundleCodePrefixRule struct {
	Prefix string
}

var _ RemittanceBundleRule = (*RemittanceBundleCodePrefixRule)(nil)

func (r *RemittanceBundleCodePrefixRule) Check(item *RemittanceBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RemittanceBundleValidator runs every rule of a remittance bundle.
type RemittanceBundleValidator struct {
	Rules []RemittanceBundleRule
}

func (r *RemittanceBundleValidator) Validate(item *RemittanceBundle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceBundleValidator) RequireValid(item *RemittanceBundle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceBundleValidator) ValidateAll(items []*RemittanceBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceBundleValidator() *RemittanceBundleValidator {
	return &RemittanceBundleValidator{
		Rules: []RemittanceBundleRule{
			&RemittanceBundleCategoryLengthRule{MaxLength: 64},
			&RemittanceBundleRequiredDescriptionRule{Message: "remittance bundle needs an entry"},
			&RemittanceBundleRequiredLabelRule{Message: "remittance bundle needs this field"},
			&RemittanceBundleCodeLengthRule{MaxLength: 255},
			&RemittanceBundleCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// RemittanceBundleStore keeps remittance bundles by code.
type RemittanceBundleStore interface {
	Find(code string) (*RemittanceBundle, bool)
	Save(item *RemittanceBundle)
	Remove(code string) bool
	List() []*RemittanceBundle
}

// MemoryRemittanceBundleStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceBundleStore struct {
	Items map[string]*RemittanceBundle
	Order []string
}

var _ RemittanceBundleStore = (*MemoryRemittanceBundleStore)(nil)

func (m *MemoryRemittanceBundleStore) Find(code string) (*RemittanceBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceBundleStore) Save(item *RemittanceBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceBundleStore) Remove(code string) bool {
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

func (m *MemoryRemittanceBundleStore) List() []*RemittanceBundle {
	out := []*RemittanceBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceBundleStore() RemittanceBundleStore {
	return &MemoryRemittanceBundleStore{Items: map[string]*RemittanceBundle{}, Order: []string{}}
}

// CachedRemittanceBundleStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceBundleStore struct {
	Inner  RemittanceBundleStore
	Cache  *cache.TTLCache[*RemittanceBundle]
	Hits   int
	Misses int
}

var _ RemittanceBundleStore = (*CachedRemittanceBundleStore)(nil)

func (c *CachedRemittanceBundleStore) Find(code string) (*RemittanceBundle, bool) {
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

func (c *CachedRemittanceBundleStore) Save(item *RemittanceBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceBundleStore) List() []*RemittanceBundle {
	return c.Inner.List()
}

func NewCachedRemittanceBundleStore(inner RemittanceBundleStore, ttl int, clockValue clock.Clock) RemittanceBundleStore {
	return &CachedRemittanceBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceBundleQuery selects remittance bundles. Empty fields match all.
type RemittanceBundleQuery struct {
	Category string
	MinScore float64
	Statuses []string
	Limit    int
}

func (r *RemittanceBundleQuery) Matches(item *RemittanceBundle) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.Score < r.MinScore {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceBundleQuery) Apply(items []*RemittanceBundle) []*RemittanceBundle {
	matched := collections.Filter(items, func(candidate *RemittanceBundle) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceBundles(store RemittanceBundleStore, query *RemittanceBundleQuery) []*RemittanceBundle {
	return query.Apply(store.List())
}

// RemittanceBundleDesk moves remittance bundles through their life cycle and keeps a journal of what it did.
type RemittanceBundleDesk struct {
	Store     RemittanceBundleStore
	Validator *RemittanceBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RemittanceBundleDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceBundleDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance bundle %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceBundleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RemittanceBundleDesk) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance bundle %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceBundleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RemittanceBundleDesk) Audit(cutoff int) int {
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

func NewRemittanceBundleDesk(store RemittanceBundleStore, clockValue clock.Clock) *RemittanceBundleDesk {
	return &RemittanceBundleDesk{
		Store:     store,
		Validator: DefaultRemittanceBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRemittanceBundle names the band a remittance bundle score falls in.
func ClassifyRemittanceBundle(score float64) string {
	if score < 28.2 {
		return "elevated"
	}
	if score < 58.2 {
		return "ok"
	}
	return "medium"
}

// ProbeRemittanceBundle runs the default retry policy against a probe that succeeds late.
func ProbeRemittanceBundle() int {
	policy := retry.DefaultPolicy("remittance-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
