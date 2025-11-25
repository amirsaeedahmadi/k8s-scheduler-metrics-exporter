package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// * Prometheus metrics *

// Node readiness
var (
	nodeReadyGauge = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "kube_node_ready_total",
			Help: "Number of Kubernetes nodes by Ready condition (Ready/NotReady).",
		},
		[]string{"condition"},
	)

	// Scheduling latency: creation -> PodScheduled=True
	podSchedulingLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "scheduler_pod_scheduling_latency_seconds",
			Help:    "Time from pod creation to being scheduled, by scheduler and namespace.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"scheduler", "namespace"},
	)

	// Pending/running pods per scheduler
	pendingPods = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "scheduler_pending_pods",
			Help: "Number of pending pods by scheduler.",
		},
		[]string{"scheduler"},
	)

	runningPods = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "scheduler_running_pods",
			Help: "Number of running pods by scheduler.",
		},
		[]string{"scheduler"},
	)

	kubeTimeout = 5 * time.Second
)

func init() {
	prometheus.MustRegister(nodeReadyGauge)
	prometheus.MustRegister(podSchedulingLatency)
	prometheus.MustRegister(pendingPods)
	prometheus.MustRegister(runningPods)
}

// * Kubernetes client helpers *

// Build Kubernetes client from kubeconfig or in-cluster
func buildKubeClient() (*kubernetes.Clientset, error) {
	// Try in-cluster config first
	config, err := rest.InClusterConfig()
	if err != nil {
		// Fallback to local kubeconfig
		kubeconfig := os.Getenv("KUBECONFIG")
		if kubeconfig == "" {
			kubeconfig = clientcmd.RecommendedHomeFile // usually ~/.kube/config
		}
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		if err != nil {
			return nil, fmt.Errorf("failed to build kubeconfig: %w", err)
		}
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %w", err)
	}
	return clientset, nil
}

// * Scrapers *

// Scrape node conditions and update nodeReadyGauge
func scrapeNodes(ctx context.Context, clientset *kubernetes.Clientset) error {
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list nodes: %w", err)
	}

	readyCount := 0.0
	notReadyCount := 0.0

	for _, n := range nodes.Items {
		cond := nodeReadyCondition(n.Status.Conditions)
		if cond == corev1.ConditionTrue {
			readyCount++
		} else {
			notReadyCount++
		}
	}

	nodeReadyGauge.WithLabelValues("Ready").Set(readyCount)
	nodeReadyGauge.WithLabelValues("NotReady").Set(notReadyCount)

	return nil
}

// Scrape pods and update scheduler-related metrics
func scrapePods(ctx context.Context, clientset *kubernetes.Clientset) error {
	// Reset gauges before recomputing
	pendingPods.Reset()
	runningPods.Reset()

	pods, err := clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list pods: %w", err)
	}

	now := time.Now()

	for _, p := range pods.Items {
		scheduler := p.Spec.SchedulerName
		if scheduler == "" {
			scheduler = "default-scheduler"
		}

		// Pending / Running counts per scheduler
		switch p.Status.Phase {
		case corev1.PodPending:
			pendingPods.WithLabelValues(scheduler).Inc()
		case corev1.PodRunning:
			runningPods.WithLabelValues(scheduler).Inc()
		}

		// Scheduling latency (creation -> PodScheduled == True)
		var scheduledTime *time.Time
		for _, cond := range p.Status.Conditions {
			if cond.Type == corev1.PodScheduled && cond.Status == corev1.ConditionTrue {
				t := cond.LastTransitionTime.Time
				scheduledTime = &t
				break
			}
		}

		if scheduledTime != nil {
			latency := scheduledTime.Sub(p.CreationTimestamp.Time).Seconds()
			// In case of clock skew or weird timestamps, guard against negative values
			if latency < 0 {
				latency = now.Sub(p.CreationTimestamp.Time).Seconds()
			}
			if latency >= 0 {
				podSchedulingLatency.
					WithLabelValues(scheduler, p.Namespace).
					Observe(latency)
			}
		}
	}

	return nil
}

// Helper to find Ready condition
func nodeReadyCondition(conds []corev1.NodeCondition) corev1.ConditionStatus {
	for _, c := range conds {
		if c.Type == corev1.NodeReady {
			return c.Status
		}
	}
	return corev1.ConditionUnknown
}

// * main *

func main() {
	var listenAddr string
	flag.StringVar(&listenAddr, "listen-address", ":9101", "Address to listen on for HTTP requests.")
	flag.Parse()

	clientset, err := buildKubeClient()
	if err != nil {
		log.Fatalf("Error building Kubernetes client: %v", err)
	}

	// On each /metrics scrape, refresh node + pod metrics
	http.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), kubeTimeout)
		defer cancel()

		if err := scrapeNodes(ctx, clientset); err != nil {
			log.Printf("Error scraping nodes: %v", err)
		}
		if err := scrapePods(ctx, clientset); err != nil {
			log.Printf("Error scraping pods: %v", err)
		}

		promhttp.Handler().ServeHTTP(w, r)
	})

	log.Printf("Starting kube-node-health-exporter on %s ...", listenAddr)
	if err := http.ListenAndServe(listenAddr, nil); err != nil {
		log.Fatalf("Error starting HTTP server: %v", err)
	}
}

