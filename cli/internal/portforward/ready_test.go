package portforward

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestReadyPodsFirst(t *testing.T) {
	pod := func(status corev1.ConditionStatus) corev1.Pod {
		return corev1.Pod{Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: status}}}}
	}
	leaving := pod(corev1.ConditionTrue)
	leaving.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	for name, c := range map[string]struct {
		pod  corev1.Pod
		want int
	}{"ready": {pod(corev1.ConditionTrue), 0}, "on a dead node": {pod(corev1.ConditionFalse), 1}, "no condition": {corev1.Pod{}, 1}, "terminating": {leaving, 1}} {
		if got := unready(c.pod); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}
