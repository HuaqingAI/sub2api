//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestAdminGroupOpenAIFastPolicyCreate(t *testing.T) {
	for _, platform := range []string{PlatformOpenAI, PlatformComposite, PlatformAnthropic} {
		for _, policy := range []string{"", GroupOpenAIFastPolicyAllow, GroupOpenAIFastPolicyDowngrade, GroupOpenAIFastPolicyDeny} {
			t.Run(platform+"/"+policy, func(t *testing.T) {
				repo := &groupRepoStubForAdmin{}
				svc := &adminServiceImpl{groupRepo: repo}
				created, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
					Name: "policy", Platform: platform, RateMultiplier: 1, OpenAIFastPolicy: policy,
				})
				require.NoError(t, err)
				want := NormalizeGroupOpenAIFastPolicy(policy)
				if platform == PlatformAnthropic {
					want = GroupOpenAIFastPolicyAllow
				}
				require.Equal(t, want, created.OpenAIFastPolicy)
				require.Equal(t, want, repo.created.OpenAIFastPolicy)
			})
		}
	}
}

func TestAdminGroupOpenAIFastPolicyRejectsInvalidWrites(t *testing.T) {
	for _, platform := range []string{PlatformOpenAI, PlatformAnthropic} {
		t.Run(platform, func(t *testing.T) {
			repo := &groupRepoStubForAdmin{getByID: &Group{ID: 7, Platform: platform, OpenAIFastPolicy: GroupOpenAIFastPolicyDeny}}
			svc := &adminServiceImpl{groupRepo: repo}
			_, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
				Name: "policy", Platform: platform, RateMultiplier: 1, OpenAIFastPolicy: "invalid",
			})
			require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
			require.Nil(t, repo.created)
			invalid := "invalid"
			_, err = svc.UpdateGroup(context.Background(), 7, &UpdateGroupInput{OpenAIFastPolicy: &invalid})
			require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
			require.Nil(t, repo.updated)
			require.Equal(t, GroupOpenAIFastPolicyDeny, repo.getByID.OpenAIFastPolicy)
		})
	}
}

func TestAdminGroupOpenAIFastPolicyUpdatePreservesAndResets(t *testing.T) {
	repo := &groupRepoStubForAdmin{getByID: &Group{ID: 7, Name: "policy", Platform: PlatformOpenAI, Status: StatusActive, OpenAIFastPolicy: GroupOpenAIFastPolicyDeny, ForceOpenAIFast: true}}
	invalidator := &authCacheInvalidatorStub{}
	svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}
	group, err := svc.UpdateGroup(context.Background(), 7, &UpdateGroupInput{Name: "renamed"})
	require.NoError(t, err)
	require.Equal(t, GroupOpenAIFastPolicyDeny, group.OpenAIFastPolicy)
	require.True(t, group.ForceOpenAIFast, "a restriction overrides forcing at runtime without clearing existing settings")

	downgrade := GroupOpenAIFastPolicyDowngrade
	group, err = svc.UpdateGroup(context.Background(), 7, &UpdateGroupInput{OpenAIFastPolicy: &downgrade})
	require.NoError(t, err)
	require.Equal(t, downgrade, group.OpenAIFastPolicy)
	require.Equal(t, []int64{7, 7}, invalidator.groupIDs)

	empty := ""
	group, err = svc.UpdateGroup(context.Background(), 7, &UpdateGroupInput{OpenAIFastPolicy: &empty})
	require.NoError(t, err)
	require.Equal(t, GroupOpenAIFastPolicyAllow, group.OpenAIFastPolicy)

	group, err = svc.UpdateGroup(context.Background(), 7, &UpdateGroupInput{OpenAIFastPolicy: &downgrade, Platform: PlatformAnthropic})
	require.NoError(t, err)
	require.Equal(t, GroupOpenAIFastPolicyAllow, group.OpenAIFastPolicy)
}
