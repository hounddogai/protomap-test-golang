package agreement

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

// PrimaryOrderProposalCycleStatus where a primary order proposal cycle is in its life cycle.
type PrimaryOrderProposalCycleStatus string

const (
	PrimaryOrderProposalCycleStatusNew     PrimaryOrderProposalCycleStatus = "new"
	PrimaryOrderProposalCycleStatusQueued  PrimaryOrderProposalCycleStatus = "queued"
	PrimaryOrderProposalCycleStatusRunning PrimaryOrderProposalCycleStatus = "running"
	PrimaryOrderProposalCycleStatusDone    PrimaryOrderProposalCycleStatus = "done"
	PrimaryOrderProposalCycleStatusFailed  PrimaryOrderProposalCycleStatus = "failed"
)

// PrimaryOrderProposalCycle is a primary order proposal cycle. Its code is unique within a tenant.
type PrimaryOrderProposalCycle struct {
	Code         string
	Name         string
	OwnerID      string
	ExpiresAt    int
	Active       bool
	Summary      string
	PackSize     int
	Checksum     string
	SKU          string
	ReorderPoint int
	UpdatedAt    int
	Status       PrimaryOrderProposalCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryOrderProposalCycle) IsTerminal() bool {
	switch p.Status {
	case PrimaryOrderProposalCycleStatusFailed:
		return true
	}
	return false
}

