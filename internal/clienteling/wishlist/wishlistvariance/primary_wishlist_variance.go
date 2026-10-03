// Package wishlistvariance holds the primary wishlist variance records of clienteling's wishlist work, and
// the rules, stores, and calculations around them.
package wishlistvariance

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

// PrimaryWishlistVarianceStatus where a primary wishlist variance is in its life cycle.
type PrimaryWishlistVarianceStatus string

const (
	PrimaryWishlistVarianceStatusCreated   PrimaryWishlistVarianceStatus = "created"
	PrimaryWishlistVarianceStatusValidated PrimaryWishlistVarianceStatus = "validated"
	PrimaryWishlistVarianceStatusPublished PrimaryWishlistVarianceStatus = "published"
	PrimaryWishlistVarianceStatusRetired   PrimaryWishlistVarianceStatus = "retired"
)

// PrimaryWishlistVariance is a primary wishlist variance as the wishlist team keeps it.
type PrimaryWishlistVariance struct {
	Code       string
	Label      string
	Checksum   string
	Margin     float64
	WindowDays int
	Name       string
	StartsAt   int
	Version    int
	Retries    int
	Pinned     bool
	Ratio      float64
	Status     PrimaryWishlistVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryWishlistVariance) IsTerminal() bool {
	switch p.Status {
	case PrimaryWishlistVarianceStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryWishlistVariance) CanMoveTo(next PrimaryWishlistVarianceStatus) bool {
	switch p.Status {
	case PrimaryWishlistVarianceStatusCreated:
		return next == PrimaryWishlistVarianceStatusPublished
	case PrimaryWishlistVarianceStatusValidated:
		switch next {
		case PrimaryWishlistVarianceStatusPublished:
			return true
		}
		return false
	case PrimaryWishlistVarianceStatusPublished:
		switch next {
		case PrimaryWishlistVarianceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryWishlistVariance) MoveTo(next PrimaryWishlistVarianceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary wishlist variance %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	p.Version += 1
	return nil
}

func (p *PrimaryWishlistVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary wishlist variance", p.Code)
}

func (p *PrimaryWishlistVariance) NetLoad() float64 {
	return math.Round((p.Ratio-float64(p.Version))*100) / 100
}

func (p *PrimaryWishlistVariance) Copy() *PrimaryWishlistVariance {
	return &PrimaryWishlistVariance{
		Code:       p.Code,
		Label:      p.Label,
		Checksum:   p.Checksum,
		Margin:     p.Margin,
		WindowDays: p.WindowDays,
		Name:       p.Name,
		StartsAt:   p.StartsAt,
		Version:    p.Version,
		Retries:    p.Retries,
		Pinned:     p.Pinned,
		Ratio:      p.Ratio,
		Status:     p.Status,
	}
}

func (p *PrimaryWishlistVariance) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryWishlistVariance starts a primary wishlist variance in status created.
func NewPrimaryWishlistVariance(code string, label string) *PrimaryWishlistVariance {
	return &PrimaryWishlistVariance{
		Code:       code,
		Label:      label,
		Checksum:   "",
		Margin:     0.0,
		WindowDays: 0,
		Name:       "",
		StartsAt:   0,
		Version:    0,
		Retries:    0,
		Pinned:     false,
		Ratio:      0.0,
		Status:     PrimaryWishlistVarianceStatusCreated,
	}
}

// PrimaryWishlistVarianceRule is a rule a primary wishlist variance must pass. Check returns its problems, or
// none.
type PrimaryWishlistVarianceRule interface {
	Check(item *PrimaryWishlistVariance) []string
}

type PrimaryWishlistVarianceRequiredLabelRule struct {
	Message string
}

var _ PrimaryWishlistVarianceRule = (*PrimaryWishlistVarianceRequiredLabelRule)(nil)

func (p *PrimaryWishlistVarianceRequiredLabelRule) Check(item *PrimaryWishlistVariance) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryWishlistVarianceRequiredNameRule struct {
	Message string
}

var _ PrimaryWishlistVarianceRule = (*PrimaryWishlistVarianceRequiredNameRule)(nil)

func (p *PrimaryWishlistVarianceRequiredNameRule) Check(item *PrimaryWishlistVariance) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryWishlistVarianceChecksumLengthRule struct {
	MaxLength int
}

var _ PrimaryWishlistVarianceRule = (*PrimaryWishlistVarianceChecksumLengthRule)(nil)

func (p *PrimaryWishlistVarianceChecksumLengthRule) Check(item *PrimaryWishlistVariance) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryWishlistVarianceMarginRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryWishlistVarianceRule = (*PrimaryWishlistVarianceMarginRangeRule)(nil)

func (p *PrimaryWishlistVarianceMarginRangeRule) Check(item *PrimaryWishlistVariance) []string {
	value := item.Margin
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PrimaryWishlistVarianceValidator runs every rule of a primary wishlist variance.
type PrimaryWishlistVarianceValidator struct {
	Rules []PrimaryWishlistVarianceRule
}

func (p *PrimaryWishlistVarianceValidator) Validate(item *PrimaryWishlistVariance) []string {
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

func (p *PrimaryWishlistVarianceValidator) RequireValid(item *PrimaryWishlistVariance) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryWishlistVarianceValidator) ValidateAll(items []*PrimaryWishlistVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryWishlistVarianceValidator() *PrimaryWishlistVarianceValidator {
	return &PrimaryWishlistVarianceValidator{
		Rules: []PrimaryWishlistVarianceRule{
			&PrimaryWishlistVarianceRequiredLabelRule{Message: "primary wishlist variance needs an entry"},
			&PrimaryWishlistVarianceRequiredNameRule{Message: "primary wishlist variance needs this field"},
			&PrimaryWishlistVarianceChecksumLengthRule{MaxLength: 1000},
			&PrimaryWishlistVarianceMarginRangeRule{Min: 2.2, Max: 630.7},
		},
	}
}

// PrimaryWishlistVarianceStore keeps primary wishlist variances by code.
type PrimaryWishlistVarianceStore interface {
	Find(code string) (*PrimaryWishlistVariance, bool)
	Save(item *PrimaryWishlistVariance)
	Remove(code string) bool
	List() []*PrimaryWishlistVariance
}

// MemoryPrimaryWishlistVarianceStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryWishlistVarianceStore struct {
	Items map[string]*PrimaryWishlistVariance
	Order []string
}

var _ PrimaryWishlistVarianceStore = (*MemoryPrimaryWishlistVarianceStore)(nil)

func (m *MemoryPrimaryWishlistVarianceStore) Find(code string) (*PrimaryWishlistVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryWishlistVarianceStore) Save(item *PrimaryWishlistVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryWishlistVarianceStore) Remove(code string) bool {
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

func (m *MemoryPrimaryWishlistVarianceStore) List() []*PrimaryWishlistVariance {
	out := []*PrimaryWishlistVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryWishlistVarianceStore() PrimaryWishlistVarianceStore {
	return &MemoryPrimaryWishlistVarianceStore{Items: map[string]*PrimaryWishlistVariance{}, Order: []string{}}
}

// CachedPrimaryWishlistVarianceStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryWishlistVarianceStore struct {
	Inner  PrimaryWishlistVarianceStore
	Cache  *cache.TTLCache[*PrimaryWishlistVariance]
	Hits   int
	Misses int
}

var _ PrimaryWishlistVarianceStore = (*CachedPrimaryWishlistVarianceStore)(nil)

func (c *CachedPrimaryWishlistVarianceStore) Find(code string) (*PrimaryWishlistVariance, bool) {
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

func (c *CachedPrimaryWishlistVarianceStore) Save(item *PrimaryWishlistVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryWishlistVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryWishlistVarianceStore) List() []*PrimaryWishlistVariance {
	return c.Inner.List()
}

func NewCachedPrimaryWishlistVarianceStore(inner PrimaryWishlistVarianceStore, ttl int, clockValue clock.Clock) PrimaryWishlistVarianceStore {
	return &CachedPrimaryWishlistVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryWishlistVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryWishlistVarianceQuery selects primary wishlist variances. Empty fields match all.
type PrimaryWishlistVarianceQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PrimaryWishlistVarianceQuery) Matches(item *PrimaryWishlistVariance) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Margin < p.MinMargin {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryWishlistVarianceQuery) Apply(items []*PrimaryWishlistVariance) []*PrimaryWishlistVariance {
	matched := collections.Filter(items, func(candidate *PrimaryWishlistVariance) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryWishlistVariances(store PrimaryWishlistVarianceStore, query *PrimaryWishlistVarianceQuery) []*PrimaryWishlistVariance {
	return query.Apply(store.List())
}

// PrimaryWishlistVarianceView how screens and exports show a primary wishlist variance.
type PrimaryWishlistVarianceView struct {
	Code           string
	Label          string
	ChecksumText   string
	Margin         string
	WindowDaysText string
	Name           string
	StartsAtText   string
	Version        string
	Retries        string
	PinnedText     string
	RatioText      string
	StatusLabel    string
}

func ToPrimaryWishlistVarianceView(item *PrimaryWishlistVariance) *PrimaryWishlistVarianceView {
	return &PrimaryWishlistVarianceView{
		Code:           item.Code,
		Label:          item.Label,
		ChecksumText:   item.Checksum,
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Name:           item.Name,
		StartsAtText:   strconv.Itoa(item.StartsAt),
		Version:        strconv.Itoa(item.Version),
		Retries:        strconv.Itoa(item.Retries),
		PinnedText:     fmt.Sprintf("%v", item.Pinned),
		RatioText:      strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryWishlistVarianceViews(items []*PrimaryWishlistVariance) []*PrimaryWishlistVarianceView {
	views := []*PrimaryWishlistVarianceView{}
	for _, item := range items {
		views = append(views, ToPrimaryWishlistVarianceView(item))
	}
	return views
}

func SumPrimaryWishlistVarianceView(view *PrimaryWishlistVarianceView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedMargin + float64(parsedWindowDays) + float64(parsedStartsAt), nil
}

// PrimaryWishlistVarianceReport totals of primary wishlist variances by label.
type PrimaryWishlistVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryWishlistVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryWishlistVarianceReport) Render() string {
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

func BuildPrimaryWishlistVarianceReport(title string, items []*PrimaryWishlistVariance, clockValue clock.Clock) *PrimaryWishlistVarianceReport {
	groups := collections.GroupBy(items, func(entry *PrimaryWishlistVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryWishlistVariance) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryWishlistVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryWishlistVarianceService moves primary wishlist variances through their life cycle and keeps a
// journal of what it did.
type PrimaryWishlistVarianceService struct {
	Store     PrimaryWishlistVarianceStore
	Validator *PrimaryWishlistVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PrimaryWishlistVarianceService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryWishlistVarianceService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary wishlist variance %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryWishlistVarianceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PrimaryWishlistVarianceService) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary wishlist variance %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryWishlistVarianceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PrimaryWishlistVarianceService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewPrimaryWishlistVarianceService(store PrimaryWishlistVarianceStore, clockValue clock.Clock) *PrimaryWishlistVarianceService {
	return &PrimaryWishlistVarianceService{
		Store:     store,
		Validator: DefaultPrimaryWishlistVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PrimaryWishlistVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func PrimaryWishlistVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
