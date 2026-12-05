package auth

// ---------------------------------------------------------------------------
// MATRIZ DE PERMISOS: es el UNICO lugar donde se define quien puede llamar
// a cada metodo. Los handlers no comprueban roles.
// Un metodo que no aparezca aqui se rechaza (PERMISSION_DENIED).
// ---------------------------------------------------------------------------

const (
	RolComprador     = "comprador"
	RolOrganizador   = "organizador"
	RolAdministrador = "administrador"
)

const catalogo = "/ticketera.catalogo.v1.CatalogoService/"

// Permissions: metodo gRPC completo -> roles autorizados.
type Permissions map[string][]string

func DefaultPermissions() Permissions {
	todos := []string{RolComprador, RolOrganizador, RolAdministrador}
	return Permissions{
		catalogo + "ListarEventos":  todos,
		catalogo + "ObtenerEvento":  todos,
		catalogo + "CrearEvento":    {RolOrganizador, RolAdministrador},
		catalogo + "CancelarEvento": {RolAdministrador},
	}
}

// PublicMethods no exigen token (solo el health check de Docker).
var PublicMethods = map[string]bool{
	"/grpc.health.v1.Health/Check": true,
}
