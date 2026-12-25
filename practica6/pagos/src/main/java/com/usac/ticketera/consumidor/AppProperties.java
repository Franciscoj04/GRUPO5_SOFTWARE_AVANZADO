package com.usac.ticketera.consumidor;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app")
public record AppProperties(
        String kafkaBrokers,
        String registryUrl,
        String redisHost,
        int redisPort,
        String topicEntrada,
        String topicSalida,
        String topicDlq,
        String groupId,
        String schemaDir,
        int maxIntentos,
        boolean faultEnabled,
        long faultLatencyMs,
        double faultErrorRate,
        long leaseMs,
        long ttlSeconds) {
}
