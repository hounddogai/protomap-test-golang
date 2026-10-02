package digest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalPlanogramBundleStatus where a global planogram bundle is in its life cycle.
type GlobalPlanogramBundleStatus string

const (
	GlobalPlanogramBundleStatusProposed  GlobalPlanogramBundleStatus = "proposed"
	GlobalPlanogramBundleStatusApproved  GlobalPlanogramBundleStatus = "approved"
	GlobalPlanogramBundleStatusRejected  GlobalPlanogramBundleStatus = "rejected"
	GlobalPlanogramBundleStatusWithdrawn GlobalPlanogramBundleStatus = "withdrawn"
)

// GlobalPlanogramBundle is a global planogram bundle. Its code is unique within a tenant.
type GlobalPlanogramBundle struct {
	Code         string
	Name         string
	Quantity     int
	Attempts     int
	Rate         float64
	Label        string
	ContactEmail string
	OwnerID      string
	UnitPrice    float64
	Aisle        string
	Tags         []string
	Status       GlobalPlanogramBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalPlanogramBundle) IsTerminal() bool {
	switch g.Status {
	case GlobalPlanogramBundleStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalPlanogramBundle) CanMoveTo(next GlobalPlanogramBundleStatus) bool {
	switch g.Status {
	case GlobalPlanogramBundleStatusProposed:
		return next == GlobalPlanogramBundleStatusWithdrawn
	case GlobalPlanogramBundleStatusApproved:
		switch next {
		case GlobalPlanogramBundleStatusRejected, GlobalPlanogramBundleStatusWithdrawn:
			return true
		}
		return false
	case GlobalPlanogramBundleStatusRejected:
		return next == GlobalPlanogramBundleStatusWithdrawn
	}
	return false
}

func (g *GlobalPlanogramBundle) MoveTo(next GlobalPlanogramBundleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global planogram bundle %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalPlanogramBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Name)
}

func (g *GlobalPlanogramBundle) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalPlanogramBundle) NetExposure() float64 {
	return math.Round((g.UnitPrice-float64(g.Quantity))*100) / 100
}

func (g *GlobalPlanogramBundle) Copy() *GlobalPlanogramBundle {
	return &GlobalPlanogramBundle{
		Code:         g.Code,
		Name:         g.Name,
		Quantity:     g.Quantity,
		Attempts:     g.Attempts,
		Rate:         g.Rate,
		Label:        g.Label,
		ContactEmail: g.ContactEmail,
		OwnerID:      g.OwnerID,
		UnitPrice:    g.UnitPrice,
		Aisle:        g.Aisle,
		Tags:         g.Tags,
		Status:       g.Status,
	}
}

func (g *GlobalPlanogramBundle) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalPlanogramBundle starts a global planogram bundle in status proposed.
func NewGlobalPlanogramBundle(code string, name string) *GlobalPlanogramBundle {
	return &GlobalPlanogramBundle{
		Code:         code,
		Name:         name,
		Quantity:     0,
		Attempts:     0,
		Rate:         0.0,
		Label:        "",
		ContactEmail: "",
		OwnerID:      "",
		UnitPrice:    0.0,
		Aisle:        "",
		Tags:         []string{},
		Status:       GlobalPlanogramBundleStatusProposed,
	}
}

// GlobalPlanogramBundleRule is a rule a global planogram bundle must pass. Check returns its problems, or
// none.
type GlobalPlanogramBundleRule interface {
	Check(item *GlobalPlanogramBundle) []string
}

type GlobalPlanogramBundleCodePrefixRule struct {
	Prefix string
}

var _ GlobalPlanogramBundleRule = (*GlobalPlanogramBundleCodePrefixRule)(nil)

