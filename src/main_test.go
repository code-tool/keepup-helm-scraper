package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"keepup-helm-scraper/src/rules"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func loadRules(t *testing.T) []rules.Rule {
	t.Helper()
	loaded, err := rules.LoadRules("../charts/keepup-helm-scraper/files/rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func TestRules(t *testing.T) {
	const digest = "@sha256:f95a79b85fb93ac3de752c71a5c27d5ceae10a18b61904dec224c1c6a4581e47"
	cases := []struct{ image, name, version string }{
		{"rabbitmq:4.0.6-management", "rabbitmq", "4.0.6"},
		{"registry.example.com:5000/library/rabbitmq:3.13", "rabbitmq", "3.13.0"},
		{"redis:7.4", "redis", "7.4.0"},
		{"docker.io/library/redis:7.4.7-alpine" + digest, "redis", "7.4.7"},
		{"docker.io/bitnamilegacy/memcached:1.6.29-debian-12-r0", "memcached", "1.6.29"},
		{"memcached:1.6.18", "memcached", "1.6.18"},
		{"victoriametrics/victoria-metrics:v1.132.0", "victoriametrics", "1.132.0"},
		{"registry.example.com/victoriametrics/vmstorage:v1.122.0-cluster", "victoriametrics", "1.122.0"},
		{"docker.io/envoyproxy/envoy:distroless-v1.32.0", "envoy", "1.32.0"},
		{"registry.k8s.io/ingress-nginx/controller:v1.14.1" + digest, "ingress-nginx", "1.14.1"},
		{"registry.example.com/nginx-opentracing:0.40.0", "nginx-opentracing", "0.40.0"},
		{"docker.io/proxysql/proxysql:2.7.1", "proxysql", "2.7.1"},
		{"nginx:1.25", "nginx", "1.25.0"},
		{"docker.io/library/nginx:1.27.3-alpine", "nginx", "1.27.3"},
		{"ghcr.io/juanfont/headscale:v0.26.1", "headscale", "0.26.1"},
		{"docker.io/headscale/headscale:0.26.1", "headscale", "0.26.1"},
		{"docker.elastic.co/elasticsearch/elasticsearch:9.2.0", "elasticsearch", "9.2.0"},
		{"docker.elastic.co/kibana/kibana:9.2.0", "kibana", "9.2.0"},
		{"ghcr.io/code-tool/matrix-stack/synapse:v1.120.0", "synapse", "1.120.0"},
		{"ghcr.io/goauthentik/server:2026.2.2", "authentik", "2026.2.2"},
		{"quay.io/argoproj/argocd:v3.2.1", "argo-cd", "3.2.1"},
		{"grafana/grafana:12.3.0", "grafana", "12.3.0"},
		{"docker.io/grafana/grafana:12.3.0", "grafana", "12.3.0"},
		{"ghcr.io/controlplaneio-fluxcd/flux-operator:v0.33.0", "flux-operator", "0.33.0"},
		{"vaultwarden/server:1.34.3-alpine", "vaultwarden", "1.34.3"},
		{"quay.io/openbao/openbao:2.4.1", "openbao", "2.4.1"},
		{"quay.io/metallb/controller:v0.15.3", "metallb", "0.15.3"},
		{"registry.gitlab.com/gitlab-org/gitlab-runner:alpine-v18.1.3", "gitlab-runner", "18.1.3"},
		{"clickhouse/clickhouse-server:25.3.2.39-alpine", "clickhouse", "25.3.2.39"},
		{"clickhouse/clickhouse-server:26.8", "clickhouse", "26.8.0"},
		{"altinity/clickhouse-server:25.3.14.10004.altinitystable", "clickhouse", "25.3.14.10004"},
		{"docker.io/bitnamilegacy/clickhouse:25.7.5-debian-12-r0", "clickhouse", "25.7.5"},
		{"zookeeper:3.9.7-jre-17", "zookeeper", "3.9.7"},
		{"docker.io/bitnamilegacy/zookeeper:3.9.3-debian-12-r22", "zookeeper", "3.9.3"},
		{"apache/kafka:4.4.0", "apache-kafka", "4.4.0"},
		{"docker.io/bitnamilegacy/kafka:4.0.0-debian-12-r10", "apache-kafka", "4.0.0"},
		{"quay.io/strimzi/kafka:0.45.0-kafka-3.9.0", "apache-kafka", "3.9.0"},
		{"quay.io/keycloak/keycloak:26.8.4-2", "keycloak", "26.8.4"},
		{"cr.fluentbit.io/fluent/fluent-bit:5.2.2", "fluent-bit", "5.2.2"},
		{"ghcr.io/kedacore/keda:2.16.0", "keda", "2.16.0"},
		{"docker.elastic.co/eck/eck-operator:3.3.0", "eck-operator", "3.3.0"},
		{"ghcr.io/cloudnative-pg/cloudnative-pg:1.29.0", "cloudnative-pg", "1.29.0"},
		{"ghcr.io/cloudnative-pg/postgresql:16.4-1-bullseye", "postgresql", "16.4.0"},
		{"quay.io/frrouting/frr:10.4.1", "frr", "10.4.1"},

		{image: "victoriametrics/vmselect:v1.122.0-cluster"},
		{image: "victoriametrics/vmagent:v1.122.0"},
		{image: "victoriametrics/operator:v0.61.2"},
		{image: "clickhouse/clickhouse-keeper:25.3.2.39"},
		{image: "altinity/clickhouse-operator:0.25.0"},
		{image: "pravega/zookeeper:0.2.15"},
		{image: "confluentinc/cp-kafka:7.6.0"},
		{image: "confluentinc/cp-zookeeper:7.6.0"},
		{image: "quay.io/strimzi/operator:0.45.0"},
		{image: "quay.io/keycloak/keycloak-operator:26.8.4"},
		{image: "public.ecr.aws/aws-observability/aws-for-fluent-bit:2.32.0"},
		{image: "ghcr.io/kedacore/keda-metrics-apiserver:2.16.0"},
		{image: "registry.example.com/my-nginx:1.2.3"},
		{image: "registry.example.com/my-redis:1.2.3"},
		{image: "ghcr.io/gurucomputing/headscale-ui:2025.08.23"},
		{image: "redis:latest"},
		{image: "redis" + digest},
	}

	loaded := loadRules(t)
	covered := make(map[string]bool)
	for _, tc := range cases {
		var want []HelmChartInfo
		if tc.name != "" {
			covered[tc.name] = true
			want = []HelmChartInfo{{ChartName: tc.name, Version: tc.version, Namespace: "ns"}}
		}
		if got := detectApplications(map[string][]string{"ns": {tc.image}}, loaded); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", tc.image, got, want)
		}
	}
	for _, rule := range loaded {
		if !covered[rule.ApplicationName] {
			t.Errorf("no example image for rule %q", rule.ApplicationName)
		}
	}
}

