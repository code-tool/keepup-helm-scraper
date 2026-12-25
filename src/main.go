package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"keepup-helm-scraper/src/config"
	"keepup-helm-scraper/src/rules"
	"log"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type HelmChartInfo struct {
	ChartName string `json:"chart_name"`
	Version   string `json:"version"`
	Namespace string `json:"namespace"`
}

type ClusterInfo struct {
	ClusterName string          `json:"cluster_name"`
	KubeVersion string          `json:"kube_version"`
	Team        string          `json:"team"`
	Environment string          `json:"environment"`
	HelmCharts  []HelmChartInfo `json:"helm_charts"`
}

var versionRe = regexp.MustCompile(`(\d+)\.(\d+)((?:\.\d+){0,2})`)

func main() {
	ctx := context.Background()

	kubeconfig, err := rest.InClusterConfig()
	if err != nil {
		log.Fatalf("failed to get cluster config: %v", err)
	}

	clientset, err := kubernetes.NewForConfig(kubeconfig)
	if err != nil {
		log.Fatalf("failed to create clientset: %v", err)
	}

	rules, err := rules.LoadRules(config.GetEnvConfig().RULES_FILE)
	if err != nil {
		log.Fatalf("Can't configure RULES_FILE: %v", err)
	}

	imagesByNs, err := сollectNamespaceImages(ctx, clientset)
	if err != nil {
		log.Fatal(err)
	}

	imagesInstalled := detectApplications(imagesByNs, rules)

	clusterName := getClusterName()
	kubeVersion := getKubernetesVersion(clientset)
	team := getTeam()
	environment := getEnvironment()
	output := ClusterInfo{
		ClusterName: clusterName,
		KubeVersion: kubeVersion,
		Team:        team,
		Environment: environment,
		HelmCharts:  imagesInstalled,
	}
	jsonData, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		log.Fatalf("Failed to convert to JSON: %v", err)
	}

	log.Printf("Sending versions: %s", imagesInstalled)
	if err := sendDataToAPI(config.GetEnvConfig().API_URL, config.GetEnvConfig().API_TOKEN, jsonData); err != nil {
		log.Fatal(err)
	}
}

func detectApplications(imagesByNs map[string][]string, rules []rules.Rule) []HelmChartInfo {
	found := make(map[HelmChartInfo]struct{})
	for ns, images := range imagesByNs {
		log.Println("Processing namespace:", ns)
		for _, img := range images {
			for _, rule := range rules {
				if !rule.DetectionRegex.MatchString(img) {
					continue
				}
				log.Printf("Matched %s -> %s\n", img, rule.ApplicationName)
				v, ok := normalizeSemVer(rule.VersionRegex.FindString(img))
				if !ok {
					log.Printf("%-90s -> no version\n", img)
					continue
				}
				log.Printf("Normalized %-90s -> %s\n", img, v)
				found[HelmChartInfo{ChartName: rule.ApplicationName, Version: v, Namespace: ns}] = struct{}{}
			}
		}
	}

	return slices.SortedFunc(maps.Keys(found), func(a, b HelmChartInfo) int {
		return cmp.Or(
			strings.Compare(a.Namespace, b.Namespace),
			strings.Compare(a.ChartName, b.ChartName),
			strings.Compare(a.Version, b.Version),
		)
	})
}

func сollectNamespaceImages(
	ctx context.Context,
	client kubernetes.Interface,
) (map[string][]string, error) {

	// accumulate to internal set
	acc := make(map[string]map[string]int)

	namespaces, err := client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	for _, ns := range namespaces.Items {
		nsName := ns.Name

		if _, ok := acc[nsName]; !ok {
			acc[nsName] = make(map[string]int)
		}

		if err := collectFromDeployments(ctx, client, nsName, acc); err != nil {
			return nil, err
		}
		if err := collectFromStatefulSets(ctx, client, nsName, acc); err != nil {
			return nil, err
		}
		if err := collectFromDaemonSets(ctx, client, nsName, acc); err != nil {
			return nil, err
		}
		if err := collectFromOperatorPods(ctx, client, nsName, acc); err != nil {
			return nil, err
		}
	}

	// normalize map[string]map[string]struct{} -> map[string][]string
	result := make(map[string][]string)
	for ns, images := range acc {
		for img := range images {
			result[ns] = append(result[ns], img)
		}
	}

	return result, nil
}

