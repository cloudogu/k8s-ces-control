# Testing k8s-ces-control manually

k8s-ces-control serves the gRPC services from [ces-control-api](https://github.com/cloudogu/ces-control-api) on port `50051`.
It uses plaintext and has no authentication.

## Tools

| Tool                                               | Use it for                                                               |
|----------------------------------------------------|--------------------------------------------------------------------------|
| [grpcurl](https://github.com/fullstorydev/grpcurl) | CLI, scriptable, also used by `integration-test.sh`                      |
| [grpcui](https://github.com/fullstorydev/grpcui)   | Web UI in the browser: forms for each request, good for exploring        |
| [Kreya](https://kreya.app) / Postman               | Desktop GUI with saved requests; import the `.proto` files (see step 3)  |

Install:
```shell
go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest
go install github.com/fullstorydev/grpcui/cmd/grpcui@latest
```

## 1. Make the service reachable

Port forward, either with k9s or:

```shell
kubectl -n ecosystem port-forward service/k8s-ces-control 50051:50051
```

Leave this running in its own terminal.

## 2. Tell the client the API

**With `STAGE=development`:** k8s-ces-control offers server reflection. Nothing to do:
```shell
PROTO=""
```

**With `STAGE=production`:** no reflection. Load the proto files of the ces-control-api version from `go.mod`.
Run this in the root of this repo:
```shell
API_DIR="$(go mod download -json github.com/cloudogu/ces-control-api | jq -r .Dir)/grpc-protobuf"
PROTO="-import-path ${API_DIR} $(cd "${API_DIR}" && for f in *.proto; do printf -- '-proto %s ' "${f}"; done)"
```

## 3. Call the API with grpcurl

```shell
# list services and methods
grpcurl ${=PROTO} -plaintext localhost:50051 list
grpcurl ${=PROTO} -plaintext localhost:50051 describe backup.BackupManagement

# show a request message, including its fields
grpcurl ${=PROTO} -plaintext -msg-template localhost:50051 describe backup.CreateRestoreRequest

# calls without a body
grpcurl ${=PROTO} -plaintext localhost:50051 doguAdministration.DoguAdministration/GetDoguList
grpcurl ${=PROTO} -plaintext localhost:50051 backup.BackupManagement/AllBackups

# calls with a body (JSON, field names as in the proto)
grpcurl ${=PROTO} -plaintext -d '{"dogu_name": "postfix"}' localhost:50051 health.DoguHealth/GetByName
grpcurl ${=PROTO} -plaintext -d '{"dogu_name": "postfix"}' localhost:50051 doguAdministration.DoguAdministration/RestartDogu
```

Tips:
- `${=PROTO}` splits the variable into words in zsh. In bash, write `${PROTO}`.
- `-emit-defaults` also prints fields that have their default value (`false`, `0`, `""`).
- Use `-d @` to read the body from stdin, e.g. `-d @ < request.json`.
- Streaming responses (logs, support archive download) print one JSON object per message; `bytes` fields are base64-encoded.

## 4. Or click through it with grpcui

```shell
grpcui ${=PROTO} -plaintext localhost:50051
```

grpcui opens a browser page where you pick a service and method, fill in a form and see the response.

## 5. Check the result in the cluster

Many calls only create or change Kubernetes resources. Check them directly:
```shell
kubectl -n ecosystem get backups,restores,backupschedules
kubectl -n ecosystem get dogus
kubectl -n ecosystem logs deployment/k8s-ces-control -f
```

## Automated smoke test

`make integration-test-bash` runs `integration-test.sh` against your cluster.
It needs the dogus `ldap` and `postfix`.
