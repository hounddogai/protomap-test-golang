package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	localizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/localization/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	"google.golang.org/grpc"
)

// replayTranslationKeysStatus reads acme.localization.v1.TranslationKeyQueryService/CountTranslationKeys and hands what it keeps to the sink of its kind.
func replayTranslationKeysStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := localizationv1.NewTranslationKeyQueryServiceClient(conn)
	resp, err := reader.CountTranslationKeys(ctx, &localizationv1.CountTranslationKeysRequest{OrderBy: "live-replay-translation-keys-status"})
	if err != nil {
		return fmt.Errorf("acme.localization.v1.TranslationKeyQueryService/CountTranslationKeys: %w", err)
	}
	rec := replayTranslationKeysStatusRecord{
		Status:        resp.GetResult().GetStatus(),
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	registry := map[string]replayTranslationKeysStatusDestination{}
	for _, entry := range []struct {
		kind string
		sink replayTranslationKeysStatusDestination
	}{
		{"api-credential-admin", replayTranslationKeysStatusAPICredentialAdmin{client: identityv1.NewApiCredentialAdminServiceClient(conn)}},
		{"secret", replayTranslationKeysStatusSecret{client: secretsv1.NewSecretServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["api-credential-admin"].Deliver(ctx, rec)
}

// replayTranslationKeysStatusDestination is where replayTranslationKeysStatus hands each record.
type replayTranslationKeysStatusDestination interface {
	Deliver(ctx context.Context, rec replayTranslationKeysStatusRecord) error
}

// replayTranslationKeysStatusRecord is what replayTranslationKeysStatus keeps of each CountTranslationKeys response.
type replayTranslationKeysStatusRecord struct {
	Status        string
	Message       string
	CorrelationID string
}

// replayTranslationKeysStatusAPICredentialAdmin hands records to acme.identity.v1.ApiCredentialAdminService.
type replayTranslationKeysStatusAPICredentialAdmin struct {
	client identityv1.ApiCredentialAdminServiceClient
}

func (s replayTranslationKeysStatusAPICredentialAdmin) Deliver(ctx context.Context, rec replayTranslationKeysStatusRecord) error {
	_, err := s.client.TransferApiCredential(ctx, &identityv1.TransferApiCredentialRequest{Reason: rec.CorrelationID})
	return err
}

// replayTranslationKeysStatusSecret hands records to acme.secrets.v1.SecretService.
type replayTranslationKeysStatusSecret struct{ client secretsv1.SecretServiceClient }

func (s replayTranslationKeysStatusSecret) Deliver(ctx context.Context, rec replayTranslationKeysStatusRecord) error {
	_, err := s.client.SearchSecrets(ctx, &secretsv1.SearchSecretsRequest{Filter: &secretsv1.SearchSecretsRequest_Filter{OwnerId: rec.Status}, Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}
