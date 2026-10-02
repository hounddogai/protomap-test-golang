// Package agreement holds the rolling competitor quote agreement records of pricingops's competitor quote
// work, and the rules, stores, and calculations around them.
package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingCompetitorQuoteAgreementStatus where a rolling competitor quote agreement is in its life cycle.
type RollingCompetitorQuoteAgreementStatus string

const (
	RollingCompetitorQuoteAgreementStatusPlanned    RollingCompetitorQuoteAgreementStatus = "planned"
	RollingCompetitorQuoteAgreementStatusScheduled  RollingCompetitorQuoteAgreementStatus = "scheduled"
	RollingCompetitorQuoteAgreementStatusInProgress RollingCompetitorQuoteAgreementStatus = "in_progress"
	RollingCompetitorQuoteAgreementStatusCompleted  RollingCompetitorQuoteAgreementStatus = "completed"
	RollingCompetitorQuoteAgreementStatusCancelled  RollingCompetitorQuoteAgreementStatus = "cancelled"
)

// RollingCompetitorQuoteAgreement is the record of a rolling competitor quote agreement and its current
// status.
type RollingCompetitorQuoteAgreement struct {
	Code         string
	Name         string
	Region       string
	Segment      string
	Retries      int
	Reviewer     string
	ReorderPoint int
	Checksum     string
	Limit        int
	Maximum      float64
	LeadTimeDays int
	Status       RollingCompetitorQuoteAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingCompetitorQuoteAgreement) IsTerminal() bool {
	switch r.Status {
	case RollingCompetitorQuoteAgreementStatusCancelled:
		return true
	}
	return false
}

func (r *RollingCompetitorQuoteAgreement) CanMoveTo(next RollingCompetitorQuoteAgreementStatus) bool {
	switch r.Status {
	case RollingCompetitorQuoteAgreementStatusPlanned:
		switch next {
		case RollingCompetitorQuoteAgreementStatusCompleted, RollingCompetitorQuoteAgreementStatusCancelled:
			return true
		}
		return false
	case RollingCompetitorQuoteAgreementStatusScheduled:
		switch next {
		case RollingCompetitorQuoteAgreementStatusInProgress, RollingCompetitorQuoteAgreementStatusCompleted:
			return true
		}
		return false
	case RollingCompetitorQuoteAgreementStatusInProgress:
		return next == RollingCompetitorQuoteAgreementStatusCompleted || next == RollingCompetitorQuoteAgreementStatusCancelled
	case RollingCompetitorQuoteAgreementStatusCompleted:
		return next == RollingCompetitorQuoteAgreementStatusCancelled
	}
	return false
}

func (r *RollingCompetitorQuoteAgreement) MoveTo(next RollingCompetitorQuoteAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling competitor quote agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingCompetitorQuoteAgreement) Label() string {
	return fmt.Sprintf("%v %v", "rolling competitor quote agreement", r.Code)
}

func (r *RollingCompetitorQuoteAgreement) AdjustedVolume() float64 {
	return math.Round((r.Maximum+float64(r.LeadTimeDays))*100) / 100
}

func (r *RollingCompetitorQuoteAgreement) Copy() *RollingCompetitorQuoteAgreement {
	return &RollingCompetitorQuoteAgreement{
		Code:         r.Code,
		Name:         r.Name,
		Region:       r.Region,
		Segment:      r.Segment,
		Retries:      r.Retries,
		Reviewer:     r.Reviewer,
		ReorderPoint: r.ReorderPoint,
		Checksum:     r.Checksum,
		Limit:        r.Limit,
		Maximum:      r.Maximum,
		LeadTimeDays: r.LeadTimeDays,
		Status:       r.Status,
	}
}

func (r *RollingCompetitorQuoteAgreement) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRollingCompetitorQuoteAgreement starts a rolling competitor quote agreement in status planned.
func NewRollingCompetitorQuoteAgreement(code string, name string) *RollingCompetitorQuoteAgreement {
	return &RollingCompetitorQuoteAgreement{
		Code:         code,
		Name:         name,
		Region:       "",
		Segment:      "",
		Retries:      0,
		Reviewer:     "",
		ReorderPoint: 0,
		Checksum:     "",
		Limit:        0,
		Maximum:      0.0,
		LeadTimeDays: 0,
		Status:       RollingCompetitorQuoteAgreementStatusPlanned,
	}
}

// RollingCompetitorQuoteAgreementRule is a rule a rolling competitor quote agreement must pass. Check returns
// its problems, or none.
type RollingCompetitorQuoteAgreementRule interface {
	Check(item *RollingCompetitorQuoteAgreement) []string
}

type RollingCompetitorQuoteAgreementCodeLengthRule struct {
	MaxLength int
}

