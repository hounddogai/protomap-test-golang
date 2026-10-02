package quota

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

// PickupSlotRequestStatus where a pickup slot request is in its life cycle.
type PickupSlotRequestStatus string

const (
	PickupSlotRequestStatusOpen     PickupSlotRequestStatus = "open"
	PickupSlotRequestStatusInReview PickupSlotRequestStatus = "in_review"
	PickupSlotRequestStatusResolved PickupSlotRequestStatus = "resolved"
	PickupSlotRequestStatusReopened PickupSlotRequestStatus = "reopened"
	PickupSlotRequestStatusArchived PickupSlotRequestStatus = "archived"
)

// PickupSlotRequest is the record of a pickup slot request and its current status.
type PickupSlotRequest struct {
	Code   string
	Title  string
	Budget float64
	Region string
	Weight float64
	Locale string
	Status PickupSlotRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotRequest) IsTerminal() bool {
	switch p.Status {
	case PickupSlotRequestStatusArchived:
		return true
	}
	return false
}

func (p *PickupSlotRequest) CanMoveTo(next PickupSlotRequestStatus) bool {
	switch p.Status {
	case PickupSlotRequestStatusOpen:
		return next == PickupSlotRequestStatusInReview || next == PickupSlotRequestStatusReopened
	case PickupSlotRequestStatusInReview:
		switch next {
		case PickupSlotRequestStatusReopened, PickupSlotRequestStatusArchived:
			return true
		}
		return false
	case PickupSlotRequestStatusResolved:
		switch next {
		case PickupSlotRequestStatusReopened:
			return true
		}
		return false
	case PickupSlotRequestStatusReopened:
		switch next {
		case PickupSlotRequestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotRequest) MoveTo(next PickupSlotRequestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot request %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotRequest) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot request", p.Code)
}

func (p *PickupSlotRequest) AdjustedVolume() float64 {
	return math.Round(p.Weight*p.Budget*100) / 100
}

func (p *PickupSlotRequest) Copy() *PickupSlotRequest {
	return &PickupSlotRequest{
		Code:   p.Code,
		Title:  p.Title,
		Budget: p.Budget,
		Region: p.Region,
		Weight: p.Weight,
		Locale: p.Locale,
		Status: p.Status,
	}
}

func (p *PickupSlotRequest) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPickupSlotRequest starts a pickup slot request in status open.
func NewPickupSlotRequest(code string, title string) *PickupSlotRequest {
	return &PickupSlotRequest{
		Code:   code,
		Title:  title,
		Budget: 0.0,
		Region: "",
		Weight: 0.0,
		Locale: "",
		Status: PickupSlotRequestStatusOpen,
	}
}

// PickupSlotRequestRule is a rule a pickup slot request must pass. Check returns its problems, or none.
type PickupSlotRequestRule interface {
	Check(item *PickupSlotRequest) []string
}

type PickupSlotRequestCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotRequestRule = (*PickupSlotRequestCodePrefixRule)(nil)

func (p *PickupSlotRequestCodePrefixRule) Check(item *PickupSlotRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotRequestRequiredTitleRule struct {
	Message string
}

var _ PickupSlotRequestRule = (*PickupSlotRequestRequiredTitleRule)(nil)

func (p *PickupSlotRequestRequiredTitleRule) Check(item *PickupSlotRequest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotRequestRequiredRegionRule struct {
	Message string
}

var _ PickupSlotRequestRule = (*PickupSlotRequestRequiredRegionRule)(nil)

func (p *PickupSlotRequestRequiredRegionRule) Check(item *PickupSlotRequest) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotRequestLocaleLengthRule struct {
	MaxLength int
}

var _ PickupSlotRequestRule = (*PickupSlotRequestLocaleLengthRule)(nil)

func (p *PickupSlotRequestLocaleLengthRule) Check(item *PickupSlotRequest) []string {
	size := len(item.Locale)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotRequestRequiredCodeRule struct {
	Message string
}

var _ PickupSlotRequestRule = (*PickupSlotRequestRequiredCodeRule)(nil)

func (p *PickupSlotRequestRequiredCodeRule) Check(item *PickupSlotRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotRequestRequiredLocaleRule struct {
	Message string
}

var _ PickupSlotRequestRule = (*PickupSlotRequestRequiredLocaleRule)(nil)

func (p *PickupSlotRequestRequiredLocaleRule) Check(item *PickupSlotRequest) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PickupSlotRequestValidator runs every rule of a pickup slot request.
type PickupSlotRequestValidator struct {
	Rules []PickupSlotRequestRule
}

func (p *PickupSlotRequestValidator) Validate(item *PickupSlotRequest) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotRequestValidator) RequireValid(item *PickupSlotRequest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotRequestValidator) ValidateAll(items []*PickupSlotRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotRequestValidator() *PickupSlotRequestValidator {
	return &PickupSlotRequestValidator{
		Rules: []PickupSlotRequestRule{
			&PickupSlotRequestCodePrefixRule{Prefix: "ACM"},
			&PickupSlotRequestRequiredTitleRule{Message: "pickup slot request needs an entry"},
			&PickupSlotRequestRequiredRegionRule{Message: "pickup slot request needs an entry"},
			&PickupSlotRequestLocaleLengthRule{MaxLength: 86400},
			&PickupSlotRequestRequiredCodeRule{Message: "pickup slot request needs a value"},
			&PickupSlotRequestRequiredLocaleRule{Message: "pickup slot request needs this field"},
		},
	}
}

// PickupSlotRequestStore keeps pickup slot requests by code.
type PickupSlotRequestStore interface {
	Find(code string) (*PickupSlotRequest, bool)
	Save(item *PickupSlotRequest)
	Remove(code string) bool
	List() []*PickupSlotRequest
}

// MemoryPickupSlotRequestStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotRequestStore struct {
	Items map[string]*PickupSlotRequest
	Order []string
}

var _ PickupSlotRequestStore = (*MemoryPickupSlotRequestStore)(nil)

func (m *MemoryPickupSlotRequestStore) Find(code string) (*PickupSlotRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotRequestStore) Save(item *PickupSlotRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotRequestStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotRequestStore) List() []*PickupSlotRequest {
	out := []*PickupSlotRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotRequestStore() PickupSlotRequestStore {
	return &MemoryPickupSlotRequestStore{Items: map[string]*PickupSlotRequest{}, Order: []string{}}
}

// CachedPickupSlotRequestStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotRequestStore struct {
	Inner  PickupSlotRequestStore
	Cache  *cache.TTLCache[*PickupSlotRequest]
	Hits   int
	Misses int
}

var _ PickupSlotRequestStore = (*CachedPickupSlotRequestStore)(nil)

func (c *CachedPickupSlotRequestStore) Find(code string) (*PickupSlotRequest, bool) {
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

func (c *CachedPickupSlotRequestStore) Save(item *PickupSlotRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotRequestStore) List() []*PickupSlotRequest {
	return c.Inner.List()
}

func NewCachedPickupSlotRequestStore(inner PickupSlotRequestStore, ttl int, clockValue clock.Clock) PickupSlotRequestStore {
	return &CachedPickupSlotRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotRequest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotRequestQuery selects pickup slot requests. Empty fields match all.
type PickupSlotRequestQuery struct {
	Region    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (p *PickupSlotRequestQuery) Matches(item *PickupSlotRequest) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Weight < p.MinWeight {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotRequestQuery) Apply(items []*PickupSlotRequest) []*PickupSlotRequest {
	matched := collections.Filter(items, func(candidate *PickupSlotRequest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotRequests(store PickupSlotRequestStore, query *PickupSlotRequestQuery) []*PickupSlotRequest {
	return query.Apply(store.List())
}

// PickupSlotRequestView how screens and exports show a pickup slot request.
type PickupSlotRequestView struct {
	Code        string
	Title       string
	Budget      string
	Region      string
	Weight      string
	Locale      string
	StatusLabel string
}

func ToPickupSlotRequestView(item *PickupSlotRequest) *PickupSlotRequestView {
	return &PickupSlotRequestView{
		Code:        item.Code,
		Title:       item.Title,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Region:      item.Region,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Locale:      text.Truncate(item.Locale, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotRequestViews(items []*PickupSlotRequest) []*PickupSlotRequestView {
	views := []*PickupSlotRequestView{}
	for _, item := range items {
		views = append(views, ToPickupSlotRequestView(item))
	}
	return views
}

func SumPickupSlotRequestView(view *PickupSlotRequestView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedBudget + parsedWeight, nil
}

// PickupSlotRequestReport totals of pickup slot requests by region.
type PickupSlotRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotRequestReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPickupSlotRequestReport(title string, items []*PickupSlotRequest, clockValue clock.Clock) *PickupSlotRequestReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotRequest) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PickupSlotRequestWorkflow moves pickup slot requests through their life cycle and keeps a journal of what
// it did.
type PickupSlotRequestWorkflow struct {
	Store     PickupSlotRequestStore
	Validator *PickupSlotRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotRequestWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotRequestWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot request %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotRequestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PickupSlotRequestWorkflow) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot request %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotRequestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PickupSlotRequestWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPickupSlotRequestWorkflow(store PickupSlotRequestStore, clockValue clock.Clock) *PickupSlotRequestWorkflow {
	return &PickupSlotRequestWorkflow{
		Store:     store,
		Validator: DefaultPickupSlotRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPickupSlotRequest names the band a pickup slot request score falls in.
func ClassifyPickupSlotRequest(score float64) string {
	if score < 29.2 {
		return "low"
	}
	if score < 61.2 {
		return "critical"
	}
	if score < 69.9 {
		return "watch"
	}
	return "minimal"
}

func PickupSlotRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func PickupSlotRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