func collectImages(
	spec corev1.PodSpec,
	ns string,
	acc map[string]map[string]int,
) {
	for _, c := range spec.Containers {
		acc[ns][c.Image] = 1
	}
	for _, c := range spec.InitContainers {
		acc[ns][c.Image] = 1
	}
}

func collectFromDeployments(
	ctx context.Context,
	client kubernetes.Interface,
	ns string,
	acc map[string]map[string]int,
) error {
	deploys, err := client.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	for _, d := range deploys.Items {
		collectImages(d.Spec.Template.Spec, ns, acc)
	}
	return nil
}

func collectFromStatefulSets(
	ctx context.Context,
	client kubernetes.Interface,
	ns string,
	acc map[string]map[string]int,
) error {
	sets, err := client.AppsV1().StatefulSets(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	for _, s := range sets.Items {
		collectImages(s.Spec.Template.Spec, ns, acc)
	}
	return nil
}

func collectFromDaemonSets(
	ctx context.Context,
	client kubernetes.Interface,
	ns string,
	acc map[string]map[string]int,
) error {
	sets, err := client.AppsV1().DaemonSets(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	for _, d := range sets.Items {
		collectImages(d.Spec.Template.Spec, ns, acc)
	}
	return nil
}

func collectFromOperatorPods(
	ctx context.Context,
	client kubernetes.Interface,
	ns string,
	acc map[string]map[string]int,
) error {
	pods, err := client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	for _, p := range pods.Items {
		if isOperatorPod(p) {
			// init containers may run the operator's own image
			collectImages(corev1.PodSpec{Containers: p.Spec.Containers}, ns, acc)
		}
	}
	return nil
}

// isOperatorPod skips CI and workflow pods: they have no controller or don't restart.
func isOperatorPod(pod corev1.Pod) bool {
	owner := metav1.GetControllerOf(&pod)
	if owner == nil || pod.Spec.RestartPolicy != corev1.RestartPolicyAlways {
		return false
	}
	switch owner.Kind {
	case "ReplicaSet", "StatefulSet", "DaemonSet", "Job":
		return false
	}
	return true
}

func normalizeSemVer(imageVer string) (string, bool) {
	m := versionRe.FindStringSubmatch(imageVer)
	if m == nil {
		return "", false
	}

	major := m[1]
	minor := m[2]
	patch := m[3]

	// set .0 as default patch version acc. to SemVer
	if patch == "" {
		patch = ".0"
	}

	return fmt.Sprintf("%s.%s%s", major, minor, patch), true
}

func sendDataToAPI(apiURL, apiToken string, jsonData []byte) error {
	if apiURL == "" || apiToken == "" {
		log.Println("API_URL or API_TOKEN not set, skipping API request")
		return nil
	}

	req, err := http.NewRequest("PUT", apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-token", apiToken)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send data to API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("API request failed with status: %d", resp.StatusCode)
	}
	log.Println("Successfully sent data to API")
	return nil
}

func getClusterName() string {
	if envClusterName := os.Getenv("CLUSTER_NAME"); envClusterName != "" {
		log.Printf("Using cluster name from environment: %s", envClusterName)
		return envClusterName
	}

	log.Println("Cluster name not found, using default 'minikube'")
	return "minikube"
}

func getTeam() string {
	if envTeam := os.Getenv("TEAM"); envTeam != "" {
		log.Printf("Using team from environment: %s", envTeam)
		return envTeam
	}

	log.Println("Team not found, using empty value")
	return ""
}

// getEnvironment returns the normalized ENVIRONMENT value. keepup accepts only
// "prod" and "non-prod" (rejecting anything else with 400), so validate here
// to fail fast instead of on every CronJob run.
func getEnvironment() string {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("ENVIRONMENT")))
	switch env {
	case "":
		log.Println("Environment not found, using default 'prod'")
		return "prod"
	case "prod", "non-prod":
		log.Printf("Using environment from environment: %s", env)
		return env
	default:
		log.Fatalf("Invalid ENVIRONMENT %q: must be 'prod' or 'non-prod'", env)
		return ""
	}
}

func getKubernetesVersion(clientset *kubernetes.Clientset) string {
	versionInfo, err := clientset.Discovery().ServerVersion()
	if err != nil {
		log.Println("Failed to fetch Kubernetes version, using 'unknown-version'")
		return "unknown-version"
	}
	return versionInfo.GitVersion
}
