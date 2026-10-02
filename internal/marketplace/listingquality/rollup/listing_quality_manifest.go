package rollup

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

// ListingQualityManifestStatus where a listing quality manifest is in its life cycle.
type ListingQualityManifestStatus string

const (
	ListingQualityManifestStatusNew     ListingQualityManifestStatus = "new"
	ListingQualityManifestStatusQueued  ListingQualityManifestStatus = "queued"
	ListingQualityManifestStatusRunning ListingQualityManifestStatus = "running"
	ListingQualityManifestStatusDone    ListingQualityManifestStatus = "done"
	ListingQualityManifestStatusFailed  ListingQualityManifestStatus = "failed"
)

// ListingQualityManifest is the record of a listing quality manifest and its current status.
type ListingQualityManifest struct {
	Code         string
	Label        string
	Phone        string
	Checksum     string
	ReorderPoint int
	Budget       float64
	UpdatedAt    int
	Ceiling      float64
	Notes        string
	Status       ListingQualityManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityManifest) IsTerminal() bool {
	switch l.Status {
	case ListingQualityManifestStatusFailed:
		return true
	}
	return false
}

func (l *ListingQualityManifest) CanMoveTo(next ListingQualityManifestStatus) bool {
	switch l.Status {
	case ListingQualityManifestStatusNew:
		return next == ListingQualityManifestStatusQueued
	case ListingQualityManifestStatusQueued:
		switch next {
		case ListingQualityManifestStatusRunning, ListingQualityManifestStatusDone:
			return true
		}
		return false
	case ListingQualityManifestStatusRunning:
		return next == ListingQualityManifestStatusDone || next == ListingQualityManifestStatusFailed
	case ListingQualityManifestStatusDone:
		switch next {
		case ListingQualityManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityManifest) MoveTo(next ListingQualityManifestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality manifest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality manifest", l.Code)
}

func (l *ListingQualityManifest) EffectiveExposure() float64 {
	return math.Round((l.Budget+float64(l.UpdatedAt))*100) / 100
}

func (l *ListingQualityManifest) Copy() *ListingQualityManifest {
	return &ListingQualityManifest{
		Code:         l.Code,
		Label:        l.Label,
		Phone:        l.Phone,
		Checksum:     l.Checksum,
		ReorderPoint: l.ReorderPoint,
		Budget:       l.Budget,
		UpdatedAt:    l.UpdatedAt,
		Ceiling:      l.Ceiling,
		Notes:        l.Notes,
		Status:       l.Status,
	}
}

func (l *ListingQualityManifest) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingQualityManifest starts a listing quality manifest in status new.
func NewListingQualityManifest(code string, label string) *ListingQualityManifest {
	return &ListingQualityManifest{
		Code:         code,
		Label:        label,
		Phone:        "",
		Checksum:     "",
		ReorderPoint: 0,
		Budget:       0.0,
		UpdatedAt:    0,
		Ceiling:      0.0,
		Notes:        "",
		Status:       ListingQualityManifestStatusNew,
	}
}

// ListingQualityManifestRule is a rule a listing quality manifest must pass. Check returns its problems, or
// none.
type ListingQualityManifestRule interface {
	Check(item *ListingQualityManifest) []string
}

type ListingQualityManifestRequiredChecksumRule struct {
	Message string
}

var _ ListingQualityManifestRule = (*ListingQualityManifestRequiredChecksumRule)(nil)

func (l *ListingQualityManifestRequiredChecksumRule) Check(item *ListingQualityManifest) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityManifestRequiredLabelRule struct {
	Message string
}

var _ ListingQualityManifestRule = (*ListingQualityManifestRequiredLabelRule)(nil)

func (l *ListingQualityManifestRequiredLabelRule) Check(item *ListingQualityManifest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityManifestBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityManifestRule = (*ListingQualityManifestBudgetRangeRule)(nil)

func (l *ListingQualityManifestBudgetRangeRule) Check(item *ListingQualityManifest) []string {
	value := item.Budget
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityManifestUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityManifestRule = (*ListingQualityManifestUpdatedAtRangeRule)(nil)

func (l *ListingQualityManifestUpdatedAtRangeRule) Check(item *ListingQualityManifest) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityManifestCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityManifestRule = (*ListingQualityManifestCodeLengthRule)(nil)

func (l *ListingQualityManifestCodeLengthRule) Check(item *ListingQualityManifest) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityManifestChecksumLengthRule struct {
	MaxLength int
}

var _ ListingQualityManifestRule = (*ListingQualityManifestChecksumLengthRule)(nil)

func (l *ListingQualityManifestChecksumLengthRule) Check(item *ListingQualityManifest) []string {
	size := len(item.Checksum)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityManifestValidator runs every rule of a listing quality manifest.
type ListingQualityManifestValidator struct {
	Rules []ListingQualityManifestRule
}

func (l *ListingQualityManifestValidator) Validate(item *ListingQualityManifest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityManifestValidator) RequireValid(item *ListingQualityManifest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityManifestValidator) ValidateAll(items []*ListingQualityManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityManifestValidator() *ListingQualityManifestValidator {
	return &ListingQualityManifestValidator{
		Rules: []ListingQualityManifestRule{
			&ListingQualityManifestRequiredChecksumRule{Message: "listing quality manifest needs a value"},
			&ListingQualityManifestRequiredLabelRule{Message: "listing quality manifest needs a value"},
			&ListingQualityManifestBudgetRangeRule{Min: 7.4, Max: 292.0},
			&ListingQualityManifestUpdatedAtRangeRule{Min: 32, Max: 3600},
			&ListingQualityManifestCodeLengthRule{MaxLength: 80},
			&ListingQualityManifestChecksumLengthRule{MaxLength: 120},
		},
	}
}

// ListingQualityManifestStore keeps listing quality manifests by code.
type ListingQualityManifestStore interface {
	Find(code string) (*ListingQualityManifest, bool)
	Save(item *ListingQualityManifest)
	Remove(code string) bool
	List() []*ListingQualityManifest
}

// MemoryListingQualityManifestStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityManifestStore struct {
	Items map[string]*ListingQualityManifest
	Order []string
}

var _ ListingQualityManifestStore = (*MemoryListingQualityManifestStore)(nil)

func (m *MemoryListingQualityManifestStore) Find(code string) (*ListingQualityManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityManifestStore) Save(item *ListingQualityManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityManifestStore) Remove(code string) bool {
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

func (m *MemoryListingQualityManifestStore) List() []*ListingQualityManifest {
	out := []*ListingQualityManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityManifestStore() ListingQualityManifestStore {
	return &MemoryListingQualityManifestStore{Items: map[string]*ListingQualityManifest{}, Order: []string{}}
}

// CachedListingQualityManifestStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityManifestStore struct {
	Inner  ListingQualityManifestStore
	Cache  *cache.TTLCache[*ListingQualityManifest]
	Hits   int
	Misses int
}

var _ ListingQualityManifestStore = (*CachedListingQualityManifestStore)(nil)

func (c *CachedListingQualityManifestStore) Find(code string) (*ListingQualityManifest, bool) {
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

func (c *CachedListingQualityManifestStore) Save(item *ListingQualityManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityManifestStore) List() []*ListingQualityManifest {
	return c.Inner.List()
}

func NewCachedListingQualityManifestStore(inner ListingQualityManifestStore, ttl int, clockValue clock.Clock) ListingQualityManifestStore {
	return &CachedListingQualityManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityManifestQuery selects listing quality manifests. Empty fields match all.
type ListingQualityManifestQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (l *ListingQualityManifestQuery) Matches(item *ListingQualityManifest) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Ceiling < l.MinCeiling {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityManifestQuery) Apply(items []*ListingQualityManifest) []*ListingQualityManifest {
	matched := collections.Filter(items, func(candidate *ListingQualityManifest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityManifests(store ListingQualityManifestStore, query *ListingQualityManifestQuery) []*ListingQualityManifest {
	return query.Apply(store.List())
}

// ListingQualityManifestStep is one step of the listing quality manifest calculation.
type ListingQualityManifestStep interface {
	Describe() string
	Adjust(item *ListingQualityManifest, value float64) float64
}

type MinimumListingQualityManifestAdjuster struct {
	Minimum float64
}

var _ ListingQualityManifestStep = (*MinimumListingQualityManifestAdjuster)(nil)

func (m *MinimumListingQualityManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityManifestAdjuster) Adjust(item *ListingQualityManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelListingQualityManifestAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityManifestStep = (*LabelListingQualityManifestAdjuster)(nil)

func (l *LabelListingQualityManifestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelListingQualityManifestAdjuster) Adjust(item *ListingQualityManifest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ListingQualityManifestReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityManifestStep = (*ListingQualityManifestReorderPointOffsetAdjuster)(nil)

func (l *ListingQualityManifestReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", l.Weight)
}

func (l *ListingQualityManifestReorderPointOffsetAdjuster) Adjust(item *ListingQualityManifest, value float64) float64 {
	return value + float64(item.ReorderPoint)*l.Weight
}

type PercentListingQualityManifestAdjuster struct {
	Percent float64
}

var _ ListingQualityManifestStep = (*PercentListingQualityManifestAdjuster)(nil)

func (p *PercentListingQualityManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityManifestAdjuster) Adjust(item *ListingQualityManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingListingQualityManifestAdjuster struct {
	Step float64
}

var _ ListingQualityManifestStep = (*RoundingListingQualityManifestAdjuster)(nil)

func (r *RoundingListingQualityManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityManifestAdjuster) Adjust(item *ListingQualityManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapListingQualityManifestAdjuster struct {
	Cap float64
}

var _ ListingQualityManifestStep = (*CapListingQualityManifestAdjuster)(nil)

func (c *CapListingQualityManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityManifestAdjuster) Adjust(item *ListingQualityManifest, value float64) float64 {
	return min(value, c.Cap)
}

// ListingQualityManifestEngine runs the listing quality manifest steps in order and keeps a trace of each.
type ListingQualityManifestEngine struct {
	Steps   []ListingQualityManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityManifestEngine) Evaluate(item *ListingQualityManifest) float64 {
	current := item.EffectiveExposure()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityManifestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityManifestEngine) EvaluateAll(items []*ListingQualityManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualityManifestEngine() *ListingQualityManifestEngine {
	return &ListingQualityManifestEngine{
		Steps: []ListingQualityManifestStep{
			&MinimumListingQualityManifestAdjuster{Minimum: 36.8},
			&LabelListingQualityManifestAdjuster{Factors: map[string]float64{"south": 1.28, "retail": 1.35}},
			&ListingQualityManifestReorderPointOffsetAdjuster{Weight: 0.44},
			&PercentListingQualityManifestAdjuster{Percent: -8.6},
			&RoundingListingQualityManifestAdjuster{Step: 5.0},
			&CapListingQualityManifestAdjuster{Cap: 19142.0},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 19318.2,
	}
}

// ListingQualityManifestView how screens and exports show a listing quality manifest.
type ListingQualityManifestView struct {
	Code         string
	LabelText    string
	Phone        string
	Checksum     string
	ReorderPoint string
	BudgetText   string
	UpdatedAt    string
	Ceiling      string
	Notes        string
	StatusLabel  string
}

func ToListingQualityManifestView(item *ListingQualityManifest) *ListingQualityManifestView {
	return &ListingQualityManifestView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 80),
		Phone:        text.Truncate(item.Phone, 120),
		Checksum:     item.Checksum,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Notes:        item.Notes,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityManifestViews(items []*ListingQualityManifest) []*ListingQualityManifestView {
	views := []*ListingQualityManifestView{}
	for _, item := range items {
		views = append(views, ToListingQualityManifestView(item))
	}
	return views
}

func SumListingQualityManifestView(view *ListingQualityManifestView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedReorderPoint) + parsedBudget + float64(parsedUpdatedAt), nil
}

// ListingQualityManifestReport totals of listing quality manifests by label.
type ListingQualityManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityManifestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingQualityManifestReport(title string, items []*ListingQualityManifest, clockValue clock.Clock) *ListingQualityManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &ListingQualityManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeListingQualityManifestCode puts a listing quality manifest code in its canonical LQM- form.
func NormalizeListingQualityManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQM-") {
		return clean
	}
	return fmt.Sprintf("LQM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingQualityManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ListingQualityManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
