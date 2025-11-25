resource "kubernetes_namespace" "lab" {
  metadata {
    name = var.namespace
    labels = {
      "project" = "scheduler-lab"
    }
  }
}

resource "kubernetes_service_account" "exporter" {
  metadata {
    name      = "scheduler-metrics-exporter"
    namespace = kubernetes_namespace.lab.metadata[0].name
  }
}

resource "kubernetes_cluster_role" "exporter" {
  metadata {
    name = "scheduler-metrics-exporter"
  }

  rule {
    api_groups = [""]
    resources  = ["pods", "nodes"]
    verbs      = ["get", "list", "watch"]
  }

  rule {
    api_groups = [""]
    resources  = ["namespaces"]
    verbs      = ["get", "list"]
  }
}

resource "kubernetes_cluster_role_binding" "exporter" {
  metadata {
    name = "scheduler-metrics-exporter"
  }

  role_ref {
    api_group = "rbac.authorization.k8s.io"
    kind      = "ClusterRole"
    name      = kubernetes_cluster_role.exporter.metadata[0].name
  }

  subject {
    kind      = "ServiceAccount"
    name      = kubernetes_service_account.exporter.metadata[0].name
    namespace = kubernetes_namespace.lab.metadata[0].name
  }
}



########################################
# Exporter Deployment + Service
########################################

resource "kubernetes_deployment" "exporter" {
  metadata {
    name      = "k8s-scheduler-metrics-exporter"
    namespace = kubernetes_namespace.lab.metadata[0].name
    labels = {
      app = "k8s-scheduler-metrics-exporter"
    }
  }

  spec {
    replicas = 1

    selector {
      match_labels = {
        app = "k8s-scheduler-metrics-exporter"
      }
    }

    template {
      metadata {
        labels = {
          app = "k8s-scheduler-metrics-exporter"
        }
      }

      spec {
        service_account_name = kubernetes_service_account.exporter.metadata[0].name

        container {
          name  = "exporter"
          image = var.exporter_image


          port {
            container_port = 9101
            name           = "http-metrics"
          }

          resources {
            requests = {
              cpu    = "50m"
              memory = "64Mi"
            }
            limits = {
              cpu    = "200m"
              memory = "256Mi"
            }
          }
        }
      }
    }
  }
}

resource "kubernetes_service" "exporter" {
  metadata {
    name      = "k8s-scheduler-metrics-exporter"
    namespace = kubernetes_namespace.lab.metadata[0].name
    labels = {
      app = "k8s-scheduler-metrics-exporter"
    }
  }

  spec {
    selector = {
      app = kubernetes_deployment.exporter.metadata[0].labels.app
    }

    port {
      name        = "metrics"
      port        = 9101
      target_port = 9101
    }

    type = "ClusterIP"
  }
}

########################################
# Test workloads - default scheduler
########################################

resource "kubernetes_deployment" "default_scheduler_test" {
  metadata {
    name      = "default-scheduler-test"
    namespace = kubernetes_namespace.lab.metadata[0].name
    labels = {
      app       = "scheduler-test"
      scheduler = "default-scheduler"
    }
  }

  spec {
    replicas = 3

    selector {
      match_labels = {
        app       = "scheduler-test"
        scheduler = "default-scheduler"
      }
    }

    template {
      metadata {
        labels = {
          app       = "scheduler-test"
          scheduler = "default-scheduler"
        }
      }

      spec {
        scheduler_name = "default-scheduler"

        container {
          name  = "pause"
          image = "registry.k8s.io/pause:3.9"
        }
      }
    }
  }
}

########################################
# Test workloads - Volcano scheduler
########################################

resource "kubernetes_deployment" "volcano_scheduler_test" {
  metadata {
    name      = "volcano-scheduler-test"
    namespace = kubernetes_namespace.lab.metadata[0].name
    labels = {
      app       = "scheduler-test"
      scheduler = "volcano"
    }
  }

  spec {
    replicas = 3

    selector {
      match_labels = {
        app       = "scheduler-test"
        scheduler = "volcano"
      }
    }

    template {
      metadata {
        labels = {
          app       = "scheduler-test"
          scheduler = "volcano"
        }
      }

      spec {
        scheduler_name = "volcano"

        container {
          name  = "pause"
          image = "registry.k8s.io/pause:3.9"
        }
      }
    }
  }
}
