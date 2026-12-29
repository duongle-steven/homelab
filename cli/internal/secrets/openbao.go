// Package secrets reads and writes OpenBao's KV store: from the workstation as its admin through a port-forward to its
// pod, from the scheduled rotation's pod through the mesh.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"time"

	"github.com/duongle-steven/homelab/cli/internal/portforward"
	bao "github.com/openbao/openbao/api/v2"
	authv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// Store is a logged-in OpenBao client for KV v2 mount secret/.
type Store struct {
	client *bao.Client
	kv     *bao.KVv2
	// stop ends the port-forward Open reaches OpenBao through (nil in the rotation's pod)
	stop func()
}

// Open logs in to OpenBao as service account openbao/openbao-admin with the role admin (OpenBao has no root
// token), reaching its pod through a port-forward. Not the API server's service proxy: its plain connection from
// another node than OpenBao's is refused by the mesh's strict mTLS, so on several nodes it answered only through
// the API server on OpenBao's own node (production's first deploy, 2026-12-10).
func Open(ctx context.Context, config *rest.Config) (*Store, error) {
	kube, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	address, stop, err := portforward.To(ctx, config, kube, "openbao", "openbao", 8200)
	if err != nil {
		return nil, fmt.Errorf("reach OpenBao: %w", err)
	}
	store, err := open(ctx, kube, address, &http.Client{Timeout: 30 * time.Second})
	if err != nil {
		stop()
		return nil, err
	}
	store.stop = stop
	return store, nil
}

func open(ctx context.Context, kube kubernetes.Interface, address string, httpClient *http.Client) (*Store, error) {
	expiry := int64(600)
	request, err := kube.CoreV1().ServiceAccounts("openbao").CreateToken(ctx, "openbao-admin", &authv1.TokenRequest{
		Spec: authv1.TokenRequestSpec{Audiences: []string{"openbao"}, ExpirationSeconds: &expiry},
	}, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("token for openbao/openbao-admin: %w", err)
	}
	return openAs(ctx, address, httpClient, "admin", request.Status.Token)
}

// InCluster is OpenBao's address from a pod in the mesh: OpenBao's AuthorizationPolicy names the callers it admits
const InCluster = "http://openbao.openbao:8200"

// OpenAs logs in to OpenBao at address with role and a service account token for audience openbao (the scheduled
// rotation's own, projected into its pod).
func OpenAs(ctx context.Context, address, role, jwt string) (*Store, error) {
	return openAs(ctx, address, &http.Client{Timeout: 30 * time.Second}, role, jwt)
}

func openAs(ctx context.Context, address string, httpClient *http.Client, role, jwt string) (*Store, error) {
	config := bao.DefaultConfig()
	config.Address = address
	config.HttpClient = httpClient
	client, err := bao.NewClient(config)
	if err != nil {
		return nil, fmt.Errorf("OpenBao client: %w", err)
	}
	// Never a token from the environment (BAO_TOKEN): only the admin login below
	client.ClearToken()
	login, err := client.Logical().WriteWithContext(ctx, "auth/kubernetes/login", map[string]any{"role": role, "jwt": jwt})
	if err != nil {
		return nil, fmt.Errorf("log in to OpenBao with the role %s failed: %w", role, err)
	}
	if login == nil || login.Auth == nil || login.Auth.ClientToken == "" {
		return nil, fmt.Errorf("OpenBao returned no token for the role %s", role)
	}
	client.SetToken(login.Auth.ClientToken)
	return &Store{client: client, kv: client.KVv2("secret")}, nil
}

// Read returns the record at secret/<path>, or nil when there is none.
func (s *Store) Read(ctx context.Context, path string) (map[string]string, error) {
	record, err := s.kv.Get(ctx, path)
	if errors.Is(err, bao.ErrSecretNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read OpenBao secret/%s failed", path)
	}
	data := make(map[string]string, len(record.Data))
	for key, value := range record.Data {
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("OpenBao secret/%s has a non-string field %s", path, key)
		}
		data[key] = text
	}
	return data, nil
}

// Write stores data at secret/<path> unless it is already there.
func (s *Store) Write(ctx context.Context, path string, data map[string]string) error {
	existing, err := s.Read(ctx, path)
	if err != nil {
		return err
	}
	if reflect.DeepEqual(existing, data) {
		return nil
	}
	fields := make(map[string]any, len(data))
	for key, value := range data {
		fields[key] = value
	}
	if _, err := s.kv.Put(ctx, path, fields); err != nil {
		return fmt.Errorf("write OpenBao secret/%s failed", path)
	}
	return nil
}

// Metadata returns the custom metadata of secret/<path>, or nil when the path has no metadata.
func (s *Store) Metadata(ctx context.Context, path string) (map[string]string, error) {
	meta, err := s.kv.GetMetadata(ctx, path)
	if errors.Is(err, bao.ErrSecretNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the metadata of OpenBao secret/%s failed", path)
	}
	custom := make(map[string]string, len(meta.CustomMetadata))
	for key, value := range meta.CustomMetadata {
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("OpenBao secret/%s has a non-string custom metadata key %s", path, key)
		}
		custom[key] = text
	}
	return custom, nil
}

