package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneGroupStatus where a price zone group is in its life cycle.
type PriceZoneGroupStatus string

const (
	PriceZoneGroupStatusRequested PriceZoneGroupStatus = "requested"
	PriceZoneGroupStatusGranted   PriceZoneGroupStatus = "granted"
	PriceZoneGroupStatusRevoked   PriceZoneGroupStatus = "revoked"
	PriceZoneGroupStatusExpired   PriceZoneGroupStatus = "expired"
)

// PriceZoneGroup is a price zone group as the price zone team keeps it.
type PriceZoneGroup struct {
	Code      string
	Name      string
	Segment   string
	PackSize  int
	Budget    float64
	Country   string
	Pinned    bool
	UpdatedAt int
	Status    PriceZoneGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneGroup) IsTerminal() bool {
	switch p.Status {
	case PriceZoneGroupStatusExpired:
		return true
	}
	return false
}

func (p *PriceZoneGroup) CanMoveTo(next PriceZoneGroupStatus) bool {
	switch p.Status {
	case PriceZoneGroupStatusRequested:
		switch next {
		case PriceZoneGroupStatusGranted, PriceZoneGroupStatusRevoked:
			return true
		}
		return false
	case PriceZoneGroupStatusGranted:
		switch next {
		case PriceZoneGroupStatusExpired:
			return true
		}
		return false
	case PriceZoneGroupStatusRevoked:
		switch next {
		case PriceZoneGroupStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneGroup) MoveTo(next PriceZoneGroupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone group %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PriceZoneGroup) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PriceZoneGroup) NetLoad() float64 {
	return math.Round(float64(p.PackSize)*p.Budget*100) / 100
}

func (p *PriceZoneGroup) Copy() *PriceZoneGroup {
	return &PriceZoneGroup{
		Code:      p.Code,
		Name:      p.Name,
		Segment:   p.Segment,
		PackSize:  p.PackSize,
		Budget:    p.Budget,
		Country:   p.Country,
		Pinned:    p.Pinned,
		UpdatedAt: p.UpdatedAt,
		Status:    p.Status,
	}
}

func (p *PriceZoneGroup) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPriceZoneGroup starts a price zone group in status requested.
func NewPriceZoneGroup(code string, name string) *PriceZoneGroup {
	return &PriceZoneGroup{
		Code:      code,
		Name:      name,
		Segment:   "",
		PackSize:  0,
		Budget:    0.0,
		Country:   "",
		Pinned:    false,
		UpdatedAt: 0,
		Status:    PriceZoneGroupStatusRequested,
	}
}

// PriceZoneGroupRule is a rule a price zone group must pass. Check returns its problems, or none.
type PriceZoneGroupRule interface {
	Check(item *PriceZoneGroup) []string
}

type PriceZoneGroupRequiredCodeRule struct {
	Message string
}

var _ PriceZoneGroupRule = (*PriceZoneGroupRequiredCodeRule)(nil)

func (p *PriceZoneGroupRequiredCodeRule) Check(item *PriceZoneGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneGroupPinnedGuardRule struct {
	Limit int
}

var _ PriceZoneGroupRule = (*PriceZoneGroupPinnedGuardRule)(nil)

func (p *PriceZoneGroupPinnedGuardRule) Check(item *PriceZoneGroup) []string {
	if item.Pinned && item.PackSize > p.Limit {
		return []string{fmt.Sprintf("pack size %v exceeds %v while pinned", item.PackSize, p.Limit)}
	}
	return []string{}
}

type PriceZoneGroupRequiredCountryRule struct {
	Message string
}

var _ PriceZoneGroupRule = (*PriceZoneGroupRequiredCountryRule)(nil)

func (p *PriceZoneGroupRequiredCountryRule) Check(item *PriceZoneGroup) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneGroupUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneGroupRule = (*PriceZoneGroupUpdatedAtRangeRule)(nil)

func (p *PriceZoneGroupUpdatedAtRangeRule) Check(item *PriceZoneGroup) []string {
	value := item.UpdatedAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneGroupNameLengthRule struct {
	MaxLength int
}

var _ PriceZoneGroupRule = (*PriceZoneGroupNameLengthRule)(nil)

func (p *PriceZoneGroupNameLengthRule) Check(item *PriceZoneGroup) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneGroupValidator runs every rule of a price zone group.
type PriceZoneGroupValidator struct {
	Rules []PriceZoneGroupRule
}

func (p *PriceZoneGroupValidator) Validate(item *PriceZoneGroup) []string {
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

func (p *PriceZoneGroupValidator) RequireValid(item *PriceZoneGroup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneGroupValidator) ValidateAll(items []*PriceZoneGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneGroupValidator() *PriceZoneGroupValidator {
	return &PriceZoneGroupValidator{
		Rules: []PriceZoneGroupRule{
			&PriceZoneGroupRequiredCodeRule{Message: "price zone group needs an entry"},
			&PriceZoneGroupPinnedGuardRule{Limit: 86400},
			&PriceZoneGroupRequiredCountryRule{Message: "price zone group needs a value"},
			&PriceZoneGroupUpdatedAtRangeRule{Min: 16, Max: 86400},
			&PriceZoneGroupNameLengthRule{MaxLength: 120},
		},
	}
}

// ProbePriceZoneGroup runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneGroup() int {
	policy := retry.DefaultPolicy("price-zone-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePriceZoneGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
