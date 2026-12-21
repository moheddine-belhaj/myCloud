{{/* Namespace of the tenant app: t-<user>-<app>, or t-<env>-<user>-<app> for a dev/qa tenant. */}}
{{- define "tenant.namespace" -}}
{{- $base := printf "%s-%s" (required "user is required" .Values.user) (required "app is required" .Values.app) -}}
{{- if .Values.environment -}}
{{- printf "t-%s-%s" .Values.environment $base -}}
{{- else -}}
{{- printf "t-%s" $base -}}
{{- end -}}
{{- end -}}

{{/* Labels on every object, and the tenant identity on the namespace. */}}
{{- define "tenant.labels" -}}
app.kubernetes.io/part-of: mycloud-tenants
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
mycloud.dev/tenant-user: {{ .Values.user }}
mycloud.dev/tenant-app: {{ .Values.app }}
mycloud.dev/tenant-env: {{ .Values.environment | default "prod" }}
{{- end -}}
