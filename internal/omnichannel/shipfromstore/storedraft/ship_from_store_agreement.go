package storedraft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreAgreementStatus where a ship from store agreement is in its life cycle.
type ShipFromStoreAgreementStatus string

const (
	ShipFromStoreAgreementStatusIdle     ShipFromStoreAgreementStatus = "idle"
	ShipFromStoreAgreementStatusWarming  ShipFromStoreAgreementStatus = "warming"
	ShipFromStoreAgreementStatusReady    ShipFromStoreAgreementStatus = "ready"
	ShipFromStoreAgreementStatusDraining ShipFromStoreAgreementStatus = "draining"
	ShipFromStoreAgreementStatusStopped  ShipFromStoreAgreementStatus = "stopped"
)

// ShipFromStoreAgreement is a ship from store agreement as the ship from store team keeps it.
type ShipFromStoreAgreement struct {
	Code         string
	Label        string
	ContactEmail string
	Attempts     int
	ExternalRef  string
	Status       ShipFromStoreAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreAgreement) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreAgreementStatusStopped:
		return true
	}
	return false
}

func (s *ShipFromStoreAgreement) CanMoveTo(next ShipFromStoreAgreementStatus) bool {
	switch s.Status {
	case ShipFromStoreAgreementStatusIdle:
		switch next {
		case ShipFromStoreAgreementStatusWarming, ShipFromStoreAgreementStatusDraining:
			return true
		}
		return false
	case ShipFromStoreAgreementStatusWarming:
		switch next {
		case ShipFromStoreAgreementStatusReady, ShipFromStoreAgreementStatusStopped:
			return true
		}
		return false
	case ShipFromStoreAgreementStatusReady:
		return next == ShipFromStoreAgreementStatusDraining || next == ShipFromStoreAgreementStatusStopped
	case ShipFromStoreAgreementStatusDraining:
		return next == ShipFromStoreAgreementStatusStopped
	}
	return false
}

func (s *ShipFromStoreAgreement) MoveTo(next ShipFromStoreAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShipFromStoreAgreement) MeasuredValue() float64 {
	return float64(s.Attempts)
}

func (s *ShipFromStoreAgreement) Copy() *ShipFromStoreAgreement {
	return &ShipFromStoreAgreement{
		Code:         s.Code,
		Label:        s.Label,
		ContactEmail: s.ContactEmail,
		Attempts:     s.Attempts,
		ExternalRef:  s.ExternalRef,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreAgreement) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShipFromStoreAgreement starts a ship from store agreement in status idle.
func NewShipFromStoreAgreement(code string, label string) *ShipFromStoreAgreement {
	return &ShipFromStoreAgreement{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Attempts:     0,
		ExternalRef:  "",
		Status:       ShipFromStoreAgreementStatusIdle,
	}
}

// ShipFromStoreAgreementRule is a rule a ship from store agreement must pass. Check returns its problems, or
// none.
type ShipFromStoreAgreementRule interface {
	Check(item *ShipFromStoreAgreement) []string
}

type ShipFromStoreAgreementExternalRefLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreAgreementRule = (*ShipFromStoreAgreementExternalRefLengthRule)(nil)

func (s *ShipFromStoreAgreementExternalRefLengthRule) Check(item *ShipFromStoreAgreement) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreAgreementRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreAgreementRule = (*ShipFromStoreAgreementRequiredCodeRule)(nil)

func (s *ShipFromStoreAgreementRequiredCodeRule) Check(item *ShipFromStoreAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreAgreementLabelLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreAgreementRule = (*ShipFromStoreAgreementLabelLengthRule)(nil)

func (s *ShipFromStoreAgreementLabelLengthRule) Check(item *ShipFromStoreAgreement) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreAgreementRequiredLabelRule struct {
	Message string
}

var _ ShipFromStoreAgreementRule = (*ShipFromStoreAgreementRequiredLabelRule)(nil)

func (s *ShipFromStoreAgreementRequiredLabelRule) Check(item *ShipFromStoreAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreAgreementContactEmailLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreAgreementRule = (*ShipFromStoreAgreementContactEmailLengthRule)(nil)

func (s *ShipFromStoreAgreementContactEmailLengthRule) Check(item *ShipFromStoreAgreement) []string {
	size := len(item.ContactEmail)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreAgreementRequiredContactEmailRule struct {
	Message string
}

var _ ShipFromStoreAgreementRule = (*ShipFromStoreAgreementRequiredContactEmailRule)(nil)

func (s *ShipFromStoreAgreementRequiredContactEmailRule) Check(item *ShipFromStoreAgreement) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShipFromStoreAgreementValidator runs every rule of a ship from store agreement.
type ShipFromStoreAgreementValidator struct {
	Rules []ShipFromStoreAgreementRule
}

func (s *ShipFromStoreAgreementValidator) Validate(item *ShipFromStoreAgreement) []string {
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

func (s *ShipFromStoreAgreementValidator) RequireValid(item *ShipFromStoreAgreement) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreAgreementValidator) ValidateAll(items []*ShipFromStoreAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreAgreementValidator() *ShipFromStoreAgreementValidator {
	return &ShipFromStoreAgreementValidator{
		Rules: []ShipFromStoreAgreementRule{
			&ShipFromStoreAgreementExternalRefLengthRule{MaxLength: 120},
			&ShipFromStoreAgreementRequiredCodeRule{Message: "ship from store agreement needs this field"},
			&ShipFromStoreAgreementLabelLengthRule{MaxLength: 255},
			&ShipFromStoreAgreementRequiredLabelRule{Message: "ship from store agreement needs this field"},
			&ShipFromStoreAgreementContactEmailLengthRule{MaxLength: 80},
			&ShipFromStoreAgreementRequiredContactEmailRule{Message: "ship from store agreement needs a value"},
		},
	}
}

// ShipFromStoreAgreementView how screens and exports show a ship from store agreement.
type ShipFromStoreAgreementView struct {
	CodeText     string
	Label        string
	ContactEmail string
	AttemptsText string
	ExternalRef  string
	StatusLabel  string
}

func ToShipFromStoreAgreementView(item *ShipFromStoreAgreement) *ShipFromStoreAgreementView {
	return &ShipFromStoreAgreementView{
		CodeText:     text.Truncate(item.Code, 120),
		Label:        text.Truncate(item.Label, 120),
		ContactEmail: text.Truncate(item.ContactEmail, 80),
		AttemptsText: strconv.Itoa(item.Attempts),
		ExternalRef:  item.ExternalRef,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreAgreementViews(items []*ShipFromStoreAgreement) []*ShipFromStoreAgreementView {
	views := []*ShipFromStoreAgreementView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreAgreementView(item))
	}
	return views
}

func SumShipFromStoreAgreementView(view *ShipFromStoreAgreementView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedAttempts), nil
}

func ShipFromStoreAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeShipFromStoreAgreement runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreAgreement() int {
	policy := retry.DefaultPolicy("ship-from-store-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeShipFromStoreAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShipFromStoreAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
