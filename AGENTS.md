# AGENTS.md - Hawtio Operator Project Guide

## Project Overview

The **Hawtio Operator** is a Kubernetes operator that manages the lifecycle of [Hawtio Online](https://github.com/hawtio/hawtio-online) instances. Built using the [Operator SDK](https://sdk.operatorframework.io/), it automates deployment, configuration, and management of Hawtio web consoles for monitoring and managing Java applications via JMX.

**Key Capabilities:**
- Automated deployment and configuration of Hawtio Online instances
- Support for both cluster-wide and namespace-scoped deployments
- OAuth/OpenID Connect integration for authentication
- Automatic TLS certificate management and rotation
- RBAC (Role-Based Access Control) configuration
- Automatic image updates via registry polling
- OpenShift Console integration (ConsoleLinks, YAML samples)

## Core Purpose

The operator serves as the control plane for Hawtio Online deployments, handling:

1. **Lifecycle Management**: Creating, updating, and deleting Hawtio Online resources
2. **Security Configuration**: Managing OAuth clients, TLS certificates, and RBAC policies
3. **Network Configuration**: Setting up Routes (OpenShift) or Ingress (Kubernetes) resources
4. **Configuration Management**: Generating and maintaining ConfigMaps for Hawtio settings
5. **Update Management**: Polling container registries for new image versions and triggering rollouts

## Architecture

### High-Level Components

```
┌─────────────────────────────────────────────────────────────┐
│                    Kubernetes/OpenShift Cluster              │
│                                                              │
│  ┌────────────────────────────────────────────────────┐    │
│  │              Hawtio Operator                        │    │
│  │  ┌──────────────────────────────────────────────┐  │    │
│  │  │  Reconciliation Controller                    │  │    │
│  │  │  - Watches Hawtio CRs                        │  │    │
│  │  │  - Manages Deployments, Services, Routes     │  │    │
│  │  │  - Handles OAuth Clients                     │  │    │
│  │  │  - Certificate Rotation Logic                │  │    │
│  │  └──────────────────────────────────────────────┘  │    │
│  │  ┌──────────────────────────────────────────────┐  │    │
│  │  │  Registry Poller (Update Manager)            │  │    │
│  │  │  - Polls image registries                    │  │    │
│  │  │  - Triggers reconciliation on updates        │  │    │
│  │  └──────────────────────────────────────────────┘  │    │
│  │  ┌──────────────────────────────────────────────┐  │    │
│  │  │  Webhook (Admission Controller)              │  │    │
│  │  │  - Tracks CR modifications                   │  │    │
│  │  │  - Adds last-modified-by annotations         │  │    │
│  │  └──────────────────────────────────────────────┘  │    │
│  └────────────────────────────────────────────────────┘    │
│                           │                                  │
│                           │ manages                          │
│                           ▼                                  │
│  ┌────────────────────────────────────────────────────┐    │
│  │         Hawtio Online Deployment                    │    │
│  │  ┌──────────────────┐  ┌──────────────────────┐   │    │
│  │  │ Hawtio Container │  │ Gateway Container     │   │    │
│  │  │ (Nginx + UI)     │  │ (Express.js)          │   │    │
│  │  │ - Web UI         │  │ - Jolokia proxy       │   │    │
│  │  │ - Static assets  │  │ - Discovery API       │   │    │
│  │  │ - Port 8443      │  │ - RBAC enforcement    │   │    │
│  │  └──────────────────┘  └──────────────────────────┘   │    │
│  └────────────────────────────────────────────────────┘    │
│                           │                                  │
│                           │ connects to                      │
│                           ▼                                  │
│  ┌────────────────────────────────────────────────────┐    │
│  │      Java Applications (via Jolokia)                │    │
│  │  - JMX monitoring                                   │    │
│  │  - Management operations                            │    │
│  └────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────┘
```

### Operator Components

1. **Reconciliation Controller** (`pkg/controller/hawtio/`)
   - Main reconciliation loop handling Hawtio CR lifecycle
   - Manages owned resources (Deployments, Services, ConfigMaps, Secrets)
   - Implements finalizers for cleanup
   - Handles status updates

2. **Registry Poller** (`pkg/updater/`)
   - Periodically checks container registries for new image versions
   - Uses `go-containerregistry` library for registry interactions
   - Supports authenticated registries via pull secrets
   - Triggers cluster-wide reconciliation when updates detected

3. **Webhook Guard** (`pkg/webhook/`)
   - Mutating admission webhook
   - Adds `hawtio.io/last-modified-by` annotation to track CR modifications
   - Helps with audit trails and ownership tracking

4. **Resource Generators** (`pkg/resources/`)
   - Factory functions for Kubernetes resources
   - Separate implementations for OpenShift and Kubernetes
   - Handles platform-specific differences (Routes vs Ingress)

### Hawtio Online Deployment Architecture

Each Hawtio instance consists of two containers:

1. **Hawtio Container** (Nginx-based)
   - Serves the Hawtio web UI (static assets)
   - Handles TLS termination
   - Proxies requests to Gateway container
   - Port: 8443 (HTTPS) or 8080 (HTTP)

2. **Gateway Container** (Express.js/Node.js)
   - Provides Jolokia connection API
   - Implements application discovery logic
   - Enforces RBAC policies
   - Validates cluster URIs
   - Port: 3000

## Communication Flow

### User → Hawtio Online

1. User accesses Hawtio via Route/Ingress URL
2. OAuth/OIDC authentication (OpenShift) or service account token (Kubernetes)
3. Hawtio UI loads in browser
4. UI communicates with Gateway container for backend operations

### Hawtio Online → Java Applications

1. Java applications installed on cluster exposing their JMX telemetry via a [jolokia](https://jolokia.org/documentation.html) service
2. Deployment of applications advertise their jolokia service via a named "jolokia" port
3. Hawtio Online will scan all applications and list those applications with a jolokia service and list them in its console
4. Upon connection through the Hawtio Online console, the JMX telemetry is presented in charts, dashboards and visualisations

### Operator → Managed Resources

1. **Watch Phase**: Operator watches Hawtio CRs and owned resources
2. **Reconciliation**: On changes, operator reconciles desired vs actual state
3. **Resource Creation/Update**: Operator creates/updates Deployments, Services, etc.
4. **Status Updates**: Operator updates Hawtio CR status with current state

### Registry Polling Flow

1. Poller wakes up on schedule (configurable interval)
2. Fetches image digests from registry (with optional authentication)
3. Compares with cached digests
4. If changed, fires generic event to trigger reconciliation
5. Reconciler updates Deployment with new image references
6. Kubernetes performs rolling update

## Technology Stack

### Core Technologies

- **Language**: Go 1.26.7
- **Framework**: Operator SDK v1.42.2 / Kubebuilder v4
- **Kubernetes Client**: client-go v0.37.1
- **Controller Runtime**: controller-runtime v0.25.2

### Key Dependencies

| Package | Version | Purpose |
|---------|---------|---------|
| `k8s.io/api` | v0.37.1 | Kubernetes API types |
| `k8s.io/apimachinery` | v0.37.1 | Kubernetes API machinery |
| `k8s.io/client-go` | v0.37.1 | Kubernetes client library |
| `sigs.k8s.io/controller-runtime` | v0.25.2 | Controller framework |
| `github.com/openshift/api` | latest | OpenShift API types |
| `github.com/openshift/client-go` | latest | OpenShift client library |
| `github.com/google/go-containerregistry` | v0.22.1 | Container registry interactions |
| `github.com/operator-framework/operator-lib` | v0.19.0 | Operator utilities |
| `go.uber.org/zap` | v1.28.0 | Structured logging |
| `github.com/onsi/ginkgo/v2` | v2.33.0 | Testing framework |
| `github.com/onsi/gomega` | v1.44.0 | Matcher library |

### Build Tools

- **Kustomize**: v5.8.1 - Kubernetes manifest customization
- **Controller-gen**: v0.20.1 - Code and manifest generation
- **OPM**: v1.65.0 - Operator bundle management
- **YQ**: v4.53.2 - YAML processing

### Container Images

- **Operator Base**: Built from scratch (multi-stage build)
- **Hawtio Online**: `quay.io/hawtio/online:2.5.0` (default)
- **Hawtio Gateway**: `quay.io/hawtio/online-gateway:2.5.0` (default)
- **Base Images**: Red Hat UBI9 minimal images (for operand)

## Project Structure

```
hawtio-operator/
├── cmd/
│   └── manager/
│       └── main.go                    # Operator entry point
├── pkg/
│   ├── apis/
│   │   └── hawtio/
│   │       ├── v1/                    # Legacy API version
│   │       ├── v1alpha1/              # Alpha API version
│   │       └── v2/                    # Current API version
│   │           └── hawtio_types.go    # Hawtio CRD definition
│   ├── controller/
│   │   └── hawtio/
│   │       ├── hawtio_controller.go   # Main reconciliation logic
│   │       ├── certificate.go         # Certificate management
│   │       ├── lifecycle.go           # CR lifecycle handlers
│   │       ├── reconcile_*.go         # Resource reconciliation
│   │       └── internal/              # Integration tests
│   ├── resources/
│   │   ├── deployment.go              # Deployment generation
│   │   ├── service.go                 # Service generation
│   │   ├── configmap.go               # ConfigMap generation
│   │   ├── oauthclient.go             # OAuth client management
│   │   ├── kubernetes/                # K8s-specific resources
│   │   └── openshift/                 # OpenShift-specific resources
│   ├── updater/
│   │   ├── poller.go                  # Registry polling logic
│   │   └── worker.go                  # Update worker
│   ├── webhook/
│   │   └── guard.go                   # Admission webhook
│   ├── capabilities/
│   │   └── capabilities.go            # Platform detection
│   ├── openshift/
│   │   ├── console_links.go           # ConsoleLink management
│   │   └── console_yaml_samples.go    # YAML sample generation
│   └── util/
│       └── util.go                    # Utility functions
├── deploy/
│   ├── crd/                           # CRD manifests
│   ├── operator/                      # Operator deployment
│   ├── setup/                         # Setup resources (RBAC)
│   └── crs/                           # Sample CRs
├── bundle/                            # OLM bundle
├── config/                            # Configuration files
├── vendor/                            # Go dependencies
├── Makefile                           # Build automation
├── Dockerfile                         # Operator image build
└── go.mod                             # Go module definition
```

### Key Packages

#### `pkg/apis/hawtio/v2`
- **Purpose**: Defines the Hawtio Custom Resource Definition (CRD)
- **Key Types**:
  - `Hawtio`: Main CR type
  - `HawtioSpec`: Desired state specification
  - `HawtioStatus`: Observed state
  - `HawtioDeploymentType`: Cluster vs Namespace enum
- **Important Fields**:
  - `Type`: Deployment scope (Cluster/Namespace)
  - `Replicas`: Number of pod replicas
  - `Auth`: Authentication configuration
  - `RBAC`: RBAC settings
  - `Route`: Custom TLS certificate configuration
  - `Config`: Hawtio UI configuration

#### `pkg/controller/hawtio`
- **Purpose**: Core reconciliation logic
- **Key Functions**:
  - `Reconcile()`: Main reconciliation loop
  - `reconcileDeployment()`: Manages Deployment resources
  - `reconcileService()`: Manages Service resources
  - `reconcileRoute()`/`reconcileIngress()`: Network exposure
  - `reconcileOAuthClient()`: OAuth client management
  - `resolveMasterClientCertificate()`: Certificate lifecycle
- **Reconciliation Phases**:
  1. Setup & Fetch
  2. Deletion & Finalizers
  3. Initialize Status
  4. Reconcile & Deploy
  5. Update Status

#### `pkg/resources`
- **Purpose**: Resource generation and templating
- **Key Generators**:
  - `NewDeployment()`: Creates Deployment with 2 containers
  - `NewService()`: Creates Service for Hawtio
  - `NewConfigMap()`: Generates Hawtio configuration
  - `NewOAuthClient()`: Creates OAuth client (OpenShift)
  - `NewServiceAccount()`: Creates SA with OAuth annotations
- **Platform Abstraction**: Separate implementations for Kubernetes and OpenShift

#### `pkg/updater`
- **Purpose**: Automated image update detection
- **Key Components**:
  - `RegistryPoller`: Polls registries on schedule
  - `GetLatestDigest()`: Fetches image digest from registry
  - `DockerConfigKeychain`: Handles registry authentication
- **Configuration**:
  - `UPDATE_POLLING_INTERVAL`: Polling frequency (default: disabled)
  - `CUSTOM_PULL_SECRET_NAME`: Pull secret for private registries

#### `pkg/webhook`
- **Purpose**: Admission control
- **Functionality**:
  - Adds `hawtio.io/last-modified-by` annotation
  - Tracks who last modified the CR
  - Helps with audit trails

## RBAC (Role-Based Access Control)

### Operator Permissions

The operator requires two levels of permissions:

#### 1. Cluster-Level Permissions (ClusterRole)

**File**: `deploy/setup/base/cluster_role.yaml`

```yaml
# Core Resources (High Privilege)
- configmaps, serviceaccounts, services: create, get, list, patch, update, watch
- events: create, patch, update
- deployments: create, get, list, patch, update, watch

# Read-Only Metadata
- nodes, pods: get
- customresourcedefinitions: get, list, watch

# Hawtio Custom Resources
- hawtios (hawt.io): all verbs
```

**Rationale**: Cluster-scoped to manage resources across all namespaces where Hawtio instances are deployed.

#### 2. Namespace-Level Permissions (Role)

**File**: `deploy/setup/base/operator_role.yaml`

```yaml
# Secrets (Isolated to operator namespace)
- secrets: get, list, watch, create, update, patch, delete
- replicasets: get, list
```

**Rationale**: Secrets management isolated to operator's own namespace for security.

### Hawtio Instance Permissions

Each Hawtio instance gets a ServiceAccount with permissions based on deployment type:

#### Cluster Deployment Type
- Can discover and manage applications across all namespaces
- Requires broader RBAC permissions
- Uses OAuth client for authentication

#### Namespace Deployment Type
- Limited to discovering applications in its own namespace
- More restrictive permissions
- Uses ServiceAccount as OAuth client

### RBAC Configuration for Hawtio

Users can provide custom RBAC rules via ConfigMap:

```yaml
spec:
  rbac:
    configMap: "hawtio-rbac"  # Name of ConfigMap with ACL.yaml
    disableRBACRegistry: false # Performance optimization flag
```

**ConfigMap Structure**:
```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: hawtio-rbac
data:
  ACL.yaml: |
    # RBAC rules in YAML format
    # See: https://github.com/hawtio/hawtio-online
```

## Security Features

### 1. TLS/SSL Certificate Management

**Serving Certificates** (Hawtio UI):
- Automatically generated self-signed certificates
- Mounted at `/etc/tls/private/serving`
- Used by both Hawtio and Gateway containers
- Custom certificates supported via `spec.route.certSecret`

**Client Certificates** (Jolokia Proxy):
- Generated for authenticating to Jolokia endpoints
- Mounted at `/etc/tls/private/proxying` (Gateway container only)
- Managed by operator with automatic rotation

**Certificate Rotation**:
- Configurable via `spec.auth.clientCertCheckSchedule` (cron format)
- Expiration period: `spec.auth.clientCertExpirationPeriod` (hours, default: 24)
- Rotation logic in `pkg/controller/hawtio/certificate.go`
- Uses "pending" and "active" status fields for zero-downtime rotation
- Automatic cleanup of old certificates

**Rotation Flow**:
1. Master certificate expires or nears expiration
2. Operator generates new certificate (pending)
3. Updates Deployment with new certificate reference
4. Kubernetes performs rolling update
5. Old certificate marked as active, pending cleared
6. Old certificate deleted after successful rollout

### 2. Authentication & Authorization

**OpenShift (OAuth/OIDC)**:
- Cluster mode: Creates OAuth client with redirect URIs
- Namespace mode: ServiceAccount acts as OAuth client
- Automatic redirect URI management on route changes

**Kubernetes**:
- Service account token-based authentication
- RBAC policies enforced by Kubernetes API server

**RBAC Enforcement**:
- Gateway container enforces RBAC rules
- ConfigMap-based ACL definitions
- Optional RBACRegistry for performance optimization

### 3. Network Security

**TLS Enforcement**:
- HTTPS by default on OpenShift
- Configurable for Kubernetes (Ingress TLS)
- Custom CA certificates supported

**Service Binding**:
- Services bound to cluster IPs (not 0.0.0.0)
- Internal communication between containers

**Route/Ingress Security**:
- Edge TLS termination
- Custom certificates via secrets
- Automatic certificate rotation support

### 4. Image Security

**Image Sources**:
- Default: `quay.io/hawtio/online` and `quay.io/hawtio/online-gateway`
- Overridable via environment variables
- Support for private registries with pull secrets

**Image Pull Policy**:
- Default: `Always`
- Configurable via `IMAGE_PULL_POLICY` environment variable
- Options: Always, IfNotPresent, Never

**Image Verification**:
- Registry polling validates image digests
- Supports authenticated registries
- Automatic rollout on verified updates

### 5. Secret Management

**Secret Types**:
- TLS serving certificates
- TLS client certificates (Jolokia proxy)
- OAuth client secrets (OpenShift)
- Registry pull secrets

**Secret Lifecycle**:
- Operator-managed secrets have owner references
- Automatic cleanup on CR deletion
- Versioned secrets for rotation (hash-based naming)

### 6. Admission Control

**Webhook Guard**:
- Tracks CR modifications via `hawtio.io/last-modified-by` annotation
- Provides audit trail for compliance
- Enables authorization validation in reconciliation loop

**Authorization Validation**:
- Reconciler validates user permissions using Kubernetes SubjectAccessReview (SAR)
- Checks if CR modifier has permission for custom route hostnames (`routes/custom-host` subresource)
- Prevents unauthorized route customization by failing reconciliation
- Legacy CRs without annotations are allowed to survive with warnings
- Implementation in `pkg/controller/hawtio/reconcile_network.go` (`validateRoutePermissions`)

## Development Workflow

### Prerequisites

- Go 1.26.7+
- Docker or Podman
- kubectl or oc CLI
- Access to Kubernetes/OpenShift cluster
- Cluster-admin privileges (for CRD installation)

### Local Development

1. **Clone Repository**:
   ```bash
   git clone https://github.com/hawtio/hawtio-operator.git
   cd hawtio-operator
   ```

2. **Install Dependencies**:
   ```bash
   go mod download
   go mod vendor
   ```

3. **Generate Code** (after modifying CRD):
   ```bash
   make generate
   ```

4. **Build Operator Binary**:
   ```bash
   make build
   ```

5. **Run Unit Tests**:
   ```bash
   make test
   ```

6. **Run Operator Locally**:
   ```bash
   # Watch all namespaces (cluster mode)
   WATCH_NAMESPACES= ./hawtio-operator

   # Watch specific namespace (testing only)
   WATCH_NAMESPACES=hawtio ./hawtio-operator

   # Override image versions
   IMAGE_VERSION=2.0.0-snapshot ./hawtio-operator
   ```

### Building Container Images

**Single Architecture**:
```bash
make image IMAGE=quay.io/myorg/hawtio-operator VERSION=dev
```

**Multi-Architecture** (requires Podman):
```bash
# Build for amd64 and arm64
make image ARCHS="amd64 arm64"

# Create manifest
make image-manifest

# Push to registry
make image-manifest-push
```

### Testing

**Unit Tests**:
```bash
make test
```

**Integration Tests** (requires cluster):
```bash
# Set CI_BUILD=false to run integration tests
CI_BUILD=false make test
```

**Manual Testing**:
```bash
# Deploy CRD
make deploy-crd

# Deploy operator
make setup CLUSTER_TYPE=kubernetes NAMESPACE=hawtio

# Create Hawtio instance
kubectl apply -f deploy/crs/hawtio_v1_hawtio_cr.yaml

# Check status
kubectl get hawtio -n hawtio

# View logs
kubectl logs -n hawtio -l name=hawtio-operator -f
```

### Code Generation

After modifying CRD types (`pkg/apis/hawtio/v*/hawtio_types.go`):

```bash
# Generate DeepCopy methods
make k8s-generate

# Generate CRD manifests
make manifests

# Generate all
make generate
```

### Debugging

**Enable Debug Logging**:
```bash
# Set environment variable in operator deployment
OPERATOR_LOG_LEVEL=debug
```

**Debug Locally**:
```bash
# Build with debug symbols
DEBUG=true make build

# Run with delve
dlv exec ./hawtio-operator
```

## Deployment

### Installation Methods

#### 1. OperatorHub (Recommended for Production)

**OpenShift**:
1. Navigate to OperatorHub in OpenShift Console
2. Search for "Hawtio Operator"
3. Click Install
4. Choose installation mode (All Namespaces recommended)
5. Approve InstallPlan

**Kubernetes** (with OLM):
```bash
# Install OLM (if not present)
operator-sdk olm install

# Install operator
kubectl create -f https://operatorhub.io/install/hawtio-operator.yaml
```

#### 2. Manual Installation (Development/Testing)

**Prerequisites**:
```bash
# Ensure you have cluster-admin privileges
kubectl auth can-i create customresourcedefinitions --all-namespaces
```

**Install CRD and Setup**:
```bash
# Install CRD, ClusterRole, ClusterRoleBinding
make setup CLUSTER_TYPE=kubernetes NAMESPACE=hawtio
```

**Deploy Operator**:
```bash
# Deploy operator in hawtio namespace
make operator CLUSTER_TYPE=kubernetes NAMESPACE=hawtio
```

**Create Hawtio Instance**:
```bash
# Deploy sample CR
make cr NAMESPACE=hawtio
```

#### 3. Kustomize-Based Installation

```bash
# OpenShift
kubectl apply -k deploy/operator/openshift

# Kubernetes
kubectl apply -k deploy/operator/kubernetes
```

### Configuration Options

**Operator Environment Variables**:

| Variable | Default | Description |
|----------|---------|-------------|
| `IMAGE_VERSION` | 2.5.0 | Hawtio Online image version |
| `IMAGE_REPOSITORY` | quay.io/hawtio/online | Hawtio Online image repository |
| `GATEWAY_IMAGE_VERSION` | 2.5.0 | Gateway image version |
| `GATEWAY_IMAGE_REPOSITORY` | quay.io/hawtio/online-gateway | Gateway image repository |
| `IMAGE_PULL_POLICY` | Always | Image pull policy |
| `OPERATOR_LOG_LEVEL` | info | Logging level (info/debug) |
| `UPDATE_POLLING_INTERVAL` | 0 (disabled) | Registry polling interval (e.g., "6h") |
| `CUSTOM_PULL_SECRET_NAME` | - | Pull secret for private registries |

**Hawtio CR Configuration**:

See `deploy/crs/hawtio_v1_hawtio_cr.yaml` for examples.

### Upgrading

**From v1.x to v2.0+**:

⚠️ **Major Change**: v2.0 changes from Namespace-scoped to Cluster-scoped.

**Option 1: Clean Reinstall (Recommended)**:
1. Uninstall v1.x operator (Hawtio instances remain)
2. Install v2.0 operator
3. Operator auto-adopts existing instances

**Option 2: In-Place Upgrade**:
1. Approve InstallPlan
2. Edit OperatorGroup to remove `targetNamespaces`
3. Delete old CSV: `kubectl delete csv hawtio-operator.v1.4.0`
4. Verify: `kubectl logs -l name=hawtio-operator | grep Watching`

See `docs/upgrading.md` for detailed upgrade instructions.

### Uninstallation

```bash
# Remove all Hawtio instances first
kubectl delete hawtios --all -n hawtio

# Uninstall operator and setup
make uninstall CLUSTER_TYPE=kubernetes NAMESPACE=hawtio
```

## Points of Complexity

### 1. Certificate Rotation with Zero Downtime

**Challenge**: Rotating client certificates without disrupting active connections.

**Solution**:
- Two-phase rotation using "pending" and "active" status fields
- Hash-based secret naming to detect changes
- Rolling deployment triggered by secret version annotation
- Old certificate cleanup after successful rollout

**Code**: `pkg/controller/hawtio/certificate.go`

**Key Considerations**:
- Expiration buffer calculation (10% of lifetime, max 1 hour)
- Requeue scheduling for next rotation check
- Handling of custom vs operator-generated certificates

### 2. Multi-Version API Support

**Challenge**: Supporting v1, v1alpha1, and v2 API versions simultaneously.

**Solution**:
- Separate type definitions in `pkg/apis/hawtio/v1`, `v1alpha1`, `v2`
- Conversion webhooks (if needed)
- Deprecation warnings in CRD annotations
- Backward compatibility in reconciliation logic

**Migration Path**:
- v1alpha1 → v1 → v2
- Automatic adoption of legacy resources
- Version field removed (now build-time constant)

### 3. Platform Detection and Abstraction

**Challenge**: Supporting both Kubernetes and OpenShift with different features.

**Solution**:
- `pkg/capabilities/capabilities.go` detects platform
- Separate resource generators for platform-specific resources
- Runtime feature detection (Routes, OAuth, ConsoleLinks)
- Conditional reconciliation based on capabilities

**Platform Differences**:
- Routes (OpenShift) vs Ingress (Kubernetes)
- OAuth clients (OpenShift) vs ServiceAccount tokens (Kubernetes)
- ConsoleLinks (OpenShift only)
- Service CA certificates (OpenShift)

### 4. Registry Polling and Update Management

**Challenge**: Detecting new image versions without constant reconciliation.

**Solution**:
- Separate goroutine for registry polling
- Event-driven reconciliation trigger
- Digest-based change detection
- Support for authenticated registries

**Complexity**:
- Keychain management for private registries
- Handling transient registry errors
- Coordinating updates across multiple Hawtio instances
- Avoiding thundering herd on updates

**Code**: `pkg/updater/poller.go`, `pkg/updater/worker.go`

### 5. OAuth Client Lifecycle Management

**Challenge**: Managing OAuth client redirect URIs across route changes.

**Solution**:
- Track route URLs in Hawtio status
- Add/remove redirect URIs on route changes
- Handle external routes via ServiceAccount annotations
- Cleanup on deletion

**Edge Cases**:
- Route hostname changes
- Multiple external routes
- Switching between cluster and namespace modes
- OAuth client already exists (adoption)

### 6. RBAC Configuration Validation

**Challenge**: Validating user-provided RBAC ConfigMaps without blocking reconciliation.

**Solution**:
- Asynchronous validation with requeue
- Clear error messages in status
- Optional RBAC (falls back to defaults)
- Performance optimization via RBACRegistry

**Validation**:
- ConfigMap existence check
- ACL.yaml key presence
- YAML syntax validation (future enhancement)

### 7. Deployment Configuration Complexity

**Challenge**: Generating complex Deployment specs with multiple containers, volumes, and environment variables.

**Solution**:
- Modular resource generation functions
- Separate container definitions
- Volume mount distribution logic
- Environment variable builders per component

**Components**:
- Hawtio container (Nginx)
- Gateway container (Express.js)
- Shared volumes (certificates, config)
- Platform-specific environment variables

## Documentation

### Official Documentation

- **README.md**: Quick start and basic usage
- **docs/upgrading.md**: Version upgrade guides
- **deploy/crs/**: Sample Custom Resource examples
- **Makefile**: Build targets and their descriptions (`make help`)

### Code Documentation

- **Inline Comments**: Extensive comments in complex functions
- **GoDoc**: Standard Go documentation format
- **Type Definitions**: Well-documented CRD types with validation tags

### External Resources

- **Operator SDK**: https://sdk.operatorframework.io/
- **Kubebuilder**: https://book.kubebuilder.io/
- **Controller Runtime**: https://pkg.go.dev/sigs.k8s.io/controller-runtime

### API Reference

**Custom Resource Definition (CRD)**:
- Group: `hawt.io`
- Version: `v1` (current), `v1alpha1` (deprecated), `v2` (future)
- Kind: `Hawtio`
- Scope: Namespaced

**Key Spec Fields**:
```yaml
spec:
  type: Cluster|Namespace          # Deployment scope
  replicas: 1                      # Number of replicas
  routeHostName: ""                # Custom route hostname
  route:
    certSecret:                    # Custom TLS certificate
      name: my-cert-secret
    caCert:                        # Custom CA certificate
      name: my-ca-secret
      key: ca.crt
  auth:
    clientCertCheckSchedule: "* */12 * * *"  # Cron schedule
    clientCertExpirationPeriod: 24           # Hours
  rbac:
    configMap: hawtio-rbac         # RBAC ConfigMap name
    disableRBACRegistry: false     # Performance flag
  nginx:
    clientBodyBufferSize: "256k"
    proxyBuffers: "16 128k"
    subrequestOutputBufferSize: "10m"
  resources:                       # Resource requests/limits
    limits:
      cpu: "1"
      memory: 200Mi
    requests:
      cpu: 200m
      memory: 32Mi
  config:                          # Hawtio UI configuration
    about:
      title: "My Hawtio"
    branding:
      appName: "My Console"
      appLogoURL: "/logo.png"
    online:
      projectSelector: "app=myapp"
```

**Status Fields**:
```yaml
status:
  phase: Initialized|Deployed|Failed
  image: quay.io/hawtio/online:2.5.0
  gatewayImage: quay.io/hawtio/online-gateway:2.5.0
  URL: https://hawtio-online.example.com
  replicas: 1
  selector: app=hawtio-online
  clientCertificate:
    active: hawtio-online-tls-proxying-abc123
    pending: ""
```

### General Debugging Steps

1. **Check Operator Logs**:
   ```bash
   kubectl logs -n hawtio -l name=hawtio-operator -f
   ```

2. **Check Hawtio CR Status**:
   ```bash
   kubectl get hawtio -n hawtio -o yaml
   ```

3. **Check Deployment Status**:
   ```bash
   kubectl get deployment -n hawtio
   kubectl describe deployment hawtio-online -n hawtio
   ```

4. **Check Pod Logs**:
   ```bash
   kubectl logs -n hawtio hawtio-online-xxx -c hawtio-online-container
   kubectl logs -n hawtio hawtio-online-xxx -c hawtio-online-gateway-container
   ```

5. **Check Events**:
   ```bash
   kubectl get events -n hawtio --sort-by='.lastTimestamp'
   ```

6. **Enable Debug Logging**:
   ```bash
   # Edit operator deployment
   kubectl set env deployment/hawtio-operator OPERATOR_LOG_LEVEL=debug -n hawtio
   ```

## Related Projects

### Hawtio

**Repository**: https://github.com/hawtio/hawtio

**Description**: The core Hawtio project - a modular web console for managing Java applications. Provides plugins for JMX, Camel, Spring Boot, and more.

**Relationship**: Hawtio is the upstream project that provides the web UI and plugin architecture. Hawtio Online is a Kubernetes-native distribution of Hawtio.

### Hawtio Online

**Repository**: https://github.com/hawtio/hawtio-online

**Description**: The operand managed by this operator. A cloud-native version of Hawtio designed for Kubernetes/OpenShift environments.

**Components**:
- **Hawtio Online**: Nginx-based container serving the Hawtio UI
- **Hawtio Online Gateway**: Node.js/Express.js backend providing Jolokia proxy and discovery

**Relationship**: This operator automates the deployment and lifecycle management of Hawtio Online instances.

**Key Features**:
- Jolokia-based JMX discovery
- OAuth/OIDC integration
- RBAC enforcement
- Multi-namespace application discovery

### Jolokia

**Website**: https://jolokia.org/

**Description**: JMX-HTTP bridge used by Hawtio to access JMX MBeans over HTTP/REST.

**Relationship**: Hawtio Online Gateway proxies requests to Jolokia agents running in target Java applications.

## Support & Community

- **Issues**: https://github.com/hawtio/hawtio-operator/issues
- **Discussions**: GitHub Discussions
- **Documentation**: https://hawt.io
- **License**: Apache-2.0

---

## Appendix: Makefile Targets

Run `make help` for a complete list of available targets. Key targets:

| Target | Description |
|--------|-------------|
| `make build` | Build and test operator binary |
| `make image` | Build container image |
| `make test` | Run unit tests |
| `make generate` | Generate code and manifests |
| `make deploy-crd` | Deploy CRD only |
| `make setup` | Install CRD and RBAC (requires cluster-admin) |
| `make operator` | Deploy operator |
| `make cr` | Deploy sample Hawtio CR |
| `make app` | Deploy operator and CR |
| `make uninstall` | Remove all resources |
| `make bundle` | Generate OLM bundle |
| `make bundle-build` | Build bundle image |
| `make bundle-index` | Build catalog index |

---

**Document Version**: 1.0  
**Last Updated**: 2026-12-11  
**Operator Version**: 2.1.0  
**Hawtio Online Version**: 2.5.0
