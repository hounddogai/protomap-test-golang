// Package request holds the shrink request records of storeops's shrink work, and the rules, stores, and
// calculations around them.
package request

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkRequestStatus where a shrink request is in its life cycle.
type ShrinkRequestStatus string

const (
	ShrinkRequestStatusIdle     ShrinkRequestStatus = "idle"
	ShrinkRequestStatusWarming  ShrinkRequestStatus = "warming"
	ShrinkRequestStatusReady    ShrinkRequestStatus = "ready"
	ShrinkRequestStatusDraining ShrinkRequestStatus = "draining"
	ShrinkRequestStatusStopped  ShrinkRequestStatus = "stopped"
)

// ShrinkRequest is a shrink request as the shrink team keeps it.
type ShrinkRequest struct {
	Code         string
	Label        string
	PackSize     int
	Priority     int
	DiscountRate float64
	Status       ShrinkRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkRequest) IsTerminal() bool {
	switch s.Status {
	case ShrinkRequestStatusStopped:
		return true
	}
	return false
}

func (s *ShrinkRequest) CanMoveTo(next ShrinkRequestStatus) bool {
	switch s.Status {
	case ShrinkRequestStatusIdle:
		switch next {
		case ShrinkRequestStatusDraining:
			return true
		}
		return false
	case ShrinkRequestStatusWarming:
		return next == ShrinkRequestStatusStopped
	case ShrinkRequestStatusReady:
		switch next {
		case ShrinkRequestStatusDraining, ShrinkRequestStatusStopped:
			return true
		}
		return false
	case ShrinkRequestStatusDraining:
		return next == ShrinkRequestStatusStopped
	}
	return false
}

func (s *ShrinkRequest) MoveTo(next ShrinkRequestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink request %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkRequest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShrinkRequest) ProjectedExposure() float64 {
	return math.Round(float64(s.Priority)*float64(s.PackSize)*100) / 100
}

