variable "kubeconfig_path" {
  type        = string
  description = "Path to Kubernetes kubeconfig"
  default     = "<PATH_TO_KUBECONFIG>"
}

variable "namespace" {
  type        = string
  default     = "scheduler-lab"
}


variable "exporter_image" {
  type        = string
  description = "Container image for the scheduler metrics exporter"
  default     = "amiril/k8s-scheduler-metrics-exporter:latest"
}
