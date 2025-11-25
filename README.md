# Kubernetes Scheduler Metrics Exporter

A small **Go-based Prometheus exporter** that connects to a Kubernetes cluster and exposes metrics about:

- Node readiness (Ready / NotReady)
- Number of running pods per scheduler (e.g. `default-scheduler`, `volcano`, etc.)
- Pod scheduling latency (from creation to scheduled), broken down by **scheduler** and **namespace**

The repo also includes a **Terraform lab** under `terraform/` that provisions:

- A dedicated `scheduler-lab` namespace  
- ServiceAccount + RBAC for the exporter  
- A Deployment + Service for the exporter  
- Test Deployments scheduled by different schedulers (`default-scheduler` and `volcano`)

This is primarily a learning / lab project for Kubernetes, Go, Prometheus, and Terraform.

---

## Features

- Connects to Kubernetes using the in-cluster config (or local `KUBECONFIG` when running outside the cluster)
- Exposes metrics on an HTTP endpoint suitable for Prometheus scraping
- Tracks:
  - `kube_node_ready_total{condition="Ready|NotReady"}`
  - `scheduler_running_pods{scheduler="<name>"}`
  - `scheduler_pod_scheduling_latency_seconds_bucket{scheduler="<name>",namespace="<ns>",le="..."}`
- Simple Docker image and multi-stage build
- Terraform code to create a small scheduler lab and deploy the exporter as a Deployment + Service

---

## Requirements

- Go 1.22+
- Access to a Kubernetes cluster  
- `kubectl` configured for that cluster
- (Optional) Docker, if you want to build and run the container
- (Optional) Terraform, if you want to use the `terraform/` lab

---

## Running Locally (go run)

1. Clone the repo:

   ```bash
   git clone https://github.com/amirsaeedahmadi/k8s-scheduler-metrics-exporter.git
   cd k8s-scheduler-metrics-exporter
   ```

2. Make sure your kubeconfig is set (for example):

   ```bash
   export KUBECONFIG=$HOME/.kube/config
   ```

3. Run the exporter:

   ```bash
   go run ./...
   ```

4. In another terminal, query the metrics:

   ```bash
   curl -s http://localhost:9101/metrics | head
   ```

---

## Docker Image

You can build and run the exporter as a Docker container.

### Build

```bash
docker build -t amiril/k8s-scheduler-metrics-exporter:latest .
```

(Replace the image name with your own registry/name if needed.)

### Run (outside the cluster)

When running outside the cluster, you need to mount your kubeconfig into the container and point `KUBECONFIG` to it:

```bash
docker run --rm \
  -p 9101:9101 \
  -v $HOME/.kube/config:/home/exporter/.kube/config:ro \
  -e KUBECONFIG=/home/exporter/.kube/config \
  amiril/k8s-scheduler-metrics-exporter:latest
```

Then:

```bash
curl -s http://localhost:9101/metrics | head
```

---

## Terraform Lab (`terraform/`)

The `terraform/` folder contains a small lab that:

- Creates a `scheduler-lab` namespace
- Creates a `scheduler-metrics-exporter` ServiceAccount with proper ClusterRole/ClusterRoleBinding
- Deploys the `k8s-scheduler-metrics-exporter` Deployment + Service
- Creates two test Deployments:
  - One scheduled by `default-scheduler`
  - One scheduled by `volcano` (assuming you have Volcano installed in your cluster)

### Prerequisites

- Terraform installed
- `kubectl` context pointing to your cluster (the same cluster you want to use for the lab)
- The cluster should already have:
  - A **default** Kubernetes scheduler (normal)
  - A **Volcano** scheduler available (e.g. `volcano-system/volcano-scheduler` running)

### Using the Terraform Lab

1. Go into the Terraform directory:

   ```bash
   cd terraform
   ```

2. Initialize Terraform:

   ```bash
   terraform init
   ```

3. Review the plan:

   ```bash
   terraform plan
   ```

4. Apply the changes:

   ```bash
   terraform apply
   # type "yes" when prompted
   ```

5. Verify the resources:

   ```bash
   kubectl get ns scheduler-lab

   kubectl get pods -n scheduler-lab
   ```

   You should see something like:

   ```text
   NAME                                              READY   STATUS    RESTARTS   AGE
   default-scheduler-test-...                        1/1     Running   0         ...
   volcano-scheduler-test-...                        1/1     Running   0         ...
   k8s-scheduler-metrics-exporter-...                1/1     Running   0         ...
   ```

---

## Accessing Metrics From the Lab

Once the Terraform lab is applied and the exporter Pod is running:

1. Port-forward the exporter Deployment:

   ```bash
   kubectl port-forward -n scheduler-lab deploy/k8s-scheduler-metrics-exporter 9101:9101
   ```

2. Query the metrics:

   ```bash
   curl -s http://localhost:9101/metrics | grep kube_node_ready_total

   curl -s http://localhost:9101/metrics | grep scheduler_running_pods

   curl -s http://localhost:9101/metrics | grep scheduler_pod_scheduling_latency_seconds | head
   ```

If you have both the default scheduler and Volcano running, you should see metrics for multiple schedulers, for example:

```text
scheduler_running_pods{scheduler="default-scheduler"} 3
scheduler_running_pods{scheduler="volcano"} 3
```

---

## Example Prometheus Scrape Config

If you are running Prometheus in the same cluster, you can configure it to scrape the exporter service in the `scheduler-lab` namespace.

Example `scrape_config` snippet:

```yaml
- job_name: 'k8s-scheduler-metrics-exporter'
  kubernetes_sd_configs:
    - role: endpoints
  relabel_configs:
    - source_labels: [__meta_kubernetes_namespace]
      action: keep
      regex: scheduler-lab
    - source_labels: [__meta_kubernetes_service_name]
      action: keep
      regex: k8s-scheduler-metrics-exporter
```

This assumes:

- `Service` name: `k8s-scheduler-metrics-exporter`
- Namespace: `scheduler-lab`

---

## Project Structure

```text
.
├── Dockerfile
├── go.mod
├── go.sum
├── main.go
├── README.md
└── terraform
    ├── main.tf
    ├── providers.tf
    └── variables.tf
```

- `main.go` — core exporter implementation (Kubernetes client-go, Prometheus metrics)
- `Dockerfile` — multi-stage build (Go builder → Alpine runtime)
- `terraform/` — Terraform lab for namespace, RBAC, exporter Deployment/Service, and test workloads

---

## License

This project is for educational and lab purposes. You can fork it and adapt it to your own environment or experiments with Kubernetes schedulers, metrics, and Terraform.
