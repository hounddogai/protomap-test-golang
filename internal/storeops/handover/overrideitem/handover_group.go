package overrideitem

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverGroupStatus where a handover group is in its life cycle.
type HandoverGroupStatus string

const (
	HandoverGroupStatusIdle     HandoverGroupStatus = "idle"
	HandoverGroupStatusWarming  HandoverGroupStatus = "warming"
	HandoverGroupStatusReady    HandoverGroupStatus = "ready"
	HandoverGroupStatusDraining HandoverGroupStatus = "draining"
	HandoverGroupStatusStopped  HandoverGroupStatus = "stopped"
)

// HandoverGroup is a handover group as the handover team keeps it.
type HandoverGroup struct {
	Code      string
	Label     string
	UnitPrice float64
	Approved  bool
	Phone     string
	UpdatedAt int
	Summary   string
	Status    HandoverGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverGroup) IsTerminal() bool {
	switch h.Status {
	case HandoverGroupStatusStopped:
		return true
	}
	return false
}

func (h *HandoverGroup) CanMoveTo(next HandoverGroupStatus) bool {
	switch h.Status {
	case HandoverGroupStatusIdle:
		switch next {
		case HandoverGroupStatusDraining:
			return true
		}
		return false
	case HandoverGroupStatusWarming:
		return next == HandoverGroupStatusReady || next == HandoverGroupStatusStopped
	case HandoverGroupStatusReady:
		switch next {
		case HandoverGroupStatusDraining:
			return true
		}
		return false
	case HandoverGroupStatusDraining:
		switch next {
		case HandoverGroupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverGroup) MoveTo(next HandoverGroupStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover group %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverGroup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Label)
}

func (h *HandoverGroup) NetVolume() float64 {
	return math.Round((float64(h.UpdatedAt)+h.UnitPrice)*100) / 100
}

func (h *HandoverGroup) Copy() *HandoverGroup {
	return &HandoverGroup{
		Code:      h.Code,
		Label:     h.Label,
		UnitPrice: h.UnitPrice,
		Approved:  h.Approved,
		Phone:     h.Phone,
		UpdatedAt: h.UpdatedAt,
		Summary:   h.Summary,
		Status:    h.Status,
	}
}

func (h *HandoverGroup) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoverGroup starts a handover group in status idle.
func NewHandoverGroup(code string, label string) *HandoverGroup {
	return &HandoverGroup{
		Code:      code,
		Label:     label,
		UnitPrice: 0.0,
		Approved:  false,
		Phone:     "",
		UpdatedAt: 0,
		Summary:   "",
		Status:    HandoverGroupStatusIdle,
	}
}

// HandoverGroupRule is a rule a handover group must pass. Check returns its problems, or none.
type HandoverGroupRule interface {
	Check(item *HandoverGroup) []string
}

type HandoverGroupPhoneLengthRule struct {
	MaxLength int
}

var _ HandoverGroupRule = (*HandoverGroupPhoneLengthRule)(nil)

func (h *HandoverGroupPhoneLengthRule) Check(item *HandoverGroup) []string {
	size := len(item.Phone)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverGroupRequiredPhoneRule struct {
	Message string
}

var _ HandoverGroupRule = (*HandoverGroupRequiredPhoneRule)(nil)

func (h *HandoverGroupRequiredPhoneRule) Check(item *HandoverGroup) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverGroupCodeLengthRule struct {
	MaxLength int
}

var _ HandoverGroupRule = (*HandoverGroupCodeLengthRule)(nil)

func (h *HandoverGroupCodeLengthRule) Check(item *HandoverGroup) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverGroupRequiredLabelRule struct {
	Message string
}

var _ HandoverGroupRule = (*HandoverGroupRequiredLabelRule)(nil)

func (h *HandoverGroupRequiredLabelRule) Check(item *HandoverGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverGroupLabelLengthRule struct {
	MaxLength int
}

var _ HandoverGroupRule = (*HandoverGroupLabelLengthRule)(nil)

func (h *HandoverGroupLabelLengthRule) Check(item *HandoverGroup) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverGroupRequiredCodeRule struct {
	Message string
}

var _ HandoverGroupRule = (*HandoverGroupRequiredCodeRule)(nil)

func (h *HandoverGroupRequiredCodeRule) Check(item *HandoverGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoverGroupValidator runs every rule of a handover group.
type HandoverGroupValidator struct {
	Rules []HandoverGroupRule
}

func (h *HandoverGroupValidator) Validate(item *HandoverGroup) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverGroupValidator) RequireValid(item *HandoverGroup) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverGroupValidator) ValidateAll(items []*HandoverGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverGroupValidator() *HandoverGroupValidator {
	return &HandoverGroupValidator{
		Rules: []HandoverGroupRule{
			&HandoverGroupPhoneLengthRule{MaxLength: 3600},
			&HandoverGroupRequiredPhoneRule{Message: "handover group needs this field"},
			&HandoverGroupCodeLengthRule{MaxLength: 64},
			&HandoverGroupRequiredLabelRule{Message: "handover group needs this field"},
			&HandoverGroupLabelLengthRule{MaxLength: 16},
			&HandoverGroupRequiredCodeRule{Message: "handover group needs a value"},
		},
	}
}

// HandoverGroupView how screens and exports show a handover group.
type HandoverGroupView struct {
	CodeText     string
	LabelText    string
	UnitPrice    string
	ApprovedText string
	PhoneText    string
	UpdatedAt    string
	SummaryText  string
	StatusLabel  string
}

func ToHandoverGroupView(item *HandoverGroup) *HandoverGroupView {
	return &HandoverGroupView{
		CodeText:     text.Truncate(item.Code, 64),
		LabelText:    item.Label,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		PhoneText:    text.Truncate(item.Phone, 64),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		SummaryText:  item.Summary,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverGroupViews(items []*HandoverGroup) []*HandoverGroupView {
	views := []*HandoverGroupView{}
	for _, item := range items {
		views = append(views, ToHandoverGroupView(item))
	}
	return views
}

func SumHandoverGroupView(view *HandoverGroupView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedUnitPrice + float64(parsedUpdatedAt), nil
}

// HandoverGroupBudgetFit counts how many amounts fit in a budget of 45128.0, in order.
func HandoverGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45128.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyHandoverGroup names the band a handover group score falls in.
func ClassifyHandoverGroup(score float64) string {
	if score < 62.0 {
		return "medium"
	}
	if score < 73.7 {
		return "low"
	}
	return "critical"
}

// ProbeHandoverGroup runs the default retry policy against a probe that succeeds late.
func ProbeHandoverGroup() int {
	policy := retry.DefaultPolicy("handover-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
