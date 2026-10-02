package audit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffRequestStatus where a handoff request is in its life cycle.
type HandoffRequestStatus string

const (
	HandoffRequestStatusProposed  HandoffRequestStatus = "proposed"
	HandoffRequestStatusApproved  HandoffRequestStatus = "approved"
	HandoffRequestStatusRejected  HandoffRequestStatus = "rejected"
	HandoffRequestStatusWithdrawn HandoffRequestStatus = "withdrawn"
)

// HandoffRequest is a handoff request as the handoff team keeps it.
type HandoffRequest struct {
	Code         string
	Title        string
	StartsAt     int
	Maximum      float64
	Score        float64
	WindowDays   int
	CreatedAt    int
	Timezone     string
	Pinned       bool
	ReorderPoint int
	Budget       float64
	Status       HandoffRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffRequest) IsTerminal() bool {
	switch h.Status {
	case HandoffRequestStatusWithdrawn:
		return true
	}
	return false
}

func (h *HandoffRequest) CanMoveTo(next HandoffRequestStatus) bool {
	switch h.Status {
	case HandoffRequestStatusProposed:
		return next == HandoffRequestStatusApproved
	case HandoffRequestStatusApproved:
		return next == HandoffRequestStatusRejected
	case HandoffRequestStatusRejected:
		switch next {
		case HandoffRequestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffRequest) MoveTo(next HandoffRequestStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff request %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.StartsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffRequest) Label() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Title)
}

func (h *HandoffRequest) AdjustedVolume() float64 {
	return math.Round((h.Score+float64(h.ReorderPoint))*100) / 100
}

func (h *HandoffRequest) Copy() *HandoffRequest {
	return &HandoffRequest{
		Code:         h.Code,
		Title:        h.Title,
		StartsAt:     h.StartsAt,
		Maximum:      h.Maximum,
		Score:        h.Score,
		WindowDays:   h.WindowDays,
		CreatedAt:    h.CreatedAt,
		Timezone:     h.Timezone,
		Pinned:       h.Pinned,
		ReorderPoint: h.ReorderPoint,
		Budget:       h.Budget,
		Status:       h.Status,
	}
}

func (h *HandoffRequest) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoffRequest starts a handoff request in status proposed.
func NewHandoffRequest(code string, title string) *HandoffRequest {
	return &HandoffRequest{
		Code:         code,
		Title:        title,
		StartsAt:     0,
		Maximum:      0.0,
		Score:        0.0,
		WindowDays:   0,
		CreatedAt:    0,
		Timezone:     "",
		Pinned:       false,
		ReorderPoint: 0,
		Budget:       0.0,
		Status:       HandoffRequestStatusProposed,
	}
}

// HandoffRequestRule is a rule a handoff request must pass. Check returns its problems, or none.
type HandoffRequestRule interface {
	Check(item *HandoffRequest) []string
}

type HandoffRequestTitleLengthRule struct {
	MaxLength int
}

var _ HandoffRequestRule = (*HandoffRequestTitleLengthRule)(nil)

