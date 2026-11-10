FROM quay.io/debezium/connect:3.7.1.Final

# Confluent Elasticsearch Sink 16.x (Java API client; supports Elasticsearch 8.19).
ARG ELASTICSEARCH_SINK_VERSION=16.0.0

USER root
RUN set -eux; \
    microdnf -y install unzip findutils && microdnf clean all; \
    curl -fsSL "https://hub-downloads.confluent.io/api/plugins/confluentinc/kafka-connect-elasticsearch/versions/${ELASTICSEARCH_SINK_VERSION}/confluentinc-kafka-connect-elasticsearch-${ELASTICSEARCH_SINK_VERSION}.zip" \
      -o /tmp/es-sink.zip; \
    unzip -q /tmp/es-sink.zip -d /kafka/connect/; \
    rm -f /tmp/es-sink.zip; \
    chown -R kafka:kafka /kafka/connect

USER kafka
