// Package schemas embebe los esquemas Avro (.avsc) en el binario para registrarlos en Schema Registry al arrancar.
package schemas

import "embed"

//go:embed *.avsc
var FS embed.FS