func (h *HandoffRequestTitleLengthRule) Check(item *HandoffRequest) []string {
	size := len(item.Title)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffRequestAllowedCodeRule struct {
	Allowed []string
}

var _ HandoffRequestRule = (*HandoffRequestAllowedCodeRule)(nil)

func (h *HandoffRequestAllowedCodeRule) Check(item *HandoffRequest) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type HandoffRequestCodeLengthRule struct {
	MaxLength int
}

var _ HandoffRequestRule = (*HandoffRequestCodeLengthRule)(nil)

func (h *HandoffRequestCodeLengthRule) Check(item *HandoffRequest) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffRequestTimezoneLengthRule struct {
	MaxLength int
}

var _ HandoffRequestRule = (*HandoffRequestTimezoneLengthRule)(nil)

func (h *HandoffRequestTimezoneLengthRule) Check(item *HandoffRequest) []string {
	size := len(item.Timezone)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffRequestValidator runs every rule of a handoff request.
type HandoffRequestValidator struct {
	Rules []HandoffRequestRule
}

func (h *HandoffRequestValidator) Validate(item *HandoffRequest) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoffRequestValidator) RequireValid(item *HandoffRequest) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffRequestValidator) ValidateAll(items []*HandoffRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffRequestValidator() *HandoffRequestValidator {
	return &HandoffRequestValidator{
		Rules: []HandoffRequestRule{
			&HandoffRequestTitleLengthRule{MaxLength: 86400},
			&HandoffRequestAllowedCodeRule{Allowed: []string{"pending", "capped"}},
			&HandoffRequestCodeLengthRule{MaxLength: 1000},
			&HandoffRequestTimezoneLengthRule{MaxLength: 32},
		},
	}
}

// HandoffRequestStore keeps handoff requests by code.
type HandoffRequestStore interface {
	Find(code string) (*HandoffRequest, bool)
	Save(item *HandoffRequest)
	Remove(code string) bool
	List() []*HandoffRequest
}

// MemoryHandoffRequestStore keeps records in memory, in the order they were first saved.
type MemoryHandoffRequestStore struct {
	Items map[string]*HandoffRequest
	Order []string
}

var _ HandoffRequestStore = (*MemoryHandoffRequestStore)(nil)

func (m *MemoryHandoffRequestStore) Find(code string) (*HandoffRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffRequestStore) Save(item *HandoffRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffRequestStore) Remove(code string) bool {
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

func (m *MemoryHandoffRequestStore) List() []*HandoffRequest {
	out := []*HandoffRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffRequestStore() HandoffRequestStore {
	return &MemoryHandoffRequestStore{Items: map[string]*HandoffRequest{}, Order: []string{}}
}

// CachedHandoffRequestStore serves reads from a short-lived cache in front of another store.
type CachedHandoffRequestStore struct {
	Inner  HandoffRequestStore
	Cache  *cache.TTLCache[*HandoffRequest]
	Hits   int
	Misses int
}

var _ HandoffRequestStore = (*CachedHandoffRequestStore)(nil)

func (c *CachedHandoffRequestStore) Find(code string) (*HandoffRequest, bool) {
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

func (c *CachedHandoffRequestStore) Save(item *HandoffRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffRequestStore) List() []*HandoffRequest {
	return c.Inner.List()
}

func NewCachedHandoffRequestStore(inner HandoffRequestStore, ttl int, clockValue clock.Clock) HandoffRequestStore {
	return &CachedHandoffRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffRequest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffRequestQuery selects handoff requests. Empty fields match all.
type HandoffRequestQuery struct {
	Title       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (h *HandoffRequestQuery) Matches(item *HandoffRequest) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.StartsAt < h.MinStartsAt {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffRequestQuery) Apply(items []*HandoffRequest) []*HandoffRequest {
	matched := collections.Filter(items, func(candidate *HandoffRequest) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffRequests(store HandoffRequestStore, query *HandoffRequestQuery) []*HandoffRequest {
	return query.Apply(store.List())
}

// HandoffRequestAdjuster is one step of the handoff request calculation.
type HandoffRequestAdjuster interface {
	Describe() string
	Adjust(item *HandoffRequest, value float64) float64
}

type HandoffRequestReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ HandoffRequestAdjuster = (*HandoffRequestReorderPointOffsetAdjuster)(nil)

func (h *HandoffRequestReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", h.Weight)
}

func (h *HandoffRequestReorderPointOffsetAdjuster) Adjust(item *HandoffRequest, value float64) float64 {
	return value + float64(item.ReorderPoint)*h.Weight
}

type TitleHandoffRequestAdjuster struct {
	Factors map[string]float64
}

var _ HandoffRequestAdjuster = (*TitleHandoffRequestAdjuster)(nil)

func (thra *TitleHandoffRequestAdjuster) Describe() string {
	return "by title"
}

func (thra *TitleHandoffRequestAdjuster) Adjust(item *HandoffRequest, value float64) float64 {
	factor, ok := thra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentHandoffRequestAdjuster struct {
	Percent float64
}

var _ HandoffRequestAdjuster = (*PercentHandoffRequestAdjuster)(nil)

func (p *PercentHandoffRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffRequestAdjuster) Adjust(item *HandoffRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapHandoffRequestAdjuster struct {
	Cap float64
}

var _ HandoffRequestAdjuster = (*CapHandoffRequestAdjuster)(nil)

func (c *CapHandoffRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffRequestAdjuster) Adjust(item *HandoffRequest, value float64) float64 {
	return min(value, c.Cap)
}

// HandoffRequestEngine runs the handoff request steps in order and keeps a trace of each.
type HandoffRequestEngine struct {
	Steps   []HandoffRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffRequestEngine) Price(item *HandoffRequest) float64 {
	current := item.AdjustedVolume()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoffRequestEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffRequestEngine) EvaluateAll(items []*HandoffRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoffRequestEngine() *HandoffRequestEngine {
	return &HandoffRequestEngine{
		Steps: []HandoffRequestAdjuster{
			&HandoffRequestReorderPointOffsetAdjuster{Weight: 0.51},
			&TitleHandoffRequestAdjuster{Factors: map[string]float64{"central": 0.96}},
			&PercentHandoffRequestAdjuster{Percent: -17.3},
			&CapHandoffRequestAdjuster{Cap: 36141.0},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 8786.8,
	}
}

// HandoffRequestView how screens and exports show a handoff request.
type HandoffRequestView struct {
	Code             string
	TitleText        string
	StartsAt         string
	Maximum          string
	ScoreText        string
	WindowDaysText   string
	CreatedAtText    string
	Timezone         string
	PinnedText       string
	ReorderPointText string
	Budget           string
	StatusLabel      string
}

func ToHandoffRequestView(item *HandoffRequest) *HandoffRequestView {
	return &HandoffRequestView{
		Code:             item.Code,
		TitleText:        item.Title,
		StartsAt:         strconv.Itoa(item.StartsAt),
		Maximum:          strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ScoreText:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		WindowDaysText:   strconv.Itoa(item.WindowDays),
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		Timezone:         item.Timezone,
		PinnedText:       fmt.Sprintf("%v", item.Pinned),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffRequestViews(items []*HandoffRequest) []*HandoffRequestView {
	views := []*HandoffRequestView{}
	for _, item := range items {
		views = append(views, ToHandoffRequestView(item))
	}
	return views
}

func SumHandoffRequestView(view *HandoffRequestView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedStartsAt) + parsedMaximum + parsedScore, nil
}

// HandoffRequestReport totals of handoff requests by title.
type HandoffRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffRequestReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoffRequestReport(title string, items []*HandoffRequest, clockValue clock.Clock) *HandoffRequestReport {
	groups := collections.GroupBy(items, func(entry *HandoffRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoffRequest) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoffRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffRequestBudgetFit counts how many amounts fit in a budget of 34547.0, in order.
func HandoffRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34547.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func HandoffRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.02
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyHandoffRequest names the band a handoff request score falls in.
func ClassifyHandoffRequest(score float64) string {
	if score < 37.8 {
		return "ok"
	}
	if score < 87.3 {
		return "watch"
	}
	return "elevated"
}

func HandoffRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
