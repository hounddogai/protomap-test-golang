package assignment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityClaimStatus where a elasticity claim is in its life cycle.
type ElasticityClaimStatus string

const (
	ElasticityClaimStatusProposed  ElasticityClaimStatus = "proposed"
	ElasticityClaimStatusApproved  ElasticityClaimStatus = "approved"
	ElasticityClaimStatusRejected  ElasticityClaimStatus = "rejected"
	ElasticityClaimStatusWithdrawn ElasticityClaimStatus = "withdrawn"
)

// ElasticityClaim is a elasticity claim as the elasticity team keeps it.
type ElasticityClaim struct {
	Code      string
	Name      string
	Attempts  int
	Priority  int
	Channel   string
	Visible   bool
	Active    bool
	Threshold float64
	Timezone  string
	Country   string
	Region    string
	Status    ElasticityClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityClaim) IsTerminal() bool {
	switch e.Status {
	case ElasticityClaimStatusWithdrawn:
		return true
	}
	return false
}

func (e *ElasticityClaim) CanMoveTo(next ElasticityClaimStatus) bool {
	switch e.Status {
	case ElasticityClaimStatusProposed:
		return next == ElasticityClaimStatusApproved || next == ElasticityClaimStatusRejected
	case ElasticityClaimStatusApproved:
		return next == ElasticityClaimStatusRejected || next == ElasticityClaimStatusWithdrawn
	case ElasticityClaimStatusRejected:
		return next == ElasticityClaimStatusWithdrawn
	}
	return false
}

func (e *ElasticityClaim) MoveTo(next ElasticityClaimStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity claim %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityClaim) Label() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Name)
}

func (e *ElasticityClaim) NetLoad() float64 {
	return math.Round(float64(e.Attempts)*float64(e.Priority)*100) / 100
}

func (e *ElasticityClaim) Copy() *ElasticityClaim {
	return &ElasticityClaim{
		Code:      e.Code,
		Name:      e.Name,
		Attempts:  e.Attempts,
		Priority:  e.Priority,
		Channel:   e.Channel,
		Visible:   e.Visible,
		Active:    e.Active,
		Threshold: e.Threshold,
		Timezone:  e.Timezone,
		Country:   e.Country,
		Region:    e.Region,
		Status:    e.Status,
	}
}

func (e *ElasticityClaim) GroupKey() string {
	return text.Normalize(e.Channel)
}

// NewElasticityClaim starts a elasticity claim in status proposed.
func NewElasticityClaim(code string, name string) *ElasticityClaim {
	return &ElasticityClaim{
		Code:      code,
		Name:      name,
		Attempts:  0,
		Priority:  0,
		Channel:   "",
		Visible:   false,
		Active:    false,
		Threshold: 0.0,
		Timezone:  "",
		Country:   "",
		Region:    "",
		Status:    ElasticityClaimStatusProposed,
	}
}

// ElasticityClaimStore keeps elasticity claims by code.
type ElasticityClaimStore interface {
	Find(code string) (*ElasticityClaim, bool)
	Save(item *ElasticityClaim)
	Remove(code string) bool
	List() []*ElasticityClaim
}

// MemoryElasticityClaimStore keeps records in memory, in the order they were first saved.
type MemoryElasticityClaimStore struct {
	Items map[string]*ElasticityClaim
	Order []string
}

var _ ElasticityClaimStore = (*MemoryElasticityClaimStore)(nil)

func (m *MemoryElasticityClaimStore) Find(code string) (*ElasticityClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityClaimStore) Save(item *ElasticityClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityClaimStore) Remove(code string) bool {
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

func (m *MemoryElasticityClaimStore) List() []*ElasticityClaim {
	out := []*ElasticityClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityClaimStore() ElasticityClaimStore {
	return &MemoryElasticityClaimStore{Items: map[string]*ElasticityClaim{}, Order: []string{}}
}

// CachedElasticityClaimStore serves reads from a short-lived cache in front of another store.
type CachedElasticityClaimStore struct {
	Inner  ElasticityClaimStore
	Cache  *cache.TTLCache[*ElasticityClaim]
	Hits   int
	Misses int
}

var _ ElasticityClaimStore = (*CachedElasticityClaimStore)(nil)

func (c *CachedElasticityClaimStore) Find(code string) (*ElasticityClaim, bool) {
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

func (c *CachedElasticityClaimStore) Save(item *ElasticityClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityClaimStore) List() []*ElasticityClaim {
	return c.Inner.List()
}

func NewCachedElasticityClaimStore(inner ElasticityClaimStore, ttl int, clockValue clock.Clock) ElasticityClaimStore {
	return &CachedElasticityClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityClaimQuery selects elasticity claims. Empty fields match all.
type ElasticityClaimQuery struct {
	Channel     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (e *ElasticityClaimQuery) Matches(item *ElasticityClaim) bool {
	if e.Channel != "" && text.Normalize(item.Channel) != text.Normalize(e.Channel) {
		return false
	}
	if item.Priority < e.MinPriority {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityClaimQuery) Apply(items []*ElasticityClaim) []*ElasticityClaim {
	matched := collections.Filter(items, func(candidate *ElasticityClaim) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityClaims(store ElasticityClaimStore, query *ElasticityClaimQuery) []*ElasticityClaim {
	return query.Apply(store.List())
}

// ElasticityClaimView how screens and exports show a elasticity claim.
type ElasticityClaimView struct {
	CodeText    string
	Name        string
	Attempts    string
	Priority    string
	ChannelText string
	Visible     string
	Active      string
	Threshold   string
	Timezone    string
	Country     string
	Region      string
	StatusLabel string
}

func ToElasticityClaimView(item *ElasticityClaim) *ElasticityClaimView {
	return &ElasticityClaimView{
		CodeText:    text.Truncate(item.Code, 64),
		Name:        item.Name,
		Attempts:    strconv.Itoa(item.Attempts),
		Priority:    strconv.Itoa(item.Priority),
		ChannelText: item.Channel,
		Visible:     fmt.Sprintf("%v", item.Visible),
		Active:      fmt.Sprintf("%v", item.Active),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Timezone:    item.Timezone,
		Country:     item.Country,
		Region:      item.Region,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityClaimViews(items []*ElasticityClaim) []*ElasticityClaimView {
	views := []*ElasticityClaimView{}
	for _, item := range items {
		views = append(views, ToElasticityClaimView(item))
	}
	return views
}

func SumElasticityClaimView(view *ElasticityClaimView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedPriority) + parsedThreshold, nil
}

func ElasticityClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ElasticityClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeElasticityClaim runs the default retry policy against a probe that succeeds late.
func ProbeElasticityClaim() int {
	policy := retry.DefaultPolicy("elasticity-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyElasticityClaim names the band a elasticity claim score falls in.
func ClassifyElasticityClaim(score float64) string {
	if score < 45.9 {
		return "elevated"
	}
	if score < 66.2 {
		return "high"
	}
	if score < 75.1 {
		return "minimal"
	}
	if score < 86.0 {
		return "critical"
	}
	return "ok"
}
