// sonda de validacion de §13: comprueba que una sesion de whatsmeow
// sobrevive a un reinicio guardando el estado en Neon.
//
// dos modos:
//
//	-vincular    imprime el QR para vincular un numero (una sola vez)
//	-reconectar  arranca sin QR; si el estado persistio, conecta directo
//
// el objetivo no es un cliente completo: es demostrar que sqlstore aguanta
// Neon con TLS, pooler y sentencias preparadas.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

func main() {
	vincular := flag.Bool("vincular", false, "imprime el QR para vincular un numero")
	segundos := flag.Int("segundos", 45, "cuanto tiempo escuchar antes de salir")
	esperar := flag.Int("esperar", 0, "segundos a esperar antes de conectar (prueba la siesta de Neon)")
	flag.Parse()

	dbURL := os.Getenv("DATABASE_URL_NEON")
	if dbURL == "" {
		fmt.Println("falta DATABASE_URL_NEON")
		os.Exit(1)
	}

	ctx := context.Background()
	log := waLog.Stdout("sonda", " INFO", true)

	// pgx no necesita wrapper de arrays

	if *esperar > 0 {
		fmt.Printf("esperando %d s para que Neon se duerma...\n", *esperar)
		time.Sleep(time.Duration(*esperar) * time.Second)
	}

	// sqlstore abre su propio pool y crea las tablas whatsmeow_* si no existen
	inicio := time.Now()
	almacen, err := sqlstore.New(ctx, "pgx", dbURL, log)
	if err != nil {
		fmt.Printf("FALLO sqlstore.New: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("OK sqlstore.New en %d ms\n", time.Since(inicio).Milliseconds())

	dispositivo, err := almacen.GetFirstDevice(ctx)
	if err != nil {
		fmt.Printf("FALLO GetFirstDevice: %v\n", err)
		os.Exit(1)
	}

	tieneSesion := dispositivo.ID != nil
	if tieneSesion {
		fmt.Printf("OK sesion encontrada para %s\n", dispositivo.ID.User)
	} else {
		fmt.Println("sin sesion guardada")
		if !*vincular {
			fmt.Println("NO HAY SESION: hay que vincular con -vincular")
			os.Exit(2)
		}
	}

	cliente := whatsmeow.NewClient(dispositivo, log)

	// canal de eventos: aqui se ve si el socket conecta y si llegan mensajes
	eventos := make(chan any, 64)
	cliente.AddEventHandler(func(ev any) {
		select {
		case eventos <- ev:
		default: // no bloquear si nadie lee
		}
	})

	// en modo vincular hay que conectar primero y luego pedir el canal de QR
	if *vincular && !tieneSesion {
		codigos, err := cliente.GetQRChannel(ctx)
		if err != nil {
			fmt.Printf("FALLO GetQRChannel: %v\n", err)
			os.Exit(1)
		}
		if err := cliente.Connect(); err != nil {
			fmt.Printf("FALLO Connect para vincular: %v\n", err)
			os.Exit(1)
		}
		go func() {
			for item := range codigos {
				switch item.Event {
				case "code":
					fmt.Printf("QR: %s\n", item.Code)
					// guardar el QR como PNG para poder escanearlo con el telefono
					if err := guardarQR(item.Code, "/tmp/sonda-wa/qr.png"); err != nil {
						fmt.Printf("no pude guardar el QR: %v\n", err)
					} else {
						fmt.Println("QR guardado en /tmp/sonda-wa/qr.png")
					}
				case "success":
					fmt.Println("VINCULACION OK")
				case "error":
					fmt.Printf("VINCULACION ERROR: %v\n", item.Error)
					return
				}
			}
		}()
	} else {
		inicio = time.Now()
		if err := cliente.Connect(); err != nil {
			fmt.Printf("FALLO Connect: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("OK Connect en %d ms (sin QR si el estado persistio)\n", time.Since(inicio).Milliseconds())
	}

	// escuchar y reportar
	corte := time.After(time.Duration(*segundos) * time.Second)
	senal := make(chan os.Signal, 1)
	signal.Notify(senal, syscall.SIGINT, syscall.SIGTERM)

	mensajes := 0
	for {
		select {
		case ev := <-eventos:
			switch v := ev.(type) {
			case *events.Connected:
				fmt.Println("EVENTO Connected: la sesion esta viva sin QR")
			case *events.Disconnected:
				fmt.Println("EVENTO Disconnected")
			case *events.LoggedOut:
				fmt.Println("EVENTO LoggedOut: sesion invalidada")
			case *events.Message:
				mensajes++
				fmt.Printf("EVENTO Message #%d de %s\n", mensajes, v.Info.Sender.User)
			}
		case <-corte:
			fmt.Printf("fin: %d mensajes recibidos\n", mensajes)
			cliente.Disconnect()
			return
		case <-senal:
			fmt.Println("cortado por el usuario")
			cliente.Disconnect()
			return
		}
	}
}

// guardarQR dibuja el codigo con qrencode, para que el telefono lo pueda escanear
func guardarQR(codigo, ruta string) error {
	cmd := exec.Command("qrencode", "-o", ruta, "-s", "8", "-m", "2", codigo)
	if salida, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, salida)
	}
	return nil
}

// registrar el driver pgx como "pgx" para database/sql
var _ = stdlib.GetDefaultDriver
