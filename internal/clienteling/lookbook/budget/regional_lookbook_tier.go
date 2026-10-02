package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalLookbookTierStatus where a regional lookbook tier is in its life cycle.
type RegionalLookbookTierStatus string

const (
	RegionalLookbookTierStatusIdle     RegionalLookbookTierStatus = "idle"
	RegionalLookbookTierStatusWarming  RegionalLookbookTierStatus = "warming"
	RegionalLookbookTierStatusReady    RegionalLookbookTierStatus = "ready"
	RegionalLookbookTierStatusDraining RegionalLookbookTierStatus = "draining"
	RegionalLookbookTierStatusStopped  RegionalLookbookTierStatus = "stopped"
)

// RegionalLookbookTier is a regional lookbook tier. Its code is unique within a tenant.
type RegionalLookbookTier struct {
	Code      string
	Name      string
	Revision  int
	Budget    float64
	Archived  bool
	StartsAt  int
	CreatedAt int
	TaxCode   string
	StoreID   string
	Status    RegionalLookbookTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalLookbookTier) IsTerminal() bool {
	switch r.Status {
	case RegionalLookbookTierStatusStopped:
		return true
	}
	return false
}

func (r *RegionalLookbookTier) CanMoveTo(next RegionalLookbookTierStatus) bool {
	switch r.Status {
	case RegionalLookbookTierStatusIdle:
		switch next {
		case RegionalLookbookTierStatusWarming, RegionalLookbookTierStatusDraining:
			return true
		}
		return false
	case RegionalLookbookTierStatusWarming:
		return next == RegionalLookbookTierStatusStopped
	case RegionalLookbookTierStatusReady:
		switch next {
		case RegionalLookbookTierStatusDraining:
			return true
		}
		return false
	case RegionalLookbookTierStatusDraining:
		return next == RegionalLookbookTierStatusStopped
	}
	return false
}

func (r *RegionalLookbookTier) MoveTo(next RegionalLookbookTierStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional lookbook tier %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	r.Revision += 1
	return nil
}

func (r *RegionalLookbookTier) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RegionalLookbookTier) AdjustedTotal() float64 {
	return math.Round((float64(r.Revision)+float64(r.CreatedAt))*100) / 100
}

func (r *RegionalLookbookTier) Copy() *RegionalLookbookTier {
	return &RegionalLookbookTier{
		Code:      r.Code,
		Name:      r.Name,
		Revision:  r.Revision,
		Budget:    r.Budget,
		Archived:  r.Archived,
		StartsAt:  r.StartsAt,
		CreatedAt: r.CreatedAt,
		TaxCode:   r.TaxCode,
		StoreID:   r.StoreID,
		Status:    r.Status,
	}
}

func (r *RegionalLookbookTier) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalLookbookTier starts a regional lookbook tier in status idle.
func NewRegionalLookbookTier(code string, name string) *RegionalLookbookTier {
	return &RegionalLookbookTier{
		Code:      code,
		Name:      name,
		Revision:  0,
		Budget:    0.0,
		Archived:  false,
		StartsAt:  0,
		CreatedAt: 0,
		TaxCode:   "",
		StoreID:   "",
		Status:    RegionalLookbookTierStatusIdle,
	}
}

// RegionalLookbookTierRule is a rule a regional lookbook tier must pass. Check returns its problems, or none.
type RegionalLookbookTierRule interface {
	Check(item *RegionalLookbookTier) []string
}

type RegionalLookbookTierRequiredCodeRule struct {
	Message string
}

var _ RegionalLookbookTierRule = (*RegionalLookbookTierRequiredCodeRule)(nil)

