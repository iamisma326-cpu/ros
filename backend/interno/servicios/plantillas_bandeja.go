package servicios

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"ros/backend/interno/repositorios"
)

var (
	ErrBandejaPlantillaInvalida = errors.New("la plantilla necesita un título de hasta 80 caracteres y un texto de hasta 2000")
	ErrBandejaPlantillaNoExiste = repositorios.ErrPlantillaNoExiste
)

type PlantillaBandeja struct {
	ID          int64  `json:"id"`
	Titulo      string `json:"titulo"`
	Texto       string `json:"texto"`
	Actualizado string `json:"actualizado"`
}

func (s *ServicioBandeja) Plantillas(ctx context.Context) ([]PlantillaBandeja, error) {
	filas, err := s.Repo.Plantillas(ctx)
	if err != nil {
		return nil, err
	}
	salida := make([]PlantillaBandeja, 0, len(filas))
	for _, fila := range filas {
		salida = append(salida, plantillaBandeja(fila))
	}
	return salida, nil
}

func (s *ServicioBandeja) CrearPlantilla(ctx context.Context, titulo, texto string) (PlantillaBandeja, error) {
	titulo = strings.TrimSpace(titulo)
	texto = strings.TrimSpace(texto)
	if titulo == "" || texto == "" || utf8.RuneCountInString(titulo) > 80 || utf8.RuneCountInString(texto) > 2000 {
		return PlantillaBandeja{}, ErrBandejaPlantillaInvalida
	}
	fila, err := s.Repo.CrearPlantilla(ctx, titulo, texto)
	if err != nil {
		return PlantillaBandeja{}, err
	}
	return plantillaBandeja(fila), nil
}

func (s *ServicioBandeja) BorrarPlantilla(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrBandejaPlantillaNoExiste
	}
	return s.Repo.BorrarPlantilla(ctx, id)
}

func plantillaBandeja(p repositorios.PlantillaBandeja) PlantillaBandeja {
	return PlantillaBandeja{
		ID:          p.ID,
		Titulo:      p.Titulo,
		Texto:       p.Texto,
		Actualizado: p.Actualizado.UTC().Format(time.RFC3339),
	}
}
