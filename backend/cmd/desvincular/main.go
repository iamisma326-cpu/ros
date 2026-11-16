// desvincula el numero de whatsapp.
//
// borra la sesion guardada en la base y pide a whatsapp que quite este
// dispositivo de la lista de dispositivos vinculados. despues hay que
// vincular de nuevo con el QR.
//
//	DATABASE_URL_NEON=... go run ./cmd/desvincular
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// registrar el driver pgx como "pgx" para database/sql
var _ = stdlib.GetDefaultDriver

func main() {
	force := flag.Bool("force", false, "borra el estado local aunque whatsapp no responda")
	flag.Parse()

	dbURL := os.Getenv("DATABASE_URL_NEON")
	if dbURL == "" {
		fmt.Println("falta DATABASE_URL_NEON")
		os.Exit(1)
	}

	ctx, cancelar := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelar()

	log := waLog.Stdout("desvincular", "INFO", true)

	almacen, err := sqlstore.New(ctx, "pgx", dbURL, log)
	if err != nil {
		fmt.Printf("FALLO sqlstore.New: %v\n", err)
		os.Exit(1)
	}

	dispositivo, err := almacen.GetFirstDevice(ctx)
	if err != nil {
		fmt.Printf("FALLO GetFirstDevice: %v\n", err)
		os.Exit(1)
	}
	if dispositivo.ID == nil {
		fmt.Println("no hay sesion guardada: nada que desvincular")
		return
	}
	fmt.Printf("sesion guardada para %s\n", dispositivo.ID.User)

	cliente := whatsmeow.NewClient(dispositivo, log)

	if err := cliente.Connect(); err != nil {
		fmt.Printf("no pude conectar para desvincular: %v\n", err)
		if !*force {
			fmt.Println("usa -force para borrar el estado local de todas formas")
			os.Exit(1)
		}
	} else {
		if err := cliente.Logout(ctx); err != nil {
			fmt.Printf("whatsapp no acepto la desvinculacion: %v\n", err)
			if !*force {
				fmt.Println("usa -force para borrar el estado local de todas formas")
				cliente.Disconnect()
				os.Exit(1)
			}
		} else {
			fmt.Println("DESVINCULADO OK: whatsapp ya no tiene este dispositivo")
		}
		cliente.Disconnect()
	}

	// borrar el estado local: sin esto, al arrancar volveria a conectar solo
	if err := cliente.Store.Delete(ctx); err != nil {
		fmt.Printf("no pude borrar el estado local: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("estado local borrado")

	// comprobar que no queda ninguna sesion
	otro, err := almacen.GetFirstDevice(ctx)
	if err != nil {
		fmt.Printf("FALLO GetFirstDevice final: %v\n", err)
		os.Exit(1)
	}
	if otro.ID != nil {
		fmt.Println("ATENCION: sigue habiendo una sesion guardada")
		os.Exit(1)
	}
	fmt.Println("VERIFICADO: no queda ninguna sesion en la base")
	fmt.Println("para volver a entrar, arranca el servidor y escanea el QR")
}
