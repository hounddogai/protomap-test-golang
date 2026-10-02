package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierAssignmentStatus where a seller tier assignment is in its life cycle.
type SellerTierAssignmentStatus string

const (
	SellerTierAssignmentStatusCreated   SellerTierAssignmentStatus = "created"
	SellerTierAssignmentStatusValidated SellerTierAssignmentStatus = "validated"
	SellerTierAssignmentStatusPublished SellerTierAssignmentStatus = "published"
	SellerTierAssignmentStatusRetired   SellerTierAssignmentStatus = "retired"
)

// SellerTierAssignment is a seller tier assignment. Its code is unique within a tenant.
type SellerTierAssignment struct {
	Code      string
	Name      string
	Capacity  int
	SKU       string
	BatchSize int
	Ceiling   float64
	PromoCode string
	Weight    float64
	Notes     string
	Margin    float64
	Revision  int
	Status    SellerTierAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierAssignment) IsTerminal() bool {
	switch s.Status {
	case SellerTierAssignmentStatusRetired:
		return true
	}
	return false
}

func (s *SellerTierAssignment) CanMoveTo(next SellerTierAssignmentStatus) bool {
	switch s.Status {
	case SellerTierAssignmentStatusCreated:
		return next == SellerTierAssignmentStatusValidated || next == SellerTierAssignmentStatusPublished
	case SellerTierAssignmentStatusValidated:
		return next == SellerTierAssignmentStatusRetired
	case SellerTierAssignmentStatusPublished:
		return next == SellerTierAssignmentStatusRetired
	}
	return false
}

func (s *SellerTierAssignment) MoveTo(next SellerTierAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *SellerTierAssignment) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SellerTierAssignment) AdjustedTotal() float64 {
	return math.Round(s.Weight*float64(s.Capacity)*100) / 100
}

func (s *SellerTierAssignment) Copy() *SellerTierAssignment {
	return &SellerTierAssignment{
		Code:      s.Code,
		Name:      s.Name,
		Capacity:  s.Capacity,
		SKU:       s.SKU,
		BatchSize: s.BatchSize,
		Ceiling:   s.Ceiling,
		PromoCode: s.PromoCode,
		Weight:    s.Weight,
		Notes:     s.Notes,
		Margin:    s.Margin,
		Revision:  s.Revision,
		Status:    s.Status,
	}
}

func (s *SellerTierAssignment) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSellerTierAssignment starts a seller tier assignment in status created.
func NewSellerTierAssignment(code string, name string) *SellerTierAssignment {
	return &SellerTierAssignment{
		Code:      code,
		Name:      name,
		Capacity:  0,
		SKU:       "",
		BatchSize: 0,
		Ceiling:   0.0,
		PromoCode: "",
		Weight:    0.0,
		Notes:     "",
		Margin:    0.0,
		Revision:  0,
		Status:    SellerTierAssignmentStatusCreated,
	}
}

// SellerTierAssignmentRule is a rule a seller tier assignment must pass. Check returns its problems, or none.
type SellerTierAssignmentRule interface {
	Check(item *SellerTierAssignment) []string
}

type SellerTierAssignmentRequiredSKURule struct {
	Message string
}

var _ SellerTierAssignmentRule = (*SellerTierAssignmentRequiredSKURule)(nil)

func (s *SellerTierAssignmentRequiredSKURule) Check(item *SellerTierAssignment) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierAssignmentRule = (*SellerTierAssignmentCodeLengthRule)(nil)

func (s *SellerTierAssignmentCodeLengthRule) Check(item *SellerTierAssignment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAssignmentCapacityRangeRule struct {
	Min int
	Max int
}

var _ SellerTierAssignmentRule = (*SellerTierAssignmentCapacityRangeRule)(nil)

func (s *SellerTierAssignmentCapacityRangeRule) Check(item *SellerTierAssignment) []string {
	value := item.Capacity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, s.Max))
	}
	return problems
}

type SellerTierAssignmentRequiredPromoCodeRule struct {
	Message string
}

var _ SellerTierAssignmentRule = (*SellerTierAssignmentRequiredPromoCodeRule)(nil)

func (s *SellerTierAssignmentRequiredPromoCodeRule) Check(item *SellerTierAssignment) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SellerTierAssignmentValidator runs every rule of a seller tier assignment.
type SellerTierAssignmentValidator struct {
	Rules []SellerTierAssignmentRule
}

func (s *SellerTierAssignmentValidator) Validate(item *SellerTierAssignment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SellerTierAssignmentValidator) RequireValid(item *SellerTierAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierAssignmentValidator) ValidateAll(items []*SellerTierAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierAssignmentValidator() *SellerTierAssignmentValidator {
	return &SellerTierAssignmentValidator{
		Rules: []SellerTierAssignmentRule{
			&SellerTierAssignmentRequiredSKURule{Message: "seller tier assignment needs an entry"},
			&SellerTierAssignmentCodeLengthRule{MaxLength: 3600},
			&SellerTierAssignmentCapacityRangeRule{Min: 3600, Max: 86400},
			&SellerTierAssignmentRequiredPromoCodeRule{Message: "seller tier assignment needs this field"},
		},
	}
}

func SellerTierAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeSellerTierAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
