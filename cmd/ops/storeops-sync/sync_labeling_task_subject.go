package main

import (
	"context"
	"fmt"

	authorizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/authorization/v1"
	labelingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/labeling/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// syncLabelingTaskSubject reads acme.labeling.v1.LabelingTaskCalculationService/CalculateLabelingTask and hands what it keeps to acme.authorization.v1.AccessPolicyService.
func syncLabelingTaskSubject(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := labelingv1.NewLabelingTaskCalculationServiceClient(conn)
	found, err := upstream.CalculateLabelingTask(ctx, &labelingv1.CalculateLabelingTaskRequest{Reason: "current-sync-labeling-task-subject"})
	if err != nil {
		return fmt.Errorf("acme.labeling.v1.LabelingTaskCalculationService/CalculateLabelingTask: %w", err)
	}
	rec := syncLabelingTaskSubjectRecord{
		Subject:        text.Normalize(found.GetLabelingTask().GetSubject()),
		CurrencyCode:   found.GetBreakdown().GetCurrencyCode(),
		Message:        found.GetResult().GetMessage(),
		LabelingTaskID: found.GetLabelingTask().GetLabelingTaskId(),
	}
	return syncLabelingTaskSubjectAccessPolicy{client: authorizationv1.NewAccessPolicyServiceClient(conn)}.Push(ctx, rec)
}

// syncLabelingTaskSubjectRecord is what syncLabelingTaskSubject keeps of each CalculateLabelingTask response.
type syncLabelingTaskSubjectRecord struct {
	Subject        string
	CurrencyCode   string
	Message        string
	LabelingTaskID string
}

// syncLabelingTaskSubjectAccessPolicy passes records to acme.authorization.v1.AccessPolicyService.
type syncLabelingTaskSubjectAccessPolicy struct {
	client authorizationv1.AccessPolicyServiceClient
}

func (s syncLabelingTaskSubjectAccessPolicy) Push(ctx context.Context, rec syncLabelingTaskSubjectRecord) error {
	_, err := s.client.CreateAccessPolicy(ctx, &authorizationv1.CreateAccessPolicyRequest{AccessPolicy: &authorizationv1.AccessPolicy{Name: rec.CurrencyCode, Description: rec.Message, AccessPolicyId: rec.LabelingTaskID}})
	return err
}
