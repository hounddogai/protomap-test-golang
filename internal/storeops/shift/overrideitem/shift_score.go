package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftScoreStatus where a shift score is in its life cycle.
type ShiftScoreStatus string

const (
	ShiftScoreStatusOpen     ShiftScoreStatus = "open"
	ShiftScoreStatusInReview ShiftScoreStatus = "in_review"
	ShiftScoreStatusResolved ShiftScoreStatus = "resolved"
	ShiftScoreStatusReopened ShiftScoreStatus = "reopened"
	ShiftScoreStatusArchived ShiftScoreStatus = "archived"
)

// ShiftScore is a shift score as the shift team keeps it.
type ShiftScore struct {
	Code     string
	Name     string
	Category string
	Ceiling  float64
	Notes    string
	StoreID  string
	Quantity int
	VendorID string
	Status   ShiftScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftScore) IsTerminal() bool {
	switch s.Status {
	case ShiftScoreStatusArchived:
		return true
	}
	return false
}

func (s *ShiftScore) CanMoveTo(next ShiftScoreStatus) bool {
	switch s.Status {
	case ShiftScoreStatusOpen:
		switch next {
		case ShiftScoreStatusResolved:
			return true
		}
		return false
	case ShiftScoreStatusInReview:
		switch next {
		case ShiftScoreStatusReopened, ShiftScoreStatusArchived:
			return true
		}
		return false
	case ShiftScoreStatusResolved:
		return next == ShiftScoreStatusReopened
	case ShiftScoreStatusReopened:
		return next == ShiftScoreStatusArchived
	}
	return false
}

func (s *ShiftScore) MoveTo(next ShiftScoreStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift score %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftScore) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ShiftScore) AdjustedLoad() float64 {
	return math.Round((float64(s.Quantity)+s.Ceiling)*100) / 100
}

func (s *ShiftScore) Copy() *ShiftScore {
	return &ShiftScore{
		Code:     s.Code,
		Name:     s.Name,
		Category: s.Category,
		Ceiling:  s.Ceiling,
		Notes:    s.Notes,
		StoreID:  s.StoreID,
		Quantity: s.Quantity,
		VendorID: s.VendorID,
		Status:   s.Status,
	}
}

func (s *ShiftScore) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewShiftScore starts a shift score in status open.
func NewShiftScore(code string, name string) *ShiftScore {
	return &ShiftScore{
		Code:     code,
		Name:     name,
		Category: "",
		Ceiling:  0.0,
		Notes:    "",
		StoreID:  "",
		Quantity: 0,
		VendorID: "",
		Status:   ShiftScoreStatusOpen,
	}
}

// ShiftScoreRule is a rule a shift score must pass. Check returns its problems, or none.
type ShiftScoreRule interface {
	Check(item *ShiftScore) []string
}

type ShiftScoreAllowedNotesRule struct {
	Allowed []string
}

var _ ShiftScoreRule = (*ShiftScoreAllowedNotesRule)(nil)

func (s *ShiftScoreAllowedNotesRule) Check(item *ShiftScore) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is blocked", item.Notes)}
	}
	return []string{}
}

type ShiftScoreRequiredCategoryRule struct {
	Message string
}

var _ ShiftScoreRule = (*ShiftScoreRequiredCategoryRule)(nil)

func (s *ShiftScoreRequiredCategoryRule) Check(item *ShiftScore) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftScoreRequiredCodeRule struct {
	Message string
}

var _ ShiftScoreRule = (*ShiftScoreRequiredCodeRule)(nil)

func (s *ShiftScoreRequiredCodeRule) Check(item *ShiftScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftScoreValidator runs every rule of a shift score.
type ShiftScoreValidator struct {
	Rules []ShiftScoreRule
}

func (s *ShiftScoreValidator) Validate(item *ShiftScore) []string {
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

func (s *ShiftScoreValidator) RequireValid(item *ShiftScore) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftScoreValidator) ValidateAll(items []*ShiftScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftScoreValidator() *ShiftScoreValidator {
	return &ShiftScoreValidator{
		Rules: []ShiftScoreRule{
			&ShiftScoreAllowedNotesRule{Allowed: []string{"adaptive", "legacy", "manual"}},
			&ShiftScoreRequiredCategoryRule{Message: "shift score needs this field"},
			&ShiftScoreRequiredCodeRule{Message: "shift score needs this field"},
		},
	}
}

// ShiftScoreView how screens and exports show a shift score.
type ShiftScoreView struct {
	CodeText     string
	Name         string
	Category     string
	Ceiling      string
	Notes        string
	StoreIDText  string
	Quantity     string
	VendorIDText string
	StatusLabel  string
}

func ToShiftScoreView(item *ShiftScore) *ShiftScoreView {
	return &ShiftScoreView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 64),
		Category:     item.Category,
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Notes:        item.Notes,
		StoreIDText:  item.StoreID,
		Quantity:     strconv.Itoa(item.Quantity),
		VendorIDText: item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShiftScoreViews(items []*ShiftScore) []*ShiftScoreView {
	views := []*ShiftScoreView{}
	for _, item := range items {
		views = append(views, ToShiftScoreView(item))
	}
	return views
}

func SumShiftScoreView(view *ShiftScoreView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedCeiling + float64(parsedQuantity), nil
}

func ShiftScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyShiftScore names the band a shift score score falls in.
func ClassifyShiftScore(score float64) string {
	if score < 27.7 {
		return "ok"
	}
	if score < 39.6 {
		return "high"
	}
	if score < 55.5 {
		return "medium"
	}
	return "low"
}
