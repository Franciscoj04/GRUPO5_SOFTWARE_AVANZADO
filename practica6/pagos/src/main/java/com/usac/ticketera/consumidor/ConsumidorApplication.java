package com.usac.ticketera.consumidor;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.context.properties.ConfigurationPropertiesScan;

@SpringBootApplication
@ConfigurationPropertiesScan
public class ConsumidorApplication {
    public static void main(String[] args) {
        SpringApplication.run(ConsumidorApplication.class, args);
    }
}
