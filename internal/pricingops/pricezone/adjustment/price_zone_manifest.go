package adjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneManifestStatus where a price zone manifest is in its life cycle.
type PriceZoneManifestStatus string

const (
	PriceZoneManifestStatusRequested PriceZoneManifestStatus = "requested"
	PriceZoneManifestStatusGranted   PriceZoneManifestStatus = "granted"
	PriceZoneManifestStatusRevoked   PriceZoneManifestStatus = "revoked"
	PriceZoneManifestStatusExpired   PriceZoneManifestStatus = "expired"
)

// PriceZoneManifest is one price zone manifest, with what the planners need to act on it.
type PriceZoneManifest struct {
	Code      string
	Title     string
	Pinned    bool
	Capacity  int
	Sequence  int
	CreatedAt int
	Segment   string
	StartsAt  int
	Rate      float64
	Revision  int
	Status    PriceZoneManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneManifest) IsTerminal() bool {
	switch p.Status {
	case PriceZoneManifestStatusExpired:
		return true
	}
	return false
}

func (p *PriceZoneManifest) CanMoveTo(next PriceZoneManifestStatus) bool {
	switch p.Status {
	case PriceZoneManifestStatusRequested:
		switch next {
		case PriceZoneManifestStatusGranted, PriceZoneManifestStatusExpired:
			return true
		}
		return false
	case PriceZoneManifestStatusGranted:
		return next == PriceZoneManifestStatusRevoked
	case PriceZoneManifestStatusRevoked:
		return next == PriceZoneManifestStatusExpired
	}
	return false
}

func (p *PriceZoneManifest) MoveTo(next PriceZoneManifestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone manifest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PriceZoneManifest) Label() string {
	return fmt.Sprintf("%v %v", "price zone manifest", p.Code)
}

func (p *PriceZoneManifest) NetLoad() float64 {
	return math.Round((float64(p.Revision)+float64(p.Capacity))*100) / 100
}

func (p *PriceZoneManifest) Copy() *PriceZoneManifest {
	return &PriceZoneManifest{
		Code:      p.Code,
		Title:     p.Title,
		Pinned:    p.Pinned,
		Capacity:  p.Capacity,
		Sequence:  p.Sequence,
		CreatedAt: p.CreatedAt,
		Segment:   p.Segment,
		StartsAt:  p.StartsAt,
		Rate:      p.Rate,
		Revision:  p.Revision,
		Status:    p.Status,
	}
}

func (p *PriceZoneManifest) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPriceZoneManifest starts a price zone manifest in status requested.
func NewPriceZoneManifest(code string, title string) *PriceZoneManifest {
	return &PriceZoneManifest{
		Code:      code,
		Title:     title,
		Pinned:    false,
		Capacity:  0,
		Sequence:  0,
		CreatedAt: 0,
		Segment:   "",
		StartsAt:  0,
		Rate:      0.0,
		Revision:  0,
		Status:    PriceZoneManifestStatusRequested,
	}
}

// PriceZoneManifestRule is a rule a price zone manifest must pass. Check returns its problems, or none.
type PriceZoneManifestRule interface {
	Check(item *PriceZoneManifest) []string
}

type PriceZoneManifestRequiredSegmentRule struct {
	Message string
}

var _ PriceZoneManifestRule = (*PriceZoneManifestRequiredSegmentRule)(nil)

func (p *PriceZoneManifestRequiredSegmentRule) Check(item *PriceZoneManifest) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneManifestRequiredCodeRule struct {
	Message string
}

var _ PriceZoneManifestRule = (*PriceZoneManifestRequiredCodeRule)(nil)