func TestDetectApplicationsKeepsAllVersions(t *testing.T) {
	got := detectApplications(map[string][]string{
		"b": {"redis:7.4.7", "redis:6.2.1", "library/redis:7.4.7"},
		"a": {"redis:7.4.7", "nginx:1.27.3"},
	}, loadRules(t))
	want := []HelmChartInfo{
		{"nginx", "1.27.3", "a"},
		{"redis", "7.4.7", "a"},
		{"redis", "6.2.1", "b"},
		{"redis", "7.4.7", "b"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCollectNamespaceImages(t *testing.T) {
	meta := metav1.ObjectMeta{Name: "x", Namespace: "ns"}
	spec := func(images ...string) corev1.PodSpec {
		s := corev1.PodSpec{RestartPolicy: corev1.RestartPolicyAlways}
		for _, image := range images {
			s.Containers = append(s.Containers, corev1.Container{Image: image})
		}
		return s
	}
	template := func(image string) corev1.PodTemplateSpec { return corev1.PodTemplateSpec{Spec: spec(image)} }
	pod := func(name, ownerKind string, restart corev1.RestartPolicy) *corev1.Pod {
		p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns"}, Spec: spec(name)}
		p.Spec.RestartPolicy = restart
		if ownerKind != "" {
			controller := true
			p.OwnerReferences = []metav1.OwnerReference{{Kind: ownerKind, Name: "owner", Controller: &controller}}
		}
		return p
	}

	deployment := &appsv1.Deployment{ObjectMeta: meta, Spec: appsv1.DeploymentSpec{Template: template("deployment")}}
	deployment.Spec.Template.Spec.InitContainers = []corev1.Container{{Image: "init"}}
	operatorPod := pod("operator-pod", "Cluster", corev1.RestartPolicyAlways)
	operatorPod.Spec.InitContainers = []corev1.Container{{Image: "operator-init"}}
	client := fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns"}},
		deployment,
		&appsv1.StatefulSet{ObjectMeta: meta, Spec: appsv1.StatefulSetSpec{Template: template("statefulset")}},
		&appsv1.DaemonSet{ObjectMeta: meta, Spec: appsv1.DaemonSetSpec{Template: template("daemonset")}},
		operatorPod,
		pod("replicaset-pod", "ReplicaSet", corev1.RestartPolicyAlways),
		pod("job-pod", "Job", corev1.RestartPolicyNever),
		pod("workflow-pod", "Workflow", corev1.RestartPolicyNever),
		pod("ci-pod", "", corev1.RestartPolicyAlways),
	)

	got, err := сollectNamespaceImages(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got["ns"])
	want := []string{"daemonset", "deployment", "init", "operator-pod", "statefulset"}
	if len(got) != 1 || !slices.Equal(got["ns"], want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSendDataToAPI(t *testing.T) {
	status := http.StatusCreated
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPut || r.Header.Get("x-api-token") != "token" || string(body) != "{}" {
			t.Errorf("unexpected request: %s %v %s", r.Method, r.Header, body)
		}
		w.WriteHeader(status)
	}))
	defer server.Close()

	if err := sendDataToAPI(server.URL, "token", []byte("{}")); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	status = http.StatusForbidden
	if err := sendDataToAPI(server.URL, "token", []byte("{}")); err == nil {
		t.Error("expected an error for 403")
	}
	server.Close()
	if err := sendDataToAPI(server.URL, "token", []byte("{}")); err == nil {
		t.Error("expected an error for an unreachable server")
	}
	if err := sendDataToAPI("", "", nil); err != nil {
		t.Errorf("unexpected error without API_URL: %v", err)
	}
}
