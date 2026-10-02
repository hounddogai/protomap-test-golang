package draft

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

// PayoutHoldThresholdStatus where a payout hold threshold is in its life cycle.
type PayoutHoldThresholdStatus string

const (
	PayoutHoldThresholdStatusOpen     PayoutHoldThresholdStatus = "open"
	PayoutHoldThresholdStatusInReview PayoutHoldThresholdStatus = "in_review"
	PayoutHoldThresholdStatusResolved PayoutHoldThresholdStatus = "resolved"
	PayoutHoldThresholdStatusReopened PayoutHoldThresholdStatus = "reopened"
	PayoutHoldThresholdStatusArchived PayoutHoldThresholdStatus = "archived"
)

// PayoutHoldThreshold is one payout hold threshold, with what the planners need to act on it.
type PayoutHoldThreshold struct {
	Code     string
	Label    string
	Score    float64
	Tags     []string
	StoreID  string
	Revision int
	Ceiling  float64
	Discount float64
	Status   PayoutHoldThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldThreshold) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldThresholdStatusArchived:
		return true
	}
	return false
}

func (p *PayoutHoldThreshold) CanMoveTo(next PayoutHoldThresholdStatus) bool {
	switch p.Status {
	case PayoutHoldThresholdStatusOpen:
		switch next {
		case PayoutHoldThresholdStatusArchived:
			return true
		}
		return false
	case PayoutHoldThresholdStatusInReview:
		return next == PayoutHoldThresholdStatusReopened
	case PayoutHoldThresholdStatusResolved:
		return next == PayoutHoldThresholdStatusReopened || next == PayoutHoldThresholdStatusArchived
	case PayoutHoldThresholdStatusReopened:
		switch next {
		case PayoutHoldThresholdStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldThreshold) MoveTo(next PayoutHoldThresholdStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold threshold %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PayoutHoldThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PayoutHoldThreshold) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PayoutHoldThreshold) WeightedLoad() float64 {
	return math.Round((p.Score-p.Ceiling)*100) / 100
}

func (p *PayoutHoldThreshold) Copy() *PayoutHoldThreshold {
	return &PayoutHoldThreshold{
		Code:     p.Code,
		Label:    p.Label,
		Score:    p.Score,
		Tags:     p.Tags,
		StoreID:  p.StoreID,
		Revision: p.Revision,
		Ceiling:  p.Ceiling,
		Discount: p.Discount,
		Status:   p.Status,
	}
}

func (p *PayoutHoldThreshold) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldThreshold starts a payout hold threshold in status open.
func NewPayoutHoldThreshold(code string, label string) *PayoutHoldThreshold {
	return &PayoutHoldThreshold{
		Code:     code,
		Label:    label,
		Score:    0.0,
		Tags:     []string{},
		StoreID:  "",
		Revision: 0,
		Ceiling:  0.0,
		Discount: 0.0,
		Status:   PayoutHoldThresholdStatusOpen,
	}
}

// PayoutHoldThresholdRule is a rule a payout hold threshold must pass. Check returns its problems, or none.
type PayoutHoldThresholdRule interface {
	Check(item *PayoutHoldThreshold) []string
}

type PayoutHoldThresholdLabelLengthRule struct {
	MaxLength int
}

var _ PayoutHoldThresholdRule = (*PayoutHoldThresholdLabelLengthRule)(nil)

func (p *PayoutHoldThresholdLabelLengthRule) Check(item *PayoutHoldThreshold) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldThresholdRevisionRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldThresholdRule = (*PayoutHoldThresholdRevisionRangeRule)(nil)

func (p *PayoutHoldThresholdRevisionRangeRule) Check(item *PayoutHoldThreshold) []string {
	value := item.Revision
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldThresholdRequiredStoreIDRule struct {
	Message string
}

var _ PayoutHoldThresholdRule = (*PayoutHoldThresholdRequiredStoreIDRule)(nil)

func (p *PayoutHoldThresholdRequiredStoreIDRule) Check(item *PayoutHoldThreshold) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldThresholdCodePrefixRule struct {
	Prefix string
}

var _ PayoutHoldThresholdRule = (*PayoutHoldThresholdCodePrefixRule)(nil)

func (p *PayoutHoldThresholdCodePrefixRule) Check(item *PayoutHoldThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PayoutHoldThresholdTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PayoutHoldThresholdRule = (*PayoutHoldThresholdTagsLimitRule)(nil)

func (p *PayoutHoldThresholdTagsLimitRule) Check(item *PayoutHoldThreshold) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PayoutHoldThresholdRequiredLabelRule struct {
	Message string
}

var _ PayoutHoldThresholdRule = (*PayoutHoldThresholdRequiredLabelRule)(nil)

func (p *PayoutHoldThresholdRequiredLabelRule) Check(item *PayoutHoldThreshold) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldThresholdValidator runs every rule of a payout hold threshold.
type PayoutHoldThresholdValidator struct {
	Rules []PayoutHoldThresholdRule
}

func (p *PayoutHoldThresholdValidator) Validate(item *PayoutHoldThreshold) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PayoutHoldThresholdValidator) RequireValid(item *PayoutHoldThreshold) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldThresholdValidator) ValidateAll(items []*PayoutHoldThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldThresholdValidator() *PayoutHoldThresholdValidator {
	return &PayoutHoldThresholdValidator{
		Rules: []PayoutHoldThresholdRule{
			&PayoutHoldThresholdLabelLengthRule{MaxLength: 255},
			&PayoutHoldThresholdRevisionRangeRule{Min: 32, Max: 64},
			&PayoutHoldThresholdRequiredStoreIDRule{Message: "payout hold threshold needs an entry"},
			&PayoutHoldThresholdCodePrefixRule{Prefix: "REF"},
			&PayoutHoldThresholdTagsLimitRule{MaxCount: 80, Banned: []string{"primary", "global"}},
			&PayoutHoldThresholdRequiredLabelRule{Message: "payout hold threshold needs an entry"},
		},
	}
}

// PayoutHoldThresholdStore keeps payout hold thresholds by code.
type PayoutHoldThresholdStore interface {
	Find(code string) (*PayoutHoldThreshold, bool)
	Save(item *PayoutHoldThreshold)
	Remove(code string) bool
	List() []*PayoutHoldThreshold
}

// MemoryPayoutHoldThresholdStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldThresholdStore struct {
	Items map[string]*PayoutHoldThreshold
	Order []string
}

var _ PayoutHoldThresholdStore = (*MemoryPayoutHoldThresholdStore)(nil)

func (m *MemoryPayoutHoldThresholdStore) Find(code string) (*PayoutHoldThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldThresholdStore) Save(item *PayoutHoldThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldThresholdStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldThresholdStore) List() []*PayoutHoldThreshold {
	out := []*PayoutHoldThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldThresholdStore() PayoutHoldThresholdStore {
	return &MemoryPayoutHoldThresholdStore{Items: map[string]*PayoutHoldThreshold{}, Order: []string{}}
}

// CachedPayoutHoldThresholdStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldThresholdStore struct {
	Inner  PayoutHoldThresholdStore
	Cache  *cache.TTLCache[*PayoutHoldThreshold]
	Hits   int
	Misses int
}

var _ PayoutHoldThresholdStore = (*CachedPayoutHoldThresholdStore)(nil)

func (c *CachedPayoutHoldThresholdStore) Find(code string) (*PayoutHoldThreshold, bool) {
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

func (c *CachedPayoutHoldThresholdStore) Save(item *PayoutHoldThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldThresholdStore) List() []*PayoutHoldThreshold {
	return c.Inner.List()
}

func NewCachedPayoutHoldThresholdStore(inner PayoutHoldThresholdStore, ttl int, clockValue clock.Clock) PayoutHoldThresholdStore {
	return &CachedPayoutHoldThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldThreshold](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldThresholdQuery selects payout hold thresholds. Empty fields match all.
type PayoutHoldThresholdQuery struct {
	Label    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldThresholdQuery) Matches(item *PayoutHoldThreshold) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Score < p.MinScore {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldThresholdQuery) Apply(items []*PayoutHoldThreshold) []*PayoutHoldThreshold {
	matched := collections.Filter(items, func(candidate *PayoutHoldThreshold) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldThresholds(store PayoutHoldThresholdStore, query *PayoutHoldThresholdQuery) []*PayoutHoldThreshold {
	return query.Apply(store.List())
}

// PayoutHoldThresholdView how screens and exports show a payout hold threshold.
type PayoutHoldThresholdView struct {
	CodeText    string
	LabelText   string
	ScoreText   string
	StoreID     string
	Revision    string
	Ceiling     string
	Discount    string
	StatusLabel string
}

func ToPayoutHoldThresholdView(item *PayoutHoldThreshold) *PayoutHoldThresholdView {
	return &PayoutHoldThresholdView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		StoreID:     item.StoreID,
		Revision:    strconv.Itoa(item.Revision),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldThresholdViews(items []*PayoutHoldThreshold) []*PayoutHoldThresholdView {
	views := []*PayoutHoldThresholdView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldThresholdView(item))
	}
	return views
}

func SumPayoutHoldThresholdView(view *PayoutHoldThresholdView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedScore + float64(parsedRevision) + parsedCeiling, nil
}

// PayoutHoldThresholdReport totals of payout hold thresholds by label.
type PayoutHoldThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldThresholdReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPayoutHoldThresholdReport(title string, items []*PayoutHoldThreshold, clockValue clock.Clock) *PayoutHoldThresholdReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PayoutHoldThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PayoutHoldThresholdBudgetFit counts how many amounts fit in a budget of 378.0, in order.
func PayoutHoldThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 378.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePayoutHoldThresholdCode puts a payout hold threshold code in its canonical PHT- form.
func NormalizePayoutHoldThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHT-") {
		return clean
	}
	return fmt.Sprintf("PHT-%v", strings.ReplaceAll(clean, " ", "-"))
}
