# Matriz de permisos

| Metodo          | comprador | organizador | administrador |
|-----------------|:---------:|:-----------:|:-------------:|
| ListarEventos   | si        | si          | si            |
| ObtenerEvento   | si        | si          | si            |
| CrearEvento     | no        | si          | si            |
| CancelarEvento  | no        | no          | si            |

Los roles viajan en el claim `realm_access.roles`.

La cuenta de servicio `reportes-service` recibe únicamente el rol `comprador`,
por lo que puede llamar `ListarEventos` y `ObtenerEvento`, pero no crear ni
cancelar eventos. Un token sin rol suficiente produce `PERMISSION_DENIED`; un
token ausente, vencido, con firma inválida, emisor incorrecto o audiencia
incorrecta produce `UNAUTHENTICATED`.
