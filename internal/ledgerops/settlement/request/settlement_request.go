// Package request holds the settlement request records of ledgerops's settlement work, and the rules, stores,
// and calculations around them.
package request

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

// SettlementRequestStatus where a settlement request is in its life cycle.
type SettlementRequestStatus string

const (
	SettlementRequestStatusOpen     SettlementRequestStatus = "open"
	SettlementRequestStatusInReview SettlementRequestStatus = "in_review"
	SettlementRequestStatusResolved SettlementRequestStatus = "resolved"
	SettlementRequestStatusReopened SettlementRequestStatus = "reopened"
	SettlementRequestStatusArchived SettlementRequestStatus = "archived"
)

// SettlementRequest is the record of a settlement request and its current status.
type SettlementRequest struct {
	Code      string
	Title     string
	Version   int
	EndsAt    int
	Tags      []string
	CreatedAt int
	Approved  bool
	Brand     string
	Timezone  string
	Status    SettlementRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementRequest) IsTerminal() bool {
	switch s.Status {
	case SettlementRequestStatusArchived:
		return true
	}
	return false
}

func (s *SettlementRequest) CanMoveTo(next SettlementRequestStatus) bool {
	switch s.Status {
	case SettlementRequestStatusOpen:
		switch next {
		case SettlementRequestStatusInReview, SettlementRequestStatusArchived:
			return true
		}
		return false
	case SettlementRequestStatusInReview:
		switch next {
		case SettlementRequestStatusResolved, SettlementRequestStatusReopened:
			return true
		}
		return false
	case SettlementRequestStatusResolved:
		return next == SettlementRequestStatusReopened || next == SettlementRequestStatusArchived
	case SettlementRequestStatusReopened:
		return next == SettlementRequestStatusArchived
	}
	return false
}

func (s *SettlementRequest) MoveTo(next SettlementRequestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement request %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *SettlementRequest) Label() string {
	return fmt.Sprintf("%v %v", "settlement request", s.Code)
}

func (s *SettlementRequest) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SettlementRequest) WeightedVolume() float64 {
	return math.Round((float64(s.CreatedAt)+float64(s.EndsAt))*100) / 100
}

func (s *SettlementRequest) Copy() *SettlementRequest {
	return &SettlementRequest{
		Code:      s.Code,
		Title:     s.Title,
		Version:   s.Version,
		EndsAt:    s.EndsAt,
		Tags:      s.Tags,
		CreatedAt: s.CreatedAt,
		Approved:  s.Approved,
		Brand:     s.Brand,
		Timezone:  s.Timezone,
		Status:    s.Status,
	}
}

func (s *SettlementRequest) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSettlementRequest starts a settlement request in status open.
func NewSettlementRequest(code string, title string) *SettlementRequest {
	return &SettlementRequest{
		Code:      code,
		Title:     title,
		Version:   0,
		EndsAt:    0,
		Tags:      []string{},
		CreatedAt: 0,
		Approved:  false,
		Brand:     "",
		Timezone:  "",
		Status:    SettlementRequestStatusOpen,
	}
}

// SettlementRequestStore keeps settlement requests by code.
type SettlementRequestStore interface {
	Find(code string) (*SettlementRequest, bool)
	Save(item *SettlementRequest)
	Remove(code string) bool
	List() []*SettlementRequest
}

// MemorySettlementRequestStore keeps records in memory, in the order they were first saved.
type MemorySettlementRequestStore struct {
	Items map[string]*SettlementRequest
	Order []string
}

var _ SettlementRequestStore = (*MemorySettlementRequestStore)(nil)