func (p *PrimaryOrderProposalCycle) CanMoveTo(next PrimaryOrderProposalCycleStatus) bool {
	switch p.Status {
	case PrimaryOrderProposalCycleStatusNew:
		return next == PrimaryOrderProposalCycleStatusRunning || next == PrimaryOrderProposalCycleStatusDone
	case PrimaryOrderProposalCycleStatusQueued:
		return next == PrimaryOrderProposalCycleStatusDone
	case PrimaryOrderProposalCycleStatusRunning:
		return next == PrimaryOrderProposalCycleStatusDone
	case PrimaryOrderProposalCycleStatusDone:
		switch next {
		case PrimaryOrderProposalCycleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryOrderProposalCycle) MoveTo(next PrimaryOrderProposalCycleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary order proposal cycle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryOrderProposalCycle) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PrimaryOrderProposalCycle) AdjustedVolume() float64 {
	return math.Round((float64(p.ExpiresAt)+float64(p.PackSize))*100) / 100
}

func (p *PrimaryOrderProposalCycle) Copy() *PrimaryOrderProposalCycle {
	return &PrimaryOrderProposalCycle{
		Code:         p.Code,
		Name:         p.Name,
		OwnerID:      p.OwnerID,
		ExpiresAt:    p.ExpiresAt,
		Active:       p.Active,
		Summary:      p.Summary,
		PackSize:     p.PackSize,
		Checksum:     p.Checksum,
		SKU:          p.SKU,
		ReorderPoint: p.ReorderPoint,
		UpdatedAt:    p.UpdatedAt,
		Status:       p.Status,
	}
}

func (p *PrimaryOrderProposalCycle) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryOrderProposalCycle starts a primary order proposal cycle in status new.
func NewPrimaryOrderProposalCycle(code string, name string) *PrimaryOrderProposalCycle {
	return &PrimaryOrderProposalCycle{
		Code:         code,
		Name:         name,
		OwnerID:      "",
		ExpiresAt:    0,
		Active:       false,
		Summary:      "",
		PackSize:     0,
		Checksum:     "",
		SKU:          "",
		ReorderPoint: 0,
		UpdatedAt:    0,
		Status:       PrimaryOrderProposalCycleStatusNew,
	}
}

// PrimaryOrderProposalCycleRule is a rule a primary order proposal cycle must pass. Check returns its
// problems, or none.
type PrimaryOrderProposalCycleRule interface {
	Check(item *PrimaryOrderProposalCycle) []string
}

type PrimaryOrderProposalCycleOwnerIDLengthRule struct {
	MaxLength int
}

var _ PrimaryOrderProposalCycleRule = (*PrimaryOrderProposalCycleOwnerIDLengthRule)(nil)

func (p *PrimaryOrderProposalCycleOwnerIDLengthRule) Check(item *PrimaryOrderProposalCycle) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryOrderProposalCycleCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryOrderProposalCycleRule = (*PrimaryOrderProposalCycleCodeLengthRule)(nil)

func (p *PrimaryOrderProposalCycleCodeLengthRule) Check(item *PrimaryOrderProposalCycle) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryOrderProposalCycleNameLengthRule struct {
	MaxLength int
}

var _ PrimaryOrderProposalCycleRule = (*PrimaryOrderProposalCycleNameLengthRule)(nil)

func (p *PrimaryOrderProposalCycleNameLengthRule) Check(item *PrimaryOrderProposalCycle) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryOrderProposalCycleValidator runs every rule of a primary order proposal cycle.
type PrimaryOrderProposalCycleValidator struct {
	Rules []PrimaryOrderProposalCycleRule
}

func (p *PrimaryOrderProposalCycleValidator) Validate(item *PrimaryOrderProposalCycle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryOrderProposalCycleValidator) RequireValid(item *PrimaryOrderProposalCycle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryOrderProposalCycleValidator) ValidateAll(items []*PrimaryOrderProposalCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryOrderProposalCycleValidator() *PrimaryOrderProposalCycleValidator {
	return &PrimaryOrderProposalCycleValidator{
		Rules: []PrimaryOrderProposalCycleRule{
			&PrimaryOrderProposalCycleOwnerIDLengthRule{MaxLength: 255},
			&PrimaryOrderProposalCycleCodeLengthRule{MaxLength: 3600},
			&PrimaryOrderProposalCycleNameLengthRule{MaxLength: 16},
		},
	}
}

// PrimaryOrderProposalCycleStore keeps primary order proposal cycles by code.
type PrimaryOrderProposalCycleStore interface {
	Find(code string) (*PrimaryOrderProposalCycle, bool)
	Save(item *PrimaryOrderProposalCycle)
	Remove(code string) bool
	List() []*PrimaryOrderProposalCycle
}

// MemoryPrimaryOrderProposalCycleStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryOrderProposalCycleStore struct {
	Items map[string]*PrimaryOrderProposalCycle
	Order []string
}

var _ PrimaryOrderProposalCycleStore = (*MemoryPrimaryOrderProposalCycleStore)(nil)

func (m *MemoryPrimaryOrderProposalCycleStore) Find(code string) (*PrimaryOrderProposalCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryOrderProposalCycleStore) Save(item *PrimaryOrderProposalCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryOrderProposalCycleStore) Remove(code string) bool {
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

func (m *MemoryPrimaryOrderProposalCycleStore) List() []*PrimaryOrderProposalCycle {
	out := []*PrimaryOrderProposalCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryOrderProposalCycleStore() PrimaryOrderProposalCycleStore {
	return &MemoryPrimaryOrderProposalCycleStore{
		Items: map[string]*PrimaryOrderProposalCycle{},
		Order: []string{},
	}
}

// CachedPrimaryOrderProposalCycleStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryOrderProposalCycleStore struct {
	Inner  PrimaryOrderProposalCycleStore
	Cache  *cache.TTLCache[*PrimaryOrderProposalCycle]
	Hits   int
	Misses int
}

var _ PrimaryOrderProposalCycleStore = (*CachedPrimaryOrderProposalCycleStore)(nil)

func (c *CachedPrimaryOrderProposalCycleStore) Find(code string) (*PrimaryOrderProposalCycle, bool) {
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

func (c *CachedPrimaryOrderProposalCycleStore) Save(item *PrimaryOrderProposalCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryOrderProposalCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryOrderProposalCycleStore) List() []*PrimaryOrderProposalCycle {
	return c.Inner.List()
}

func NewCachedPrimaryOrderProposalCycleStore(inner PrimaryOrderProposalCycleStore, ttl int, clockValue clock.Clock) PrimaryOrderProposalCycleStore {
	return &CachedPrimaryOrderProposalCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryOrderProposalCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryOrderProposalCycleQuery selects primary order proposal cycles. Empty fields match all.
type PrimaryOrderProposalCycleQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (p *PrimaryOrderProposalCycleQuery) Matches(item *PrimaryOrderProposalCycle) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.UpdatedAt < p.MinUpdatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryOrderProposalCycleQuery) Apply(items []*PrimaryOrderProposalCycle) []*PrimaryOrderProposalCycle {
	matched := collections.Filter(items, func(candidate *PrimaryOrderProposalCycle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryOrderProposalCycles(store PrimaryOrderProposalCycleStore, query *PrimaryOrderProposalCycleQuery) []*PrimaryOrderProposalCycle {
	return query.Apply(store.List())
}

// PrimaryOrderProposalCycleView how screens and exports show a primary order proposal cycle.
type PrimaryOrderProposalCycleView struct {
	CodeText      string
	NameText      string
	OwnerID       string
	ExpiresAtText string
	Active        string
	SummaryText   string
	PackSize      string
	Checksum      string
	SKUText       string
	ReorderPoint  string
	UpdatedAt     string
	StatusLabel   string
}

func ToPrimaryOrderProposalCycleView(item *PrimaryOrderProposalCycle) *PrimaryOrderProposalCycleView {
	return &PrimaryOrderProposalCycleView{
		CodeText:      item.Code,
		NameText:      text.Truncate(item.Name, 40),
		OwnerID:       item.OwnerID,
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Active:        fmt.Sprintf("%v", item.Active),
		SummaryText:   item.Summary,
		PackSize:      strconv.Itoa(item.PackSize),
		Checksum:      item.Checksum,
		SKUText:       item.SKU,
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryOrderProposalCycleViews(items []*PrimaryOrderProposalCycle) []*PrimaryOrderProposalCycleView {
	views := []*PrimaryOrderProposalCycleView{}
	for _, item := range items {
		views = append(views, ToPrimaryOrderProposalCycleView(item))
	}
	return views
}

func SumPrimaryOrderProposalCycleView(view *PrimaryOrderProposalCycleView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedPackSize) + float64(parsedReorderPoint), nil
}

func MergePrimaryOrderProposalCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryOrderProposalCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPrimaryOrderProposalCycle names the band a primary order proposal cycle score falls in.
func ClassifyPrimaryOrderProposalCycle(score float64) string {
	if score < 1.4 {
		return "elevated"
	}
	if score < 34.2 {
		return "low"
	}
	if score < 40.6 {
		return "critical"
	}
	if score < 42.6 {
		return "medium"
	}
	return "minimal"
}