// Created is when secret/<path> was created (its metadata's created_time), or zero when it does not exist.
func (s *Store) Created(ctx context.Context, path string) (time.Time, error) {
	meta, err := s.kv.GetMetadata(ctx, path)
	if errors.Is(err, bao.ErrSecretNotFound) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("read the metadata of OpenBao secret/%s failed", path)
	}
	return meta.CreatedTime, nil
}

// SetMetadata merges set into the custom metadata of secret/<path>; an empty value removes its key. The other keys
// (ESO's managed-by) and the path's settings stay. It reads and writes the whole metadata, so it needs only the
// read and update capabilities, not patch.
func (s *Store) SetMetadata(ctx context.Context, path string, set map[string]string) error {
	input := bao.KVMetadataPutInput{CustomMetadata: map[string]any{}}
	meta, err := s.kv.GetMetadata(ctx, path)
	switch {
	case errors.Is(err, bao.ErrSecretNotFound):
	case err != nil:
		return fmt.Errorf("read the metadata of OpenBao secret/%s failed", path)
	default:
		input = bao.KVMetadataPutInput{
			CASRequired:        meta.CASRequired,
			CustomMetadata:     meta.CustomMetadata,
			DeleteVersionAfter: meta.DeleteVersionAfter,
			MaxVersions:        meta.MaxVersions,
		}
		if input.CustomMetadata == nil {
			input.CustomMetadata = map[string]any{}
		}
	}
	for key, value := range set {
		if value == "" {
			delete(input.CustomMetadata, key)
		} else {
			input.CustomMetadata[key] = value
		}
	}
	if err := s.kv.PutMetadata(ctx, path, input); err != nil {
		return fmt.Errorf("write the metadata of OpenBao secret/%s failed", path)
	}
	return nil
}

// Policies are the names of OpenBao's ACL policies, its own (default, root) included.
func (s *Store) Policies(ctx context.Context) ([]string, error) {
	names, err := s.client.Sys().ListPoliciesWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list OpenBao's policies: %w", err)
	}
	return names, nil
}

// Policy is the text of an ACL policy, "" when there is none.
func (s *Store) Policy(ctx context.Context, name string) (string, error) {
	text, err := s.client.Sys().GetPolicyWithContext(ctx, name)
	if err != nil {
		return "", fmt.Errorf("read OpenBao's policy %s: %w", name, err)
	}
	return text, nil
}

// SetPolicy writes an ACL policy.
func (s *Store) SetPolicy(ctx context.Context, name, text string) error {
	if err := s.client.Sys().PutPolicyWithContext(ctx, name, text); err != nil {
		return fmt.Errorf("write OpenBao's policy %s: %w", name, err)
	}
	return nil
}

// Roles are the names of the Kubernetes login's roles.
func (s *Store) Roles(ctx context.Context) ([]string, error) {
	list, err := s.client.Logical().ListWithContext(ctx, "auth/kubernetes/role")
	if err != nil {
		return nil, fmt.Errorf("list OpenBao's roles: %w", err)
	}
	if list == nil {
		return nil, nil
	}
	keys, _ := list.Data["keys"].([]any)
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		names = append(names, fmt.Sprint(key))
	}
	return names, nil
}

// Role is a role of the Kubernetes login as OpenBao answers it, nil when there is none.
func (s *Store) Role(ctx context.Context, name string) (map[string]any, error) {
	role, err := s.client.Logical().ReadWithContext(ctx, "auth/kubernetes/role/"+name)
	if err != nil {
		return nil, fmt.Errorf("read OpenBao's role %s: %w", name, err)
	}
	if role == nil {
		return nil, nil
	}
	return role.Data, nil
}

// SetRole writes a role of the Kubernetes login; fields data does not name keep their value.
func (s *Store) SetRole(ctx context.Context, name string, data map[string]any) error {
	if _, err := s.client.Logical().WriteWithContext(ctx, "auth/kubernetes/role/"+name, data); err != nil {
		return fmt.Errorf("write OpenBao's role %s: %w", name, err)
	}
	return nil
}

// KubernetesAccessor is the accessor of the Kubernetes login, which policy apps names.
func (s *Store) KubernetesAccessor(ctx context.Context) (string, error) {
	mount, err := s.client.Logical().ReadWithContext(ctx, "sys/auth/kubernetes")
	if err != nil {
		return "", fmt.Errorf("read OpenBao's Kubernetes login: %w", err)
	}
	if mount != nil {
		if accessor, _ := mount.Data["accessor"].(string); accessor != "" {
			return accessor, nil
		}
	}
	return "", errors.New("OpenBao's Kubernetes login has no accessor")
}

// Close revokes the token and ends the port-forward.
func (s *Store) Close(ctx context.Context) error {
	if s.stop != nil {
		defer s.stop()
	}
	if err := s.client.Auth().Token().RevokeSelfWithContext(ctx, ""); err != nil {
		return fmt.Errorf("revoke the OpenBao admin token failed")
	}
	return nil
}