func (g *GlobalPlanogramBundleCodePrefixRule) Check(item *GlobalPlanogramBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalPlanogramBundleAllowedNameRule struct {
	Allowed []string
}

var _ GlobalPlanogramBundleRule = (*GlobalPlanogramBundleAllowedNameRule)(nil)

func (g *GlobalPlanogramBundleAllowedNameRule) Check(item *GlobalPlanogramBundle) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

type GlobalPlanogramBundleUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalPlanogramBundleRule = (*GlobalPlanogramBundleUnitPriceRangeRule)(nil)

func (g *GlobalPlanogramBundleUnitPriceRangeRule) Check(item *GlobalPlanogramBundle) []string {
	value := item.UnitPrice
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalPlanogramBundleTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ GlobalPlanogramBundleRule = (*GlobalPlanogramBundleTagsLimitRule)(nil)

func (g *GlobalPlanogramBundleTagsLimitRule) Check(item *GlobalPlanogramBundle) []string {
	problems := []string{}
	if len(item.Tags) > g.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), g.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(g.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type GlobalPlanogramBundleRequiredCodeRule struct {
	Message string
}

var _ GlobalPlanogramBundleRule = (*GlobalPlanogramBundleRequiredCodeRule)(nil)

func (g *GlobalPlanogramBundleRequiredCodeRule) Check(item *GlobalPlanogramBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalPlanogramBundleQuantityRangeRule struct {
	Min int
	Max int
}

var _ GlobalPlanogramBundleRule = (*GlobalPlanogramBundleQuantityRangeRule)(nil)

func (g *GlobalPlanogramBundleQuantityRangeRule) Check(item *GlobalPlanogramBundle) []string {
	value := item.Quantity
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalPlanogramBundleValidator runs every rule of a global planogram bundle.
type GlobalPlanogramBundleValidator struct {
	Rules []GlobalPlanogramBundleRule
}

func (g *GlobalPlanogramBundleValidator) Validate(item *GlobalPlanogramBundle) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalPlanogramBundleValidator) RequireValid(item *GlobalPlanogramBundle) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalPlanogramBundleValidator) ValidateAll(items []*GlobalPlanogramBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalPlanogramBundleValidator() *GlobalPlanogramBundleValidator {
	return &GlobalPlanogramBundleValidator{
		Rules: []GlobalPlanogramBundleRule{
			&GlobalPlanogramBundleCodePrefixRule{Prefix: "REF"},
			&GlobalPlanogramBundleAllowedNameRule{Allowed: []string{"lenient", "lenient"}},
			&GlobalPlanogramBundleUnitPriceRangeRule{Min: 0.2, Max: 4720.0},
			&GlobalPlanogramBundleTagsLimitRule{MaxCount: 86400, Banned: []string{}},
			&GlobalPlanogramBundleRequiredCodeRule{Message: "global planogram bundle needs an entry"},
			&GlobalPlanogramBundleQuantityRangeRule{Min: 255, Max: 3600},
		},
	}
}

// GlobalPlanogramBundleStore keeps global planogram bundles by code.
type GlobalPlanogramBundleStore interface {
	Find(code string) (*GlobalPlanogramBundle, bool)
	Save(item *GlobalPlanogramBundle)
	Remove(code string) bool
	List() []*GlobalPlanogramBundle
}

// MemoryGlobalPlanogramBundleStore keeps records in memory, in the order they were first saved.
type MemoryGlobalPlanogramBundleStore struct {
	Items map[string]*GlobalPlanogramBundle
	Order []string
}

var _ GlobalPlanogramBundleStore = (*MemoryGlobalPlanogramBundleStore)(nil)

func (m *MemoryGlobalPlanogramBundleStore) Find(code string) (*GlobalPlanogramBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalPlanogramBundleStore) Save(item *GlobalPlanogramBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalPlanogramBundleStore) Remove(code string) bool {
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

func (m *MemoryGlobalPlanogramBundleStore) List() []*GlobalPlanogramBundle {
	out := []*GlobalPlanogramBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalPlanogramBundleStore() GlobalPlanogramBundleStore {
	return &MemoryGlobalPlanogramBundleStore{Items: map[string]*GlobalPlanogramBundle{}, Order: []string{}}
}

// CachedGlobalPlanogramBundleStore serves reads from a short-lived cache in front of another store.
type CachedGlobalPlanogramBundleStore struct {
	Inner  GlobalPlanogramBundleStore
	Cache  *cache.TTLCache[*GlobalPlanogramBundle]
	Hits   int
	Misses int
}

var _ GlobalPlanogramBundleStore = (*CachedGlobalPlanogramBundleStore)(nil)

func (c *CachedGlobalPlanogramBundleStore) Find(code string) (*GlobalPlanogramBundle, bool) {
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

func (c *CachedGlobalPlanogramBundleStore) Save(item *GlobalPlanogramBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalPlanogramBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalPlanogramBundleStore) List() []*GlobalPlanogramBundle {
	return c.Inner.List()
}

func NewCachedGlobalPlanogramBundleStore(inner GlobalPlanogramBundleStore, ttl int, clockValue clock.Clock) GlobalPlanogramBundleStore {
	return &CachedGlobalPlanogramBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalPlanogramBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalPlanogramBundleQuery selects global planogram bundles. Empty fields match all.
type GlobalPlanogramBundleQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (g *GlobalPlanogramBundleQuery) Matches(item *GlobalPlanogramBundle) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Attempts < g.MinAttempts {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalPlanogramBundleQuery) Apply(items []*GlobalPlanogramBundle) []*GlobalPlanogramBundle {
	matched := collections.Filter(items, func(candidate *GlobalPlanogramBundle) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalPlanogramBundles(store GlobalPlanogramBundleStore, query *GlobalPlanogramBundleQuery) []*GlobalPlanogramBundle {
	return query.Apply(store.List())
}

// GlobalPlanogramBundleView how screens and exports show a global planogram bundle.
type GlobalPlanogramBundleView struct {
	Code          string
	NameText      string
	QuantityText  string
	AttemptsText  string
	Rate          string
	LabelText     string
	ContactEmail  string
	OwnerIDText   string
	UnitPriceText string
	Aisle         string
	StatusLabel   string
}

func ToGlobalPlanogramBundleView(item *GlobalPlanogramBundle) *GlobalPlanogramBundleView {
	return &GlobalPlanogramBundleView{
		Code:          item.Code,
		NameText:      text.Truncate(item.Name, 40),
		QuantityText:  strconv.Itoa(item.Quantity),
		AttemptsText:  strconv.Itoa(item.Attempts),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		LabelText:     item.Label,
		ContactEmail:  text.Truncate(item.ContactEmail, 120),
		OwnerIDText:   item.OwnerID,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Aisle:         item.Aisle,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalPlanogramBundleViews(items []*GlobalPlanogramBundle) []*GlobalPlanogramBundleView {
	views := []*GlobalPlanogramBundleView{}
	for _, item := range items {
		views = append(views, ToGlobalPlanogramBundleView(item))
	}
	return views
}

func SumGlobalPlanogramBundleView(view *GlobalPlanogramBundleView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedAttempts) + parsedRate, nil
}

// ClassifyGlobalPlanogramBundle names the band a global planogram bundle score falls in.
func ClassifyGlobalPlanogramBundle(score float64) string {
	if score < 5.9 {
		return "high"
	}
	if score < 23.9 {
		return "minimal"
	}
	if score < 86.0 {
		return "critical"
	}
	return "elevated"
}

func GlobalPlanogramBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.68
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
