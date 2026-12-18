package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	hawtiov2 "github.com/hawtio/hawtio-operator/pkg/apis/hawtio/v2"

	admissionv1 "k8s.io/api/admission/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

type HawtioGuard struct {
	operatorIdentity OperatorIdentity
	apiClient        kubernetes.Interface
	decoder          admission.Decoder
}

// NewHawtioGuard creates a new HawtioGuard webhook
// - is passed the identity of the operator
// - an apiClient for conducting SubjectAccessReviews
func NewHawtioGuard(id OperatorIdentity, apiClient kubernetes.Interface) (*HawtioGuard, error) {
	if id.Username == "" {
		return nil, errors.New("cannot construct HawtioGuard: operator identity username is empty")
	}

	if apiClient == nil {
		return nil, errors.New("cannot construct HawtioGuard: apiClient is nil")
	}

	return &HawtioGuard{
		operatorIdentity: id,
		apiClient:        apiClient,
	}, nil
}

// InjectDecoder injects the decoder automatically from controller-runtime
func (m *HawtioGuard) InjectDecoder(d admission.Decoder) error {
	m.decoder = d
	return nil
}

// Handle monitors Hawtio Custom Resources and ensures that the
// modified-by annotation has the value of the editor of the resource
func (m *HawtioGuard) Handle(ctx context.Context, req admission.Request) admission.Response {
	if m.operatorIdentity.Username == "" || m.apiClient == nil {
		return admission.Errored(
			http.StatusInternalServerError,
			errors.New("HawtioGuard is misconfigured: missing operator identity or apiClient"),
		)
	}

	if req.SubResource != "" {
		return admission.Allowed("HawtioGuard: updates to subresources accepted")
	}

	if req.Operation != admissionv1.Create && req.Operation != admissionv1.Update {
		return admission.Allowed("HawtioGuard: operation does not require guard checks")
	}

	// Operator writes (e.g., adding finalizers): skip SAR and leave modified-by untouched.
	if m.operatorIdentity.Matches(req.UserInfo) {
		return admission.Allowed("HawtioGuard: operator update accepted")
	}

	if req.UserInfo.Username == "" {
		return admission.Denied("HawtioGuard: refusing request as caller identity username is empty")
	}

	newHawtio := &hawtiov2.Hawtio{}
	// Decode incoming Hawtio CR
	err := m.decoder.Decode(req, newHawtio)
	if err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}

	var oldHawtio *hawtiov2.Hawtio
	if req.Operation == admissionv1.Update {
		oldHawtio = &hawtiov2.Hawtio{}
		if err := m.decoder.DecodeRaw(req.OldObject, oldHawtio); err != nil {
			return admission.Errored(http.StatusBadRequest, err)
		}
	}

	//
	// Does the user have the privilege to change certain resource attributes
	//
	if resp, denied := m.authorizeUser(ctx, req, oldHawtio, newHawtio); denied {
		return resp
	}

	//
	// Authorized non-operator CREATE/UPDATE
	// overwrite modified-by with API-server-verified caller.
	//
	annotations := newHawtio.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations["hawtio.io/last-modified-by"] = req.UserInfo.Username // replace with your existing constant
	newHawtio.SetAnnotations(annotations)

	// Marshal the modified object back to JSON
	marshaledHawtio, err := json.Marshal(newHawtio)
	if err != nil {
		return admission.Errored(http.StatusInternalServerError, err)
	}

	// Return a JSONPatch response back to the API server
	return admission.PatchResponseFromRaw(req.Object.Raw, marshaledHawtio)
}

// authorizeUser determines if user can make change to Hawtio CR
// returns true if change should be denied, false if it is accepted
func (m *HawtioGuard) authorizeUser(ctx context.Context, req admission.Request, oldHawtio *hawtiov2.Hawtio, newHawtio *hawtiov2.Hawtio) (admission.Response, bool) {
	checks := requiredResourceAttributes(req.Namespace, oldHawtio, newHawtio)
	if len(checks) == 0 {
		return admission.Response{}, false
	}

	var extra map[string]authorizationv1.ExtraValue
	if len(req.UserInfo.Extra) > 0 {
		extra = make(map[string]authorizationv1.ExtraValue, len(req.UserInfo.Extra))
		for k, val := range req.UserInfo.Extra {
			extra[k] = authorizationv1.ExtraValue(val)
		}
	}

	for _, resourceAttr := range checks {
		sar := &authorizationv1.SubjectAccessReview{
			Spec: authorizationv1.SubjectAccessReviewSpec{
				ResourceAttributes: resourceAttr,
				User:               req.UserInfo.Username,
				UID:                req.UserInfo.UID,
				Groups:             req.UserInfo.Groups,
				Extra:              extra,
			},
		}

		res, err := m.apiClient.AuthorizationV1().SubjectAccessReviews().Create(ctx, sar, metav1.CreateOptions{})
		if err != nil {
			return admission.Errored(http.StatusInternalServerError, fmt.Errorf("HawtioGuard: authorization check failed: %w", err)), true
		}
		if !res.Status.Allowed {
			return admission.Denied(fmt.Sprintf("HawtioGuard: user %s not authorized: %s", req.UserInfo.Username, res.Status.Reason)), true
		}
	}

	return admission.Response{}, false
}

// requiredResourceAttributes constructs an array of privileged resource attributes
// To be extended with future checks if necessary
func requiredResourceAttributes(namespace string, oldHawtio *hawtiov2.Hawtio, newHawtio *hawtiov2.Hawtio) []*authorizationv1.ResourceAttributes {
	newHost := newHawtio.Spec.RouteHostName
	oldHost := ""
	if oldHawtio != nil {
		oldHost = oldHawtio.Spec.RouteHostName
	}

	//
	// Skip SAR if no custom host is set
	// or if an existing custom host is unchanged.
	//
	if newHost == "" || newHost == oldHost {
		return nil
	}

	return []*authorizationv1.ResourceAttributes{
		// Does the user have the privilege to create a custom-host in a route
		&authorizationv1.ResourceAttributes{
			Namespace:   namespace,
			Verb:        "create",
			Group:       "route.openshift.io",
			Resource:    "routes",
			Subresource: "custom-host",
		},
	}
}
