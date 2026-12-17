# k8s-ces-control betreiben

## Installation

1. Installieren Sie die folgenden Komponenten
   - [k8s-minio](https://github.com/cloudogu/k8s-minio)
   - [k8s-loki](https://github.com/cloudogu/k8s-loki)
2. Installieren Sie k8s-ces-control

Ferner bietet die [Admin-Dogu-Dokumentation](https://github.com/cloudogu/admin/blob/develop/k8s-samples/k8s-admin-dependencies.yaml) eine umfassende Datei, die alle möglichen Abhängigkeiten mit `kubectl apply -f k8s-admin-dependencies.yaml --namespace ecosystem` im Cluster installiert.

## V3 Dogus

`k8s-ces-control` unterstützt neben v2 Dogus auch V3 Dogus (Mixed Operation).

Voraussetzungen: ein Dogu-CRD mit der Version `v3beta1` und ein Dogu-Operator mit Konvertierungs-Webhook. Beides gilt
auch ohne aktivierte V3-Unterstützung im Dogu-Operator (`DOGU_V3_ENABLED`).

- V3 Dogus sind nie System Dogus. Ohne Dogu Descriptor (z. B. während der Installation) werden sie nur mit ihrem Namen
  angezeigt.
- Der Log Level von V3 Dogus steht im Mapped Value `mainLogLevel`. Gesetzt werden kann er nur, wenn der Dogu Descriptor
  `mainLogLevel` in den `ConfigurableKeys` enthält. Ist kein Wert gesetzt, wird `UNKNOWN` angezeigt.
