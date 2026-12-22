# Operating k8s-ces-control 

## Installation

1. Install the following components
   - [k8s-minio](https://github.com/cloudogu/k8s-minio)
   - [k8s-loki](https://github.com/cloudogu/k8s-loki)
2. Install k8s-ces-control

Additionally, the [Admin dogu documentation](https://github.com/cloudogu/admin/blob/develop/k8s-samples/k8s-admin-dependencies.yaml) offers a file with all dependencies which need to be installed in the cluster with `kubectl apply -f k8s-admin-dependencies.yaml --namespace ecosystem`.

## V3 Dogus

Besides v2 Dogus, `k8s-ces-control` supports V3 Dogus (Mixed Operation).

Prerequisites: a Dogu CRD with the version `v3beta1` and a Dogu operator with conversion webhook. Both also apply if the
V3 support of the Dogu operator (`DOGU_V3_ENABLED`) is not enabled.

- V3 Dogus are never System Dogus. Without a Dogu Descriptor (e.g. during installation) they are shown with their name
  only.
- The Log Level of V3 Dogus is stored in the Mapped Value `mainLogLevel`. It can only be set if the Dogu Descriptor lists
  `mainLogLevel` in its `ConfigurableKeys`. If no value is set, `UNKNOWN` is shown.
