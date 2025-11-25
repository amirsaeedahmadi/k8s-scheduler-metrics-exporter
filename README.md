# kube-node-health-exporter

A Prometheus exporter written in Go for collecting **Kubernetes node health** and **scheduler-focused metrics**.

It was originally built to compare different schedulers (default kube-scheduler, **Volcano**, and later **KAI**) on a GPU-backed cluster, but it works on any Kubernetes cluster.

---

## Features

- Connects to the Kubernetes API (either **in-cluster** or via local `kubeconfig`).
- Exposes Prometheus-compatible metrics on `/metrics`.
- Tracks:
  - Node readiness (Ready / NotReady)
  - Number of **running** and **pending** pods per scheduler
  - **Scheduling latency** (time from pod creation to `PodScheduled=True`) per scheduler and namespace

This makes it easy to compare behaviour between multiple schedulers such as:

- `default-scheduler`
- `volcano` (Volcano scheduler)
- `kai-scheduler` (KAI), once installed and used

---

## Exposed Metrics

### Node metrics

```text
kube_node_ready_total{condition="Ready"} 4
kube_node_ready_total{condition="NotReady"} 0
```

- `condition` – either `Ready` or `NotReady`

### Scheduler pod counts

```text
scheduler_running_pods{scheduler="default-scheduler"} 46
scheduler_running_pods{scheduler="volcano"} 1
```

- `scheduler` – the value of `spec.schedulerName` on the Pod  
  - empty / unset → treated as `"default-scheduler"`

If there are Pending pods, you’ll also see:

```text
scheduler_pending_pods{scheduler="volcano"} 3
```

### Scheduling latency

```text
# HELP scheduler_pod_scheduling_latency_seconds Time from pod creation to being scheduled, by scheduler and namespace.
# TYPE scheduler_pod_scheduling_latency_seconds histogram
scheduler_pod_scheduling_latency_seconds_bucket{namespace="gpu-operator",scheduler="default-scheduler",le="0.005"} 51
...
scheduler_pod_scheduling_latency_seconds_sum{namespace="gpu-operator",scheduler="default-scheduler"} 1.234
scheduler_pod_scheduling_latency_seconds_count{namespace="gpu-operator",scheduler="default-scheduler"} 51
```

- **latency definition**:  
  `LastTransitionTime(PodScheduled=True) - metadata.creationTimestamp`
- Labels:
  - `scheduler` – pod’s `spec.schedulerName` (or `default-scheduler` if empty)
  - `namespace` – pod namespace

---

## How it works

- On each scrape of `/metrics`, the exporter:
  - Lists all **Nodes**:
    - Counts how many are `Ready` vs `NotReady`.
  - Lists all **Pods** across all namespaces:
    - Derives the **scheduler** for each pod from `spec.schedulerName`.
    - Increments:
      - `scheduler_running_pods` for pods in `Running`
      - `scheduler_pending_pods` for pods in `Pending`
    - If the pod has a `PodScheduled=True` condition, calculates the scheduling latency and records it in the histogram.

The exporter can:

- Use **in-cluster config** (when running inside Kubernetes as a Pod), or
- Fall back to local `kubeconfig` (e.g. `~/.kube/config`) when run from a node or workstation.

---

## Running locally (out-of-cluster)

Prerequisites:

- Go 1.22+ (or similar)
- `kubectl` configured and working (`kubectl get nodes` succeeds)

Clone and run:

```bash
git clone https://github.com/<your-username>/kube-node-health-exporter.git
cd kube-node-health-exporter

go mod tidy
go run ./...
```

The exporter will listen on `:9101` by default. You can change it with:

```bash
go run ./... --listen-address=":9200"
```

Test it:

```bash
curl -s http://localhost:9101/metrics | grep kube_node_ready_total
curl -s http://localhost:9101/metrics | grep scheduler_running_pods
curl -s http://localhost:9101/metrics | grep scheduler_pod_scheduling_latency_seconds | head
```

---

## Using with multiple schedulers (default, Volcano, KAI, ...)

Kubernetes allows multiple schedulers to run at the same time. They’re selected per pod using `spec.schedulerName`.

### Example: default scheduler

If `spec.schedulerName` is **empty or omitted**, the pod is scheduled by `default-scheduler`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: default-scheduler-test-pod
spec:
  restartPolicy: Never
  containers:
  - name: main
    image: ubuntu
    command: ["bash", "-c", "sleep 600"]
```

The exporter will report:

```text
scheduler_running_pods{scheduler="default-scheduler"} ...
```

### Example: Volcano

If Volcano is installed and its scheduler name is `volcano`, use:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: volcano-test-pod
  namespace: default
spec:
  schedulerName: volcano
  restartPolicy: Never
  containers:
  - name: main
    image: ubuntu
    command: ["bash", "-c", "sleep 600"]
    resources:
      requests:
        cpu: "100m"
        memory: "128Mi"
```

After this pod is scheduled, the exporter will show:

```text
scheduler_running_pods{scheduler="volcano"} 1
scheduler_pod_scheduling_latency_seconds_bucket{scheduler="volcano", ...} ...
```

### Example: KAI (future)

Once KAI is installed and you know its scheduler name (e.g. `kai-scheduler`), you can use:

```yaml
spec:
  schedulerName: kai-scheduler
```

The exporter will automatically start emitting metrics with:

```text
scheduler_running_pods{scheduler="kai-scheduler"} ...
scheduler_pod_scheduling_latency_seconds{scheduler="kai-scheduler", ...} ...
```

No code changes are needed—everything is keyed off `spec.schedulerName`.

---

## Prometheus integration

Add a `scrape_config` in your Prometheus configuration to scrape the exporter. For example, if it runs as a DaemonSet or Deployment in-cluster:

```yaml
- job_name: 'kube-node-health-exporter'
  kubernetes_sd_configs:
    - role: pod
  relabel_configs:
    - source_labels: [__meta_kubernetes_pod_label_app]
      regex: kube-node-health-exporter
      action: keep
```

Or, if you run it directly on a node:

```yaml
- job_name: 'kube-node-health-exporter'
  static_configs:
    - targets: ['<node-ip>:9101']
```

Once scraped, you can build Grafana panels like:

- Pending / running pods per scheduler:
  - `scheduler_running_pods`
  - `scheduler_pending_pods`
- Scheduling latency per scheduler:
  - `histogram_quantile(0.5, sum by (le, scheduler) (rate(scheduler_pod_scheduling_latency_seconds_bucket[5m])))`
  - `histogram_quantile(0.9, sum by (le, scheduler) (rate(scheduler_pod_scheduling_latency_seconds_bucket[5m])))`

---

## License

MIT (or update this section to your preferred license).
