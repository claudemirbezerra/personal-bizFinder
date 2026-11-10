#!/usr/bin/env sh
set -eu

ELASTICSEARCH_URL="${ELASTICSEARCH_URL:-http://elasticsearch:9200}"
CONNECT_URL="${CONNECT_URL:-http://connect:8083}"
SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
TEMPLATE_FILE="${TEMPLATE_FILE:-$SCRIPT_DIR/../elasticsearch/businesses-index-template.json}"
SOURCE_FILE="${SOURCE_FILE:-$SCRIPT_DIR/postgres-source.json}"
SINK_FILE="${SINK_FILE:-$SCRIPT_DIR/elasticsearch-sink.json}"

wait_http() {
  url="$1"
  name="$2"
  i=0
  while [ "$i" -lt 90 ]; do
    if curl -fsS "$url" >/dev/null 2>&1; then
      echo "$name is ready"
      return 0
    fi
    i=$((i + 1))
    sleep 2
  done
  echo "timed out waiting for $name at $url" >&2
  return 1
}

wait_http "$ELASTICSEARCH_URL" "elasticsearch"
wait_http "$CONNECT_URL/" "connect"

echo "Applying businesses index template"
curl -fsS -X PUT "$ELASTICSEARCH_URL/_index_template/businesses" \
  -H "Content-Type: application/json" \
  --data-binary @"$TEMPLATE_FILE"

echo
index_status="$(curl -sS -o /dev/null -w "%{http_code}" "$ELASTICSEARCH_URL/businesses" || true)"
if [ "$index_status" = "200" ]; then
  echo "Index businesses already exists"
else
  echo "Creating index businesses"
  curl -fsS -X PUT "$ELASTICSEARCH_URL/businesses"
  echo
fi

tmp_source="$(mktemp)"
sed \
  -e "s|\${POSTGRES_USER}|${POSTGRES_USER}|g" \
  -e "s|\${POSTGRES_PASSWORD}|${POSTGRES_PASSWORD}|g" \
  -e "s|\${POSTGRES_DB}|${POSTGRES_DB}|g" \
  "$SOURCE_FILE" >"$tmp_source"

register_connector() {
  name="$1"
  body_file="$2"
  status="$(curl -sS -o /tmp/connector-resp.json -w "%{http_code}" \
    -X POST "$CONNECT_URL/connectors" \
    -H "Content-Type: application/json" \
    --data-binary @"$body_file" || true)"

  case "$status" in
    200|201)
      echo "Registered connector $name (HTTP $status)"
      ;;
    409)
      echo "Connector $name already exists; leaving config unchanged"
      ;;
    *)
      echo "Failed to register $name (HTTP $status): $(cat /tmp/connector-resp.json)" >&2
      rm -f "$tmp_source"
      return 1
      ;;
  esac
}

register_connector "bizfinder-postgres-source" "$tmp_source"
register_connector "bizfinder-elasticsearch-sink" "$SINK_FILE"
rm -f "$tmp_source"

echo "CDC connectors registered"
