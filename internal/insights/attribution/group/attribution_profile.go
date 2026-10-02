package group

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionProfileStatus where a attribution profile is in its life cycle.
type AttributionProfileStatus string

const (
	AttributionProfileStatusRequested AttributionProfileStatus = "requested"
	AttributionProfileStatusGranted   AttributionProfileStatus = "granted"
	AttributionProfileStatusRevoked   AttributionProfileStatus = "revoked"
	AttributionProfileStatusExpired   AttributionProfileStatus = "expired"
)

// AttributionProfile is a attribution profile as the attribution team keeps it.
type AttributionProfile struct {
	Code      string
	Name      string
	Revision  int
	ShelfCode string
	Quantity  int
	EndsAt    int
	StoreID   string
	Capacity  int
	Margin    float64
	Status    AttributionProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionProfile) IsTerminal() bool {
	switch a.Status {
	case AttributionProfileStatusExpired:
		return true
	}
	return false
}

func (a *AttributionProfile) CanMoveTo(next AttributionProfileStatus) bool {
	switch a.Status {
	case AttributionProfileStatusRequested:
		switch next {
		case AttributionProfileStatusRevoked, AttributionProfileStatusExpired:
			return true
		}
		return false
	case AttributionProfileStatusGranted:
		return next == AttributionProfileStatusRevoked || next == AttributionProfileStatusExpired
	case AttributionProfileStatusRevoked:
		return next == AttributionProfileStatusExpired
	}
	return false
}

func (a *AttributionProfile) MoveTo(next AttributionProfileStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution profile %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	a.Revision += 1
	return nil
}

func (a *AttributionProfile) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AttributionProfile) AdjustedExposure() float64 {
	return math.Round((a.Margin+float64(a.Quantity))*100) / 100
}

func (a *AttributionProfile) Copy() *AttributionProfile {
	return &AttributionProfile{
		Code:      a.Code,
		Name:      a.Name,
		Revision:  a.Revision,
		ShelfCode: a.ShelfCode,
		Quantity:  a.Quantity,
		EndsAt:    a.EndsAt,
		StoreID:   a.StoreID,
		Capacity:  a.Capacity,
		Margin:    a.Margin,
		Status:    a.Status,
	}
}

func (a *AttributionProfile) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAttributionProfile starts a attribution profile in status requested.
func NewAttributionProfile(code string, name string) *AttributionProfile {
	return &AttributionProfile{
		Code:      code,
		Name:      name,
		Revision:  0,
		ShelfCode: "",
		Quantity:  0,
		EndsAt:    0,
		StoreID:   "",
		Capacity:  0,
		Margin:    0.0,
		Status:    AttributionProfileStatusRequested,
	}
}

// AttributionProfileRule is a rule a attribution profile must pass. Check returns its problems, or none.
type AttributionProfileRule interface {
	Check(item *AttributionProfile) []string
}

type AttributionProfileRequiredShelfCodeRule struct {
	Message string
}

var _ AttributionProfileRule = (*AttributionProfileRequiredShelfCodeRule)(nil)

func (a *AttributionProfileRequiredShelfCodeRule) Check(item *AttributionProfile) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionProfileQuantityRangeRule struct {
	Min int
	Max int
}

var _ AttributionProfileRule = (*AttributionProfileQuantityRangeRule)(nil)

