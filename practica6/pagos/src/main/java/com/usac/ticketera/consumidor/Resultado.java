package com.usac.ticketera.consumidor;

/** Desenlace de un mensaje. El nombre es el valor de la etiqueta "code": un conjunto fijo y acotado. */
public enum Resultado {
    OK(false),
    DUPLICATE(false),
    REJECTED(true),
    INVALID(true),
    ERROR(true);

    private final boolean error;

    Resultado(boolean error) {
        this.error = error;
    }

    public boolean esError() {
        return error;
    }
}
