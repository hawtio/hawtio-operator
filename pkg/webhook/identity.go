package webhook

import (
	"context"
	"fmt"

	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// OperatorIdentity identify type
type OperatorIdentity struct {
	Username string
	UID      string
}

// ResolveOperatorIdentity determines the owner idenity of the operator
func ResolveOperatorIdentity(ctx context.Context, apiClient kubernetes.Interface) (OperatorIdentity, error) {
	resp, err := apiClient.AuthenticationV1().SelfSubjectReviews().Create(
		ctx,
		&authenticationv1.SelfSubjectReview{},
		metav1.CreateOptions{},
	)
	if err != nil {
		return OperatorIdentity{}, fmt.Errorf("failed to resolve operator identity: %w", err)
	}
	if resp.Status.UserInfo.Username == "" {
		return OperatorIdentity{}, fmt.Errorf("SelfSubjectReview returned an empty username")
	}
	return OperatorIdentity{
		Username: resp.Status.UserInfo.Username,
		UID:      resp.Status.UserInfo.UID,
	}, nil
}

// Matches tests the operator id against another given user
func (id OperatorIdentity) Matches(u authenticationv1.UserInfo) bool {
	if id.Username == "" || u.Username != id.Username {
		return false
	}
	if id.UID != "" && u.UID != id.UID {
		return false
	}
	return true
}
