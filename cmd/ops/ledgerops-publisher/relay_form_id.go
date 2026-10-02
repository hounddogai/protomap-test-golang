package main

import (
	"context"
	"fmt"

	formsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forms/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"google.golang.org/grpc"
)

// relayFormID reads acme.forms.v1.FormService/CloneForm and hands what it keeps to acme.promotions.v1.PromotionWorkflowService.
func relayFormID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := formsv1.NewFormServiceClient(conn)
	found, err := upstream.CloneForm(ctx, &formsv1.CloneFormRequest{RequestId: "live-relay-form-id"})
	if err != nil {
		return fmt.Errorf("acme.forms.v1.FormService/CloneForm: %w", err)
	}
	rec := relayFormIDRecord{
		FormID:  found.GetForm().GetFormId(),
		Message: found.GetResult().GetMessage(),
	}
	return relayFormIDPromotionWorkflow{client: promotionsv1.NewPromotionWorkflowServiceClient(conn)}.Apply(ctx, rec)
}

// relayFormIDRecord is what relayFormID keeps of each CloneForm response.
type relayFormIDRecord struct {
	FormID  string
	Message string
}

// relayFormIDPromotionWorkflow sends records to acme.promotions.v1.PromotionWorkflowService.
type relayFormIDPromotionWorkflow struct {
	client promotionsv1.PromotionWorkflowServiceClient
}

func (s relayFormIDPromotionWorkflow) Apply(ctx context.Context, rec relayFormIDRecord) error {
	_, err := s.client.AdvancePromotionWorkflow(ctx, &promotionsv1.AdvancePromotionWorkflowRequest{Promotion: &promotionsv1.Promotion{PromotionId: rec.Message}, Details: &promotionsv1.AdvancePromotionWorkflowRequest_Details{InitiatedBy: rec.FormID}})
	return err
}