func (a *AttributionProfileQuantityRangeRule) Check(item *AttributionProfile) []string {
	value := item.Quantity
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AttributionProfileRequiredStoreIDRule struct {
	Message string
}

var _ AttributionProfileRule = (*AttributionProfileRequiredStoreIDRule)(nil)

func (a *AttributionProfileRequiredStoreIDRule) Check(item *AttributionProfile) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionProfileEndsAtRangeRule struct {
	Min int
	Max int
}

var _ AttributionProfileRule = (*AttributionProfileEndsAtRangeRule)(nil)

func (a *AttributionProfileEndsAtRangeRule) Check(item *AttributionProfile) []string {
	value := item.EndsAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionProfileNameLengthRule struct {
	MaxLength int
}

var _ AttributionProfileRule = (*AttributionProfileNameLengthRule)(nil)

func (a *AttributionProfileNameLengthRule) Check(item *AttributionProfile) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AttributionProfileValidator runs every rule of a attribution profile.
type AttributionProfileValidator struct {
	Rules []AttributionProfileRule
}

func (a *AttributionProfileValidator) Validate(item *AttributionProfile) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AttributionProfileValidator) RequireValid(item *AttributionProfile) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionProfileValidator) ValidateAll(items []*AttributionProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionProfileValidator() *AttributionProfileValidator {
	return &AttributionProfileValidator{
		Rules: []AttributionProfileRule{
			&AttributionProfileRequiredShelfCodeRule{Message: "attribution profile needs an entry"},
			&AttributionProfileQuantityRangeRule{Min: 64, Max: 3600},
			&AttributionProfileRequiredStoreIDRule{Message: "attribution profile needs this field"},
			&AttributionProfileEndsAtRangeRule{Min: 64, Max: 80},
			&AttributionProfileNameLengthRule{MaxLength: 32},
		},
	}
}

// AttributionProfileStore keeps attribution profiles by code.
type AttributionProfileStore interface {
	Find(code string) (*AttributionProfile, bool)
	Save(item *AttributionProfile)
	Remove(code string) bool
	List() []*AttributionProfile
}

// MemoryAttributionProfileStore keeps records in memory, in the order they were first saved.
type MemoryAttributionProfileStore struct {
	Items map[string]*AttributionProfile
	Order []string
}

var _ AttributionProfileStore = (*MemoryAttributionProfileStore)(nil)

func (m *MemoryAttributionProfileStore) Find(code string) (*AttributionProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionProfileStore) Save(item *AttributionProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionProfileStore) Remove(code string) bool {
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

func (m *MemoryAttributionProfileStore) List() []*AttributionProfile {
	out := []*AttributionProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionProfileStore() AttributionProfileStore {
	return &MemoryAttributionProfileStore{Items: map[string]*AttributionProfile{}, Order: []string{}}
}

// CachedAttributionProfileStore serves reads from a short-lived cache in front of another store.
type CachedAttributionProfileStore struct {
	Inner  AttributionProfileStore
	Cache  *cache.TTLCache[*AttributionProfile]
	Hits   int
	Misses int
}

var _ AttributionProfileStore = (*CachedAttributionProfileStore)(nil)

func (c *CachedAttributionProfileStore) Find(code string) (*AttributionProfile, bool) {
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

func (c *CachedAttributionProfileStore) Save(item *AttributionProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionProfileStore) List() []*AttributionProfile {
	return c.Inner.List()
}

func NewCachedAttributionProfileStore(inner AttributionProfileStore, ttl int, clockValue clock.Clock) AttributionProfileStore {
	return &CachedAttributionProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionProfileQuery selects attribution profiles. Empty fields match all.
type AttributionProfileQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (a *AttributionProfileQuery) Matches(item *AttributionProfile) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Margin < a.MinMargin {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionProfileQuery) Apply(items []*AttributionProfile) []*AttributionProfile {
	matched := collections.Filter(items, func(candidate *AttributionProfile) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionProfiles(store AttributionProfileStore, query *AttributionProfileQuery) []*AttributionProfile {
	return query.Apply(store.List())
}

// AttributionProfileView how screens and exports show a attribution profile.
type AttributionProfileView struct {
	Code          string
	Name          string
	RevisionText  string
	ShelfCodeText string
	QuantityText  string
	EndsAt        string
	StoreID       string
	Capacity      string
	Margin        string
	StatusLabel   string
}

func ToAttributionProfileView(item *AttributionProfile) *AttributionProfileView {
	return &AttributionProfileView{
		Code:          text.Truncate(item.Code, 40),
		Name:          item.Name,
		RevisionText:  strconv.Itoa(item.Revision),
		ShelfCodeText: item.ShelfCode,
		QuantityText:  strconv.Itoa(item.Quantity),
		EndsAt:        strconv.Itoa(item.EndsAt),
		StoreID:       item.StoreID,
		Capacity:      strconv.Itoa(item.Capacity),
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionProfileViews(items []*AttributionProfile) []*AttributionProfileView {
	views := []*AttributionProfileView{}
	for _, item := range items {
		views = append(views, ToAttributionProfileView(item))
	}
	return views
}

func SumAttributionProfileView(view *AttributionProfileView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedRevision) + float64(parsedQuantity) + float64(parsedEndsAt), nil
}

func AttributionProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAttributionProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAttributionProfileCode puts a attribution profile code in its canonical AP- form.
func NormalizeAttributionProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AP-") {
		return clean
	}
	return fmt.Sprintf("AP-%v", strings.ReplaceAll(clean, " ", "-"))
}