func (p *PriceZoneManifestRequiredCodeRule) Check(item *PriceZoneManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneManifestSequenceRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneManifestRule = (*PriceZoneManifestSequenceRangeRule)(nil)

func (p *PriceZoneManifestSequenceRangeRule) Check(item *PriceZoneManifest) []string {
	value := item.Sequence
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneManifestTitleLengthRule struct {
	MaxLength int
}

var _ PriceZoneManifestRule = (*PriceZoneManifestTitleLengthRule)(nil)

func (p *PriceZoneManifestTitleLengthRule) Check(item *PriceZoneManifest) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneManifestValidator runs every rule of a price zone manifest.
type PriceZoneManifestValidator struct {
	Rules []PriceZoneManifestRule
}

func (p *PriceZoneManifestValidator) Validate(item *PriceZoneManifest) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneManifestValidator) RequireValid(item *PriceZoneManifest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneManifestValidator) ValidateAll(items []*PriceZoneManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneManifestValidator() *PriceZoneManifestValidator {
	return &PriceZoneManifestValidator{
		Rules: []PriceZoneManifestRule{
			&PriceZoneManifestRequiredSegmentRule{Message: "price zone manifest needs an entry"},
			&PriceZoneManifestRequiredCodeRule{Message: "price zone manifest needs an entry"},
			&PriceZoneManifestSequenceRangeRule{Min: 80, Max: 80},
			&PriceZoneManifestTitleLengthRule{MaxLength: 3600},
		},
	}
}

// PriceZoneManifestStore keeps price zone manifests by code.
type PriceZoneManifestStore interface {
	Find(code string) (*PriceZoneManifest, bool)
	Save(item *PriceZoneManifest)
	Remove(code string) bool
	List() []*PriceZoneManifest
}

// MemoryPriceZoneManifestStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneManifestStore struct {
	Items map[string]*PriceZoneManifest
	Order []string
}

var _ PriceZoneManifestStore = (*MemoryPriceZoneManifestStore)(nil)

func (m *MemoryPriceZoneManifestStore) Find(code string) (*PriceZoneManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneManifestStore) Save(item *PriceZoneManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneManifestStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneManifestStore) List() []*PriceZoneManifest {
	out := []*PriceZoneManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneManifestStore() PriceZoneManifestStore {
	return &MemoryPriceZoneManifestStore{Items: map[string]*PriceZoneManifest{}, Order: []string{}}
}

// CachedPriceZoneManifestStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneManifestStore struct {
	Inner  PriceZoneManifestStore
	Cache  *cache.TTLCache[*PriceZoneManifest]
	Hits   int
	Misses int
}

var _ PriceZoneManifestStore = (*CachedPriceZoneManifestStore)(nil)

func (c *CachedPriceZoneManifestStore) Find(code string) (*PriceZoneManifest, bool) {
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

func (c *CachedPriceZoneManifestStore) Save(item *PriceZoneManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneManifestStore) List() []*PriceZoneManifest {
	return c.Inner.List()
}

func NewCachedPriceZoneManifestStore(inner PriceZoneManifestStore, ttl int, clockValue clock.Clock) PriceZoneManifestStore {
	return &CachedPriceZoneManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneManifestQuery selects price zone manifests. Empty fields match all.
type PriceZoneManifestQuery struct {
	Segment     string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (p *PriceZoneManifestQuery) Matches(item *PriceZoneManifest) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.Sequence < p.MinSequence {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneManifestQuery) Apply(items []*PriceZoneManifest) []*PriceZoneManifest {
	matched := collections.Filter(items, func(candidate *PriceZoneManifest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneManifests(store PriceZoneManifestStore, query *PriceZoneManifestQuery) []*PriceZoneManifest {
	return query.Apply(store.List())
}

// PriceZoneManifestView how screens and exports show a price zone manifest.
type PriceZoneManifestView struct {
	Code        string
	TitleText   string
	Pinned      string
	Capacity    string
	Sequence    string
	CreatedAt   string
	Segment     string
	StartsAt    string
	Rate        string
	Revision    string
	StatusLabel string
}

func ToPriceZoneManifestView(item *PriceZoneManifest) *PriceZoneManifestView {
	return &PriceZoneManifestView{
		Code:        item.Code,
		TitleText:   item.Title,
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Capacity:    strconv.Itoa(item.Capacity),
		Sequence:    strconv.Itoa(item.Sequence),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Segment:     item.Segment,
		StartsAt:    strconv.Itoa(item.StartsAt),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneManifestViews(items []*PriceZoneManifest) []*PriceZoneManifestView {
	views := []*PriceZoneManifestView{}
	for _, item := range items {
		views = append(views, ToPriceZoneManifestView(item))
	}
	return views
}

func SumPriceZoneManifestView(view *PriceZoneManifestView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedSequence) + float64(parsedCreatedAt), nil
}

// PriceZoneManifestReport totals of price zone manifests by segment.
type PriceZoneManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneManifestReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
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

func BuildPriceZoneManifestReport(title string, items []*PriceZoneManifest, clockValue clock.Clock) *PriceZoneManifestReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneManifest) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceZoneManifestCoordinator moves price zone manifests through their life cycle and keeps a journal of
// what it did.
type PriceZoneManifestCoordinator struct {
	Store     PriceZoneManifestStore
	Validator *PriceZoneManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PriceZoneManifestCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneManifestCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone manifest %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneManifestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PriceZoneManifestCoordinator) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone manifest %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneManifestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PriceZoneManifestCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPriceZoneManifestCoordinator(store PriceZoneManifestStore, clockValue clock.Clock) *PriceZoneManifestCoordinator {
	return &PriceZoneManifestCoordinator{
		Store:     store,
		Validator: DefaultPriceZoneManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PriceZoneManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizePriceZoneManifestCode puts a price zone manifest code in its canonical PZM- form.
func NormalizePriceZoneManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZM-") {
		return clean
	}
	return fmt.Sprintf("PZM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPriceZoneManifest names the band a price zone manifest score falls in.
func ClassifyPriceZoneManifest(score float64) string {
	if score < 2.9 {
		return "watch"
	}
	if score < 9.7 {
		return "medium"
	}
	if score < 25.5 {
		return "ok"
	}
	if score < 32.6 {
		return "minimal"
	}
	return "elevated"
}

// ProbePriceZoneManifest runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneManifest() int {
	policy := retry.DefaultPolicy("price-zone-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
