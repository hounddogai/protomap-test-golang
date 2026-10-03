// Package wishlisttier holds the default wishlist tier records of clienteling's wishlist work, and the rules,
// stores, and calculations around them.
package wishlisttier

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

// DefaultWishlistTierStatus where a default wishlist tier is in its life cycle.
type DefaultWishlistTierStatus string

const (
	DefaultWishlistTierStatusNew     DefaultWishlistTierStatus = "new"
	DefaultWishlistTierStatusQueued  DefaultWishlistTierStatus = "queued"
	DefaultWishlistTierStatusRunning DefaultWishlistTierStatus = "running"
	DefaultWishlistTierStatusDone    DefaultWishlistTierStatus = "done"
	DefaultWishlistTierStatusFailed  DefaultWishlistTierStatus = "failed"
)

// DefaultWishlistTier is a default wishlist tier. Its code is unique within a tenant.
type DefaultWishlistTier struct {
	Code      string
	Name      string
	Retries   int
	Region    string
	VendorID  string
	Threshold float64
	Status    DefaultWishlistTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultWishlistTier) IsTerminal() bool {
	switch d.Status {
	case DefaultWishlistTierStatusFailed:
		return true
	}
	return false
}

func (d *DefaultWishlistTier) CanMoveTo(next DefaultWishlistTierStatus) bool {
	switch d.Status {
	case DefaultWishlistTierStatusNew:
		return next == DefaultWishlistTierStatusRunning
	case DefaultWishlistTierStatusQueued:
		switch next {
		case DefaultWishlistTierStatusDone, DefaultWishlistTierStatusFailed:
			return true
		}
		return false
	case DefaultWishlistTierStatusRunning:
		switch next {
		case DefaultWishlistTierStatusDone, DefaultWishlistTierStatusFailed:
			return true
		}
		return false
	case DefaultWishlistTierStatusDone:
		switch next {
		case DefaultWishlistTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultWishlistTier) MoveTo(next DefaultWishlistTierStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default wishlist tier %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultWishlistTier) Label() string {
	return fmt.Sprintf("%v %v", "default wishlist tier", d.Code)
}

func (d *DefaultWishlistTier) ProjectedLoad() float64 {
	return math.Round((d.Threshold+float64(d.Retries))*100) / 100
}

func (d *DefaultWishlistTier) Copy() *DefaultWishlistTier {
	return &DefaultWishlistTier{
		Code:      d.Code,
		Name:      d.Name,
		Retries:   d.Retries,
		Region:    d.Region,
		VendorID:  d.VendorID,
		Threshold: d.Threshold,
		Status:    d.Status,
	}
}

func (d *DefaultWishlistTier) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDefaultWishlistTier starts a default wishlist tier in status new.
func NewDefaultWishlistTier(code string, name string) *DefaultWishlistTier {
	return &DefaultWishlistTier{
		Code:      code,
		Name:      name,
		Retries:   0,
		Region:    "",
		VendorID:  "",
		Threshold: 0.0,
		Status:    DefaultWishlistTierStatusNew,
	}
}

// DefaultWishlistTierRule is a rule a default wishlist tier must pass. Check returns its problems, or none.
type DefaultWishlistTierRule interface {
	Check(item *DefaultWishlistTier) []string
}

type DefaultWishlistTierCodeLengthRule struct {
	MaxLength int
}

var _ DefaultWishlistTierRule = (*DefaultWishlistTierCodeLengthRule)(nil)

func (d *DefaultWishlistTierCodeLengthRule) Check(item *DefaultWishlistTier) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultWishlistTierThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultWishlistTierRule = (*DefaultWishlistTierThresholdRangeRule)(nil)

func (d *DefaultWishlistTierThresholdRangeRule) Check(item *DefaultWishlistTier) []string {
	value := item.Threshold
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultWishlistTierRequiredRegionRule struct {
	Message string
}

var _ DefaultWishlistTierRule = (*DefaultWishlistTierRequiredRegionRule)(nil)

func (d *DefaultWishlistTierRequiredRegionRule) Check(item *DefaultWishlistTier) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultWishlistTierRequiredVendorIDRule struct {
	Message string
}

var _ DefaultWishlistTierRule = (*DefaultWishlistTierRequiredVendorIDRule)(nil)

func (d *DefaultWishlistTierRequiredVendorIDRule) Check(item *DefaultWishlistTier) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultWishlistTierNameLengthRule struct {
	MaxLength int
}

var _ DefaultWishlistTierRule = (*DefaultWishlistTierNameLengthRule)(nil)

func (d *DefaultWishlistTierNameLengthRule) Check(item *DefaultWishlistTier) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultWishlistTierRegionLengthRule struct {
	MaxLength int
}

var _ DefaultWishlistTierRule = (*DefaultWishlistTierRegionLengthRule)(nil)

func (d *DefaultWishlistTierRegionLengthRule) Check(item *DefaultWishlistTier) []string {
	size := len(item.Region)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultWishlistTierValidator runs every rule of a default wishlist tier.
type DefaultWishlistTierValidator struct {
	Rules []DefaultWishlistTierRule
}

func (d *DefaultWishlistTierValidator) Validate(item *DefaultWishlistTier) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultWishlistTierValidator) RequireValid(item *DefaultWishlistTier) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultWishlistTierValidator) ValidateAll(items []*DefaultWishlistTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultWishlistTierValidator() *DefaultWishlistTierValidator {
	return &DefaultWishlistTierValidator{
		Rules: []DefaultWishlistTierRule{
			&DefaultWishlistTierCodeLengthRule{MaxLength: 16},
			&DefaultWishlistTierThresholdRangeRule{Min: 3.9, Max: 1323.9},
			&DefaultWishlistTierRequiredRegionRule{Message: "default wishlist tier needs an entry"},
			&DefaultWishlistTierRequiredVendorIDRule{Message: "default wishlist tier needs this field"},
			&DefaultWishlistTierNameLengthRule{MaxLength: 1000},
			&DefaultWishlistTierRegionLengthRule{MaxLength: 86400},
		},
	}
}

// DefaultWishlistTierStore keeps default wishlist tiers by code.
type DefaultWishlistTierStore interface {
	Find(code string) (*DefaultWishlistTier, bool)
	Save(item *DefaultWishlistTier)
	Remove(code string) bool
	List() []*DefaultWishlistTier
}

// MemoryDefaultWishlistTierStore keeps records in memory, in the order they were first saved.
type MemoryDefaultWishlistTierStore struct {
	Items map[string]*DefaultWishlistTier
	Order []string
}

var _ DefaultWishlistTierStore = (*MemoryDefaultWishlistTierStore)(nil)

func (m *MemoryDefaultWishlistTierStore) Find(code string) (*DefaultWishlistTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultWishlistTierStore) Save(item *DefaultWishlistTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultWishlistTierStore) Remove(code string) bool {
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

func (m *MemoryDefaultWishlistTierStore) List() []*DefaultWishlistTier {
	out := []*DefaultWishlistTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultWishlistTierStore() DefaultWishlistTierStore {
	return &MemoryDefaultWishlistTierStore{Items: map[string]*DefaultWishlistTier{}, Order: []string{}}
}

// CachedDefaultWishlistTierStore serves reads from a short-lived cache in front of another store.
type CachedDefaultWishlistTierStore struct {
	Inner  DefaultWishlistTierStore
	Cache  *cache.TTLCache[*DefaultWishlistTier]
	Hits   int
	Misses int
}

var _ DefaultWishlistTierStore = (*CachedDefaultWishlistTierStore)(nil)

func (c *CachedDefaultWishlistTierStore) Find(code string) (*DefaultWishlistTier, bool) {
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

func (c *CachedDefaultWishlistTierStore) Save(item *DefaultWishlistTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultWishlistTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultWishlistTierStore) List() []*DefaultWishlistTier {
	return c.Inner.List()
}

func NewCachedDefaultWishlistTierStore(inner DefaultWishlistTierStore, ttl int, clockValue clock.Clock) DefaultWishlistTierStore {
	return &CachedDefaultWishlistTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultWishlistTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultWishlistTierQuery selects default wishlist tiers. Empty fields match all.
type DefaultWishlistTierQuery struct {
	Region       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (d *DefaultWishlistTierQuery) Matches(item *DefaultWishlistTier) bool {
	if d.Region != "" && text.Normalize(item.Region) != text.Normalize(d.Region) {
		return false
	}
	if item.Threshold < d.MinThreshold {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultWishlistTierQuery) Apply(items []*DefaultWishlistTier) []*DefaultWishlistTier {
	matched := collections.Filter(items, func(candidate *DefaultWishlistTier) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultWishlistTiers(store DefaultWishlistTierStore, query *DefaultWishlistTierQuery) []*DefaultWishlistTier {
	return query.Apply(store.List())
}

// DefaultWishlistTierView how screens and exports show a default wishlist tier.
type DefaultWishlistTierView struct {
	Code        string
	Name        string
	Retries     string
	Region      string
	VendorID    string
	Threshold   string
	StatusLabel string
}

func ToDefaultWishlistTierView(item *DefaultWishlistTier) *DefaultWishlistTierView {
	return &DefaultWishlistTierView{
		Code:        item.Code,
		Name:        item.Name,
		Retries:     strconv.Itoa(item.Retries),
		Region:      text.Truncate(item.Region, 120),
		VendorID:    item.VendorID,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultWishlistTierViews(items []*DefaultWishlistTier) []*DefaultWishlistTierView {
	views := []*DefaultWishlistTierView{}
	for _, item := range items {
		views = append(views, ToDefaultWishlistTierView(item))
	}
	return views
}

func SumDefaultWishlistTierView(view *DefaultWishlistTierView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedRetries) + parsedThreshold, nil
}

// DefaultWishlistTierReport totals of default wishlist tiers by region.
type DefaultWishlistTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultWishlistTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultWishlistTierReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultWishlistTierReport(title string, items []*DefaultWishlistTier, clockValue clock.Clock) *DefaultWishlistTierReport {
	groups := collections.GroupBy(items, func(entry *DefaultWishlistTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultWishlistTier) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultWishlistTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDefaultWishlistTierCode puts a default wishlist tier code in its canonical DWT- form.
func NormalizeDefaultWishlistTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DWT-") {
		return clean
	}
	return fmt.Sprintf("DWT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultWishlistTierBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeDefaultWishlistTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
