{{/* Namespace of the tenant app (created by chart tenant-base): t-<user>-<app>, or t-<env>-<user>-<app>. */}}
{{- define "tenant-app.namespace" -}}
{{- $base := printf "%s-%s" (required "user is required" .Values.user) (required "app is required" .Values.app) -}}
{{- if .Values.environment -}}
{{- printf "t-%s-%s" .Values.environment $base -}}
{{- else -}}
{{- printf "t-%s" $base -}}
{{- end -}}
{{- end -}}

{{/* Public host: <app>-<user>[-<env>].<domain>, one level deep so Cloudflare's free certificate covers it. */}}
{{- define "tenant-app.host" -}}
{{- if .Values.environment -}}
{{- printf "%s-%s-%s.%s" .Values.app .Values.user .Values.environment .Values.domain -}}
{{- else -}}
{{- printf "%s-%s.%s" .Values.app .Values.user .Values.domain -}}
{{- end -}}
{{- end -}}

{{/* Vault KV path of the tenant's secrets: tenants/<dev|qa|prod>/<user>/<app>. Same as deployspec.SecretPath;
     the admission policy tenant-external-secrets only allows this path in the tenant's namespace. */}}
{{- define "tenant-app.secretPath" -}}
{{- printf "tenants/%s/%s/%s" (.Values.environment | default "prod") .Values.user .Values.app -}}
{{- end -}}

{{/* Exact Node.js release per runtime. Images are fixed here, never taken from values. */}}
{{- define "tenant-app.nodeVersion" -}}
{{- if eq .Values.runtime "22" -}}22.24.0
{{- else if eq .Values.runtime "24" -}}24.24.0
{{- else -}}{{- fail "runtime must be \"22\" or \"24\"" -}}
{{- end -}}
{{- end -}}

{{/* Build image: full Debian image with git and npm. */}}
{{- define "tenant-app.buildImage" -}}
{{- printf "docker.io/library/node:%s-bookworm" (include "tenant-app.nodeVersion" .) -}}
{{- end -}}

{{/* Run image: slim Debian image, same Node.js release. */}}
{{- define "tenant-app.runImage" -}}
{{- printf "docker.io/library/node:%s-bookworm-slim" (include "tenant-app.nodeVersion" .) -}}
{{- end -}}

{{/* Exact Postgres release per major version (CNPG minimal images, Debian trixie). Only versions
     published on ghcr.io: check with `crane ls ghcr.io/cloudnative-pg/postgresql` before a bump. */}}
{{- define "tenant-app.postgresImage" -}}
{{- if eq .Values.database.version "17" -}}ghcr.io/cloudnative-pg/postgresql:17.11-minimal-trixie
{{- else if eq .Values.database.version "18" -}}ghcr.io/cloudnative-pg/postgresql:18.6-minimal-trixie
{{- else -}}{{- fail "database.version must be \"17\" or \"18\"" -}}
{{- end -}}
{{- end -}}

{{/* True when the web service is wired to the database. */}}
{{- define "tenant-app.wired" -}}
{{- if and .Values.database.enabled .Values.database.wire -}}true{{- end -}}
{{- end -}}

{{/* Labels on every object. */}}
{{- define "tenant-app.labels" -}}
app.kubernetes.io/name: {{ .Values.app }}
app.kubernetes.io/part-of: mycloud-tenants
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
mycloud.dev/tenant-user: {{ .Values.user }}
mycloud.dev/tenant-app: {{ .Values.app }}
mycloud.dev/tenant-env: {{ .Values.environment | default "prod" }}
{{- end -}}

{{/* Selector of the web pods. */}}
{{- define "tenant-app.selectorLabels" -}}
app.kubernetes.io/name: {{ .Values.app }}
mycloud.dev/component: web
{{- end -}}