func (r *RegionalLookbookTierRequiredCodeRule) Check(item *RegionalLookbookTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalLookbookTierCodeLengthRule struct {
	MaxLength int
}

var _ RegionalLookbookTierRule = (*RegionalLookbookTierCodeLengthRule)(nil)

func (r *RegionalLookbookTierCodeLengthRule) Check(item *RegionalLookbookTier) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalLookbookTierArchivedGuardRule struct {
	Limit int
}

var _ RegionalLookbookTierRule = (*RegionalLookbookTierArchivedGuardRule)(nil)

func (r *RegionalLookbookTierArchivedGuardRule) Check(item *RegionalLookbookTier) []string {
	if item.Archived && item.Revision > r.Limit {
		return []string{fmt.Sprintf("revision %v exceeds %v while archived", item.Revision, r.Limit)}
	}
	return []string{}
}

// RegionalLookbookTierValidator runs every rule of a regional lookbook tier.
type RegionalLookbookTierValidator struct {
	Rules []RegionalLookbookTierRule
}

func (r *RegionalLookbookTierValidator) Validate(item *RegionalLookbookTier) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalLookbookTierValidator) RequireValid(item *RegionalLookbookTier) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalLookbookTierValidator) ValidateAll(items []*RegionalLookbookTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalLookbookTierValidator() *RegionalLookbookTierValidator {
	return &RegionalLookbookTierValidator{
		Rules: []RegionalLookbookTierRule{
			&RegionalLookbookTierRequiredCodeRule{Message: "regional lookbook tier needs an entry"},
			&RegionalLookbookTierCodeLengthRule{MaxLength: 64},
			&RegionalLookbookTierArchivedGuardRule{Limit: 32},
		},
	}
}

// RegionalLookbookTierStore keeps regional lookbook tiers by code.
type RegionalLookbookTierStore interface {
	Find(code string) (*RegionalLookbookTier, bool)
	Save(item *RegionalLookbookTier)
	Remove(code string) bool
	List() []*RegionalLookbookTier
}

// MemoryRegionalLookbookTierStore keeps records in memory, in the order they were first saved.
type MemoryRegionalLookbookTierStore struct {
	Items map[string]*RegionalLookbookTier
	Order []string
}

var _ RegionalLookbookTierStore = (*MemoryRegionalLookbookTierStore)(nil)

func (m *MemoryRegionalLookbookTierStore) Find(code string) (*RegionalLookbookTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalLookbookTierStore) Save(item *RegionalLookbookTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalLookbookTierStore) Remove(code string) bool {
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

func (m *MemoryRegionalLookbookTierStore) List() []*RegionalLookbookTier {
	out := []*RegionalLookbookTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalLookbookTierStore() RegionalLookbookTierStore {
	return &MemoryRegionalLookbookTierStore{Items: map[string]*RegionalLookbookTier{}, Order: []string{}}
}

// CachedRegionalLookbookTierStore serves reads from a short-lived cache in front of another store.
type CachedRegionalLookbookTierStore struct {
	Inner  RegionalLookbookTierStore
	Cache  *cache.TTLCache[*RegionalLookbookTier]
	Hits   int
	Misses int
}

var _ RegionalLookbookTierStore = (*CachedRegionalLookbookTierStore)(nil)

func (c *CachedRegionalLookbookTierStore) Find(code string) (*RegionalLookbookTier, bool) {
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

func (c *CachedRegionalLookbookTierStore) Save(item *RegionalLookbookTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalLookbookTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalLookbookTierStore) List() []*RegionalLookbookTier {
	return c.Inner.List()
}

func NewCachedRegionalLookbookTierStore(inner RegionalLookbookTierStore, ttl int, clockValue clock.Clock) RegionalLookbookTierStore {
	return &CachedRegionalLookbookTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalLookbookTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalLookbookTierQuery selects regional lookbook tiers. Empty fields match all.
type RegionalLookbookTierQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (r *RegionalLookbookTierQuery) Matches(item *RegionalLookbookTier) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Budget < r.MinBudget {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalLookbookTierQuery) Apply(items []*RegionalLookbookTier) []*RegionalLookbookTier {
	matched := collections.Filter(items, func(candidate *RegionalLookbookTier) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalLookbookTiers(store RegionalLookbookTierStore, query *RegionalLookbookTierQuery) []*RegionalLookbookTier {
	return query.Apply(store.List())
}

// RegionalLookbookTierView how screens and exports show a regional lookbook tier.
type RegionalLookbookTierView struct {
	Code         string
	Name         string
	Revision     string
	Budget       string
	Archived     string
	StartsAtText string
	CreatedAt    string
	TaxCode      string
	StoreID      string
	StatusLabel  string
}

func ToRegionalLookbookTierView(item *RegionalLookbookTier) *RegionalLookbookTierView {
	return &RegionalLookbookTierView{
		Code:         item.Code,
		Name:         item.Name,
		Revision:     strconv.Itoa(item.Revision),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Archived:     fmt.Sprintf("%v", item.Archived),
		StartsAtText: strconv.Itoa(item.StartsAt),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		TaxCode:      item.TaxCode,
		StoreID:      item.StoreID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalLookbookTierViews(items []*RegionalLookbookTier) []*RegionalLookbookTierView {
	views := []*RegionalLookbookTierView{}
	for _, item := range items {
		views = append(views, ToRegionalLookbookTierView(item))
	}
	return views
}

func SumRegionalLookbookTierView(view *RegionalLookbookTierView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedRevision) + parsedBudget + float64(parsedStartsAt), nil
}

func RegionalLookbookTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeRegionalLookbookTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
