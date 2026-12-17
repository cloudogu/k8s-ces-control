# k8s-ces-control manuell testen

k8s-ces-control stellt die gRPC-Services aus [ces-control-api](https://github.com/cloudogu/ces-control-api) auf Port `50051` bereit.
Die Verbindung ist unverschlüsselt (plaintext) und ohne Authentifizierung.

## Werkzeuge

| Werkzeug                                           | Wofür                                                                            |
|----------------------------------------------------|----------------------------------------------------------------------------------|
| [grpcurl](https://github.com/fullstorydev/grpcurl) | CLI, skriptbar, wird auch von `integration-test.sh` verwendet                    |
| [grpcui](https://github.com/fullstorydev/grpcui)   | Web-UI im Browser: Formular pro Request, gut zum Erkunden                        |
| [Kreya](https://kreya.app) / Postman               | Desktop-GUI mit gespeicherten Requests; `.proto`-Dateien importieren (Schritt 3) |

Installation:
```shell
go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest
go install github.com/fullstorydev/grpcui/cmd/grpcui@latest
```

## 1. Service erreichbar machen

Port forward entweder über k9s oder:

```shell
kubectl -n ecosystem port-forward service/k8s-ces-control 50051:50051
```

In einem eigenen Terminal laufen lassen.

## 2. Dem Client die API bekannt machen

**Mit `STAGE=development`:** k8s-ces-control bietet Server-Reflection an. Nichts zu tun:
```shell
PROTO=""
```

**Mit `STAGE=production`:** keine Reflection. Proto-Dateien der ces-control-api-Version aus `go.mod` laden.
Im Root dieses Repos ausführen:
```shell
API_DIR="$(go mod download -json github.com/cloudogu/ces-control-api | jq -r .Dir)/grpc-protobuf"
PROTO="-import-path ${API_DIR} $(cd "${API_DIR}" && for f in *.proto; do printf -- '-proto %s ' "${f}"; done)"
```

## 3. API mit grpcurl aufrufen

```shell
# Services und Methoden auflisten
grpcurl ${=PROTO} -plaintext localhost:50051 list
grpcurl ${=PROTO} -plaintext localhost:50051 describe backup.BackupManagement

# Request-Message samt Feldern anzeigen
grpcurl ${=PROTO} -plaintext -msg-template localhost:50051 describe backup.CreateRestoreRequest

# Aufrufe ohne Body
grpcurl ${=PROTO} -plaintext localhost:50051 doguAdministration.DoguAdministration/GetDoguList
grpcurl ${=PROTO} -plaintext localhost:50051 backup.BackupManagement/AllBackups

# Aufrufe mit Body (JSON, Feldnamen wie im Proto)
grpcurl ${=PROTO} -plaintext -d '{"dogu_name": "postfix"}' localhost:50051 health.DoguHealth/GetByName
grpcurl ${=PROTO} -plaintext -d '{"dogu_name": "postfix"}' localhost:50051 doguAdministration.DoguAdministration/RestartDogu
```

Tipps:
- `${=PROTO}` teilt die Variable in zsh in einzelne Wörter. In bash `${PROTO}` schreiben.
- `-emit-defaults` gibt auch Felder mit Standardwert aus (`false`, `0`, `""`).
- Mit `-d @` wird der Body von stdin gelesen, z. B. `-d @ < request.json`.
- Streaming-Antworten (Logs, Support-Archiv-Download) liefern ein JSON-Objekt pro Nachricht; `bytes`-Felder sind base64-kodiert.

## 4. Oder per grpcui durchklicken

```shell
grpcui ${=PROTO} -plaintext localhost:50051
```

grpcui öffnet eine Seite im Browser: Service und Methode wählen, Formular ausfüllen, Antwort ansehen.

## 5. Ergebnis im Cluster prüfen

Viele Aufrufe legen nur Kubernetes-Ressourcen an oder ändern sie. Direkt prüfen:
```shell
kubectl -n ecosystem get backups,restores,backupschedules
kubectl -n ecosystem get dogus
kubectl -n ecosystem logs deployment/k8s-ces-control -f
```

## Automatisierter Smoke-Test

`make integration-test-bash` führt `integration-test.sh` gegen den Cluster aus.
Dafür müssen die Dogus `ldap` und `postfix` installiert sein.
