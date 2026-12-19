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
        long cobroDelayMs,
        double failRate,
        long leaseMs,
        long ttlSeconds) {
}