func (m *MemorySettlementRequestStore) Find(code string) (*SettlementRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementRequestStore) Save(item *SettlementRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementRequestStore) Remove(code string) bool {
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

func (m *MemorySettlementRequestStore) List() []*SettlementRequest {
	out := []*SettlementRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementRequestStore() SettlementRequestStore {
	return &MemorySettlementRequestStore{Items: map[string]*SettlementRequest{}, Order: []string{}}
}

// CachedSettlementRequestStore serves reads from a short-lived cache in front of another store.
type CachedSettlementRequestStore struct {
	Inner  SettlementRequestStore
	Cache  *cache.TTLCache[*SettlementRequest]
	Hits   int
	Misses int
}

var _ SettlementRequestStore = (*CachedSettlementRequestStore)(nil)

func (c *CachedSettlementRequestStore) Find(code string) (*SettlementRequest, bool) {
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

func (c *CachedSettlementRequestStore) Save(item *SettlementRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementRequestStore) List() []*SettlementRequest {
	return c.Inner.List()
}

func NewCachedSettlementRequestStore(inner SettlementRequestStore, ttl int, clockValue clock.Clock) SettlementRequestStore {
	return &CachedSettlementRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementRequest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementRequestQuery selects settlement requests. Empty fields match all.
type SettlementRequestQuery struct {
	Title     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (s *SettlementRequestQuery) Matches(item *SettlementRequest) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.EndsAt < s.MinEndsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementRequestQuery) Apply(items []*SettlementRequest) []*SettlementRequest {
	matched := collections.Filter(items, func(candidate *SettlementRequest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementRequests(store SettlementRequestStore, query *SettlementRequestQuery) []*SettlementRequest {
	return query.Apply(store.List())
}

// SettlementRequestAdjuster is one step of the settlement request calculation.
type SettlementRequestAdjuster interface {
	Describe() string
	Adjust(item *SettlementRequest, value float64) float64
}

type CapSettlementRequestAdjuster struct {
	Cap float64
}

var _ SettlementRequestAdjuster = (*CapSettlementRequestAdjuster)(nil)

func (c *CapSettlementRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementRequestAdjuster) Adjust(item *SettlementRequest, value float64) float64 {
	return min(value, c.Cap)
}

type TitleSettlementRequestAdjuster struct {
	Factors map[string]float64
}

var _ SettlementRequestAdjuster = (*TitleSettlementRequestAdjuster)(nil)

func (tsra *TitleSettlementRequestAdjuster) Describe() string {
	return "by title"
}

func (tsra *TitleSettlementRequestAdjuster) Adjust(item *SettlementRequest, value float64) float64 {
	factor, ok := tsra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentSettlementRequestAdjuster struct {
	Percent float64
}

var _ SettlementRequestAdjuster = (*PercentSettlementRequestAdjuster)(nil)

func (p *PercentSettlementRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementRequestAdjuster) Adjust(item *SettlementRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SettlementRequestEngine runs the settlement request steps in order and keeps a trace of each.
type SettlementRequestEngine struct {
	Steps   []SettlementRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementRequestEngine) Evaluate(item *SettlementRequest) float64 {
	current := item.WeightedVolume()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SettlementRequestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementRequestEngine) EvaluateAll(items []*SettlementRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSettlementRequestEngine() *SettlementRequestEngine {
	return &SettlementRequestEngine{
		Steps: []SettlementRequestAdjuster{
			&CapSettlementRequestAdjuster{Cap: 6266.0},
			&TitleSettlementRequestAdjuster{
				Factors: map[string]float64{"online": 1.12, "retail": 1.25, "west": 0.89},
			},
			&PercentSettlementRequestAdjuster{Percent: -6.6},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 59070.1,
	}
}

// SettlementRequestView how screens and exports show a settlement request.
type SettlementRequestView struct {
	Code         string
	Title        string
	Version      string
	EndsAtText   string
	CreatedAt    string
	ApprovedText string
	Brand        string
	Timezone     string
	StatusLabel  string
}

func ToSettlementRequestView(item *SettlementRequest) *SettlementRequestView {
	return &SettlementRequestView{
		Code:         text.Truncate(item.Code, 80),
		Title:        item.Title,
		Version:      strconv.Itoa(item.Version),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Brand:        item.Brand,
		Timezone:     item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementRequestViews(items []*SettlementRequest) []*SettlementRequestView {
	views := []*SettlementRequestView{}
	for _, item := range items {
		views = append(views, ToSettlementRequestView(item))
	}
	return views
}

func SumSettlementRequestView(view *SettlementRequestView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedVersion) + float64(parsedEndsAt) + float64(parsedCreatedAt), nil
}

// SettlementRequestBudgetFit counts how many amounts fit in a budget of 2060.0, in order.
func SettlementRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2060.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SettlementRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// NormalizeSettlementRequestCode puts a settlement request code in its canonical SR- form.
func NormalizeSettlementRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeSettlementRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