var _ RollingCompetitorQuoteAgreementRule = (*RollingCompetitorQuoteAgreementCodeLengthRule)(nil)

func (r *RollingCompetitorQuoteAgreementCodeLengthRule) Check(item *RollingCompetitorQuoteAgreement) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCompetitorQuoteAgreementSegmentLengthRule struct {
	MaxLength int
}

var _ RollingCompetitorQuoteAgreementRule = (*RollingCompetitorQuoteAgreementSegmentLengthRule)(nil)

func (r *RollingCompetitorQuoteAgreementSegmentLengthRule) Check(item *RollingCompetitorQuoteAgreement) []string {
	size := len(item.Segment)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCompetitorQuoteAgreementNameLengthRule struct {
	MaxLength int
}

var _ RollingCompetitorQuoteAgreementRule = (*RollingCompetitorQuoteAgreementNameLengthRule)(nil)

func (r *RollingCompetitorQuoteAgreementNameLengthRule) Check(item *RollingCompetitorQuoteAgreement) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCompetitorQuoteAgreementAllowedRegionRule struct {
	Allowed []string
}

var _ RollingCompetitorQuoteAgreementRule = (*RollingCompetitorQuoteAgreementAllowedRegionRule)(nil)

func (r *RollingCompetitorQuoteAgreementAllowedRegionRule) Check(item *RollingCompetitorQuoteAgreement) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is below minimum", item.Region)}
	}
	return []string{}
}

type RollingCompetitorQuoteAgreementCodePrefixRule struct {
	Prefix string
}

var _ RollingCompetitorQuoteAgreementRule = (*RollingCompetitorQuoteAgreementCodePrefixRule)(nil)