func (s *ShrinkRequest) Copy() *ShrinkRequest {
	return &ShrinkRequest{
		Code:         s.Code,
		Label:        s.Label,
		PackSize:     s.PackSize,
		Priority:     s.Priority,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *ShrinkRequest) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShrinkRequest starts a shrink request in status idle.
func NewShrinkRequest(code string, label string) *ShrinkRequest {
	return &ShrinkRequest{
		Code:         code,
		Label:        label,
		PackSize:     0,
		Priority:     0,
		DiscountRate: 0.0,
		Status:       ShrinkRequestStatusIdle,
	}
}

// ShrinkRequestRule is a rule a shrink request must pass. Check returns its problems, or none.
type ShrinkRequestRule interface {
	Check(item *ShrinkRequest) []string
}

type ShrinkRequestDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShrinkRequestRule = (*ShrinkRequestDiscountRateRangeRule)(nil)

func (s *ShrinkRequestDiscountRateRangeRule) Check(item *ShrinkRequest) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkRequestLabelLengthRule struct {
	MaxLength int
}

var _ ShrinkRequestRule = (*ShrinkRequestLabelLengthRule)(nil)

func (s *ShrinkRequestLabelLengthRule) Check(item *ShrinkRequest) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkRequestRequiredLabelRule struct {
	Message string
}

var _ ShrinkRequestRule = (*ShrinkRequestRequiredLabelRule)(nil)

func (s *ShrinkRequestRequiredLabelRule) Check(item *ShrinkRequest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkRequestRequiredCodeRule struct {
	Message string
}

var _ ShrinkRequestRule = (*ShrinkRequestRequiredCodeRule)(nil)

func (s *ShrinkRequestRequiredCodeRule) Check(item *ShrinkRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkRequestPackSizeRangeRule struct {
	Min int
	Max int
}

var _ ShrinkRequestRule = (*ShrinkRequestPackSizeRangeRule)(nil)

func (s *ShrinkRequestPackSizeRangeRule) Check(item *ShrinkRequest) []string {
	value := item.PackSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShrinkRequestValidator runs every rule of a shrink request.
type ShrinkRequestValidator struct {
	Rules []ShrinkRequestRule
}

func (s *ShrinkRequestValidator) Validate(item *ShrinkRequest) []string {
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

func (s *ShrinkRequestValidator) RequireValid(item *ShrinkRequest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkRequestValidator) ValidateAll(items []*ShrinkRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkRequestValidator() *ShrinkRequestValidator {
	return &ShrinkRequestValidator{
		Rules: []ShrinkRequestRule{
			&ShrinkRequestDiscountRateRangeRule{Min: 9.0, Max: 1898.0},
			&ShrinkRequestLabelLengthRule{MaxLength: 86400},
			&ShrinkRequestRequiredLabelRule{Message: "shrink request needs a value"},
			&ShrinkRequestRequiredCodeRule{Message: "shrink request needs this field"},
			&ShrinkRequestPackSizeRangeRule{Min: 32, Max: 80},
		},
	}
}

// ShrinkRequestStore keeps shrink requests by code.
type ShrinkRequestStore interface {
	Find(code string) (*ShrinkRequest, bool)
	Save(item *ShrinkRequest)
	Remove(code string) bool
	List() []*ShrinkRequest
}

// MemoryShrinkRequestStore keeps records in memory, in the order they were first saved.
type MemoryShrinkRequestStore struct {
	Items map[string]*ShrinkRequest
	Order []string
}

var _ ShrinkRequestStore = (*MemoryShrinkRequestStore)(nil)

func (m *MemoryShrinkRequestStore) Find(code string) (*ShrinkRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkRequestStore) Save(item *ShrinkRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkRequestStore) Remove(code string) bool {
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

func (m *MemoryShrinkRequestStore) List() []*ShrinkRequest {
	out := []*ShrinkRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkRequestStore() ShrinkRequestStore {
	return &MemoryShrinkRequestStore{Items: map[string]*ShrinkRequest{}, Order: []string{}}
}

// CachedShrinkRequestStore serves reads from a short-lived cache in front of another store.
type CachedShrinkRequestStore struct {
	Inner  ShrinkRequestStore
	Cache  *cache.TTLCache[*ShrinkRequest]
	Hits   int
	Misses int
}

var _ ShrinkRequestStore = (*CachedShrinkRequestStore)(nil)

func (c *CachedShrinkRequestStore) Find(code string) (*ShrinkRequest, bool) {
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

func (c *CachedShrinkRequestStore) Save(item *ShrinkRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkRequestStore) List() []*ShrinkRequest {
	return c.Inner.List()
}

func NewCachedShrinkRequestStore(inner ShrinkRequestStore, ttl int, clockValue clock.Clock) ShrinkRequestStore {
	return &CachedShrinkRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkRequestQuery selects shrink requests. Empty fields match all.
type ShrinkRequestQuery struct {
	Label       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *ShrinkRequestQuery) Matches(item *ShrinkRequest) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkRequestQuery) Apply(items []*ShrinkRequest) []*ShrinkRequest {
	matched := collections.Filter(items, func(candidate *ShrinkRequest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkRequests(store ShrinkRequestStore, query *ShrinkRequestQuery) []*ShrinkRequest {
	return query.Apply(store.List())
}

// ShrinkRequestView how screens and exports show a shrink request.
type ShrinkRequestView struct {
	CodeText     string
	Label        string
	PackSize     string
	Priority     string
	DiscountRate string
	StatusLabel  string
}

func ToShrinkRequestView(item *ShrinkRequest) *ShrinkRequestView {
	return &ShrinkRequestView{
		CodeText:     item.Code,
		Label:        item.Label,
		PackSize:     strconv.Itoa(item.PackSize),
		Priority:     strconv.Itoa(item.Priority),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkRequestViews(items []*ShrinkRequest) []*ShrinkRequestView {
	views := []*ShrinkRequestView{}
	for _, item := range items {
		views = append(views, ToShrinkRequestView(item))
	}
	return views
}

func SumShrinkRequestView(view *ShrinkRequestView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedPriority) + parsedDiscountRate, nil
}

// ShrinkRequestReport totals of shrink requests by label.
type ShrinkRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkRequestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShrinkRequestReport(title string, items []*ShrinkRequest, clockValue clock.Clock) *ShrinkRequestReport {
	groups := collections.GroupBy(items, func(entry *ShrinkRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkRequest) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkRequestBudgetFit counts how many amounts fit in a budget of 51264.0, in order.
func ShrinkRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51264.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeShrinkRequestCode puts a shrink request code in its canonical SR- form.
func NormalizeShrinkRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}
