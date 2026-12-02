{{/*
Image reference for the business, review, and migrate workloads.
Empty image.registry yields <name>:<tag>. Any other registry yields <registry>/<name>:<tag>.

Usage:
  {{ include "bizfinder.image" (dict "name" "business" "root" .) }}
  {{ include "bizfinder.image" (dict "name" "review" "root" .) }}
  {{ include "bizfinder.image" (dict "name" "migrate" "root" .) }}
*/}}
{{- define "bizfinder.image" -}}
{{- $name := .name -}}
{{- $root := .root -}}
{{- if $root.Values.image.registry -}}
{{- printf "%s/%s:%s" $root.Values.image.registry $name $root.Values.image.tag -}}
{{- else -}}
{{- printf "%s:%s" $name $root.Values.image.tag -}}
{{- end -}}
{{- end -}}

{{/*
Encode one Postgres URL component. Sprig urlquery is query encoding, so a space
becomes "+". PostgreSQL keeps that plus as a literal plus in userinfo and in the
path. A real plus is already "%2B", so only the leftover "+" is turned into "%20".
*/}}
{{- define "bizfinder.urlEscape" -}}
{{- . | urlquery | replace "+" "%20" -}}
{{- end -}}