func (r *RollingCompetitorQuoteAgreementCodePrefixRule) Check(item *RollingCompetitorQuoteAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingCompetitorQuoteAgreementRequiredCodeRule struct {
	Message string
}

var _ RollingCompetitorQuoteAgreementRule = (*RollingCompetitorQuoteAgreementRequiredCodeRule)(nil)

func (r *RollingCompetitorQuoteAgreementRequiredCodeRule) Check(item *RollingCompetitorQuoteAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingCompetitorQuoteAgreementValidator runs every rule of a rolling competitor quote agreement.
type RollingCompetitorQuoteAgreementValidator struct {
	Rules []RollingCompetitorQuoteAgreementRule
}

func (r *RollingCompetitorQuoteAgreementValidator) Validate(item *RollingCompetitorQuoteAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingCompetitorQuoteAgreementValidator) RequireValid(item *RollingCompetitorQuoteAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingCompetitorQuoteAgreementValidator) ValidateAll(items []*RollingCompetitorQuoteAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingCompetitorQuoteAgreementValidator() *RollingCompetitorQuoteAgreementValidator {
	return &RollingCompetitorQuoteAgreementValidator{
		Rules: []RollingCompetitorQuoteAgreementRule{
			&RollingCompetitorQuoteAgreementCodeLengthRule{MaxLength: 120},
			&RollingCompetitorQuoteAgreementSegmentLengthRule{MaxLength: 16},
			&RollingCompetitorQuoteAgreementNameLengthRule{MaxLength: 3600},
			&RollingCompetitorQuoteAgreementAllowedRegionRule{Allowed: []string{"weighted"}},
			&RollingCompetitorQuoteAgreementCodePrefixRule{Prefix: "REF"},
			&RollingCompetitorQuoteAgreementRequiredCodeRule{
				Message: "rolling competitor quote agreement needs an entry",
			},
		},
	}
}

// RollingCompetitorQuoteAgreementStore keeps rolling competitor quote agreements by code.
type RollingCompetitorQuoteAgreementStore interface {
	Find(code string) (*RollingCompetitorQuoteAgreement, bool)
	Save(item *RollingCompetitorQuoteAgreement)
	Remove(code string) bool
	List() []*RollingCompetitorQuoteAgreement
}

// MemoryRollingCompetitorQuoteAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRollingCompetitorQuoteAgreementStore struct {
	Items map[string]*RollingCompetitorQuoteAgreement
	Order []string
}

var _ RollingCompetitorQuoteAgreementStore = (*MemoryRollingCompetitorQuoteAgreementStore)(nil)

func (m *MemoryRollingCompetitorQuoteAgreementStore) Find(code string) (*RollingCompetitorQuoteAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingCompetitorQuoteAgreementStore) Save(item *RollingCompetitorQuoteAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingCompetitorQuoteAgreementStore) Remove(code string) bool {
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

func (m *MemoryRollingCompetitorQuoteAgreementStore) List() []*RollingCompetitorQuoteAgreement {
	out := []*RollingCompetitorQuoteAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingCompetitorQuoteAgreementStore() RollingCompetitorQuoteAgreementStore {
	return &MemoryRollingCompetitorQuoteAgreementStore{
		Items: map[string]*RollingCompetitorQuoteAgreement{},
		Order: []string{},
	}
}

// CachedRollingCompetitorQuoteAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRollingCompetitorQuoteAgreementStore struct {
	Inner  RollingCompetitorQuoteAgreementStore
	Cache  *cache.TTLCache[*RollingCompetitorQuoteAgreement]
	Hits   int
	Misses int
}

var _ RollingCompetitorQuoteAgreementStore = (*CachedRollingCompetitorQuoteAgreementStore)(nil)

func (c *CachedRollingCompetitorQuoteAgreementStore) Find(code string) (*RollingCompetitorQuoteAgreement, bool) {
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

func (c *CachedRollingCompetitorQuoteAgreementStore) Save(item *RollingCompetitorQuoteAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingCompetitorQuoteAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingCompetitorQuoteAgreementStore) List() []*RollingCompetitorQuoteAgreement {
	return c.Inner.List()
}

func NewCachedRollingCompetitorQuoteAgreementStore(inner RollingCompetitorQuoteAgreementStore, ttl int, clockValue clock.Clock) RollingCompetitorQuoteAgreementStore {
	return &CachedRollingCompetitorQuoteAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingCompetitorQuoteAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingCompetitorQuoteAgreementQuery selects rolling competitor quote agreements. Empty fields match all.
type RollingCompetitorQuoteAgreementQuery struct {
	Region     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (r *RollingCompetitorQuoteAgreementQuery) Matches(item *RollingCompetitorQuoteAgreement) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.Retries < r.MinRetries {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingCompetitorQuoteAgreementQuery) Apply(items []*RollingCompetitorQuoteAgreement) []*RollingCompetitorQuoteAgreement {
	matched := collections.Filter(items, func(candidate *RollingCompetitorQuoteAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingCompetitorQuoteAgreements(store RollingCompetitorQuoteAgreementStore, query *RollingCompetitorQuoteAgreementQuery) []*RollingCompetitorQuoteAgreement {
	return query.Apply(store.List())
}

// RollingCompetitorQuoteAgreementView how screens and exports show a rolling competitor quote agreement.
type RollingCompetitorQuoteAgreementView struct {
	Code         string
	Name         string
	Region       string
	Segment      string
	RetriesText  string
	Reviewer     string
	ReorderPoint string
	ChecksumText string
	Limit        string
	Maximum      string
	LeadTimeDays string
	StatusLabel  string
}

func ToRollingCompetitorQuoteAgreementView(item *RollingCompetitorQuoteAgreement) *RollingCompetitorQuoteAgreementView {
	return &RollingCompetitorQuoteAgreementView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		Region:       text.Truncate(item.Region, 40),
		Segment:      text.Truncate(item.Segment, 120),
		RetriesText:  strconv.Itoa(item.Retries),
		Reviewer:     item.Reviewer,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		ChecksumText: item.Checksum,
		Limit:        strconv.Itoa(item.Limit),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingCompetitorQuoteAgreementViews(items []*RollingCompetitorQuoteAgreement) []*RollingCompetitorQuoteAgreementView {
	views := []*RollingCompetitorQuoteAgreementView{}
	for _, item := range items {
		views = append(views, ToRollingCompetitorQuoteAgreementView(item))
	}
	return views
}

func SumRollingCompetitorQuoteAgreementView(view *RollingCompetitorQuoteAgreementView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedRetries) + float64(parsedReorderPoint) + float64(parsedLimit), nil
}

// RollingCompetitorQuoteAgreementReport totals of rolling competitor quote agreements by region.
type RollingCompetitorQuoteAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingCompetitorQuoteAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingCompetitorQuoteAgreementReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingCompetitorQuoteAgreementReport(title string, items []*RollingCompetitorQuoteAgreement, clockValue clock.Clock) *RollingCompetitorQuoteAgreementReport {
	groups := collections.GroupBy(items, func(entry *RollingCompetitorQuoteAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingCompetitorQuoteAgreement) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingCompetitorQuoteAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeRollingCompetitorQuoteAgreement runs the default retry policy against a probe that succeeds late.
func ProbeRollingCompetitorQuoteAgreement() int {
	policy := retry.DefaultPolicy("rolling-competitor-quote-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyRollingCompetitorQuoteAgreement names the band a rolling competitor quote agreement score falls in.
func ClassifyRollingCompetitorQuoteAgreement(score float64) string {
	if score < 20.0 {
		return "ok"
	}
	if score < 43.8 {
		return "medium"
	}
	if score < 54.5 {
		return "high"
	}
	if score < 75.6 {
		return "low"
	}
	return "elevated"
}

func RollingCompetitorQuoteAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RollingCompetitorQuoteAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
