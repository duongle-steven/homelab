package cli

import (
	"context"
	"io"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestOpenBaoInstalled(t *testing.T) {
	if got, err := openBaoInstalled(context.Background(), fake.NewClientset(), io.Discard); got || err != nil {
		t.Errorf("an empty cluster: %v, %v", got, err)
	}
	kube := fake.NewClientset(&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "openbao", Namespace: "openbao"}})
	if got, err := openBaoInstalled(context.Background(), kube, io.Discard); !got || err != nil {
		t.Errorf("a cluster with OpenBao: %v, %v", got, err)
	}
}
