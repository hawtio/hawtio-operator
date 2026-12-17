//go:build integration

package hawtiotest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"k8s.io/apimachinery/pkg/runtime"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	"github.com/hawtio/hawtio-operator/pkg/clients"

	"github.com/hawtio/hawtio-operator/pkg/controller/internal/hawtiotest"
	hawtiomgr "github.com/hawtio/hawtio-operator/pkg/manager"
)

var testTools *hawtiotest.TestTools
var testEnv *envtest.Environment

var bobUser = "bob"
var bobClient client.Client

// TestIntegrationController registers the testing suite with 'go test'.
func TestIntegrationController(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Controller Suite")
}

//
// Create a new user "bob" that has limited access
//
func createBobClient(ctx context.Context, adminClient client.Client, scheme *runtime.Scheme) client.Client {
	bobUser, err := testEnv.AddUser(envtest.User{
		Name:   "bob",
		Groups: []string{"system:authenticated"},
	}, nil)
	Expect(err).NotTo(HaveOccurred())

	bobClient, err := client.New(bobUser.Config(), client.Options{Scheme: scheme})
	Expect(err).NotTo(HaveOccurred())

	//
	// Allow bob to create Hawtio CRs
	//
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "hawtio-editor",
			Namespace: hawtiotest.HawtioNamespace,
		},
		Rules: []rbacv1.PolicyRule{
			{
				APIGroups: []string{"hawt.io"},
				Resources: []string{"hawtios"},
				Verbs:     []string{"get", "list", "watch", "create", "update", "patch", "delete"},
			},
		},
	}
	Expect(adminClient.Create(ctx, role)).To(Succeed())

	roleBinding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "bob-hawtio-editor",
			Namespace: hawtiotest.HawtioNamespace,
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:     "User",
				Name:     "bob",
				APIGroup: "rbac.authorization.k8s.io",
			},
		},
		RoleRef: rbacv1.RoleRef{
			Kind:     "Role",
			Name:     role.Name,
			APIGroup: "rbac.authorization.k8s.io",
		},
	}
	Expect(adminClient.Create(ctx, roleBinding)).To(Succeed())

	return bobClient
}

// BeforeSuite runs once before any tests in the suite.
var _ = BeforeSuite(func() {

	// Ensure the controller is placed under test mode
	os.Setenv("HAWTIO_UNDER_TEST", "true")
	os.Setenv("POD_NAME", hawtiotest.OperatorPodName)
	os.Setenv("POD_NAMESPACE", hawtiotest.OperatorPodNS)

	logf.SetLogger(zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true)))

	// Use a context that can be cancelled
	ctx, cancel := context.WithCancel(context.Background())

	By("bootstrapping test environment")
	testEnv = &envtest.Environment{
		// CRDDirectoryPaths tells envtest where to find your CRD YAMLs
		CRDDirectoryPaths: []string{
			filepath.Join(hawtiotest.FindProjectRoot(), "deploy", "crd"),

			// Point directly to the OpenShift CRDs in your vendor dir
			filepath.Join("testdata", "crds"),
		},
		ErrorIfCRDPathMissing: true,
		DownloadBinaryAssets:  true,
		WebhookInstallOptions: envtest.WebhookInstallOptions{
			Paths: []string{
				filepath.Join("testdata", "webhook.yml"),
			},
		},
	}

	var err error
	cfg, err := testEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	Expect(cfg).NotTo(BeNil())

	//
	// Adds webhook support to tests
	//
	webhookInstallOpts := &testEnv.WebhookInstallOptions
	Expect(webhookInstallOpts).NotTo(BeNil())

	webhookOptions := webhook.Options{
		Host:    webhookInstallOpts.LocalServingHost,
		Port:    webhookInstallOpts.LocalServingPort,
		CertDir: webhookInstallOpts.LocalServingCertDir,
	}

	scheme, err := hawtiomgr.ConfigureScheme()
	Expect(err).NotTo(HaveOccurred())

	// Create the Kubernetes client for interacting with the test environment.
	k8sClient, err := client.New(cfg, client.Options{Scheme: scheme})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient).NotTo(BeNil())

	bobClient = createBobClient(ctx, k8sClient, scheme)

	clientTools, err := clients.NewTools(cfg)
	Expect(err).NotTo(HaveOccurred())
	Expect(clientTools).NotTo(BeNil())

	logger := logf.Log.WithName("Integration_Test")

	// Optional: You can set a timeout for test setup
	SetDefaultEventuallyTimeout(30 * time.Second)

	testTools = &hawtiotest.TestTools{
		Platform:        "OpenShift",
		Scheme:          scheme,
		Cancel:          cancel,
		Cfg:             cfg,
		Ctx:             ctx,
		K8sClient:       k8sClient,
		Logger:          logger,
		ClientTools:     clientTools,
		WatchNamespaces: "",
		// Supplies webhook options to the manager
		WebhookOptions: webhookOptions,
	}

	//
	// Create openshift-service-ca Namespace
	//
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: "openshift-service-ca"},
	}
	err = testTools.K8sClient.Create(ctx, ns)
	Expect(err).NotTo(HaveOccurred())

	hawtiotest.SetupOperatorPod(ctx, testTools)
})

// AfterSuite runs once after all tests in the suite have finished.
var _ = AfterSuite(func() {
	By("stopping the manager")
	testTools.Cancel() // Signal the manager's goroutine to stop

	By("tearing down the test environment")
	// Now it's safe to stop the API server
	err := testEnv.Stop()
	Expect(err).NotTo(HaveOccurred())
})
