// Prueba de concurrencia (requisito 5 del enunciado): lanza N solicitudes SIMULTÁNEAS de
// ReservarAsiento sobre el MISMO asiento y exige que exactamente UNA tenga éxito.
// Sale con código 1 si hay sobreventa, 0 si el resultado es correcto.
//
// Variables: GRPC_ADDR, KEYCLOAK_URL, EVENTO_ID, ZONA_ID, SOLICITUDES, USUARIOS ("comprador1,admin1"), PASSWORD.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "ticketera/gen/ticketerav1"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func token(kc, usuario, pass string) (string, error) {
	resp, err := http.PostForm(kc+"/realms/ticketera/protocol/openid-connect/token", url.Values{
		"client_id": {"ticketera-client"}, "grant_type": {"password"}, "username": {usuario}, "password": {pass},
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var t struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&t); err != nil || t.AccessToken == "" {
		return "", fmt.Errorf("sin token para %s (HTTP %d)", usuario, resp.StatusCode)
	}
	return t.AccessToken, nil
}

func fallo(format string, a ...any) {
	fmt.Printf("ERROR: "+format+"\n", a...)
	os.Exit(2)
}

func main() {
	addr := env("GRPC_ADDR", "localhost:50051")
	kc := env("KEYCLOAK_URL", "http://localhost:8080")
	evento := env("EVENTO_ID", "11111111-1111-4111-8111-111111111111")
	zona := env("ZONA_ID", "GENERAL")
	n, _ := strconv.Atoi(env("SOLICITUDES", "200"))
	usuarios := strings.Split(env("USUARIOS", "comprador1,admin1"), ",")
	pass := env("PASSWORD", "1234")

	var tokens []string
	for _, u := range usuarios {
		t, err := token(kc, strings.TrimSpace(u), pass)
		if err != nil {
			fallo("%v", err)
		}
		tokens = append(tokens, t)
	}
	auth := func(i int) context.Context {
		return metadata.AppendToOutgoingContext(context.Background(),
			"authorization", "Bearer "+tokens[i%len(tokens)],
			"correlation_id", fmt.Sprintf("concurrencia-%03d", i))
	}

	// 1. Elegir un asiento libre
	conn0, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fallo("conexión: %v", err)
	}
	defer conn0.Close()
	cli0 := pb.NewTicketeraServiceClient(conn0)
	antes, err := cli0.ObtenerDisponibilidad(auth(0), &pb.ObtenerDisponibilidadRequest{EventoId: evento, ZonaId: zona, SoloLibres: true})
	if err != nil || len(antes.Asientos) == 0 {
		fallo("no hay asientos libres en %s: %v", zona, err)
	}
	asiento := antes.Asientos[0]
	libresAntes := antes.Resumen[0].Libres
	fmt.Printf("Asiento objetivo: %s fila %s nº %d (zona %s) | libres antes: %d\n", asiento.AsientoId, asiento.Fila, asiento.Numero, zona, libresAntes)
	fmt.Printf("Lanzando %d solicitudes simultáneas con %d usuarios distintos...\n", n, len(usuarios))

	// 2. N clientes (una conexión cada uno), todos listos antes de disparar
	var listos, fin sync.WaitGroup
	arranque := make(chan struct{})
	type resultado struct {
		codigo  codes.Code
		reserva string
		dur     time.Duration
	}
	res := make([]resultado, n)
	listos.Add(n)
	fin.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer fin.Done()
			conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				listos.Done()
				res[i] = resultado{codigo: codes.Unavailable}
				return
			}
			defer conn.Close()
			cli := pb.NewTicketeraServiceClient(conn)
			ctx, cancel := context.WithTimeout(auth(i), 20*time.Second)
			defer cancel()
			conn.Connect()
			listos.Done()
			<-arranque
			t0 := time.Now()
			r, err := cli.ReservarAsiento(ctx, &pb.ReservarAsientoRequest{EventoId: evento, AsientoId: asiento.AsientoId})
			res[i] = resultado{codigo: status.Code(err), dur: time.Since(t0)}
			if err == nil {
				res[i].reserva = r.ReservaId
			}
		}(i)
	}
	listos.Wait()
	time.Sleep(500 * time.Millisecond) // deja que todas las conexiones queden establecidas
	t0 := time.Now()
	close(arranque)
	fin.Wait()
	total := time.Since(t0)

	// 3. Resultados
	cuenta := map[codes.Code]int{}
	var ganadoras []string
	var durs []time.Duration
	for _, r := range res {
		cuenta[r.codigo]++
		durs = append(durs, r.dur)
		if r.codigo == codes.OK {
			ganadoras = append(ganadoras, r.reserva)
		}
	}
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	fmt.Printf("\nResultado en %s (p50=%s p95=%s):\n", total.Round(time.Millisecond),
		durs[len(durs)/2].Round(time.Millisecond), durs[len(durs)*95/100].Round(time.Millisecond))
	for c, k := range cuenta {
		fmt.Printf("  %-20s %d\n", c, k)
	}

	// 4. Verificación independiente: el inventario debe haber bajado exactamente en 1
	despues, err := cli0.ObtenerDisponibilidad(auth(0), &pb.ObtenerDisponibilidadRequest{EventoId: evento, ZonaId: zona})
	if err != nil {
		fallo("consulta final: %v", err)
	}
	libresDespues := despues.Resumen[0].Libres
	var estadoAsiento pb.EstadoAsiento
	for _, a := range despues.Asientos {
		if a.AsientoId == asiento.AsientoId {
			estadoAsiento = a.Estado
		}
	}
	fmt.Printf("Libres después: %d (antes %d) | estado del asiento: %s\n", libresDespues, libresAntes, estadoAsiento)

	ok := cuenta[codes.OK] == 1 &&
		cuenta[codes.FailedPrecondition] == n-1 &&
		libresDespues == libresAntes-1 &&
		estadoAsiento == pb.EstadoAsiento_RESERVADO
	if !ok {
		fmt.Println("\nFALLÓ: se esperaba exactamente 1 OK, el resto FAILED_PRECONDITION y 1 asiento menos libre.")
		os.Exit(1)
	}
	fmt.Printf("\nOK: 1 éxito (reserva %s) y %d rechazos. Sin sobreventa.\n", ganadoras[0], n-1)
}
