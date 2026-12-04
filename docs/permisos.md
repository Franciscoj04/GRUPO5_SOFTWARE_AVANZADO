# Matriz de permisos

| Metodo          | comprador | organizador | administrador |
|-----------------|:---------:|:-----------:|:-------------:|
| ListarEventos   | si        | si          | si            |
| ObtenerEvento   | si        | si          | si            |
| CrearEvento     | no        | si          | si            |
| CancelarEvento  | no        | no          | si            |

Los roles viajan en el claim `realm_access.roles`.
