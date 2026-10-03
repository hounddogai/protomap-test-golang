// Package tier holds the remittance tier records of ledgerops's remittance work, and the rules, stores, and
// calculations around them.
package tier

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceTierStatus where a remittance tier is in its life cycle.
type RemittanceTierStatus string

const (
	RemittanceTierStatusCreated   RemittanceTierStatus = "created"
	RemittanceTierStatusValidated RemittanceTierStatus = "validated"
	RemittanceTierStatusPublished RemittanceTierStatus = "published"
	RemittanceTierStatusRetired   RemittanceTierStatus = "retired"
)

// RemittanceTier is the record of a remittance tier and its current status.
type RemittanceTier struct {
	Code      string
	Title     string
	Attempts  int
	PackSize  int
	ShelfCode string
	Region    string
	Cost      float64
	Approved  bool
	Status    RemittanceTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceTier) IsTerminal() bool {
	switch r.Status {
	case RemittanceTierStatusRetired:
		return true
	}
	return false
}

func (r *RemittanceTier) CanMoveTo(next RemittanceTierStatus) bool {
	switch r.Status {
	case RemittanceTierStatusCreated:
		switch next {
		case RemittanceTierStatusValidated, RemittanceTierStatusPublished:
			return true
		}
		return false
	case RemittanceTierStatusValidated:
		return next == RemittanceTierStatusPublished
	case RemittanceTierStatusPublished:
		switch next {
		case RemittanceTierStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceTier) MoveTo(next RemittanceTierStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance tier %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceTier) Label() string {
	return fmt.Sprintf("%v %v", "remittance tier", r.Code)
}

func (r *RemittanceTier) AdjustedLoad() float64 {
	return math.Round((float64(r.PackSize)-r.Cost)*100) / 100
}

func (r *RemittanceTier) Copy() *RemittanceTier {
	return &RemittanceTier{
		Code:      r.Code,
		Title:     r.Title,
		Attempts:  r.Attempts,
		PackSize:  r.PackSize,
		ShelfCode: r.ShelfCode,
		Region:    r.Region,
		Cost:      r.Cost,
		Approved:  r.Approved,
		Status:    r.Status,
	}
}

func (r *RemittanceTier) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRemittanceTier starts a remittance tier in status created.
func NewRemittanceTier(code string, title string) *RemittanceTier {
	return &RemittanceTier{
		Code:      code,
		Title:     title,
		Attempts:  0,
		PackSize:  0,
		ShelfCode: "",
		Region:    "",
		Cost:      0.0,
		Approved:  false,
		Status:    RemittanceTierStatusCreated,
	}
}

// RemittanceTierRule is a rule a remittance tier must pass. Check returns its problems, or none.
type RemittanceTierRule interface {
	Check(item *RemittanceTier) []string
}

type RemittanceTierAttemptsRangeRule struct {
	Min int
	Max int
}

var _ RemittanceTierRule = (*RemittanceTierAttemptsRangeRule)(nil)

func (r *RemittanceTierAttemptsRangeRule) Check(item *RemittanceTier) []string {
	value := item.Attempts
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceTierApprovedGuardRule struct {
	Limit int
}

var _ RemittanceTierRule = (*RemittanceTierApprovedGuardRule)(nil)

func (r *RemittanceTierApprovedGuardRule) Check(item *RemittanceTier) []string {
	if item.Approved && item.Attempts > r.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while approved", item.Attempts, r.Limit)}
	}
	return []string{}
}

type RemittanceTierCodePrefixRule struct {
	Prefix string
}

var _ RemittanceTierRule = (*RemittanceTierCodePrefixRule)(nil)

func (r *RemittanceTierCodePrefixRule) Check(item *RemittanceTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceTierRequiredRegionRule struct {
	Message string
}

var _ RemittanceTierRule = (*RemittanceTierRequiredRegionRule)(nil)

func (r *RemittanceTierRequiredRegionRule) Check(item *RemittanceTier) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceTierValidator runs every rule of a remittance tier.
type RemittanceTierValidator struct {
	Rules []RemittanceTierRule
}

func (r *RemittanceTierValidator) Validate(item *RemittanceTier) []string {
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

func (r *RemittanceTierValidator) RequireValid(item *RemittanceTier) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceTierValidator) ValidateAll(items []*RemittanceTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceTierValidator() *RemittanceTierValidator {
	return &RemittanceTierValidator{
		Rules: []RemittanceTierRule{
			&RemittanceTierAttemptsRangeRule{Min: 32, Max: 86400},
			&RemittanceTierApprovedGuardRule{Limit: 120},
			&RemittanceTierCodePrefixRule{Prefix: "REF"},
			&RemittanceTierRequiredRegionRule{Message: "remittance tier needs an entry"},
		},
	}
}

// RemittanceTierStore keeps remittance tiers by code.
type RemittanceTierStore interface {
	Find(code string) (*RemittanceTier, bool)
	Save(item *RemittanceTier)
	Remove(code string) bool
	List() []*RemittanceTier
}

// MemoryRemittanceTierStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceTierStore struct {
	Items map[string]*RemittanceTier
	Order []string
}

var _ RemittanceTierStore = (*MemoryRemittanceTierStore)(nil)

func (m *MemoryRemittanceTierStore) Find(code string) (*RemittanceTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceTierStore) Save(item *RemittanceTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceTierStore) Remove(code string) bool {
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

func (m *MemoryRemittanceTierStore) List() []*RemittanceTier {
	out := []*RemittanceTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceTierStore() RemittanceTierStore {
	return &MemoryRemittanceTierStore{Items: map[string]*RemittanceTier{}, Order: []string{}}
}

// CachedRemittanceTierStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceTierStore struct {
	Inner  RemittanceTierStore
	Cache  *cache.TTLCache[*RemittanceTier]
	Hits   int
	Misses int
}

var _ RemittanceTierStore = (*CachedRemittanceTierStore)(nil)

func (c *CachedRemittanceTierStore) Find(code string) (*RemittanceTier, bool) {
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

func (c *CachedRemittanceTierStore) Save(item *RemittanceTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceTierStore) List() []*RemittanceTier {
	return c.Inner.List()
}

func NewCachedRemittanceTierStore(inner RemittanceTierStore, ttl int, clockValue clock.Clock) RemittanceTierStore {
	return &CachedRemittanceTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceTierQuery selects remittance tiers. Empty fields match all.
type RemittanceTierQuery struct {
	Region   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (r *RemittanceTierQuery) Matches(item *RemittanceTier) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.Cost < r.MinCost {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceTierQuery) Apply(items []*RemittanceTier) []*RemittanceTier {
	matched := collections.Filter(items, func(candidate *RemittanceTier) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceTiers(store RemittanceTierStore, query *RemittanceTierQuery) []*RemittanceTier {
	return query.Apply(store.List())
}

// RemittanceTierView how screens and exports show a remittance tier.
type RemittanceTierView struct {
	Code         string
	TitleText    string
	AttemptsText string
	PackSize     string
	ShelfCode    string
	Region       string
	Cost         string
	Approved     string
	StatusLabel  string
}

func ToRemittanceTierView(item *RemittanceTier) *RemittanceTierView {
	return &RemittanceTierView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 120),
		AttemptsText: strconv.Itoa(item.Attempts),
		PackSize:     strconv.Itoa(item.PackSize),
		ShelfCode:    item.ShelfCode,
		Region:       item.Region,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceTierViews(items []*RemittanceTier) []*RemittanceTierView {
	views := []*RemittanceTierView{}
	for _, item := range items {
		views = append(views, ToRemittanceTierView(item))
	}
	return views
}

func SumRemittanceTierView(view *RemittanceTierView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedPackSize) + parsedCost, nil
}

func RemittanceTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RemittanceTierBudgetFit counts how many amounts fit in a budget of 65465.0, in order.
func RemittanceTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65465.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
